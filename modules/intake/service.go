package intake

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"path"
	"strings"
	"sync"
	"time"

	"citus/core/attachments"
	"citus/core/audit"
	"citus/core/contracts"
	"citus/core/engineapi"
	"citus/core/platform"
	"citus/modules/intake/migrations"
)

type intakeModule struct{}

// Module returns the intake module.
func Module() engineapi.Module { return intakeModule{} }

func (intakeModule) Name() string      { return "intake" }
func (intakeModule) Migrations() fs.FS { return migrations.FS }
func (intakeModule) Permissions() []platform.Permission {
	return []platform.Permission{
		{Key: "intake.view", Description: "View uploaded documents"},
		{Key: "intake.approve", Description: "Upload, review and post documents"},
	}
}
func (intakeModule) Register(engineapi.Registrar) error { return nil }

// Service reads documents and turns approved lines into entries.
type Service struct {
	db    *platform.DB
	books contracts.Books
	files *attachments.Store
	audit *audit.Service
	ai    *aiClient
	tools Tools
	jobs  chan job
}

type job struct {
	company platform.CompanyID
	doc     string
}

// NewService constructs the service.
func NewService(db *platform.DB, books contracts.Books, files *attachments.Store, auditSvc *audit.Service, ai AIConfig, tools Tools) *Service {
	return &Service{db: db, books: books, files: files, audit: auditSvc, ai: newAI(ai), tools: tools, jobs: make(chan job, 1024)}
}

// Run reads documents in the background until ctx is done, first those a
// restart interrupted.
func (s *Service) Run(ctx context.Context) {
	var wg sync.WaitGroup
	for range 2 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				select {
				case <-ctx.Done():
					return
				case j := <-s.jobs:
					s.Process(ctx, j.company, j.doc)
				}
			}
		}()
	}
	if err := s.resume(ctx); err != nil && ctx.Err() == nil {
		log.Printf("intake: resume: %v", err)
	}
	wg.Wait()
}

func (s *Service) resume(ctx context.Context) error {
	ids, err := queryIDs(ctx, s.db, "", `SELECT id::text FROM tenancy.companies`)
	if err != nil {
		return err
	}
	for _, c := range ids {
		docs, err := queryIDs(ctx, s.db, platform.CompanyID(c),
			`SELECT id::text FROM intake.documents WHERE status IN ('queued', 'reading') ORDER BY created_at`)
		if err != nil {
			return err
		}
		for _, d := range docs {
			s.enqueue(platform.CompanyID(c), d)
		}
	}
	return nil
}

func queryIDs(ctx context.Context, db *platform.DB, company platform.CompanyID, q string) (ids []string, err error) {
	err = db.InTx(ctx, company, func(tx platform.Tx) error {
		ids = nil
		rows, err := tx.QueryContext(ctx, q)
		if err != nil {
			return err
		}
		defer func() { _ = rows.Close() }()
		for rows.Next() {
			var id string
			if err := rows.Scan(&id); err != nil {
				return err
			}
			ids = append(ids, id)
		}
		return rows.Err()
	})
	return ids, err
}

func (s *Service) enqueue(c platform.CompanyID, doc string) {
	select {
	case s.jobs <- job{c, doc}:
	default: // a very long queue; a restart picks it up as well
		go func() { s.jobs <- job{c, doc} }()
	}
}

// refusal gives the code and text of an error for the screens; anything
// unexpected is logged and stays general.
func (s *Service) refusal(err error, fallback string) (code, msg string) {
	var r *Refusal
	if errors.As(err, &r) {
		return r.Code, r.Msg
	}
	for e, c := range map[error]string{
		attachments.ErrOff: "no_storage", attachments.ErrTooLarge: "too_large", attachments.ErrEmpty: "empty",
		attachments.ErrType: "bad_type", attachments.ErrMissing: "file_missing",
	} {
		if errors.Is(err, e) {
			return "intake." + c, strings.TrimPrefix(err.Error(), "attachments: ")
		}
	}
	if code, msg, ok := s.books.Refusal(err); ok {
		return code, msg
	}
	log.Printf("intake: %v", err)
	return "intake." + fallback, err.Error()
}

