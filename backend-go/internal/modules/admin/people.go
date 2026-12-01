package admin

// What administrators do with people's accounts.
//
// One rule runs through all of it: nobody changes the account of someone who can do more than they can, and nobody
// gives a role that can. It is asked again inside the transaction that makes the change, with changes to access
// waiting for one another.

import (
	"context"
	"errors"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"

	"starterkit/internal/modules/audit"
	"starterkit/internal/modules/auth"
	"starterkit/internal/modules/notifications"
	"starterkit/internal/modules/rbac"
	"starterkit/internal/modules/security"
	"starterkit/internal/modules/users"
	"starterkit/internal/platform/database"
	"starterkit/internal/platform/httpx"
	"starterkit/internal/shared/principal"
)

// What guards people's accounts.
const (
	ReadUsers   rbac.Permission = "platform:users.user.read"
	CreateUsers rbac.Permission = "platform:users.user.create"
	UpdateUsers rbac.Permission = "platform:users.user.update"
	DeleteUsers rbac.Permission = "platform:users.user.delete"
	// RecoverUsers is for helping someone who cannot sign in: it changes how their account is signed in to.
	RecoverUsers rbac.Permission = "platform:users.user.recover"
)

// MaxBulk is how many accounts one request may change.
const MaxBulk = 100

// Action is something done to an account.
type Action string

const (
	Activate      Action = "activate"
	Suspend       Action = "suspend"
	Deactivate    Action = "deactivate"
	Delete        Action = "delete"
	Invite        Action = "invite"         // sends the invitation again
	ResetPassword Action = "password-reset" // emails a link to choose a new password
	Confirmation  Action = "confirmation"   // sends the confirmation of a registration again
	SignOut       Action = "sign-out"       // ends every sign-in
)

// BulkActions are those that may be done to several accounts at once.
var BulkActions = []Action{Activate, Suspend, Deactivate, Delete, Invite}

// Needs is the permission an action asks for.
func (a Action) Needs() rbac.Permission {
	if a == Delete {
		return DeleteUsers
	}
	return UpdateUsers
}

// Accounts is what administration needs of users.
type Accounts interface {
	Create(context.Context, users.NewAccount) (users.Account, error)
	Get(context.Context, uuid.UUID) (users.Account, error)
	FindByEmail(context.Context, string) (users.Account, error)
	Profile(context.Context, uuid.UUID) (users.Profile, error)
	Edit(context.Context, uuid.UUID, users.Edit) error
	SetInvitedEmail(context.Context, uuid.UUID, string) error
	SetStatus(ctx context.Context, id uuid.UUID, to users.Status, from ...users.Status) error
	SoftDelete(context.Context, uuid.UUID) error
	DiscardPending(context.Context, uuid.UUID) error
	LockDeleted(context.Context, uuid.UUID) (users.Account, error)
	Restore(context.Context, uuid.UUID, users.Status) error
	EraseDeleted(context.Context, uuid.UUID) error
}

// Access is what administration needs of authorization.
type Access interface {
	PlatformPermissions(context.Context, uuid.UUID) ([]rbac.Permission, error)
	PlatformRole(context.Context, uuid.UUID) (rbac.Role, bool, error)
	HeldBy(context.Context, uuid.UUID) ([]rbac.Permission, error)
	AssignPlatformRole(ctx context.Context, userID, roleID uuid.UUID, by *uuid.UUID) error
	RoleByKey(context.Context, string) (rbac.Role, error)
	// IsLastAdministrator also makes changes to access wait for each other until the transaction ends.
	IsLastAdministrator(context.Context, uuid.UUID) (bool, error)
}

// Credentials is what administration needs of signing in.
type Credentials interface {
	Invite(ctx context.Context, account users.Account, inviter uuid.UUID) error
	SendPasswordReset(context.Context, users.Account) error
	SendConfirmation(context.Context, users.Account) error
	ProposeEmail(context.Context, users.Account, string) error
	EndLinks(context.Context, uuid.UUID) error
	Close(context.Context, uuid.UUID) error
	// ConfirmIdentity asks the caller to show again that they are who is signed in.
	ConfirmIdentity(ctx context.Context, currentPassword string) error
	StartRecovery(ctx context.Context, account users.Account, email string) error
	Reopen(ctx context.Context, account users.Account, by uuid.UUID) error
	Forget(context.Context, users.Account) error
	Connections(context.Context, uuid.UUID) ([]auth.Connection, error)
	Consents(context.Context, uuid.UUID) ([]auth.Consent, error)
}

