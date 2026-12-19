package payroll_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/shopspring/decimal"

	"citus/core/engine"
	gl_service "citus/core/gl/service"
	gl_store "citus/core/gl/store"
	"citus/core/platform"
	engsetup "citus/core/setup"
	"citus/core/testdb"
	"citus/modules/payroll"
)

type fixture struct {
	t   *testing.T
	db  *platform.DB
	cid platform.CompanyID
	svc *payroll.Service
}

// newFixture provisions a real company (full migrations, default chart, the
// current and next fiscal year's periods) on its own database.
func newFixture(t *testing.T) *fixture {
	pool := testdb.Fresh(t)
	adm, err := engsetup.NewService(pool).CreateFirstAdmin(context.Background(),
		"owner@example.com", "correct-horse-battery-9", "Payroll Books", "CAD")
	if err != nil {
		t.Fatalf("setup: %v", err)
	}
	db := platform.NewDB(pool, platform.DBConfig{})
	glStore := gl_store.New()
	eng := engine.New(db, engine.WithGLPoster(gl_service.NewService(glStore)), engine.WithGLReports(glStore))
	return &fixture{t: t, db: db, cid: platform.CompanyID(adm.CompanyID), svc: payroll.NewService(eng)}
}

func (f *fixture) tx(fn func(ctx context.Context, tx platform.Tx) error) error {
	return f.db.InTx(context.Background(), f.cid, func(tx platform.Tx) error {
		return fn(context.Background(), tx)
	})
}

func (f *fixture) must(err error) {
	f.t.Helper()
	if err != nil {
		f.t.Fatalf("%v", err)
	}
}

// code returns the payroll error code of err ("" if none).
func code(err error) string {
	var pe *payroll.Error
	if errors.As(err, &pe) {
		return pe.Code
	}
	if err != nil {
		return "other: " + err.Error()
	}
	return ""
}

func (f *fixture) wantCode(err error, want string) {
	f.t.Helper()
	if got := code(err); got != want {
		f.t.Fatalf("error code = %q, want %q", got, want)
	}
}

func dec(s string) decimal.Decimal { return decimal.RequireFromString(s) }

func eqd(t *testing.T, name string, got decimal.Decimal, want string) {
	t.Helper()
	if !got.Equal(dec(want)) {
		t.Errorf("%s = %s, want %s", name, got, want)
	}
}

func (f *fixture) employee(e payroll.Employee) payroll.Employee {
	f.t.Helper()
	var out payroll.Employee
	f.must(f.tx(func(ctx context.Context, tx platform.Tx) error {
		var err error
		out, err = f.svc.CreateEmployee(ctx, tx, e)
		return err
	}))
	return out
}

func salaried(no, province, salary string) payroll.Employee {
	return payroll.Employee{EmployeeNo: no, FirstName: "Emp", LastName: no, Province: province,
		PayFrequency: 26, PayType: "salary", AnnualSalary: dec(salary), HireDate: "2025-01-01"}
}

func (f *fixture) run(payDate string) (payroll.Run, error) {
	var r payroll.Run
	err := f.tx(func(ctx context.Context, tx platform.Tx) error {
		var err error
		r, err = f.svc.CreateRun(ctx, tx, payroll.RunInput{PayFrequency: 26,
			PeriodStart: "2026-01-01", PeriodEnd: "2026-01-14", PayDate: payDate})
		return err
	})
	return r, err
}

func (f *fixture) finalize(id string) (payroll.Run, error) {
	var r payroll.Run
	err := f.tx(func(ctx context.Context, tx platform.Tx) error {
		var err error
		r, err = f.svc.FinalizeRun(ctx, tx, id)
		return err
	})
	return r, err
}

func (f *fixture) reopen(id string) (payroll.Run, error) {
	var r payroll.Run
	err := f.tx(func(ctx context.Context, tx platform.Tx) error {
		var err error
		r, err = f.svc.ReopenRun(ctx, tx, id)
		return err
	})
	return r, err
}

