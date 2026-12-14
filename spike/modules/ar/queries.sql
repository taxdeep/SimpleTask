-- name: CreateInvoice :exec
INSERT INTO ar.invoices (id, company_id, number, invoice_date, amount)
VALUES ($1, $2, $3, $4, $5::text::numeric);

-- name: LockInvoice :one
SELECT id, number, invoice_date, amount::text AS amount, status
  FROM ar.invoices
 WHERE company_id = $1 AND id = $2
   FOR UPDATE;

-- name: MarkInvoicePosted :exec
UPDATE ar.invoices
   SET status = 'posted', journal_entry_id = $3
 WHERE company_id = $1 AND id = $2;

-- name: CountInvoices :one
SELECT count(*) FROM ar.invoices WHERE company_id = $1;
