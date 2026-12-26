package main

import (
	"compress/gzip"
	"context"
	"database/sql"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestWebFiles(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "assets"), 0o755); err != nil {
		t.Fatal(err)
	}
	js := strings.Repeat("console.log('citus');\n", 5000)
	for name, body := range map[string]string{"index.html": "<html>app</html>", "assets/index-1.js": js, "favicon.svg": "<svg/>"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	h := compress(spaFallback(dir))
	get := func(path string) *http.Response {
		req := httptest.NewRequest("GET", path, nil)
		req.Header.Set("Accept-Encoding", "gzip")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		return w.Result()
	}
	for _, c := range []struct {
		path   string
		status int
		cache  string
	}{
		{"/", 200, "no-cache"},
		{"/c/1/bank", 200, "no-cache"},
		{"/favicon.svg", 200, "no-cache"},
		{"/assets/index-1.js", 200, "public, max-age=31536000, immutable"},
		{"/assets/index-0.js", 404, ""}, // the last version's
		{"/api/nothing", 404, ""},
	} {
		if r := get(c.path); r.StatusCode != c.status || r.Header.Get("Cache-Control") != c.cache {
			t.Errorf("%s: %d %q", c.path, r.StatusCode, r.Header.Get("Cache-Control"))
		}
	}
	r := get("/assets/index-1.js")
	if r.Header.Get("Content-Encoding") != "gzip" || r.Header.Get("Content-Length") != "" {
		t.Fatalf("not packed: %v", r.Header)
	}
	z, err := gzip.NewReader(r.Body)
	if err != nil {
		t.Fatal(err)
	}
	if b, err := io.ReadAll(z); err != nil || string(b) != js {
		t.Errorf("unpacked: %d bytes, %v", len(b), err)
	}
}

func TestLimitBodies(t *testing.T) {
	h := limitBodies(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if _, err := io.ReadAll(req.Body); err != nil {
			w.WriteHeader(http.StatusBadRequest)
		}
	}))
	big := strings.Repeat("x", maxBody+1)
	send := func(path string, body io.Reader) int {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("POST", path, body))
		return w.Code
	}
	if c := send("/api/c/1/ar/invoices", strings.NewReader("{}")); c != 200 {
		t.Errorf("a form: %d", c)
	}
	if c := send("/api/c/1/ar/invoices", strings.NewReader(big)); c != http.StatusRequestEntityTooLarge {
		t.Errorf("too large: %d", c)
	}
	// Of unknown length: found out while reading.
	if c := send("/api/auth/login", io.MultiReader(strings.NewReader(big))); c != http.StatusBadRequest {
		t.Errorf("too large, length unknown: %d", c)
	}
	if c := send("/api/c/1/intake/documents", strings.NewReader(big)); c != 200 {
		t.Errorf("an upload: %d", c)
	}
}

// TestServeStops: a request under way is answered after the server is told to
// stop; new ones are not taken.
func TestServeStops(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	started := make(chan struct{})
	h := http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		close(started)
		time.Sleep(300 * time.Millisecond)
		_, _ = w.Write([]byte("recorded"))
	})
	ctx, stop := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- serve(ctx, ln, h) }()
	answer := make(chan string, 1)
	go func() {
		r, err := http.Get("http://" + ln.Addr().String())
		if err != nil {
			answer <- err.Error()
			return
		}
		defer r.Body.Close()
		b, _ := io.ReadAll(r.Body)
		answer <- string(b)
	}()
	<-started
	stop()
	if a := <-answer; a != "recorded" {
		t.Errorf("the request under way got %q", a)
	}
	if err := <-done; err != nil {
		t.Errorf("serve: %v", err)
	}
	if _, err := net.DialTimeout("tcp", ln.Addr().String(), time.Second); err == nil {
		t.Error("still listening")
	}
}

func TestHealthzWithoutDatabase(t *testing.T) {
	pool, err := sql.Open("pgx", "postgres://x@127.0.0.1:1/x?sslmode=disable&connect_timeout=1")
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	w := httptest.NewRecorder()
	healthz(pool)(w, httptest.NewRequest("GET", "/healthz", nil))
	if w.Code != http.StatusServiceUnavailable {
		t.Errorf("healthz: %d", w.Code)
	}
}
