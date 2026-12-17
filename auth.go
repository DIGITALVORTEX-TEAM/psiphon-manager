package main

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"golang.org/x/crypto/argon2"
	"net/http"
	"sync"
	"time"
)

func random() string            { var b [24]byte; rand.Read(b[:]); return hex.EncodeToString(b[:]) }
func digest(s string) string    { b := sha256.Sum256([]byte(s)); return hex.EncodeToString(b[:]) }
func derive(p, s string) []byte { return argon2.IDKey([]byte(p), []byte(s), 3, 64*1024, 2, 32) }
func setAdmin(name, password string) error {
	salt := random()
	_, e := db.Exec("INSERT OR REPLACE INTO admin VALUES(1,?,?,?)", name, salt, derive(password, salt))
	if e == nil {
		sessions.Clear()
		_, e = db.Exec("DELETE FROM tokens")
	}
	return e
}

var sessions sync.Map

type session struct {
	csrf  string
	until time.Time
}

var authMu sync.Mutex
var attempts []time.Time

func checkPassword(name, password string) bool {
	now := time.Now()
	for len(attempts) > 0 && now.Sub(attempts[0]) > time.Minute {
		attempts = attempts[1:]
	}
	if len(attempts) >= 10 {
		return false
	}
	attempts = append(attempts, now)
	var user, salt string
	var hash []byte
	return db.QueryRow("SELECT name,salt,hash FROM admin").Scan(&user, &salt, &hash) == nil && subtle.ConstantTimeCompare(hash, derive(password, salt)) == 1 && name == user
}
func login(w http.ResponseWriter, r *http.Request, in Input) {
	authMu.Lock()
	defer authMu.Unlock()
	if !checkPassword(in.Name, in.Password) {
		event("audit", "login rejected")
		http.Error(w, "invalid login or rate limit", 401)
		return
	}
	sessions.Range(func(k, v any) bool {
		if time.Now().After(v.(session).until) {
			sessions.Delete(k)
		}
		return true
	})
	key := random()
	s := session{random(), time.Now().Add(8 * time.Hour)}
	sessions.Store(digest(key), s)
	http.SetCookie(w, &http.Cookie{Name: "pm", Value: key, Path: "/", HttpOnly: true, Secure: r.TLS != nil, SameSite: http.SameSiteStrictMode, MaxAge: 28800})
	event("audit", "admin login")
	send(w, Config{"csrf": s.csrf})
}
func authorize(r *http.Request) (string, string) {
	if h := r.Header.Get("Authorization"); len(h) > 7 && h[:7] == "Bearer " {
		var scope string
		db.QueryRow("SELECT scope FROM tokens WHERE hash=? AND expires>unixepoch()", digest(h[7:])).Scan(&scope)
		return scope, ""
	}
	c, e := r.Cookie("pm")
	if e != nil {
		return "", ""
	}
	v, ok := sessions.Load(digest(c.Value))
	if !ok {
		return "", ""
	}
	s := v.(session)
	if time.Now().After(s.until) || r.Method != "GET" && r.Header.Get("X-CSRF") != s.csrf {
		return "", ""
	}
	return "admin", s.csrf
}
