package ai

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"citus/core/audit"
	"citus/core/platform"
)

// Settings are a company's.
type Settings struct {
	Enabled       bool     `json:"enabled"`
	MonthlyTokens int64    `json:"monthly_tokens"`
	Off           []string `json:"features_off"`
}

func getSettings(ctx context.Context, tx platform.Tx) (Settings, error) {
	s := Settings{MonthlyTokens: 2_000_000, Off: []string{}}
	var off string
	err := tx.QueryRowContext(ctx, `SELECT enabled, monthly_tokens, to_json(features_off)::text FROM ai.companies WHERE company_id = $1::uuid`,
		string(tx.CompanyID())).Scan(&s.Enabled, &s.MonthlyTokens, &off)
	if errors.Is(err, sql.ErrNoRows) {
		return s, nil
	}
	if err == nil {
		err = json.Unmarshal([]byte(off), &s.Off)
	}
	if err != nil {
		return s, fmt.Errorf("ai: settings: %w", err)
	}
	return s, nil
}

// usedTokens are those of this month, over all features.
func usedTokens(ctx context.Context, tx platform.Tx) (n int64, err error) {
	if err = tx.QueryRowContext(ctx, `SELECT COALESCE(sum(input_tokens + output_tokens), 0)::bigint FROM ai.usage
		WHERE company_id = $1::uuid AND created_at >= date_trunc('month', now())`, string(tx.CompanyID())).Scan(&n); err != nil {
		err = fmt.Errorf("ai: usage: %w", err)
	}
	return n, err
}

// Usage is what one purpose used with one model this month.
type Usage struct {
	Purpose  string   `json:"purpose"`
	Provider string   `json:"provider"`
	Model    string   `json:"model"`
	Calls    int64    `json:"calls"`
	Failed   int64    `json:"failed"`
	Input    int64    `json:"input_tokens"`
	Output   int64    `json:"output_tokens"`
	Cost     *float64 `json:"cost_usd"` // nil: a price is not known
}

func usage(ctx context.Context, tx platform.Tx) ([]Usage, error) {
	rows, err := tx.QueryContext(ctx, `SELECT purpose, provider, model, count(*), count(*) FILTER (WHERE error_code <> ''),
		       sum(input_tokens)::bigint, sum(output_tokens)::bigint,
		       CASE WHEN bool_and(cost_usd IS NOT NULL OR error_code <> '') THEN COALESCE(sum(cost_usd), 0)::float8 END
		FROM ai.usage WHERE company_id = $1::uuid AND created_at >= date_trunc('month', now())
		GROUP BY 1, 2, 3 ORDER BY 1, 2, 3`, string(tx.CompanyID()))
	if err != nil {
		return nil, fmt.Errorf("ai: usage: %w", err)
	}
	defer func() { _ = rows.Close() }()
	out := make([]Usage, 0)
	for rows.Next() {
		var u Usage
		if err := rows.Scan(&u.Purpose, &u.Provider, &u.Model, &u.Calls, &u.Failed, &u.Input, &u.Output, &u.Cost); err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

// Overview is the company's AI page.
type Overview struct {
	Settings
	Used     int64         `json:"used_tokens"`
	Features []FeatureInfo `json:"features"`
	Usage    []Usage       `json:"usage"`
}

// FeatureInfo tells a company where a feature sends its data.
type FeatureInfo struct {
	ID       string        `json:"id"`
	Purposes []PurposeInfo `json:"purposes"`
}

// PurposeInfo names the models of a purpose, the backup included.
type PurposeInfo struct {
	ID     string      `json:"id"`
	Models []ModelName `json:"models"`
}

// ModelName is a model without anything secret. An empty provider is the
// server's own configuration.
type ModelName struct {
	Provider string `json:"provider"`
	Host     string `json:"host"`
	Model    string `json:"model"`
	Vision   *bool  `json:"vision"`
}

// Overview returns a company's settings, its usage and the models in use.
func (s *Service) Overview(ctx context.Context, tx platform.Tx) (o Overview, err error) {
	if o.Settings, err = getSettings(ctx, tx); err != nil {
		return o, err
	}
	if o.Used, err = usedTokens(ctx, tx); err != nil {
		return o, err
	}
	if o.Usage, err = usage(ctx, tx); err != nil {
		return o, err
	}
	o.Features = make([]FeatureInfo, 0)
	for _, f := range s.features {
		info := FeatureInfo{ID: f.ID}
		for _, p := range f.Purposes {
			list, err := s.targets(ctx, tx, p.ID)
			if err != nil {
				return o, err
			}
			names := make([]ModelName, 0)
			for _, t := range list {
				names = append(names, ModelName{Provider: t.provider, Host: hostOf(t.baseURL), Model: t.model, Vision: t.vision})
			}
			info.Purposes = append(info.Purposes, PurposeInfo{ID: p.ID, Models: names})
		}
		o.Features = append(o.Features, info)
	}
	return o, nil
}

// SaveSettings turns AI on or off for a company and limits it.
func (s *Service) SaveSettings(ctx context.Context, tx platform.Tx, in Settings) (Overview, error) {
	if in.MonthlyTokens < 0 || in.MonthlyTokens > 1_000_000_000 {
		return Overview{}, refuse("bad_limit", "the monthly limit is between 0 and 1,000,000,000 tokens")
	}
	off := make([]string, 0)
	for _, f := range s.features {
		if slices.Contains(in.Off, f.ID) {
			off = append(off, f.ID)
		}
	}
	in.Off = off
	before, err := getSettings(ctx, tx)
	if err != nil {
		return Overview{}, err
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO ai.companies (company_id, enabled, monthly_tokens, features_off, updated_by) VALUES ($1, $2, $3, $4, NULLIF($5,'')::uuid)
		ON CONFLICT (company_id) DO UPDATE SET enabled = excluded.enabled, monthly_tokens = excluded.monthly_tokens,
		       features_off = excluded.features_off, updated_at = now(), updated_by = excluded.updated_by`,
		string(tx.CompanyID()), in.Enabled, in.MonthlyTokens, in.Off, string(tx.UserID())); err != nil {
		return Overview{}, fmt.Errorf("ai: save settings: %w", err)
	}
	if err := s.audit.Record(ctx, tx, audit.Entry{Action: "ai.settings", Entity: "ai.companies",
		EntityID: string(tx.CompanyID()), Before: before, After: in}); err != nil {
		return Overview{}, err
	}
	return s.Overview(ctx, tx)
}
