package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"regexp"
	"strings"
	"sync"
	"time"
)

type Input struct {
	Name, Password, Current, Scope, Action string
	Codes                                  []string
	Port                                   int
	Config                                 Config
}

var adminName = regexp.MustCompile("^[A-Za-z0-9_.-]{1,64}$")
var hostname = regexp.MustCompile("^[a-zA-Z0-9][a-zA-Z0-9.-]{0,252}$")
var operations sync.Mutex

func send(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(v)
}
func api(w http.ResponseWriter, r *http.Request) {
	path := strings.TrimPrefix(r.URL.Path, "/api/")
	var in Input
	post := r.Method == "POST"
	if post {
		scheme := "http"
		if r.TLS != nil {
			scheme = "https"
		}
		if o := r.Header.Get("Origin"); o != "" && o != scheme+"://"+r.Host {
			http.Error(w, "origin", 403)
			return
		}
		if r.Header.Get("Content-Type") != "application/json" || json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<20)).Decode(&in) != nil {
			http.Error(w, "invalid JSON", 400)
			return
		}
		if path == "login" {
			login(w, r, in)
			return
		}
	} else if r.Method != "GET" {
		http.Error(w, "method", 405)
		return
	}
	scope, csrf := authorize(r)
	if scope == "" {
		http.Error(w, "authentication required", 401)
		return
	}
	if scope != "admin" && (post && (path != "control" || scope != "operate") || path == "audit") {
		http.Error(w, "scope", 403)
		return
	}
	q := r.URL.Query()
	if !post {
		switch path {
		case "stats", "regions", "active":
			rs := regions()
			if path == "regions" {
				send(w, rs)
				return
			}
			if path == "active" {
				active := []Region{}
				for _, v := range rs {
					if v.Healthy {
						active = append(active, v)
					}
				}
				send(w, active)
				return
			}
			cpu, ram := usage()
			_, e := os.Stat("base.json")
			send(w, Config{"regions": rs, "cpu": cpu, "ram": ram, "csrf": csrf, "configured": e == nil, "now": time.Now().Unix()})
		case "logs", "audit":
			code := q.Get("code")
			if path == "audit" {
				code = "audit"
			} else if !valid.MatchString(code) {
				http.Error(w, "region required", 400)
				return
			}
			rs, e := db.Query("SELECT stamp,event FROM events WHERE code=? ORDER BY id DESC LIMIT 100", code)
			if e != nil {
				http.Error(w, "database", 500)
				return
			}
			defer rs.Close()
			out := []string{}
			for rs.Next() {
				var t, m string
				rs.Scan(&t, &m)
				out = append(out, t+" UTC  "+m)
			}
			send(w, out)
		case "export":
			host, prefix := q.Get("host"), q.Get("prefix")
			if host == "" {
				host = "127.0.0.1"
			}
			if prefix == "" {
				prefix = "psiphon-"
			}
			if !hostname.MatchString(host) || !adminName.MatchString(prefix) {
				http.Error(w, "invalid host or prefix", 400)
				return
			}
			list := []Config{}
			rules := []Config{}
			urls := []string{}
			for _, v := range regions() {
				if !v.Healthy || q.Get("code") != "" && q.Get("code") != v.Code {
					continue
				}
				tag := prefix + v.Code
				list = append(list, Config{"tag": tag, "protocol": "socks", "settings": Config{"servers": []Config{{"address": host, "port": v.Port}}}})
				rules = append(rules, Config{"type": "field", "inboundTag": []string{"in-" + v.Code}, "outboundTag": tag})
				urls = append(urls, fmt.Sprintf("socks5://%s:%d", host, v.Port))
			}
			send(w, Config{"outbounds": list, "routing": Config{"rules": rules}, "urls": urls})
		default:
			http.NotFound(w, r)
		}
		return
	}
	switch path {
	case "logout":
		if c, e := r.Cookie("pm"); e == nil {
			sessions.Delete(digest(c.Value))
		}
	case "credentials":
		authMu.Lock()
		defer authMu.Unlock()
		var user string
		db.QueryRow("SELECT name FROM admin").Scan(&user)
		if !adminName.MatchString(in.Name) || len(in.Password) < 14 || !checkPassword(user, in.Current) || setAdmin(in.Name, in.Password) != nil {
			http.Error(w, "check credentials, username and password length", 400)
			return
		}
	case "token":
		if in.Scope != "read" && in.Scope != "operate" {
			http.Error(w, "bad scope", 400)
			return
		}
		key := random()
		if _, e := db.Exec("INSERT INTO tokens VALUES(?,?,unixepoch()+2592000)", digest(key), in.Scope); e != nil {
			http.Error(w, "database", 500)
			return
		}
		event("audit", "issued "+in.Scope+" token")
		send(w, Config{"token": key})
		return
	case "revoke":
		if _, e := db.Exec("DELETE FROM tokens"); e != nil {
			http.Error(w, "database", 500)
			return
		}
	case "discover", "control":
		if !operations.TryLock() {
			http.Error(w, "operation in progress", 409)
			return
		}
		defer operations.Unlock()
		if path == "discover" {
			event("audit", "discovery requested")
			if discover(in.Config) != nil {
				http.Error(w, "Check Core configuration, network and timeout. Stop all before replacing config.", 422)
				return
			}
		} else {
			if len(in.Codes) == 0 || len(in.Codes) > 676 || !regexp.MustCompile("^(start|stop|restart|test|port)$").MatchString(in.Action) {
				http.Error(w, "invalid control", 400)
				return
			}
			var wg sync.WaitGroup
			var mu sync.Mutex
			failed := []string{}
			for _, code := range in.Codes {
				if !valid.MatchString(code) {
					http.Error(w, "invalid region", 400)
					return
				}
			}
			for _, code := range in.Codes {
				wg.Go(func() {
					e := change(code, in.Action, in.Port)
					msg := scope + " " + in.Action + " " + code
					if e != nil {
						mu.Lock()
						failed = append(failed, code)
						mu.Unlock()
						msg += " failed"
					}
					event("audit", msg)
				})
			}
			wg.Wait()
			if len(failed) > 0 {
				http.Error(w, "Operation failed for "+strings.Join(failed, ", ")+". Check port, service and exit country.", 409)
				return
			}
		}
	default:
		http.NotFound(w, r)
		return
	}
	event("audit", path)
	send(w, Config{"ok": true})
}

var statsMu sync.Mutex
var lastTotal, lastIdle float64

func usage() (float64, float64) {
	statsMu.Lock()
	defer statsMu.Unlock()
	b, _ := os.ReadFile("/proc/stat")
	var a, c, d, idle, wait, irq, soft, steal float64
	fmt.Sscanf(string(b), "cpu %f %f %f %f %f %f %f %f", &a, &c, &d, &idle, &wait, &irq, &soft, &steal)
	total := a + c + d + idle + wait + irq + soft + steal
	cpu := 0.
	if total > lastTotal {
		cpu = 100 * (1 - (idle+wait-lastIdle)/(total-lastTotal))
		lastTotal = total
		lastIdle = idle + wait
	}
	b, _ = os.ReadFile("/proc/meminfo")
	var mem, avail, freeMem float64
	fmt.Sscanf(string(b), "MemTotal: %f kB\nMemFree: %f kB\nMemAvailable: %f kB", &mem, &freeMem, &avail)
	if mem == 0 {
		return cpu, 0
	}
	return cpu, 100 * (1 - avail/mem)
}
