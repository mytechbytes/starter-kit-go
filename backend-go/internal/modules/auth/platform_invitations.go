package auth

// An account an administrator makes: the invitation by which its person takes it up, and the other messages and
// removals administration asks of this module. Nothing here asks who is acting: the admin module does, before calling.

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"starterkit/internal/modules/notifications"
	"starterkit/internal/modules/security"
	"starterkit/internal/modules/users"
	"starterkit/internal/platform/httpx"
	"starterkit/internal/platform/secrets"
)

// invitationDays is how long an invitation to the application can be taken up.
const invitationDays = 7

// Kinds of message counted apart from those a person asks for themself.
const mailInvitation = "invitation"

// mayMail counts a message an administrator causes to an address, and refuses beyond the limit.
func (s *Service) mayMail(ctx context.Context, kind, email string) error {
	allowed, wait, err := s.o.Limiter.Hit(ctx, limitMailToAddress, s.subject(kind, strings.ToLower(email)))
	if err != nil {
		return err
	}
	if !allowed {
		return httpx.TooMany(wait)
	}
	return nil
}

// Invite sends an invited account's person a link to take it up, replacing any sent before. It must run in a
// transaction. An inviter of uuid.Nil means whoever runs the server: the message then names the workspace.
func (s *Service) Invite(ctx context.Context, account users.Account, inviter uuid.UUID) error {
	if account.Status != users.Invited || account.Email == nil {
		return httpx.Conflict("This account is not waiting for an invitation.")
	}
	if err := s.mayMail(ctx, mailInvitation, *account.Email); err != nil {
		return err
	}
	from, by, err := s.inviter(ctx, inviter)
	if err != nil {
		return err
	}
	role, _, err := s.o.Roles.PlatformRole(ctx, account.ID)
	if err != nil {
		return err
	}
	token, err := secrets.NewToken()
	if err != nil {
		return err
	}
	id, err := uuid.NewV7()
	if err != nil {
		return err
	}
	if err := s.o.Repository.EndInvitations(ctx, account.ID); err != nil {
		return err
	}
	expires := time.Now().AddDate(0, 0, invitationDays)
	invitation := Invitation{ID: id, UserID: account.ID, InvitedBy: by}
	if err := s.o.Repository.AddInvitation(ctx, invitation, secrets.HashToken(token), expires); err != nil {
		return err
	}
	if err := s.auditSecurity(ctx, "user.invited", account.ID, nil); err != nil {
		return err
	}
	return s.mail(ctx, *account.Email, &account.ID, notifications.AccountInvitation, map[string]string{
		"Name": account.DisplayName, "Inviter": from, "Role": role.Name, "Days": strconv.Itoa(invitationDays),
		"Link": s.link("/accept-invitation", token),
	}, time.Until(expires))
}

// inviter is who an invitation says it is from, and whom it records.
func (s *Service) inviter(ctx context.Context, id uuid.UUID) (string, *uuid.UUID, error) {
	if id == uuid.Nil {
		name, err := s.o.Settings.WorkspaceName(ctx)
		return name, nil, err
	}
	account, err := s.o.Accounts.Get(ctx, id)
	return account.DisplayName, &id, err
}

// InvitationOffer is what an invitation's link offers.
type InvitationOffer struct {
	Email    string `json:"email"`
	Name     string `json:"name"`
	RoleName string `json:"roleName"`
}

func (s *Service) invitation(ctx context.Context, token string) (Invitation, users.Account, error) {
	if err := s.limit(ctx, limitLinks, caller(ctx)); err != nil {
		return Invitation{}, users.Account{}, err
	}
	invitation, err := s.o.Repository.FindInvitation(ctx, secrets.HashToken(token))
	if errors.Is(err, ErrNotFound) {
		return Invitation{}, users.Account{}, spentLink()
	}
	if err != nil {
		return Invitation{}, users.Account{}, err
	}
	account, err := s.o.Accounts.Get(ctx, invitation.UserID)
	if notFound(err) || (err == nil && (account.Status != users.Invited || account.Email == nil)) {
		return Invitation{}, users.Account{}, spentLink()
	}
	return invitation, account, err
}

// CheckInvitation reports whom a link invites.
func (s *Service) CheckInvitation(ctx context.Context, token string) (InvitationOffer, error) {
	_, account, err := s.invitation(ctx, token)
	if err != nil {
		return InvitationOffer{}, err
	}
	role, _, err := s.o.Roles.PlatformRole(ctx, account.ID)
	if err != nil {
		return InvitationOffer{}, err
	}
	return InvitationOffer{Email: *account.Email, Name: account.DisplayName, RoleName: role.Name}, nil
}

