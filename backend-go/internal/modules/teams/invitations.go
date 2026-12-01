package teams

import (
	"context"
	"encoding/hex"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"starterkit/internal/modules/notifications"
	"starterkit/internal/modules/rbac"
	"starterkit/internal/modules/users"
	"starterkit/internal/platform/httpx"
	"starterkit/internal/platform/ratelimit"
	"starterkit/internal/platform/secrets"
	"starterkit/internal/shared/principal"
	"starterkit/internal/shared/requestmeta"
)

// InvitationStatus is what became of an invitation. A pending one past its time has expired.
type InvitationStatus string

const (
	InvitationPending   InvitationStatus = "pending"
	InvitationAccepted  InvitationStatus = "accepted"
	InvitationRejected  InvitationStatus = "rejected"
	InvitationCancelled InvitationStatus = "cancelled"
)

const (
	// DefaultInvitationDays is how long an invitation can be answered unless the team or the sender says otherwise.
	DefaultInvitationDays = 7
	MaxInvitationDays     = 30
	// ResendWait is the least time between two sendings of one invitation.
	ResendWait = time.Minute
)

// Invitation is an offer of a place in a team, made to an email address.
type Invitation struct {
	ID         uuid.UUID
	TeamID     uuid.UUID
	Email      string
	RoleID     *uuid.UUID
	Status     InvitationStatus
	InvitedBy  *uuid.UUID
	ExpiresAt  time.Time
	SentCount  int
	LastSentAt time.Time
	CreatedAt  time.Time
}

// Open reports whether the invitation can still be answered.
func (i Invitation) Open() bool {
	return i.Status == InvitationPending && time.Now().Before(i.ExpiresAt)
}

// InvitationDetail is an invitation as a team's list shows it.
type InvitationDetail struct {
	Invitation
	RoleName    string
	InvitedName string // who sent it
	RespondedAt *time.Time
}

var (
	limitInvitesBySender  = ratelimit.Rule{Name: "invite_sender", Max: 50, Window: time.Hour}
	limitInvitesToAddress = ratelimit.Rule{Name: "invite_address", Max: 6, Window: 24 * time.Hour}
	limitInvitationLinks  = ratelimit.Rule{Name: "invitation_ip", Max: 60, Window: 15 * time.Minute}
)

func invitationDays(team Team) int {
	if team.Settings.InvitationDays > 0 {
		return team.Settings.InvitationDays
	}
	return DefaultInvitationDays
}

func lower(s string) string { return strings.ToLower(s) }

// Invitations lists a team's invitations, answered ones included. The route has asked whether the caller may.
func (s *Service) Invitations(ctx context.Context, teamID uuid.UUID, query PeopleQuery) ([]InvitationDetail, int, error) {
	return s.o.Repository.Invitations(ctx, teamID, query)
}

// InvitationOf returns one invitation of a team.
func (s *Service) InvitationOf(ctx context.Context, teamID, invitationID uuid.UUID) (InvitationDetail, error) {
	list, _, err := s.o.Repository.Invitations(ctx, teamID, PeopleQuery{InvitationID: &invitationID, Limit: 1})
	if err != nil {
		return InvitationDetail{}, err
	}
	if len(list) == 0 {
		return InvitationDetail{}, httpx.NotFound()
	}
	return list[0], nil
}

// HasAccount reports whether the address an invitation went to has an account its owner can sign in to.
func (s *Service) HasAccount(ctx context.Context, email string) (bool, error) {
	account, err := s.o.Accounts.FindByEmail(ctx, email)
	if errors.Is(err, users.ErrNotFound) {
		return false, nil
	}
	return err == nil && account.Status != users.Pending, err
}

// NewInvitation is an invitation as someone asks for it.
type NewInvitation struct {
	Email string
	// RoleID, if empty, is the team's default. Days of 0 likewise.
	RoleID *uuid.UUID
	Days   int
}

