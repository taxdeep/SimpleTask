package fx

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgconn"

	currencyapi "citus/core/currency/api"
	"citus/core/engineapi"
	glapi "citus/core/gl/api"
	gl_domain "citus/core/gl/domain"
	"citus/core/platform"
	"citus/modules/accounting/bizdoc"
)

// Period-end exchange revaluation (docs/fx-revaluation.md). The rules follow
// ERPNext's Exchange Rate Revaluation where they fit: value every open
// foreign balance at the day's rate and post the difference as an unrealized
// gain or loss. They differ in three ways: receivables and payables are taken
// from the open documents, the entry is reversed the next day in the same
// request, and only base amounts are posted, never offsetting foreign ones.

// Revaluer posts and undoes revaluations.
type Revaluer struct{ eng engineapi.Engine }

// NewRevaluer constructs the revaluation service.
func NewRevaluer(eng engineapi.Engine) *Revaluer { return &Revaluer{eng: eng} }

// Preview is what a revaluation on a date would post.
type Preview struct {
	Date         string      `json:"date"`
	ReversalDate string      `json:"reversal_date"`
	Base         string      `json:"base"`
	Lines        []RevalLine `json:"lines"`
	// Undeposited is foreign money the revaluation does not reach.
	Undeposited []Undeposited `json:"undeposited"`
	// Existing is the run already posted for the date, "" for none.
	Existing string `json:"existing"`
	// Problem is why it cannot be posted now: an error code, "" for none.
	Problem string `json:"problem"`
}

// Run is a posted revaluation.
type Run struct {
	ID         string         `json:"id"`
	Date       string         `json:"date"`
	Status     string         `json:"status"` // active, undone
	Unrealized platform.Money `json:"unrealized"`
	Residual   platform.Money `json:"residual"`
	EntryID    string         `json:"entry_id"`
	ReversalID string         `json:"reversal_entry_id"`
	ResidualID string         `json:"residual_entry_id"`
	CreatedAt  string         `json:"created_at"`
	CreatedBy  string         `json:"created_by_name"`
	UndoneAt   string         `json:"undone_at"`
	// Stale: the books of the date have changed since, so the run no longer
	// shows the right difference. Only told while its period is open.
	Stale bool        `json:"stale"`
	Base  string      `json:"base"`
	Lines []RevalLine `json:"lines,omitempty"`

	periodOpen bool
}

func parseDate(s string) (time.Time, error) {
	d, err := time.Parse("2006-01-02", s)
	if err != nil {
		return d, gl_domain.Refuse("gl.bad_date", "date must be YYYY-MM-DD")
	}
	return d, nil
}

func nextDay(d time.Time) string { return d.AddDate(0, 0, 1).Format("2006-01-02") }

// Preview values the balances of a date. Rates replace the published ones per
// currency; a currency without a rate stays unvalued.
func (s *Revaluer) Preview(ctx context.Context, tx platform.Tx, date string, rates map[string]platform.Money) (Preview, error) {
	day, err := parseDate(date)
	if err != nil {
		return Preview{}, err
	}
	// A day the clock of the server may not have reached yet is allowed.
	if day.After(time.Now().AddDate(0, 0, 1)) {
		return Preview{}, gl_domain.Refuse("fx.future_date", "%s is in the future: it has no closing rate yet", date)
	}
	p := Preview{Date: date, ReversalDate: nextDay(day)}
	if p.Base, err = glapi.BaseCurrency(ctx, tx); err != nil {
		return p, err
	}
	var skip []string
	run, err := activeRun(ctx, tx, date)
	if err != nil {
		return p, err
	}
	if run != nil {
		p.Existing, skip = run.ID, run.entries()
	}
	if p.Problem, err = periodProblem(ctx, tx, p.Date, p.ReversalDate); err != nil {
		return p, err
	}
	if p.Lines, err = balances(ctx, tx, date, skip); err != nil {
		return p, err
	}
	if p.Undeposited, err = undeposited(ctx, tx, date); err != nil {
		return p, err
	}
	choice, err := lastChoice(ctx, tx, date)
	if err != nil {
		return p, err
	}
	// The rates come last: they may ask a source on the internet.
	type known struct {
		rate platform.Money
		on   string
	}
	seen := map[string]known{}
	for i := range p.Lines {
		l := &p.Lines[i]
		if inc, ok := choice[l.Key]; ok {
			l.Included = inc
		}
		if l.Residual {
			l.Gain = platform.ZeroMoney().Sub(l.Book)
			continue
		}
		k, ok := seen[l.Currency]
		if !ok {
			if given := rates[l.Currency]; !given.IsZero() {
				k = known{rate: given}
			} else if r, err := s.eng.Currency().Rates().LookupOrFetch(ctx, tx, l.Currency, currencyapi.RateClosing, platform.Date(date)); err == nil {
				k = known{r.Rate, string(r.EffectiveDate)}
			}
			seen[l.Currency] = k
		}
		if k.rate.IsZero() {
			continue
		}
		l.Rate, l.RateDate = k.rate.String(), k.on
		l.price(k.rate)
	}
	return p, nil
}

