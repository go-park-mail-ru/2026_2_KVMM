package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

func TestLoad(t *testing.T) {
	var posts atomic.Int64
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/auth/login":
			http.SetCookie(w, &http.Cookie{Name: "session_id", Value: "secret", Path: "/"})
			fmt.Fprint(w, `{"csrf_token":"secret-csrf","profile":{"uid":"profile"}}`)
		case "/api/posts/create":
			var body struct {
				Text string `json:"post_text"`
			}
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil || !strings.HasPrefix(body.Text, "perftest1 ") || r.Header.Get("X-CSRF-Token") != "secret-csrf" {
				http.Error(w, "bad", 400)
				return
			}
			if c, e := r.Cookie("session_id"); e != nil || c.Value != "secret" {
				http.Error(w, "bad", 403)
				return
			}
			posts.Add(1)
			w.WriteHeader(201)
		case "/api/feed":
			fmt.Fprint(w, `{"posts":[]}`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	for _, mode := range []string{"create", "read"} {
		t.Run(mode, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "report.json")
			c, e := parse([]string{mode, "--base-url", server.URL, "--run-id", "test1", "--output", path, "--count", "5", "--workers", "2", "--rate", "1000", "--ack-test-database"})
			if e != nil {
				t.Fatal(e)
			}
			if e = run(c, "test", "password"); e != nil {
				t.Fatal(e)
			}
			b, e := os.ReadFile(path)
			if e != nil {
				t.Fatal(e)
			}
			var result report
			if e = json.Unmarshal(b, &result); e != nil {
				t.Fatal(e)
			}
			if result.Success != 5 || result.Errors != 0 {
				t.Fatalf("%+v", result)
			}
			if strings.Contains(string(b), "secret") {
				t.Fatal("credentials leaked")
			}
			if e = run(c, "test", "password"); e == nil {
				t.Fatal("result overwritten")
			}
		})
	}
	if posts.Load() != 5 {
		t.Fatalf("posts: %d", posts.Load())
	}
}
func TestRejectRemote(t *testing.T) {
	_, e := parse([]string{"create", "--base-url", "http://example.com", "--run-id", "a", "--output", "x", "--ack-test-database"})
	if e == nil {
		t.Fatal("remote allowed")
	}
}
