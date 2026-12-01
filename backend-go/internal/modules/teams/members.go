package teams

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"

	"starterkit/internal/modules/notifications"
	"starterkit/internal/modules/rbac"
	"starterkit/internal/modules/users"
	"starterkit/internal/platform/httpx"
	"starterkit/internal/platform/ratelimit"
	"starterkit/internal/shared/principal"
)

// MemberStatus is where a membership stands.
type MemberStatus string

const (
	MemberActive    MemberStatus = "active"
	MemberSuspended MemberStatus = "suspended"
	MemberRemoved   MemberStatus = "removed"
)

const activeAccount = users.Active

// Member is a membership.
type Member struct {
	ID       uuid.UUID
	TeamID   uuid.UUID
	UserID   uuid.UUID
	Status   MemberStatus
	JoinedAt time.Time
	RoleID   *uuid.UUID
}

// Person is a line of a team's list of members: a membership, or an invitation not yet answered.
type Person struct {
	// ID is the membership's, or the invitation's.
	ID uuid.UUID
	// Invitation tells which.
	Invitation bool
	UserID     *uuid.UUID
	Name       string
	Email      *string
	AvatarID   *uuid.UUID
	// Status is "active", "suspended", "removed", "invited" or "expired".
	Status   string
	RoleID   *uuid.UUID
	RoleName string
	IsOwner  bool
	// JoinedAt is empty for an invitation, ExpiresAt for a member.
	JoinedAt    *time.Time
	ExpiresAt   *time.Time
	SuspendedAt *time.Time
	RemovedAt   *time.Time
	// AddedBy names who added or invited them; empty for a team's first member.
	AddedBy      string
	LastActiveAt *time.Time
	// Manageable says the caller may change this membership, as far as who it is goes; the action's own permission is
	// asked for besides.
	Manageable bool
}

// PeopleQuery says which lines of a team's lists, and in what order.
type PeopleQuery struct {
	// MemberID, if set, asks for that membership alone; InvitationID, in the list of invitations, for that one.
	MemberID     *uuid.UUID
	InvitationID *uuid.UUID
	Search       string
	// Status, if empty, is everything but removed members.
	Status        string
	RoleID        *uuid.UUID
	Sort          string
	Descending    bool
	Limit, Offset int
}

var limitAdd = ratelimit.Rule{Name: "team_add", Max: 60, Window: time.Hour}

// People lists a team's members and open invitations. The route has asked whether the caller may.
func (s *Service) People(ctx context.Context, teamID uuid.UUID, query PeopleQuery) ([]Person, int, error) {
	people, total, err := s.o.Repository.People(ctx, teamID, query)
	if err != nil {
		return nil, 0, err
	}
	return people, total, s.mark(ctx, teamID, people)
}

// mark says which of the memberships the caller may change, on the rules manageable enforces.
func (s *Service) mark(ctx context.Context, teamID uuid.UUID, people []Person) error {
	who, ok := principal.From(ctx)
	if !ok {
		return httpx.Unauthorized()
	}
	held, err := s.o.Roles.TeamPermissions(ctx, who.UserID, teamID)
	if err != nil {
		return err
	}
	mine := rbac.NewSet(held)
	covered := map[uuid.UUID]bool{}
	for i := range people {
		p := &people[i]
		if p.Invitation || p.IsOwner || p.Status == string(MemberRemoved) || (p.UserID != nil && *p.UserID == who.UserID) {
			continue
		}
		if p.RoleID == nil {
			p.Manageable = true
			continue
		}
		ok, known := covered[*p.RoleID]
		if !known {
			role, err := s.o.Roles.FindTeamRole(ctx, teamID, *p.RoleID)
			if err != nil && !errors.Is(err, rbac.ErrRoleNotFound) {
				return err
			}
			ok = mine.Covers(role.Permissions)
			covered[*p.RoleID] = ok
		}
		p.Manageable = ok
	}
	return nil
}

// Person returns one membership of a team.
func (s *Service) Person(ctx context.Context, teamID, memberID uuid.UUID) (Person, error) {
	list, _, err := s.People(ctx, teamID, PeopleQuery{MemberID: &memberID, Limit: 1})
	if err != nil {
		return Person{}, err
	}
	if len(list) == 0 {
		return Person{}, httpx.NotFound()
	}
	return list[0], nil
}

func (s *Service) member(ctx context.Context, teamID, memberID uuid.UUID) (Member, error) {
	member, err := s.o.Repository.Member(ctx, teamID, memberID)
	if errors.Is(err, ErrNotFound) {
		return member, httpx.NotFound()
	}
	return member, err
}

