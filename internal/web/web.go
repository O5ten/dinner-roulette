// Package web serves the site: plain HTML forms rendered on the server, a
// little JavaScript for the spinning wheel, nothing to build.
package web

import (
	"context"
	"embed"
	"errors"
	"fmt"
	"html/template"
	"io/fs"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/O5ten/dinner-roulette/internal/auth"
	"github.com/O5ten/dinner-roulette/internal/config"
	"github.com/O5ten/dinner-roulette/internal/store"
)

//go:embed templates/*.html
var templateFS embed.FS

//go:embed static
var staticFS embed.FS

type Server struct {
	cfg   *config.Config
	rt    config.Runtime
	st    *store.Store
	guard *auth.Guard
	log   *slog.Logger
	pages map[string]*template.Template
	now   func() time.Time
}

func New(cfg *config.Config, rt config.Runtime, st *store.Store, guard *auth.Guard, log *slog.Logger) (*Server, error) {
	s := &Server{cfg: cfg, rt: rt, st: st, guard: guard, log: log, pages: map[string]*template.Template{}, now: time.Now}
	funcs := template.FuncMap{
		"longDate":  longDate,
		"shortDate": shortDate,
		"ago":       func(d string) string { return ago(d, s.today()) },
		"statusSv":  statusSv,
		"diets":     func() []store.Diet { return store.Diets },
		"statuses":  func() []string { return store.Statuses },
		"join":      strings.Join,
		"kindSv":    kindSv,
	}
	pages, err := fs.Glob(templateFS, "templates/*.html")
	if err != nil {
		return nil, err
	}
	for _, p := range pages {
		name := strings.TrimSuffix(strings.TrimPrefix(p, "templates/"), ".html")
		if name == "base" {
			continue
		}
		t, err := template.New(name).Funcs(funcs).ParseFS(templateFS, "templates/base.html", p)
		if err != nil {
			return nil, fmt.Errorf("template %s: %w", name, err)
		}
		s.pages[name] = t
	}
	return s, nil
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	static, _ := fs.Sub(staticFS, "static")
	mux.Handle("GET /static/", http.StripPrefix("/static/", http.FileServerFS(static)))
	mux.HandleFunc("GET /healthz", s.healthz)
	mux.HandleFunc("GET /login", s.loginForm)
	mux.HandleFunc("POST /login", s.login)
	mux.HandleFunc("POST /logout", s.logout)

	in := func(pattern string, h http.HandlerFunc) { mux.Handle(pattern, s.requireLogin(h)) }
	in("GET /{$}", s.index)
	in("GET /middag", s.gotoDinner)
	in("GET /middag/{date}", s.dinnerPage)
	in("POST /middag/{date}", s.saveDinner)
	in("POST /middag/{date}/snurra", s.spinDinner)
	in("POST /middag/{date}/radera", s.deleteDinner)
	in("GET /teman", s.themesPage)
	in("POST /teman", s.addTheme)
	in("POST /teman/{id}/radera", s.deleteTheme)
	in("GET /gaster", s.householdsPage)
	in("POST /gaster", s.addHousehold)
	in("GET /gaster/{id}", s.householdPage)
	in("POST /gaster/{id}", s.saveHousehold)
	in("POST /gaster/{id}/radera", s.deleteHousehold)
	in("POST /gaster/{id}/personer", s.addPerson)
	in("POST /gaster/{id}/personer/{pid}", s.savePerson)
	in("POST /gaster/{id}/personer/{pid}/radera", s.deletePerson)
	return securityHeaders(mux)
}

func securityHeaders(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "same-origin")
		h.ServeHTTP(w, r)
	})
}

func (s *Server) requireLogin(h http.HandlerFunc) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !s.guard.LoggedIn(r) {
			if r.Method == http.MethodGet {
				http.Redirect(w, r, "/login?next="+urlPath(r.URL.Path), http.StatusSeeOther)
				return
			}
			http.Error(w, "inte inloggad", http.StatusUnauthorized)
			return
		}
		h(w, r)
	})
}

// urlPath keeps only a local path, so ?next= can never send anyone off-site.
func urlPath(p string) string {
	if !strings.HasPrefix(p, "/") || strings.HasPrefix(p, "//") || strings.Contains(p, "\\") {
		return "/"
	}
	return p
}

// page is what every template gets.
type page struct {
	Title    string
	Path     string
	Site     *config.Config
	Demo     bool
	LoggedIn bool
	Flash    string
	Data     any
}

func (s *Server) render(w http.ResponseWriter, r *http.Request, name, title string, data any) {
	t, ok := s.pages[name]
	if !ok {
		http.Error(w, "no such page", http.StatusInternalServerError)
		return
	}
	p := page{Title: title, Path: r.URL.Path, Site: s.cfg, Demo: s.rt.Demo,
		LoggedIn: s.guard.LoggedIn(r), Flash: r.URL.Query().Get("ok"), Data: data}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := t.ExecuteTemplate(w, "base", p); err != nil {
		s.log.Error("render", "page", name, "err", err)
	}
}

