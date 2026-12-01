// Passkeys: a way to sign in, and a second step. The device holding one makes sure of its user before it answers, so a
// sign-in with a passkey asks for no code besides.

package auth

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"starterkit/internal/modules/features"
	"starterkit/internal/modules/notifications"
	"starterkit/internal/modules/security"
	"starterkit/internal/modules/users"
	"starterkit/internal/platform/httpx"
	"starterkit/internal/platform/passkey"
)

// PasskeyCeremonies asks browsers about passkeys and checks their answers.
type PasskeyCeremonies interface {
	Register(passkey.User) (json.RawMessage, []byte, error)
	Registered(user passkey.User, state, answer []byte) (passkey.Credential, error)
	SignIn() (json.RawMessage, []byte, error)
	SignedIn(state, answer []byte, find func(handle []byte) (passkey.User, error)) ([]byte, passkey.Credential, error)
	Confirm(passkey.User) (json.RawMessage, []byte, error)
	Confirmed(user passkey.User, state, answer []byte) (passkey.Credential, error)
}

const (
	// MaxPasskeys is how many an account may have.
	MaxPasskeys    = 10
	maxPasskeyName = 60
)

// What waits for a browser's answer.
const (
	kindPasskeyNew    = "passkey_new"
	kindPasskeySignIn = "passkey_sign_in"
	kindPasskeyStep   = "passkey_step"
)

// Passkey is one of an account's.
type Passkey struct {
	ID     uuid.UUID
	UserID uuid.UUID
	Name   string
	// CredentialID and Data are the passkey's own; Synced says it is backed up beyond one device.
	CredentialID []byte
	Data         []byte
	Synced       bool
	CreatedAt    time.Time
	LastUsedAt   *time.Time
}

// ErrPasskeyTaken means the passkey is some account's already.
var ErrPasskeyTaken = errors.New("this passkey is in use")

// Ceremony is a question waiting for an answer: what the browser is asked, and the token to answer with.
type Ceremony struct {
	Token   string
	Options json.RawMessage
}

type passkeyAsked struct {
	UserID uuid.UUID
	State  []byte
}

func passkeyRefused() error {
	return httpx.New(http.StatusUnauthorized, httpx.CodeInvalidCredentials, "That passkey could not be checked. Try again, or sign in another way.")
}

func passkeyAskedLongAgo() error {
	return httpx.Expired("This took too long. Try again.")
}

// PasskeysOn reports whether passkeys can be used now: the application's address allows them, and nobody has switched
// them off.
func (s *Service) PasskeysOn(ctx context.Context) (bool, error) {
	if s.o.Passkeys == nil {
		return false, nil
	}
	return s.o.Features.Enabled(ctx, features.PasskeySignIn)
}

func (s *Service) passkeysAllowed(ctx context.Context) error {
	on, err := s.PasskeysOn(ctx)
	if err == nil && !on {
		return features.Off()
	}
	return err
}

// asked keeps a question until it is answered.
func (s *Service) asked(ctx context.Context, kind string, userID uuid.UUID, options json.RawMessage, state []byte) (Ceremony, error) {
	token, err := s.o.Pending.Put(ctx, kind, passkeyAsked{userID, state}, passkey.Lifetime)
	return Ceremony{token, options}, err
}

// answered takes a question back, so that it is answered once.
func (s *Service) answered(ctx context.Context, kind, token string) (passkeyAsked, error) {
	var waiting passkeyAsked
	err := s.o.Pending.Take(ctx, kind, token, &waiting)
	if errors.Is(err, ErrNotFound) {
		return waiting, passkeyAskedLongAgo()
	}
	return waiting, err
}

// passkeyUser is a person as their passkeys know them.
func (s *Service) passkeyUser(ctx context.Context, account users.Account) (passkey.User, []Passkey, error) {
	held, err := s.o.Repository.Passkeys(ctx, account.ID)
	if err != nil {
		return passkey.User{}, nil, err
	}
	// What the device lists the passkey under: whatever the person signs in with.
	name := account.DisplayName
	switch {
	case account.Email != nil:
		name = *account.Email
	case account.Phone != nil:
		name = *account.Phone
	}
	user := passkey.User{Handle: account.ID[:], Name: name, DisplayName: account.DisplayName}
	for _, p := range held {
		user.Credentials = append(user.Credentials, passkey.Credential{ID: p.CredentialID, Data: p.Data, Synced: p.Synced})
	}
	return user, held, nil
}