// balances returns the net GL balance (debit − credit) of each payroll
// account, from posted journal lines.
func (f *fixture) balances() map[string]decimal.Decimal {
	out := map[string]decimal.Decimal{}
	f.must(f.tx(func(ctx context.Context, tx platform.Tx) error {
		rows, err := tx.QueryContext(ctx, `
			SELECT a.code, COALESCE(SUM(l.base_debit - l.base_credit), 0)
			FROM gl.accounts a LEFT JOIN gl.journal_lines l ON l.account_id = a.id
			WHERE a.company_id = $1 AND a.code IN ('2300','2310','6100','6110')
			GROUP BY a.code`, string(f.cid))
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var c string
			var v decimal.Decimal
			if err := rows.Scan(&c, &v); err != nil {
				return err
			}
			out[c] = v
		}
		return rows.Err()
	}))
	return out
}

func lineFor(r payroll.Run, no string) payroll.Line {
	for _, l := range r.Lines {
		if l.EmployeeNo == no {
			return l
		}
	}
	return payroll.Line{}
}

func TestPayRunLifecycle(t *testing.T) {
	f := newFixture(t)

	// Settings create the default payroll accounts on first use.
	f.must(f.tx(func(ctx context.Context, tx platform.Tx) error {
		st, err := f.svc.GetSettings(ctx, tx)
		if err == nil && (st.WagesExpenseAccount != "6100" || len(st.Editions) == 0) {
			t.Errorf("settings: %+v", st)
		}
		return err
	}))

	f.employee(salaried("E1", "ON", "52000")) // 2,000.00 a pay
	f.employee(payroll.Employee{EmployeeNo: "E2", FirstName: "Hour", LastName: "Ly", Province: "BC",
		PayFrequency: 26, PayType: "hourly", HourlyRate: dec("25"), DefaultHours: dec("80"), HireDate: "2025-06-01"})
	// Not in a biweekly run: monthly, and hired after the period.
	f.employee(payroll.Employee{EmployeeNo: "E3", FirstName: "Mon", LastName: "Thly", Province: "AB",
		PayFrequency: 12, PayType: "salary", AnnualSalary: dec("60000"), HireDate: "2025-01-01"})
	f.employee(payroll.Employee{EmployeeNo: "E4", FirstName: "New", LastName: "Hire", Province: "ON",
		PayFrequency: 26, PayType: "salary", AnnualSalary: dec("40000"), HireDate: "2026-02-01"})

	// Input validation.
	err := f.tx(func(ctx context.Context, tx platform.Tx) error {
		_, err := f.svc.CreateEmployee(ctx, tx, salaried("Q1", "QC", "50000"))
		return err
	})
	f.wantCode(err, "payroll.employee.quebec_unsupported")
	err = f.tx(func(ctx context.Context, tx platform.Tx) error {
		_, err := f.svc.CreateEmployee(ctx, tx, salaried("E1", "ON", "50000"))
		return err
	})
	f.wantCode(err, "payroll.employee.duplicate_number")
	_, err = f.run("2025-12-31")
	f.wantCode(err, "payroll.run.no_rates")

	r1, err := f.run("2026-01-16")
	f.must(err)
	if len(r1.Lines) != 2 {
		t.Fatalf("run lines = %d, want 2 (E1, E2)", len(r1.Lines))
	}
	// E1 matches the hand-worked T4127 example in calc_test.go.
	l := lineFor(r1, "E1")
	eqd(t, "E1 gross", l.Gross, "2000")
	eqd(t, "E1 CPP", l.CPP, "110.99")
	eqd(t, "E1 EI", l.EI, "32.60")
	eqd(t, "E1 federal", l.FederalTax, "163.23")
	eqd(t, "E1 provincial", l.ProvincialTax, "91.60")
	eqd(t, "E1 net", l.Net, "1601.58")
	eqd(t, "E2 gross", lineFor(r1, "E2").Gross, "2000")

	// Hours drive an hourly employee's gross.
	f.must(f.tx(func(ctx context.Context, tx platform.Tx) error {
		h := dec("72.5")
		var err error
		r1, err = f.svc.UpdateLine(ctx, tx, r1.ID, lineFor(r1, "E2").ID, payroll.LineInput{Hours: &h})
		return err
	}))
	eqd(t, "E2 gross after hours", lineFor(r1, "E2").Gross, "1812.5")

	r1, err = f.finalize(r1.ID)
	f.must(err)
	if r1.Status != "finalized" || r1.GLEntryID == "" {
		t.Fatalf("finalized run: %+v", r1)
	}
	tot := r1.Totals
	b := f.balances()
	eqd(t, "6100 wages", b["6100"], tot.Gross.String())
	eqd(t, "6110 employer", b["6110"], tot.EmployerCost.String())
	eqd(t, "2300 remittance", b["2300"], tot.Remittance.Neg().String())
	eqd(t, "2310 net pay", b["2310"], tot.Net.Neg().String())
	eqd(t, "gross", tot.Gross, "3812.5")

	// A finalized run is frozen.
	err = f.tx(func(ctx context.Context, tx platform.Tx) error {
		_, err := f.svc.Recalculate(ctx, tx, r1.ID)
		return err
	})
	f.wantCode(err, "payroll.run.not_draft")

	// Runs finalize in pay-date order.
	r2, err := f.run("2026-01-30")
	f.must(err)
	early, err := f.run("2026-01-09")
	f.must(err)
	_, err = f.finalize(r2.ID)
	f.must(err)
	_, err = f.finalize(early.ID)
	f.wantCode(err, "payroll.run.out_of_order")
	f.must(f.tx(func(ctx context.Context, tx platform.Tx) error { return f.svc.DeleteRun(ctx, tx, early.ID) }))

	// Only the latest finalized run reopens; reopening reverses its entry.
	_, err = f.reopen(r1.ID)
	f.wantCode(err, "payroll.run.not_latest")
	before := f.balances()
	r2, err = f.reopen(r2.ID)
	f.must(err)
	if r2.Status != "draft" || r2.GLEntryID != "" {
		t.Fatalf("reopened run: %+v", r2)
	}
	after := f.balances()
	eqd(t, "6100 after reopen", after["6100"], before["6100"].Sub(r2.Totals.Gross).String())
	eqd(t, "6100 back to run 1", after["6100"], b["6100"].String())

	// Finalizing again posts a fresh entry (new idempotency key).
	r2, err = f.finalize(r2.ID)
	f.must(err)
	eqd(t, "6100 after refinalize", f.balances()["6100"], before["6100"].String())

	// Deleting a finalized run is refused.
	err = f.tx(func(ctx context.Context, tx platform.Tx) error { return f.svc.DeleteRun(ctx, tx, r2.ID) })
	f.wantCode(err, "payroll.run.not_draft")
}

