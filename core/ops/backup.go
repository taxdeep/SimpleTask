package ops

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
)

// BackupConfig says where backups go and how to read the whole database.
type BackupConfig struct {
	// Dir holds the files. Empty = backups are off.
	Dir string
	// DSN is a role that may read every row (BYPASSRLS): the server's own role
	// only sees one company at a time, and pg_dump refuses to run like that.
	DSN string
	// PgDump is the program; pg_restore is looked for beside it.
	PgDump string
	// Files is the folder of uploaded files, copied along with each backup;
	// empty when there is none.
	Files string
}

const (
	// AutoKeep is how many daily backups are kept. Those made by hand stay
	// until somebody deletes them.
	AutoKeep = 14
	// autoHour is when the daily backup is due, in the server's time.
	autoHour = 2
	// retryAfter spaces attempts after a daily backup failed.
	retryAfter    = time.Hour
	backupTimeout = 30 * time.Minute
	// spareDisk is left free on top of the size of the database.
	spareDisk = 200 << 20

	kindAuto   = "auto"
	kindManual = "manual"
	stampForm  = "20060102-150405"
)

// Errors of the backup calls.
var (
	ErrBackupOff     = errors.New("ops: backups are not set up on this server")
	ErrBackupRunning = errors.New("ops: a backup is already running")
	ErrBackupSpace   = errors.New("ops: not enough free disk space for a backup")
	ErrNoBackup      = errors.New("ops: no such backup")
)

// Backup is one file.
type Backup struct {
	Name string    `json:"name"`
	Kind string    `json:"kind"` // auto | manual
	At   time.Time `json:"at"`
	Size int64     `json:"size"`
}

// Backups is the list, the newest first.
type Backups struct {
	Enabled bool   `json:"enabled"`
	Running bool   `json:"running"`
	Keep    int    `json:"keep"`
	Dir     string `json:"dir"`
	Error   string `json:"error"` // of the latest attempt, if it failed
	// Uploads are the copies of the uploaded files, kept beside the backups.
	Uploads Attachments `json:"uploads"`
	ErrorAt *time.Time  `json:"error_at"`
	Files   []Backup    `json:"files"`
}

type backupState struct {
	cfg     BackupConfig
	mu      sync.Mutex // guards the rest
	running bool
	err     string
	errAt   time.Time
}

// The only names served or deleted, so no path can be smuggled in.
var backupName = regexp.MustCompile(`^citus-(\d{8}-\d{6})-(auto|manual)\.dump$`)

func (s *Service) backupsOn() bool { return s.backup.cfg.Dir != "" && s.backup.cfg.DSN != "" }

// ListBackups returns the backups on disk.
func (s *Service) ListBackups() (Backups, error) {
	b := &s.backup
	out := Backups{Enabled: s.backupsOn(), Keep: AutoKeep, Dir: b.cfg.Dir, Files: []Backup{}}
	b.mu.Lock()
	out.Running, out.Error = b.running, b.err
	if b.err != "" {
		at := b.errAt
		out.ErrorAt = &at
	}
	b.mu.Unlock()
	if !out.Enabled {
		return out, nil
	}
	entries, err := os.ReadDir(b.cfg.Dir)
	if errors.Is(err, os.ErrNotExist) {
		return out, nil
	}
	if err != nil {
		return out, fmt.Errorf("ops: list backups: %w", err)
	}
	for _, e := range entries {
		m := backupName.FindStringSubmatch(e.Name())
		if m == nil {
			continue
		}
		at, err := time.ParseInLocation(stampForm, m[1], time.Local)
		if err != nil {
			continue
		}
		fi, err := e.Info()
		if err != nil || !fi.Mode().IsRegular() {
			continue
		}
		out.Files = append(out.Files, Backup{Name: e.Name(), Kind: m[2], At: at, Size: fi.Size()})
	}
	slices.SortFunc(out.Files, func(x, y Backup) int { return y.At.Compare(x.At) })
	out.Uploads, err = countFiles(s.filesDir())
	return out, err
}

// OpenBackup opens a backup for download.
func (s *Service) OpenBackup(name string) (*os.File, error) {
	path, err := s.backupPath(name)
	if err != nil {
		return nil, err
	}
	f, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, ErrNoBackup
	}
	return f, err
}

// DeleteBackup removes a backup.
func (s *Service) DeleteBackup(name string) error {
	path, err := s.backupPath(name)
	if err != nil {
		return err
	}
	err = os.Remove(path)
	if errors.Is(err, os.ErrNotExist) {
		return ErrNoBackup
	}
	return err
}

func (s *Service) backupPath(name string) (string, error) {
	if !s.backupsOn() {
		return "", ErrBackupOff
	}
	if !backupName.MatchString(name) {
		return "", ErrNoBackup
	}
	return filepath.Join(s.backup.cfg.Dir, name), nil
}

// CreateBackup makes a backup by hand and returns once it is complete.
func (s *Service) CreateBackup(ctx context.Context) (Backup, error) {
	return s.makeBackup(ctx, kindManual)
}

