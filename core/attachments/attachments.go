// Package attachments keeps uploaded files (ADR 2.8, D13): the bytes on disk,
// what they are in platform.attachments. A file is stored under its company
// and its own hash, so the same file is kept once per company.
package attachments

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"unicode/utf8"

	"citus/core/platform"
)

// MaxSize is the largest file accepted.
const MaxSize = 20 << 20

// Errors the user can act on.
var (
	ErrOff      = errors.New("attachments: no storage folder is set up on this server")
	ErrTooLarge = errors.New("attachments: the file is larger than 20 MB")
	ErrEmpty    = errors.New("attachments: the file is empty")
	ErrType     = errors.New("attachments: this type of file is not accepted")
	ErrMissing  = errors.New("attachments: the file is no longer in the storage folder")
)

// File is a stored file.
type File struct {
	ID     string
	SHA256 string
	Size   int64
	Type   string
	Key    string
}

// Store keeps files in a folder.
type Store struct{ dir string }

// NewStore constructs the store; an empty dir means attachments are off.
func NewStore(dir string) *Store { return &Store{dir: dir} }

// Enabled reports whether files can be kept.
func (s *Store) Enabled() bool { return s.dir != "" }

// Dir is the folder.
func (s *Store) Dir() string { return s.dir }

// TypeOf tells what a file is from its content, never from its name: PDF,
// JPEG, PNG, WebP or text (CSV, OFX). Anything else is refused.
func TypeOf(b []byte) (string, error) {
	if len(b) == 0 {
		return "", ErrEmpty
	}
	if bytes.Contains(b[:min(len(b), 1024)], []byte("%PDF-")) {
		return "application/pdf", nil
	}
	switch t, _, _ := strings.Cut(http.DetectContentType(b), ";"); t {
	case "image/jpeg", "image/png", "image/webp":
		return t, nil
	case "text/plain", "text/xml":
		return "text/plain", nil
	case "text/html": // an OFX file may look like it; it is never served as HTML
		return "text/plain", nil
	case "application/octet-stream":
		// A CSV in an old Windows encoding.
		if !utf8.Valid(b) && !bytes.ContainsRune(b, 0) {
			return "text/plain", nil
		}
	}
	return "", ErrType
}

var keyRe = regexp.MustCompile(`^[0-9a-f-]{36}/[0-9a-f]{2}/[0-9a-f]{64}$`)

func (s *Store) path(key string) (string, error) {
	if s.dir == "" {
		return "", ErrOff
	}
	if !keyRe.MatchString(key) {
		return "", ErrMissing
	}
	return filepath.Join(s.dir, filepath.FromSlash(key)), nil
}

// Save stores a file and records it. The file is written before the
// transaction commits: one left behind by a rollback is harmless, since the
// same content is found again under the same name.
func (s *Store) Save(ctx context.Context, tx platform.Tx, b []byte) (File, error) {
	var f File
	if !s.Enabled() {
		return f, ErrOff
	}
	if len(b) > MaxSize {
		return f, ErrTooLarge
	}
	typ, err := TypeOf(b)
	if err != nil {
		return f, err
	}
	sum := sha256.Sum256(b)
	f = File{SHA256: hex.EncodeToString(sum[:]), Size: int64(len(b)), Type: typ}
	f.Key = strings.ToLower(string(tx.CompanyID())) + "/" + f.SHA256[:2] + "/" + f.SHA256
	if err := s.write(f.Key, b); err != nil {
		return f, err
	}
	err = tx.QueryRowContext(ctx, `
		INSERT INTO platform.attachments (company_id, sha256, size_bytes, mime_type, storage_key, uploaded_by)
		VALUES ($1, $2, $3, $4, $5, NULLIF($6,'')::uuid)
		ON CONFLICT (company_id, sha256) DO UPDATE SET storage_key = excluded.storage_key
		RETURNING id::text`, string(tx.CompanyID()), f.SHA256, f.Size, f.Type, f.Key, string(tx.UserID())).Scan(&f.ID)
	if err != nil {
		return f, fmt.Errorf("attachments: record: %w", err)
	}
	return f, nil
}

func (s *Store) write(key string, b []byte) error {
	path, err := s.path(key)
	if err != nil {
		return err
	}
	if fi, err := os.Stat(path); err == nil && fi.Size() == int64(len(b)) {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return fmt.Errorf("attachments: folder: %w", err)
	}
	t, err := os.CreateTemp(filepath.Dir(path), ".new-*")
	if err != nil {
		return fmt.Errorf("attachments: write: %w", err)
	}
	defer func() { _ = os.Remove(t.Name()) }()
	_, err = t.Write(b)
	if err == nil {
		err = t.Sync()
	}
	if cerr := t.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Rename(t.Name(), path)
	}
	if err != nil {
		return fmt.Errorf("attachments: write: %w", err)
	}
	return nil
}

// Read returns a file's content.
func (s *Store) Read(key string) ([]byte, error) {
	path, err := s.path(key)
	if err != nil {
		return nil, err
	}
	f, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, ErrMissing
	}
	if err != nil {
		return nil, fmt.Errorf("attachments: read: %w", err)
	}
	defer func() { _ = f.Close() }()
	return io.ReadAll(io.LimitReader(f, MaxSize+1))
}

// Forget drops the record of a file. The caller deletes the file itself with
// Remove once the transaction is committed.
func (s *Store) Forget(ctx context.Context, tx platform.Tx, id string) error {
	if _, err := tx.ExecContext(ctx, `DELETE FROM platform.attachments WHERE id = $1::uuid AND company_id = $2::uuid`,
		id, string(tx.CompanyID())); err != nil {
		return fmt.Errorf("attachments: forget: %w", err)
	}
	return nil
}

// Remove deletes the file.
func (s *Store) Remove(key string) error {
	path, err := s.path(key)
	if err != nil {
		return err
	}
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("attachments: remove: %w", err)
	}
	return nil
}