// Sessions is what administration needs of sign-ins.
type Sessions interface {
	Sessions(context.Context, uuid.UUID) ([]security.Session, error)
	EndAll(ctx context.Context, userID uuid.UUID, reason string) error
	StartSupport(ctx context.Context, userID uuid.UUID) (security.Tokens, error)
}

// SecondStep is what administration needs of two-step verification.
type SecondStep interface {
	Status(context.Context, uuid.UUID) (security.FactorStatus, error)
	Disable(context.Context, uuid.UUID) error
}

// Memberships is what administration needs of teams.
type Memberships interface {
	OwnedWithOthers(context.Context, uuid.UUID) ([]string, error)
	LeaveAll(context.Context, uuid.UUID) error
}

// Notices tells people things.
type Notices interface {
	Notify(context.Context, notifications.Notice) error
}

// NewAccounts says what a new account starts with.
type NewAccounts interface {
	DefaultPlatformRole(context.Context) (uuid.UUID, error)
	Regional(context.Context) (timezone, language string, err error)
}

// People holds the rules for administering accounts.
type People struct {
	TX          database.Transactor
	Accounts    Accounts
	Access      Access
	Roles       Roles
	Credentials Credentials
	Sessions    Sessions
	SecondStep  SecondStep
	Teams       Memberships
	Notices     Notices
	Defaults    NewAccounts
	Auditor     Auditor
	Reader      Reader
}

func refused(message string) error { return httpx.New(403, httpx.CodeForbidden, message) }

// standing is the one acting, as things are inside the transaction.
type standing struct {
	id   uuid.UUID
	held rbac.Set
}

// acting asks, inside a transaction, whether the caller may still do this at all.
func (p *People) acting(ctx context.Context, needs rbac.Permission) (standing, error) {
	who, ok := principal.From(ctx)
	if !ok {
		return standing{}, httpx.Unauthorized()
	}
	held, err := p.Access.PlatformPermissions(ctx, who.UserID)
	if err != nil {
		return standing{}, err
	}
	s := standing{id: who.UserID, held: rbac.NewSet(held)}
	if !s.held.Has(needs) {
		return s, httpx.Forbidden()
	}
	return s, nil
}

// subject is an account about to be changed.
type subject struct {
	users.Account
	// last says that nobody else could manage access without it.
	last bool
}

// reach returns the caller and the account they mean to change, refusing one that can do more than they can.
func (p *People) reach(ctx context.Context, needs rbac.Permission, id uuid.UUID) (standing, subject, error) {
	// First, so that two changes to who holds access cannot pass each other.
	last, err := p.Access.IsLastAdministrator(ctx, id)
	if err != nil {
		return standing{}, subject{}, err
	}
	s, err := p.acting(ctx, needs)
	if err != nil {
		return s, subject{}, err
	}
	account, err := p.Accounts.Get(ctx, id)
	if errors.Is(err, users.ErrNotFound) {
		return s, subject{}, httpx.NotFound()
	}
	if err != nil {
		return s, subject{}, err
	}
	theirs, err := p.Access.HeldBy(ctx, id)
	if err != nil {
		return s, subject{}, err
	}
	if id != s.id && !s.held.Reaches(theirs) {
		return s, subject{}, refused("This person can do more than you can, so you cannot change their account.")
	}
	return s, subject{Account: account, last: last}, nil
}

// Manageable reports whether the caller may change an account: not their own, and not that of someone who can do more
// than they can. It only decides what screens offer; each change asks again.
func (p *People) Manageable(ctx context.Context, id uuid.UUID) (bool, error) {
	who, ok := principal.From(ctx)
	if !ok {
		return false, httpx.Unauthorized()
	}
	if who.UserID == id {
		return false, nil
	}
	held, err := p.Access.PlatformPermissions(ctx, who.UserID)
	if err != nil {
		return false, err
	}
	theirs, err := p.Access.HeldBy(ctx, id)
	if err != nil {
		return false, err
	}
	return rbac.NewSet(held).Reaches(theirs), nil
}

// Viewable reports whether the caller may view the application as this person. It only decides what screens offer.
func (p *People) Viewable(ctx context.Context, id uuid.UUID) (bool, error) {
	who, ok := principal.From(ctx)
	if !ok {
		return false, httpx.Unauthorized()
	}
	refusal, err := p.refusalToView(ctx, who.UserID, id)
	return refusal == "" && err == nil, err
}

