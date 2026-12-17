package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

var core = "/opt/psiphon-manager/core"

var valid = regexp.MustCompile("^[A-Z]{2}$")

type Notice struct {
	NoticeType string
	Data       struct {
		Regions        []string
		Sent, Received int64
		Port           int
	}
}
type Config map[string]any

func config(c Config, code string, port int) (string, error) {
	if c == nil {
		return "", errors.New("empty configuration")
	}
	encoded, err := json.Marshal(c)
	if err != nil {
		return "", err
	}
	if regexp.MustCompile(`(?i)"(skipverify|insecureskipverify|skipcertificateverification)"\s*:\s*true`).Match(encoded) {
		return "", errors.New("insecure TLS settings")
	}
	dir, e := filepath.Abs("state/" + code + "/" + digest(string(encoded))[:20])
	if e != nil {
		return "", e
	}
	if e = os.MkdirAll(dir, 0700); e != nil {
		return "", e
	}
	out := Config{}
	for k, v := range c {
		switch strings.ToLower(k) {
		case "listeninterface", "localsocksproxyport", "localhttpproxyport", "disablelocalsocksproxy", "disablelocalhttpproxy", "egressregion", "datarootdirectory", "datastoredirectory", "emitbytestransferred", "emitdiagnosticnotices", "noticefiles", "tunfiledescriptor", "packettunneltunfiledescriptor", "migratedatastoredirectory", "migrateremoteserverlistdownloadfilename", "remoteserverlistdownloadfilename":
			continue
		case "remoteserverlisturl":
			k = "RemoteServerListUrl"
		case "remoteserverlisturls":
			k = "RemoteServerListURLs"
		}
		out[k] = v
	}
	out["LocalSocksProxyPort"] = port
	out["ListenInterface"] = ""
	out["DisableLocalHTTPProxy"] = true
	out["EmitBytesTransferred"] = true
	out["EmitDiagnosticNotices"] = true
	out["DataRootDirectory"] = dir
	if code != "discovery" {
		out["EgressRegion"] = code
	}
	b, e := json.Marshal(out)
	if e != nil {
		return "", e
	}
	path := dir + "/config.json"
	return path, atomicWrite(path, b)
}
func atomicWrite(p string, b []byte) error {
	if e := os.WriteFile(p+".tmp", b, 0600); e != nil {
		return e
	}
	return os.Rename(p+".tmp", p)
}
func runCore(ctx context.Context, path string, handle func(Notice) bool) error {
	cmd := exec.CommandContext(ctx, core, "-config", path, "-dataRootDirectory", filepath.Dir(path))
	cmd.Dir = filepath.Dir(path)
	pipe, e := cmd.StderrPipe()
	if e != nil {
		return e
	}
	if e = cmd.Start(); e != nil {
		return e
	}
	s := bufio.NewScanner(pipe)
	s.Buffer(nil, 4<<20)
	for s.Scan() {
		var n Notice
		if json.Unmarshal(s.Bytes(), &n) == nil && handle(n) {
			cmd.Process.Kill()
			cmd.Wait()
			return nil
		}
	}
	cmd.Process.Kill()
	cmd.Wait()
	return errors.New("Core exited or discovery timed out")
}
func discovered(n Notice) []string {
	var out []string
	if n.NoticeType == "AvailableEgressRegions" {
		for _, c := range n.Data.Regions {
			if valid.MatchString(c) {
				out = append(out, c)
			}
		}
	}
	sort.Strings(out)
	return out
}
func mustCodes(codes []string) string { b, _ := json.Marshal(codes); return string(b) }
func discover(c Config) error {
	if c == nil {
		b, e := os.ReadFile("base.json")
		if e != nil {
			return e
		}
		if e = json.Unmarshal(b, &c); e != nil {
			return e
		}
	} else {
		for _, r := range regions() {
			if r.Enabled {
				return errors.New("stop all before replacing configuration")
			}
		}
	}
	p, e := config(c, "discovery", 0)
	if e != nil {
		return e
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(limit("DISCOVERY_TIMEOUT", 120, 600))*time.Second)
	defer cancel()
	var codes []string
	for ctx.Err() == nil {
		attempt, stop := context.WithTimeout(ctx, 35*time.Second)
		e = runCore(attempt, p, func(n Notice) bool { codes = discovered(n); return len(codes) > 0 })
		timed := attempt.Err() != nil
		stop()
		if e == nil || !timed {
			break
		}
	}
	if e != nil {
		return e
	}
	b, _ := json.Marshal(c)
	if e = atomicWrite("base.json", b); e != nil {
		return e
	}
	tx, e := db.Begin()
	if e != nil {
		return e
	}
	defer tx.Rollback()
	if _, e = tx.Exec("DELETE FROM regions WHERE enabled=0 AND code NOT IN (SELECT value FROM json_each(?))", mustCodes(codes)); e != nil {
		return e
	}
	port := 20888
	for _, code := range codes {
		var count int
		if e = tx.QueryRow("SELECT count(*) FROM regions WHERE code=?", code).Scan(&count); e != nil {
			return e
		}
		if count > 0 {
			continue
		}
		for ; port <= 65535; port++ {
			if e = tx.QueryRow("SELECT count(*) FROM regions WHERE port=?", port).Scan(&count); e != nil {
				return e
			}
			if count == 0 && free(port) {
				break
			}
		}
		if port > 65535 {
			return errors.New("ports exhausted")
		}
		if _, e = tx.Exec("INSERT INTO regions(code,port) VALUES(?,?)", code, port); e != nil {
			return e
		}
		port++
	}
	return tx.Commit()
}
func worker(code string) {
	if !valid.MatchString(code) {
		os.Exit(1)
	}
	var port int
	must(db.QueryRow("SELECT port FROM regions WHERE code=? AND enabled=1", code).Scan(&port))
	b, e := os.ReadFile("base.json")
	must(e)
	var c Config
	must(json.Unmarshal(b, &c))
	p, e := config(c, code, port)
	must(e)
	_, e = db.Exec("UPDATE regions SET started=unixepoch(),checked=0 WHERE code=?", code)
	must(e)
	event(code, "Core starting")
	e = runCore(context.Background(), p, func(n Notice) bool {
		switch n.NoticeType {
		case "BytesTransferred":
			db.Exec("UPDATE regions SET up=up+?,down=down+? WHERE code=?", n.Data.Sent, n.Data.Received, code)
		case "ListeningSocksProxyPort", "Tunnels", "ConnectingServer", "ConnectedServer", "AvailableEgressRegions", "LocalProxyError", "SocksProxyPortInUse", "EstablishTunnelTimeout", "Exiting", "Alert", "Error":
			event(code, n.NoticeType)
		}
		return false
	})
	db.Exec("UPDATE regions SET checked=0,started=0 WHERE code=?", code)
	event(code, "Core exited")
	must(e)
}

