package ai

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"slices"
	"time"

	"citus/core/audit"
	"citus/core/contracts"
	"citus/core/platform"
)

// Actions a model may set in motion (core/contracts/ai_action.go). This file
// decides whether one may run and keeps the record; what it does is up to the
// module that offers it.

var _ contracts.AIActions = (*Service)(nil)

// States of an action.
const (
	acProposed = "proposed"
	acDone     = "done"
	acFailed   = "failed"
	acClosed   = "closed"
	acUndone   = "undone"
)

// Offer adds actions of the modules. It is called while the program starts
// and panics on one that could not be controlled.
func (s *Service) Offer(actions ...contracts.AIAction) {
	for _, a := range actions {
		_, twice := s.action(a.ID)
		if a.ID == "" || twice || a.Run == nil || a.Role == "" || !json.Valid([]byte(a.Input)) ||
			!slices.Contains([]contracts.AILevel{contracts.AIRead, contracts.AIDraft, contracts.AIPost}, a.Level) {
			panic(fmt.Sprintf("ai: action %q is offered twice or is not complete", a.ID))
		}
		s.actions = append(s.actions, a)
	}
}

func (s *Service) action(id string) (contracts.AIAction, bool) {
	for _, a := range s.actions {
		if a.ID == id {
			return a, true
		}
	}
	return contracts.AIAction{}, false
}

// Tools implements contracts.AIActions.
func (s *Service) Tools(levels ...contracts.AILevel) (out []contracts.AIAction) {
	for _, a := range s.actions {
		if slices.Contains(levels, a.Level) {
			out = append(out, a)
		}
	}
	return out
}

func (s *Service) known(id string) (contracts.AIAction, error) {
	a, ok := s.action(id)
	if !ok {
		return a, refuse("no_action", "there is no action "+id)
	}
	return a, nil
}

func (s *Service) note(ctx context.Context, tx platform.Tx, what, id string, after map[string]any) error {
	return s.audit.Record(ctx, tx, audit.Entry{Action: "ai.action." + what, Entity: "ai.actions", EntityID: id, After: after})
}

func (s *Service) insert(ctx context.Context, tx platform.Tx, a contracts.AIAction, p contracts.AIProposal, status string, input []byte, out contracts.AIOutcome, problem error) (id string, err error) {
	code, text := codeOf(problem)
	err = tx.QueryRowContext(ctx, `
		INSERT INTO ai.actions (company_id, action, level, status, purpose, model, ref, summary, input,
		                        made_kind, made_id, made_no, entry_id, error_code, error_text, asked_by)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9::jsonb, $10, $11, $12, NULLIF($13,'')::uuid, $14, $15, NULLIF($16,'')::uuid)
		RETURNING id::text`,
		string(tx.CompanyID()), a.ID, string(a.Level), status, p.Purpose, p.Model, p.Ref, short(p.Summary, 300), string(input),
		out.Kind, out.ID, out.Number, out.EntryID, code, text, string(tx.UserID())).Scan(&id)
	if err != nil {
		return "", fmt.Errorf("ai: record action: %w", err)
	}
	what := map[string]string{acProposed: "propose", acDone: "run", acFailed: "fail"}[status]
	return id, s.note(ctx, tx, what, id, map[string]any{"action": a.ID, "summary": p.Summary, "model": p.Model, "error": code})
}

// Propose implements contracts.AIActions.
func (s *Service) Propose(ctx context.Context, tx platform.Tx, p contracts.AIProposal) (string, error) {
	a, err := s.known(p.Action)
	if err != nil {
		return "", err
	}
	input, err := json.Marshal(p.Input)
	if err != nil {
		return "", fmt.Errorf("ai: input of %s: %w", a.ID, err)
	}
	return s.insert(ctx, tx, a, p, acProposed, input, contracts.AIOutcome{}, nil)
}

