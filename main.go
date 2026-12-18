package main

import (
	"embed"
	"fmt"
	"io/fs"
	"log"
	"net/http"
	"os"
	"strings"

	"simpletask/internal/api"
	"simpletask/internal/auth"
	"simpletask/internal/crypto"
	"simpletask/internal/mail"
	"simpletask/internal/store"
)

//go:embed web/static
var staticFS embed.FS

//go:embed web/*.html web/*.css web/reports web/vendor web/js
var payrollFS embed.FS

//go:embed web/admin
var adminFS embed.FS

//go:embed web/writecheque
var writechequeFS embed.FS

func main() {
	dataDir := os.Getenv("DATA_DIR")
	if dataDir == "" {
		dataDir = "./data"
	}
	db, err := store.Open(dataDir)
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()

	encKey, err := crypto.LoadOrCreateKey(dataDir)
	if err != nil {
		log.Fatal("encryption key: ", err)
	}
	st := store.New(db, encKey)

	var mailer *mail.Mailer
	if os.Getenv("SMTP_HOST") != "" {
		if cfg, err := mail.FromEnv(); err == nil {
			mailer = mail.New(cfg)
		}
	}
	baseURL := os.Getenv("BASE_URL")

	certFile := strings.TrimSpace(os.Getenv("TLS_CERT_FILE"))
	keyFile := strings.TrimSpace(os.Getenv("TLS_KEY_FILE"))
	if certFile != "" && keyFile != "" {
		if os.Getenv("AUTH_SECURE_COOKIE") == "" {
			_ = os.Setenv("AUTH_SECURE_COOKIE", "true")
		}
	} else if certFile != "" || keyFile != "" {
		log.Fatal("TLS_CERT_FILE and TLS_KEY_FILE must both be set for HTTPS, or leave both empty for HTTP")
	}

	srv := api.NewServer(st, mailer, baseURL)
	authCfg, err := auth.NewAuth(db, dataDir)
	if err != nil {
		log.Fatal(err)
	}

	mux := http.NewServeMux()
	api.Register(mux, srv)
	auth.Register(mux, authCfg)
	mux.HandleFunc("/api/version", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprintf(w, `{"version":"%s"}`, Version)
	})

	sub, err := fs.Sub(staticFS, "web/static")
	if err != nil {
		log.Fatal(err)
	}
	fileServer := http.FileServer(http.FS(sub))
	mux.Handle("/", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-cache, must-revalidate")
		fileServer.ServeHTTP(w, r)
	}))

	payrollSub, err := fs.Sub(payrollFS, "web")
	if err != nil {
		log.Fatal(err)
	}
	payrollServer := http.FileServer(http.FS(payrollSub))
	mux.Handle("/payroll/", http.StripPrefix("/payroll", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-cache, must-revalidate")
		payrollServer.ServeHTTP(w, r)
	})))

	vendorSub, err := fs.Sub(payrollFS, "web/vendor")
	if err != nil {
		log.Fatal(err)
	}
	vendorServer := http.FileServer(http.FS(vendorSub))
	mux.Handle("/vendor/", http.StripPrefix("/vendor", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "public, max-age=86400")
		vendorServer.ServeHTTP(w, r)
	})))

	adminSub, err := fs.Sub(adminFS, "web/admin")
	if err != nil {
		log.Fatal(err)
	}
	adminServer := http.FileServer(http.FS(adminSub))
	mux.Handle("/admin/", http.StripPrefix("/admin", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-cache, must-revalidate")
		adminServer.ServeHTTP(w, r)
	})))

	writechequeSub, err := fs.Sub(writechequeFS, "web/writecheque")
	if err != nil {
		log.Fatal(err)
	}
	writechequeServer := http.FileServer(http.FS(writechequeSub))
	mux.Handle("/writecheque/", http.StripPrefix("/writecheque", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-cache, must-revalidate")
		writechequeServer.ServeHTTP(w, r)
	})))

	handler := api.RecoverMiddleware(auth.Middleware(authCfg, mux))

	addr := os.Getenv("LISTEN_ADDR")
	if addr == "" {
		addr = ":8088"
	}
	useTLS := certFile != "" && keyFile != ""
	tlsNote := ""
	if useTLS {
		tlsNote = ", HTTPS (TLS_CERT_FILE)"
	}
	switch {
	case authCfg.Disabled:
		log.Printf("Citus Core %s listening on %s (DATA_DIR=%s, auth disabled via AUTH_DISABLE)%s", Version, addr, dataDir, tlsNote)
	case authCfg.NeedsSetup():
		log.Printf("Citus Core %s listening on %s (DATA_DIR=%s) — no user yet, open /setup.html to create admin%s", Version, addr, dataDir, tlsNote)
	default:
		log.Printf("Citus Core %s listening on %s (DATA_DIR=%s, user=%s)%s", Version, addr, dataDir, authCfg.Store.Username(), tlsNote)
	}
	var errListen error
	if useTLS {
		errListen = http.ListenAndServeTLS(addr, certFile, keyFile, handler)
	} else {
		errListen = http.ListenAndServe(addr, handler)
	}
	if errListen != nil {
		log.Fatal(errListen)
	}
}
