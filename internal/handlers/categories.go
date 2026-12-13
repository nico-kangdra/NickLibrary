package handlers

import (
	"context"
	"errors"
	"log"
	"net/http"
	"strings"

	"github.com/jackc/pgx/v5"
)

// Category represents a book genre/category.
type Category struct {
	ID   int
	Name string
}

// CategoryBookItem represents a book listed under a category view.
type CategoryBookItem struct {
	ID           int
	Name         string
	CategoryID   int
	CategoryName string
}

// CategoryViewData holds data for /category/view/{id}.
type CategoryViewData struct {
	CategoryName string
	Books        []CategoryBookItem
}

func (a *App) getAllCategories(ctx context.Context) ([]Category, error) {
	rows, err := a.DB.Query(ctx, "SELECT id, name FROM categories ORDER BY name")
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var categories []Category
	for rows.Next() {
		var c Category
		if err := rows.Scan(&c.ID, &c.Name); err != nil {
			return nil, err
		}
		categories = append(categories, c)
	}
	return categories, rows.Err()
}

func (a *App) getCategoryByID(ctx context.Context, id int) (*Category, error) {
	var c Category
	err := a.DB.QueryRow(ctx, "SELECT id, name FROM categories WHERE id = $1", id).Scan(&c.ID, &c.Name)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &c, nil
}

// ListCategories handles GET /categories.
func (a *App) ListCategories(w http.ResponseWriter, r *http.Request) {
	categories, err := a.getAllCategories(r.Context())
	if err != nil {
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	a.render(w, r, "category/index.html", categories)
}

// CreateCategory handles GET/POST /category/create.
func (a *App) CreateCategory(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodPost {
		name := strings.TrimSpace(r.FormValue("name"))
		if _, err := a.DB.Exec(r.Context(), "INSERT INTO categories (name) VALUES ($1)", name); err != nil {
			http.Error(w, "database error", http.StatusInternalServerError)
			return
		}
		http.Redirect(w, r, "/categories", http.StatusSeeOther)
		return
	}
	a.render(w, r, "category/create.html", nil)
}

// EditCategory handles GET/POST /category/edit/{id}.
func (a *App) EditCategory(w http.ResponseWriter, r *http.Request) {
	id, err := parsePathID(r, "id")
	if err != nil {
		http.NotFound(w, r)
		return
	}

	if r.Method == http.MethodPost {
		name := strings.TrimSpace(r.FormValue("name"))
		if _, err := a.DB.Exec(r.Context(), "UPDATE categories SET name = $1 WHERE id = $2", name, id); err != nil {
			http.Error(w, "database error", http.StatusInternalServerError)
			return
		}
		http.Redirect(w, r, "/categories", http.StatusSeeOther)
		return
	}

	cat, err := a.getCategoryByID(r.Context(), id)
	if err != nil {
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	a.render(w, r, "category/edit.html", cat)
}

// DeleteCategory handles GET/POST /category/delete/{id}.
func (a *App) DeleteCategory(w http.ResponseWriter, r *http.Request) {
	id, err := parsePathID(r, "id")
	if err != nil {
		http.NotFound(w, r)
		return
	}

	if r.Method == http.MethodPost {
		// Remove associated book files from MinIO first.
		rows, err := a.DB.Query(r.Context(), "SELECT COALESCE(file, '') FROM books WHERE category_id = $1", id)
		if err == nil {
			var files []string
			for rows.Next() {
				var f string
				if scanErr := rows.Scan(&f); scanErr == nil && f != "" {
					files = append(files, f)
				}
			}
			rows.Close()
			for _, f := range files {
				if delErr := a.Storage.DeleteFile(r.Context(), f); delErr != nil {
					log.Printf("minio delete file %q warning: %v", f, delErr)
				}
			}
		}

		if _, err := a.DB.Exec(r.Context(), "DELETE FROM books WHERE category_id = $1", id); err != nil {
			http.Error(w, "database error", http.StatusInternalServerError)
			return
		}
		if _, err := a.DB.Exec(r.Context(), "DELETE FROM categories WHERE id = $1", id); err != nil {
			http.Error(w, "database error", http.StatusInternalServerError)
			return
		}
		http.Redirect(w, r, "/categories", http.StatusSeeOther)
		return
	}

	cat, err := a.getCategoryByID(r.Context(), id)
	if err != nil {
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	a.render(w, r, "category/delete.html", cat)
}

// ViewCategory handles GET/POST /category/view/{id}.
func (a *App) ViewCategory(w http.ResponseWriter, r *http.Request) {
	id, err := parsePathID(r, "id")
	if err != nil {
		http.NotFound(w, r)
		return
	}

	rows, err := a.DB.Query(
		r.Context(),
		`SELECT bk.id, bk.name, bk.category_id, ct.name
		 FROM books bk
		 JOIN categories ct ON bk.category_id = ct.id
		 WHERE bk.category_id = $1
		 ORDER BY bk.name`,
		id,
	)
	if err != nil {
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	defer rows.Close()

	var data CategoryViewData
	for rows.Next() {
		var item CategoryBookItem
		if err := rows.Scan(&item.ID, &item.Name, &item.CategoryID, &item.CategoryName); err != nil {
			http.Error(w, "database error", http.StatusInternalServerError)
			return
		}
		data.CategoryName = item.CategoryName
		data.Books = append(data.Books, item)
	}

	a.render(w, r, "category/view.html", data)
}
