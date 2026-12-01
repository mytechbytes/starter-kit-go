package admin

// The first administrator, and the way back in when nobody who can do everything can sign in. Only someone who can run
// the program on the server reaches this: no address of the API does, and nothing here asks who is acting.

import (
	"context"
	"errors"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"

	"starterkit/internal/modules/audit"
	"starterkit/internal/modules/notifications"
	"starterkit/internal/modules/users"
)

// fullAccessRole is the built-in role that holds everything. It says which role to give, never what anyone may do.
const fullAccessRole = "super_admin"

// Appointment is what Appoint did.
type Appointment string

const (
	// AppointedByInvitation means an invitation was sent: the person chooses a password by following it.
	AppointedByInvitation Appointment = "invited"
	// AppointedNow means an account in use was given the role.
	AppointedNow Appointment = "promoted"
)

// Appoint makes the person at an address an administrator with every permission. An account is given the role only if
// its address has been shown to be its owner's: where confirming addresses is switched off, someone could otherwise
// register another's address beforehand and be handed the platform. name is needed for a new account.
func (p *People) Appoint(ctx context.Context, email, name string) (Appointment, error) {
	email, err := users.NormalizeEmail(email)
	if err != nil {
		return "", errors.New("that is not an email address")
	}
	name = strings.TrimSpace(name)
	var done Appointment
	err = p.TX.InTx(ctx, func(ctx context.Context) error {
		// Holds access still while it changes.
		if _, err := p.Access.IsLastAdministrator(ctx, uuid.Nil); err != nil {
			return err
		}
		role, err := p.Access.RoleByKey(ctx, fullAccessRole)
		if err != nil {
			return err
		}
		account, err := p.Accounts.FindByEmail(ctx, email)
		found := err == nil
		if err != nil && !errors.Is(err, users.ErrNotFound) {
			return err
		}
		// A registration nobody confirmed has no owner: it gives way.
		if found && account.Status == users.Pending {
			if err := p.Accounts.DiscardPending(ctx, account.ID); err != nil {
				return err
			}
			found = false
		}
		switch {
		case !found:
			if n := utf8.RuneCountInString(name); n == 0 || n > 80 {
				return errors.New("there is no account at this address: give the person's name as well, of at most 80 characters")
			}
			first, last, _ := strings.Cut(name, " ")
			input := users.NewAccount{
				Email: email, Status: users.Invited, DisplayName: name, FirstName: first, LastName: strings.TrimSpace(last),
			}
			if input.Timezone, input.Language, err = p.Defaults.Regional(ctx); err != nil {
				return err
			}
			if account, err = p.Accounts.Create(ctx, input); err != nil {
				return err
			}
			done = AppointedByInvitation
		case account.Status == users.Invited:
			done = AppointedByInvitation
		case account.Status != users.Active:
			return errors.New("this account is " + string(account.Status) + ": it is not given the role as it is")
		case account.EmailVerifiedAt == nil:
			return errors.New("this account's address has never been confirmed, so it may not be its owner's: confirm it first")
		default:
			done = AppointedNow
		}
		if err := p.Access.AssignPlatformRole(ctx, account.ID, role.ID, nil); err != nil {
			return err
		}
		if err := p.Auditor.Record(ctx, audit.Entry{
			Category: audit.Admin, Action: "user.made_administrator", TargetType: "user", TargetID: &account.ID,
			Metadata: map[string]any{"by": "server command"},
		}); err != nil {
			return err
		}
		if done == AppointedByInvitation {
			return p.Credentials.Invite(ctx, account, uuid.Nil)
		}
		return p.Notices.Notify(ctx, notifications.Notice{
			Event: notifications.PlatformRoleChanged, UserID: account.ID, Path: "/dashboard",
			Data: map[string]string{"Role": role.Name},
		})
	})
	return done, err
}