// lastChoice is what the user ticked in the latest standing run up to a date.
func lastChoice(ctx context.Context, tx platform.Tx, date string) (map[string]bool, error) {
	rows, err := tx.QueryContext(ctx, `
		SELECT a.code || ':' || l.currency, l.included
		FROM fx.revaluation_lines l JOIN gl.accounts a ON a.id = l.account_id
		WHERE l.revaluation_id = (
		    SELECT id FROM fx.revaluations WHERE company_id = $1 AND status = 'active' AND reval_date <= $2::date
		    ORDER BY reval_date DESC LIMIT 1)`, string(tx.CompanyID()), date)
	if err != nil {
		return nil, fmt.Errorf("fx: last choice: %w", err)
	}
	defer rows.Close()
	out := map[string]bool{}
	for rows.Next() {
		var k string
		var inc bool
		if err := rows.Scan(&k, &inc); err != nil {
			return nil, err
		}
		out[k] = inc
	}
	return out, rows.Err()
}

// periodProblem is the code of what stops postings on the two dates.
func periodProblem(ctx context.Context, tx platform.Tx, date, next string) (string, error) {
	for _, d := range []struct{ on, code string }{{date, "fx.period_not_open"}, {next, "fx.next_period_not_open"}} {
		var open bool
		if err := tx.QueryRowContext(ctx, `
			SELECT EXISTS (SELECT 1 FROM gl.periods WHERE company_id = $1 AND status = 'open'
			               AND $2::date BETWEEN start_date AND end_date)`, string(tx.CompanyID()), d.on).Scan(&open); err != nil {
			return "", fmt.Errorf("fx: period of %s: %w", d.on, err)
		}
		if !open {
			return d.code, nil
		}
	}
	return "", nil
}

// PostInput asks for a revaluation.
type PostInput struct {
	Date  string
	Rates map[string]platform.Money
	// Exclude and Include override what is revalued, by line key.
	Exclude, Include []string
	// Expected is the total difference the user saw; the run is refused when
	// the books have changed since.
	Expected platform.Money
}

