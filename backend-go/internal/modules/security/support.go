package security

// A support view: someone allowed to sees the application as another person does, for a short while, without being
// able to change anything. It is a session of the account looked at which names who is looking. It stands only while
// the sign-in it was started from does and while the one looking may still do so.

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"

	"starterkit/internal/modules/audit"
	"starterkit/internal/shared/principal"
	"starterkit/internal/shared/requestmeta"
)

// Support is how a support view's session is marked.
const Support Method = "support"

// SupportLifetime ends a support view.
const SupportLifetime = 30 * time.Minute

// Why a support view ended.
const ReasonSupportEnded = "support_ended"

// Supporters says whether a person may still look at another's account.
type Supporters interface {
	MayView(ctx context.Context, viewerID, userID uuid.UUID) (bool, error)
}

// StartSupport opens a view of an account for the caller. It checks nothing about either: the caller of this has.
func (s *Service) StartSupport(ctx context.Context, userID uuid.UUID) (Tokens, error) {
	who, ok := principal.From(ctx)
	if !ok || who.Impersonator != nil {
		return Tokens{}, ErrSessionEnded
	}
	meta := requestmeta.From(ctx)
	id, err := uuid.NewV7()
	if err != nil {
		return Tokens{}, fmt.Errorf("session id: %w", err)
	}
	session := Session{
		ID: id, UserID: userID, Method: Support, Device: Describe(meta.UserAgent), ExpiresAt: time.Now().Add(SupportLifetime),
		ImpersonatorID: &who.UserID, ImpersonatorSessionID: &who.SessionID,
	}
	var tokens Tokens
	err = s.TX.InTx(ctx, func(ctx context.Context) error {
		if err := s.Repository.InsertSession(ctx, session); err != nil {
			return err
		}
		access, err := s.Signer.SignSupport(userID, id, session.ExpiresAt)
		if err != nil {
			return err
		}
		tokens = Tokens{SessionID: id, Access: access, AccessExpires: session.ExpiresAt}
		return nil
	})
	if err != nil {
		return Tokens{}, fmt.Errorf("start support view: %w", err)
	}
	return tokens, nil
}

// supporting says who a support token belongs to. Everything is read afresh each time: such a view is rare, and must
// stop the moment any reason for it does.
func (s *Service) supporting(ctx context.Context, userID, sessionID uuid.UUID) (principal.Principal, error) {
	none := principal.Principal{}
	session, err := s.Repository.GetSession(ctx, sessionID)
	if errors.Is(err, ErrSessionEnded) {
		return none, principal.ErrNotSignedIn
	}
	if err != nil {
		return none, err
	}
	if session.RevokedAt != nil || !time.Now().Before(session.ExpiresAt) || session.ImpersonatorID == nil || session.UserID != userID {
		return none, principal.ErrNotSignedIn
	}
	from := *session.ImpersonatorSessionID
	running, err := s.Running(ctx, from)
	if err != nil {
		return none, err
	}
	if !running {
		return none, principal.ErrNotSignedIn
	}
	may, err := s.Supporters.MayView(ctx, *session.ImpersonatorID, userID)
	if err != nil {
		return none, err
	}
	if !may {
		return none, principal.ErrNotSignedIn
	}
	// The one looking is at work, and the person looked at is not: only the former's activity is noted.
	s.note(ctx, *session.ImpersonatorID, from)
	return principal.Principal{
		UserID: userID, SessionID: sessionID,
		Impersonator: &principal.Impersonator{UserID: *session.ImpersonatorID, SessionID: from, Until: session.ExpiresAt},
	}, nil
}

// Viewed is a support view that was ended.
type Viewed struct{ ViewerID, UserID uuid.UUID }

// EndSupport ends the view a support token belongs to, and says whose it was. A token that holds nothing ends nothing.
func (s *Service) EndSupport(ctx context.Context, access string) (*Viewed, error) {
	_, sessionID, _, err := s.Signer.Read(access)
	if err != nil {
		return nil, nil
	}
	var ended *Viewed
	err = s.TX.InTx(ctx, func(ctx context.Context) error {
		session, err := s.Repository.GetSession(ctx, sessionID)
		if errors.Is(err, ErrSessionEnded) {
			return nil
		}
		if err != nil || session.ImpersonatorID == nil {
			return err
		}
		running, err := s.Repository.RevokeSession(ctx, sessionID, ReasonSupportEnded)
		if err != nil || !running {
			return err
		}
		ended = &Viewed{ViewerID: *session.ImpersonatorID, UserID: session.UserID}
		// Recorded as the one who was looking, whoever the request seems to come from.
		return s.Auditor.Record(principal.With(ctx, principal.Principal{UserID: ended.ViewerID}), audit.Entry{
			Category: audit.Admin, Action: "support.ended", TargetType: "user", TargetID: &ended.UserID,
		})
	})
	return ended, err
}
