// Package teams owns teams, who belongs to them and who has been invited.
//
// A team is the boundary of its data: every question about members, invitations and files names the team, and the
// database is asked for that team's rows only.
package teams

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"

	"starterkit/internal/modules/audit"
	"starterkit/internal/modules/notifications"
	"starterkit/internal/modules/rbac"
	"starterkit/internal/modules/users"
	"starterkit/internal/platform/database"
	"starterkit/internal/platform/httpx"
	"starterkit/internal/platform/ratelimit"
	"starterkit/internal/shared/principal"
)

// What guards teams. Creating one concerns the whole installation; the rest are held within a team.
const (
	CreateTeams       rbac.Permission = "own:teams.team.create"
	ReadTeam          rbac.Permission = "team:teams.team.read"
	UpdateTeam        rbac.Permission = "team:teams.team.update"
	DeleteTeam        rbac.Permission = "team:teams.team.delete"
	TransferOwnership rbac.Permission = "team:teams.ownership.update"
	ReadMembers       rbac.Permission = "team:members.member.read"
	AddMembers        rbac.Permission = "team:members.member.create"
	InviteMembers     rbac.Permission = "team:members.member.invite"
	UpdateMembers     rbac.Permission = "team:members.member.update"
	RemoveMembers     rbac.Permission = "team:members.member.remove"
)

// Team is a workspace people belong to.
type Team struct {
	ID          uuid.UUID
	Name        string
	Slug        string
	Description *string
	OwnerID     uuid.UUID
	// IsPersonal marks the team made for one person at registration. Nobody else joins it, and it stays while they do.
	IsPersonal bool
	LogoID     *uuid.UUID
	// ArchivedAt is set while the team is put away: it can be looked at, and nothing in it changed.
	ArchivedAt *time.Time
	Settings   Settings
	CreatedAt  time.Time
}

// Settings are a team's own choices. A zero value leaves the installation's.
type Settings struct {
	// DefaultRoleID is offered to a new member.
	DefaultRoleID *uuid.UUID `json:"defaultRoleId,omitempty"`
	// InvitationDays is how long an invitation can be answered.
	InvitationDays int `json:"invitationDays,omitempty"`
}

// Membership is a person's place in a team.
type Membership struct {
	MemberID   uuid.UUID
	TeamID     uuid.UUID
	Name       string
	Slug       string
	IsPersonal bool
	LogoID     *uuid.UUID
	ArchivedAt *time.Time
	JoinedAt   time.Time
}

// NewTeam is what is needed to make a team.
type NewTeam struct {
	Name        string
	Description string
	OwnerID     uuid.UUID
	IsPersonal  bool
}

var (
	ErrNotFound      = errors.New("no such team")
	ErrInvalidName   = errors.New("enter a team name of at most 80 characters")
	ErrAlreadyMember = errors.New("this person is already in the team")
	ErrSlugTaken     = errors.New("a team with this address exists")
	ErrPersonalTaken = errors.New("this person already has a personal team")
	// ErrInvited means the team has an open invitation for the address.
	ErrInvited = errors.New("this address is already invited")
)

// maxDescription is how long a description may be.
const maxDescription = 500

