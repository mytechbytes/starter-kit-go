// Package security owns what happens after someone has proved who they are: sessions, the tokens that hold them, and
// the history of sign-ins. Devices, two-step verification and the screens for them join it in phase 4.
package security

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"

	"starterkit/internal/modules/audit"
	"starterkit/internal/modules/notifications"
	"starterkit/internal/modules/users"
	"starterkit/internal/platform/database"
	"starterkit/internal/platform/secrets"
	"starterkit/internal/shared/principal"
	"starterkit/internal/shared/requestmeta"
)

// Method is how someone signed in.
type Method string

const (
	Password  Method = "password"
	OTP       Method = "otp"
	Google    Method = "google"
	Microsoft Method = "microsoft"
	Apple     Method = "apple"
	Passkey   Method = "passkey"
)

// Lifetimes of a sign-in.
const (
	// AccessLifetime is how long an access token is accepted without asking for a new one.
	AccessLifetime = 10 * time.Minute
	// RememberedLifetime is how long "remember me" keeps someone signed in.
	RememberedLifetime = 30 * 24 * time.Hour
	// SessionLifetime ends any other session, however busy.
	SessionLifetime = 24 * time.Hour
	// ReuseGrace is how long after a refresh token was replaced its use is taken for two tabs refreshing together,
	// not for a stolen copy.
	ReuseGrace = 10 * time.Second
	// touchEvery limits how often activity is written down.
	touchEvery = time.Minute
)

// Why a session was ended.
const (
	ReasonSignedOut     = "signed_out"
	ReasonSignedOutAll  = "signed_out_everywhere"
	ReasonPasswordReset = "password_reset"
	ReasonIdle          = "idle"
	ReasonTokenReuse    = "token_reuse"
	ReasonAccount       = "account_unavailable"
	ReasonRevoked       = "revoked"
	ReasonAdministrator = "ended_by_administrator"
	// ReasonCredentials ends the other devices when what an account signs in with changes.
	ReasonCredentials = "credentials_changed"
)

// ErrSessionEnded means the token no longer holds a sign-in. The causes are not told apart to the caller.
var ErrSessionEnded = errors.New("the session has ended")

// Session is one sign-in on one device.
type Session struct {
	ID           uuid.UUID
	UserID       uuid.UUID
	Method       Method
	Remember     bool
	Device       Device
	ActiveTeamID *uuid.UUID
	IP           string
	CreatedAt    time.Time
	LastActiveAt time.Time
	ExpiresAt    time.Time
	RevokedAt    *time.Time
	// SecondFactor says a second step was passed to open it.
	SecondFactor bool
	// ImpersonatorID and ImpersonatorSessionID name who is looking, and from which of their sign-ins, where the session
	// is a view of the account by someone else.
	ImpersonatorID, ImpersonatorSessionID *uuid.UUID
}

// RefreshToken is a stored refresh token, locked together with its session.
type RefreshToken struct {
	ID        uuid.UUID
	UsedAt    *time.Time
	ExpiresAt time.Time
	Session   Session
}

// Tokens are what holds a sign-in, to be put in cookies.
type Tokens struct {
	SessionID     uuid.UUID
	Access        string
	AccessExpires time.Time
	// Refresh is empty when the browser already holds the newest one.
	Refresh        string
	RefreshExpires time.Time
	Remember       bool
}

// Login is one attempt to sign in.
type Login struct {
	UserID     *uuid.UUID
	Identifier string // what was typed: stored only as a keyed hash
	Method     Method
	Success    bool
	Reason     string
}

