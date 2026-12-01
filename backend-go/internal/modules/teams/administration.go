package teams

// What the platform's administrators may do to any team. Nothing here asks about membership or permission: the admin
// module has asked the platform's, before calling. Each change holds the team, as a member's change does.

import (
	"context"
	"errors"

	"github.com/google/uuid"

	"starterkit/internal/modules/notifications"
	"starterkit/internal/modules/rbac"
	"starterkit/internal/modules/users"
	"starterkit/internal/platform/httpx"
	"starterkit/internal/shared/principal"
)

func (s *Service) administer(ctx context.Context, teamID uuid.UUID, work func(context.Context, Team) error) error {
	return s.o.TX.InTx(ctx, func(ctx context.Context) error {
		team, err := s.o.Repository.Lock(ctx, teamID)
		if errors.Is(err, ErrNotFound) {
			return httpx.NotFound()
		}
		if err != nil {
			return err
		}
		return work(ctx, team)
	})
}

// tellOwner tells a team's owner what an administrator did, unless the owner did it.
func (s *Service) tellOwner(ctx context.Context, team Team, ownerID uuid.UUID, change string) error {
	if who, ok := principal.From(ctx); ok && who.UserID == ownerID {
		return nil
	}
	return s.tell(ctx, ownerID, notifications.TeamAdministered, team, "/settings/teams", map[string]string{"Change": change})
}

// AdminSetArchived puts any team away, or brings it back.
func (s *Service) AdminSetArchived(ctx context.Context, teamID uuid.UUID, archived bool) error {
	return s.administer(ctx, teamID, func(ctx context.Context, team Team) error {
		if team.IsPersonal {
			return personal("archived")
		}
		if archived == (team.ArchivedAt != nil) {
			return nil
		}
		if err := s.o.Repository.SetArchived(ctx, teamID, archived); err != nil {
			return err
		}
		action, change := "team.restored", "was restored"
		if archived {
			action, change = "team.archived", "was archived: it can be looked at, and nothing in it changed"
			if err := s.o.Billing.TeamEnded(ctx, teamID); err != nil {
				return err
			}
		}
		if err := s.record(ctx, action, teamID, "team", teamID, map[string]any{"byAdministrator": true}); err != nil {
			return err
		}
		return s.tellOwner(ctx, team, team.OwnerID, change)
	})
}

// AdminDelete removes any team but a personal one.
func (s *Service) AdminDelete(ctx context.Context, teamID uuid.UUID) error {
	return s.administer(ctx, teamID, func(ctx context.Context, team Team) error {
		if team.IsPersonal {
			return personal("deleted")
		}
		if err := s.tellOwner(ctx, team, team.OwnerID, "was deleted"); err != nil {
			return err
		}
		return s.discard(ctx, team)
	})
}

// AdminTransfer makes another active member the owner of a team, for one whose owner cannot do it.
func (s *Service) AdminTransfer(ctx context.Context, teamID, memberID uuid.UUID) error {
	return s.administer(ctx, teamID, func(ctx context.Context, team Team) error {
		if team.IsPersonal {
			return personal("handed on")
		}
		refuse := httpx.InvalidField("memberId", "Choose an active member other than the owner.")
		target, err := s.o.Repository.Member(ctx, teamID, memberID)
		if errors.Is(err, ErrNotFound) {
			return refuse
		}
		if err != nil {
			return err
		}
		if target.UserID == team.OwnerID || target.Status != MemberActive {
			return refuse
		}
		account, err := s.o.Accounts.Get(ctx, target.UserID)
		if err != nil {
			return err
		}
		if account.Status != activeAccount {
			return refuse
		}
		previous := team.OwnerID
		if err := s.handOver(ctx, team, previous, target); err != nil {
			return err
		}
		return s.tellOwner(ctx, team, previous, "was handed to "+account.DisplayName)
	})
}