// Post revalues the balances of a date and reverses it on the next day.
func (s *Revaluer) Post(ctx context.Context, tx platform.Tx, in PostInput) (Run, error) {
	p, err := s.Preview(ctx, tx, in.Date, in.Rates)
	if err != nil {
		return Run{}, err
	}
	switch {
	case p.Existing != "":
		return Run{}, already(in.Date)
	case p.Problem == "fx.period_not_open":
		return Run{}, gl_domain.Refuse(p.Problem, "the period of %s is not open", p.Date)
	case p.Problem != "":
		return Run{}, gl_domain.Refuse(p.Problem, "the period of %s, the day of the reversal, is not open", p.ReversalDate)
	case len(p.Lines) == 0:
		return Run{}, gl_domain.Refuse("fx.nothing", "there is no foreign balance on %s", p.Date)
	}
	pick := map[string]bool{}
	for _, k := range in.Exclude {
		pick[k] = false
	}
	for _, k := range in.Include {
		pick[k] = true
	}
	var unrealized, residual platform.Money
	var open, left []glapi.Line
	for i := range p.Lines {
		l := &p.Lines[i]
		if inc, ok := pick[l.Key]; ok {
			l.Included = inc
		}
		if !l.Included {
			continue
		}
		if l.Residual {
			residual = residual.Add(l.Gain)
			left = appendBase(left, *l, "Exchange difference left on an emptied "+l.Currency+" account")
			continue
		}
		if l.Rate == "" {
			return Run{}, gl_domain.Refuse("fx.rate_missing", "enter the %s rate for %s", l.Currency, p.Date)
		}
		unrealized = unrealized.Add(l.Gain)
		open = appendBase(open, *l, fmt.Sprintf("%s %s @ %s", l.Currency, l.Foreign.Decimal().StringFixed(2), l.Rate))
	}
	if !unrealized.Add(residual).Equal(in.Expected) {
		return Run{}, gl_domain.Refuse("fx.changed", "the balances have changed: the difference is now %s", unrealized.Add(residual))
	}

	var id string
	err = tx.QueryRowContext(ctx, `
		INSERT INTO fx.revaluations (company_id, reval_date, unrealized, residual, created_by)
		VALUES ($1, $2::date, $3, $4, NULLIF($5, '')::uuid) RETURNING id::text`,
		string(tx.CompanyID()), p.Date, unrealized.String(), residual.String(), string(tx.UserID())).Scan(&id)
	var pg *pgconn.PgError
	if errors.As(err, &pg) && pg.ConstraintName == "ux_fx_revaluations_active" {
		return Run{}, already(in.Date) // posted meanwhile
	}
	if err != nil {
		return Run{}, fmt.Errorf("fx: insert revaluation: %w", err)
	}

	post := func(kind, on, memo string, lines []glapi.Line, gain platform.Money, role glapi.Role) (string, error) {
		if len(lines) == 0 {
			return "", nil
		}
		if !gain.IsZero() {
			code, err := glapi.RoleCode(ctx, tx, role)
			if err != nil {
				return "", err
			}
			one := platform.NewMoneyFromInt(1)
			g := glapi.Line{AccountCode: code, Currency: p.Base, Rate: one}
			if gain.Cmp(platform.ZeroMoney()) > 0 {
				g.Credit, g.BaseCredit = gain, gain
			} else {
				loss := platform.ZeroMoney().Sub(gain)
				g.Debit, g.BaseDebit = loss, loss
			}
			lines = append(append([]glapi.Line(nil), lines...), g)
		}
		e, err := s.eng.GL().Poster().Post(ctx, tx, glapi.PostRequest{
			IdempotencyKey: "fx:reval:" + id + ":" + kind,
			Source:         glapi.SourceRef{Module: glapi.SourceFX, ID: "revaluation " + p.Date},
			EntryDate:      platform.Date(on),
			EntryType:      glapi.EntryAdjusting,
			Memo:           memo,
			Lines:          lines,
		})
		if err != nil {
			return "", fmt.Errorf("fx: post %s: %w", kind, err)
		}
		return e.EntryID, nil
	}
	entry, err := post("entry", p.Date, "Exchange revaluation "+p.Date, open, unrealized, glapi.RoleFXUnrealized)
	if err != nil {
		return Run{}, err
	}
	// The opposite is an entry of its own, not a reversal of the first, so
	// that undoing the run can still reverse both.
	back := make([]glapi.Line, len(open))
	for i, l := range open {
		l.BaseDebit, l.BaseCredit = l.BaseCredit, l.BaseDebit
		back[i] = l
	}
	reversal, err := post("reversal", p.ReversalDate, "Exchange revaluation "+p.Date+" taken back", back,
		platform.ZeroMoney().Sub(unrealized), glapi.RoleFXUnrealized)
	if err != nil {
		return Run{}, err
	}
	cleared, err := post("residual", p.Date, "Exchange differences on emptied accounts "+p.Date, left, residual, glapi.RoleFXGainLoss)
	if err != nil {
		return Run{}, err
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE fx.revaluations SET entry_id = NULLIF($2, '')::uuid, reversal_entry_id = NULLIF($3, '')::uuid,
		       residual_entry_id = NULLIF($4, '')::uuid
		WHERE id = $1::uuid`, id, entry, reversal, cleared); err != nil {
		return Run{}, fmt.Errorf("fx: record entries: %w", err)
	}
	for i, l := range p.Lines {
		docs, err := json.Marshal(l.Docs)
		if err != nil {
			return Run{}, err
		}
		rate := l.Rate
		if rate == "" {
			rate = "0"
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO fx.revaluation_lines (revaluation_id, company_id, position, scope, account_id, currency, included,
			    foreign_amount, book_amount, new_amount, fx_rate, rate_date, documents)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, NULLIF($12, '')::date, $13::jsonb)`,
			id, string(tx.CompanyID()), i+1, l.Scope, l.accountID, l.Currency, l.Included, l.Foreign.String(), l.Book.String(),
			l.Value.String(), rate, l.RateDate, string(docs)); err != nil {
			return Run{}, fmt.Errorf("fx: insert line: %w", err)
		}
	}
	return s.Get(ctx, tx, id)
}

func already(date string) error {
	return gl_domain.Refuse("fx.already_revalued", "%s is already revalued; undo that first", date)
}

// appendBase adds the ledger line that moves a balance to its new value; a
// balance already there needs none.
func appendBase(lines []glapi.Line, l RevalLine, memo string) []glapi.Line {
	if l.Gain.IsZero() {
		return lines
	}
	rate := platform.NewMoneyFromInt(1)
	if l.Rate != "" {
		rate = amount(l.Rate)
	}
	g := glapi.Line{AccountCode: l.AccountCode, Currency: l.Currency, Rate: rate, Memo: memo}
	if l.Gain.Cmp(platform.ZeroMoney()) > 0 {
		g.BaseDebit = l.Gain
	} else {
		g.BaseCredit = platform.ZeroMoney().Sub(l.Gain)
	}
	return append(lines, g)
}