// Repository stores teams. Teams that were deleted are found by nothing.
type Repository interface {
	// PruneInvitations removes invitations answered, cancelled or run out before a time.
	PruneInvitations(ctx context.Context, before time.Time) (int64, error)
	SlugExists(context.Context, string) (bool, error)
	// Seats counts those in a team, suspended ones included, and its open invitations but for any to one address.
	Seats(ctx context.Context, teamID uuid.UUID, except string) (members, invited int, err error)
	// InsertTeam returns ErrSlugTaken or ErrPersonalTaken on a clash.
	InsertTeam(context.Context, Team) error
	// FindByOwnerAndName returns ErrNotFound if there is none.
	FindByOwnerAndName(context.Context, uuid.UUID, string) (Team, error)
	// Get returns ErrNotFound if there is no such team.
	Get(context.Context, uuid.UUID) (Team, error)
	// Lock is Get, holding the team until the transaction ends.
	Lock(context.Context, uuid.UUID) (Team, error)
	Update(context.Context, Team) error
	SetArchived(ctx context.Context, teamID uuid.UUID, archived bool) error
	SetOwner(ctx context.Context, teamID, userID uuid.UUID) error
	SetLogo(ctx context.Context, teamID uuid.UUID, file *uuid.UUID) error
	Delete(context.Context, uuid.UUID) error
	// LockDeleted is Lock for a team that was deleted; ErrNotFound for any other.
	LockDeleted(context.Context, uuid.UUID) (Team, error)
	// Undelete brings a deleted team back under the address given.
	Undelete(ctx context.Context, teamID uuid.UUID, slug string) error
	// MembersWithoutRole returns the memberships of a team that have not ended and have no role.
	MembersWithoutRole(context.Context, uuid.UUID) ([]uuid.UUID, error)
	// Summaries lists the teams a person is an active member of.
	Summaries(ctx context.Context, userID uuid.UUID, query SummaryQuery) ([]Summary, int, error)

	// InsertMember adds an active member. ErrAlreadyMember if the person has a membership.
	InsertMember(ctx context.Context, id, teamID, userID uuid.UUID, addedBy *uuid.UUID) error
	// Member and MemberOfUser return ErrNotFound for a membership the team does not have.
	Member(ctx context.Context, teamID, memberID uuid.UUID) (Member, error)
	MemberOfUser(ctx context.Context, teamID, userID uuid.UUID) (Member, error)
	SetMemberStatus(ctx context.Context, memberID uuid.UUID, status MemberStatus) error
	// Rejoin makes a removed member active again.
	Rejoin(ctx context.Context, memberID uuid.UUID, addedBy *uuid.UUID) error
	// People lists members and open invitations together.
	People(ctx context.Context, teamID uuid.UUID, query PeopleQuery) ([]Person, int, error)
	ListActiveMemberships(context.Context, uuid.UUID) ([]Membership, error)
	MembershipExists(ctx context.Context, teamID, userID uuid.UUID) (bool, error)
	// LockOwned returns the teams a person owns, holding them until the transaction ends.
	LockOwned(context.Context, uuid.UUID) ([]Team, error)
	HasOtherMembers(ctx context.Context, teamID, userID uuid.UUID) (bool, error)
	RemoveMemberships(context.Context, uuid.UUID) error
	ShareTeam(ctx context.Context, first, second uuid.UUID) (bool, error)

	// InsertInvitation returns ErrInvited if the address has an open one.
	InsertInvitation(ctx context.Context, invitation Invitation, tokenHash []byte) error
	// Invitation, PendingInvitation and InvitationByToken return ErrNotFound if there is none.
	Invitation(ctx context.Context, teamID, invitationID uuid.UUID) (Invitation, error)
	PendingInvitation(ctx context.Context, teamID uuid.UUID, email string) (Invitation, error)
	InvitationByToken(ctx context.Context, tokenHash []byte) (Invitation, error)
	Renew(ctx context.Context, invitationID uuid.UUID, tokenHash []byte, by uuid.UUID, expires time.Time) error
	// Answer settles a pending invitation, reporting whether it was still pending.
	Answer(ctx context.Context, invitationID uuid.UUID, status InvitationStatus) (bool, error)
	Invitations(ctx context.Context, teamID uuid.UUID, query PeopleQuery) ([]InvitationDetail, int, error)
	CancelInvitations(ctx context.Context, teamID uuid.UUID) error
	CancelInvitationsBy(ctx context.Context, teamID, inviterID uuid.UUID) error
	// ForgetPerson cancels what a person who is leaving had sent, and removes what was sent to them.
	ForgetPerson(ctx context.Context, userID uuid.UUID) error
	RoleInUse(ctx context.Context, teamID, roleID uuid.UUID) (bool, error)
	// RoleHolders returns the people who are active in the team with the role.
	RoleHolders(ctx context.Context, teamID, roleID uuid.UUID) ([]uuid.UUID, error)
	// InvitationsTo returns the pending invitations to an address, and AnyInvitation one by its id in whatever team.
	InvitationsTo(ctx context.Context, email string) ([]Invitation, error)
	AnyInvitation(ctx context.Context, invitationID uuid.UUID) (Invitation, error)
}