func (s *Server) fail(w http.ResponseWriter, err error) {
	if errors.Is(err, store.ErrNotFound) {
		http.Error(w, "finns inte", http.StatusNotFound)
		return
	}
	s.log.Error("request failed", "err", err)
	http.Error(w, "något gick fel", http.StatusInternalServerError)
}

func (s *Server) back(w http.ResponseWriter, r *http.Request, to, flash string) {
	if flash != "" {
		to += "?ok=" + template.URLQueryEscaper(flash)
	}
	http.Redirect(w, r, to, http.StatusSeeOther)
}

func (s *Server) today() time.Time {
	n := s.now().In(s.cfg.Location)
	return time.Date(n.Year(), n.Month(), n.Day(), 0, 0, 0, 0, time.UTC)
}

func (s *Server) healthz(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()
	if err := s.st.Ping(ctx); err != nil {
		http.Error(w, "database: "+err.Error(), http.StatusServiceUnavailable)
		return
	}
	w.Write([]byte("ok\n"))
}

// ---------------------------------------------------------------- login ----

func (s *Server) loginForm(w http.ResponseWriter, r *http.Request) {
	if s.guard.LoggedIn(r) {
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	}
	s.render(w, r, "login", "Logga in", map[string]any{
		"Next": urlPath(r.URL.Query().Get("next")), "Failed": r.URL.Query().Has("fel"),
	})
}

func (s *Server) login(w http.ResponseWriter, r *http.Request) {
	next := urlPath(r.FormValue("next"))
	if !s.guard.Check(r.FormValue("password")) {
		time.Sleep(500 * time.Millisecond)
		http.Redirect(w, r, "/login?fel=1&next="+template.URLQueryEscaper(next), http.StatusSeeOther)
		return
	}
	s.guard.Login(w)
	http.Redirect(w, r, next, http.StatusSeeOther)
}

func (s *Server) logout(w http.ResponseWriter, r *http.Request) {
	s.guard.Logout(w)
	http.Redirect(w, r, "/login", http.StatusSeeOther)
}

// --------------------------------------------------------------- helpers ----

func pathID(r *http.Request, name string) (int64, error) {
	id, err := strconv.ParseInt(r.PathValue(name), 10, 64)
	if err != nil {
		return 0, store.ErrNotFound
	}
	return id, nil
}

func pathDate(r *http.Request) (string, error) {
	d := r.PathValue("date")
	if _, err := time.Parse(store.DateLayout, d); err != nil {
		return "", store.ErrNotFound
	}
	return d, nil
}

func trimmed(r *http.Request, k string, max int) string {
	v := strings.TrimSpace(r.FormValue(k))
	if len([]rune(v)) > max {
		v = string([]rune(v)[:max])
	}
	return v
}

var (
	monthsSv   = []string{"januari", "februari", "mars", "april", "maj", "juni", "juli", "augusti", "september", "oktober", "november", "december"}
	weekdaysSv = []string{"söndag", "måndag", "tisdag", "onsdag", "torsdag", "fredag", "lördag"}
)

func parse(d string) (time.Time, bool) {
	t, err := time.Parse(store.DateLayout, d)
	return t, err == nil
}

func longDate(d string) string {
	t, ok := parse(d)
	if !ok {
		return d
	}
	return fmt.Sprintf("%s %d %s %d", weekdaysSv[t.Weekday()], t.Day(), monthsSv[t.Month()-1], t.Year())
}

func shortDate(d string) string {
	t, ok := parse(d)
	if !ok {
		return d
	}
	return fmt.Sprintf("%d %s", t.Day(), monthsSv[t.Month()-1][:3])
}

func ago(d string, today time.Time) string {
	t, ok := parse(d)
	if !ok {
		return "aldrig"
	}
	days := int(today.Sub(t).Hours() / 24)
	switch {
	case days < 0:
		return "snart"
	case days == 0:
		return "i dag"
	case days < 14:
		return fmt.Sprintf("%d dagar sedan", days)
	case days < 60:
		return fmt.Sprintf("%d veckor sedan", days/7)
	default:
		return fmt.Sprintf("%d månader sedan", days/30)
	}
}

func statusSv(s string) string {
	switch s {
	case "idea":
		return "Idé"
	case "invited":
		return "Inbjudna"
	case "confirmed":
		return "Bekräftad"
	case "done":
		return "Ätit"
	case "cancelled":
		return "Inställd"
	}
	return s
}

func kindSv(k string) string {
	if k == "stupid" {
		return "dumt"
	}
	return "kul"
}
