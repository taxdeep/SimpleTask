package bank

import (
	"context"
	"fmt"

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

// takeNumber gives a new bank transaction its number. A request sent twice
// is refused here, before it takes a second one.
func takeNumber(ctx context.Context, tx platform.Tx, kind string, date platform.Date, idemKey string) (string, error) {
	no, err := Numbers.Consume(ctx, tx, kind, bizdoc.Use{Date: date})
	if err != nil {
		return "", err
	}
	return no, sentOnce(ctx, tx, idemKey)
}

// sentOnce refuses a request that was already recorded.
func sentOnce(ctx context.Context, tx platform.Tx, idemKey string) error {
	var twice bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM bank.transactions
		WHERE company_id = $1 AND idempotency_key = $2)`, string(tx.CompanyID()), idemKey).Scan(&twice); err != nil {
		return fmt.Errorf("bank: check request: %w", err)
	}
	if twice {
		return errDuplicate
	}
	return nil
}