// manageable returns a membership the caller may change: not their own, not the owner's, and not that of someone who
// can do more than they can.
func (s *Service) manageable(ctx context.Context, a acting, memberID uuid.UUID) (Member, error) {
	member, err := s.member(ctx, a.team.ID, memberID)
	if err != nil {
		return member, err
	}
	refuse := func(message string) (Member, error) { return member, httpx.New(403, httpx.CodeForbidden, message) }
	switch {
	case member.UserID == a.userID:
		return refuse("You cannot change your own membership. To go, leave the team.")
	case member.UserID == a.team.OwnerID:
		return refuse("The owner’s place changes only when ownership is handed on.")
	case member.Status == MemberRemoved:
		return member, httpx.Conflict("This person is no longer in the team.")
	}
	if member.RoleID != nil {
		role, err := s.o.Roles.FindTeamRole(ctx, a.team.ID, *member.RoleID)
		if err != nil && !errors.Is(err, rbac.ErrRoleNotFound) {
			return member, err
		}
		if !a.held.Covers(role.Permissions) {
			return refuse("This person can do more than you can, so you cannot change their membership.")
		}
	}
	return member, nil
}

// AddExisting adds someone who has an account, without asking them first. By default only someone the caller already
// shares a team with: anyone else is invited, so that nobody is put into a stranger's team, and so that this cannot be
// used to find out who has an account. The answer is the same whether or not the address has one.
func (s *Service) AddExisting(ctx context.Context, teamID uuid.UUID, email string, roleID uuid.UUID) (uuid.UUID, error) {
	who, ok := principal.From(ctx)
	if !ok {
		return uuid.Nil, httpx.Unauthorized()
	}
	email, err := normalizeEmail(email)
	if err != nil {
		return uuid.Nil, httpx.InvalidField("email", "Enter a valid email address.")
	}
	if err := s.limit(ctx, limitAdd, who.UserID.String()); err != nil {
		return uuid.Nil, err
	}
	var memberID uuid.UUID
	err = s.change(ctx, teamID, AddMembers, func(ctx context.Context, a acting) error {
		if a.team.IsPersonal {
			return personalHasNoMembers()
		}
		role, err := s.assignable(ctx, a, roleID)
		if err != nil {
			return err
		}
		anyone, err := s.o.Defaults.AddsAnyone(ctx)
		if err != nil {
			return err
		}
		refusal := httpx.InvalidField("email", "Only people you already share a team with can be added directly. Send an invitation instead.")
		if anyone {
			refusal = httpx.InvalidField("email", "Nobody with this address can be added. Send an invitation instead.")
		}
		account, err := s.o.Accounts.FindByEmail(ctx, email)
		if errors.Is(err, users.ErrNotFound) {
			return refusal
		}
		if err != nil {
			return err
		}
		existing, err := s.o.Repository.MemberOfUser(ctx, teamID, account.ID)
		found := err == nil
		if err != nil && !errors.Is(err, ErrNotFound) {
			return err
		}
		if found && existing.Status != MemberRemoved {
			return httpx.Conflict("This person is already in the team.")
		}
		eligible := account.Status == users.Active && account.EmailVerifiedAt != nil
		if eligible && !anyone {
			if eligible, err = s.knows(ctx, a.userID, account.ID); err != nil {
				return err
			}
		}
		if !eligible {
			return refusal
		}
		if err := s.seat(ctx, teamID, email, true); err != nil {
			return err
		}
		if memberID, err = s.admit(ctx, teamID, account.ID, role.ID, &a.userID); err != nil {
			return err
		}
		if pending, err := s.o.Repository.PendingInvitation(ctx, teamID, email); err == nil {
			if _, err := s.o.Repository.Answer(ctx, pending.ID, InvitationCancelled); err != nil {
				return err
			}
		} else if !errors.Is(err, ErrNotFound) {
			return err
		}
		if err := s.record(ctx, "team.member_added", teamID, "user", account.ID, map[string]any{"roleId": role.ID}); err != nil {
			return err
		}
		return s.tell(ctx, account.ID, notifications.TeamAdded, a.team, "/teams/"+teamID.String(), map[string]string{"Role": role.Name})
	})
	return memberID, err
}

// knows reports whether someone may see that the other has an account: they share a team, or they see all users.
func (s *Service) knows(ctx context.Context, userID, other uuid.UUID) (bool, error) {
	shared, err := s.o.Repository.ShareTeam(ctx, userID, other)
	if err != nil || shared {
		return shared, err
	}
	return s.o.Roles.Allowed(ctx, userID, "platform:users.user.read")
}

// admit makes someone who is not in the team an active member holding the role: a new membership, or the old one again.
func (s *Service) admit(ctx context.Context, teamID, userID, roleID uuid.UUID, by *uuid.UUID) (uuid.UUID, error) {
	existing, err := s.o.Repository.MemberOfUser(ctx, teamID, userID)
	switch {
	case errors.Is(err, ErrNotFound):
		if err := s.addMember(ctx, teamID, userID, roleID, by); err != nil {
			return uuid.Nil, err
		}
		existing, err = s.o.Repository.MemberOfUser(ctx, teamID, userID)
		return existing.ID, err
	case err != nil:
		return uuid.Nil, err
	case existing.Status != MemberRemoved:
		return uuid.Nil, ErrAlreadyMember
	}
	if err := s.o.Repository.Rejoin(ctx, existing.ID, by); err != nil {
		return uuid.Nil, err
	}
	return existing.ID, s.o.Roles.AssignTeamRole(ctx, teamID, existing.ID, roleID, by)
}