const runColumns = `
	SELECT r.id::text, r.reval_date::text, r.status, r.unrealized::text, r.residual::text,
	       COALESCE(r.entry_id::text, ''), COALESCE(r.reversal_entry_id::text, ''), COALESCE(r.residual_entry_id::text, ''),
	       r.created_at, COALESCE(r.created_by::text, ''), r.undone_at,
	       EXISTS (SELECT 1 FROM gl.periods p WHERE p.company_id = r.company_id AND p.status = 'open'
	               AND r.reval_date BETWEEN p.start_date AND p.end_date)
	FROM fx.revaluations r WHERE r.company_id = $1 `

func scanRun(row interface{ Scan(...any) error }) (Run, error) {
	var r Run
	var unrealized, residual string
	var created time.Time
	var undone sql.NullTime
	if err := row.Scan(&r.ID, &r.Date, &r.Status, &unrealized, &residual, &r.EntryID, &r.ReversalID, &r.ResidualID,
		&created, &r.CreatedBy, &undone, &r.periodOpen); err != nil {
		return r, err
	}
	r.Unrealized, r.Residual = amount(unrealized), amount(residual)
	r.CreatedAt = created.UTC().Format(time.RFC3339)
	if undone.Valid {
		r.UndoneAt = undone.Time.UTC().Format(time.RFC3339)
	}
	return r, nil
}

// entries are the ids of the run's entries on its own date.
func (r Run) entries() []string {
	out := []string{}
	for _, e := range []string{r.EntryID, r.ResidualID} {
		if e != "" {
			out = append(out, e)
		}
	}
	return out
}

// activeRun is the standing run of a date, nil for none.
func activeRun(ctx context.Context, tx platform.Tx, date string) (*Run, error) {
	r, err := scanRun(tx.QueryRowContext(ctx, runColumns+`AND r.status = 'active' AND r.reval_date = $2::date`,
		string(tx.CompanyID()), date))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("fx: read revaluation: %w", err)
	}
	return &r, nil
}

// stale compares the balances a run was posted on with today's books.
func stale(ctx context.Context, tx platform.Tx, r Run) (bool, error) {
	if r.Status != "active" || !r.periodOpen {
		return false, nil
	}
	now, err := balances(ctx, tx, r.Date, r.entries())
	if err != nil {
		return false, err
	}
	then, err := runLines(ctx, tx, r.ID)
	if err != nil {
		return false, err
	}
	if len(now) != len(then) {
		return true, nil
	}
	for i := range now {
		if now[i].Key != then[i].Key || !now[i].Foreign.Equal(then[i].Foreign) || !now[i].Book.Equal(then[i].Book) {
			return true, nil
		}
	}
	return false, nil
}

