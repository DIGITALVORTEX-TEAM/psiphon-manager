package main

import (
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

func TestNoticesAndIsolation(t *testing.T) {
	t.Chdir(t.TempDir())
	if _, err := config(Config{"SkipVerify": true}, "NL", 20888); err == nil {
		t.Fatal("unsafe TLS accepted")
	}
	var n Notice
	json.Unmarshal([]byte(`{"noticeType":"AvailableEgressRegions","data":{"regions":[]}}`), &n)
	if len(discovered(n)) != 0 {
		t.Fatal()
	}
	n.Data.Regions = []string{"NL", "AT", "Bad", "../"}
	if strings.Join(discovered(n), ",") != "AT,NL" {
		t.Fatal()
	}
	for _, field := range []string{"RemoteServerListURL", "RemoteServerListURLs"} {
		c := Config{field: "value", "LISTENINTERFACE": "any", "LocalSocksProxyPort": 80}
		p, e := config(c, "NL", 20888)
		if e != nil {
			t.Fatal(e)
		}
		b, _ := os.ReadFile(p)
		var out Config
		json.Unmarshal(b, &out)
		if out["ListenInterface"] != "" || out["EgressRegion"] != "NL" || out["LocalSocksProxyPort"] != float64(20888) || out["RemoteServerListUrl"] == nil && out["RemoteServerListURLs"] == nil {
			t.Fatal()
		}
	}
}
func TestAPI(t *testing.T) {
	t.Chdir(t.TempDir())
	openDB()
	defer db.Close()
	pass := random()
	if setAdmin("admin", pass) != nil {
		t.Fatal()
	}
	var cookie *http.Cookie
	var csrf, bearer string
	h := handler()
	do := func(path, body string, status int) string {
		t.Helper()
		method := "GET"
		if body != "" {
			method = "POST"
		}
		r := httptest.NewRequest(method, "/api/"+path, strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		if cookie != nil {
			r.AddCookie(cookie)
		}
		r.Header.Set("X-CSRF", csrf)
		if bearer != "" {
			r.Header.Set("Authorization", "Bearer "+bearer)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != status {
			t.Fatalf("%s: got %d expected %d", path, w.Code, status)
		}
		if path == "login" && status == 200 {
			cookie = w.Result().Cookies()[0]
		}
		return w.Body.String()
	}
	do("stats", "", 401)
	do("login", "{}", 401)
	var s struct{ CSRF, Token string }
	json.Unmarshal([]byte(do("login", fmt.Sprintf(`{"name":"admin","password":"%s"}`, pass), 200)), &s)
	do("control", "{}", 401)
	csrf = s.CSRF
	do("discover", "{}", 422)
	_, e := db.Exec("INSERT INTO regions(code,port) VALUES('NL',20888),('DE',20889)")
	if e != nil {
		t.Fatal(e)
	}
	do("control", `{"action":"port","codes":["NL"],"port":20889}`, 409)
	do("control", `{"action":"port","codes":["NL"],"port":21888}`, 200)
	do("control", `{"action":"start","codes":["../"]}`, 400)
	do("control", `{"action":"test","codes":["DE"]}`, 409)
	if _, e = db.Exec("UPDATE regions SET enabled=1,ip='192.0.2.1',country='NL',checked=unixepoch()"); e != nil {
		t.Fatal(e)
	}
	for _, p := range []string{"stats", "regions", "audit", "logs?code=NL"} {
		do(p, "", 200)
	}
	if strings.Contains(do("active", "", 200), "DE") {
		t.Fatal("mismatch")
	}
	a := do("export?prefix=x-&host=localhost", "", 200)
	if !strings.Contains(a, "x-NL") || !strings.Contains(a, "localhost:21888") || strings.Contains(a, "x-DE") {
		t.Fatal(a)
	}
	do("export?host=bad/", "", 400)
	json.Unmarshal([]byte(do("token", `{"scope":"read"}`, 200)), &s)
	bearer = s.Token
	do("regions", "", 200)
	do("control", "{}", 403)
	bearer = ""
	do("revoke", "{}", 200)
	do("credentials", fmt.Sprintf(`{"current":"%s","name":"new","password":"%s"}`, pass, pass), 200)
	do("stats", "", 401)
	json.Unmarshal([]byte(do("login", fmt.Sprintf(`{"name":"new","password":"%s"}`, pass), 200)), &s)
	csrf = s.CSRF
	do("logout", "{}", 200)
	do("stats", "", 401)
	l, e := net.Listen("tcp4", "127.0.0.1:0")
	if e != nil {
		t.Fatal(e)
	}
	defer l.Close()
	go func() {
		for i := 0; i < 2; i++ {
			c, e := l.Accept()
			if e == nil {

				var b [3]byte
				c.Read(b[:])
				c.Write([]byte{5, 255})
				c.Close()
			}
		}
	}()
	r := regions()[0]
	r.Port = l.Addr().(*net.TCPAddr).Port
	if free(r.Port) || probe(r) == nil {
		t.Fatal("invalid SOCKS accepted")
	}
}