// Call implements contracts.AIActions.
func (s *Service) Call(ctx context.Context, company platform.CompanyID, p contracts.AIProposal) (out contracts.AIOutcome, id string, err error) {
	a, err := s.known(p.Action)
	if err != nil {
		return out, "", err
	}
	f, ok := s.feature(p.Purpose)
	if !ok {
		return out, "", fmt.Errorf("ai: purpose %q is not registered", p.Purpose)
	}
	input, err := json.Marshal(p.Input)
	if err != nil {
		return out, "", fmt.Errorf("ai: input of %s: %w", a.ID, err)
	}
	ctx = platform.ContextAsAI(ctx)
	record := func(status string, problem error) error {
		return s.db.InTx(ctx, company, func(tx platform.Tx) (err error) {
			id, err = s.insert(ctx, tx, a, p, status, input, out, problem)
			return err
		})
	}
	err = s.db.InTx(ctx, company, func(tx platform.Tx) error {
		set, err := getSettings(ctx, tx)
		switch {
		case err != nil:
			return err
		case !set.Enabled:
			return refuse("off", "AI is not turned on for this company")
		case slices.Contains(set.Off, f.ID):
			return refuse("feature_off", "the company turned AI off for this")
		case !platform.ActorOf(ctx).Has(a.Role):
			return refuse("not_allowed", "the user may not do this: "+a.ID)
		case a.Level == contracts.AIPost:
			return nil
		case a.Level == contracts.AIRead:
			// Whatever the action does, the database lets it change nothing.
			if _, err := tx.ExecContext(ctx, `SET TRANSACTION READ ONLY`); err != nil {
				return fmt.Errorf("ai: read only: %w", err)
			}
		}
		out, err = a.Run(ctx, tx, contracts.AIRun{Input: input})
		return err
	})
	if err != nil {
		out = contracts.AIOutcome{}
		if e := record(acFailed, err); e != nil {
			log.Printf("ai: action %s: %v", a.ID, e)
		}
		return out, id, err
	}
	status := acDone
	if a.Level == contracts.AIPost {
		status = acProposed
	}
	return out, id, record(status, nil)
}

