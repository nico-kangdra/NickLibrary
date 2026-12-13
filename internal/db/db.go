package db

import (
	"bytes"
	"context"
	"crypto/md5"
	"encoding/hex"
	"fmt"
	"os"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"nicklibrary/internal/storage"
)

// Connect creates a PostgreSQL connection pool for Supabase/PostgreSQL.
func Connect(ctx context.Context, databaseURL string) (*pgxpool.Pool, error) {
	if databaseURL == "" {
		return nil, fmt.Errorf("DATABASE_URL is required")
	}

	cfg, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		return nil, fmt.Errorf("parse DATABASE_URL: %w", err)
	}

	// Simple protocol avoids prepared statement issues with connection poolers (e.g. Supabase PgBouncer).
	cfg.ConnConfig.DefaultQueryExecMode = pgx.QueryExecModeSimpleProtocol

	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("create pgx pool: %w", err)
	}

	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("ping database: %w", err)
	}

	return pool, nil
}

// InitializeDatabase executes init.sql statements idempotently on startup.
func InitializeDatabase(ctx context.Context, pool *pgxpool.Pool, initSQLPath string) error {
	raw, err := os.ReadFile(initSQLPath)
	if err != nil {
		return fmt.Errorf("read %s: %w", initSQLPath, err)
	}

	for _, stmt := range strings.Split(string(raw), ";") {
		stmt = strings.TrimSpace(stmt)
		if stmt == "" {
			continue
		}
		if _, err := pool.Exec(ctx, stmt); err != nil {
			return fmt.Errorf("execute init statement: %w", err)
		}
	}

	return nil
}

// SeedDatabase ensures the configured admin account exists and seeds sample categories/books with PDFs.
func SeedDatabase(ctx context.Context, pool *pgxpool.Pool, fileStore storage.FileStorage, adminUsername, adminPassword, adminName string) error {
	if adminUsername != "" && adminPassword != "" {
		sum := md5.Sum([]byte(adminPassword))
		passHash := hex.EncodeToString(sum[:])
		if adminName == "" {
			adminName = "Administrator"
		}
		_, err := pool.Exec(
			ctx,
			`INSERT INTO users (username, name, type, password)
			 VALUES ($1, $2, 'admin', $3)
			 ON CONFLICT (username) DO UPDATE
			 SET password = EXCLUDED.password, name = EXCLUDED.name, type = 'admin'`,
			adminUsername, adminName, passHash,
		)
		if err != nil {
			return fmt.Errorf("seed admin user: %w", err)
		}
	}

	var catCount int
	if err := pool.QueryRow(ctx, "SELECT COUNT(*) FROM categories").Scan(&catCount); err != nil {
		return fmt.Errorf("count categories: %w", err)
	}
	if catCount == 0 {
		sampleCategories := []string{"Programming", "Fiction", "Science", "History"}
		for _, name := range sampleCategories {
			if _, err := pool.Exec(ctx, "INSERT INTO categories (name) VALUES ($1)", name); err != nil {
				return fmt.Errorf("seed category %q: %w", name, err)
			}
		}
	}

	var bookCount int
	if err := pool.QueryRow(ctx, "SELECT COUNT(*) FROM books").Scan(&bookCount); err != nil {
		return fmt.Errorf("count books: %w", err)
	}
	if bookCount == 0 {
		catIDs := make(map[string]int)
		rows, err := pool.Query(ctx, "SELECT id, name FROM categories")
		if err != nil {
			return fmt.Errorf("fetch categories for seeding: %w", err)
		}
		for rows.Next() {
			var id int
			var name string
			if scanErr := rows.Scan(&id, &name); scanErr == nil {
				catIDs[name] = id
			}
		}
		rows.Close()

		type seedBook struct {
			Name     string
			Category string
			Desc     string
		}
		sampleBooks := []seedBook{
			{Name: "The Go Programming Language", Category: "Programming", Desc: "Comprehensive guide to idiomatic Go programming."},
			{Name: "Clean Code", Category: "Programming", Desc: "Handbook of agile software craftsmanship."},
			{Name: "Dune", Category: "Fiction", Desc: "Classic science fiction novel set on Arrakis."},
			{Name: "A Brief History of Time", Category: "Science", Desc: "Cosmology and black holes explained for general readers."},
			{Name: "Sapiens", Category: "History", Desc: "A brief history of humankind from Stone Age to modern era."},
		}

		for _, b := range sampleBooks {
			catID, ok := catIDs[b.Category]
			if !ok {
				for _, anyID := range catIDs {
					catID = anyID
					ok = true
					break
				}
			}
			if !ok {
				continue
			}
			if _, err := pool.Exec(
				ctx,
				"INSERT INTO books (name, category_id, description, file) VALUES ($1, $2, $3, '')",
				b.Name, catID, b.Desc,
			); err != nil {
				return fmt.Errorf("seed book %q: %w", b.Name, err)
			}
		}
	}

	// Attach a generated sample PDF to any book that does not yet have a file.
	if fileStore != nil {
		rows, err := pool.Query(ctx, "SELECT id, name, COALESCE(description, '') FROM books WHERE COALESCE(file, '') = ''")
		if err != nil {
			return fmt.Errorf("query books missing pdf: %w", err)
		}
		type missingBook struct {
			ID   int
			Name string
			Desc string
		}
		var missing []missingBook
		for rows.Next() {
			var mb missingBook
			if scanErr := rows.Scan(&mb.ID, &mb.Name, &mb.Desc); scanErr == nil {
				missing = append(missing, mb)
			}
		}
		rows.Close()

		for _, mb := range missing {
			pdfBytes := buildSamplePDF(mb.Name, mb.Desc)
			filename := strings.ToLower(strings.ReplaceAll(mb.Name, " ", "_")) + ".pdf"
			key, upErr := fileStore.UploadFile(ctx, filename, bytes.NewReader(pdfBytes), int64(len(pdfBytes)), "application/pdf")
			if upErr != nil {
				return fmt.Errorf("upload sample pdf for %q: %w", mb.Name, upErr)
			}
			if _, err := pool.Exec(ctx, "UPDATE books SET file = $1 WHERE id = $2", key, mb.ID); err != nil {
				return fmt.Errorf("update book %d file: %w", mb.ID, err)
			}
		}
	}

	return nil
}

