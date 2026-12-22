// Package ops is for whoever runs the server: how the machine, the database
// and the attachments are doing, and backups of the database. It reads across
// companies, so only system administrators may reach it.
package ops

import (
	"context"
	"database/sql"
	"fmt"
	"time"
)

// Status is what the administration page shows.
type Status struct {
	Version     string      `json:"version"`
	StartedAt   time.Time   `json:"started_at"` // this program
	Host        Host        `json:"host"`
	Database    Database    `json:"database"`
	Attachments Attachments `json:"attachments"`
}

// Database is the state of the database.
type Database struct {
	Version        string      `json:"version"`
	Size           int64       `json:"size"`
	Connections    int         `json:"connections"` // to this database
	MaxConnections int         `json:"max_connections"`
	StartedAt      time.Time   `json:"started_at"`
	Tables         []TableSize `json:"tables"` // the largest
}

// TableSize is a table with its indexes.
type TableSize struct {
	Name string `json:"name"`
	Size int64  `json:"size"`
}

// Attachments are the files kept for all companies together.
type Attachments struct {
	Files int64 `json:"files"`
	Size  int64 `json:"size"`
}

// Service reads the status and makes backups.
type Service struct {
	pool    *sql.DB
	version string
	started time.Time
	backup  backupState
}

// NewService constructs the service.
func NewService(pool *sql.DB, version string, cfg BackupConfig) *Service {
	return &Service{pool: pool, version: version, started: time.Now(), backup: backupState{cfg: cfg}}
}

// Status reads how everything is doing. It takes a moment: the processors are
// watched for a while.
func (s *Service) Status(ctx context.Context) (Status, error) {
	out := Status{Version: s.version, StartedAt: s.started, Host: readHost(ctx, s.backup.cfg.Dir)}
	var err error
	if out.Database, err = s.database(ctx); err != nil {
		return Status{}, fmt.Errorf("ops: database status: %w", err)
	}
	if out.Attachments, err = s.attachments(ctx); err != nil {
		return Status{}, fmt.Errorf("ops: attachments: %w", err)
	}
	return out, nil
}

func (s *Service) database(ctx context.Context) (Database, error) {
	d := Database{Tables: []TableSize{}}
	err := s.pool.QueryRowContext(ctx, `
		SELECT current_setting('server_version'), pg_database_size(current_database()),
		       (SELECT count(*) FROM pg_stat_activity WHERE datname = current_database()),
		       current_setting('max_connections')::int, pg_postmaster_start_time()`).
		Scan(&d.Version, &d.Size, &d.Connections, &d.MaxConnections, &d.StartedAt)
	if err != nil {
		return d, err
	}
	rows, err := s.pool.QueryContext(ctx, `
		SELECT n.nspname || '.' || c.relname, pg_total_relation_size(c.oid) AS size
		FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
		WHERE c.relkind = 'r' AND n.nspname NOT IN ('pg_catalog', 'information_schema', 'pg_toast')
		ORDER BY size DESC, 1 LIMIT 8`)
	if err != nil {
		return d, err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var t TableSize
		if err := rows.Scan(&t.Name, &t.Size); err != nil {
			return d, err
		}
		d.Tables = append(d.Tables, t)
	}
	return d, rows.Err()
}

// attachments adds up the files company by company: the rows are only visible
// within their company.
func (s *Service) attachments(ctx context.Context) (Attachments, error) {
	var out Attachments
	rows, err := s.pool.QueryContext(ctx, `SELECT id::text FROM tenancy.companies`)
	if err != nil {
		return out, err
	}
	defer func() { _ = rows.Close() }()
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return out, err
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		return out, err
	}
	tx, err := s.pool.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return out, err
	}
	defer func() { _ = tx.Rollback() }()
	for _, id := range ids {
		if _, err := tx.ExecContext(ctx, `SELECT set_config('app.company_id', $1, true)`, id); err != nil {
			return out, err
		}
		var a Attachments
		if err := tx.QueryRowContext(ctx, `SELECT count(*), COALESCE(sum(size_bytes), 0)
			FROM platform.attachments WHERE company_id = $1::uuid`, id).Scan(&a.Files, &a.Size); err != nil {
			return out, err
		}
		out.Files, out.Size = out.Files+a.Files, out.Size+a.Size
	}
	return out, nil
}
