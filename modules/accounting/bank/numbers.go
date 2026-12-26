package bank

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	gl_domain "citus/core/gl/domain"
	"citus/core/platform"
	"citus/modules/accounting/bizdoc"
)

// Numbers are the bank documents' number sequences, by transaction kind.
var Numbers = bizdoc.Sequences{
	Table: "bank.doc_sequences",
	Years: "bank.doc_sequence_years",
	Types: map[string]bizdoc.SeqType{
		"deposit":  numbered("deposit", "DEP-"),
		"transfer": numbered("transfer", "TRF-"),
		"entry":    numbered("entry", "BNK-"),
	},
	Order: []string{"deposit", "transfer", "entry"},
}

func numbered(kind, prefix string) bizdoc.SeqType {
	return bizdoc.SeqType{Prefix: prefix, Docs: "bank.transactions", NumberCol: "doc_no", Where: "kind = '" + kind + "'"}
}

// takeNumber gives a bank transaction its number: a new one, or the one a
// request sent again got the first time (prev, see recorded).
func takeNumber(ctx context.Context, tx platform.Tx, kind string, date platform.Date, prev *Transaction) (string, error) {
	if prev != nil {
		return prev.DocNo, nil
	}
	return Numbers.Consume(ctx, tx, kind, bizdoc.Use{Date: date})
}

// recorded finds the transaction a request already made, nil for a new one: a
// form posted again after a lost response gets that transaction back instead
// of a second one. It is refused when the transaction is void or of another
// kind; what else differs shows when the ledger is asked to post it again
// under the same key (sameAs).
func recorded(ctx context.Context, tx platform.Tx, kind, idemKey string) (*Transaction, error) {
	if err := bizdoc.LockKey(ctx, tx, idemKey); err != nil {
		return nil, err
	}
	t, err := scanTx(tx.QueryRowContext(ctx, `SELECT `+txColumns+` FROM bank.transactions
		WHERE company_id = $1 AND idempotency_key = $2`, string(tx.CompanyID()), idemKey))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("bank: check request: %w", err)
	}
	if t.Status != "posted" || t.Kind != kind {
		return nil, errDuplicate
	}
	t.Replayed = true
	return &t, nil
}

// sameAs turns the ledger's refusal of a used key into errDuplicate.
func (t *Transaction) sameAs(err error) error {
	var e *gl_domain.InputError
	if t != nil && errors.As(err, &e) && e.Code == "gl.idempotency_conflict" {
		return errDuplicate
	}
	return err
}