// Roles is what teams needs of the permissions module.
type Roles interface {
	AssignTeamRole(ctx context.Context, teamID, memberID, roleID uuid.UUID, by *uuid.UUID) error
	// TeamPermissions returns rbac.ErrNotMember for someone who is not an active member.
	TeamPermissions(ctx context.Context, userID, teamID uuid.UUID) ([]rbac.Permission, error)
	// FindTeamRole returns rbac.ErrRoleNotFound for a role the team may not use.
	FindTeamRole(ctx context.Context, teamID, roleID uuid.UUID) (rbac.TeamRole, error)
	Allowed(ctx context.Context, userID uuid.UUID, permission rbac.Permission) (bool, error)
}

// Defaults are the installation's choices about teams.
type Defaults interface {
	TeamOwnerRole(context.Context) (uuid.UUID, error)
	DefaultTeamRole(context.Context) (uuid.UUID, error)
	// FormerOwnerRole is what an owner holds after handing a team on.
	FormerOwnerRole(context.Context) (uuid.UUID, error)
	// AddsAnyone reports whether anyone with an account may be added without being invited.
	AddsAnyone(context.Context) (bool, error)
}

// Accounts reads accounts, which belong to the users module.
type Accounts interface {
	Get(context.Context, uuid.UUID) (users.Account, error)
	FindByEmail(context.Context, string) (users.Account, error)
}

// Messages tells people things: Send to an address, Notify to a person on the channels they have left on.
type Messages interface {
	Send(context.Context, notifications.Message) error
	Notify(context.Context, notifications.Notice) error
}

// Files keeps team logos.
type Files interface {
	SaveForTeam(ctx context.Context, teamID uuid.UUID, kind fileKind, contentType, extension string, data []byte) (uuid.UUID, error)
	Delete(context.Context, uuid.UUID) error
	// TeamBytes is how much a team's files take, one of them left out where except names it.
	TeamBytes(ctx context.Context, teamID uuid.UUID, except *uuid.UUID) (int64, error)
}

// Limiter counts tries.
type Limiter interface {
	Hit(ctx context.Context, rule ratelimit.Rule, subject string) (bool, time.Duration, error)
}

// Plans limits how many a team may have.
type Plans interface {
	// Room refuses one more of something to a team that has `have` of it and may have no more.
	Room(ctx context.Context, teamID uuid.UUID, what string, have int) error
	// StorageRoom refuses files that would come to more bytes than the team's plan allows.
	StorageRoom(ctx context.Context, teamID uuid.UUID, bytes int64) error
}

// Billing ends what a team is charged for.
type Billing interface {
	// TeamEnded runs in the transaction that archives or deletes the team.
	TeamEnded(ctx context.Context, teamID uuid.UUID) error
}

// Auditor records changes.
type Auditor interface {
	Record(context.Context, audit.Entry) error
}

// Options are everything the Service is made of.
type Options struct {
	TX         database.Transactor
	Repository Repository
	Roles      Roles
	Defaults   Defaults
	Accounts   Accounts
	Messages   Messages
	Files      Files
	Limiter    Limiter
	Billing    Billing
	Plans      Plans
	Auditor    Auditor
	// AppOrigin is where links in messages lead.
	AppOrigin string
}

// Service holds the rules for teams.
type Service struct{ o Options }

// NewService returns a Service.
func NewService(o Options) *Service { return &Service{o: o} }

// Slugify makes the part of an address that names a team: "Design & Brand" becomes "design-brand".
func Slugify(name string) string {
	var b strings.Builder
	gap := false
	for _, r := range strings.ToLower(name) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			if gap && b.Len() > 0 {
				b.WriteByte('-')
			}
			gap = false
			b.WriteRune(r)
			if b.Len() >= 60 {
				break
			}
			continue
		}
		gap = true
	}
	if b.Len() == 0 {
		return "team" // a name in another alphabet
	}
	return b.String()
}