// grantable returns a platform role the caller may give.
func (p *People) grantable(ctx context.Context, s standing, roleID uuid.UUID) (rbac.Definition, error) {
	role, err := p.Roles.Find(ctx, roleID)
	var refusal *httpx.Error
	switch {
	case errors.As(err, &refusal):
		return role, httpx.InvalidField("roleId", "Choose a role.")
	case err != nil:
		return role, err
	case role.Scope != rbac.Platform:
		return role, httpx.InvalidField("roleId", "Choose a platform role.")
	case !s.held.Reaches(role.Permissions):
		return role, httpx.InvalidField("roleId", "You can give only a role that does nothing you cannot do yourself.")
	}
	return role, nil
}

// NewPerson is someone an administrator adds.
type NewPerson struct {
	Name  string
	Email string
	// RoleID, if empty, is the installation's role for new accounts.
	RoleID uuid.UUID
}

// Add makes an account for someone and emails them an invitation to choose their password.
func (p *People) Add(ctx context.Context, person NewPerson) (uuid.UUID, error) {
	problems := map[string]string{}
	name := strings.TrimSpace(person.Name)
	if n := utf8.RuneCountInString(name); n == 0 || n > 80 {
		problems["name"] = "Enter a name of at most 80 characters."
	}
	email, err := users.NormalizeEmail(person.Email)
	if err != nil {
		problems["email"] = "Enter a valid email address."
	}
	if len(problems) > 0 {
		return uuid.Nil, httpx.Invalid(problems)
	}
	var id uuid.UUID
	err = p.TX.InTx(ctx, func(ctx context.Context) error {
		// Holds access still while the role is looked at.
		if _, err := p.Access.IsLastAdministrator(ctx, uuid.Nil); err != nil {
			return err
		}
		s, err := p.acting(ctx, CreateUsers)
		if err != nil {
			return err
		}
		roleID := person.RoleID
		if roleID == uuid.Nil {
			if roleID, err = p.Defaults.DefaultPlatformRole(ctx); err != nil {
				return err
			}
		}
		if _, err := p.grantable(ctx, s, roleID); err != nil {
			return err
		}
		first, last, _ := strings.Cut(name, " ")
		input := users.NewAccount{
			Email: email, Status: users.Invited, DisplayName: name, FirstName: first, LastName: strings.TrimSpace(last),
		}
		if input.Timezone, input.Language, err = p.Defaults.Regional(ctx); err != nil {
			return err
		}
		account, err := p.Accounts.Create(ctx, input)
		if errors.Is(err, users.ErrEmailTaken) {
			return httpx.InvalidField("email", "Another account uses this address.")
		}
		if err != nil {
			return err
		}
		id = account.ID
		if err := p.Access.AssignPlatformRole(ctx, id, roleID, &s.id); err != nil {
			return err
		}
		return p.Credentials.Invite(ctx, account, s.id)
	})
	return id, err
}

// Changes is an account's form as an administrator sends it: the whole of it.
type Changes struct {
	users.Edit
	Email  string
	RoleID uuid.UUID
}

// Update changes someone's details and role. An address given to an account in use takes effect once its person follows
// the link sent there; the result says whether such a link was sent.
func (p *People) Update(ctx context.Context, id uuid.UUID, changes Changes) (proposed bool, err error) {
	email := strings.TrimSpace(changes.Email)
	if email != "" {
		if email, err = users.NormalizeEmail(email); err != nil {
			return false, httpx.InvalidField("email", "Enter a valid email address.")
		}
	}
	err = p.TX.InTx(ctx, func(ctx context.Context) error {
		s, account, err := p.reach(ctx, UpdateUsers, id)
		if err != nil {
			return err
		}
		var invalid users.InvalidProfile
		if err := p.Accounts.Edit(ctx, id, changes.Edit); errors.As(err, &invalid) {
			return httpx.Invalid(invalid)
		} else if err != nil {
			return err
		}
		account.DisplayName = strings.TrimSpace(changes.DisplayName)

		role, found, err := p.Access.PlatformRole(ctx, id)
		if err != nil {
			return err
		}
		if changes.RoleID != uuid.Nil && (!found || role.ID != changes.RoleID) {
			if id == s.id {
				return httpx.InvalidField("roleId", "You cannot change your own role.")
			}
			next, err := p.grantable(ctx, s, changes.RoleID)
			if err != nil {
				return err
			}
			if account.last && !next.IsLocked {
				return httpx.Conflict("This is the only administrator. Make someone else one first.")
			}
			if err := p.Access.AssignPlatformRole(ctx, id, next.ID, &s.id); err != nil {
				return err
			}
			if err := p.record(ctx, "user.role_changed", id, map[string]any{"from": role.Name, "to": next.Name}); err != nil {
				return err
			}
			if account.Status == users.Active {
				if err := p.tell(ctx, account.Account, notifications.PlatformRoleChanged, map[string]string{"Role": next.Name}); err != nil {
					return err
				}
			}
		}

		current := ""
		if account.Email != nil {
			current = *account.Email
		}
		if strings.EqualFold(email, current) {
			return nil
		}
		switch {
		case email == "":
			return httpx.InvalidField("email", "An address cannot be taken away.")
		case id == s.id:
			return httpx.InvalidField("email", "Change your own address under Security.")
		case account.Status != users.Invited && account.Status != users.Active:
			return httpx.InvalidField("email", "The address of this account cannot be changed while it is "+string(account.Status)+".")
		}
		other, err := p.Accounts.FindByEmail(ctx, email)
		switch {
		case err == nil && other.ID != id && (other.Status != users.Pending || account.Status == users.Invited):
			return httpx.InvalidField("email", "Another account uses this address.")
		case err != nil && !errors.Is(err, users.ErrNotFound):
			return err
		}
		if account.Status == users.Invited {
			// Nothing signs in to it yet, so the address is simply corrected, and the invitation sent there instead.
			if err := p.Accounts.SetInvitedEmail(ctx, id, email); err != nil {
				if errors.Is(err, users.ErrEmailTaken) {
					return httpx.InvalidField("email", "Another account uses this address.")
				}
				return err
			}
			account.Email = &email
			return p.Credentials.Invite(ctx, account.Account, s.id)
		}
		proposed = true
		return p.Credentials.ProposeEmail(ctx, account.Account, email)
	})
	return proposed && err == nil, err
}

