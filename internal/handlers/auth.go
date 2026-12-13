package handlers

import (
	"errors"
	"net/http"
	"strings"

	"github.com/jackc/pgx/v5"
)

// Register handles GET/POST /register.
func (a *App) Register(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodPost {
		username := strings.TrimSpace(r.FormValue("Rusername"))
		password := md5Hash(r.FormValue("Rpassword"))
		name := strings.TrimSpace(r.FormValue("Rname"))
		passwordCon := md5Hash(r.FormValue("passwordcon"))

		var existing string
		err := a.DB.QueryRow(r.Context(), "SELECT username FROM users WHERE username = $1", username).Scan(&existing)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			http.Error(w, "database error", http.StatusInternalServerError)
			return
		}

		if existing != "" {
			a.addFlash(w, r, "Username already taken")
		} else if password != passwordCon {
			a.addFlash(w, r, "Password must match")
		} else {
			userType := "user"
			if strings.EqualFold(username, "admin") {
				userType = "admin"
			}
			_, err := a.DB.Exec(
				r.Context(),
				"INSERT INTO users (username, password, name, type) VALUES ($1, $2, $3, $4)",
				username, password, name, userType,
			)
			if err != nil {
				http.Error(w, "failed to create user", http.StatusInternalServerError)
				return
			}
			http.Redirect(w, r, "/login", http.StatusSeeOther)
			return
		}
	}

	a.render(w, r, "register.html", nil)
}

// Login handles GET/POST /login.
func (a *App) Login(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodPost {
		username := strings.TrimSpace(r.FormValue("username"))
		password := md5Hash(r.FormValue("password"))

		var id int
		var uname, utype, name string
		err := a.DB.QueryRow(
			r.Context(),
			"SELECT id, username, type, name FROM users WHERE username = $1 AND password = $2",
			username, password,
		).Scan(&id, &uname, &utype, &name)

		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				a.addFlash(w, r, "Wrong credentials. No user found")
			} else {
				http.Error(w, "database error", http.StatusInternalServerError)
				return
			}
		} else {
			sess, _ := a.getSession(r)
			sess.Values = map[any]any{
				"user_id":  id,
				"username": uname,
				"type":     utype,
				"name":     name,
			}
			if err := sess.Save(r, w); err != nil {
				http.Error(w, "session error", http.StatusInternalServerError)
				return
			}
			http.Redirect(w, r, "/", http.StatusSeeOther)
			return
		}
	}

	a.render(w, r, "login.html", nil)
}

// Logout handles GET /logout.
func (a *App) Logout(w http.ResponseWriter, r *http.Request) {
	sess, err := a.getSession(r)
	if err == nil {
		sess.Values = map[any]any{}
		sess.Options.MaxAge = -1
		_ = sess.Save(r, w)
	}
	http.Redirect(w, r, "/login", http.StatusSeeOther)
}
