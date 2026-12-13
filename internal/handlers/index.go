package handlers

import (
	"net/http"
	"strings"
)

// SearchResult represents a book search match on the home page.
type SearchResult struct {
	ID   int
	Name string
}

// Index handles GET/POST /.
func (a *App) Index(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodPost {
		search := strings.ToLower(strings.TrimSpace(r.FormValue("livebox"))) + "%"
		rows, err := a.DB.Query(
			r.Context(),
			"SELECT id, name FROM books WHERE LOWER(name) LIKE $1 ORDER BY name",
			search,
		)
		if err != nil {
			http.Error(w, "database error", http.StatusInternalServerError)
			return
		}
		defer rows.Close()

		var results []SearchResult
		for rows.Next() {
			var item SearchResult
			if err := rows.Scan(&item.ID, &item.Name); err != nil {
				http.Error(w, "database error", http.StatusInternalServerError)
				return
			}
			results = append(results, item)
		}
		a.render(w, r, "index.html", results)
		return
	}

	a.render(w, r, "index.html", nil)
}
