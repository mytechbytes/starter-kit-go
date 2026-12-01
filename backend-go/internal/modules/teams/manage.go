package teams

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"

	"starterkit/internal/modules/files"
	"starterkit/internal/modules/notifications"
	"starterkit/internal/modules/rbac"
	"starterkit/internal/platform/httpx"
	"starterkit/internal/platform/imaging"
	"starterkit/internal/platform/ratelimit"
	"starterkit/internal/shared/principal"
)

type fileKind = files.Kind

const logoSize = 256

var limitCreate = ratelimit.Rule{Name: "team_create", Max: 20, Window: time.Hour}

// Summary is a team as one of its members sees it in a list.
type Summary struct {
	Team
	MemberID uuid.UUID
	RoleID   *uuid.UUID
	RoleName string
	// OwnerName is who the team belongs to, and Members how many are active in it.
	OwnerName string
	Members   int
	JoinedAt  time.Time
}

// SummaryQuery says which of a person's teams, and in what order.
type SummaryQuery struct {
	// TeamID, if set, asks for that team alone.
	TeamID *uuid.UUID
	Search string
	// Status is "", "active" or "archived".
	Status        string
	Sort          string // "name" or "createdAt"
	Descending    bool
	Limit, Offset int
}

// Mine lists the caller's teams.
func (s *Service) Mine(ctx context.Context, query SummaryQuery) ([]Summary, int, error) {
	who, ok := principal.From(ctx)
	if !ok {
		return nil, 0, httpx.Unauthorized()
	}
	return s.o.Repository.Summaries(ctx, who.UserID, query)
}

// Detail is one team with what the caller may do in it.
type Detail struct {
	Summary
	Permissions []rbac.Permission
	// DefaultRoleID is the role a new member is offered.
	DefaultRoleID  uuid.UUID
	InvitationDays int
}

// View returns a team the caller belongs to.
func (s *Service) View(ctx context.Context, teamID uuid.UUID) (Detail, error) {
	who, ok := principal.From(ctx)
	if !ok {
		return Detail{}, httpx.Unauthorized()
	}
	held, err := s.o.Roles.TeamPermissions(ctx, who.UserID, teamID)
	if errors.Is(err, rbac.ErrNotMember) {
		return Detail{}, httpx.NotFound()
	}
	if err != nil {
		return Detail{}, err
	}
	list, _, err := s.o.Repository.Summaries(ctx, who.UserID, SummaryQuery{TeamID: &teamID, Limit: 1})
	if err != nil {
		return Detail{}, err
	}
	if len(list) == 0 {
		return Detail{}, httpx.NotFound()
	}
	role, err := s.DefaultRole(ctx, list[0].Team)
	if err != nil {
		return Detail{}, err
	}
	return Detail{Summary: list[0], Permissions: held, DefaultRoleID: role, InvitationDays: invitationDays(list[0].Team)}, nil
}

// CreateOwn makes a team belonging to the caller. The route has asked whether they may.
func (s *Service) CreateOwn(ctx context.Context, name, description string) (Team, error) {
	who, ok := principal.From(ctx)
	if !ok {
		return Team{}, httpx.Unauthorized()
	}
	if _, _, problems := checkDetails(name, description); len(problems) > 0 {
		return Team{}, httpx.Invalid(problems)
	}
	if err := s.limit(ctx, limitCreate, who.UserID.String()); err != nil {
		return Team{}, err
	}
	return s.Create(ctx, NewTeam{Name: name, Description: description, OwnerID: who.UserID})
}

func (s *Service) limit(ctx context.Context, rule ratelimit.Rule, subject string) error {
	allowed, wait, err := s.o.Limiter.Hit(ctx, rule, subject)
	if err != nil {
		return err
	}
	if !allowed {
		return httpx.TooMany(wait)
	}
	return nil
}

// Changes is a team's form as sent: the whole of it.
type Changes struct {
	Name        string
	Description string
	// DefaultRoleID, if empty, leaves the installation's choice. InvitationDays of 0 likewise.
	DefaultRoleID  *uuid.UUID
	InvitationDays int
}

// Update changes a team's name, description and settings. Its address stays as it was.
func (s *Service) Update(ctx context.Context, teamID uuid.UUID, input Changes) error {
	name, description, problems := checkDetails(input.Name, input.Description)
	if input.InvitationDays != 0 && (input.InvitationDays < 1 || input.InvitationDays > MaxInvitationDays) {
		problems["invitationDays"] = "Choose from 1 to 30 days."
	}
	if len(problems) > 0 {
		return httpx.Invalid(problems)
	}
	return s.change(ctx, teamID, UpdateTeam, func(ctx context.Context, a acting) error {
		team := a.team
		if chosen := input.DefaultRoleID; chosen != nil {
			current, err := s.DefaultRole(ctx, team)
			if err != nil {
				return err
			}
			// Keeping what is there asks nothing of the caller; choosing another is giving it to whoever comes.
			if *chosen != current {
				if _, err := s.assignable(ctx, a, *chosen); err != nil {
					var refusal *httpx.Error
					if errors.As(err, &refusal) {
						return httpx.InvalidField("defaultRoleId", refusal.Message)
					}
					return err
				}
				team.Settings.DefaultRoleID = chosen
			}
		} else {
			team.Settings.DefaultRoleID = nil
		}
		team.Name, team.Description, team.Settings.InvitationDays = name, description, input.InvitationDays
		if err := s.o.Repository.Update(ctx, team); err != nil {
			return err
		}
		return s.record(ctx, "team.updated", teamID, "team", teamID, map[string]any{"name": name})
	})
}

