package admin

// Telling people that what their role may do was changed. A shared role may be held by very many, so the change only
// notes that they are to be told; the worker then tells them a page at a time.

import (
	"context"

	"github.com/google/uuid"

	"starterkit/internal/modules/notifications"
	"starterkit/internal/modules/rbac"
	"starterkit/internal/platform/database"
)

// holdersAtATime is how many people one transaction tells.
const holdersAtATime = 200

// Announcements are the roles still to be announced.
type Announcements interface {
	// ClaimAnnouncement holds the oldest until the transaction ends; false if none waits.
	ClaimAnnouncement(context.Context) (rbac.Announcement, bool, error)
	RoleHolders(context.Context, rbac.Announcement, int) ([]rbac.Holder, error)
	Told(ctx context.Context, roleID, after uuid.UUID) error
	Announced(context.Context, uuid.UUID) error
}

// RoleNews sends what waits to be announced.
type RoleNews struct {
	TX            database.Transactor
	Announcements Announcements
	Notices       Notices
}

// Send tells everyone still to be told. What it does not finish waits for the next call.
func (n RoleNews) Send(ctx context.Context) error {
	for {
		more, err := n.page(ctx)
		if err != nil || !more {
			return err
		}
	}
}

// page tells the next holders of one role. It reports false when nothing waits.
func (n RoleNews) page(ctx context.Context) (bool, error) {
	more := false
	err := n.TX.InTx(ctx, func(ctx context.Context) error {
		role, found, err := n.Announcements.ClaimAnnouncement(ctx)
		more = found
		if err != nil || !found {
			return err
		}
		holders, err := n.Announcements.RoleHolders(ctx, role, holdersAtATime)
		if err != nil {
			return err
		}
		for _, holder := range holders {
			if role.Editor != nil && *role.Editor == holder.UserID {
				continue
			}
			notice := notifications.Notice{
				Event: notifications.PlatformPermissionsChanged, UserID: holder.UserID, Path: "/profile?tab=access",
				Data: map[string]string{"Role": role.Name},
			}
			if holder.TeamID != nil {
				notice.Event, notice.TeamID = notifications.TeamPermissionsChanged, holder.TeamID
				notice.Path, notice.Data["Team"] = "/teams/"+holder.TeamID.String(), holder.TeamName
			}
			if err := n.Notices.Notify(ctx, notice); err != nil {
				return err
			}
		}
		if len(holders) < holdersAtATime {
			return n.Announcements.Announced(ctx, role.RoleID)
		}
		return n.Announcements.Told(ctx, role.RoleID, holders[len(holders)-1].Cursor)
	})
	return more, err
}
