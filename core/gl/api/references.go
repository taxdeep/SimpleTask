package glapi

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"sync"

	"citus/core/platform"
)

// ReferenceCheck lists where a module refers to an account (a tax code, a
// default-account setting, a reconciliation in progress…), as short readable
// descriptions. The chart refuses to deactivate an account, change its type
// or currency, or make it non-postable while anything refers to it: each of
// those would make the module's next posting fail or land in the wrong kind
// of account.
type ReferenceCheck func(ctx context.Context, tx platform.Tx, code string) ([]string, error)

var (
	refMu     sync.RWMutex
	refChecks = map[string]ReferenceCheck{}
)

// RegisterReferenceCheck records a module's reference check under name
// (registering the same name again replaces it). Modules call it from their
// Register, so only the modules in use are asked.
func RegisterReferenceCheck(name string, fn ReferenceCheck) {
	refMu.Lock()
	defer refMu.Unlock()
	refChecks[name] = fn
}

// AccountReferences asks every registered module where it refers to code.
func AccountReferences(ctx context.Context, tx platform.Tx, code string) ([]string, error) {
	refMu.RLock()
	names := make([]string, 0, len(refChecks))
	for n := range refChecks {
		names = append(names, n)
	}
	sort.Strings(names)
	fns := make([]ReferenceCheck, len(names))
	for i, n := range names {
		fns[i] = refChecks[n]
	}
	refMu.RUnlock()
	var out []string
	for i, fn := range fns {
		refs, err := fn(ctx, tx, code)
		if err != nil {
			return nil, fmt.Errorf("gl: %s references: %w", names[i], err)
		}
		out = append(out, refs...)
	}
	return out, nil
}

// TableExists reports whether a schema-qualified table exists, so a reference
// check can skip a module whose schema is not installed (a database built
// for one module's tests).
func TableExists(ctx context.Context, tx platform.Tx, table string) (bool, error) {
	var ok bool
	err := tx.QueryRowContext(ctx, `SELECT to_regclass($1) IS NOT NULL`, table).Scan(&ok)
	return ok, err
}

// SettingReferences is the reference check of a one-row-per-company settings
// table: for each column naming an account, a description when the column
// (or, with no row yet, its default) is code.
func SettingReferences(ctx context.Context, tx platform.Tx, table, code string, cols []SettingRef) ([]string, error) {
	if ok, err := TableExists(ctx, tx, table); err != nil || !ok {
		return nil, err
	}
	var out []string
	for _, c := range cols {
		var v string
		err := tx.QueryRowContext(ctx, fmt.Sprintf(
			`SELECT COALESCE((SELECT %s FROM %s WHERE company_id = $1), $2)`, c.Column, table),
			string(tx.CompanyID()), c.Default).Scan(&v)
		if err != nil {
			return nil, err
		}
		if v == code {
			out = append(out, c.Label)
		}
	}
	return out, nil
}

// SettingRef is one account column of a settings table.
type SettingRef struct {
	Column  string // trusted identifier, never user input
	Default string // the column default, in effect while the row is missing
	Label   string
}

// ReverseGuard refuses the reversal of an entry a module still depends on
// (an entry the bank has cleared in a completed reconciliation, say). It
// returns nil to allow the reversal.
type ReverseGuard func(ctx context.Context, tx platform.Tx, entryID string) error

var (
	guardMu       sync.RWMutex
	reverseGuards = map[string]ReverseGuard{}
)

// RegisterReverseGuard records a module's reversal guard under name
// (registering the same name again replaces it).
func RegisterReverseGuard(name string, fn ReverseGuard) {
	guardMu.Lock()
	defer guardMu.Unlock()
	reverseGuards[name] = fn
}

// LockEntries makes the transactions that decide something about the same
// journal entries take turns until they end: a reversal, and a module that is
// about to rely on an entry not being reversed (a bank deposit of receipts, a
// reconciliation being completed). Whoever comes second must read again after
// it. Take it after the module's own row locks and before any number is given.
func LockEntries(ctx context.Context, tx platform.Tx, ids ...string) error {
	keys := make([]string, 0, len(ids))
	for _, id := range ids {
		if id != "" {
			keys = append(keys, "gl.entry:"+strings.ToLower(id))
		}
	}
	if len(keys) == 0 {
		return nil
	}
	sort.Strings(keys) // always the same order, so two of them never wait for each other
	if _, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(hashtextextended(k, 0)) FROM unnest($1::text[]) AS k`, keys); err != nil {
		return fmt.Errorf("gl: lock entries: %w", err)
	}
	return nil
}

// CheckReverse asks every registered guard whether entryID may be reversed.
// Every reversal (manual, a document void, a module undoing its own entry)
// goes through it.
func CheckReverse(ctx context.Context, tx platform.Tx, entryID string) error {
	guardMu.RLock()
	names := make([]string, 0, len(reverseGuards))
	for n := range reverseGuards {
		names = append(names, n)
	}
	sort.Strings(names)
	fns := make([]ReverseGuard, len(names))
	for i, n := range names {
		fns[i] = reverseGuards[n]
	}
	guardMu.RUnlock()
	for _, fn := range fns {
		if err := fn(ctx, tx, entryID); err != nil {
			return err
		}
	}
	return nil
}