// Passkeys lists the caller's passkeys.
func (s *Service) Passkeys(ctx context.Context) ([]Passkey, error) {
	account, _, err := s.own(ctx)
	if err != nil {
		return nil, err
	}
	return s.o.Repository.Passkeys(ctx, account.ID)
}

// PasskeysOf lists an account's passkeys, for a copy of the person's data.
func (s *Service) PasskeysOf(ctx context.Context, userID uuid.UUID) ([]Passkey, error) {
	list, err := s.o.Repository.Passkeys(ctx, userID)
	return orEmpty(list), err
}

// BeginPasskey asks the caller's browser to make a passkey. Adding a way in asks who is there.
func (s *Service) BeginPasskey(ctx context.Context, currentPassword string) (Ceremony, error) {
	if err := s.passkeysAllowed(ctx); err != nil {
		return Ceremony{}, err
	}
	account, _, err := s.proven(ctx, currentPassword)
	if err != nil {
		return Ceremony{}, err
	}
	user, held, err := s.passkeyUser(ctx, account)
	if err != nil {
		return Ceremony{}, err
	}
	if len(held) >= MaxPasskeys {
		return Ceremony{}, tooManyPasskeys()
	}
	options, state, err := s.o.Passkeys.Register(user)
	if err != nil {
		return Ceremony{}, err
	}
	return s.asked(ctx, kindPasskeyNew, account.ID, options, state)
}

func tooManyPasskeys() error {
	return httpx.Conflict("You have as many passkeys as an account can. Remove one first.")
}

// AddPasskey keeps the passkey the caller's browser made.
func (s *Service) AddPasskey(ctx context.Context, token, name string, answer []byte) error {
	if err := s.passkeysAllowed(ctx); err != nil {
		return err
	}
	account, _, err := s.own(ctx)
	if err != nil {
		return err
	}
	name = strings.Join(strings.Fields(name), " ")
	if name == "" || len([]rune(name)) > maxPasskeyName {
		return httpx.InvalidField("name", "Enter a name of at most 60 characters.")
	}
	waiting, err := s.answered(ctx, kindPasskeyNew, token)
	if err != nil {
		return err
	}
	// Made for whoever asked, and for nobody who has signed in since.
	if waiting.UserID != account.ID {
		return passkeyAskedLongAgo()
	}
	user, held, err := s.passkeyUser(ctx, account)
	if err != nil {
		return err
	}
	if len(held) >= MaxPasskeys {
		return tooManyPasskeys()
	}
	made, err := s.o.Passkeys.Registered(user, waiting.State, answer)
	if errors.Is(err, passkey.ErrRejected) {
		s.o.Logger.WarnContext(ctx, "a new passkey was refused", "error", err)
		return httpx.BadRequest("That passkey could not be added. Try again.")
	}
	if err != nil {
		return err
	}
	id, err := uuid.NewV7()
	if err != nil {
		return err
	}
	return s.o.TX.InTx(ctx, func(ctx context.Context) error {
		err := s.o.Repository.AddPasskey(ctx, Passkey{
			ID: id, UserID: account.ID, Name: name, CredentialID: made.ID, Data: made.Data, Synced: made.Synced,
		})
		if errors.Is(err, ErrPasskeyTaken) {
			return httpx.Conflict("This passkey is added already.")
		}
		if err != nil {
			return err
		}
		if err := s.auditSecurity(ctx, "passkey.added", account.ID, map[string]any{"passkeyId": id}); err != nil {
			return err
		}
		return s.tell(ctx, account, notifications.PasskeyAdded, map[string]string{"Passkey": name})
	})
}