// Repository stores sessions.
type Repository interface {
	InsertSession(context.Context, Session) error
	InsertRefreshToken(ctx context.Context, id, sessionID uuid.UUID, hash []byte, previous *uuid.UUID, expires time.Time) error
	// LockRefreshToken returns ErrSessionEnded if there is no such token. The row stays locked until the transaction
	// ends.
	LockRefreshToken(ctx context.Context, hash []byte) (RefreshToken, error)
	UseRefreshToken(context.Context, uuid.UUID) error
	// GetSession returns ErrSessionEnded if there is no such session.
	GetSession(context.Context, uuid.UUID) (Session, error)
	TouchSession(context.Context, uuid.UUID) error
	SetActiveTeam(ctx context.Context, sessionID, teamID uuid.UUID) error
	// RevokeSession reports whether the session was running.
	RevokeSession(ctx context.Context, id uuid.UUID, reason string) (bool, error)
	// RevokeSessionsOfUser returns the sessions it ended.
	RevokeSessionsOfUser(ctx context.Context, userID uuid.UUID, reason string) ([]uuid.UUID, error)
	InsertLogin(ctx context.Context, id uuid.UUID, login Login, identifierHash []byte, meta requestmeta.Meta) error
	// SuccessfulAgents returns what the browsers of an account's latest sign-ins said of themselves.
	SuccessfulAgents(ctx context.Context, userID uuid.UUID, limit int) ([]string, error)
	// RunningSessions returns those neither ended nor past their end.
	RunningSessions(context.Context, uuid.UUID) ([]Session, error)
	RevokeOtherSessions(ctx context.Context, userID, keep uuid.UUID, reason string) ([]uuid.UUID, error)
	// Logins returns a page of attempts, all or only those that succeeded or failed, and how many there are.
	Logins(ctx context.Context, userID uuid.UUID, success *bool, ascending bool, limit, offset int) ([]Attempt, int, error)
	// PruneSessions removes sessions past their end before a time, and PruneLogins attempts made before it.
	PruneSessions(ctx context.Context, before time.Time) (int64, error)
	PruneLogins(ctx context.Context, before time.Time) (int64, error)
	// Erase removes a user's sessions and sign-in history.
	Erase(context.Context, uuid.UUID) error
}

// Revocations remembers, quickly, which sessions have ended while their access tokens are still in date.
type Revocations interface {
	Mark(ctx context.Context, sessionID uuid.UUID, keep time.Duration) error
	Revoked(context.Context, uuid.UUID) (bool, error)
	// FirstSight reports true once in each period for a session, to pace the writing of activity.
	FirstSight(ctx context.Context, sessionID uuid.UUID, period time.Duration) (bool, error)
}

// Accounts reads users and notes their activity.
type Accounts interface {
	Get(context.Context, uuid.UUID) (users.Account, error)
	TouchActive(context.Context, uuid.UUID) error
}

// Policy says how long someone may be idle.
type Policy interface {
	SessionTimeout(context.Context) (time.Duration, error)
}

// Auditor records changes.
type Auditor interface {
	Record(context.Context, audit.Entry) error
}

// Alerts tells people about what happens to their sign-ins.
type Alerts interface {
	Notify(context.Context, notifications.Notice) error
}

// Service holds the rules for sessions.
type Service struct {
	TX          database.Transactor
	Repository  Repository
	Revocations Revocations
	Accounts    Accounts
	Policy      Policy
	Auditor     Auditor
	Alerts      Alerts
	Signer      Signer
	// Supporters says who may still look at whose account.
	Supporters Supporters
	// Identifiers hashes what people type to sign in.
	Identifiers secrets.MAC
	Logger      *slog.Logger
}

// Start opens a session for someone whose identity is established. It checks nothing about them: the caller has.
func (s *Service) Start(ctx context.Context, userID uuid.UUID, method Method, remember, secondFactor bool) (Tokens, error) {
	meta := requestmeta.From(ctx)
	lifetime := SessionLifetime
	if remember {
		lifetime = RememberedLifetime
	}
	sessionID, err := uuid.NewV7()
	if err != nil {
		return Tokens{}, fmt.Errorf("session id: %w", err)
	}
	session := Session{
		ID: sessionID, UserID: userID, Method: method, Remember: remember, Device: Describe(meta.UserAgent),
		ExpiresAt: time.Now().Add(lifetime), SecondFactor: secondFactor,
	}
	var tokens Tokens
	err = s.TX.InTx(ctx, func(ctx context.Context) error {
		if err := s.Repository.InsertSession(ctx, session); err != nil {
			return err
		}
		refresh, err := s.newRefreshToken(ctx, session, nil)
		if err != nil {
			return err
		}
		tokens, err = s.tokens(ctx, session, refresh)
		if err != nil {
			return err
		}
		return s.Accounts.TouchActive(ctx, userID)
	})
	if err != nil {
		return Tokens{}, fmt.Errorf("start session: %w", err)
	}
	return tokens, nil
}

