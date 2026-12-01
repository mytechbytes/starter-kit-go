package users

// What an administrator may do to an account. Nothing here asks who is acting: the admin module does, before calling.

import (
	"context"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"
)

// Edit is the part of a profile an administrator may change. The whole of it is sent.
type Edit struct {
	FirstName, LastName, DisplayName string
	Designation, Company             string
}

// check trims the changes and says what is wrong with them.
func (e *Edit) check() InvalidProfile {
	problems := InvalidProfile{}
	for _, field := range []struct {
		name  string
		value *string
	}{
		{"firstName", &e.FirstName}, {"lastName", &e.LastName}, {"name", &e.DisplayName}, {"jobTitle", &e.Designation},
		{"company", &e.Company},
	} {
		*field.value = strings.TrimSpace(*field.value)
		if utf8.RuneCountInString(*field.value) > 80 {
			problems[field.name] = fmt.Sprintf("Use at most %d characters.", 80)
		}
	}
	if e.DisplayName == "" {
		problems["name"] = "Enter a display name."
	}
	return problems
}

// Edit changes an account's names, job title and company. InvalidProfile if something is wrong.
func (s *Service) Edit(ctx context.Context, id uuid.UUID, edit Edit) error {
	if problems := edit.check(); len(problems) > 0 {
		return problems
	}
	return s.tx.InTx(ctx, func(ctx context.Context) error {
		profile, err := s.repository.Profile(ctx, id)
		if err != nil {
			return err
		}
		account := Account{ID: id, FirstName: edit.FirstName, LastName: edit.LastName, DisplayName: edit.DisplayName, Designation: optional(edit.Designation)}
		if err := s.repository.UpdateNames(ctx, account, Profile{Company: optional(edit.Company), Country: profile.Country}); err != nil {
			return err
		}
		return s.record(ctx, "user.edited", id)
	})
}

// SetInvitedEmail corrects the address of someone who has not yet taken up their account. ErrEmailTaken, or
// ErrNotFound if the account is not waiting.
func (s *Service) SetInvitedEmail(ctx context.Context, id uuid.UUID, email string) error {
	email, err := NormalizeEmail(email)
	if err != nil {
		return err
	}
	return s.changed(ctx, id, "user.email_changed", func(ctx context.Context) (bool, error) {
		return s.repository.SetInvitedEmail(ctx, id, email)
	})
}

// AcceptInvitation makes an invited account one in use, under the name its person gave: following the link has shown
// the address is theirs. ErrNotFound if it was not waiting.
func (s *Service) AcceptInvitation(ctx context.Context, id uuid.UUID, name string) error {
	name = strings.TrimSpace(name)
	if n := utf8.RuneCountInString(name); n == 0 || n > 80 {
		return ErrInvalidName
	}
	return s.changed(ctx, id, "user.invitation_accepted", func(ctx context.Context) (bool, error) {
		accepted, err := s.repository.AcceptInvited(ctx, id)
		if err != nil || !accepted {
			return false, err
		}
		return true, s.repository.SetDisplayName(ctx, id, name)
	})
}

// statusActions names what is recorded for each change of standing.
var statusActions = map[Status]string{Active: "user.activated", Suspended: "user.suspended", Deactivated: "user.deactivated"}

// SetStatus moves an account to a standing from one of those given. ErrNotFound if it stands elsewhere.
func (s *Service) SetStatus(ctx context.Context, id uuid.UUID, to Status, from ...Status) error {
	action, ok := statusActions[to]
	if !ok {
		return fmt.Errorf("an account cannot be moved to %q", to)
	}
	return s.changed(ctx, id, action, func(ctx context.Context) (bool, error) {
		return s.repository.SetStatus(ctx, id, to, from)
	})
}

// SoftDelete deletes an account, keeping what it holds: nobody can use it or find it, and its address and number
// become free.
func (s *Service) SoftDelete(ctx context.Context, id uuid.UUID) error {
	return s.changed(ctx, id, "user.deleted", func(ctx context.Context) (bool, error) {
		return s.repository.SoftDelete(ctx, id)
	})
}

// LockDeleted returns an account deleted and not yet erased, held until the transaction ends. ErrNotFound.
func (s *Service) LockDeleted(ctx context.Context, id uuid.UUID) (Account, error) {
	return s.repository.LockDeleted(ctx, id)
}

// Restore brings a deleted account back with a standing. ErrEmailTaken, ErrPhoneTaken or ErrNotFound.
func (s *Service) Restore(ctx context.Context, id uuid.UUID, status Status) error {
	return s.changed(ctx, id, "user.restored", func(ctx context.Context) (bool, error) {
		return s.repository.Restore(ctx, id, status)
	})
}