// Do carries out an action on accounts: on all of them, or none.
func (p *People) Do(ctx context.Context, action Action, ids []uuid.UUID) (int, error) {
	if len(ids) == 0 || len(ids) > MaxBulk {
		return 0, httpx.InvalidField("ids", "Choose from 1 to 100 accounts.")
	}
	done := 0
	err := p.TX.InTx(ctx, func(ctx context.Context) error {
		done = 0
		for _, id := range ids {
			if err := p.do(ctx, action, id); err != nil {
				// Which one stopped the rest.
				var refusal *httpx.Error
				if len(ids) > 1 && errors.As(err, &refusal) {
					if account, gone := p.Accounts.Get(ctx, id); gone == nil {
						named := *refusal
						named.Message = account.DisplayName + ": " + refusal.Message
						return &named
					}
				}
				return err
			}
			done++
		}
		return nil
	})
	if err != nil {
		return 0, err
	}
	return done, nil
}

func (p *People) do(ctx context.Context, action Action, id uuid.UUID) error {
	s, account, err := p.reach(ctx, action.Needs(), id)
	if err != nil {
		return err
	}
	if id == s.id {
		return refused("You cannot do this to your own account.")
	}
	// leaving refuses to shut out the only person who can manage access.
	leaving := func() error {
		if account.last {
			return httpx.Conflict("This is the only administrator. Make someone else one first.")
		}
		return nil
	}
	shut := func(to users.Status, from []users.Status, cannot, change string) error {
		if err := leaving(); err != nil {
			return err
		}
		if err := p.Accounts.SetStatus(ctx, id, to, from...); errors.Is(err, users.ErrNotFound) {
			return httpx.Conflict(cannot)
		} else if err != nil {
			return err
		}
		if err := p.Credentials.EndLinks(ctx, id); err != nil {
			return err
		}
		if err := p.Sessions.EndAll(ctx, id, security.ReasonAdministrator); err != nil {
			return err
		}
		return p.tell(ctx, account.Account, notifications.AccountDisabled, map[string]string{"Change": change})
	}
	switch action {
	case Activate:
		if err := p.Accounts.SetStatus(ctx, id, users.Active, users.Suspended, users.Deactivated); errors.Is(err, users.ErrNotFound) {
			return httpx.Conflict("Only a suspended or deactivated account can be activated.")
		} else if err != nil {
			return err
		}
		return p.tell(ctx, account.Account, notifications.AccountEnabled, nil)
	case Suspend:
		return shut(users.Suspended, []users.Status{users.Active}, "Only an active account can be suspended.", "suspended")
	case Deactivate:
		return shut(users.Deactivated, []users.Status{users.Active, users.Suspended},
			"Only an active or suspended account can be deactivated.", "deactivated")
	case Delete:
		if err := leaving(); err != nil {
			return err
		}
		owned, err := p.Teams.OwnedWithOthers(ctx, id)
		if err != nil {
			return err
		}
		if len(owned) > 0 {
			return httpx.Conflict("This person owns " + strings.Join(owned, ", ") + ", which others belong to. Hand it to someone else first.")
		}
		for _, step := range []func(context.Context, uuid.UUID) error{p.Teams.LeaveAll, p.Credentials.Close, p.Accounts.SoftDelete} {
			if err := step(ctx, id); err != nil {
				return err
			}
		}
		return nil
	case Invite:
		return p.Credentials.Invite(ctx, account.Account, s.id)
	case ResetPassword:
		return p.Credentials.SendPasswordReset(ctx, account.Account)
	case Confirmation:
		return p.Credentials.SendConfirmation(ctx, account.Account)
	case SignOut:
		if err := p.record(ctx, "user.signed_out", id, nil); err != nil {
			return err
		}
		return p.Sessions.EndAll(ctx, id, security.ReasonAdministrator)
	}
	return httpx.NotFound()
}

