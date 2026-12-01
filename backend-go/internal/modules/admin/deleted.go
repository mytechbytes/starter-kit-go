package admin

// Accounts that were deleted: bringing one back, or erasing what says whose it was.

import (
	"context"
	"errors"

	"github.com/google/uuid"

	"starterkit/internal/modules/users"
	"starterkit/internal/platform/httpx"
)

// deleted runs a change to a deleted account, with the same reach as over any account: nobody acts on one that could
// do more than they can.
func (p *People) deleted(ctx context.Context, id uuid.UUID, change func(context.Context, standing, users.Account) error) error {
	return p.TX.InTx(ctx, func(ctx context.Context) error {
		// Holds access still while roles are looked at.
		if _, err := p.Access.IsLastAdministrator(ctx, uuid.Nil); err != nil {
			return err
		}
		s, err := p.acting(ctx, DeleteUsers)
		if err != nil {
			return err
		}
		account, err := p.Accounts.LockDeleted(ctx, id)
		if errors.Is(err, users.ErrNotFound) {
			return httpx.NotFound()
		}
		if err != nil {
			return err
		}
		theirs, err := p.Access.HeldBy(ctx, id)
		if err != nil {
			return err
		}
		if !s.held.Reaches(theirs) {
			return refused("This person can do more than you can, so you cannot change their account.")
		}
		return change(ctx, s, account)
	})
}

// Restore brings a deleted account back. Its teams are not brought back with it, and its password went when it was
// deleted: someone with an address is invited to choose a new one. A suspended or deactivated account stays so.
func (p *People) Restore(ctx context.Context, id uuid.UUID) error {
	return p.deleted(ctx, id, func(ctx context.Context, s standing, account users.Account) error {
		if account.Status == users.Pending {
			return httpx.Conflict("This registration was never confirmed, so there is nothing to bring back. It can be erased.")
		}
		if account.Status == users.Active && account.Email != nil {
			account.Status = users.Invited
		}
		// A role that was deleted since is replaced by the one everyone who joins gets.
		if _, found, err := p.Access.PlatformRole(ctx, id); err != nil {
			return err
		} else if !found {
			roleID, err := p.Defaults.DefaultPlatformRole(ctx)
			if err != nil {
				return err
			}
			if _, err := p.grantable(ctx, s, roleID); err != nil {
				return err
			}
			if err := p.Access.AssignPlatformRole(ctx, id, roleID, &s.id); err != nil {
				return err
			}
		}
		switch err := p.Accounts.Restore(ctx, id, account.Status); {
		case errors.Is(err, users.ErrEmailTaken):
			return httpx.Conflict("Another account now uses this address.")
		case errors.Is(err, users.ErrPhoneTaken):
			return httpx.Conflict("Another account now uses this mobile number.")
		case err != nil:
			return err
		}
		return p.Credentials.Reopen(ctx, account, s.id)
	})
}

// Erase removes for good what says whose a deleted account was. It cannot be undone, so the caller shows again who
// they are.
func (p *People) Erase(ctx context.Context, id uuid.UUID, currentPassword string) error {
	if err := p.Credentials.ConfirmIdentity(ctx, currentPassword); err != nil {
		return err
	}
	return p.deleted(ctx, id, func(ctx context.Context, _ standing, account users.Account) error {
		if err := p.Credentials.Forget(ctx, account); err != nil {
			return err
		}
		return p.Accounts.EraseDeleted(ctx, id)
	})
}
