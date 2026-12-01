package auth

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"unicode/utf8"

	"github.com/google/uuid"

	"starterkit/internal/modules/audit"
	"starterkit/internal/platform/database"
	"starterkit/internal/platform/security"
)

// ErrPasswordLength refuses a password too short or too long.
var ErrPasswordLength = fmt.Errorf("use %d to %d characters", security.MinPasswordLength, security.MaxPasswordLength)

// ErrNoPassword means the account has no password.
var ErrNoPassword = errors.New("the account has no password")

// CredentialRepository stores password hashes.
type CredentialRepository interface {
	SetPasswordHash(ctx context.Context, userID uuid.UUID, hash string) error
	// PasswordHash returns ErrNoPassword if there is none.
	PasswordHash(ctx context.Context, userID uuid.UUID) (string, error)
}

// Passwords keeps what people sign in with.
type Passwords struct {
	tx         database.Transactor
	repository CredentialRepository
	auditor    Auditor
}

// NewPasswords returns Passwords stored in repository.
func NewPasswords(tx database.Transactor, repository CredentialRepository, auditor Auditor) *Passwords {
	return &Passwords{tx: tx, repository: repository, auditor: auditor}
}

// ValidPassword reports whether a new password may be used.
func ValidPassword(password string) error {
	if n := utf8.RuneCountInString(password); n < security.MinPasswordLength || n > security.MaxPasswordLength {
		return ErrPasswordLength
	}
	return nil
}

// Hash checks a new password and hashes it. It is slow on purpose: do it before opening a transaction.
func (p *Passwords) Hash(password string) (string, error) {
	if err := ValidPassword(password); err != nil {
		return "", err
	}
	return security.HashPassword(password)
}

// Store gives an account the password that Hash made. It does not ask for the old one: callers establish that they may.
func (p *Passwords) Store(ctx context.Context, userID uuid.UUID, hash string) error {
	return p.tx.InTx(ctx, func(ctx context.Context) error {
		if err := p.repository.SetPasswordHash(ctx, userID, hash); err != nil {
			return err
		}
		return p.auditor.Record(ctx, audit.Entry{
			Category: audit.Security, Action: "password.set", TargetType: "user", TargetID: &userID,
		})
	})
}

// Set hashes and stores a password.
func (p *Passwords) Set(ctx context.Context, userID uuid.UUID, password string) error {
	hash, err := p.Hash(password)
	if err != nil {
		return err
	}
	return p.Store(ctx, userID, hash)
}

// A hash of nothing anyone knows, to spend the same time on an account that does not exist.
var decoy = sync.OnceValues(func() (string, error) { return security.HashPassword(uuid.NewString()) })

// Matches reports whether password is the account's. It takes as long for an account without a password, or none at
// all (uuid.Nil), so that timing does not tell which addresses are registered.
func (p *Passwords) Matches(ctx context.Context, userID uuid.UUID, password string) (bool, error) {
	hash, err := p.repository.PasswordHash(ctx, userID)
	missing := errors.Is(err, ErrNoPassword)
	if missing {
		hash, err = decoy()
	}
	if err != nil {
		return false, err
	}
	// Nothing longer is ever accepted, and hashing it would be wasted work.
	if len(password) > 4*security.MaxPasswordLength {
		password = ""
	}
	ok, err := security.VerifyPassword(password, hash)
	return ok && !missing, err
}

// Has reports whether an account signs in with a password.
func (p *Passwords) Has(ctx context.Context, userID uuid.UUID) (bool, error) {
	_, err := p.repository.PasswordHash(ctx, userID)
	if errors.Is(err, ErrNoPassword) {
		return false, nil
	}
	return err == nil, err
}