// AcceptInvitation takes up an invited account with a name and a password, and signs its person in. Registration being
// closed does not stop it: an administrator asked for this person.
func (s *Service) AcceptInvitation(ctx context.Context, token, name, password string, acceptTerms bool) (Result, error) {
	problems := map[string]string{}
	name = strings.TrimSpace(name)
	if n := utf8.RuneCountInString(name); n == 0 || n > 80 {
		problems["name"] = "Enter your name, of at most 80 characters."
	}
	if err := ValidPassword(password); err != nil {
		problems["password"] = "Use 8 to 128 characters."
	}
	if !acceptTerms {
		problems["acceptTerms"] = "Accept the terms and the privacy policy to continue."
	}
	if len(problems) > 0 {
		return Result{}, httpx.Invalid(problems)
	}
	invitation, account, err := s.invitation(ctx, token)
	if err != nil {
		return Result{}, err
	}
	hash, err := s.o.Passwords.Hash(password)
	if err != nil {
		return Result{}, err
	}
	err = s.o.TX.InTx(ctx, func(ctx context.Context) error {
		ctx = as(ctx, account.ID)
		open, err := s.o.Repository.UseInvitation(ctx, invitation.ID)
		if err != nil {
			return err
		}
		if !open {
			return spentLink()
		}
		if err := s.o.Accounts.AcceptInvitation(ctx, account.ID, name); notFound(err) {
			return spentLink()
		} else if err != nil {
			return err
		}
		if err := s.o.Passwords.Store(ctx, account.ID, hash); err != nil {
			return err
		}
		if err := s.consent(ctx, account.ID); err != nil {
			return err
		}
		account.Status, account.DisplayName = users.Active, name
		return s.welcome(ctx, account)
	})
	if err != nil {
		return Result{}, err
	}
	return s.completeSignIn(ctx, account, security.Password, false, *account.Email, "")
}

// SendPasswordReset emails an account's person a link to choose a new password. Whoever asked for it learns nothing
// of the password. It must run in a transaction.
func (s *Service) SendPasswordReset(ctx context.Context, account users.Account) error {
	if account.Status != users.Active || account.Email == nil {
		return httpx.Conflict("A link can be sent only to an active account with an email address.")
	}
	if err := s.mayMail(ctx, mailReset, *account.Email); err != nil {
		return err
	}
	if err := s.auditSecurity(ctx, "user.password_reset_sent", account.ID, nil); err != nil {
		return err
	}
	return s.sendReset(ctx, account)
}

// SendConfirmation sends the confirmation of a registration that is waiting once more. It must run in a transaction.
func (s *Service) SendConfirmation(ctx context.Context, account users.Account) error {
	if account.Status != users.Pending || account.Email == nil {
		return httpx.Conflict("This account is not waiting to be confirmed.")
	}
	if err := s.mayMail(ctx, mailRegistration, *account.Email); err != nil {
		return err
	}
	return s.sendEmailLink(ctx, account, *account.Email, ForRegistration)
}

// ProposeEmail sends a link to an address an administrator gave for an account in use. The account keeps its address
// until its own person, signed in, follows the link: nobody can move an account to an address of their choosing.
func (s *Service) ProposeEmail(ctx context.Context, account users.Account, email string) error {
	return s.sendChange(ctx, account, email)
}

// EndLinks stops every link sent to an account from working. It must run in the transaction that closes the account.
func (s *Service) EndLinks(ctx context.Context, userID uuid.UUID) error {
	for _, purpose := range []Purpose{ForRegistration, ForAddress, ForChange, ForRecovery} {
		if err := s.o.Repository.EndEmailLinks(ctx, userID, purpose); err != nil {
			return err
		}
	}
	if err := s.o.Repository.EndResetLinks(ctx, userID); err != nil {
		return err
	}
	return s.o.Repository.EndInvitations(ctx, userID)
}

// Close removes everything an account being deleted could be signed in with.
func (s *Service) Close(ctx context.Context, userID uuid.UUID) error {
	if err := s.EndLinks(ctx, userID); err != nil {
		return err
	}
	if err := s.removeOtherWays(ctx, userID); err != nil {
		return err
	}
	if err := s.o.Repository.RemovePassword(ctx, userID); err != nil {
		return err
	}
	if err := s.o.Factors.Disable(ctx, userID); err != nil && !errors.Is(err, security.ErrFactorOff) {
		return err
	}
	return s.o.Sessions.EndAll(ctx, userID, security.ReasonAccount)
}
