// Package identity implements authentication: Argon2id password hashing,
// server-side opaque session tokens (ADR "认证"), and login/logout/me routes.
//
// No JWT: an accounting system must be able to revoke a session immediately
// (ADR 认证). Sessions live in platform.sessions and the token is an opaque
// random value; only its Argon2id hash is stored.
package identity

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"strings"
	"time"

	"golang.org/x/crypto/argon2"

	"citus/core/platform"
)

// Argon2id parameters. These are memory-hard enough for 2026 and keep login
// latency reasonable. Tune via config if needed.
const (
	argonTime    = 3
	argonMemory  = 64 * 1024 // 64 MiB
	argonThreads = 2
	argonKeyLen  = 32
	argonSaltLen = 16
)

// HashPassword derives an Argon2id hash of a password.
func HashPassword(password string) (string, error) {
	salt := make([]byte, argonSaltLen)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	key := argon2.IDKey([]byte(password), salt, argonTime, argonMemory, argonThreads, argonKeyLen)
	return encodeHash(salt, key), nil
}

// VerifyPassword checks a password against an encoded Argon2id hash.
func VerifyPassword(encoded, password string) (bool, error) {
	salt, key, params, err := decodeHash(encoded)
	if err != nil {
		return false, err
	}
	other := argon2.IDKey([]byte(password), salt, params.time, params.memory, uint8(params.threads), params.keyLen)
	return subtle.ConstantTimeCompare(key, other) == 1, nil
}

type params struct{ time, memory, threads, keyLen uint32 }

func encodeHash(salt, key []byte) string {
	return "argon2id$v=19$m=" + itoa(argonMemory) +
		",t=" + itoa(argonTime) +
		",p=" + itoa(argonThreads) +
		"$" + base64.RawStdEncoding.EncodeToString(salt) +
		"$" + base64.RawStdEncoding.EncodeToString(key)
}

func decodeHash(encoded string) ([]byte, []byte, params, error) {
	parts := strings.Split(encoded, "$")
	if len(parts) != 5 || parts[0] != "argon2id" {
		return nil, nil, params{}, errors.New("identity: invalid hash format")
	}
	meta := strings.Split(parts[2], ",")
	var p params
	for _, kv := range meta {
		kvp := strings.SplitN(kv, "=", 2)
		if len(kvp) != 2 {
			continue
		}
		switch kvp[0] {
		case "m":
			p.memory = atoi(kvp[1])
		case "t":
			p.time = atoi(kvp[1])
		case "p":
			p.threads = atoi(kvp[1])
		}
	}
	p.keyLen = argonKeyLen
	salt, err := base64.RawStdEncoding.DecodeString(parts[3])
	if err != nil {
		return nil, nil, p, err
	}
	key, err := base64.RawStdEncoding.DecodeString(parts[4])
	if err != nil {
		return nil, nil, p, err
	}
	return salt, key, p, nil
}

func itoa(n uint32) string {
	var b [12]byte
	i := len(b)
	for {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
		if n == 0 {
			break
		}
	}
	return string(b[i:])
}

func atoi(s string) uint32 {
	var n uint32
	for _, c := range s {
		if c < '0' || c > '9' {
			break
		}
		n = n*10 + uint32(c-'0')
	}
	return n
}

// Session is an opaque token bound to a user. Only the token's hash is stored.
type Session struct {
	Token   string
	Expires int64
}

