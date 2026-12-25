// Command citus is the single Citus executable (ADR 4.2): it wires the core
// engine, identity/tenancy/outbox/audit/currency services, functional modules
// and starts the HTTP server plus background tasks. The enabled module list is
// explicit here so a review can see at a glance what is running.
package main

import (
	"context"
	"database/sql"
	"log"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	_ "github.com/jackc/pgx/v5/stdlib" // database/sql driver

	"citus/core/attachments"
	"citus/core/audit"
	"citus/core/currency"
	currency_store "citus/core/currency/store"
	"citus/core/engine"
	"citus/core/fieldcrypt"
	gl_http "citus/core/gl/http"
	gl_service "citus/core/gl/service"
	gl_store "citus/core/gl/store"
	httpx "citus/core/http"
	"citus/core/identity"
	identity_store "citus/core/identity/store"
	"citus/core/migrate"
	"citus/core/ops"
	"citus/core/outbox"
	"citus/core/parties"
	"citus/core/platform"
	platform_store "citus/core/platform/store"
	"citus/core/provision"
	"citus/core/setup"
	"citus/core/tenancy"
	tenancy_store "citus/core/tenancy/store"
	"citus/modules/accounting/ap"
	"citus/modules/accounting/ar"
	"citus/modules/accounting/bank"
	"citus/modules/accounting/bizdoc"
	"citus/modules/accounting/books"
	"citus/modules/accounting/cheques"
	"citus/modules/accounting/fx"
	"citus/modules/accounting/numcheck"
	"citus/modules/accounting/reporting"
	"citus/modules/accounting/tax"
	tax_store "citus/modules/accounting/tax/store"
	"citus/modules/ai"
	"citus/modules/intake"
	"citus/modules/payroll"
)

