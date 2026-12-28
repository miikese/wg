// Package auth implements account credentials, sessions, and character ownership.
package auth

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"fmt"
	"strings"

	"golang.org/x/crypto/argon2"
)

// Error identifies an expected account failure without exposing internal details.
type Error string

func (e Error) Error() string { return string(e) }

// Expected account errors.
const (
	ErrInvalid      Error = "invalid input"
	ErrUnauthorized Error = "invalid credentials or token"
	ErrConflict     Error = "account or character already exists"
	ErrBusy         Error = "password service busy"
	ErrNotFound     Error = "character not found"
)

// Passwords bounds concurrent Argon2id memory use.
type Passwords struct{ slots chan struct{} }

// NewPasswords creates a password hasher with a bounded number of workers.
func NewPasswords(workers int) *Passwords { return &Passwords{slots: make(chan struct{}, workers)} }

func (p *Passwords) acquire(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	select {
	case p.slots <- struct{}{}:
		return nil
	default:
		return ErrBusy
	}
}

// Hash produces a salted Argon2id PHC string. Passwords are never trimmed.
func (p *Passwords) Hash(ctx context.Context, password string) (string, error) {
	if len(password) < 12 || len(password) > 128 {
		return "", ErrInvalid
	}
	if err := p.acquire(ctx); err != nil {
		return "", err
	}
	defer func() { <-p.slots }()
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	key := argon2.IDKey([]byte(password), salt, 2, 19*1024, 1, 32)
	if err := ctx.Err(); err != nil {
		return "", err
	}
	return fmt.Sprintf("$argon2id$v=19$m=19456,t=2,p=1$%s$%s", base64.RawStdEncoding.EncodeToString(salt), base64.RawStdEncoding.EncodeToString(key)), nil
}

// Verify checks a PHC string and rejects unsupported parameters before allocating.
func (p *Passwords) Verify(ctx context.Context, password, hash string) (bool, error) {
	if len(password) > 128 {
		return false, ErrInvalid
	}
	parts := strings.Split(hash, "$")
	if len(parts) != 6 || parts[0] != "" || parts[1] != "argon2id" || parts[2] != "v=19" || parts[3] != "m=19456,t=2,p=1" {
		return false, ErrUnauthorized
	}
	salt, err := base64.RawStdEncoding.DecodeString(parts[4])
	if err != nil || len(salt) != 16 {
		return false, ErrUnauthorized
	}
	expected, err := base64.RawStdEncoding.DecodeString(parts[5])
	if err != nil || len(expected) != 32 {
		return false, ErrUnauthorized
	}
	if err := p.acquire(ctx); err != nil {
		return false, err
	}
	defer func() { <-p.slots }()
	actual := argon2.IDKey([]byte(password), salt, 2, 19*1024, 1, 32)
	if err := ctx.Err(); err != nil {
		return false, err
	}
	return subtle.ConstantTimeCompare(actual, expected) == 1, nil
}
