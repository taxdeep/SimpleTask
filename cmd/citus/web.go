package main

import (
	"context"
	"database/sql"
	"errors"
	"log"
	"net"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/go-chi/chi/v5/middleware"
)

// stopWait is how long requests under way get to finish when the server is
// told to stop. systemd kills a service after 90 seconds, well after this.
const stopWait = 30 * time.Second

// serve answers requests until ctx ends, then lets those under way finish: a posting cut off half way leaves its user not knowing
// whether it was recorded.
func serve(ctx context.Context, ln net.Listener, h http.Handler) error {
	srv := &http.Server{
		Handler: h,
		// No limit on a whole request or answer: backups and scans take long.
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       120 * time.Second,
	}
	failed := make(chan error, 1)
	go func() { failed <- srv.Serve(ln) }()
	select {
	case err := <-failed:
		return err
	case <-ctx.Done():
	}
	log.Printf("stopping")
	wait, cancel := context.WithTimeout(context.Background(), stopWait)
	defer cancel()
	if err := srv.Shutdown(wait); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Printf("stopped with requests under way: %v", err)
	}
	return nil
}

// healthz says whether the server can do its work, which takes the database.
func healthz(pool *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, req *http.Request) {
		ctx, cancel := context.WithTimeout(req.Context(), 2*time.Second)
		defer cancel()
		if err := pool.PingContext(ctx); err != nil {
			http.Error(w, "database unavailable", http.StatusServiceUnavailable)
			return
		}
		_, _ = w.Write([]byte("ok"))
	}
}

// maxBody is the most a request may send, except an upload.
const maxBody = 2 << 20

// limitBodies refuses requests far larger than any form.
func limitBodies(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		// Uploaded documents have their own limit (modules/intake).
		upload := req.Method == http.MethodPost && strings.HasPrefix(req.URL.Path, "/api/c/") &&
			strings.HasSuffix(req.URL.Path, "/intake/documents")
		if !upload {
			if req.ContentLength > maxBody {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusRequestEntityTooLarge)
				_, _ = w.Write([]byte(`{"code":"request.too_large","message":"the request is too large"}`))
				return
			}
			req.Body = http.MaxBytesReader(w, req.Body, maxBody)
		}
		next.ServeHTTP(w, req)
	})
}

// compress packs text answers: the web app is a quarter of its size that way.
var compress = middleware.Compress(5, "text/html", "text/css", "text/plain", "text/javascript",
	"application/javascript", "application/json", "image/svg+xml")

// spaFallback serves the built SPA, letting the client router handle deep
// links and refreshes.
//
// The rule is "anything that is not a file and not an API call is a route":
// a hardcoded whitelist of route prefixes silently 404s every route added
// later (it broke /admin and /c/:id/members as soon as they existed), so it is
// deliberately not used here.
//
// Files under /assets/ are named after their contents, so browsers keep them
// for good; one that is gone is a 404, not the page. Everything else is asked
// for again each time, or a browser would run the last version's app.
func spaFallback(dir string) http.HandlerFunc {
	fs := http.FileServer(http.Dir(dir))
	index := filepath.Join(dir, "index.html")
	return func(w http.ResponseWriter, req *http.Request) {
		clean := path.Clean(req.URL.Path)

		// API and health endpoints must 404 loudly instead of returning HTML.
		if strings.HasPrefix(clean, "/api/") || clean == "/healthz" {
			http.NotFound(w, req)
			return
		}
		asset := strings.HasPrefix(clean, "/assets/")

		// A real asset (JS, CSS, image) is served as-is.
		if clean != "/" {
			candidate := filepath.Join(dir, filepath.FromSlash(clean))
			if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
				if asset {
					w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
				} else {
					w.Header().Set("Cache-Control", "no-cache")
				}
				fs.ServeHTTP(w, req)
				return
			}
		}
		if asset {
			http.NotFound(w, req)
			return
		}

		// Everything else is a client-side route.
		w.Header().Set("Cache-Control", "no-cache")
		http.ServeFile(w, req, index)
	}
}