type Region struct {
	Code              string
	Port              int
	Enabled           bool
	Started, Up, Down int64
	IP, Country       string
	MS, Checked       int64
	Healthy           bool
}

func regions() []Region {
	rs, e := db.Query("SELECT code,port,enabled,started,up,down,ip,country,ms,checked FROM regions ORDER BY code")
	if e != nil {
		panic(e)
	}
	defer rs.Close()
	out := []Region{}
	for rs.Next() {
		var r Region
		if e = rs.Scan(&r.Code, &r.Port, &r.Enabled, &r.Started, &r.Up, &r.Down, &r.IP, &r.Country, &r.MS, &r.Checked); e != nil {
			panic(e)
		}
		r.Healthy = r.Enabled && r.Code == r.Country && r.IP != "" && r.Checked > time.Now().Unix()-180
		out = append(out, r)
	}
	return out
}
func local(port int) string { return "127.0.0.1:" + strconv.Itoa(port) }
func free(port int) bool {
	l, e := net.Listen("tcp4", local(port))
	if e != nil {
		return false
	}
	l.Close()
	return true
}
func probe(r Region) error {
	start := time.Now()
	u, _ := url.Parse("socks5h://" + local(r.Port))
	t := &http.Transport{Proxy: http.ProxyURL(u), DisableKeepAlives: true}
	cl := http.Client{Timeout: 12 * time.Second, Transport: t, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, e := cl.Get("https://api.country.is/")
	var result struct{ IP, Country string }
	if e == nil {
		defer res.Body.Close()
		if res.StatusCode == 200 {
			if json.NewDecoder(io.LimitReader(res.Body, 4096)).Decode(&result) != nil {
				result.IP = ""
			}
		}
	}
	if net.ParseIP(result.IP) == nil || !valid.MatchString(result.Country) {
		result.IP = ""
		result.Country = ""
		if fb, err := cl.Get("https://www.cloudflare.com/cdn-cgi/trace"); err == nil {
			defer fb.Body.Close()
			if fb.StatusCode == 200 {
				scanner := bufio.NewScanner(io.LimitReader(fb.Body, 4096))
				for scanner.Scan() {
					k, v, _ := strings.Cut(scanner.Text(), "=")
					switch k {
					case "ip":
						result.IP = v
					case "loc":
						result.Country = v
					}
				}
			}
		}
	}
	if net.ParseIP(result.IP) == nil || !valid.MatchString(result.Country) {
		result.IP = ""
		result.Country = ""
	}
	_, e = db.Exec("UPDATE regions SET ip=?,country=?,ms=?,checked=unixepoch() WHERE code=? AND port=? AND enabled=1 AND started=?", result.IP, result.Country, time.Since(start).Milliseconds(), r.Code, r.Port, r.Started)
	if e != nil {
		return e
	}
	if r.Code != result.Country {
		return errors.New("exit verification failed")
	}
	return nil
}

var locks sync.Map
var slots = make(chan struct{}, limit("CONCURRENCY", 4, 16))

func change(code, action string, port int) error {
	if !valid.MatchString(code) {
		return errors.New("bad region")
	}
	v, _ := locks.LoadOrStore(code, &sync.Mutex{})
	mu := v.(*sync.Mutex)
	mu.Lock()
	defer mu.Unlock()
	slots <- struct{}{}
	defer func() { <-slots }()
	for _, r := range regions() {
		if r.Code != code {
			continue
		}
		switch action {
		case "test":
			if !r.Enabled {
				return errors.New("disabled")
			}
			return probe(r)
		case "port":
			if r.Enabled || port < 1024 || port > 65535 || !free(port) {
				return errors.New("stop first or choose a free port")
			}
			_, e := db.Exec("UPDATE regions SET port=? WHERE code=?", port, code)
			return e
		case "start", "restart", "stop":
			on := action != "stop"
			if action == "start" && r.Enabled && exec.Command("systemctl", "is-active", "--quiet", "psiphon-region@"+code+".service").Run() == nil {
				return nil
			}
			if on && (!r.Enabled || action == "start") && !free(r.Port) {
				return errors.New("port busy")
			}
			if _, e := db.Exec("UPDATE regions SET enabled=?,checked=0,ip='',country='',started=0 WHERE code=?", on, code); e != nil {
				return e
			}
			ctx, cancel := context.WithTimeout(context.Background(), 35*time.Second)
			defer cancel()
			if e := exec.CommandContext(ctx, "sudo", "-n", "/opt/psiphon-manager/control", action, code).Run(); e != nil {
				db.Exec("UPDATE regions SET enabled=? WHERE code=?", r.Enabled, code)
				return e
			}
			event(code, action)
			if on {
				for i := 0; i < 30; i++ {
					if conn, err := net.DialTimeout("tcp4", local(r.Port), 200*time.Millisecond); err == nil {
						conn.Close()
						break
					}
					time.Sleep(500 * time.Millisecond)
				}
			}
			return nil
		}
	}
	return errors.New("unknown action or region")
}
func monitor() {
	operations.Lock()
	var boot sync.WaitGroup
	for _, r := range regions() {
		if r.Enabled {
			boot.Go(func() {
				if change(r.Code, "start", 0) != nil {
					event(r.Code, "start failed")
				}
			})
		}
	}
	boot.Wait()
	operations.Unlock()
	for {
		var wg sync.WaitGroup
		for _, r := range regions() {
			if r.Enabled {
				wg.Go(func() { change(r.Code, "test", 0) })
			}
		}
		wg.Wait()
		time.Sleep(45 * time.Second)
	}
}