// oneLine keeps a name to a line: it goes into subjects and sentences, where a line break could pass off what follows
// as the application's own words.
func oneLine(name string) string {
	return strings.TrimSpace(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || r == '\u2028' || r == '\u2029' {
			return ' '
		}
		return r
	}, name))
}

// checkDetails trims a team's name and description and says what is wrong with them.
func checkDetails(name, description string) (string, *string, map[string]string) {
	problems := map[string]string{}
	name, description = oneLine(name), strings.TrimSpace(description)
	if n := utf8.RuneCountInString(name); n == 0 || n > 80 {
		problems["name"] = "Enter a team name of at most 80 characters."
	}
	if utf8.RuneCountInString(description) > maxDescription {
		problems["description"] = fmt.Sprintf("Use at most %d characters.", maxDescription)
	}
	if description == "" {
		return name, nil, problems
	}
	return name, &description, problems
}

// Create makes a team with its owner as the first member, holding the owner role. All of it happens or none.
// It checks no permission: callers decide who may.
func (s *Service) Create(ctx context.Context, input NewTeam) (Team, error) {
	name, description, problems := checkDetails(input.Name, input.Description)
	if problems["name"] != "" {
		return Team{}, ErrInvalidName
	}
	if len(problems) > 0 {
		return Team{}, httpx.Invalid(problems)
	}
	team := Team{Name: name, Description: description, OwnerID: input.OwnerID, IsPersonal: input.IsPersonal}
	id, err := uuid.NewV7()
	if err != nil {
		return Team{}, fmt.Errorf("team id: %w", err)
	}
	team.ID = id

	err = s.o.TX.InTx(ctx, func(ctx context.Context) error {
		slug := Slugify(team.Name)
		taken, err := s.o.Repository.SlugExists(ctx, slug)
		if err != nil {
			return err
		}
		if taken {
			suffix := make([]byte, 4)
			if _, err := rand.Read(suffix); err != nil {
				return err
			}
			slug += "-" + hex.EncodeToString(suffix)
		}
		team.Slug = slug
		if err := s.o.Repository.InsertTeam(ctx, team); err != nil {
			return err
		}
		ownerRole, err := s.o.Defaults.TeamOwnerRole(ctx)
		if err != nil {
			return err
		}
		if err := s.addMember(ctx, team.ID, team.OwnerID, ownerRole, nil); err != nil {
			return err
		}
		return s.record(ctx, "team.created", team.ID, "team", team.ID, nil)
	})
	if err != nil {
		return Team{}, err
	}
	return team, nil
}

// AddMember gives a person a membership and its role. It checks no permission: callers decide who may.
func (s *Service) AddMember(ctx context.Context, teamID, userID, roleID uuid.UUID, addedBy *uuid.UUID) error {
	return s.o.TX.InTx(ctx, func(ctx context.Context) error {
		if err := s.addMember(ctx, teamID, userID, roleID, addedBy); err != nil {
			return err
		}
		return s.record(ctx, "team.member_added", teamID, "user", userID, map[string]any{"roleId": roleID})
	})
}

func (s *Service) addMember(ctx context.Context, teamID, userID, roleID uuid.UUID, addedBy *uuid.UUID) error {
	memberID, err := uuid.NewV7()
	if err != nil {
		return fmt.Errorf("member id: %w", err)
	}
	if err := s.o.Repository.InsertMember(ctx, memberID, teamID, userID, addedBy); err != nil {
		return err
	}
	return s.o.Roles.AssignTeamRole(ctx, teamID, memberID, roleID, addedBy)
}

// seat refuses one more member to a team whose plan has no room. An open invitation holds a seat, so that those
// invited can join; `except` is an address whose invitation this takes the place of. The team must be held.
func (s *Service) seat(ctx context.Context, teamID uuid.UUID, except string, countInvited bool) error {
	members, invited, err := s.o.Repository.Seats(ctx, teamID, except)
	if err != nil {
		return err
	}
	if countInvited {
		members += invited
	}
	return s.o.Plans.Room(ctx, teamID, "members", members)
}