func (s *Service) newRefreshToken(ctx context.Context, session Session, previous *uuid.UUID) (string, error) {
	token, err := secrets.NewToken()
	if err != nil {
		return "", err
	}
	id, err := uuid.NewV7()
	if err != nil {
		return "", fmt.Errorf("token id: %w", err)
	}
	return token, s.Repository.InsertRefreshToken(ctx, id, session.ID, secrets.HashToken(token), previous, session.ExpiresAt)
}

// idleTimeout is zero for a remembered session, which may be left unused.
func (s *Service) idleTimeout(ctx context.Context, session Session) (time.Duration, error) {
	if session.Remember {
		return 0, nil
	}
	return s.Policy.SessionTimeout(ctx)
}

func (s *Service) tokens(ctx context.Context, session Session, refresh string) (Tokens, error) {
	lifetime := AccessLifetime
	idle, err := s.idleTimeout(ctx, session)
	if err != nil {
		return Tokens{}, err
	}
	// Someone idle must come back for a new token within the time allowed, where it is refused.
	if idle > 0 && idle < lifetime {
		lifetime = idle
	}
	expires := time.Now().Add(lifetime)
	if session.ExpiresAt.Before(expires) {
		expires = session.ExpiresAt
	}
	access, err := s.Signer.Sign(session.UserID, session.ID, expires)
	if err != nil {
		return Tokens{}, err
	}
	return Tokens{
		SessionID: session.ID, Access: access, AccessExpires: expires, Refresh: refresh,
		RefreshExpires: session.ExpiresAt, Remember: session.Remember,
	}, nil
}

// Refresh exchanges a refresh token for new tokens. Each token works once; using a replaced one again ends the session,
// as one of the two holders must be a thief.
func (s *Service) Refresh(ctx context.Context, token string) (Tokens, error) {
	var tokens Tokens
	// Set where the session must end: the transaction is committed, so that the end is kept.
	refused := false
	err := s.TX.InTx(ctx, func(ctx context.Context) error {
		stored, err := s.Repository.LockRefreshToken(ctx, secrets.HashToken(token))
		if err != nil {
			return err
		}
		session, now := stored.Session, time.Now()
		if session.RevokedAt != nil || !now.Before(stored.ExpiresAt) || !now.Before(session.ExpiresAt) {
			return ErrSessionEnded
		}
		end := func(reason string) error {
			refused = true
			return s.revoke(ctx, session.ID, reason)
		}
		account, err := s.Accounts.Get(ctx, session.UserID)
		if errors.Is(err, users.ErrNotFound) || (err == nil && account.Status != users.Active) {
			return end(ReasonAccount)
		}
		if err != nil {
			return err
		}
		if stored.UsedAt != nil {
			if now.Sub(*stored.UsedAt) <= ReuseGrace {
				// The newer token is already on its way to the browser: give only a new access token.
				tokens, err = s.tokens(ctx, session, "")
				return err
			}
			if err := end(ReasonTokenReuse); err != nil {
				return err
			}
			if err := s.Auditor.Record(principal.With(ctx, principal.Principal{UserID: session.UserID}), audit.Entry{
				Category: audit.Security, Action: "session.reuse_detected", TargetType: "session", TargetID: &session.ID,
			}); err != nil {
				return err
			}
			return s.Alerts.Notify(ctx, notifications.Notice{
				Event: notifications.SessionReused, UserID: session.UserID, Path: "/settings/security",
			})
		}
		idle, err := s.idleTimeout(ctx, session)
		if err != nil {
			return err
		}
		// Activity is written down at most once a minute, so the last note may be that old.
		if idle > 0 && now.Sub(session.LastActiveAt) > idle+touchEvery {
			return end(ReasonIdle)
		}
		if err := s.Repository.UseRefreshToken(ctx, stored.ID); err != nil {
			return err
		}
		refresh, err := s.newRefreshToken(ctx, session, &stored.ID)
		if err != nil {
			return err
		}
		if err := s.Repository.TouchSession(ctx, session.ID); err != nil {
			return err
		}
		tokens, err = s.tokens(ctx, session, refresh)
		return err
	})
	if err != nil {
		return Tokens{}, err
	}
	if refused {
		return Tokens{}, ErrSessionEnded
	}
	return tokens, nil
}