func TestYearToDateMaximums(t *testing.T) {
	f := newFixture(t)
	e := f.employee(salaried("E1", "ON", "130000")) // 5,000.00 a pay

	// Switched to Citus late in the year: seed what was already paid.
	f.must(f.tx(func(ctx context.Context, tx platform.Tx) error {
		_, err := f.svc.SetYTDOpening(ctx, tx, e.ID, payroll.YTDOpening{TaxYear: 2026,
			Gross: dec("70000"), Pensionable: dec("70000"), Insurable: dec("68900"),
			CPP: dec("4200"), EI: dec("1120"), FederalTax: dec("9000"), ProvincialTax: dec("4000")})
		return err
	}))
	r, err := f.run("2026-11-20")
	f.must(err)
	l := lineFor(r, "E1")
	eqd(t, "CPP capped", l.CPP, "30.45")
	eqd(t, "CPP2", l.CPP2, "16.00")
	eqd(t, "EI capped", l.EI, "3.07")
	_, err = f.finalize(r.ID)
	f.must(err)

	// The next pay sees the finalized one: every maximum is now reached.
	r2, err := f.run("2026-12-04")
	f.must(err)
	l = lineFor(r2, "E1")
	eqd(t, "CPP at max", l.CPP, "0")
	eqd(t, "EI at max", l.EI, "0")
	eqd(t, "CPP2 continues", l.CPP2, "200.00") // (75,000 + 5,000 − 75,000) × 4%

	// The opening can no longer change once a run of that year is final.
	err = f.tx(func(ctx context.Context, tx platform.Tx) error {
		_, err := f.svc.SetYTDOpening(ctx, tx, e.ID, payroll.YTDOpening{TaxYear: 2026})
		return err
	})
	f.wantCode(err, "payroll.ytd.locked")
}

