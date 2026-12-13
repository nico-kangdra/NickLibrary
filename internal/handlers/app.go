package handlers

import (
	"crypto/md5"
	"encoding/hex"
	"fmt"
	"html/template"
	"log"
	"net/http"
	"path/filepath"
	"strconv"

	"github.com/gorilla/sessions"
	"github.com/jackc/pgx/v5/pgxpool"

	"nicklibrary/internal/storage"
)

const sessionName = "nicklibrary_session"

// SessionUser represents the authenticated user stored in the cookie session.
type SessionUser struct {
	UserID   int
	Username string
	Type     string
	Name     string
}

// TemplateData is the shared data envelope passed to all HTML templates.
type TemplateData struct {
	Session *SessionUser
	Flashes []string
	Data    any
}

// App holds shared dependencies for HTTP handlers.
type App struct {
	DB        *pgxpool.Pool
	Storage   storage.FileStorage
	Store     *sessions.CookieStore
	Templates map[string]*template.Template
}

// NewApp initializes template cache and cookie session store.
func NewApp(db *pgxpool.Pool, store storage.FileStorage, secretKey, templatesDir string) (*App, error) {
	cookieStore := sessions.NewCookieStore([]byte(secretKey))
	cookieStore.Options = &sessions.Options{
		Path:     "/",
		MaxAge:   900, // 15 minutes, matching Flask permanent_session_lifetime
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	}

	pages := []string{
		"index.html",
		"login.html",
		"register.html",
		"book/index.html",
		"book/create.html",
		"book/edit.html",
		"book/delete.html",
		"book/view.html",
		"category/index.html",
		"category/create.html",
		"category/edit.html",
		"category/delete.html",
		"category/view.html",
		"users/index.html",
		"users/edit.html",
		"users/delete.html",
	}

	basePath := filepath.Join(templatesDir, "base.html")
	tmpls := make(map[string]*template.Template, len(pages))
	for _, p := range pages {
		t, err := template.ParseFiles(basePath, filepath.Join(templatesDir, p))
		if err != nil {
			return nil, fmt.Errorf("parse template %s: %w", p, err)
		}
		tmpls[p] = t
	}

	return &App{
		DB:        db,
		Storage:   store,
		Store:     cookieStore,
		Templates: tmpls,
	}, nil
}

func (a *App) getSession(r *http.Request) (*sessions.Session, error) {
	return a.Store.Get(r, sessionName)
}

func (a *App) getSessionUser(r *http.Request) *SessionUser {
	sess, err := a.getSession(r)
	if err != nil {
		return nil
	}
	username, ok := sess.Values["username"].(string)
	if !ok || username == "" {
		return nil
	}
	uid, _ := sess.Values["user_id"].(int)
	utype, _ := sess.Values["type"].(string)
	uname, _ := sess.Values["name"].(string)
	return &SessionUser{
		UserID:   uid,
		Username: username,
		Type:     utype,
		Name:     uname,
	}
}

func (a *App) addFlash(w http.ResponseWriter, r *http.Request, msg string) {
	sess, err := a.getSession(r)
	if err != nil {
		return
	}
	sess.AddFlash(msg)
	_ = sess.Save(r, w)
}

func (a *App) popFlashes(w http.ResponseWriter, r *http.Request) []string {
	sess, err := a.getSession(r)
	if err != nil {
		return nil
	}
	raw := sess.Flashes()
	if len(raw) == 0 {
		return nil
	}
	_ = sess.Save(r, w)
	flashes := make([]string, 0, len(raw))
	for _, item := range raw {
		if s, ok := item.(string); ok {
			flashes = append(flashes, s)
		}
	}
	return flashes
}

func (a *App) render(w http.ResponseWriter, r *http.Request, name string, data any) {
	t, ok := a.Templates[name]
	if !ok {
		http.Error(w, "template not found", http.StatusInternalServerError)
		return
	}

	td := TemplateData{
		Session: a.getSessionUser(r),
		Flashes: a.popFlashes(w, r),
		Data:    data,
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := t.ExecuteTemplate(w, "base.html", td); err != nil {
		log.Printf("render %s error: %v", name, err)
		http.Error(w, "internal server error", http.StatusInternalServerError)
	}
}

func md5Hash(s string) string {
	sum := md5.Sum([]byte(s))
	return hex.EncodeToString(sum[:])
}

func parsePathID(r *http.Request, param string) (int, error) {
	return strconv.Atoi(r.PathValue(param))
}