func (s *Service) on(ctx context.Context, tx platform.Tx) error {
	set, err := getSettings(ctx, tx)
	if err == nil && !set.Enabled {
		return refuse("off", "this module is turned off for the company")
	}
	return err
}

// Upload stores a file and queues it to be read. accountID may be empty: the
// account is then recognized from the document.
func (s *Service) Upload(ctx context.Context, c platform.CompanyID, name string, b []byte, accountID string) (string, error) {
	typ, err := attachments.TypeOf(b)
	if err != nil {
		return "", err
	}
	if typ != "text/plain" && !s.ai.cfg.Enabled() {
		return "", refuse("ai_off", "no model is set up on this server: only CSV and OFX files can be read")
	}
	name = clean(path.Base(strings.ReplaceAll(name, `\`, "/")), 200)
	var id string
	err = s.db.InTx(ctx, c, func(tx platform.Tx) error {
		if err := s.on(ctx, tx); err != nil {
			return err
		}
		if accountID != "" {
			if _, err := s.account(ctx, tx, accountID); err != nil {
				return err
			}
		}
		f, err := s.files.Save(ctx, tx, b)
		if err != nil {
			return err
		}
		err = tx.QueryRowContext(ctx, `
			INSERT INTO intake.documents (company_id, file_name, mime_type, sha256, size_bytes, storage_key, attachment_id, account_id, created_by)
			VALUES ($1, $2, $3, $4, $5, $6, $7::uuid, NULLIF($8,'')::uuid, NULLIF($9,'')::uuid)
			ON CONFLICT (company_id, sha256) WHERE status <> 'discarded' DO NOTHING
			RETURNING id::text`,
			string(c), name, f.Type, f.SHA256, f.Size, f.Key, f.ID, accountID, string(tx.UserID())).Scan(&id)
		if errors.Is(err, sql.ErrNoRows) {
			return refuse("file_exists", "this file has already been uploaded")
		}
		return err
	})
	if err != nil {
		return "", err
	}
	s.enqueue(c, id)
	return id, nil
}

func (s *Service) account(ctx context.Context, tx platform.Tx, id string) (contracts.BankAccount, error) {
	list, err := s.books.BankAccounts(ctx, tx)
	if err != nil {
		return contracts.BankAccount{}, err
	}
	for _, a := range list {
		if a.ID == id && a.Active {
			return a, nil
		}
	}
	return contracts.BankAccount{}, refuse("bad_account", "bank account not found or inactive")
}

// Process reads a document. It never fails silently: what went wrong is kept
// with the document.
func (s *Service) Process(ctx context.Context, c platform.CompanyID, id string) {
	var d Document
	err := s.db.InTx(ctx, c, func(tx platform.Tx) error {
		var err error
		if d, err = getDoc(ctx, tx, id, true); err != nil {
			return err
		}
		if d.Status != stQueued && d.Status != stReading {
			return refuse("busy", "not waiting to be read")
		}
		return setStatus(ctx, tx, id, stReading, "", "")
	})
	if err != nil {
		var r *Refusal
		if !errors.As(err, &r) && ctx.Err() == nil {
			log.Printf("intake: document %s: %v", id, err)
		}
		return
	}
	ctx = platform.ContextWithUserID(ctx, platform.UserID(d.createdBy))
	err = s.read(ctx, c, &d)
	if err == nil || ctx.Err() != nil {
		return // stopped halfway, it is read again after the restart
	}
	code, msg := s.refusal(err, "failed")
	if err := s.db.InTx(ctx, c, func(tx platform.Tx) error {
		return setStatus(ctx, tx, id, stFailed, code, msg)
	}); err != nil {
		log.Printf("intake: document %s: %v", id, err)
	}
}

// meter counts what the model is asked for a document and stops at the
// company's monthly limit.
func (s *Service) meter(ctx context.Context, c platform.CompanyID, doc string) meter {
	return meter{
		allow: func() error {
			if !s.ai.cfg.Enabled() {
				return refuse("ai_off", "no model is set up on this server")
			}
			return s.db.InTx(ctx, c, func(tx platform.Tx) error {
				set, err := getSettings(ctx, tx)
				if err != nil {
					return err
				}
				in, out, err := used(ctx, tx)
				if err == nil && in+out >= set.MonthlyTokens {
					err = refuse("limit_reached", "the company's monthly limit is used up")
				}
				return err
			})
		},
		spend: func(purpose string, a answer) {
			if err := s.db.InTx(ctx, c, func(tx platform.Tx) error {
				_, err := tx.ExecContext(ctx, `INSERT INTO intake.usage (company_id, document_id, purpose, model, input_tokens, output_tokens)
					VALUES ($1, NULLIF($2,'')::uuid, $3, $4, $5, $6)`, string(c), doc, purpose, s.ai.cfg.Model, a.In, a.Out)
				return err
			}); err != nil {
				log.Printf("intake: usage: %v", err)
			}
		},
	}
}

// read is the whole way from a file to a review.
func (s *Service) read(ctx context.Context, c platform.CompanyID, d *Document) error {
	b, err := s.files.Read(d.key)
	if err != nil {
		return err
	}
	st, layout, err := s.parse(ctx, c, d, b)
	if err != nil {
		var r *Refusal
		if errors.As(err, &r) && r.Code == "intake.bad_layout" {
			return s.db.InTx(ctx, c, func(tx platform.Tx) error {
				if err := saveLayout(ctx, tx, d.ID, layout); err != nil {
					return err
				}
				return setStatus(ctx, tx, d.ID, stMapping, r.Code, r.Msg)
			})
		}
		return err
	}

	var ask []*Line
	var chart []contracts.CounterAccount
	var taxes []contracts.TaxCodeInfo
	err = s.db.InTx(ctx, c, func(tx platform.Tx) error {
		if err := s.keep(ctx, tx, d, st, layout); err != nil {
			return err
		}
		a, err := s.analyse(ctx, tx, d)
		if err != nil {
			return err
		}
		ask = nil
		for _, l := range a.lines {
			if l.Status == lnPending && l.Action == contracts.BankEntry && l.AccountCode == "" {
				ask = append(ask, l)
			}
		}
		if chart, err = s.books.CounterAccounts(ctx, tx); err != nil {
			return err
		}
		taxes, err = s.books.TaxCodes(ctx, tx)
		return err
	})
	if err != nil {
		return err
	}

	// Proposals help, but a review without them is still a review.
	var problem error
	if len(ask) > 0 && s.ai.cfg.Enabled() {
		problem = s.propositions(ctx, c, d.ID, ask, chart, taxes)
		if ctx.Err() != nil {
			return ctx.Err()
		}
	}
	return s.db.InTx(ctx, c, func(tx platform.Tx) error {
		cur, err := getDoc(ctx, tx, d.ID, true)
		if err != nil {
			return err
		}
		cur.Status, cur.ErrorCode, cur.ErrorDetail = stReview, "", ""
		if problem != nil {
			cur.ErrorCode, cur.ErrorDetail = s.refusal(problem, "ai_failed")
		}
		if err := setStatus(ctx, tx, d.ID, cur.Status, cur.ErrorCode, cur.ErrorDetail); err != nil {
			return err
		}
		_, err = s.analyse(ctx, tx, &cur)
		return err
	})
}

func (s *Service) propositions(ctx context.Context, c platform.CompanyID, doc string, ask []*Line, chart []contracts.CounterAccount, taxes []contracts.TaxCodeInfo) error {
	// The same merchant is asked about once.
	var lines []toSuggest
	at := map[string]int{}
	idx := make([]int, len(ask))
	for i, l := range ask {
		k := merchant(l.Description)
		if k != "" {
			k = fmt.Sprint(l.in(), k)
		}
		n, ok := at[k]
		if !ok || k == "" {
			n = len(lines)
			at[k] = n
			lines = append(lines, toSuggest{Date: l.Date, Description: l.Description, Amount: l.Amount})
		}
		idx[i] = n
	}
	got, problem := s.ai.suggest(ctx, lines, chart, taxes, s.meter(ctx, c, doc))
	err := s.db.InTx(ctx, c, func(tx platform.Tx) error {
		for i, l := range ask {
			p := got[idx[i]]
			if p.Account == "" {
				continue
			}
			if _, err := tx.ExecContext(ctx, `UPDATE intake.lines SET ai_account = $2, ai_tax = $3, ai_confidence = $4 WHERE id = $1::uuid`,
				l.ID, p.Account, p.Tax, p.Confidence); err != nil {
				return err
			}
		}
		return nil
	})
	if problem != nil {
		return problem
	}
	return err
}

// parse reads the file by the way that fits it.
func (s *Service) parse(ctx context.Context, c platform.CompanyID, d *Document, b []byte) (statement, *Layout, error) {
	switch d.MimeType {
	case "text/plain":
		if isOFX(decodeText(b)) {
			st, err := parseOFX(b)
			return st, nil, err
		}
		return s.parseCSV(ctx, c, d, b)
	case "application/pdf":
		texts, err := s.tools.pdfText(ctx, b)
		if err != nil {
			return statement{}, nil, err
		}
		var pages []page
		source := "pdf_text"
		if isScan(texts) {
			source = "pdf_scan"
			images, err := s.tools.pdfImages(ctx, b)
			if err != nil {
				return statement{}, nil, err
			}
			for i, img := range images {
				pages = append(pages, page{no: i + 1, mime: "image/jpeg", image: img})
			}
		} else {
			for i, t := range texts {
				pages = append(pages, page{no: i + 1, text: t})
			}
		}
		st, err := s.ai.readPages(ctx, pages, s.meter(ctx, c, d.ID))
		st.Source = source
		return st, nil, err
	default:
		st, err := s.ai.readPages(ctx, []page{{no: 1, mime: d.MimeType, image: b}}, s.meter(ctx, c, d.ID))
		st.Source = "image"
		return st, nil, err
	}
}

func (s *Service) parseCSV(ctx context.Context, c platform.CompanyID, d *Document, b []byte) (statement, *Layout, error) {
	l, sig, ok, err := detectLayout(b)
	if err != nil {
		return statement{}, nil, err
	}
	detected := true
	card := false
	err = s.db.InTx(ctx, c, func(tx platform.Tx) error {
		if d.AccountID != "" {
			a, err := s.account(ctx, tx, d.AccountID)
			if err != nil {
				return err
			}
			card = a.Card
		}
		if d.Layout != nil && d.Layout.Set {
			l, ok, detected = *d.Layout, true, false
			return saveKnown(ctx, tx, d.AccountID+"|"+sig, l)
		}
		known, found, err := loadKnown(ctx, tx, d.AccountID+"|"+sig)
		if found {
			l, ok, detected = known, true, false
		}
		return err
	})
	if err != nil {
		return statement{}, nil, err
	}
	if !ok {
		return statement{}, &l, refuse("bad_layout", "the columns of the file are not recognized")
	}
	st, l, err := parseCSV(b, l, card, detected)
	return st, &l, err
}

func saveLayout(ctx context.Context, tx platform.Tx, doc string, l *Layout) error {
	if l == nil {
		return nil
	}
	if _, err := tx.ExecContext(ctx, `UPDATE intake.documents SET source = 'csv', layout = $2::jsonb WHERE id = $1::uuid`, doc, jsonArg(l)); err != nil {
		return fmt.Errorf("intake: layout: %w", err)
	}
	return nil
}

func saveKnown(ctx context.Context, tx platform.Tx, sig string, l Layout) error {
	if _, err := tx.ExecContext(ctx, `INSERT INTO intake.layouts (company_id, signature, layout) VALUES ($1, $2, $3::jsonb)
		ON CONFLICT (company_id, signature) DO UPDATE SET layout = excluded.layout, updated_at = now()`, company(tx), sig, jsonArg(l)); err != nil {
		return fmt.Errorf("intake: layout: %w", err)
	}
	return nil
}

// keep stores what was read and settles on the account.
func (s *Service) keep(ctx context.Context, tx platform.Tx, d *Document, st statement, layout *Layout) error {
	if _, err := getDoc(ctx, tx, d.ID, true); err != nil {
		return err
	}
	if d.AccountID == "" {
		list, err := s.books.BankAccounts(ctx, tx)
		if err != nil {
			return err
		}
		d.AccountID = pickAccount(st, list)
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM intake.lines WHERE document_id = $1::uuid`, d.ID); err != nil {
		return fmt.Errorf("intake: clear lines: %w", err)
	}
	if err := addLines(ctx, tx, d.ID, st.Lines); err != nil {
		return err
	}
	if err := saveLayout(ctx, tx, d.ID, layout); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx, `
		UPDATE intake.documents SET source = $2, account_id = NULLIF($3,'')::uuid, account_hint = $4, bank_name = $5, currency = $6,
		       pages = $7, period_start = NULLIF($8,'')::date, period_end = NULLIF($9,'')::date, opening = $10, closing = $11, updated_at = now()
		WHERE id = $1::uuid`, d.ID, st.Source, d.AccountID, st.Hint, st.Bank, st.Currency, st.Pages, st.From, st.To,
		moneyArg(st.Opening), moneyArg(st.Closing))
	if err != nil {
		return fmt.Errorf("intake: store statement: %w", err)
	}
	d.Source, d.AccountHint, d.Currency, d.Opening, d.Closing = st.Source, st.Hint, st.Currency, st.Opening, st.Closing
	return nil
}

// pickAccount finds the account a statement is of: by its last digits, or
// because no other fits. "" leaves it to a person.
func pickAccount(st statement, list []contracts.BankAccount) string {
	var fit, hit []contracts.BankAccount
	for _, a := range list {
		if !a.Active || st.Currency != "" && a.Currency != st.Currency || st.Card != nil && a.Card != *st.Card {
			continue
		}
		n := lastDigits(a.Number)
		switch {
		case st.Hint != "" && n == st.Hint:
			hit = append(hit, a)
		case st.Hint == "" || n == "":
			fit = append(fit, a)
		}
	}
	if len(hit) > 0 {
		fit = hit
	}
	if len(fit) == 1 {
		return fit[0].ID
	}
	return ""
}

func loadKnown(ctx context.Context, tx platform.Tx, sig string) (l Layout, found bool, err error) {
	var j string
	err = tx.QueryRowContext(ctx, `SELECT layout::text FROM intake.layouts WHERE company_id = $1::uuid AND signature = $2`, company(tx), sig).Scan(&j)
	if errors.Is(err, sql.ErrNoRows) {
		return l, false, nil
	}
	if err == nil {
		err = unmarshal(j, &l)
	}
	if err != nil {
		return l, false, fmt.Errorf("intake: layout: %w", err)
	}
	return l, true, nil
}

// Overview is what the module's page shows first.
type Overview struct {
	Enabled  bool    `json:"enabled"`
	Storage  bool    `json:"storage"`
	AI       bool    `json:"ai"`
	Model    string  `json:"model"`
	Limit    int64   `json:"monthly_tokens"`
	Used     int64   `json:"used_tokens"`
	CostUSD  float64 `json:"cost_usd"` // 0: the prices are not known
	PDFTools bool    `json:"pdf_tools"`
}

// Overview tells what the module can do for a company.
func (s *Service) Overview(ctx context.Context, tx platform.Tx) (Overview, error) {
	set, err := getSettings(ctx, tx)
	if err != nil {
		return Overview{}, err
	}
	in, out, err := used(ctx, tx)
	_, noText := s.tools.find(s.tools.PDFToText, "pdftotext")
	_, noImage := s.tools.find(s.tools.PDFToPPM, "pdftoppm")
	return Overview{Enabled: set.Enabled, Storage: s.files.Enabled(), AI: s.ai.cfg.Enabled(), Model: s.ai.cfg.Model,
		Limit: set.MonthlyTokens, Used: in + out, PDFTools: noText == nil && noImage == nil,
		CostUSD: (float64(in)*s.ai.cfg.PriceIn + float64(out)*s.ai.cfg.PriceOut) / 1e6}, err
}

// SaveSettings turns the module on or off and sets the monthly limit.
func (s *Service) SaveSettings(ctx context.Context, tx platform.Tx, in Settings) (Overview, error) {
	if in.MonthlyTokens < 0 || in.MonthlyTokens > 1_000_000_000 {
		return Overview{}, refuse("bad_limit", "the monthly limit is between 0 and 1,000,000,000 tokens")
	}
	before, err := getSettings(ctx, tx)
	if err != nil {
		return Overview{}, err
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO intake.settings (company_id, enabled, monthly_tokens, updated_by) VALUES ($1, $2, $3, NULLIF($4,'')::uuid)
		ON CONFLICT (company_id) DO UPDATE SET enabled = excluded.enabled, monthly_tokens = excluded.monthly_tokens,
		       updated_at = now(), updated_by = excluded.updated_by`,
		company(tx), in.Enabled, in.MonthlyTokens, string(tx.UserID())); err != nil {
		return Overview{}, fmt.Errorf("intake: save settings: %w", err)
	}
	if err := s.audit.Record(ctx, tx, audit.Entry{Action: "intake.settings", Entity: "intake.settings",
		EntityID: company(tx), Before: before, After: in}); err != nil {
		return Overview{}, err
	}
	return s.Overview(ctx, tx)
}

// Test asks the model a question to see that it answers and reads pictures.
func (s *Service) Test(ctx context.Context, c platform.CompanyID) (TestResult, error) {
	m := s.meter(ctx, c, "")
	if err := m.allow(); err != nil {
		return TestResult{}, err
	}
	return s.ai.test(ctx, func(a answer) { m.spend("test", a) })
}

// listSince keeps the list of documents short: a year is plenty.
const listSince = 400 * 24 * time.Hour

// List returns the documents, newest first.
func (s *Service) List(ctx context.Context, tx platform.Tx) ([]Document, error) {
	rows, err := tx.QueryContext(ctx, `SELECT `+docCols+` FROM intake.documents d
		WHERE d.company_id = $1::uuid AND d.status <> 'discarded'
		  AND (d.created_at >= $2 OR d.status NOT IN ('done', 'failed'))
		ORDER BY d.created_at DESC, d.id LIMIT 500`, company(tx), time.Now().Add(-listSince))
	if err != nil {
		return nil, fmt.Errorf("intake: list: %w", err)
	}
	defer func() { _ = rows.Close() }()
	out := make([]Document, 0)
	at := map[string]int{}
	for rows.Next() {
		d, err := scanDoc(rows.Scan)
		if err != nil {
			return nil, err
		}
		at[d.ID] = len(out)
		out = append(out, d)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	_ = rows.Close()
	counts, err := tx.QueryContext(ctx, `SELECT document_id::text, status, count(*) FROM intake.lines WHERE company_id = $1::uuid GROUP BY 1, 2`, company(tx))
	if err != nil {
		return nil, fmt.Errorf("intake: list: %w", err)
	}
	defer func() { _ = counts.Close() }()
	for counts.Next() {
		var id, status string
		var n int
		if err := counts.Scan(&id, &status, &n); err != nil {
			return nil, err
		}
		if i, ok := at[id]; ok {
			out[i].Counts[status] = n
		}
	}
	return out, counts.Err()
}