func TestSettingsValidation(t *testing.T) {
	f := newFixture(t)
	var st payroll.Settings
	f.must(f.tx(func(ctx context.Context, tx platform.Tx) error {
		var err error
		st, err = f.svc.GetSettings(ctx, tx)
		return err
	}))
	try := func(mut func(*payroll.Settings), want string) {
		t.Helper()
		in := st
		mut(&in)
		err := f.tx(func(ctx context.Context, tx platform.Tx) error {
			_, err := f.svc.UpdateSettings(ctx, tx, in)
			return err
		})
		f.wantCode(err, want)
	}
	try(func(s *payroll.Settings) { s.NetPayPayableAccount = "2100" }, "payroll.settings.bad_account") // AP control account
	try(func(s *payroll.Settings) { s.WagesExpenseAccount = "2300" }, "payroll.settings.bad_account") // a liability
	try(func(s *payroll.Settings) { s.WagesExpenseAccount = "9999" }, "payroll.settings.account_not_found")
	try(func(s *payroll.Settings) { s.WagesExpenseAccount = "" }, "payroll.settings.account_required")
	try(func(s *payroll.Settings) { s.Version = 99; s.WagesExpenseAccount = "6000" }, "payroll.settings.version_conflict")
	try(func(s *payroll.Settings) { s.WagesExpenseAccount = "6000" }, "")
}

func TestHTTPErrors(t *testing.T) {
	f := newFixture(t)
	r := chi.NewRouter()
	payroll.NewServer(f.svc, f.db).Register(r)
	call := func(method, path, body string) (int, map[string]any) {
		req := httptest.NewRequest(method, "/api/c/"+string(f.cid)+"/payroll"+path, strings.NewReader(body))
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		var out map[string]any
		_ = json.Unmarshal(w.Body.Bytes(), &out)
		return w.Code, out
	}
	if c, _ := call("POST", "/employees", "{"); c != 400 {
		t.Errorf("bad JSON: %d", c)
	}
	c, out := call("POST", "/employees", `{"employee_no":"Q","first_name":"A","last_name":"B","province":"QC",
		"pay_frequency":26,"pay_type":"salary","annual_salary":"50000","hire_date":"2026-01-01"}`)
	if c != 422 || out["code"] != "payroll.employee.quebec_unsupported" {
		t.Errorf("QC: %d %v", c, out)
	}
	c, out = call("POST", "/employees", `{"employee_no":"A1","first_name":"A","last_name":"B","province":"ON",
		"pay_frequency":26,"pay_type":"salary","annual_salary":"52000","hire_date":"2026-01-01"}`)
	if c != 201 || out["annual_salary"] != "52000" {
		t.Errorf("create: %d %v", c, out)
	}
	if c, out = call("GET", "/runs/not-a-uuid", ""); c != 404 || out["code"] != "payroll.run.not_found" {
		t.Errorf("missing run: %d %v", c, out)
	}
	c, out = call("POST", "/runs", `{"pay_frequency":26,"period_start":"2026-03-02","period_end":"2026-03-15","pay_date":"2026-03-20"}`)
	if c != 201 {
		t.Fatalf("create run: %d %v", c, out)
	}
	tot := out["totals"].(map[string]any)
	if tot["gross"] != "2000" || tot["employees"] != float64(1) {
		t.Errorf("run totals: %v", tot)
	}
}
