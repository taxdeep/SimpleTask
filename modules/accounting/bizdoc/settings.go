package bizdoc

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	glapi "citus/core/gl/api"
	"citus/core/platform"
)

// SettingField is one column of a line's settings table.
type SettingField struct {
	Name     string
	Int      bool
	Min, Max int    // for Int
	MaxLen   int    // for text
	Default  any    // int or string
	Check    string // "cash_account", "account" or "" for text
}

// SettingsSpec describes a line's settings (BL-01 §2.11): one row per
// company in Table (missing = all defaults) plus the number sequences.
type SettingsSpec struct {
	Module  string
	Table   string
	Fields  []SettingField
	Numbers Sequences
}

// Numbering is one sequence as the settings page shows it.
type Numbering struct {
	Type   string `json:"type"`
	Prefix string `json:"prefix"`
	Digits int    `json:"digits"`
	Next   int64  `json:"next"`
}

// GetSettings returns the settings, defaults filled in. "saved" is false
// while the company has never saved them; "version" is 0 then.
func GetSettings(ctx context.Context, tx platform.Tx, s SettingsSpec) (map[string]any, error) {
	out := map[string]any{}
	cols := make([]string, len(s.Fields))
	dst := make([]any, len(s.Fields)+1)
	ints := make([]int64, len(s.Fields))
	strs := make([]string, len(s.Fields))
	for i, f := range s.Fields {
		cols[i] = f.Name
		if f.Int {
			dst[i] = &ints[i]
		} else {
			dst[i] = &strs[i]
		}
	}
	var version int64
	dst[len(s.Fields)] = &version
	err := tx.QueryRowContext(ctx, fmt.Sprintf(`SELECT %s, version FROM %s WHERE company_id = $1::uuid`,
		strings.Join(cols, ", "), s.Table), string(tx.CompanyID())).Scan(dst...)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		for _, f := range s.Fields {
			out[f.Name] = f.Default
		}
		out["saved"], out["version"] = false, 0
	case err != nil:
		return nil, fmt.Errorf("bizdoc: read settings: %w", err)
	default:
		for i, f := range s.Fields {
			if f.Int {
				out[f.Name] = int(ints[i])
			} else {
				out[f.Name] = strs[i]
			}
		}
		out["saved"], out["version"] = true, version
	}
	nums := make([]Numbering, 0, len(s.Numbers.Order))
	for _, t := range s.Numbers.Order {
		r, _, err := s.Numbers.load(ctx, tx, t, false)
		if err != nil {
			return nil, err
		}
		nums = append(nums, Numbering{Type: t, Prefix: r.prefix, Digits: r.digits, Next: r.next})
	}
	out["numbering"] = nums
	return out, nil
}

func invalid(field, format string, a ...any) error {
	return &InputError{Code: "invalid_settings", Msg: field + ": " + fmt.Sprintf(format, a...)}
}

// PutSettings saves the settings. Fields missing from body keep their
// current value; a "version" that is not the stored one is a 409
// (someone else saved first). Numbering entries replace the sequences.
func PutSettings(ctx context.Context, tx platform.Tx, s SettingsSpec, body map[string]json.RawMessage) (map[string]any, error) {
	cur, err := GetSettings(ctx, tx, s)
	if err != nil {
		return nil, err
	}
	if raw, ok := body["version"]; ok {
		var v int64
		if err := json.Unmarshal(raw, &v); err != nil {
			return nil, invalid("version", "must be an integer")
		}
		if fmt.Sprint(v) != fmt.Sprint(cur["version"]) {
			return nil, &ConflictError{Code: s.Module + ".settings_changed",
				Msg: "the settings were changed by someone else; reload them"}
		}
	}
	cols := make([]string, len(s.Fields))
	vals := []any{string(tx.CompanyID())}
	ph := []string{"$1::uuid"}
	sets := make([]string, len(s.Fields))
	for i, f := range s.Fields {
		v := cur[f.Name]
		if raw, ok := body[f.Name]; ok {
			if f.Int {
				var n int
				if err := json.Unmarshal(raw, &n); err != nil {
					return nil, invalid(f.Name, "must be an integer")
				}
				if n < f.Min || n > f.Max {
					return nil, invalid(f.Name, "must be %d-%d", f.Min, f.Max)
				}
				v = n
			} else {
				var str string
				if err := json.Unmarshal(raw, &str); err != nil {
					return nil, invalid(f.Name, "must be text")
				}
				str = strings.TrimSpace(str)
				if utf8.RuneCountInString(str) > f.MaxLen {
					return nil, invalid(f.Name, "longer than %d characters", f.MaxLen)
				}
				switch f.Check {
				case "cash_account":
					// "" keeps the module's default (a role account).
					if str == "" {
						break
					}
					if err := CheckCashAccount(ctx, tx, str, ""); err != nil {
						return nil, invalid(f.Name, "%s", err.Error())
					}
				case "account":
					if str != "" {
						_, err := glapi.CheckAccount(ctx, tx, str, glapi.Requirement{Control: glapi.NoControl})
						var p *glapi.AccountProblem
						if errors.As(err, &p) {
							return nil, invalid(f.Name, "account %s is not an active postable account (not a control account)", str)
						}
						if err != nil {
							return nil, err
						}
					}
				}
				v = str
			}
		}
		cols[i] = f.Name
		vals = append(vals, v)
		ph = append(ph, fmt.Sprintf("$%d", len(vals)))
		sets[i] = f.Name + " = EXCLUDED." + f.Name
	}
	vals = append(vals, string(tx.UserID()))
	if _, err := tx.ExecContext(ctx, fmt.Sprintf(`
		INSERT INTO %[1]s AS t (company_id, %[2]s, updated_by) VALUES (%[3]s, NULLIF($%[4]d,'')::uuid)
		ON CONFLICT (company_id) DO UPDATE SET %[5]s, updated_by = EXCLUDED.updated_by,
		    updated_at = now(), version = t.version + 1`,
		s.Table, strings.Join(cols, ", "), strings.Join(ph, ", "), len(vals), strings.Join(sets, ", ")),
		vals...); err != nil {
		return nil, fmt.Errorf("bizdoc: save settings: %w", err)
	}

	if raw, ok := body["numbering"]; ok {
		var nums []Numbering
		if err := json.Unmarshal(raw, &nums); err != nil {
			return nil, invalid("numbering", "must be a list of {type, prefix, digits, next}")
		}
		for _, n := range nums {
			if _, ok := s.Numbers.Types[n.Type]; !ok {
				return nil, invalid("numbering", "unknown type %q", n.Type)
			}
			n.Prefix = strings.TrimSpace(n.Prefix)
			if utf8.RuneCountInString(n.Prefix) > 20 {
				return nil, invalid("numbering", "%s prefix longer than 20 characters", n.Type)
			}
			if n.Digits < 1 || n.Digits > 18 {
				return nil, invalid("numbering", "%s digits must be 1-18", n.Type)
			}
			if n.Next < 1 {
				return nil, invalid("numbering", "%s next must be at least 1", n.Type)
			}
			if err := s.Numbers.set(ctx, tx, n); err != nil {
				return nil, err
			}
		}
	}
	return GetSettings(ctx, tx, s)
}

// SettingText reads one text setting, or def when the company has none.
func SettingText(ctx context.Context, tx platform.Tx, table, field, def string) (string, error) {
	var v string
	err := tx.QueryRowContext(ctx, fmt.Sprintf(`SELECT %s FROM %s WHERE company_id = $1::uuid`, field, table),
		string(tx.CompanyID())).Scan(&v)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && v == "") {
		return def, nil
	}
	return v, err
}
