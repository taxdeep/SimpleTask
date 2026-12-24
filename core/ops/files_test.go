package ops

import (
	"archive/tar"
	"bytes"
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestCopiesOfUploadedFiles(t *testing.T) {
	from, dir := t.TempDir(), t.TempDir()
	s := NewService(nil, "test", BackupConfig{Dir: dir, DSN: "x", Files: from})
	name := strings.Repeat("0", 8) + "-0000-0000-0000-" + strings.Repeat("0", 12) + "/ab/" + strings.Repeat("ab", 32)
	src := filepath.Join(from, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(src), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(src, []byte("statement"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(from, "notes.txt"), []byte("not ours"), 0o600); err != nil {
		t.Fatal(err)
	}
	run := func(now time.Time) Attachments {
		t.Helper()
		if err := copyFiles(context.Background(), from, s.filesDir(), now); err != nil {
			t.Fatal(err)
		}
		a, err := countFiles(s.filesDir())
		if err != nil {
			t.Fatal(err)
		}
		return a
	}
	if a := run(time.Now()); a.Files != 1 || a.Size != 9 {
		t.Fatalf("copied %+v", a)
	}
	var b bytes.Buffer
	if err := s.WriteFiles(context.Background(), &b); err != nil {
		t.Fatal(err)
	}
	r := tar.NewReader(&b)
	h, err := r.Next()
	if err != nil || h.Name != name {
		t.Fatalf("tar: %v %v", h, err)
	}
	if got, _ := io.ReadAll(r); string(got) != "statement" {
		t.Fatalf("tar holds %q", got)
	}
	// A deleted file's copy stays for a month.
	if err := os.Remove(src); err != nil {
		t.Fatal(err)
	}
	run(time.Now())
	if a := run(time.Now().Add(keepRemoved - time.Hour)); a.Files != 1 {
		t.Fatal("the copy went too soon")
	}
	if a := run(time.Now().Add(keepRemoved + time.Hour)); a.Files != 0 {
		t.Fatal("the copy was kept for ever")
	}
}
