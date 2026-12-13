package handlers

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
)

const maxUploadSize = 100 << 20 // 100MB

// BookListItem represents a row in /books.
type BookListItem struct {
	ID           int
	Name         string
	CategoryName string
}

// Book represents a full book record.
type Book struct {
	ID          int
	Name        string
	CategoryID  int
	Description string
	File        string
}

// BookFormData holds data for /book/create and /book/edit/{id}.
type BookFormData struct {
	Book       *Book
	Categories []Category
}

func (a *App) getBookByID(ctx context.Context, id int) (*Book, error) {
	var b Book
	err := a.DB.QueryRow(
		ctx,
		"SELECT id, name, category_id, COALESCE(description, ''), COALESCE(file, '') FROM books WHERE id = $1",
		id,
	).Scan(&b.ID, &b.Name, &b.CategoryID, &b.Description, &b.File)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &b, nil
}

// ListBooks handles GET /books.
func (a *App) ListBooks(w http.ResponseWriter, r *http.Request) {
	rows, err := a.DB.Query(
		r.Context(),
		`SELECT book.id, book.name, category.name
		 FROM books book
		 JOIN categories category ON category.id = book.category_id
		 ORDER BY book.name`,
	)
	if err != nil {
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	defer rows.Close()

	var books []BookListItem
	for rows.Next() {
		var b BookListItem
		if err := rows.Scan(&b.ID, &b.Name, &b.CategoryName); err != nil {
			http.Error(w, "database error", http.StatusInternalServerError)
			return
		}
		books = append(books, b)
	}

	a.render(w, r, "book/index.html", books)
}

// CreateBook handles GET/POST /book/create.
func (a *App) CreateBook(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodPost {
		r.Body = http.MaxBytesReader(w, r.Body, maxUploadSize)
		if err := r.ParseMultipartForm(32 << 20); err != nil {
			http.Error(w, "file too large or invalid form", http.StatusBadRequest)
			return
		}

		name := strings.TrimSpace(r.FormValue("name"))
		catID, err := strconv.Atoi(r.FormValue("category_id"))
		if err != nil {
			http.Error(w, "invalid category_id", http.StatusBadRequest)
			return
		}
		desc := r.FormValue("body")

		var objectKey string
		file, header, err := r.FormFile("file")
		if err == nil {
			defer file.Close()
			if header.Filename != "" {
				ct := header.Header.Get("Content-Type")
				objectKey, err = a.Storage.UploadFile(r.Context(), header.Filename, file, header.Size, ct)
				if err != nil {
					log.Printf("minio upload error: %v", err)
					http.Error(w, "failed to upload file to storage", http.StatusInternalServerError)
					return
				}
			}
		} else if !errors.Is(err, http.ErrMissingFile) {
			http.Error(w, "invalid file upload", http.StatusBadRequest)
			return
		}

		_, err = a.DB.Exec(
			r.Context(),
			"INSERT INTO books (name, category_id, description, file) VALUES ($1, $2, $3, $4)",
			name, catID, desc, objectKey,
		)
		if err != nil {
			if objectKey != "" {
				_ = a.Storage.DeleteFile(r.Context(), objectKey)
			}
			http.Error(w, "database error", http.StatusInternalServerError)
			return
		}

		http.Redirect(w, r, "/books", http.StatusSeeOther)
		return
	}

	categories, err := a.getAllCategories(r.Context())
	if err != nil {
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	a.render(w, r, "book/create.html", BookFormData{Categories: categories})
}

// EditBook handles GET/POST /book/edit/{id}.
func (a *App) EditBook(w http.ResponseWriter, r *http.Request) {
	id, err := parsePathID(r, "id")
	if err != nil {
		http.NotFound(w, r)
		return
	}

	book, err := a.getBookByID(r.Context(), id)
	if err != nil {
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	if book == nil {
		http.NotFound(w, r)
		return
	}

	if r.Method == http.MethodPost {
		r.Body = http.MaxBytesReader(w, r.Body, maxUploadSize)
		if err := r.ParseMultipartForm(32 << 20); err != nil {
			http.Error(w, "file too large or invalid form", http.StatusBadRequest)
			return
		}

		name := strings.TrimSpace(r.FormValue("name"))
		catID, err := strconv.Atoi(r.FormValue("category_id"))
		if err != nil {
			http.Error(w, "invalid category_id", http.StatusBadRequest)
			return
		}
		desc := r.FormValue("body")

		objectKey := book.File
		file, header, err := r.FormFile("file")
		if err == nil {
			defer file.Close()
			if header.Filename != "" {
				ct := header.Header.Get("Content-Type")
				newKey, upErr := a.Storage.UploadFile(r.Context(), header.Filename, file, header.Size, ct)
				if upErr != nil {
					log.Printf("minio upload error: %v", upErr)
					http.Error(w, "failed to upload file to storage", http.StatusInternalServerError)
					return
				}
				if book.File != "" {
					if delErr := a.Storage.DeleteFile(r.Context(), book.File); delErr != nil {
						log.Printf("minio delete old file %q warning: %v", book.File, delErr)
					}
				}
				objectKey = newKey
			}
		} else if !errors.Is(err, http.ErrMissingFile) {
			http.Error(w, "invalid file upload", http.StatusBadRequest)
			return
		}

		_, err = a.DB.Exec(
			r.Context(),
			"UPDATE books SET name = $1, category_id = $2, description = $3, file = $4 WHERE id = $5",
			name, catID, desc, objectKey, id,
		)
		if err != nil {
			http.Error(w, "database error", http.StatusInternalServerError)
			return
		}

		http.Redirect(w, r, "/books", http.StatusSeeOther)
		return
	}

	categories, err := a.getAllCategories(r.Context())
	if err != nil {
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	a.render(w, r, "book/edit.html", BookFormData{
		Book:       book,
		Categories: categories,
	})
}

// DeleteBook handles GET/POST /book/delete/{id}.
func (a *App) DeleteBook(w http.ResponseWriter, r *http.Request) {
	id, err := parsePathID(r, "id")
	if err != nil {
		http.NotFound(w, r)
		return
	}

	book, err := a.getBookByID(r.Context(), id)
	if err != nil {
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}

	if r.Method == http.MethodPost {
		if _, err := a.DB.Exec(r.Context(), "DELETE FROM books WHERE id = $1", id); err != nil {
			http.Error(w, "database error", http.StatusInternalServerError)
			return
		}
		if book != nil && book.File != "" {
			if delErr := a.Storage.DeleteFile(r.Context(), book.File); delErr != nil {
				log.Printf("minio delete file %q warning: %v", book.File, delErr)
			}
		}
		http.Redirect(w, r, "/books", http.StatusSeeOther)
		return
	}

	a.render(w, r, "book/delete.html", book)
}

// ViewBook handles GET /book/view/{id}.
func (a *App) ViewBook(w http.ResponseWriter, r *http.Request) {
	id, err := parsePathID(r, "id")
	if err != nil {
		http.NotFound(w, r)
		return
	}

	book, err := a.getBookByID(r.Context(), id)
	if err != nil {
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	a.render(w, r, "book/view.html", book)
}

// ViewBookDetail streams the book's PDF file from MinIO inline.
func (a *App) ViewBookDetail(w http.ResponseWriter, r *http.Request) {
	id, err := parsePathID(r, "id")
	if err != nil {
		http.NotFound(w, r)
		return
	}

	var fileKey string
	err = a.DB.QueryRow(r.Context(), "SELECT COALESCE(file, '') FROM books WHERE id = $1", id).Scan(&fileKey)
	if errors.Is(err, pgx.ErrNoRows) || fileKey == "" {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}

	stored, err := a.Storage.GetFile(r.Context(), fileKey)
	if err != nil {
		log.Printf("get file %q error: %v", fileKey, err)
		http.NotFound(w, r)
		return
	}
	defer stored.Reader.Close()

	contentType := stored.ContentType
	if contentType == "" {
		contentType = "application/pdf"
	}
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Content-Disposition", fmt.Sprintf("inline; filename=%q", fileKey))
	if stored.Size > 0 {
		w.Header().Set("Content-Length", strconv.FormatInt(stored.Size, 10))
	}

	if _, err := io.Copy(w, stored.Reader); err != nil {
		log.Printf("stream file %q error: %v", fileKey, err)
	}
}
