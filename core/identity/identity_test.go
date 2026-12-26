package identity

import (
	"testing"
	"time"
)

// TestTokenHashIsCheap: every request hashes its session token.
func TestTokenHashIsCheap(t *testing.T) {
	token, err := newOpaqueToken()
	if err != nil {
		t.Fatal(err)
	}
	if h := hashToken(token); h == token || len(h) != 43 || h != hashToken(token) {
		t.Fatalf("hash %q", h)
	}
	start := time.Now()
	for range 1000 {
		hashToken(token)
	}
	if each := time.Since(start) / 1000; each > 50*time.Microsecond {
		t.Errorf("a token hash takes %v", each)
	}
}

func TestHashVerify(t *testing.T) {
	h, err := HashPassword("secret123")
	if err != nil {
		t.Fatalf("hash: %v", err)
	}
	ok, err := VerifyPassword(h, "secret123")
	if err != nil || !ok {
		t.Fatalf("expected verify ok, got %v %v", ok, err)
	}
	bad, _ := VerifyPassword(h, "wrong")
	if bad {
		t.Fatalf("expected wrong password to fail")
	}
}

func TestHashDifferentSalts(t *testing.T) {
	h1, _ := HashPassword("pw")
	h2, _ := HashPassword("pw")
	if h1 == h2 {
		t.Fatalf("expected different salts to produce different hashes")
	}
}