// Store is the persistence boundary for users and sessions.
type Store interface {
	UserByEmail(ctx context.Context, tx platform.Tx, email string) (UserRecord, error)
	InsertSession(ctx context.Context, tx platform.Tx, s SessionRecord) error
	// SessionUser resolves a live session, and keeps it alive (SessionTerms).
	SessionUser(ctx context.Context, tx platform.Tx, tokenHash string, terms SessionTerms) (platform.UserID, error)
	DeleteSession(ctx context.Context, tx platform.Tx, tokenHash string) error
	// InsertUser creates a new user. Used by bootstrap and by sysadmin user
	// administration.
	InsertUser(ctx context.Context, tx platform.Tx, in CreateUserInput) (platform.UserID, error)
	// CountUsers returns the number of active users. Used to gate bootstrap.
	CountUsers(ctx context.Context, tx platform.Tx) (int, error)
	// IsSysadmin reports whether the user is a system administrator.
	IsSysadmin(ctx context.Context, tx platform.Tx, userID platform.UserID) (bool, error)
	// ListUsers returns all users (sysadmin user administration).
	ListUsers(ctx context.Context, tx platform.Tx) ([]User, error)
	// UserByID loads one user.
	UserByID(ctx context.Context, tx platform.Tx, userID platform.UserID) (User, error)
	// SetActive enables or disables a user.
	SetActive(ctx context.Context, tx platform.Tx, userID platform.UserID, active bool) error
}

// UserRecord is a persisted user (login path: carries the password hash).
type UserRecord struct {
	ID           platform.UserID
	Email        string
	PasswordHash string
	IsSysadmin   bool
}

// User is a user as shown in the administration UI (no secret material).
type User struct {
	ID         platform.UserID
	Email      string
	IsSysadmin bool
	Active     bool
}

// CreateUserInput describes a user to create.
type CreateUserInput struct {
	Email        string
	PasswordHash string
	IsSysadmin   bool
}

// ErrEmailTaken is returned when the email already belongs to a user.
var ErrEmailTaken = errors.New("identity: email already registered")

// ErrWeakPasswordForCreate is returned when an admin-created password is short.
var ErrWeakPasswordForCreate = errors.New("identity: password must be at least 10 characters")

// IsSysadmin reports whether the user is a system administrator.
func (s *Service) IsSysadmin(ctx context.Context, tx platform.Tx, userID platform.UserID) (bool, error) {
	return s.store.IsSysadmin(ctx, tx, userID)
}

// UserByEmail looks up a user by email (used when adding a company member by
// address).
func (s *Service) UserByEmail(ctx context.Context, tx platform.Tx, email string) (UserRecord, error) {
	return s.store.UserByEmail(ctx, tx, strings.ToLower(strings.TrimSpace(email)))
}

// ListUsers returns every user, for the administration screen.
func (s *Service) ListUsers(ctx context.Context, tx platform.Tx) ([]User, error) {
	return s.store.ListUsers(ctx, tx)
}

// UserByID loads one user.
func (s *Service) UserByID(ctx context.Context, tx platform.Tx, userID platform.UserID) (User, error) {
	return s.store.UserByID(ctx, tx, userID)
}

// SetActive enables or disables a user account.
func (s *Service) SetActive(ctx context.Context, tx platform.Tx, userID platform.UserID, active bool) error {
	return s.store.SetActive(ctx, tx, userID, active)
}

// CreateUser creates a user on behalf of a sysadmin. Unlike CreateFirstUser it
// is NOT gated on an empty database; the caller must have checked that the
// acting user is a sysadmin.
func (s *Service) CreateUser(ctx context.Context, tx platform.Tx, email, password string, isSysadmin bool) (platform.UserID, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	if strings.TrimSpace(email) == "" || !strings.Contains(email, "@") {
		return "", ErrBadEmail
	}
	if len(password) < 10 {
		return "", ErrWeakPasswordForCreate
	}
	hash, err := HashPassword(password)
	if err != nil {
		return "", err
	}
	return s.store.InsertUser(ctx, tx, CreateUserInput{
		Email:        email,
		PasswordHash: hash,
		IsSysadmin:   isSysadmin,
	})
}

// SessionRecord is a persisted session.
type SessionRecord struct {
	UserID    platform.UserID
	TokenHash string
	ExpiresAt int64
}

// Service implements login/logout/session.
type Service struct {
	store  Store
	ttlSec int64
}

// SessionTerms is how long sessions live. A session in use is extended: when
// less than half of Idle is left it gets a full Idle again, never past Longest
// after the login.
type SessionTerms struct {
	IdleSec    int64
	LongestSec int64
}

// longestSessionSec: after 30 days a new login is needed however much a
// session is used.
const longestSessionSec = 30 * 24 * 3600