// Invite sends someone a link by which they can join. Whether the address has an account makes no difference here.
func (s *Service) Invite(ctx context.Context, teamID uuid.UUID, input NewInvitation) (uuid.UUID, error) {
	email, err := normalizeEmail(input.Email)
	if err != nil {
		return uuid.Nil, httpx.InvalidField("email", "Enter a valid email address.")
	}
	if input.Days < 0 || input.Days > MaxInvitationDays {
		return uuid.Nil, httpx.InvalidField("expiresInDays", "Choose from 1 to 30 days.")
	}
	id, err := uuid.NewV7()
	if err != nil {
		return uuid.Nil, err
	}
	err = s.change(ctx, teamID, InviteMembers, func(ctx context.Context, a acting) error {
		if a.team.IsPersonal {
			return personalHasNoMembers()
		}
		roleID := uuid.Nil
		if input.RoleID != nil {
			roleID = *input.RoleID
		} else if roleID, err = s.DefaultRole(ctx, a.team); err != nil {
			return err
		}
		role, err := s.assignable(ctx, a, roleID)
		if err != nil {
			return err
		}
		if err := s.notYetMember(ctx, teamID, email); err != nil {
			return err
		}
		pending, err := s.o.Repository.PendingInvitation(ctx, teamID, email)
		switch {
		case err == nil && pending.Open():
			return alreadyInvited()
		case err == nil:
			// It ran out. A new one takes its place.
			if _, err := s.o.Repository.Answer(ctx, pending.ID, InvitationCancelled); err != nil {
				return err
			}
		case !errors.Is(err, ErrNotFound):
			return err
		}
		if err := s.seat(ctx, teamID, "", true); err != nil {
			return err
		}
		if err := s.maySend(ctx, a.userID, email); err != nil {
			return err
		}
		days := input.Days
		if days == 0 {
			days = invitationDays(a.team)
		}
		token, err := secrets.NewToken()
		if err != nil {
			return err
		}
		invitation := Invitation{
			ID: id, TeamID: teamID, Email: email, RoleID: &role.ID, InvitedBy: &a.userID,
			ExpiresAt: time.Now().Add(time.Duration(days) * 24 * time.Hour),
		}
		if err := s.o.Repository.InsertInvitation(ctx, invitation, secrets.HashToken(token)); errors.Is(err, ErrInvited) {
			return alreadyInvited()
		} else if err != nil {
			return err
		}
		if err := s.record(ctx, "team.member_invited", teamID, "invitation", id, map[string]any{"roleId": role.ID}); err != nil {
			return err
		}
		return s.send(ctx, a, invitation, role, token, days)
	})
	return id, err
}

func alreadyInvited() error {
	return httpx.Conflict("This address already has an invitation. Send it again instead.")
}