// Approve implements contracts.AIActions.
func (s *Service) Approve(ctx context.Context, tx platform.Tx, id string, input any) (out contracts.AIOutcome, err error) {
	if !isUUID(id) {
		return out, refuse("not_found", "proposal not found")
	}
	var name, status string
	err = tx.QueryRowContext(ctx, `SELECT action, status FROM ai.actions WHERE id = $1::uuid AND company_id = $2::uuid FOR UPDATE`,
		id, string(tx.CompanyID())).Scan(&name, &status)
	if errors.Is(err, sql.ErrNoRows) {
		return out, refuse("not_found", "proposal not found")
	}
	if err != nil {
		return out, fmt.Errorf("ai: proposal: %w", err)
	}
	a, err := s.known(name)
	if err != nil {
		return out, err
	}
	who := platform.ActorOf(ctx)
	switch {
	case !who.Person() || tx.UserID() == "":
		return out, refuse("needs_person", "only a signed-in person can approve this")
	case !who.Has(a.Role):
		return out, refuse("not_allowed", "you may not approve this")
	case status != acProposed:
		return out, refuse("decided", "this has already been decided")
	}
	approved, err := json.Marshal(input)
	if err != nil {
		return out, fmt.Errorf("ai: input of %s: %w", a.ID, err)
	}
	if out, err = a.Run(ctx, tx, contracts.AIRun{Key: "ai:" + id, Input: approved}); err != nil {
		return contracts.AIOutcome{}, err
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE ai.actions SET status = 'done', approved = $2::jsonb, made_kind = $3, made_id = $4, made_no = $5, entry_id = NULLIF($6,'')::uuid,
		       error_code = '', error_text = '', decided_by = $7::uuid, decided_at = now()
		WHERE id = $1::uuid`, id, string(approved), out.Kind, out.ID, out.Number, out.EntryID, string(tx.UserID())); err != nil {
		return contracts.AIOutcome{}, fmt.Errorf("ai: record approval: %w", err)
	}
	return out, s.note(ctx, tx, "approve", id, map[string]any{"action": a.ID, "made": out})
}

// Failed implements contracts.AIActions.
func (s *Service) Failed(ctx context.Context, company platform.CompanyID, id string, problem error) {
	if !isUUID(id) || problem == nil {
		return
	}
	code, text := codeOf(problem)
	// The person may be gone by now; the record is made all the same.
	ctx = context.WithoutCancel(ctx)
	if err := s.db.InTx(ctx, company, func(tx platform.Tx) error {
		res, err := tx.ExecContext(ctx, `UPDATE ai.actions SET error_code = $2, error_text = $3 WHERE id = $1::uuid AND status = 'proposed'`, id, code, text)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return nil
		}
		return s.note(ctx, tx, "fail", id, map[string]any{"error": code, "text": text})
	}); err != nil {
		log.Printf("ai: action %s: %v", id, err)
	}
}

// Close implements contracts.AIActions.
func (s *Service) Close(ctx context.Context, tx platform.Tx, id, why string) error {
	if !isUUID(id) {
		return nil
	}
	var status string
	err := tx.QueryRowContext(ctx, `
		UPDATE ai.actions SET status = CASE status WHEN 'proposed' THEN 'closed' ELSE 'undone' END,
		       error_code = '', error_text = $3, decided_by = COALESCE(NULLIF($4,'')::uuid, decided_by), decided_at = now()
		WHERE id = $1::uuid AND company_id = $2::uuid AND status IN ('proposed', 'done') RETURNING status`,
		id, string(tx.CompanyID()), short(why, 300), string(tx.UserID())).Scan(&status)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("ai: close action: %w", err)
	}
	what := "close"
	if status == acUndone {
		what = "undo"
	}
	return s.note(ctx, tx, what, id, map[string]any{"why": why})
}

// codeOf is an error as the record keeps it.
func codeOf(err error) (code, text string) {
	if err == nil {
		return "", ""
	}
	var e *contracts.AIError
	if errors.As(err, &e) {
		code = e.Code
	}
	return code, short(err.Error(), 500)
}

func short(s string, limit int) string {
	if r := []rune(s); len(r) > limit {
		return string(r[:limit])
	}
	return s
}

// ActionRecord is one action as its company sees it.
type ActionRecord struct {
	ID        string          `json:"id"`
	Seq       int64           `json:"seq"`
	Action    string          `json:"action"`
	Level     string          `json:"level"`
	Status    string          `json:"status"`
	Purpose   string          `json:"purpose"`
	Model     string          `json:"model"`
	Ref       string          `json:"ref"`
	Summary   string          `json:"summary"`
	Input     json.RawMessage `json:"input"`
	Approved  json.RawMessage `json:"approved"`
	MadeKind  string          `json:"made_kind"`
	MadeID    string          `json:"made_id"`
	MadeNo    string          `json:"made_no"`
	EntryID   string          `json:"entry_id"`
	ErrorCode string          `json:"error_code"`
	ErrorText string          `json:"error_text"`
	AskedBy   string          `json:"asked_by"`
	DecidedBy string          `json:"decided_by"`
	CreatedAt time.Time       `json:"created_at"`
	DecidedAt *time.Time      `json:"decided_at"`
}

const recordsPerPage = 50

// Records lists a company's actions, the latest first, from before a seq (0:
// from the top). Those reserved to admins are shown to admins only: what they
// are about (pay) may be confidential.
func (s *Service) Records(ctx context.Context, tx platform.Tx, before int64) ([]ActionRecord, error) {
	who := platform.ActorOf(ctx)
	hidden := []string{}
	for _, a := range s.actions {
		if a.Role == "admin" && !who.Has("admin") {
			hidden = append(hidden, a.ID)
		}
	}
	rows, err := tx.QueryContext(ctx, `
		SELECT a.id::text, a.seq, a.action, a.level, a.status, a.purpose, a.model, a.ref, a.summary, a.input::text, COALESCE(a.approved::text, 'null'),
		       a.made_kind, a.made_id, a.made_no, COALESCE(a.entry_id::text, ''), a.error_code, a.error_text,
		       COALESCE(u.email, ''), COALESCE(d.email, ''), a.created_at, a.decided_at
		FROM ai.actions a
		LEFT JOIN identity.users u ON u.id = a.asked_by
		LEFT JOIN identity.users d ON d.id = a.decided_by
		WHERE a.company_id = $1::uuid AND ($2 = 0 OR a.seq < $2) AND a.action <> ALL($3::text[])
		ORDER BY a.seq DESC LIMIT $4`, string(tx.CompanyID()), before, hidden, recordsPerPage)
	if err != nil {
		return nil, fmt.Errorf("ai: actions: %w", err)
	}
	defer func() { _ = rows.Close() }()
	out := make([]ActionRecord, 0)
	for rows.Next() {
		var r ActionRecord
		var input, approved string
		if err := rows.Scan(&r.ID, &r.Seq, &r.Action, &r.Level, &r.Status, &r.Purpose, &r.Model, &r.Ref, &r.Summary, &input, &approved,
			&r.MadeKind, &r.MadeID, &r.MadeNo, &r.EntryID, &r.ErrorCode, &r.ErrorText,
			&r.AskedBy, &r.DecidedBy, &r.CreatedAt, &r.DecidedAt); err != nil {
			return nil, err
		}
		r.Input, r.Approved = json.RawMessage(input), json.RawMessage(approved)
		out = append(out, r)
	}
	return out, rows.Err()
}
