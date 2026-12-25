package contracts

import (
	"context"

	"citus/core/platform"
)

// Books is what a module that brings documents in from outside (intake) needs
// of the accounting modules: what is already booked, what is open, and the
// ordinary ways to post and void. Amounts are signed from the ledger's side:
// + money into the account, - money out of it. On a credit card a purchase is
// therefore negative and a payment to the card positive.
type Books interface {
	Bills
	// BankAccounts lists the bank accounts and credit cards, inactive ones too.
	BankAccounts(ctx context.Context, tx platform.Tx) ([]BankAccount, error)
	// Movements are the posted ledger lines of a bank account between two
	// dates, without those a reversal cancelled.
	Movements(ctx context.Context, tx platform.Tx, accountID string, from, to platform.Date) ([]Movement, error)
	// Booked are the movements posted by hand against one account of the chart
	// since a date, the latest first. Cheques are left out: a bank does not
	// print whom they were for.
	Booked(ctx context.Context, tx platform.Tx, since platform.Date) ([]BookedEntry, error)
	// OpenDocs are the unpaid invoices (sales) or bills of a currency.
	OpenDocs(ctx context.Context, tx platform.Tx, sales bool, currency string) ([]OpenDoc, error)
	// Undeposited are the receipts waiting to be deposited, in a currency.
	Undeposited(ctx context.Context, tx platform.Tx, currency string) ([]OpenReceipt, error)
	// CounterAccounts are the accounts the other side of a bank movement may
	// be booked to by hand.
	CounterAccounts(ctx context.Context, tx platform.Tx) ([]CounterAccount, error)
	// TaxCodes are the active sales tax codes.
	TaxCodes(ctx context.Context, tx platform.Tx) ([]TaxCodeInfo, error)
	// OpenPeriod reports whether an ordinary entry can be posted on a date.
	OpenPeriod(ctx context.Context, tx platform.Tx, on platform.Date) (bool, error)
	// Live returns which of the entries are posted and not reversed.
	Live(ctx context.Context, tx platform.Tx, entryIDs []string) (map[string]bool, error)
	// PostBank posts one bank movement by the ordinary way for its kind.
	PostBank(ctx context.Context, tx platform.Tx, in BankPosting) (Posted, error)
	// VoidBank takes a posted movement back; receipts and payments are
	// unapplied first.
	VoidBank(ctx context.Context, tx platform.Tx, p Posted, reason string) error
	// Refusal gives the API code of an error the user can act on.
	Refusal(err error) (code, msg string, ok bool)
}

// BankAccount is a bank account or credit card.
type BankAccount struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Number   string `json:"-"` // as entered: often the last digits only
	Currency string `json:"currency"`
	GLCode   string `json:"gl_code"`
	Card     bool   `json:"card"`
	Active   bool   `json:"active"`
}

// Movement is a posted ledger line of a bank account.
type Movement struct {
	LineID   string         `json:"line_id"`
	EntryID  string         `json:"entry_id"`
	EntryNo  string         `json:"entry_no"`
	Date     platform.Date  `json:"date"`
	Amount   platform.Money `json:"amount"`
	Memo     string         `json:"memo"`
	Party    string         `json:"party"`
	ChequeNo string         `json:"cheque_no"`
}

// BookedEntry is a movement and the account it was booked to.
type BookedEntry struct {
	EntryID     string
	Date        platform.Date
	Amount      platform.Money
	Description string
	Account     string
	TaxCode     string
}

// OpenDoc is an unpaid invoice or bill.
type OpenDoc struct {
	ID      string         `json:"id"`
	Number  string         `json:"number"`
	Ref     string         `json:"ref"` // the vendor's own number
	PartyID string         `json:"party_id"`
	Party   string         `json:"party"`
	Date    platform.Date  `json:"date"`
	Balance platform.Money `json:"balance"`
}

// OpenReceipt is a receipt held in undeposited funds.
type OpenReceipt struct {
	LineID string         `json:"line_id"`
	Date   platform.Date  `json:"date"`
	Party  string         `json:"party"`
	Memo   string         `json:"memo"`
	Amount platform.Money `json:"amount"`
}

// CounterAccount is an account of the chart.
type CounterAccount struct {
	Code string `json:"code"`
	Name string `json:"name"`
	Type string `json:"type"`
}

// TaxCodeInfo is a sales tax code.
type TaxCodeInfo struct {
	Code string `json:"code"`
	Name string `json:"name"`
}

// Kinds of bank movements.
const (
	BankEntry    = "entry"    // against accounts of the chart
	BankReceipt  = "receipt"  // a customer pays invoices
	BankPayment  = "payment"  // bills are paid
	BankTransfer = "transfer" // between two own accounts
	BankDeposit  = "deposit"  // receipts held in undeposited funds
)

// BankPosting is one bank movement to post.
type BankPosting struct {
	Kind        string
	AccountID   string
	Date        platform.Date
	Amount      platform.Money // signed
	Description string
	ChequeNo    string
	IdemKey     string

	Splits         []BankSplit  // entry
	Settle         []BankSettle // receipt, payment
	PartyID        string       // receipt, payment
	OtherAccountID string       // transfer
	ReceiptLines   []string     // deposit
}

// BankSplit is one counter account of an entry; Amount is signed like the
// movement and includes the tax.
type BankSplit struct {
	Account string         `json:"account"`
	Amount  platform.Money `json:"amount"`
	TaxCode string         `json:"tax_code"`
	Memo    string         `json:"memo"`
}

// BankSettle applies part of a receipt or payment to a document.
type BankSettle struct {
	DocID  string         `json:"doc_id"`
	Number string         `json:"number"`
	Amount platform.Money `json:"amount"`
}

// Posted is what a movement became.
type Posted struct {
	Kind    string
	ID      string
	Number  string
	EntryID string
}