// ChangeRole gives a member another role.
func (s *Service) ChangeRole(ctx context.Context, teamID, memberID, roleID uuid.UUID) error {
	return s.change(ctx, teamID, UpdateMembers, func(ctx context.Context, a acting) error {
		member, err := s.manageable(ctx, a, memberID)
		if err != nil {
			return err
		}
		role, err := s.assignable(ctx, a, roleID)
		if err != nil {
			return err
		}
		if member.RoleID != nil && *member.RoleID == role.ID {
			return nil
		}
		if err := s.o.Roles.AssignTeamRole(ctx, teamID, memberID, role.ID, &a.userID); err != nil {
			return err
		}
		if err := s.record(ctx, "team.member_role_changed", teamID, "user", member.UserID,
			map[string]any{"from": member.RoleID, "to": role.ID}); err != nil {
			return err
		}
		return s.tell(ctx, member.UserID, notifications.TeamRoleChanged, a.team, "/teams/"+teamID.String(), map[string]string{"Role": role.Name})
	})
}

// SetSuspended stops a member using the team for a while, or lets them again.
func (s *Service) SetSuspended(ctx context.Context, teamID, memberID uuid.UUID, suspended bool) error {
	return s.change(ctx, teamID, UpdateMembers, func(ctx context.Context, a acting) error {
		member, err := s.manageable(ctx, a, memberID)
		if err != nil {
			return err
		}
		status, action, news := MemberActive, "team.member_reactivated", notifications.TeamReactivated
		if suspended {
			status, action, news = MemberSuspended, "team.member_suspended", notifications.TeamSuspended
		}
		if member.Status == status {
			return nil
		}
		if err := s.end(ctx, teamID, member, status); err != nil {
			return err
		}
		if err := s.record(ctx, action, teamID, "user", member.UserID, nil); err != nil {
			return err
		}
		path := "/teams/" + teamID.String()
		if suspended {
			path = "/settings/teams" // the team itself is closed to them now
		}
		return s.tell(ctx, member.UserID, news, a.team, path, nil)
	})
}

// end sets a membership's standing. Whoever stops being active no longer has invitations out.
func (s *Service) end(ctx context.Context, teamID uuid.UUID, member Member, status MemberStatus) error {
	if err := s.o.Repository.SetMemberStatus(ctx, member.ID, status); err != nil {
		return err
	}
	if status == MemberActive {
		return nil
	}
	return s.o.Repository.CancelInvitationsBy(ctx, teamID, member.UserID)
}

// Remove takes a member out of the team.
func (s *Service) Remove(ctx context.Context, teamID, memberID uuid.UUID) error {
	return s.change(ctx, teamID, RemoveMembers, func(ctx context.Context, a acting) error {
		member, err := s.manageable(ctx, a, memberID)
		if err != nil {
			return err
		}
		if err := s.end(ctx, teamID, member, MemberRemoved); err != nil {
			return err
		}
		if err := s.record(ctx, "team.member_removed", teamID, "user", member.UserID, nil); err != nil {
			return err
		}
		return s.tell(ctx, member.UserID, notifications.TeamRemoved, a.team, "/settings/teams", nil)
	})
}

// Leave takes the caller out of a team. Its owner hands it on first.
func (s *Service) Leave(ctx context.Context, teamID uuid.UUID) error {
	return s.change(ctx, teamID, ReadTeam, func(ctx context.Context, a acting) error {
		if a.team.IsPersonal {
			return personal("left")
		}
		if a.team.OwnerID == a.userID {
			return httpx.Conflict("You own this team. Hand it to someone else, or delete it.")
		}
		member, err := s.o.Repository.MemberOfUser(ctx, teamID, a.userID)
		if err != nil {
			return err
		}
		if err := s.end(ctx, teamID, member, MemberRemoved); err != nil {
			return err
		}
		return s.record(ctx, "team.member_left", teamID, "user", a.userID, nil)
	})
}

func personalHasNoMembers() error {
	return httpx.Conflict("A personal team is for one person. Create a team to work with others.")
}

func normalizeEmail(value string) (string, error) {
	email, err := users.NormalizeEmail(value)
	if err != nil {
		return "", err
	}
	return lower(email), nil
}

func callerID(ctx context.Context) (uuid.UUID, error) {
	who, ok := principal.From(ctx)
	if !ok {
		return uuid.Nil, httpx.Unauthorized()
	}
	return who.UserID, nil
}