// helpSignIn runs a change to how someone else signs in. The caller shows again who they are, so that a session left
// open or taken over is not enough to take another account.
func (p *People) helpSignIn(ctx context.Context, id uuid.UUID, currentPassword string,
	change func(ctx context.Context, account users.Account) error) error {
	if who, ok := principal.From(ctx); ok && who.UserID == id {
		return refused("You cannot do this to your own account.")
	}
	// Before the transaction: checking a password is slow on purpose, and nothing should wait for it.
	if err := p.Credentials.ConfirmIdentity(ctx, currentPassword); err != nil {
		return err
	}
	return p.TX.InTx(ctx, func(ctx context.Context) error {
		_, account, err := p.reach(ctx, RecoverUsers, id)
		if err != nil {
			return err
		}
		return change(ctx, account.Account)
	})
}

// TurnOffSecondStep switches off two-step verification for someone who has lost both their app and their recovery
// codes. It signs them out everywhere and tells them.
func (p *People) TurnOffSecondStep(ctx context.Context, id uuid.UUID, currentPassword string) error {
	return p.helpSignIn(ctx, id, currentPassword, func(ctx context.Context, account users.Account) error {
		status, err := p.SecondStep.Status(ctx, id)
		if err != nil {
			return err
		}
		if !status.Enabled {
			return httpx.Conflict("Two-step verification is not on for this account.")
		}
		if err := p.SecondStep.Disable(ctx, id); err != nil {
			return err
		}
		if err := p.Sessions.EndAll(ctx, id, security.ReasonAdministrator); err != nil {
			return err
		}
		if err := p.record(ctx, "user.two_step_turned_off", id, nil); err != nil {
			return err
		}
		return p.tell(ctx, account, notifications.SecondStepRemoved, nil)
	})
}

// Recover starts moving the account of someone who cannot sign in to an address they can read. Nothing changes until
// the link sent there is followed and a new password chosen. The old address is told, and signing in there cancels it.
func (p *People) Recover(ctx context.Context, id uuid.UUID, email, currentPassword string) error {
	email, err := users.NormalizeEmail(email)
	if err != nil {
		return httpx.InvalidField("email", "Enter a valid email address.")
	}
	return p.helpSignIn(ctx, id, currentPassword, func(ctx context.Context, account users.Account) error {
		if account.Status != users.Active {
			return httpx.Conflict("Only an active account can be recovered.")
		}
		if account.Email != nil && strings.EqualFold(*account.Email, email) {
			return httpx.InvalidField("email", "This is their address already. A password reset can be sent to it.")
		}
		other, err := p.Accounts.FindByEmail(ctx, email)
		switch {
		case err == nil && other.ID != id && other.Status != users.Pending:
			return httpx.InvalidField("email", "Another account uses this address.")
		case err != nil && !errors.Is(err, users.ErrNotFound):
			return err
		}
		if err := p.record(ctx, "user.recovery_started", id, nil); err != nil {
			return err
		}
		return p.Credentials.StartRecovery(ctx, account, email)
	})
}

// tell tells an account's person about a change an administrator made.
func (p *People) tell(ctx context.Context, account users.Account, event notifications.Event, data map[string]string) error {
	return p.Notices.Notify(ctx, notifications.Notice{
		Event: event, UserID: account.ID, Data: data, Path: "/settings/security", NoEmail: account.Email == nil,
	})
}

func (p *People) record(ctx context.Context, action string, id uuid.UUID, metadata map[string]any) error {
	return p.Auditor.Record(ctx, audit.Entry{
		Category: audit.Admin, Action: action, TargetType: "user", TargetID: &id, Metadata: metadata,
	})
}
