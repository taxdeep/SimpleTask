-- name: InvoiceWithEntry :many
-- A cross-module join that the ADR forbids.
SELECT i.id, e.entry_no
  FROM ar.invoices i
  JOIN gl.journal_entries e ON e.id = i.journal_entry_id
 WHERE i.company_id = $1;