func personal(what string) error {
	return httpx.Conflict("A personal team cannot be " + what + ". It stays as long as your account does.")
}

// SetArchived puts a team away, or brings it back.
func (s *Service) SetArchived(ctx context.Context, teamID uuid.UUID, archived bool) error {
	return s.change(ctx, teamID, DeleteTeam, func(ctx context.Context, a acting) error {
		if a.team.IsPersonal {
			return personal("archived")
		}
		if archived == (a.team.ArchivedAt != nil) {
			return nil
		}
		if err := s.o.Repository.SetArchived(ctx, teamID, archived); err != nil {
			return err
		}
		action := "team.restored"
		if archived {
			action = "team.archived"
			if err := s.o.Billing.TeamEnded(ctx, teamID); err != nil {
				return err
			}
		}
		return s.record(ctx, action, teamID, "team", teamID, nil)
	})
}

// Delete removes a team for good, as far as anyone can see. The caller has been asked to confirm it is them.
func (s *Service) Delete(ctx context.Context, teamID uuid.UUID) error {
	return s.change(ctx, teamID, DeleteTeam, func(ctx context.Context, a acting) error {
		if a.team.IsPersonal {
			return personal("deleted")
		}
		return s.discard(ctx, a.team)
	})
}

// Transfer makes another member the owner. Only the owner may, whatever anyone else's role allows. The caller has been
// asked to confirm it is them.
func (s *Service) Transfer(ctx context.Context, teamID, memberID uuid.UUID) error {
	return s.change(ctx, teamID, TransferOwnership, func(ctx context.Context, a acting) error {
		if a.team.OwnerID != a.userID {
			return httpx.New(403, httpx.CodeForbidden, "Only the owner can hand the team on.")
		}
		if a.team.IsPersonal {
			return personal("handed on")
		}
		target, err := s.member(ctx, teamID, memberID)
		if err != nil {
			return err
		}
		refuse := httpx.InvalidField("memberId", "Choose an active member other than yourself.")
		if target.UserID == a.userID || target.Status != MemberActive {
			return refuse
		}
		account, err := s.o.Accounts.Get(ctx, target.UserID)
		if err != nil {
			return err
		}
		if account.Status != activeAccount {
			return refuse
		}
		return s.handOver(ctx, a.team, a.userID, target)
	})
}

// handOver makes the target member the owner of a held team, and gives the former owner the installation's role for
// one. It runs in the transaction that checked that the change may be made.
func (s *Service) handOver(ctx context.Context, team Team, formerID uuid.UUID, target Member) error {
	actor, _ := principal.From(ctx)
	former, err := s.o.Repository.MemberOfUser(ctx, team.ID, formerID)
	if err != nil {
		return err
	}
	ownerRole, err := s.o.Defaults.TeamOwnerRole(ctx)
	if err != nil {
		return err
	}
	formerRole, err := s.o.Defaults.FormerOwnerRole(ctx)
	if err != nil {
		return err
	}
	if err := s.o.Repository.SetOwner(ctx, team.ID, target.UserID); err != nil {
		return err
	}
	if err := s.o.Roles.AssignTeamRole(ctx, team.ID, target.ID, ownerRole, &actor.UserID); err != nil {
		return err
	}
	if err := s.o.Roles.AssignTeamRole(ctx, team.ID, former.ID, formerRole, &actor.UserID); err != nil {
		return err
	}
	if err := s.record(ctx, "team.ownership_transferred", team.ID, "user", target.UserID, map[string]any{"from": formerID}); err != nil {
		return err
	}
	return s.tell(ctx, target.UserID, notifications.TeamOwnership, team, "/teams/"+team.ID.String(), nil)
}

// SetLogo replaces a team's logo with the middle of the uploaded picture. imaging.ErrUnsupported or imaging.ErrTooLarge
// for a file that cannot be used.
func (s *Service) SetLogo(ctx context.Context, teamID uuid.UUID, upload []byte) error {
	picture, err := imaging.Square(upload, logoSize)
	if err != nil {
		return err
	}
	return s.change(ctx, teamID, UpdateTeam, func(ctx context.Context, a acting) error {
		// The logo replaced no longer takes its room.
		held, err := s.o.Files.TeamBytes(ctx, teamID, a.team.LogoID)
		if err != nil {
			return err
		}
		if err := s.o.Plans.StorageRoom(ctx, teamID, held+int64(len(picture))); err != nil {
			return err
		}
		saved, err := s.o.Files.SaveForTeam(ctx, teamID, files.TeamLogo, "image/jpeg", ".jpg", picture)
		if err != nil {
			return err
		}
		return s.swapLogo(ctx, a.team, &saved, "team.logo_changed")
	})
}

// RemoveLogo takes the logo away.
func (s *Service) RemoveLogo(ctx context.Context, teamID uuid.UUID) error {
	return s.change(ctx, teamID, UpdateTeam, func(ctx context.Context, a acting) error {
		if a.team.LogoID == nil {
			return nil
		}
		return s.swapLogo(ctx, a.team, nil, "team.logo_removed")
	})
}

func (s *Service) swapLogo(ctx context.Context, team Team, next *uuid.UUID, action string) error {
	if err := s.o.Repository.SetLogo(ctx, team.ID, next); err != nil {
		return err
	}
	if team.LogoID != nil {
		if err := s.o.Files.Delete(ctx, *team.LogoID); err != nil {
			return err
		}
	}
	return s.record(ctx, action, team.ID, "team", team.ID, nil)
}
