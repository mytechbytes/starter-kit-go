package admin

// Seeing the application as another person does, to help them.

import (
	"context"
	"errors"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"

	"starterkit/internal/modules/audit"
	"starterkit/internal/modules/notifications"
	"starterkit/internal/modules/rbac"
	"starterkit/internal/modules/security"
	"starterkit/internal/modules/users"
	"starterkit/internal/platform/httpx"
)

// ImpersonateUsers lets its holder view the application as another person.
const ImpersonateUsers rbac.Permission = "platform:users.user.impersonate"

// mayBeViewed says why the caller, holding what held does, may not view an account; "" if they may. Nobody views one
// that could do more than they can, nor one that can view others: that would be a way to borrow it.
func mayBeViewed(viewer uuid.UUID, held rbac.Set, account users.Account, theirs []rbac.Permission) string {
	switch {
	case account.ID == viewer:
		return "This is your own account."
	case !held.Reaches(theirs):
		return "This person can do more than you can, so you cannot view their account."
	case rbac.NewSet(theirs).Has(ImpersonateUsers):
		return "Someone who can view other accounts cannot be viewed."
	case account.Status != users.Active:
		return "Only an active account can be viewed."
	}
	return ""
}

// refusalToView is mayBeViewed for the caller as things stand, reading what it needs.
func (p *People) refusalToView(ctx context.Context, viewer, id uuid.UUID) (string, error) {
	held, err := p.Access.PlatformPermissions(ctx, viewer)
	if err != nil {
		return "", err
	}
	if !rbac.NewSet(held).Has(ImpersonateUsers) {
		return "You may not view other accounts.", nil
	}
	account, err := p.Accounts.Get(ctx, id)
	if errors.Is(err, users.ErrNotFound) {
		return "There is no such account.", nil
	}
	if err != nil {
		return "", err
	}
	theirs, err := p.Access.HeldBy(ctx, id)
	if err != nil {
		return "", err
	}
	return mayBeViewed(viewer, rbac.NewSet(held), account, theirs), nil
}

// MayView implements security.Supporters: it is asked again at every request made while viewing, so that a view ends
// the moment the viewer may no longer hold it.
func (p *People) MayView(ctx context.Context, viewerID, userID uuid.UUID) (bool, error) {
	viewer, err := p.Accounts.Get(ctx, viewerID)
	if errors.Is(err, users.ErrNotFound) || (err == nil && viewer.Status != users.Active) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	refusal, err := p.refusalToView(ctx, viewerID, userID)
	return refusal == "" && err == nil, err
}

// maxReason is how long the reason for a view may be.
const maxReason = 300

// View starts a view of an account. The caller shows again who they are and says why; the person is told, and it is
// recorded.
func (p *People) View(ctx context.Context, id uuid.UUID, reason, currentPassword string) (security.Tokens, error) {
	reason = strings.Join(strings.Fields(reason), " ")
	if n := utf8.RuneCountInString(reason); n < 5 || n > maxReason {
		return security.Tokens{}, httpx.InvalidField("reason", "Say why, in 5 to 300 characters. The person is told.")
	}
	if err := p.Credentials.ConfirmIdentity(ctx, currentPassword); err != nil {
		return security.Tokens{}, err
	}
	var tokens security.Tokens
	err := p.TX.InTx(ctx, func(ctx context.Context) error {
		s, target, err := p.reach(ctx, ImpersonateUsers, id)
		if err != nil {
			return err
		}
		theirs, err := p.Access.HeldBy(ctx, id)
		if err != nil {
			return err
		}
		if refusal := mayBeViewed(s.id, s.held, target.Account, theirs); refusal != "" {
			return refused(refusal)
		}
		viewer, err := p.Accounts.Get(ctx, s.id)
		if err != nil {
			return err
		}
		if tokens, err = p.Sessions.StartSupport(ctx, id); err != nil {
			return err
		}
		if err := p.Auditor.Record(ctx, audit.Entry{
			Category: audit.Admin, Action: "support.started", TargetType: "user", TargetID: &id,
			Metadata: map[string]any{"reason": reason},
		}); err != nil {
			return err
		}
		return p.Notices.Notify(ctx, notifications.Notice{
			Event: notifications.SupportViewed, UserID: id, Path: "/settings/security",
			Data: map[string]string{"Viewer": viewer.DisplayName, "Reason": reason},
		})
	})
	return tokens, err
}
