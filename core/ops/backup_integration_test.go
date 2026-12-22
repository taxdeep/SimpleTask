package ops_test

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"citus/core/ops"
	"citus/core/setup"
	"citus/core/testdb"
)

// TestBackup makes a backup with a role as in production (no superuser, reads
// everything) and restores it into another database. It needs pg_dump, on the
// path or named by PG_DUMP.
func TestBackup(t *testing.T) {
	pool := testdb.Fresh(t)
	program := os.Getenv("PG_DUMP")
	if program == "" {
		program = "pg_dump"
	}
	program, err := exec.LookPath(program)
	if err != nil {
		t.Skip("no pg_dump; set PG_DUMP")
	}
	ctx := context.Background()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	adm, err := setup.NewService(pool).CreateFirstAdmin(ctx, "owner@example.com", "a-long-password", "Backup Books", "CAD")
	must(err)
	addFile := func(company, sha string, size int) {
		t.Helper()
		_, err := pool.ExecContext(ctx, `INSERT INTO platform.attachments (company_id, sha256, size_bytes, mime_type, storage_key)
			VALUES ($1::uuid, $2, $3, 'image/png', $2)`, company, sha, size)
		must(err)
	}
	addFile(adm.CompanyID, "s1", 1000)
	addFile(adm.CompanyID, "s2", 24)

	var name string
	must(pool.QueryRowContext(ctx, `SELECT current_database()`).Scan(&name))
	var b [5]byte
	_, _ = rand.Read(b[:])
	role := "citus_bk_" + hex.EncodeToString(b[:])
	exec1 := func(q string) { t.Helper(); _, err := pool.ExecContext(ctx, q); must(err) }
	exec1(`CREATE ROLE ` + role + ` LOGIN PASSWORD 'p@ss/word'`)
	t.Cleanup(func() { _, _ = pool.ExecContext(ctx, `DROP ROLE `+role) })
	exec1(`GRANT pg_read_all_data TO ` + role)
	u, err := url.Parse(os.Getenv("TEST_DATABASE_URL"))
	must(err)
	u.Path = "/" + name
	server := *u
	u.User = url.UserPassword(role, "p@ss/word")

	dir := filepath.Join(t.TempDir(), "backups")
	svc := ops.NewService(pool, "test", ops.BackupConfig{Dir: dir, DSN: u.String(), PgDump: program})
	if l, err := svc.ListBackups(); err != nil || !l.Enabled || len(l.Files) != 0 {
		t.Fatalf("before any: %+v %v", l, err)
	}

	// A role that sees one company at a time must fail, not leave a backup
	// with rows missing.
	if _, err := svc.CreateBackup(ctx); err == nil {
		t.Fatal("a role held by row security made a backup")
	}
	l, err := svc.ListBackups()
	must(err)
	if len(l.Files) != 0 || l.Error == "" || l.ErrorAt == nil || l.Running || strings.Contains(l.Error, "p@ss") {
		t.Fatalf("after the failure: %+v", l)
	}

	exec1(`ALTER ROLE ` + role + ` BYPASSRLS`)
	made, err := svc.CreateBackup(ctx)
	must(err)
	second, err := svc.CreateBackup(ctx)
	must(err)
	if second.Name == made.Name {
		t.Error("the second backup took the first one's name")
	}
	l, err = svc.ListBackups()
	must(err)
	if len(l.Files) != 2 || l.Files[1] != made || made.Size == 0 || l.Error != "" {
		t.Fatalf("list %+v, made %+v", l, made)
	}
	if left, _ := filepath.Glob(filepath.Join(dir, ".*")); len(left) != 0 {
		t.Errorf("left behind: %v", left)
	}

	// Restored elsewhere, row by row the same.
	copyName := "acc_test_restore_" + hex.EncodeToString(b[:])
	exec1(`CREATE DATABASE ` + copyName)
	t.Cleanup(func() { _, _ = pool.ExecContext(ctx, `DROP DATABASE `+copyName+` WITH (FORCE)`) })
	server.Path = "/" + copyName
	restore := filepath.Join(filepath.Dir(program), strings.Replace(filepath.Base(program), "pg_dump", "pg_restore", 1))
	if out, err := exec.Command(restore, "--exit-on-error", "--dbname="+server.String(), filepath.Join(dir, made.Name)).CombinedOutput(); err != nil {
		t.Fatalf("restore: %v\n%s", err, out)
	}
	other, err := sql.Open("pgx", server.String())
	must(err)
	defer func() { _ = other.Close() }()
	const counts = `SELECT concat_ws(' ', (SELECT count(*) FROM gl.accounts), (SELECT count(*) FROM gl.periods),
		(SELECT count(*) FROM identity.users), (SELECT count(*) FROM tax.codes), (SELECT count(*) FROM platform.attachments))`
	var want, got string
	must(pool.QueryRowContext(ctx, counts).Scan(&want))
	must(other.QueryRowContext(ctx, counts).Scan(&got))
	if got != want || strings.HasPrefix(want, "0") {
		t.Errorf("restored %q, want %q", got, want)
	}

	// Names lead to backups and nothing else.
	outside := filepath.Join(filepath.Dir(dir), "secret")
	must(os.WriteFile(outside, []byte("x"), 0o600))
	for _, bad := range []string{"../secret", `..\secret`, "secret", "", made.Name + "/../../secret"} {
		if _, err := svc.OpenBackup(bad); !errors.Is(err, ops.ErrNoBackup) {
			t.Errorf("open %q: %v", bad, err)
		}
		if err := svc.DeleteBackup(bad); !errors.Is(err, ops.ErrNoBackup) {
			t.Errorf("delete %q: %v", bad, err)
		}
	}
	f, err := svc.OpenBackup(made.Name)
	must(err)
	must(f.Close())
	must(svc.DeleteBackup(made.Name))
	if err := svc.DeleteBackup(made.Name); !errors.Is(err, ops.ErrNoBackup) {
		t.Errorf("deleting twice: %v", err)
	}

	st, err := svc.Status(ctx)
	must(err)
	if st.Attachments != (ops.Attachments{Files: 2, Size: 1024}) {
		t.Errorf("attachments %+v", st.Attachments)
	}
	if st.Database.Size == 0 || st.Database.Connections < 1 || len(st.Database.Tables) != 8 || st.Host.Cores < 1 {
		t.Errorf("status %+v", st)
	}

	off := ops.NewService(pool, "test", ops.BackupConfig{})
	if _, err := off.CreateBackup(ctx); !errors.Is(err, ops.ErrBackupOff) {
		t.Errorf("backups off: %v", err)
	}
}