// buildSamplePDF creates a minimal valid PDF 1.4 document containing the book title and description.
func buildSamplePDF(title, description string) []byte {
	esc := func(s string) string {
		s = strings.ReplaceAll(s, `\`, `\\`)
		s = strings.ReplaceAll(s, `(`, `\(`)
		s = strings.ReplaceAll(s, `)`, `\)`)
		return s
	}

	stream := fmt.Sprintf("BT\n/F1 20 Tf\n72 720 Td\n(%s) Tj\n/F1 12 Tf\n0 -30 Td\n(%s) Tj\nET\n", esc(title), esc(description))
	objects := []string{
		"1 0 obj\n<< /Type /Catalog /Pages 2 0 R >>\nendobj\n",
		"2 0 obj\n<< /Type /Pages /Kids [3 0 R] /Count 1 >>\nendobj\n",
		"3 0 obj\n<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Contents 4 0 R /Resources << /Font << /F1 5 0 R >> >> >>\nendobj\n",
		fmt.Sprintf("4 0 obj\n<< /Length %d >>\nstream\n%sendstream\nendobj\n", len(stream), stream),
		"5 0 obj\n<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>\nendobj\n",
	}

	var buf bytes.Buffer
	buf.WriteString("%PDF-1.4\n")
	offsets := make([]int, len(objects)+1)
	for i, obj := range objects {
		offsets[i+1] = buf.Len()
		buf.WriteString(obj)
	}

	xrefPos := buf.Len()
	buf.WriteString(fmt.Sprintf("xref\n0 %d\n0000000000 65535 f \n", len(objects)+1))
	for i := 1; i <= len(objects); i++ {
		buf.WriteString(fmt.Sprintf("%010d 00000 n \n", offsets[i]))
	}
	buf.WriteString(fmt.Sprintf("trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(objects)+1, xrefPos))
	return buf.Bytes()
}