// Identify says who an access token belongs to, if its session still runs.
func (s *Service) Identify(ctx context.Context, access string) (principal.Principal, error) {
	userID, sessionID, support, err := s.Signer.Read(access)
	if err != nil {
		return principal.Principal{}, principal.ErrNotSignedIn
	}
	if support {
		return s.supporting(ctx, userID, sessionID)
	}
	revoked, err := s.Revocations.Revoked(ctx, sessionID)
	if err != nil {
		// The quick answer cannot be had: ask the database. Never assume a session runs.
		s.Logger.WarnContext(ctx, "checking the session in the database", "error", err.Error())
		session, err := s.Repository.GetSession(ctx, sessionID)
		if errors.Is(err, ErrSessionEnded) {
			return principal.Principal{}, principal.ErrNotSignedIn
		}
		if err != nil {
			return principal.Principal{}, err
		}
		revoked = session.RevokedAt != nil || !time.Now().Before(session.ExpiresAt)
	}
	if revoked {
		return principal.Principal{}, principal.ErrNotSignedIn
	}
	s.note(ctx, userID, sessionID)
	return principal.Principal{UserID: userID, SessionID: sessionID}, nil
}

// note writes down that a session is in use. Failing to is not worth refusing the request for.
func (s *Service) note(ctx context.Context, userID, sessionID uuid.UUID) {
	first, err := s.Revocations.FirstSight(ctx, sessionID, touchEvery)
	if err != nil || !first {
		return
	}
	if err := s.Repository.TouchSession(ctx, sessionID); err != nil {
		s.Logger.WarnContext(ctx, "session activity not saved", "error", err.Error())
		return
	}
	if err := s.Accounts.TouchActive(ctx, userID); err != nil {
		s.Logger.WarnContext(ctx, "account activity not saved", "error", err.Error())
	}
}

// revoke ends a session. The quick mark is made first, inside the transaction: ending a session either takes full
// effect or reports that it did not.
func (s *Service) revoke(ctx context.Context, sessionID uuid.UUID, reason string) error {
	if _, err := s.Repository.RevokeSession(ctx, sessionID, reason); err != nil {
		return err
	}
	return s.Revocations.Mark(ctx, sessionID, AccessLifetime+time.Minute)
}

// End ends the session an access or refresh token belongs to; either may be empty or stale. Ending nothing succeeds.
func (s *Service) End(ctx context.Context, access, refresh string) error {
	return s.TX.InTx(ctx, func(ctx context.Context) error {
		if _, sessionID, err := s.Signer.Verify(access); err == nil {
			return s.revoke(ctx, sessionID, ReasonSignedOut)
		}
		if refresh == "" {
			return nil
		}
		stored, err := s.Repository.LockRefreshToken(ctx, secrets.HashToken(refresh))
		if errors.Is(err, ErrSessionEnded) {
			return nil
		}
		if err != nil {
			return err
		}
		return s.revoke(ctx, stored.Session.ID, ReasonSignedOut)
	})
}

// EndAll ends every session of a user.
func (s *Service) EndAll(ctx context.Context, userID uuid.UUID, reason string) error {
	return s.TX.InTx(ctx, func(ctx context.Context) error {
		ended, err := s.Repository.RevokeSessionsOfUser(ctx, userID, reason)
		if err != nil {
			return err
		}
		for _, id := range ended {
			if err := s.Revocations.Mark(ctx, id, AccessLifetime+time.Minute); err != nil {
				return err
			}
		}
		return s.Auditor.Record(ctx, audit.Entry{
			Category: audit.Security, Action: "sessions.ended", TargetType: "user", TargetID: &userID,
			Metadata: map[string]any{"reason": reason, "count": len(ended)},
		})
	})
}

// RecordLogin adds an attempt to the history.
func (s *Service) RecordLogin(ctx context.Context, login Login) error {
	id, err := uuid.NewV7()
	if err != nil {
		return fmt.Errorf("login id: %w", err)
	}
	var hash []byte
	if login.Identifier != "" {
		hash = s.Identifiers.Sum("identifier", login.Identifier)
	}
	return s.Repository.InsertLogin(ctx, id, login, hash, requestmeta.From(ctx))
}

// Running reports whether a session still holds.
func (s *Service) Running(ctx context.Context, sessionID uuid.UUID) (bool, error) {
	session, err := s.Repository.GetSession(ctx, sessionID)
	if errors.Is(err, ErrSessionEnded) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return session.RevokedAt == nil && time.Now().Before(session.ExpiresAt), nil
}
