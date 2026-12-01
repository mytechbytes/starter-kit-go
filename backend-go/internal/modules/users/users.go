// Package users owns accounts and profiles.
package users

import (
	"context"
	"errors"
	"fmt"
	"net/mail"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"starterkit/internal/modules/audit"
	"starterkit/internal/platform/database"
)

// Status is where an account stands.
type Status string

const (
	Pending     Status = "pending" // registered, not yet verified
	Invited     Status = "invited" // added by an administrator, not yet accepted
	Active      Status = "active"
	Suspended   Status = "suspended"
	Deactivated Status = "deactivated"
)

// Account is a user together with the parts of the profile that lists and menus show.
type Account struct {
	ID    uuid.UUID
	Email *string // empty for an account that signs in by mobile number only
	// EmailVerifiedAt is empty until the person has shown the address is theirs.
	EmailVerifiedAt *time.Time
	Phone           *string
	Status          Status
	FirstName       string
	LastName        string
	DisplayName     string
	Designation     *string
	AvatarID        *uuid.UUID
	LastActiveAt    *time.Time
	CreatedAt       time.Time
}

// NewAccount is what is needed to make an account.
type NewAccount struct {
	Email         string
	EmailVerified bool
	Status        Status
	FirstName     string
	LastName      string
	DisplayName   string // made from the names if empty
	Designation   string
	Company       string
	Country       string
	// Phone is in international form and already shown to be the person's.
	Phone string
	// Timezone and Language are what the account starts with; UTC and English if empty.
	Timezone string
	Language string
}

var (
	ErrNotFound     = errors.New("no such user")
	ErrEmailTaken   = errors.New("this email is already in use")
	ErrPhoneTaken   = errors.New("this mobile number is already in use")
	ErrInvalidEmail = errors.New("enter a valid email address")
	ErrInvalidName  = errors.New("enter a name of at most 80 characters")
)

// Repository stores accounts. Every method but Insert, Discard and those about deleted accounts concerns accounts that
// are not deleted.
type Repository interface {
	// LockDeleted returns an account deleted and not yet erased, held until the transaction ends. ErrNotFound.
	LockDeleted(context.Context, uuid.UUID) (Account, error)
	// Restore brings such an account back with a standing. ErrEmailTaken or ErrPhoneTaken if another has since
	// taken its address or number.
	Restore(context.Context, uuid.UUID, Status) (bool, error)
	// Insert stores a new account and its profile, returning when it was made. ErrEmailTaken or ErrPhoneTaken if
	// another account uses one.
	Insert(ctx context.Context, account Account, profile Profile) (time.Time, error)
	// Get and the finders return ErrNotFound for what does not exist or was deleted.
	Get(context.Context, uuid.UUID) (Account, error)
	FindByEmail(context.Context, string) (Account, error)
	FindByPhone(context.Context, string) (Account, error)
	UpdateNames(ctx context.Context, account Account, profile Profile) error
	// ActivatePending reports whether the account was waiting.
	ActivatePending(context.Context, uuid.UUID) (bool, error)
	// MarkEmailVerified reports whether the account uses that address.
	MarkEmailVerified(ctx context.Context, id uuid.UUID, email string) (bool, error)
	// AttachVerifiedEmail reports whether the account had no address. ErrEmailTaken if another uses it.
	AttachVerifiedEmail(ctx context.Context, id uuid.UUID, email string) (bool, error)
	ClearPhone(context.Context, uuid.UUID) error
	// Discard deletes an account that is still pending.
	Discard(context.Context, uuid.UUID) (bool, error)
	TouchActive(context.Context, uuid.UUID) error
	Profile(context.Context, uuid.UUID) (Profile, error)
	UpdateProfile(context.Context, uuid.UUID, Profile) error
	SetLanguage(ctx context.Context, id uuid.UUID, language string) error
	// LockPicture returns the picture, holding it until the transaction ends.
	LockPicture(context.Context, uuid.UUID) (*uuid.UUID, error)
	SetPicture(ctx context.Context, id uuid.UUID, file *uuid.UUID) error
	ChangeEmail(ctx context.Context, id uuid.UUID, email string) (bool, error)
	SetPhone(ctx context.Context, id uuid.UUID, phone string) (bool, error)
	Deactivate(context.Context, uuid.UUID) (bool, error)
	Erase(context.Context, uuid.UUID) (bool, error)
	// These report whether the account stood where the change starts from.
	SetInvitedEmail(ctx context.Context, id uuid.UUID, email string) (bool, error)
	AcceptInvited(context.Context, uuid.UUID) (bool, error)
	SetDisplayName(ctx context.Context, id uuid.UUID, name string) error
	SetStatus(ctx context.Context, id uuid.UUID, to Status, from []Status) (bool, error)
	SoftDelete(context.Context, uuid.UUID) (bool, error)
}

// Auditor records changes.
type Auditor interface {
	Record(context.Context, audit.Entry) error
}

// Service holds the rules for accounts.
type Service struct {
	tx         database.Transactor
	repository Repository
	auditor    Auditor
	pictures   Pictures
	languages  Languages
}

// NewService returns a Service.
func NewService(tx database.Transactor, repository Repository, auditor Auditor, pictures Pictures, languages Languages) *Service {
	return &Service{tx: tx, repository: repository, auditor: auditor, pictures: pictures, languages: languages}
}

// NormalizeEmail trims an address and checks its form. Case is kept as typed; uniqueness ignores it.
func NormalizeEmail(value string) (string, error) {
	email := strings.TrimSpace(value)
	parsed, err := mail.ParseAddress(email)
	// ParseAddress also accepts "Name <a@b>"; only the bare address will do.
	if err != nil || parsed.Address != email || len(email) > 254 || !strings.Contains(email[strings.LastIndex(email, "@")+1:], ".") {
		return "", ErrInvalidEmail
	}
	return email, nil
}

