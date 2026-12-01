package security

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"

	"starterkit/internal/modules/audit"
	"starterkit/internal/shared/requestmeta"
)

// Attempt is a recorded try at signing in to an account.
type Attempt struct {
	ID      uuid.UUID
	Method  Method
	Success bool
	Reason  string
	IP      string
	Device  Device
	At      time.Time
}

// ErrNoSession means the person has no such running session.
var ErrNoSession = errors.New("no such session")

// Sessions lists where an account is signed in now, the most recently used first. A session left idle too long is not
// listed: it cannot be used again.
func (s *Service) Sessions(ctx context.Context, userID uuid.UUID) ([]Session, error) {
	running, err := s.Repository.RunningSessions(ctx, userID)
	if err != nil {
		return nil, err
	}
	out := make([]Session, 0, len(running))
	for _, session := range running {
		idle, err := s.idleTimeout(ctx, session)
		if err != nil {
			return nil, err
		}
		if idle == 0 || time.Since(session.LastActiveAt) <= idle+touchEvery {
			out = append(out, session)
		}
	}
	return out, nil
}

// Get returns a session; ErrSessionEnded if there is none.
func (s *Service) Get(ctx context.Context, sessionID uuid.UUID) (Session, error) {
	return s.Repository.GetSession(ctx, sessionID)
}

// SetActiveTeam remembers which team a session is looking at. It is a convenience for screens and gives no access:
// the caller checks that the person belongs to the team.
func (s *Service) SetActiveTeam(ctx context.Context, sessionID, teamID uuid.UUID) error {
	return s.Repository.SetActiveTeam(ctx, sessionID, teamID)
}

// RevokeOwn ends one of a person's sessions. ErrNoSession if it is not theirs or is over.
func (s *Service) RevokeOwn(ctx context.Context, userID, sessionID uuid.UUID) error {
	return s.TX.InTx(ctx, func(ctx context.Context) error {
		session, err := s.Repository.GetSession(ctx, sessionID)
		if errors.Is(err, ErrSessionEnded) || (err == nil && (session.UserID != userID || session.RevokedAt != nil)) {
			return ErrNoSession
		}
		if err != nil {
			return err
		}
		if err := s.revoke(ctx, sessionID, ReasonRevoked); err != nil {
			return err
		}
		return s.Auditor.Record(ctx, audit.Entry{Category: audit.Security, Action: "session.revoked", TargetType: "session", TargetID: &sessionID})
	})
}

// EndOthers ends every session of a user but one.
func (s *Service) EndOthers(ctx context.Context, userID, keep uuid.UUID, reason string) error {
	return s.TX.InTx(ctx, func(ctx context.Context) error {
		ended, err := s.Repository.RevokeOtherSessions(ctx, userID, keep, reason)
		if err != nil {
			return err
		}
		for _, id := range ended {
			if err := s.Revocations.Mark(ctx, id, AccessLifetime+time.Minute); err != nil {
				return err
			}
		}
		return nil
	})
}

// Logins returns a page of the attempts to sign in to an account.
func (s *Service) Logins(ctx context.Context, userID uuid.UUID, success *bool, ascending bool, limit, offset int) ([]Attempt, int, error) {
	return s.Repository.Logins(ctx, userID, success, ascending, limit, offset)
}

// rememberedSignIns is how far back a device is looked for.
const rememberedSignIns = 200

// Unfamiliar describes the device a request comes from if the account has signed in before and never with it. A device
// is known by its browser and system, which stay as browsers update themselves.
func (s *Service) Unfamiliar(ctx context.Context, userID uuid.UUID) (string, bool, error) {
	agents, err := s.Repository.SuccessfulAgents(ctx, userID, rememberedSignIns)
	if err != nil || len(agents) == 0 {
		return "", false, err
	}
	now := Describe(requestmeta.From(ctx).UserAgent)
	for _, agent := range agents {
		if then := Describe(agent); then.Browser == now.Browser && then.OS == now.OS {
			return "", false, nil
		}
	}
	return now.Label(), true, nil
}

// Erase ends and forgets everything about a user's sessions and sign-ins.
func (s *Service) Erase(ctx context.Context, userID uuid.UUID) error {
	return s.TX.InTx(ctx, func(ctx context.Context) error {
		if err := s.EndAll(ctx, userID, ReasonAccount); err != nil {
			return err
		}
		return s.Repository.Erase(ctx, userID)
	})
}
