package main

import (
	"database/sql"
	"embed"
	"fmt"
	_ "github.com/ncruces/go-sqlite3/driver"
	_ "github.com/ncruces/go-sqlite3/embed"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"strconv"
	"time"
)

//go:embed dist schema.sql
var assets embed.FS
var db *sql.DB

func must(err error) {
	if err != nil {
		log.Fatal(err)
	}
}
func openDB() {
	var err error
	db, err = sql.Open("sqlite3", "file:manager.db?_pragma=busy_timeout(10000)&_pragma=journal_mode(WAL)")
	must(err)
	db.SetMaxOpenConns(1)
	s, _ := assets.ReadFile("schema.sql")
	_, err = db.Exec(string(s))
	must(err)
}
func event(code, msg string) {
	if _, e := db.Exec("INSERT INTO events(code,event) VALUES(?,?)", code, msg); e != nil {
		log.Print("event write failed")
	}
}
func limit(key string, d, max int) int {
	v, _ := strconv.Atoi(os.Getenv(key))
	if v > 0 && v <= max {
		return v
	}
	return d
}
func main() {
	if len(os.Args) < 2 || os.Args[1] == "worker" && len(os.Args) != 3 {
		log.Fatal("command or region missing")
	}
	openDB()
	switch os.Args[1] {
	case "reset":
		p := random()
		must(setAdmin("admin", p))
		fmt.Println("Username: admin\nPassword:", p)
	case "list":
		for _, r := range regions() {
			fmt.Println(r.Code, r.Port, r.Enabled)
		}
	case "worker":
		worker(os.Args[2])
	case "serve":
		addr := os.Getenv("LISTEN")
		if addr == "" {
			addr = "127.0.0.1:8443"
		}
		host, _, e := net.SplitHostPort(addr)
		must(e)
		tls := os.Getenv("TLS_CERT") != ""
		if !tls && !net.ParseIP(host).IsLoopback() {
			if os.Getenv("ALLOW_PUBLIC_HTTP") != "1" {
				log.Fatal("public HTTP disabled; configure HTTPS or explicitly opt in")
			}
			log.Print("WARNING: public HTTP enabled, traffic is unencrypted")
		}
		go monitor()
		s := http.Server{Addr: addr, Handler: handler(), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 20 * time.Second, IdleTimeout: 60 * time.Second, WriteTimeout: 12 * time.Minute, MaxHeaderBytes: 16384}
		if tls {
			log.Fatal(s.ListenAndServeTLS(os.Getenv("TLS_CERT"), os.Getenv("TLS_KEY")))
		}
		log.Fatal(s.ListenAndServe())
	default:
		log.Fatal("usage: manager serve|worker REGION|list|reset")
	}
}
func handler() http.Handler {
	m := http.NewServeMux()
	d, _ := fs.Sub(assets, "dist")
	m.Handle("/", http.FileServer(http.FS(d)))
	m.HandleFunc("/api/", api)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Security-Policy", "default-src 'self'; style-src 'self' 'unsafe-inline'; frame-ancestors 'none'; base-uri 'none'; object-src 'none'")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Cache-Control", "no-store")
		m.ServeHTTP(w, r)
	})
}