// notYetMember refuses an address whose account is in the team.
func (s *Service) notYetMember(ctx context.Context, teamID uuid.UUID, email string) error {
	account, err := s.o.Accounts.FindByEmail(ctx, email)
	if errors.Is(err, users.ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	member, err := s.o.Repository.MemberOfUser(ctx, teamID, account.ID)
	switch {
	case errors.Is(err, ErrNotFound) || (err == nil && member.Status == MemberRemoved):
		return nil
	case err != nil:
		return err
	case member.Status == MemberSuspended:
		return httpx.Conflict("This person is in the team, suspended. Reactivate them instead.")
	}
	return httpx.Conflict("This person is already in the team.")
}

// maySend keeps invitations from being used to fill someone's inbox.
func (s *Service) maySend(ctx context.Context, sender uuid.UUID, email string) error {
	if err := s.limit(ctx, limitInvitesBySender, sender.String()); err != nil {
		return err
	}
	return s.limit(ctx, limitInvitesToAddress, hashed(email))
}

func (s *Service) send(ctx context.Context, a acting, invitation Invitation, role rbac.TeamRole, token string, days int) error {
	sender, err := s.o.Accounts.Get(ctx, a.userID)
	if err != nil {
		return err
	}
	if err := s.o.Messages.Send(ctx, notifications.Message{
		Channel: notifications.Email, To: invitation.Email, Event: notifications.TeamInvitation, ExpiresAt: invitation.ExpiresAt,
		Data: map[string]string{
			"Inviter": sender.DisplayName, "Team": a.team.Name, "Role": role.Name, "Days": strconv.Itoa(days),
			"Link": s.o.AppOrigin + "/team-invitation#token=" + token,
		},
	}); err != nil {
		return err
	}
	// Someone who has shown the address is theirs also finds the invitation in the application.
	invitee, err := s.o.Accounts.FindByEmail(ctx, invitation.Email)
	if errors.Is(err, users.ErrNotFound) {
		return nil
	}
	if err != nil || invitee.Status != users.Active || invitee.EmailVerifiedAt == nil {
		return err
	}
	return s.tell(ctx, invitee.ID, notifications.TeamInvitationReceived, a.team, "/settings/teams",
		map[string]string{"Inviter": sender.DisplayName, "Role": role.Name})
}

// pending returns an invitation of the team that is still to be answered, expired ones included.
func (s *Service) pending(ctx context.Context, teamID, invitationID uuid.UUID) (Invitation, error) {
	invitation, err := s.o.Repository.Invitation(ctx, teamID, invitationID)
	if errors.Is(err, ErrNotFound) {
		return invitation, httpx.NotFound()
	}
	if err == nil && invitation.Status != InvitationPending {
		return invitation, httpx.Conflict("This invitation has been answered or cancelled.")
	}
	return invitation, err
}

// Resend sends a pending or expired invitation again with a new link, which replaces the old one.
func (s *Service) Resend(ctx context.Context, teamID, invitationID uuid.UUID) error {
	return s.change(ctx, teamID, InviteMembers, func(ctx context.Context, a acting) error {
		invitation, err := s.pending(ctx, teamID, invitationID)
		if err != nil {
			return err
		}
		// Sending it again is giving the role, so it asks the same of the sender as inviting does.
		role, err := s.assignable(ctx, a, *invitation.RoleID)
		if err != nil {
			var refusal *httpx.Error
			if errors.As(err, &refusal) {
				return httpx.New(403, httpx.CodeForbidden, refusal.Message)
			}
			return err
		}
		if err := s.notYetMember(ctx, teamID, invitation.Email); err != nil {
			return err
		}
		if wait := ResendWait - time.Since(invitation.LastSentAt); wait > 0 {
			return httpx.TooMany(wait)
		}
		// One that ran out holds no seat any more, so sending it again asks for one.
		if !invitation.Open() {
			if err := s.seat(ctx, teamID, "", true); err != nil {
				return err
			}
		}
		if err := s.maySend(ctx, a.userID, invitation.Email); err != nil {
			return err
		}
		token, err := secrets.NewToken()
		if err != nil {
			return err
		}
		days := invitationDays(a.team)
		invitation.ExpiresAt, invitation.InvitedBy = time.Now().Add(time.Duration(days)*24*time.Hour), &a.userID
		if err := s.o.Repository.Renew(ctx, invitationID, secrets.HashToken(token), a.userID, invitation.ExpiresAt); err != nil {
			return err
		}
		if err := s.record(ctx, "team.invitation_resent", teamID, "invitation", invitationID, nil); err != nil {
			return err
		}
		return s.send(ctx, a, invitation, role, token, days)
	})
}

// Cancel withdraws an invitation. Its link stops working.
func (s *Service) Cancel(ctx context.Context, teamID, invitationID uuid.UUID) error {
	return s.change(ctx, teamID, InviteMembers, func(ctx context.Context, a acting) error {
		if _, err := s.pending(ctx, teamID, invitationID); err != nil {
			return err
		}
		if _, err := s.o.Repository.Answer(ctx, invitationID, InvitationCancelled); err != nil {
			return err
		}
		return s.record(ctx, "team.invitation_cancelled", teamID, "invitation", invitationID, nil)
	})
}

// Offer is what an invitation's link shows to whoever holds it.
type Offer struct {
	Invitation Invitation
	Team       Team
	RoleName   string
	// InvitedName is who sent it.
	InvitedName string
}

func spentInvitation() error {
	return httpx.Expired("This invitation has expired, was withdrawn or was already used. Ask for a new one.")
}

// find reads an invitation and its team, and with hold keeps the team until the transaction ends.
func (s *Service) find(ctx context.Context, read func(context.Context) (Invitation, error), hold bool) (Invitation, Team, error) {
	invitation, err := read(ctx)
	if errors.Is(err, ErrNotFound) {
		return invitation, Team{}, spentInvitation()
	}
	if err != nil {
		return invitation, Team{}, err
	}
	get := s.o.Repository.Get
	if hold {
		get = s.o.Repository.Lock
	}
	team, err := get(ctx, invitation.TeamID)
	if errors.Is(err, ErrNotFound) {
		return invitation, team, spentInvitation()
	}
	if err != nil {
		return invitation, team, err
	}
	if hold {
		// Asked again now that the team is held: it may have been answered while we waited.
		if invitation, err = read(ctx); errors.Is(err, ErrNotFound) {
			return invitation, team, spentInvitation()
		}
	}
	return invitation, team, err
}

// stands returns what an invitation offers, if it can still be accepted: pending and in time, to a team in use, from
// someone who may still invite to that role. Otherwise a person removed or demoted could be let back in, or let others
// in, by a link sent while they could.
func (s *Service) stands(ctx context.Context, invitation Invitation, team Team) (Offer, error) {
	if !invitation.Open() || team.ArchivedAt != nil || invitation.RoleID == nil || invitation.InvitedBy == nil {
		return Offer{}, spentInvitation()
	}
	role, err := s.o.Roles.FindTeamRole(ctx, team.ID, *invitation.RoleID)
	if errors.Is(err, rbac.ErrRoleNotFound) {
		return Offer{}, spentInvitation()
	}
	if err != nil {
		return Offer{}, err
	}
	held, err := s.o.Roles.TeamPermissions(ctx, *invitation.InvitedBy, team.ID)
	if errors.Is(err, rbac.ErrNotMember) {
		return Offer{}, spentInvitation()
	}
	if err != nil {
		return Offer{}, err
	}
	if set := rbac.NewSet(held); role.IsLocked || !set.Has(InviteMembers) || !set.Covers(role.Permissions) {
		return Offer{}, spentInvitation()
	}
	sender, err := s.o.Accounts.Get(ctx, *invitation.InvitedBy)
	if err != nil {
		return Offer{}, err
	}
	return Offer{Invitation: invitation, Team: team, RoleName: role.Name, InvitedName: sender.DisplayName}, nil
}

// offer returns what a link's token offers.
func (s *Service) offer(ctx context.Context, token string, hold bool) (Offer, error) {
	hash := secrets.HashToken(token)
	invitation, team, err := s.find(ctx, func(ctx context.Context) (Invitation, error) {
		return s.o.Repository.InvitationByToken(ctx, hash)
	}, hold)
	if err != nil {
		return Offer{}, err
	}
	return s.stands(ctx, invitation, team)
}

func (s *Service) limitLinks(ctx context.Context) error {
	return s.limit(ctx, limitInvitationLinks, requestmeta.From(ctx).Network())
}

// Look shows what a link offers, without answering it.
func (s *Service) Look(ctx context.Context, token string) (Offer, error) {
	if err := s.limitLinks(ctx); err != nil {
		return Offer{}, err
	}
	return s.offer(ctx, token, false)
}

// Claim is Look for someone about to accept: the team is held until the transaction ends. It must run in one.
func (s *Service) Claim(ctx context.Context, token string) (Offer, error) {
	if err := s.limitLinks(ctx); err != nil {
		return Offer{}, err
	}
	return s.offer(ctx, token, true)
}

// Accept joins the signed-in person to the team that invited their address, which they must have shown to be theirs.
func (s *Service) Accept(ctx context.Context, token string) (Team, error) {
	account, err := s.signedInAccount(ctx)
	if err != nil {
		return Team{}, err
	}
	var team Team
	err = s.o.TX.InTx(ctx, func(ctx context.Context) error {
		offer, err := s.Claim(ctx, token)
		if err != nil {
			return err
		}
		team = offer.Team
		if account.Email == nil || !strings.EqualFold(*account.Email, offer.Invitation.Email) {
			return httpx.New(403, httpx.CodeForbidden,
				"This invitation was sent to "+offer.Invitation.Email+". Sign in with that address to accept it.")
		}
		if account.EmailVerifiedAt == nil {
			return httpx.New(403, httpx.CodeEmailUnverified, "Confirm your email address first, then accept the invitation.")
		}
		return s.join(ctx, offer, account)
	})
	return team, err
}

func (s *Service) signedInAccount(ctx context.Context) (users.Account, error) {
	who, ok := principal.From(ctx)
	if !ok {
		return users.Account{}, httpx.Unauthorized()
	}
	account, err := s.o.Accounts.Get(ctx, who.UserID)
	if errors.Is(err, users.ErrNotFound) || (err == nil && account.Status != users.Active) {
		return users.Account{}, httpx.Unauthorized()
	}
	return account, err
}

// join takes an accepted offer: the person is in the team, the invitation is used up and its sender is told. The team
// must be held.
func (s *Service) join(ctx context.Context, offer Offer, account users.Account) error {
	team := offer.Team
	// The invitation held a seat. The plan may allow fewer now than when it was sent.
	before, err := s.o.Repository.MemberOfUser(ctx, team.ID, account.ID)
	switch {
	case errors.Is(err, ErrNotFound) || (err == nil && before.Status == MemberRemoved):
		if err := s.seat(ctx, team.ID, "", false); err != nil {
			return err
		}
	case err != nil:
		return err
	}
	_, err = s.admit(ctx, team.ID, account.ID, *offer.Invitation.RoleID, offer.Invitation.InvitedBy)
	if errors.Is(err, ErrAlreadyMember) {
		member, err := s.o.Repository.MemberOfUser(ctx, team.ID, account.ID)
		if err != nil {
			return err
		}
		if member.Status == MemberSuspended {
			return httpx.New(403, httpx.CodeForbidden, "Your membership of this team is suspended. Ask someone who manages it.")
		}
		// Already in: the invitation is used up and their role stays as it is.
	} else if err != nil {
		return err
	}
	if _, err := s.o.Repository.Answer(ctx, offer.Invitation.ID, InvitationAccepted); err != nil {
		return err
	}
	if err := s.record(ctx, "team.invitation_accepted", team.ID, "invitation", offer.Invitation.ID, nil); err != nil {
		return err
	}
	return s.tell(ctx, *offer.Invitation.InvitedBy, notifications.TeamInvitationAccepted, team,
		"/teams/"+team.ID.String()+"/members", map[string]string{"Member": account.DisplayName})
}

// decline settles an offer the other way. The team must be held.
func (s *Service) decline(ctx context.Context, offer Offer) error {
	if _, err := s.o.Repository.Answer(ctx, offer.Invitation.ID, InvitationRejected); err != nil {
		return err
	}
	return s.record(ctx, "team.invitation_rejected", offer.Team.ID, "invitation", offer.Invitation.ID, nil)
}

// Reject declines an invitation. Holding the link is enough.
func (s *Service) Reject(ctx context.Context, token string) error {
	return s.o.TX.InTx(ctx, func(ctx context.Context) error {
		offer, err := s.Claim(ctx, token)
		if err != nil {
			return err
		}
		return s.decline(ctx, offer)
	})
}

// MyInvitations returns the invitations waiting for the signed-in person's address, if it is shown to be theirs.
func (s *Service) MyInvitations(ctx context.Context) ([]Offer, error) {
	account, err := s.signedInAccount(ctx)
	if err != nil || account.Email == nil || account.EmailVerifiedAt == nil {
		return nil, err
	}
	pending, err := s.o.Repository.InvitationsTo(ctx, lower(*account.Email))
	if err != nil {
		return nil, err
	}
	var out []Offer
	for _, invitation := range pending {
		team, err := s.o.Repository.Get(ctx, invitation.TeamID)
		if errors.Is(err, ErrNotFound) {
			continue
		}
		if err != nil {
			return nil, err
		}
		offer, err := s.stands(ctx, invitation, team)
		var spent *httpx.Error
		if errors.As(err, &spent) && spent.Code == httpx.CodeExpired {
			continue
		}
		if err != nil {
			return nil, err
		}
		out = append(out, offer)
	}
	return out, nil
}

// AnswerMine accepts or declines, from within the application, an invitation to the signed-in person's address.
// Anyone else is told there is no such invitation.
func (s *Service) AnswerMine(ctx context.Context, invitationID uuid.UUID, accept bool) (Team, error) {
	account, err := s.signedInAccount(ctx)
	if err != nil {
		return Team{}, err
	}
	var team Team
	err = s.o.TX.InTx(ctx, func(ctx context.Context) error {
		read := func(ctx context.Context) (Invitation, error) {
			invitation, err := s.o.Repository.AnyInvitation(ctx, invitationID)
			if err == nil && (account.Email == nil || account.EmailVerifiedAt == nil || !strings.EqualFold(*account.Email, invitation.Email)) {
				return Invitation{}, ErrNotFound
			}
			return invitation, err
		}
		if _, err := read(ctx); errors.Is(err, ErrNotFound) {
			return httpx.NotFound()
		}
		invitation, found, err := s.find(ctx, read, true)
		if err != nil {
			return err
		}
		offer, err := s.stands(ctx, invitation, found)
		if err != nil {
			return err
		}
		team = offer.Team
		if !accept {
			return s.decline(ctx, offer)
		}
		return s.join(ctx, offer, account)
	})
	return team, err
}

// hashed keeps an address out of Redis key names.
func hashed(email string) string { return hex.EncodeToString(secrets.HashToken(email)) }