func (s *Service) record(ctx context.Context, action string, teamID uuid.UUID, targetType string, targetID uuid.UUID, metadata map[string]any) error {
	return s.o.Auditor.Record(ctx, audit.Entry{
		Category: audit.Team, Action: action, TargetType: targetType, TargetID: &targetID, TeamID: &teamID, Metadata: metadata,
	})
}

// acting is a signed-in person changing a team, as things stand inside the transaction.
type acting struct {
	userID uuid.UUID
	team   Team
	held   rbac.Set
}

// change is how every change to a team begins. The team is held, so that changes to it happen one after another, and
// the caller's right is asked for again: what the route allowed a moment ago may have been taken away.
func (s *Service) change(ctx context.Context, teamID uuid.UUID, needs rbac.Permission, work func(context.Context, acting) error) error {
	who, ok := principal.From(ctx)
	if !ok {
		return httpx.Unauthorized()
	}
	return s.o.TX.InTx(ctx, func(ctx context.Context) error {
		team, err := s.o.Repository.Lock(ctx, teamID)
		if errors.Is(err, ErrNotFound) {
			return httpx.NotFound()
		}
		if err != nil {
			return err
		}
		held, err := s.o.Roles.TeamPermissions(ctx, who.UserID, teamID)
		if errors.Is(err, rbac.ErrNotMember) {
			return httpx.NotFound()
		}
		if err != nil {
			return err
		}
		a := acting{userID: who.UserID, team: team, held: rbac.NewSet(held)}
		if !a.held.Has(needs) {
			return httpx.Forbidden()
		}
		return work(ctx, a)
	})
}

// assignable returns a role the caller may give: one of the team's, not the owner's, and no more than they hold.
func (s *Service) assignable(ctx context.Context, a acting, roleID uuid.UUID) (rbac.TeamRole, error) {
	role, err := s.o.Roles.FindTeamRole(ctx, a.team.ID, roleID)
	switch {
	case errors.Is(err, rbac.ErrRoleNotFound):
		return role, httpx.InvalidField("roleId", "Choose a role of this team.")
	case err != nil:
		return role, err
	case role.IsLocked:
		return role, httpx.InvalidField("roleId", "This role passes only with ownership.")
	case !a.held.Covers(role.Permissions):
		return role, httpx.InvalidField("roleId", "You can give only a role that does nothing you cannot do yourself.")
	}
	return role, nil
}

// DefaultRole is the role offered to a new member of a team: the team's choice if it still stands, otherwise the
// installation's.
func (s *Service) DefaultRole(ctx context.Context, team Team) (uuid.UUID, error) {
	if chosen := team.Settings.DefaultRoleID; chosen != nil {
		_, err := s.o.Roles.FindTeamRole(ctx, team.ID, *chosen)
		if err == nil {
			return *chosen, nil
		}
		if !errors.Is(err, rbac.ErrRoleNotFound) {
			return uuid.Nil, err
		}
	}
	return s.o.Defaults.DefaultTeamRole(ctx)
}

// FindByOwnerAndName returns the owner's team of this name.
func (s *Service) FindByOwnerAndName(ctx context.Context, ownerID uuid.UUID, name string) (Team, error) {
	return s.o.Repository.FindByOwnerAndName(ctx, ownerID, strings.TrimSpace(name))
}

// ListForUser returns the teams a person is an active member of, the personal one first, archived ones included.
func (s *Service) ListForUser(ctx context.Context, userID uuid.UUID) ([]Membership, error) {
	return s.o.Repository.ListActiveMemberships(ctx, userID)
}

// HasMembership reports whether a person has a membership of any standing, removed ones included.
func (s *Service) HasMembership(ctx context.Context, teamID, userID uuid.UUID) (bool, error) {
	return s.o.Repository.MembershipExists(ctx, teamID, userID)
}