// build checks an account's details.
func build(input NewAccount) (Account, Profile, error) {
	account := Account{
		Status:    input.Status,
		FirstName: strings.TrimSpace(input.FirstName),
		LastName:  strings.TrimSpace(input.LastName),
	}
	if input.Email != "" {
		email, err := NormalizeEmail(input.Email)
		if err != nil {
			return Account{}, Profile{}, err
		}
		account.Email = &email
		if input.EmailVerified {
			now := time.Now()
			account.EmailVerifiedAt = &now
		}
	}
	account.Phone = optional(input.Phone)
	account.DisplayName = strings.TrimSpace(input.DisplayName)
	if account.DisplayName == "" {
		// Two long names make a longer one than lists have room for.
		full := []rune(strings.TrimSpace(account.FirstName + " " + account.LastName))
		account.DisplayName = strings.TrimSpace(string(full[:min(len(full), 80)]))
	}
	if n := utf8.RuneCountInString(account.DisplayName); n == 0 || n > 80 {
		return Account{}, Profile{}, ErrInvalidName
	}
	account.Designation = optional(input.Designation)
	return account, Profile{
		Company: optional(input.Company), Country: optional(strings.ToUpper(input.Country)), Timezone: input.Timezone, Language: input.Language,
	}, nil
}

func optional(s string) *string {
	if s = strings.TrimSpace(s); s == "" {
		return nil
	}
	return &s
}

// Create makes an account. It checks no permission: callers decide who may.
func (s *Service) Create(ctx context.Context, input NewAccount) (Account, error) {
	switch input.Status {
	case Pending, Invited, Active:
	default:
		return Account{}, fmt.Errorf("an account cannot start as %q", input.Status)
	}
	account, profile, err := build(input)
	if err != nil {
		return Account{}, err
	}
	id, err := uuid.NewV7()
	if err != nil {
		return Account{}, fmt.Errorf("user id: %w", err)
	}
	account.ID = id

	err = s.tx.InTx(ctx, func(ctx context.Context) error {
		created, err := s.repository.Insert(ctx, account, profile)
		if err != nil {
			return err
		}
		account.CreatedAt = created
		return s.record(ctx, "user.created", account.ID)
	})
	if err != nil {
		return Account{}, err
	}
	return account, nil
}

func (s *Service) record(ctx context.Context, action string, id uuid.UUID) error {
	return s.auditor.Record(ctx, audit.Entry{Category: audit.Account, Action: action, TargetType: "user", TargetID: &id})
}

// ReplaceDetails gives a pending account the names of a newer registration.
func (s *Service) ReplaceDetails(ctx context.Context, id uuid.UUID, input NewAccount) error {
	account, profile, err := build(input)
	if err != nil {
		return err
	}
	account.ID = id
	return s.repository.UpdateNames(ctx, account, profile)
}

// Activate lets a pending account be used. ErrNotFound if it was not pending.
func (s *Service) Activate(ctx context.Context, id uuid.UUID) error {
	return s.tx.InTx(ctx, func(ctx context.Context) error {
		was, err := s.repository.ActivatePending(ctx, id)
		if err != nil {
			return err
		}
		if !was {
			return ErrNotFound
		}
		return s.record(ctx, "user.activated", id)
	})
}

// MarkEmailVerified notes that the account's address is the person's. ErrNotFound if the account uses another.
func (s *Service) MarkEmailVerified(ctx context.Context, id uuid.UUID, email string) error {
	return s.tx.InTx(ctx, func(ctx context.Context) error {
		found, err := s.repository.MarkEmailVerified(ctx, id, email)
		if err != nil {
			return err
		}
		if !found {
			return ErrNotFound
		}
		return s.record(ctx, "user.email_verified", id)
	})
}

// AttachVerifiedEmail gives an account without an address one shown to be the person's. ErrNotFound if it has one.
func (s *Service) AttachVerifiedEmail(ctx context.Context, id uuid.UUID, email string) error {
	return s.tx.InTx(ctx, func(ctx context.Context) error {
		attached, err := s.repository.AttachVerifiedEmail(ctx, id, email)
		if err != nil {
			return err
		}
		if !attached {
			return ErrNotFound
		}
		return s.record(ctx, "user.email_added", id)
	})
}

// DiscardPending deletes a registration that was never confirmed, freeing its address.
func (s *Service) DiscardPending(ctx context.Context, id uuid.UUID) error {
	return s.tx.InTx(ctx, func(ctx context.Context) error {
		discarded, err := s.repository.Discard(ctx, id)
		if err != nil || !discarded {
			return err
		}
		return s.record(ctx, "user.registration_discarded", id)
	})
}

// Get returns an account that exists.
func (s *Service) Get(ctx context.Context, id uuid.UUID) (Account, error) {
	return s.repository.Get(ctx, id)
}

// FindByEmail returns the account using an address, ignoring case.
func (s *Service) FindByEmail(ctx context.Context, email string) (Account, error) {
	return s.repository.FindByEmail(ctx, strings.TrimSpace(email))
}

// FindByPhone returns the account using a number in international form.
func (s *Service) FindByPhone(ctx context.Context, phone string) (Account, error) {
	return s.repository.FindByPhone(ctx, phone)
}

// TouchActive notes that the account is being used.
func (s *Service) TouchActive(ctx context.Context, id uuid.UUID) error {
	return s.repository.TouchActive(ctx, id)
}