// NewService constructs the identity service.
func NewService(store Store, ttlSec int64) *Service {
	if ttlSec <= 0 {
		ttlSec = 7 * 24 * 3600
	}
	return &Service{store: store, ttlSec: ttlSec}
}

// ErrNotFound is returned when a user/session does not exist.
var ErrNotFound = errors.New("identity: not found")

// ErrBadCredentials is returned on wrong email/password.
var ErrBadCredentials = errors.New("identity: invalid email or password")

// ErrAlreadyBootstrapped is returned when CreateFirstUser is called after a
// user already exists. This closes the endpoint permanently (ADR 认证: no open
// self-registration).
var ErrAlreadyBootstrapped = errors.New("identity: a user already exists")

// NeedsSetup reports whether no user exists yet (first-run screen).
func (s *Service) NeedsSetup(ctx context.Context, tx platform.Tx) (bool, error) {
	n, err := s.store.CountUsers(ctx, tx)
	if err != nil {
		return false, err
	}
	return n == 0, nil
}

// CreateFirstUser creates the very first user. It refuses if any user already
// exists, so it can never be used as an open registration endpoint.
func (s *Service) CreateFirstUser(ctx context.Context, tx platform.Tx, email, password string) (platform.UserID, error) {
	needs, err := s.NeedsSetup(ctx, tx)
	if err != nil {
		return "", err
	}
	if !needs {
		return "", ErrAlreadyBootstrapped
	}
	if len(password) < 10 {
		return "", ErrWeakPassword
	}
	if strings.TrimSpace(email) == "" {
		return "", ErrBadEmail
	}
	hash, err := HashPassword(password)
	if err != nil {
		return "", err
	}
	return s.store.InsertUser(ctx, tx, CreateUserInput{
		Email:        strings.ToLower(strings.TrimSpace(email)),
		PasswordHash: hash,
		IsSysadmin:   true,
	})
}

// ErrWeakPassword is returned when the first-run password is too short.
var ErrWeakPassword = errors.New("identity: password must be at least 10 characters")

// ErrBadEmail is returned for a malformed email on first-run setup.
var ErrBadEmail = errors.New("identity: a valid email is required")

// Login verifies the password and issues a session token.
func (s *Service) Login(ctx context.Context, tx platform.Tx, email, password string) (Session, error) {
	rec, err := s.store.UserByEmail(ctx, tx, email)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return Session{}, ErrBadCredentials
		}
		return Session{}, err
	}
	ok, err := VerifyPassword(rec.PasswordHash, password)
	if err != nil || !ok {
		return Session{}, ErrBadCredentials
	}
	token, err := newOpaqueToken()
	if err != nil {
		return Session{}, err
	}
	exp := time.Now().Add(time.Duration(s.ttlSec) * time.Second).Unix()
	if err := s.store.InsertSession(ctx, tx, SessionRecord{
		UserID:    rec.ID,
		TokenHash: hashToken(token),
		ExpiresAt: exp,
	}); err != nil {
		return Session{}, err
	}
	return Session{Token: token, Expires: exp}, nil
}

// Authenticate resolves an opaque token to a user id.
func (s *Service) Authenticate(ctx context.Context, tx platform.Tx, token string) (platform.UserID, error) {
	if token == "" {
		return "", ErrNotFound
	}
	return s.store.SessionUser(ctx, tx, hashToken(token),
		SessionTerms{IdleSec: s.ttlSec, LongestSec: max(s.ttlSec, longestSessionSec)})
}

// Logout revokes a session.
func (s *Service) Logout(ctx context.Context, tx platform.Tx, token string) error {
	return s.store.DeleteSession(ctx, tx, hashToken(token))
}

func newOpaqueToken() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

// hashToken is how a token is stored. A token is 32 random bytes, so nobody can
// guess it from its hash and a slow password hash would only cost time: it is
// computed for every request.
func hashToken(token string) string {
	b := sha256.Sum256([]byte(token))
	return base64.RawStdEncoding.EncodeToString(b[:])
}