// ShareTeam reports whether two people are active members of a team together.
func (s *Service) ShareTeam(ctx context.Context, first, second uuid.UUID) (bool, error) {
	return s.o.Repository.ShareTeam(ctx, first, second)
}

// Hold keeps a team's members and invitations from changing until the transaction ends.
func (s *Service) Hold(ctx context.Context, teamID uuid.UUID) error {
	_, err := s.o.Repository.Lock(ctx, teamID)
	if errors.Is(err, ErrNotFound) {
		return httpx.NotFound()
	}
	return err
}

// RoleInUse reports whether a member or an open invitation has the role.
func (s *Service) RoleInUse(ctx context.Context, teamID, roleID uuid.UUID) (bool, error) {
	return s.o.Repository.RoleInUse(ctx, teamID, roleID)
}

// PermissionsChanged tells those who hold a role that what it may do was edited, except whoever edited it. It must
// run in the transaction that changes the role.
func (s *Service) PermissionsChanged(ctx context.Context, teamID uuid.UUID, role rbac.TeamRole) error {
	team, err := s.o.Repository.Get(ctx, teamID)
	if err != nil {
		return err
	}
	holders, err := s.o.Repository.RoleHolders(ctx, teamID, role.ID)
	if err != nil {
		return err
	}
	editor, _ := principal.From(ctx)
	for _, userID := range holders {
		if userID == editor.UserID {
			continue
		}
		if err := s.tell(ctx, userID, notifications.TeamPermissionsChanged, team, "/teams/"+teamID.String(),
			map[string]string{"Role": role.Name}); err != nil {
			return err
		}
	}
	return nil
}

// tell gives someone news about a team.
func (s *Service) tell(ctx context.Context, userID uuid.UUID, event notifications.Event, team Team, path string, data map[string]string) error {
	if data == nil {
		data = map[string]string{}
	}
	data["Team"] = team.Name
	return s.o.Messages.Notify(ctx, notifications.Notice{Event: event, UserID: userID, TeamID: &team.ID, Path: path, Data: data})
}

// OwnedWithOthers names the teams a person owns that have other members. Such a team must be handed on before its
// owner can leave. Call it in the transaction that makes the owner leave.
func (s *Service) OwnedWithOthers(ctx context.Context, userID uuid.UUID) ([]string, error) {
	owned, err := s.o.Repository.LockOwned(ctx, userID)
	if err != nil {
		return nil, err
	}
	var names []string
	for _, team := range owned {
		others, err := s.o.Repository.HasOtherMembers(ctx, team.ID, userID)
		if err != nil {
			return nil, err
		}
		if others {
			names = append(names, team.Name)
		}
	}
	return names, nil
}

// LeaveAll takes a person who is being deleted out of every team, deletes the teams that are theirs alone and forgets
// their invitations. OwnedWithOthers must have found none, and the account must not yet be erased.
func (s *Service) LeaveAll(ctx context.Context, userID uuid.UUID) error {
	return s.o.TX.InTx(ctx, func(ctx context.Context) error {
		owned, err := s.o.Repository.LockOwned(ctx, userID)
		if err != nil {
			return err
		}
		for _, team := range owned {
			if err := s.discard(ctx, team); err != nil {
				return err
			}
		}
		if err := s.o.Repository.ForgetPerson(ctx, userID); err != nil {
			return err
		}
		return s.o.Repository.RemoveMemberships(ctx, userID)
	})
}

// discard deletes a team that is held: its invitations end and its logo goes.
func (s *Service) discard(ctx context.Context, team Team) error {
	if err := s.o.Repository.CancelInvitations(ctx, team.ID); err != nil {
		return err
	}
	if err := s.o.Billing.TeamEnded(ctx, team.ID); err != nil {
		return err
	}
	if err := s.o.Repository.Delete(ctx, team.ID); err != nil {
		return err
	}
	if team.LogoID != nil {
		if err := s.o.Files.Delete(ctx, *team.LogoID); err != nil {
			return err
		}
	}
	return s.record(ctx, "team.deleted", team.ID, "team", team.ID, map[string]any{"name": team.Name})
}