func main() {
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		dsn = "postgres://accounting_app:accounting_app@127.0.0.1:5432/accounting?sslmode=disable"
		log.Printf("DATABASE_URL not set; defaulting to %s", dsn)
	}

	pool, err := sql.Open("pgx", dsn)
	if err != nil {
		log.Fatalf("open database: %v", err)
	}
	pool.SetMaxOpenConns(20)
	pool.SetMaxIdleConns(10)
	pool.SetConnMaxLifetime(30 * time.Minute)

	if err := pool.Ping(); err != nil {
		log.Fatalf("ping database (is PostgreSQL up?): %v", err)
	}

	db := platform.NewDB(pool, platform.DBConfig{MaxRetries: 2})

	// Apply goose migrations. Each engine/module has its own directory and
	// version table, so order is irrelevant (ADR D14).
	if err := migrate.Run(context.Background(), pool); err != nil {
		log.Fatalf("migrate: %v", err)
	}

	// Make sure every company has the periods of its current AND next fiscal
	// year (from its fiscal_year_start). Idempotent, so safe on each start;
	// re-checked every few hours so a long-running server rolls into the new
	// year without a restart (posting dated on/after the boundary keeps working).
	if err := provision.EnsureAllPeriods(context.Background(), pool, time.Now()); err != nil {
		log.Printf("ensure periods: %v", err)
	}
	// Bring every company's sales tax setup up to the current defaults (tax
	// accounts per authority, group codes, code accounts); idempotent.
	if err := provision.EnsureAllTaxSetup(context.Background(), pool); err != nil {
		log.Printf("ensure tax setup: %v", err)
	}
	// Record the system account roles (and create opening balance equity /
	// exchange gain or loss) for every company; idempotent.
	if err := provision.EnsureAllRoles(context.Background(), pool); err != nil {
		log.Printf("ensure account roles: %v", err)
	}
	go provision.KeepPeriodsAhead(context.Background(), pool, 6*time.Hour)

	// ── Platform services ─────────────────────────────────────────────────────
	platStore := platform_store.New()
	outboxSvc := outbox.NewPublisher(platStore)
	auditSvc := audit.NewService(platStore)
	identitySvc := identity.NewService(identity_store.New(), 7*24*3600)
	tenancySvc := tenancy.NewService(tenancy_store.New())
	// The fx module is the engine's RateSource: it fetches missing exchange
	// rates (Bank of Canada, ECB) on demand. It is injected into BOTH the currency
	// service (so ConvertToBase can fetch on a miss) and the engine (so
	// Engine.RateSource() resolves for any other consumer).
	fxSvc := fx.NewService()
	currencySvc := currency.NewService(currency_store.New(), currency.WithRateSource(fxSvc))

	// gl poster: a real, pgx-backed store drives the posting path. The same
	// store also serves report queries (trial balance).
	glStore := gl_store.New()
	glSvc := gl_service.NewService(glStore)

	// Tax calculator (GST/HST/PST/QST) provided to ar/ap through the engine.
	taxCalc := tax.NewCalculator(tax_store.New())

	eng := engine.New(db,
		engine.WithGLPoster(glSvc),
		engine.WithGLReports(glStore),
		engine.WithOutbox(outboxSvc),
		engine.WithCurrency(currencySvc),
		engine.WithTax(taxCalc),
		engine.WithRateSource(fxSvc),
	)

	// Register functional modules: reporting, ar, ap, tax, parties, bank, fx
	// (accounting), payroll, ai and intake. The engine refuses to start if a required
	// extension point is missing.
	if err := eng.Use(reporting.Module(), ar.Module(), ap.Module(), tax.Module(),
		parties.Module(), bank.Module(), fx.Module(), payroll.Module(), ai.Module(), intake.Module()); err != nil {
		log.Fatalf("register modules: %v", err)
	}
	if err := eng.Start(); err != nil {
		log.Fatalf("start engine: %v", err)
	}

	// AR / AP services (functional modules) used by their HTTP routes.
	arSvc := ar.NewService(eng)
	apSvc := ap.NewService(eng)
	bankSvc := bank.NewService(eng)
	cipher := fieldCipher()
	payrollSvc := payroll.NewService(eng, auditSvc, cipher)
	// AI for the other modules. Each says what it uses it for; adding a
	// feature here is all the AI module needs to know (docs/ai.md).
	aiSvc := ai.NewService(db, cipher, auditSvc, serverModel(), intake.AIFeature)
	booksSvc := books.New(eng, arSvc, apSvc, bankSvc)
	// What AI may ask for; a person approves whatever changes the books.
	aiSvc.Offer(booksSvc.Actions()...)
	files := attachments.NewStore(os.Getenv("ATTACHMENTS_DIR"))
	if !files.Enabled() {
		log.Printf("ATTACHMENTS_DIR not set: documents cannot be uploaded")
	}
	intakeSvc := intake.NewService(db, booksSvc, files, auditSvc, aiSvc, aiSvc,
		intake.Tools{PDFToText: os.Getenv("PDFTOTEXT"), PDFToPPM: os.Getenv("PDFTOPPM")})
	go intakeSvc.Run(context.Background())

	// ── HTTP routes ───────────────────────────────────────────────────────────
	setupSvc := setup.NewService(pool)
	httpSrv := httpx.NewServer(identitySvc, tenancySvc, db, setupSvc)
	r := chi.NewRouter()
	// Authenticate + authorize every /api/c/{companyID}/... request (session,
	// company membership, role per route). Must be installed before any route.
	r.Use(httpSrv.CompanyGuard)
	r.Get("/api/version", func(w http.ResponseWriter, req *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"name":"Citus","version":"` + Version + `"}`))
	})
	r.Get("/healthz", func(w http.ResponseWriter, req *http.Request) {
		_, _ = w.Write([]byte("ok"))
	})
	httpSrv.Register(r)
	opsSvc := ops.NewService(pool, Version, ops.BackupConfig{
		Dir: os.Getenv("BACKUP_DIR"), DSN: os.Getenv("BACKUP_DATABASE_URL"), PgDump: os.Getenv("PG_DUMP"),
		Files: files.Dir()})
	httpSrv.UseOps(r, opsSvc)
	go opsSvc.KeepBackups(context.Background())
	currency.NewServer(currencySvc, db).Register(r)
	fx.NewServer(db).Register(r)
	fx.NewRevaluationServer(fx.NewRevaluer(eng), db).Register(r)
	gl_http.NewServer(glSvc, glStore, db).Register(r)
	gl_http.NewChartServer(glStore, db).Register(r)
	gl_http.NewPeriodServer(glStore, glSvc, glSvc, db).Register(r)
	reporting.Mount(r, eng)
	ar.NewServer(arSvc, db).Register(r)
	ap.NewServer(apSvc, db).Register(r)
	numbered := []bizdoc.NumberGroup{
		{Module: "ar", Seq: ar.Numbers},
		{Module: "ap", Seq: ap.Numbers},
		{Module: "bank", Seq: bank.Numbers},
		{Module: "payroll", Seq: payroll.Numbers},
	}
	bizdoc.NewNumberingServer(db, auditSvc, numbered...).Register(r)
	numcheck.NewServer(db, numbered...).Register(r)
	tax.NewServer(tax_store.New(), taxCalc, tax.NewService(eng), db).Register(r)
	parties.NewServer(parties.NewService(), db).Register(r)
	bank.NewServer(bankSvc, db).Register(r)
	cheques.NewServer(cheques.NewService(auditSvc), db).Register(r)
	payroll.NewServer(payrollSvc, db).Register(r)
	ai.NewServer(aiSvc, db, httpSrv.SysadminOnly).Register(r)
	intake.NewServer(intakeSvc, db).Register(r)
	// Module routes are mounted via each module's Register(Routes) in a fuller
	// assembly; here we expose auth/me/companies, gl journal posting and the
	// reporting queries.

	// Serve the built SPA (web/dist) if present. Paths that are not a file fall
	// back to index.html so client-side routing (React Router) works on refresh.
	// The API routes registered above take precedence because they are matched
	// first.
	distDir := os.Getenv("WEB_DIST")
	if distDir == "" {
		distDir = "web/dist"
	}
	if fi, err := os.Stat(distDir); err == nil && fi.IsDir() {
		r.NotFound(spaFallback(distDir))
		log.Printf("serving SPA from %s", distDir)
	} else {
		log.Printf("no SPA at %s (API only)", distDir)
	}

	addr := os.Getenv("LISTEN_ADDR")
	if addr == "" {
		// Default web/API port is 8081; override with LISTEN_ADDR=:PORT.
		addr = ":8081"
	}
	log.Printf("Citus %s listening on %s", Version, addr)
	if err := http.ListenAndServe(addr, r); err != nil {
		log.Fatalf("serve: %v", err)
	}

	// Keep references so the compiler doesn't drop the service wiring.
	_ = eng
}

// serverModel is an AI model set in the environment. It is used until a
// default model is chosen on the admin page.
func serverModel() ai.ServerModel {
	price := func(name string) *float64 {
		v, err := strconv.ParseFloat(os.Getenv(name), 64)
		if err != nil || v < 0 {
			return nil
		}
		return &v
	}
	return ai.ServerModel{BaseURL: os.Getenv("AI_BASE_URL"), Key: os.Getenv("AI_API_KEY"), Model: os.Getenv("AI_MODEL"),
		PriceIn: price("AI_PRICE_INPUT"), PriceOut: price("AI_PRICE_OUTPUT")}
}

// fieldCipher builds the cipher for encrypted columns (SINs, AI
// keys) from the
// environment. A missing or malformed key must not take accounting down: the
// server starts and only the encrypted fields are unavailable.
func fieldCipher() *fieldcrypt.Cipher {
	key := os.Getenv(fieldcrypt.EnvKey)
	if key == "" {
		log.Printf("%s not set: employee SINs and AI keys cannot be saved", fieldcrypt.EnvKey)
		return nil
	}
	c, err := fieldcrypt.New(key)
	if err != nil {
		log.Printf("%s: %v; employee SINs and AI keys cannot be saved", fieldcrypt.EnvKey, err)
		return nil
	}
	return c
}

// spaFallback serves the built SPA, letting the client router handle deep
// links and refreshes.
//
// The rule is "anything that is not a file and not an API call is a route":
// a hardcoded whitelist of route prefixes silently 404s every route added
// later (it broke /admin and /c/:id/members as soon as they existed), so it is
// deliberately not used here.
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

		// A real asset (JS, CSS, image) is served as-is.
		if clean != "/" {
			candidate := filepath.Join(dir, filepath.FromSlash(clean))
			if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
				fs.ServeHTTP(w, req)
				return
			}
		}

		// Everything else is a client-side route.
		http.ServeFile(w, req, index)
	}
}