// RemovePasskey removes one of the caller's passkeys, unless it is the only way in.
func (s *Service) RemovePasskey(ctx context.Context, id uuid.UUID, currentPassword string) error {
	account, _, err := s.proven(ctx, currentPassword)
	if err != nil {
		return err
	}
	held, err := s.o.Repository.Passkeys(ctx, account.ID)
	if err != nil {
		return err
	}
	i := slices.IndexFunc(held, func(p Passkey) bool { return p.ID == id })
	if i < 0 {
		return httpx.NotFound()
	}
	if err := s.keepsAWayIn(ctx, account, withoutPasskey(id)); err != nil {
		return err
	}
	return s.o.TX.InTx(ctx, func(ctx context.Context) error {
		removed, err := s.o.Repository.RemovePasskey(ctx, account.ID, id)
		if err != nil || !removed {
			return err
		}
		if err := s.auditSecurity(ctx, "passkey.removed", account.ID, map[string]any{"passkeyId": id}); err != nil {
			return err
		}
		return s.tell(ctx, account, notifications.PasskeyRemoved, map[string]string{"Passkey": held[i].Name})
	})
}

func withoutPasskey(id uuid.UUID) string { return "passkey:" + id.String() }

// PasskeyQuestion asks whoever is at the sign-in page for a passkey.
func (s *Service) PasskeyQuestion(ctx context.Context) (Ceremony, error) {
	if err := s.passkeysAllowed(ctx); err != nil {
		return Ceremony{}, err
	}
	if err := s.limit(ctx, limitPasskeys, caller(ctx)); err != nil {
		return Ceremony{}, err
	}
	options, state, err := s.o.Passkeys.SignIn()
	if err != nil {
		return Ceremony{}, err
	}
	return s.asked(ctx, kindPasskeySignIn, uuid.Nil, options, state)
}

// PasskeySignIn signs in whoever answered with a passkey.
func (s *Service) PasskeySignIn(ctx context.Context, token string, answer []byte, remember bool, link string) (Result, error) {
	if err := s.passkeysAllowed(ctx); err != nil {
		return Result{}, err
	}
	if err := s.limit(ctx, limitLogin, caller(ctx)); err != nil {
		return Result{}, err
	}
	waiting, err := s.answered(ctx, kindPasskeySignIn, token)
	if err != nil {
		return Result{}, err
	}
	var account users.Account
	_, used, err := s.o.Passkeys.SignedIn(waiting.State, answer, func(handle []byte) (passkey.User, error) {
		id, err := uuid.FromBytes(handle)
		if err != nil {
			return passkey.User{}, passkey.ErrRejected
		}
		account, err = s.o.Accounts.Get(ctx, id)
		if notFound(err) {
			account = users.Account{}
			return passkey.User{}, passkey.ErrRejected
		}
		if err != nil {
			return passkey.User{}, err
		}
		user, _, err := s.passkeyUser(ctx, account)
		return user, err
	})
	if err := s.passkeyAnswered(ctx, account, security.Passkey, used, err); err != nil {
		return Result{}, err
	}
	if err := s.usable(ctx, account, signedInAs(account), security.Passkey); err != nil {
		return Result{}, err
	}
	return s.openSession(ctx, account, signIn{
		UserID: account.ID, Method: security.Passkey, Remember: remember, Identifier: signedInAs(account), Link: link,
	}, true)
}

func signedInAs(account users.Account) string {
	if account.Email != nil {
		return strings.ToLower(*account.Email)
	}
	if account.Phone != nil {
		return *account.Phone
	}
	return account.ID.String()
}

// passkeyAnswered notes how an answer went: a passkey that held is marked used, and one that did not is recorded
// against the account it claimed to be.
func (s *Service) passkeyAnswered(ctx context.Context, account users.Account, method security.Method, used passkey.Credential, answer error) error {
	switch {
	case errors.Is(answer, passkey.ErrCloned):
		if err := s.auditSecurity(as(ctx, account.ID), "passkey.refused_as_copied", account.ID, nil); err != nil {
			return err
		}
		return httpx.New(http.StatusUnauthorized, httpx.CodeInvalidCredentials,
			"This passkey was refused because it may have been copied. Sign in another way, remove it and add it again.")
	case errors.Is(answer, passkey.ErrRejected):
		s.o.Logger.InfoContext(ctx, "a passkey's answer was refused", "error", answer)
		var userID *uuid.UUID
		identifier := "passkey"
		if account.ID != uuid.Nil {
			userID, identifier = &account.ID, signedInAs(account)
		}
		if err := s.failed(ctx, userID, identifier, method, "wrong_passkey"); err != nil {
			return err
		}
		return passkeyRefused()
	case answer != nil:
		return answer
	}
	return s.o.Repository.UsePasskey(ctx, account.ID, used.ID, used.Data, used.Synced)
}