// AdminAddMember puts someone with an account into a team, without asking them or the team. The member and the owner
// are told.
func (s *Service) AdminAddMember(ctx context.Context, teamID uuid.UUID, email string, roleID uuid.UUID) error {
	email, err := normalizeEmail(email)
	if err != nil {
		return httpx.InvalidField("email", "Enter a valid email address.")
	}
	who, ok := principal.From(ctx)
	if !ok {
		return httpx.Unauthorized()
	}
	return s.administer(ctx, teamID, func(ctx context.Context, team Team) error {
		if team.IsPersonal {
			return personalHasNoMembers()
		}
		if team.ArchivedAt != nil {
			return httpx.Conflict("This team is archived. Restore it first.")
		}
		role, err := s.o.Roles.FindTeamRole(ctx, teamID, roleID)
		switch {
		case errors.Is(err, rbac.ErrRoleNotFound):
			return httpx.InvalidField("roleId", "Choose a role of this team.")
		case err != nil:
			return err
		case role.IsLocked:
			return httpx.InvalidField("roleId", "This role passes only with ownership.")
		}
		account, err := s.o.Accounts.FindByEmail(ctx, email)
		switch {
		case errors.Is(err, users.ErrNotFound) || (err == nil && account.Status != activeAccount):
			return httpx.InvalidField("email", "No active account has this address.")
		case err != nil:
			return err
		case account.ID == who.UserID:
			return httpx.InvalidField("email", "You cannot add yourself. Ask someone in the team to invite you.")
		}
		if member, err := s.o.Repository.MemberOfUser(ctx, teamID, account.ID); errors.Is(err, ErrNotFound) || (err == nil && member.Status == MemberRemoved) {
			if err := s.seat(ctx, teamID, email, true); err != nil {
				return err
			}
		} else if err != nil {
			return err
		}
		if _, err := s.admit(ctx, teamID, account.ID, role.ID, &who.UserID); errors.Is(err, ErrAlreadyMember) {
			return httpx.InvalidField("email", "This person is already in the team.")
		} else if err != nil {
			return err
		}
		if pending, err := s.o.Repository.PendingInvitation(ctx, teamID, email); err == nil {
			if _, err := s.o.Repository.Answer(ctx, pending.ID, InvitationCancelled); err != nil {
				return err
			}
		} else if !errors.Is(err, ErrNotFound) {
			return err
		}
		if err := s.record(ctx, "team.member_added", teamID, "user", account.ID, map[string]any{"roleId": role.ID, "byAdministrator": true}); err != nil {
			return err
		}
		if err := s.tell(ctx, account.ID, notifications.TeamAdded, team, "/teams/"+teamID.String(), map[string]string{"Role": role.Name}); err != nil {
			return err
		}
		return s.tellOwner(ctx, team, team.OwnerID, "had "+account.DisplayName+" added to it")
	})
}

// AdminRemoveMember takes someone out of a team. Its owner stays until ownership is handed on.
func (s *Service) AdminRemoveMember(ctx context.Context, teamID, memberID uuid.UUID) error {
	who, ok := principal.From(ctx)
	if !ok {
		return httpx.Unauthorized()
	}
	return s.administer(ctx, teamID, func(ctx context.Context, team Team) error {
		member, err := s.member(ctx, teamID, memberID)
		if err != nil {
			return err
		}
		switch {
		case member.UserID == team.OwnerID:
			return httpx.Conflict("The owner stays until the team is handed to someone else.")
		case member.UserID == who.UserID:
			return httpx.Conflict("You cannot change your own membership. To go, leave the team.")
		case member.Status == MemberRemoved:
			return httpx.Conflict("This person is no longer in the team.")
		}
		account, err := s.o.Accounts.Get(ctx, member.UserID)
		if err != nil {
			return err
		}
		if err := s.end(ctx, teamID, member, MemberRemoved); err != nil {
			return err
		}
		if err := s.record(ctx, "team.member_removed", teamID, "user", member.UserID, map[string]any{"byAdministrator": true}); err != nil {
			return err
		}
		if err := s.tell(ctx, member.UserID, notifications.TeamRemoved, team, "/settings/teams", nil); err != nil {
			return err
		}
		return s.tellOwner(ctx, team, team.OwnerID, "had "+account.DisplayName+" removed from it")
	})
}
