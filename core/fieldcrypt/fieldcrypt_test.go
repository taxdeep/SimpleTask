package fieldcrypt

import (
	"bytes"
	"encoding/base64"
	"errors"
	"testing"
)

func key(b byte) string { return base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{b}, 32)) }

func TestSealOpen(t *testing.T) {
	c, err := New(key(1))
	if err != nil {
		t.Fatal(err)
	}
	a, _ := c.Seal("046454286", "row-1")
	b, _ := c.Seal("046454286", "row-1")
	if bytes.Equal(a, b) || bytes.Contains(a, []byte("046454286")) {
		t.Error("ciphertext repeats or contains the plaintext")
	}
	if got, err := c.Open(a, "row-1"); err != nil || got != "046454286" {
		t.Errorf("open: %q, %v", got, err)
	}
	if _, err := c.Open(a, "row-2"); err == nil {
		t.Error("opened under another row's context")
	}
	a[len(a)-1] ^= 1
	if _, err := c.Open(a, "row-1"); err == nil {
		t.Error("opened a damaged value")
	}
	other, _ := New(key(2))
	if _, err := other.Open(b, "row-1"); !errors.Is(err, ErrWrongKey) {
		t.Errorf("wrong key: %v", err)
	}
	if _, err := c.Open([]byte("x"), ""); err == nil {
		t.Error("opened garbage")
	}
	for _, k := range []string{"", "abc", base64.StdEncoding.EncodeToString([]byte("short"))} {
		if _, err := New(k); err == nil {
			t.Errorf("accepted key %q", k)
		}
	}
}
