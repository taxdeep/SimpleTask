// Package ar is a deliberately tiny feature module. It exists to prove that a
// module can keep its own table and post to the ledger in one transaction while
// importing only the engine.
package ar

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/shopspring/decimal"

	"acctspike/engine/gl"
	"acctspike/engine/platform"
	"acctspike/modules/ar/store"
)

var ErrAlreadyPosted = errors.New("ar: invoice already posted")

type Service struct {
	DB         *platform.DB
	GL         gl.Poster
	Receivable uuid.UUID // control account
	Revenue    uuid.UUID
	Currency   string
}

func pgUUID(id uuid.UUID) pgtype.UUID { return pgtype.UUID{Bytes: id, Valid: true} }
func pgDate(t time.Time) pgtype.Date  { return pgtype.Date{Time: t, Valid: true} }

func (s *Service) CreateInvoice(ctx context.Context, companyID uuid.UUID, number string, date time.Time, amount decimal.Decimal) (uuid.UUID, error) {
	id := uuid.New()
	err := s.DB.InTx(ctx, companyID, func(tx platform.Tx) error {
		return store.New(tx).CreateInvoice(ctx, store.CreateInvoiceParams{
			ID: pgUUID(id), CompanyID: pgUUID(tx.CompanyID()), Number: number,
			InvoiceDate: pgDate(date), Column5: amount.String(),
		})
	})
	return id, err
}

// PostInvoice marks the invoice posted and writes its journal entry. Both
// happen in one transaction or not at all.
func (s *Service) PostInvoice(ctx context.Context, companyID, invoiceID uuid.UUID) (gl.PostedEntry, error) {
	var entry gl.PostedEntry
	err := s.DB.InTx(ctx, companyID, func(tx platform.Tx) error {
		q := store.New(tx)
		inv, err := q.LockInvoice(ctx, store.LockInvoiceParams{CompanyID: pgUUID(tx.CompanyID()), ID: pgUUID(invoiceID)})
		if err != nil {
			return err
		}
		if inv.Status == "posted" {
			return ErrAlreadyPosted
		}
		amount := decimal.RequireFromString(inv.Amount)
		// Spike only: the invoice is marked posted BEFORE the ledger call so
		// the test can observe that a ledger failure rolls this write back.
		if err := q.MarkInvoicePosted(ctx, store.MarkInvoicePostedParams{
			CompanyID: pgUUID(tx.CompanyID()), ID: pgUUID(invoiceID), JournalEntryID: pgtype.UUID{},
		}); err != nil {
			return err
		}
		entry, err = s.GL.Post(ctx, tx, gl.PostRequest{
			IdempotencyKey: "ar:invoice:" + invoiceID.String() + ":post",
			SourceModule:   "ar",
			SourceID:       invoiceID.String(),
			EntryDate:      inv.InvoiceDate.Time,
			Memo:           "Invoice " + inv.Number,
			Lines: []gl.Line{
				{AccountID: s.Receivable, Currency: s.Currency, FxRate: decimal.NewFromInt(1), Debit: amount},
				{AccountID: s.Revenue, Currency: s.Currency, FxRate: decimal.NewFromInt(1), Credit: amount},
			},
		})
		if err != nil {
			return err
		}
		return q.MarkInvoicePosted(ctx, store.MarkInvoicePostedParams{
			CompanyID: pgUUID(tx.CompanyID()), ID: pgUUID(invoiceID), JournalEntryID: pgUUID(entry.ID),
		})
	})
	return entry, err
}
