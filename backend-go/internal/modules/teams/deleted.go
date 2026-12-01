package teams

// Bringing back a team that was deleted. Deleting keeps the team, its members and their roles; what it ended, ends:
// its invitations, its plan and its logo.

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"

	"github.com/google/uuid"

	"starterkit/internal/modules/notifications"
	"starterkit/internal/modules/users"
	"starterkit/internal/platform/httpx"
	"starterkit/internal/shared/principal"
)

// AdminRestore brings a deleted team back. Like the administrator's other changes it asks nothing about membership or
// permission: the admin module has asked the platform's.
func (s *Service) AdminRestore(ctx context.Context, teamID uuid.UUID) error {
	return s.o.TX.InTx(ctx, func(ctx context.Context) error {
		team, err := s.o.Repository.LockDeleted(ctx, teamID)
		if errors.Is(err, ErrNotFound) {
			return httpx.NotFound()
		}
		if err != nil {
			return err
		}
		// One that was a person's own goes with their account, which is given a new one when it comes back.
		if team.IsPersonal {
			return httpx.NotFound()
		}
		owner, err := s.o.Accounts.Get(ctx, team.OwnerID)
		if errors.Is(err, users.ErrNotFound) {
			return httpx.Conflict("The owner's account is deleted. Bring the account back first.")
		}
		if err != nil {
			return err
		}
		// Another team may have taken its address meanwhile.
		taken, err := s.o.Repository.SlugExists(ctx, team.Slug)
		if err != nil {
			return err
		}
		if taken {
			suffix := make([]byte, 4)
			if _, err := rand.Read(suffix); err != nil {
				return err
			}
			if len(team.Slug) > 70 {
				team.Slug = team.Slug[:70]
			}
			team.Slug = Slugify(team.Slug) + "-" + hex.EncodeToString(suffix)
		}
		if err := s.o.Repository.Undelete(ctx, teamID, team.Slug); err != nil {
			return err
		}
		if err := s.rejoinOwner(ctx, team, owner.ID); err != nil {
			return err
		}
		// A role deleted while the team was gone took itself from members here too: they get the usual one.
		roleless, err := s.o.Repository.MembersWithoutRole(ctx, teamID)
		if err != nil {
			return err
		}
		if len(roleless) > 0 {
			role, err := s.DefaultRole(ctx, team)
			if err != nil {
				return err
			}
			for _, member := range roleless {
				if err := s.o.Roles.AssignTeamRole(ctx, teamID, member, role, nil); err != nil {
					return err
				}
			}
		}
		if err := s.record(ctx, "team.recovered", teamID, "team", teamID, map[string]any{"name": team.Name}); err != nil {
			return err
		}
		if who, ok := principal.From(ctx); ok && who.UserID == owner.ID {
			return nil
		}
		return s.tell(ctx, owner.ID, notifications.TeamAdministered, team, "/teams/"+teamID.String(),
			map[string]string{"Change": "was brought back after being deleted"})
	})
}

// rejoinOwner puts the owner back in the team if they were taken out of it, as an account that was deleted is.
func (s *Service) rejoinOwner(ctx context.Context, team Team, ownerID uuid.UUID) error {
	role, err := s.o.Defaults.TeamOwnerRole(ctx)
	if err != nil {
		return err
	}
	member, err := s.o.Repository.MemberOfUser(ctx, team.ID, ownerID)
	if errors.Is(err, ErrNotFound) {
		return s.addMember(ctx, team.ID, ownerID, role, nil)
	}
	if err != nil {
		return err
	}
	switch member.Status {
	case MemberRemoved:
		if err := s.o.Repository.Rejoin(ctx, member.ID, nil); err != nil {
			return err
		}
	case MemberSuspended:
		if err := s.o.Repository.SetMemberStatus(ctx, member.ID, MemberActive); err != nil {
			return err
		}
	}
	return s.o.Roles.AssignTeamRole(ctx, team.ID, member.ID, role, nil)
}
