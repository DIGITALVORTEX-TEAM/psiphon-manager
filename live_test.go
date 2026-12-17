package main

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestLocalCore(t *testing.T) {
	file := os.Getenv("PM_TEST_CONFIG")
	if file == "" {
		t.Skip("no local config")
	}
	t.Chdir(t.TempDir())
	if bin := os.Getenv("PM_TEST_CORE"); bin != "" {
		core = bin
		defer func() { core = "/opt/psiphon-manager/core" }()
	}
	openDB()
	defer db.Close()
	b, e := os.ReadFile(file)
	var c Config
	if e != nil || json.Unmarshal(b, &c) != nil {
		t.Fatal("configuration unavailable")
	}
	if discover(c) != nil {
		t.Fatal("no nonempty discovery notice")
	}
	t.Log("nonempty list received")
	for _, r := range regions() {
		if r.Code == "NL" {
			p, e := config(c, r.Code, r.Port)
			if e != nil {
				t.Fatal("config write failed")
			}
			ctx, cancel := context.WithTimeout(context.Background(), 150*time.Second)
			defer cancel()
			db.Exec("UPDATE regions SET enabled=1 WHERE code='NL'")
			done := make(chan error, 1)
			go func() { done <- runCore(ctx, filepath.Clean(p), func(n Notice) bool { return false }) }()
			for {
				select {
				case <-done:
					t.Fatal("Core exited without verified NL exit")
				case <-time.After(4 * time.Second):
					if probe(r) == nil {
						cancel()
						<-done
						return
					}
				}
			}
		}
	}
	t.Fatal("NL unavailable")
}
