// Package auth is one shared password for the household and a signed cookie
// that remembers it. There are no user accounts: whoever knows the password
// is one of the hosts.
package auth

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"net/http"
	"strconv"
	"strings"
	"time"
)

const cookieName = "roulette_session"

type Guard struct {
	password string
	secret   []byte
	maxAge   time.Duration
	secure   bool
}

// New builds a guard. An empty secret means a random one: sessions then end
// when the process restarts, which is fine for a demo and survivable for real.
func New(password, secret string, maxAge time.Duration, secure bool) *Guard {
	key := []byte(secret)
	if len(key) == 0 {
		key = make([]byte, 32)
		rand.Read(key)
	}
	// Bind sessions to the password, so changing it logs everyone out.
	mac := hmac.New(sha256.New, key)
	mac.Write([]byte(password))
	return &Guard{password: password, secret: mac.Sum(nil), maxAge: maxAge, secure: secure}
}

func (g *Guard) Check(password string) bool {
	return subtle.ConstantTimeCompare([]byte(password), []byte(g.password)) == 1
}

func (g *Guard) sign(v string) string {
	mac := hmac.New(sha256.New, g.secret)
	mac.Write([]byte(v))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

// Login sets the session cookie.
func (g *Guard) Login(w http.ResponseWriter) {
	exp := strconv.FormatInt(time.Now().Add(g.maxAge).Unix(), 10)
	http.SetCookie(w, &http.Cookie{
		Name:     cookieName,
		Value:    exp + "." + g.sign(exp),
		Path:     "/",
		MaxAge:   int(g.maxAge.Seconds()),
		HttpOnly: true,
		Secure:   g.secure,
		SameSite: http.SameSiteLaxMode,
	})
}

func (g *Guard) Logout(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{Name: cookieName, Value: "", Path: "/", MaxAge: -1,
		HttpOnly: true, Secure: g.secure, SameSite: http.SameSiteLaxMode})
}

// LoggedIn reports whether the request carries a valid, unexpired session.
func (g *Guard) LoggedIn(r *http.Request) bool {
	c, err := r.Cookie(cookieName)
	if err != nil {
		return false
	}
	exp, sig, ok := strings.Cut(c.Value, ".")
	if !ok || !hmac.Equal([]byte(sig), []byte(g.sign(exp))) {
		return false
	}
	n, err := strconv.ParseInt(exp, 10, 64)
	return err == nil && time.Now().Unix() < n
}
