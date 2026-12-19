package identity

import "testing"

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