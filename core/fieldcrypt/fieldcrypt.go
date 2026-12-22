// Package fieldcrypt encrypts single sensitive column values (a SIN) with
// AES-256-GCM, so a database dump alone does not reveal them. The key lives
// outside the database, in the server's environment; losing it loses the
// encrypted values, so it must be backed up separately from the database.
package fieldcrypt

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
)

// EnvKey names the environment variable holding the base64 32-byte key.
const EnvKey = "CITUS_FIELD_KEY"

// ErrWrongKey is returned when a value was sealed with another key.
var ErrWrongKey = errors.New("fieldcrypt: the value was encrypted with a different key")

const version = 1

// Cipher seals and opens values. It is safe for concurrent use.
type Cipher struct {
	aead cipher.AEAD
	id   [4]byte // identifies the key, so a wrong key is told apart from damage
}

// New builds a Cipher from a base64-encoded 32-byte key.
func New(key string) (*Cipher, error) {
	raw, err := base64.StdEncoding.DecodeString(strings.TrimSpace(key))
	if err != nil || len(raw) != 32 {
		return nil, fmt.Errorf("fieldcrypt: the key must be 32 bytes in base64 (openssl rand -base64 32)")
	}
	block, err := aes.NewCipher(raw)
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	c := &Cipher{aead: aead}
	sum := sha256.Sum256(append([]byte("citus-field-key-id:"), raw...))
	copy(c.id[:], sum[:4])
	return c, nil
}

// Seal encrypts plain. context names the row and column the value belongs to;
// Open needs the same context, so a ciphertext copied to another row is
// refused.
func (c *Cipher) Seal(plain, context string) ([]byte, error) {
	out := append([]byte{version}, c.id[:]...)
	nonce := make([]byte, c.aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}
	out = append(out, nonce...)
	return c.aead.Seal(out, nonce, []byte(plain), []byte(context)), nil
}

// Open decrypts a value made by Seal.
func (c *Cipher) Open(sealed []byte, context string) (string, error) {
	head := 1 + len(c.id)
	if len(sealed) < head+c.aead.NonceSize() || sealed[0] != version {
		return "", errors.New("fieldcrypt: not an encrypted value")
	}
	if !bytes.Equal(sealed[1:head], c.id[:]) {
		return "", ErrWrongKey
	}
	body := sealed[head:]
	n := c.aead.NonceSize()
	plain, err := c.aead.Open(nil, body[:n], body[n:], []byte(context))
	if err != nil {
		return "", fmt.Errorf("fieldcrypt: open: %w", err)
	}
	return string(plain), nil
}
