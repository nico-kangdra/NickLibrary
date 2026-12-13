package handlers

import (
	"errors"
	"net/http"

	"github.com/jackc/pgx/v5"
)

// UserProfile represents user account details for user management templates.
type UserProfile struct {
	ID       int
	Username string
	Type     string
	Name     string
}

// UserManage handles GET /user.
func (a *App) UserManage(w http.ResponseWriter, r *http.Request) {
	su := a.getSessionUser(r)
	if su == nil {
		http.Redirect(w, r, "/login", http.StatusSeeOther)
		return
	}

	var u UserProfile
	err := a.DB.QueryRow(
		r.Context(),
		"SELECT id, username, type, name FROM users WHERE id = $1",
		su.UserID,
	).Scan(&u.ID, &u.Username, &u.Type, &u.Name)
	if errors.Is(err, pgx.ErrNoRows) {
		a.render(w, r, "users/index.html", nil)
		return
	}
	if err != nil {
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}

	a.render(w, r, "users/index.html", &u)
}

// EditUser handles GET/POST /user/edit/{id}.
func (a *App) EditUser(w http.ResponseWriter, r *http.Request) {
	id, err := parsePathID(r, "id")
	if err != nil {
		http.NotFound(w, r)
		return
	}

	var u UserProfile
	var currentHash string
	err = a.DB.QueryRow(
		r.Context(),
		"SELECT id, username, type, password FROM users WHERE id = $1",
		id,
	).Scan(&u.ID, &u.Username, &u.Type, &currentHash)
	if errors.Is(err, pgx.ErrNoRows) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}

	if r.Method == http.MethodPost {
		newPass := md5Hash(r.FormValue("Rpassword"))
		passCon := md5Hash(r.FormValue("passwordcon"))
		pwNow := md5Hash(r.FormValue("pwnow"))

		if pwNow != currentHash {
			a.addFlash(w, r, "Current Password is Wrong")
		} else if newPass != passCon {
			a.addFlash(w, r, "Password must match")
		} else {
			if _, err := a.DB.Exec(r.Context(), "UPDATE users SET password = $1 WHERE id = $2", newPass, u.ID); err != nil {
				http.Error(w, "database error", http.StatusInternalServerError)
				return
			}
			http.Redirect(w, r, "/", http.StatusSeeOther)
			return
		}
	}

	a.render(w, r, "users/edit.html", &u)
}

// DeleteUser handles GET/POST /user/delete/{id}.
func (a *App) DeleteUser(w http.ResponseWriter, r *http.Request) {
	id, err := parsePathID(r, "id")
	if err != nil {
		http.NotFound(w, r)
		return
	}

	var u UserProfile
	err = a.DB.QueryRow(
		r.Context(),
		"SELECT id, username, type FROM users WHERE id = $1",
		id,
	).Scan(&u.ID, &u.Username, &u.Type)
	if errors.Is(err, pgx.ErrNoRows) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}

	if r.Method == http.MethodPost {
		if _, err := a.DB.Exec(r.Context(), "DELETE FROM users WHERE id = $1", u.ID); err != nil {
			http.Error(w, "database error", http.StatusInternalServerError)
			return
		}
		sess, sessErr := a.getSession(r)
		if sessErr == nil {
			sess.Values = map[any]any{}
			sess.Options.MaxAge = -1
			_ = sess.Save(r, w)
		}
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	}

	a.render(w, r, "users/delete.html", &u)
}