func (s *Service) makeBackup(ctx context.Context, kind string) (out Backup, err error) {
	if !s.backupsOn() {
		return out, ErrBackupOff
	}
	b := &s.backup
	b.mu.Lock()
	if b.running {
		b.mu.Unlock()
		return out, ErrBackupRunning
	}
	b.running = true
	b.mu.Unlock()
	defer func() {
		b.mu.Lock()
		defer b.mu.Unlock()
		b.running, b.err = false, ""
		if err != nil {
			b.err, b.errAt = strings.TrimPrefix(err.Error(), "ops: "), time.Now()
		}
	}()
	ctx, cancel := context.WithTimeout(ctx, backupTimeout)
	defer cancel()

	if err := os.MkdirAll(b.cfg.Dir, 0o700); err != nil {
		return out, fmt.Errorf("ops: backup folder: %w", err)
	}
	// What a server stopped halfway left behind.
	stale, _ := filepath.Glob(filepath.Join(b.cfg.Dir, ".citus-*.partial"))
	for _, f := range stale {
		_ = os.Remove(f)
	}
	var size int64
	if err := s.pool.QueryRowContext(ctx, `SELECT pg_database_size(current_database())`).Scan(&size); err != nil {
		return out, fmt.Errorf("ops: size of the database: %w", err)
	}
	if d := diskUsage(b.cfg.Dir); d != nil && d.Total-d.Used < uint64(size)+spareDisk {
		return out, ErrBackupSpace
	}

	at := time.Now().Truncate(time.Second)
	name := func() string { return "citus-" + at.Format(stampForm) + "-" + kind + ".dump" }
	for exists(filepath.Join(b.cfg.Dir, name())) {
		at = at.Add(time.Second)
	}
	part := filepath.Join(b.cfg.Dir, "."+name()+".partial")
	defer func() { _ = os.Remove(part) }()
	// Made here first, so that only this user can ever read it.
	f, err := os.OpenFile(part, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return out, fmt.Errorf("ops: backup file: %w", err)
	}
	_ = f.Close()
	if err := dump(ctx, b.cfg, part); err != nil {
		return out, err
	}
	// After the dump: every file it knows of is there by then.
	if err := copyFiles(ctx, b.cfg.Files, s.filesDir(), time.Now()); err != nil {
		return out, err
	}
	fi, err := os.Stat(part)
	if err != nil {
		return out, fmt.Errorf("ops: backup file: %w", err)
	}
	if err := os.Rename(part, filepath.Join(b.cfg.Dir, name())); err != nil {
		return out, fmt.Errorf("ops: backup file: %w", err)
	}
	return Backup{Name: name(), Kind: kind, At: at, Size: fi.Size()}, nil
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// dump writes the database to file in pg_dump's custom format, then reads the
// whole file back to be sure it can be restored from.
func dump(ctx context.Context, cfg BackupConfig, file string) error {
	program := cfg.PgDump
	if program == "" {
		program = "pg_dump"
	}
	program, err := exec.LookPath(program)
	if err != nil {
		return fmt.Errorf("ops: pg_dump not found: %w", err)
	}
	u, err := url.Parse(cfg.DSN)
	if err != nil {
		return errors.New("ops: BACKUP_DATABASE_URL is not a valid address") // err would show the password
	}
	// The password goes by the environment: arguments show in the process list.
	env := os.Environ()
	if pw, ok := u.User.Password(); ok {
		env = append(env, "PGPASSWORD="+pw)
		u.User = url.User(u.User.Username())
	}
	if err := run(ctx, env, program, "--format=custom", "--no-password", "--lock-wait-timeout=60000",
		"--file="+file, "--dbname="+u.String()); err != nil {
		return err
	}
	restore := filepath.Join(filepath.Dir(program), strings.Replace(filepath.Base(program), "pg_dump", "pg_restore", 1))
	return run(ctx, env, restore, "--file="+os.DevNull, file)
}

func run(ctx context.Context, env []string, program string, args ...string) error {
	c := exec.CommandContext(ctx, program, args...)
	c.Env = env
	var stderr bytes.Buffer
	c.Stderr = &stderr
	if err := c.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if len(msg) > 500 {
			msg = msg[:500]
		}
		return fmt.Errorf("ops: %s: %w: %s", filepath.Base(program), err, strings.ToValidUTF8(msg, ""))
	}
	return nil
}

// KeepBackups makes the daily backup until ctx is done.
func (s *Service) KeepBackups(ctx context.Context) {
	if !s.backupsOn() {
		log.Printf("BACKUP_DIR and BACKUP_DATABASE_URL not set: no database backups")
		return
	}
	t := time.NewTicker(10 * time.Minute)
	defer t.Stop()
	for {
		s.autoBackup(ctx, time.Now())
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// autoBackup makes today's backup if it is due, and drops the oldest ones.
func (s *Service) autoBackup(ctx context.Context, now time.Time) {
	list, err := s.ListBackups()
	if err != nil {
		log.Printf("daily backup: %v", err)
		return
	}
	if !autoDue(list, now) {
		return
	}
	b, err := s.makeBackup(ctx, kindAuto)
	if err != nil {
		if !errors.Is(err, ErrBackupRunning) {
			log.Printf("daily backup: %v", err)
		}
		return
	}
	log.Printf("daily backup: %s (%d bytes)", b.Name, b.Size)
	if list, err = s.ListBackups(); err != nil {
		log.Printf("daily backup: %v", err)
		return
	}
	for _, name := range expired(list.Files) {
		if err := s.DeleteBackup(name); err != nil {
			log.Printf("daily backup: delete %s: %v", name, err)
		}
	}
}

func autoDue(list Backups, now time.Time) bool {
	if now.Hour() < autoHour || (list.ErrorAt != nil && now.Sub(*list.ErrorAt) < retryAfter) {
		return false
	}
	return !slices.ContainsFunc(list.Files, func(b Backup) bool {
		return b.Kind == kindAuto && b.At.Format(time.DateOnly) == now.Format(time.DateOnly)
	})
}

// expired are the daily backups beyond the ones kept; files is newest first.
func expired(files []Backup) []string {
	var out []string
	n := 0
	for _, b := range files {
		if b.Kind != kindAuto {
			continue
		}
		if n++; n > AutoKeep {
			out = append(out, b.Name)
		}
	}
	return out
}
