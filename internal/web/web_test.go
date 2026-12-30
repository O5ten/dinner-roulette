package web

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/O5ten/dinner-roulette/internal/auth"
	"github.com/O5ten/dinner-roulette/internal/config"
	"github.com/O5ten/dinner-roulette/internal/demo"
	"github.com/O5ten/dinner-roulette/internal/store"
)

func newSite(t *testing.T) (*httptest.Server, *http.Client) {
	t.Helper()
	cfgPath := filepath.Join(t.TempDir(), "config.yaml")
	os.WriteFile(cfgPath, []byte("site:\n  title: Test\n"), 0o644)
	cfg, err := config.Load(cfgPath)
	if err != nil {
		t.Fatal(err)
	}
	st, err := store.Open(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	now := time.Date(2026, 12, 31, 12, 0, 0, 0, cfg.Location)
	if err := demo.Seed(context.Background(), st, now, cfg.Day); err != nil {
		t.Fatal(err)
	}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	s, err := New(cfg, config.Runtime{Demo: true}, st, auth.New("pw", "", time.Hour, false), log)
	if err != nil {
		t.Fatal(err)
	}
	s.now = func() time.Time { return now }
	srv := httptest.NewServer(s.Handler())
	t.Cleanup(srv.Close)
	jar, _ := cookiejar.New(nil)
	c := &http.Client{Jar: jar, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	return srv, c
}

func get(t *testing.T, c *http.Client, u string) (int, string) {
	t.Helper()
	res, err := c.Get(u)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	return res.StatusCode, string(b)
}

func login(t *testing.T, srv *httptest.Server, c *http.Client, pw, next string) *http.Response {
	t.Helper()
	res, err := c.PostForm(srv.URL+"/login", url.Values{"password": {pw}, "next": {next}})
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	return res
}

func TestPagesNeedLogin(t *testing.T) {
	srv, c := newSite(t)
	if code, _ := get(t, c, srv.URL+"/healthz"); code != 200 {
		t.Fatalf("healthz = %d", code)
	}
	res, _ := c.Get(srv.URL + "/teman")
	if res.StatusCode != http.StatusSeeOther || !strings.HasPrefix(res.Header.Get("Location"), "/login") {
		t.Fatalf("anonymous /teman = %d %s", res.StatusCode, res.Header.Get("Location"))
	}
	if res := login(t, srv, c, "wrong", "/"); !strings.Contains(res.Header.Get("Location"), "fel=1") {
		t.Fatalf("wrong password went to %s", res.Header.Get("Location"))
	}
	// next= is never allowed to leave the site.
	if res := login(t, srv, c, "pw", "//evil.example"); res.Header.Get("Location") != "/" {
		t.Fatalf("login redirected to %q", res.Header.Get("Location"))
	}
}

func TestEveryPageRenders(t *testing.T) {
	srv, c := newSite(t)
	login(t, srv, c, "pw", "/")
	for _, p := range []string{"/", "/?ar=2025", "/teman", "/teman?typ=stupid", "/gaster", "/gaster/1",
		"/middag/2027-01-02", "/middag/2030-05-04"} {
		code, body := get(t, c, srv.URL+p)
		if code != 200 || !strings.Contains(body, "</html>") {
			t.Errorf("%s = %d, complete page: %v", p, code, strings.Contains(body, "</html>"))
		}
	}
	if code, _ := get(t, c, srv.URL+"/middag/not-a-date"); code != 404 {
		t.Errorf("bad date = %d", code)
	}
	_, body := get(t, c, srv.URL+"/middag/2027-01-02")
	for _, want := range []string{"Glutenfri", "Sara", "Celiaki"} {
		if !strings.Contains(body, want) {
			t.Errorf("dinner page does not mention %q", want)
		}
	}
}

func TestPlanAndSpin(t *testing.T) {
	srv, c := newSite(t)
	login(t, srv, c, "pw", "/")
	res, err := c.PostForm(srv.URL+"/middag/2027-03-06", url.Values{
		"status": {"invited"}, "guest": {"1", "4"}, "menu": {"Soppa"}})
	if err != nil || res.StatusCode != http.StatusSeeOther {
		t.Fatalf("save: %v %v", res, err)
	}
	_, body := get(t, c, srv.URL+"/middag/2027-03-06")
	if !strings.Contains(body, "Soppa") || !strings.Contains(body, `value="1" checked`) {
		t.Fatal("saved dinner did not come back")
	}
	res, _ = c.PostForm(srv.URL+"/middag/2027-03-06/snurra", url.Values{"kind": {"stupid"}})
	if !strings.Contains(res.Header.Get("Location"), "snurrat") {
		t.Fatalf("spin went to %s", res.Header.Get("Location"))
	}
	_, body = get(t, c, srv.URL+"/middag/2027-03-06")
	if !strings.Contains(body, "kind-stupid") || !strings.Contains(body, "Soppa") {
		t.Fatal("spin did not set a stupid theme, or lost the menu")
	}
}

func TestDietsOnAPerson(t *testing.T) {
	srv, c := newSite(t)
	login(t, srv, c, "pw", "/")
	res, _ := c.PostForm(srv.URL+"/gaster", url.Values{"name": {"Nya grannar"}})
	loc := res.Header.Get("Location")
	loc = loc[:strings.Index(loc, "?")]
	c.PostForm(srv.URL+loc+"/personer", url.Values{"name": {"Greta"}, "diet": {"vegan", "sesame"}, "diet_note": {"inga svampar"}})
	_, body := get(t, c, srv.URL+loc)
	if !strings.Contains(body, `value="vegan" checked`) || !strings.Contains(body, "inga svampar") {
		t.Fatal("the person's diet was not stored")
	}
}
