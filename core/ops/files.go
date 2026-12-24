package ops

import (
	"archive/tar"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"time"
)

// keepRemoved is how long the copy of a file deleted since is kept.
const keepRemoved = 30 * 24 * time.Hour

// An uploaded file is stored under its company and its own hash
// (core/attachments), so it never changes and is copied once.
var uploadName = regexp.MustCompile(`^[0-9a-f-]{36}/[0-9a-f]{2}/[0-9a-f]{64}$`)

func (s *Service) filesDir() string { return filepath.Join(s.backup.cfg.Dir, "files") }

// walkFiles visits the uploaded files in a folder; a missing folder is empty.
func walkFiles(dir string, fn func(name string, d fs.DirEntry) error) error {
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, err := filepath.Rel(dir, path)
		if err != nil {
			return err
		}
		if name := filepath.ToSlash(rel); uploadName.MatchString(name) && d.Type().IsRegular() {
			return fn(name, d)
		}
		return nil
	})
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}

func countFiles(dir string) (a Attachments, err error) {
	err = walkFiles(dir, func(_ string, d fs.DirEntry) error {
		fi, err := d.Info()
		if err != nil {
			return err
		}
		a.Files, a.Size = a.Files+1, a.Size+fi.Size()
		return nil
	})
	if err != nil {
		err = fmt.Errorf("ops: copies of files: %w", err)
	}
	return a, err
}

// copyFiles brings the copies up to date: files not copied yet are, and
// copies of files deleted long ago go.
func copyFiles(ctx context.Context, from, to string, now time.Time) error {
	if from == "" {
		return nil
	}
	err := walkFiles(from, func(name string, d fs.DirEntry) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		fi, err := d.Info()
		if errors.Is(err, os.ErrNotExist) {
			return nil // deleted meanwhile
		}
		if err != nil {
			return err
		}
		dst := filepath.Join(to, filepath.FromSlash(name))
		if have, err := os.Stat(dst); err == nil && have.Size() == fi.Size() {
			return nil
		}
		return copyFile(filepath.Join(from, filepath.FromSlash(name)), dst)
	})
	if err != nil {
		return fmt.Errorf("ops: copy uploaded files: %w", err)
	}
	err = walkFiles(to, func(name string, _ fs.DirEntry) error {
		path := filepath.Join(to, filepath.FromSlash(name))
		if exists(filepath.Join(from, filepath.FromSlash(name))) {
			return nil
		}
		// The first backup without the original starts the clock.
		mark := path + ".gone"
		fi, err := os.Stat(mark)
		if errors.Is(err, os.ErrNotExist) {
			return os.WriteFile(mark, nil, 0o600)
		}
		if err != nil || now.Sub(fi.ModTime()) < keepRemoved {
			return err
		}
		if err := os.Remove(path); err != nil {
			return err
		}
		return os.Remove(mark)
	})
	if err != nil {
		return fmt.Errorf("ops: tidy copies of files: %w", err)
	}
	return nil
}

func copyFile(from, to string) error {
	in, err := os.Open(from)
	if err != nil {
		return err
	}
	defer func() { _ = in.Close() }()
	if err := os.MkdirAll(filepath.Dir(to), 0o700); err != nil {
		return err
	}
	part := to + ".partial"
	out, err := os.OpenFile(part, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, in)
	if err == nil {
		err = out.Sync()
	}
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Rename(part, to)
	}
	if err != nil {
		_ = os.Remove(part)
	}
	_ = os.Remove(to + ".gone") // it was deleted and uploaded again
	return err
}

// WriteFiles writes all copies as one tar file, to be unpacked into the
// uploads folder.
func (s *Service) WriteFiles(ctx context.Context, w io.Writer) error {
	if !s.backupsOn() {
		return ErrBackupOff
	}
	t := tar.NewWriter(w)
	dir := s.filesDir()
	if err := walkFiles(dir, func(name string, d fs.DirEntry) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		f, err := os.Open(filepath.Join(dir, filepath.FromSlash(name)))
		if err != nil {
			return err
		}
		defer func() { _ = f.Close() }()
		fi, err := f.Stat()
		if err != nil {
			return err
		}
		if err := t.WriteHeader(&tar.Header{Name: name, Mode: 0o600, Size: fi.Size(), ModTime: fi.ModTime()}); err != nil {
			return err
		}
		_, err = io.Copy(t, f)
		return err
	}); err != nil {
		return fmt.Errorf("ops: write files: %w", err)
	}
	return t.Close()
}