// ChallengeHasPasskey reports whether a sign-in waiting for its second step can take it with a passkey.
func (s *Service) ChallengeHasPasskey(ctx context.Context, token string) (bool, error) {
	var waiting signIn
	if err := s.o.Pending.Get(ctx, kindChallenge, token, &waiting); errors.Is(err, ErrNotFound) {
		return false, spentChallenge()
	} else if err != nil {
		return false, err
	}
	on, err := s.PasskeysOn(ctx)
	if err != nil || !on {
		return false, err
	}
	held, err := s.o.Repository.Passkeys(ctx, waiting.UserID)
	return len(held) > 0, err
}

// challenged reads the sign-in waiting for its second step, and the account it is for.
func (s *Service) challenged(ctx context.Context, token string) (signIn, users.Account, error) {
	var waiting signIn
	if err := s.o.Pending.Get(ctx, kindChallenge, token, &waiting); errors.Is(err, ErrNotFound) {
		return waiting, users.Account{}, spentChallenge()
	} else if err != nil {
		return waiting, users.Account{}, err
	}
	account, err := s.o.Accounts.Get(ctx, waiting.UserID)
	if notFound(err) {
		err = spentChallenge()
	}
	return waiting, account, err
}

// ChallengePasskeyQuestion asks for one of the passkeys of whoever has passed the first step.
func (s *Service) ChallengePasskeyQuestion(ctx context.Context, token string) (Ceremony, error) {
	if err := s.passkeysAllowed(ctx); err != nil {
		return Ceremony{}, err
	}
	if err := s.limit(ctx, limitPasskeys, caller(ctx)); err != nil {
		return Ceremony{}, err
	}
	_, account, err := s.challenged(ctx, token)
	if err != nil {
		return Ceremony{}, err
	}
	user, held, err := s.passkeyUser(ctx, account)
	if err != nil {
		return Ceremony{}, err
	}
	if len(held) == 0 {
		return Ceremony{}, httpx.Conflict("This account has no passkey.")
	}
	options, state, err := s.o.Passkeys.Confirm(user)
	if err != nil {
		return Ceremony{}, err
	}
	return s.asked(ctx, kindPasskeyStep, account.ID, options, state)
}

// CompleteChallengeWithPasskey takes the second step with a passkey.
func (s *Service) CompleteChallengeWithPasskey(ctx context.Context, token, ceremony string, answer []byte) (Result, error) {
	if err := s.passkeysAllowed(ctx); err != nil {
		return Result{}, err
	}
	waiting, account, err := s.challenged(ctx, token)
	if err != nil {
		return Result{}, err
	}
	if err := s.limit(ctx, limitFactorTries, waiting.UserID.String()); err != nil {
		return Result{}, err
	}
	question, err := s.answered(ctx, kindPasskeyStep, ceremony)
	if err != nil {
		return Result{}, err
	}
	if question.UserID != account.ID {
		return Result{}, passkeyAskedLongAgo()
	}
	if err := s.usable(ctx, account, waiting.Identifier, waiting.Method); err != nil {
		return Result{}, err
	}
	user, _, err := s.passkeyUser(ctx, account)
	if err != nil {
		return Result{}, err
	}
	used, err := s.o.Passkeys.Confirmed(user, question.State, answer)
	if err := s.passkeyAnswered(ctx, account, waiting.Method, used, err); err != nil {
		return Result{}, err
	}
	// Taken, so that one first step opens one session.
	if err := s.o.Pending.Take(ctx, kindChallenge, token, &waiting); errors.Is(err, ErrNotFound) {
		return Result{}, spentChallenge()
	} else if err != nil {
		return Result{}, err
	}
	if err := s.o.Limiter.Reset(ctx, limitFactorTries, waiting.UserID.String()); err != nil {
		return Result{}, err
	}
	return s.openSession(ctx, account, waiting, true)
}

// removeOtherWays takes away the ways in that do not rest on the account's address or password: connected providers
// and passkeys. It must run in a transaction.
func (s *Service) removeOtherWays(ctx context.Context, userID uuid.UUID) error {
	if err := s.o.Repository.RemoveIdentities(ctx, userID); err != nil {
		return err
	}
	return s.o.Repository.RemovePasskeys(ctx, userID)
}