func runLines(ctx context.Context, tx platform.Tx, id string) ([]RevalLine, error) {
	rows, err := tx.QueryContext(ctx, `
		SELECT a.code || ':' || l.currency, l.scope, a.code, a.name, l.currency, l.included, l.foreign_amount::text,
		       l.book_amount::text, l.new_amount::text, CASE WHEN l.fx_rate > 0 THEN trim_scale(l.fx_rate)::text ELSE '' END,
		       COALESCE(l.rate_date::text, ''), l.documents::text
		FROM fx.revaluation_lines l JOIN gl.accounts a ON a.id = l.account_id
		WHERE l.revaluation_id = $1::uuid ORDER BY l.position`, id)
	if err != nil {
		return nil, fmt.Errorf("fx: read lines: %w", err)
	}
	defer rows.Close()
	out := []RevalLine{}
	for rows.Next() {
		var l RevalLine
		var foreign, book, value, docs string
		if err := rows.Scan(&l.Key, &l.Scope, &l.AccountCode, &l.AccountName, &l.Currency, &l.Included, &foreign, &book, &value,
			&l.Rate, &l.RateDate, &docs); err != nil {
			return nil, err
		}
		l.Foreign, l.Book, l.Value = amount(foreign), amount(book), amount(value)
		l.Residual = l.Foreign.IsZero()
		if l.Residual || l.Rate != "" {
			l.Gain = l.Value.Sub(l.Book)
		}
		if err := json.Unmarshal([]byte(docs), &l.Docs); err != nil {
			return nil, fmt.Errorf("fx: read documents: %w", err)
		}
		if l.Docs == nil {
			l.Docs = []RevalDoc{}
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

// Get reads one run with its lines.
func (s *Revaluer) Get(ctx context.Context, tx platform.Tx, id string) (Run, error) {
	r, err := scanRun(tx.QueryRowContext(ctx, runColumns+`AND r.id::text = $2`, string(tx.CompanyID()), id))
	if errors.Is(err, sql.ErrNoRows) {
		return r, gl_domain.Refuse("fx.not_found", "revaluation not found")
	}
	if err != nil {
		return r, fmt.Errorf("fx: read revaluation: %w", err)
	}
	if r.Lines, err = runLines(ctx, tx, id); err != nil {
		return r, err
	}
	return r, complete(ctx, tx, &r)
}

// complete adds what is not stored with a run.
func complete(ctx context.Context, tx platform.Tx, r *Run) (err error) {
	if r.Base, err = glapi.BaseCurrency(ctx, tx); err != nil {
		return err
	}
	if r.CreatedBy, err = bizdoc.UserName(ctx, tx, r.CreatedBy); err != nil {
		return err
	}
	r.Stale, err = stale(ctx, tx, *r)
	return err
}

// List returns the latest runs, newest date first.
func (s *Revaluer) List(ctx context.Context, tx platform.Tx) ([]Run, error) {
	rows, err := tx.QueryContext(ctx, runColumns+`ORDER BY r.reval_date DESC, r.created_at DESC LIMIT 60`, string(tx.CompanyID()))
	if err != nil {
		return nil, fmt.Errorf("fx: list revaluations: %w", err)
	}
	defer rows.Close()
	out := []Run{}
	for rows.Next() {
		r, err := scanRun(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()
	for i := range out {
		if err := complete(ctx, tx, &out[i]); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// Undo reverses the entries of a run, each on its own date, so the books are
// as if it had not been posted. Both periods must still be open.
func (s *Revaluer) Undo(ctx context.Context, tx platform.Tx, id string) (Run, error) {
	r, err := s.Get(ctx, tx, id)
	if err != nil {
		return r, err
	}
	// The status is read again under the lock.
	var status string
	if err := tx.QueryRowContext(ctx, `SELECT status FROM fx.revaluations WHERE id = $1::uuid FOR UPDATE`, id).Scan(&status); err != nil {
		return r, fmt.Errorf("fx: lock revaluation: %w", err)
	}
	if status != "active" {
		return r, gl_domain.Refuse("fx.already_undone", "this revaluation is already undone")
	}
	day, err := parseDate(r.Date)
	if err != nil {
		return r, err
	}
	for _, e := range []struct{ id, on string }{{r.EntryID, r.Date}, {r.ReversalID, nextDay(day)}, {r.ResidualID, r.Date}} {
		if e.id == "" {
			continue
		}
		if _, err := s.eng.GL().Poster().Reverse(ctx, tx, glapi.ReverseRequest{
			IdempotencyKey: "fx:undo:" + e.id,
			EntryID:        e.id,
			ReverseDate:    platform.Date(e.on),
			Reason:         "Exchange revaluation " + r.Date + " undone",
			Source:         glapi.SourceRef{Module: glapi.SourceFX, ID: "revaluation " + r.Date},
		}); err != nil {
			return r, fmt.Errorf("fx: undo: %w", err)
		}
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE fx.revaluations SET status = 'undone', undone_at = now(), undone_by = NULLIF($2, '')::uuid
		WHERE id = $1::uuid`, id, string(tx.UserID())); err != nil {
		return r, fmt.Errorf("fx: mark undone: %w", err)
	}
	return s.Get(ctx, tx, id)
}

// Check tells the month-end close whether a date still needs a revaluation.
type Check struct {
	// Needed: there are foreign balances that are revalued by default.
	Needed bool `json:"needed"`
	// Run is the standing run of the date, "" for none; Stale as in Run.
	Run   string `json:"run"`
	Stale bool   `json:"stale"`
}

// CheckDate reports the state of a date without looking up any rate.
func (s *Revaluer) CheckDate(ctx context.Context, tx platform.Tx, date string) (Check, error) {
	var c Check
	if _, err := parseDate(date); err != nil {
		return c, err
	}
	r, err := activeRun(ctx, tx, date)
	if err != nil {
		return c, err
	}
	if r != nil {
		c.Run = r.ID
		c.Stale, err = stale(ctx, tx, *r)
		return c, err
	}
	lines, err := balances(ctx, tx, date, nil)
	for _, l := range lines {
		c.Needed = c.Needed || l.Included && !l.Residual
	}
	return c, err
}
