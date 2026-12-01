package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"starterkit/internal/modules/users"
	"starterkit/internal/platform/database"
)

// Repository stores accounts in PostgreSQL.
type Repository struct {
	db *database.DB
}

// NewRepository returns a Repository.
func NewRepository(db *database.DB) *Repository { return &Repository{db: db} }

func (r *Repository) queries(ctx context.Context) *Queries { return New(r.db.Conn(ctx)) }

// Insert implements users.Repository. It must run in a transaction, as it writes two rows.
func (r *Repository) Insert(ctx context.Context, a users.Account, p users.Profile) (time.Time, error) {
	var phoneVerified *time.Time
	if a.Phone != nil {
		now := time.Now()
		phoneVerified = &now
	}
	created, err := r.queries(ctx).CreateUser(ctx, CreateUserParams{
		ID: a.ID, Email: a.Email, EmailVerifiedAt: a.EmailVerifiedAt, Phone: a.Phone, PhoneVerifiedAt: phoneVerified, Status: string(a.Status),
	})
	if err != nil {
		return time.Time{}, taken(err)
	}
	return created, r.queries(ctx).CreateProfile(ctx, CreateProfileParams{
		UserID: a.ID, FirstName: a.FirstName, LastName: a.LastName, DisplayName: a.DisplayName, Designation: a.Designation,
		Company: p.Company, Country: p.Country, Timezone: p.Timezone, Language: p.Language,
	})
}

func taken(err error) error {
	switch {
	case database.IsUniqueViolation(err, "users_email_key"):
		return users.ErrEmailTaken
	case database.IsUniqueViolation(err, "users_phone_key"):
		return users.ErrPhoneTaken
	}
	return err
}

// Get implements users.Repository.
func (r *Repository) Get(ctx context.Context, id uuid.UUID) (users.Account, error) {
	row, err := r.queries(ctx).GetAccount(ctx, id)
	return account(row, err)
}

// FindByEmail implements users.Repository.
func (r *Repository) FindByEmail(ctx context.Context, email string) (users.Account, error) {
	row, err := r.queries(ctx).FindAccountByEmail(ctx, email)
	return account(GetAccountRow(row), err)
}

// FindByPhone implements users.Repository.
func (r *Repository) FindByPhone(ctx context.Context, phone string) (users.Account, error) {
	row, err := r.queries(ctx).FindAccountByPhone(ctx, phone)
	return account(GetAccountRow(row), err)
}

// UpdateNames implements users.Repository.
func (r *Repository) UpdateNames(ctx context.Context, a users.Account, p users.Profile) error {
	return r.queries(ctx).UpdateProfileNames(ctx, UpdateProfileNamesParams{
		UserID: a.ID, FirstName: a.FirstName, LastName: a.LastName, DisplayName: a.DisplayName, Designation: a.Designation,
		Company: p.Company, Country: p.Country,
	})
}

// ActivatePending implements users.Repository.
func (r *Repository) ActivatePending(ctx context.Context, id uuid.UUID) (bool, error) {
	n, err := r.queries(ctx).ActivatePending(ctx, id)
	return n > 0, err
}

// MarkEmailVerified implements users.Repository.
func (r *Repository) MarkEmailVerified(ctx context.Context, id uuid.UUID, email string) (bool, error) {
	n, err := r.queries(ctx).MarkEmailVerified(ctx, MarkEmailVerifiedParams{ID: id, Email: email})
	return n > 0, err
}

// AttachVerifiedEmail implements users.Repository.
func (r *Repository) AttachVerifiedEmail(ctx context.Context, id uuid.UUID, email string) (bool, error) {
	n, err := r.queries(ctx).AttachVerifiedEmail(ctx, AttachVerifiedEmailParams{ID: id, Email: email})
	return n > 0, taken(err)
}

// ClearPhone implements users.Repository.
func (r *Repository) ClearPhone(ctx context.Context, id uuid.UUID) error {
	return r.queries(ctx).ClearPhone(ctx, id)
}

// Discard implements users.Repository.
func (r *Repository) Discard(ctx context.Context, id uuid.UUID) (bool, error) {
	n, err := r.queries(ctx).DiscardPending(ctx, id)
	return n > 0, err
}

// TouchActive implements users.Repository.
func (r *Repository) TouchActive(ctx context.Context, id uuid.UUID) error {
	return r.queries(ctx).TouchActive(ctx, id)
}

// Profile implements users.Repository.
func (r *Repository) Profile(ctx context.Context, id uuid.UUID) (users.Profile, error) {
	row, err := r.queries(ctx).GetProfile(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return users.Profile{}, users.ErrNotFound
	}
	if err != nil {
		return users.Profile{}, err
	}
	custom := map[string]string{}
	if err := json.Unmarshal(row.CustomFields, &custom); err != nil {
		return users.Profile{}, fmt.Errorf("custom fields of %s: %w", id, err)
	}
	return users.Profile{
		FirstName: row.FirstName, LastName: row.LastName, DisplayName: row.DisplayName, Designation: row.Designation,
		Company: row.Company, Country: row.Country, Timezone: row.Timezone, Language: row.Language, Address: row.Address,
		City: row.City, Postcode: row.Postcode, DateOfBirth: row.DateOfBirth, Custom: custom, AvatarID: row.AvatarFileID,
	}, nil
}

// UpdateProfile implements users.Repository.
func (r *Repository) UpdateProfile(ctx context.Context, id uuid.UUID, p users.Profile) error {
	custom, err := json.Marshal(p.Custom)
	if err != nil {
		return err
	}
	return r.queries(ctx).UpdateProfile(ctx, UpdateProfileParams{
		UserID: id, FirstName: p.FirstName, LastName: p.LastName, DisplayName: p.DisplayName, Designation: p.Designation,
		Company: p.Company, Timezone: p.Timezone, Language: p.Language, Country: p.Country, Address: p.Address, City: p.City,
		Postcode: p.Postcode, DateOfBirth: p.DateOfBirth, CustomFields: custom,
	})
}

// LockPicture implements users.Repository.
func (r *Repository) LockPicture(ctx context.Context, id uuid.UUID) (*uuid.UUID, error) {
	picture, err := r.queries(ctx).LockAvatar(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, users.ErrNotFound
	}
	return picture, err
}

// SetPicture implements users.Repository.
func (r *Repository) SetPicture(ctx context.Context, id uuid.UUID, file *uuid.UUID) error {
	return r.queries(ctx).SetAvatar(ctx, SetAvatarParams{UserID: id, AvatarFileID: file})
}

// ChangeEmail implements users.Repository.
func (r *Repository) ChangeEmail(ctx context.Context, id uuid.UUID, email string) (bool, error) {
	n, err := r.queries(ctx).ChangeEmail(ctx, ChangeEmailParams{ID: id, Email: email})
	return n > 0, taken(err)
}

// SetPhone implements users.Repository.
func (r *Repository) SetPhone(ctx context.Context, id uuid.UUID, phone string) (bool, error) {
	n, err := r.queries(ctx).SetPhone(ctx, SetPhoneParams{ID: id, Phone: phone})
	return n > 0, taken(err)
}

// Deactivate implements users.Repository.
func (r *Repository) Deactivate(ctx context.Context, id uuid.UUID) (bool, error) {
	n, err := r.queries(ctx).Deactivate(ctx, id)
	return n > 0, err
}

// Erase implements users.Repository. It must run in a transaction, as it writes two rows.
func (r *Repository) Erase(ctx context.Context, id uuid.UUID) (bool, error) {
	n, err := r.queries(ctx).EraseUser(ctx, id)
	if err != nil || n == 0 {
		return false, err
	}
	return true, r.queries(ctx).EraseProfile(ctx, id)
}

func account(row GetAccountRow, err error) (users.Account, error) {
	if errors.Is(err, pgx.ErrNoRows) {
		return users.Account{}, users.ErrNotFound
	}
	if err != nil {
		return users.Account{}, err
	}
	return users.Account{
		ID: row.ID, Email: row.Email, EmailVerifiedAt: row.EmailVerifiedAt, Phone: row.Phone, Status: users.Status(row.Status),
		FirstName: row.FirstName, LastName: row.LastName, DisplayName: row.DisplayName, Designation: row.Designation,
		AvatarID: row.AvatarFileID, LastActiveAt: row.LastActiveAt, CreatedAt: row.CreatedAt,
	}, nil
}

// LockDeleted implements users.Repository.
func (r *Repository) LockDeleted(ctx context.Context, id uuid.UUID) (users.Account, error) {
	row, err := r.queries(ctx).LockDeletedAccount(ctx, id)
	return account(GetAccountRow(row), err)
}

// Restore implements users.Repository.
func (r *Repository) Restore(ctx context.Context, id uuid.UUID, status users.Status) (bool, error) {
	n, err := r.queries(ctx).RestoreUser(ctx, RestoreUserParams{ID: id, Status: string(status)})
	return n > 0, taken(err)
}

// SetInvitedEmail implements users.Repository.
func (r *Repository) SetInvitedEmail(ctx context.Context, id uuid.UUID, email string) (bool, error) {
	n, err := r.queries(ctx).SetInvitedEmail(ctx, SetInvitedEmailParams{ID: id, Email: email})
	return n > 0, taken(err)
}

// AcceptInvited implements users.Repository.
func (r *Repository) AcceptInvited(ctx context.Context, id uuid.UUID) (bool, error) {
	n, err := r.queries(ctx).AcceptInvited(ctx, id)
	return n > 0, err
}

// SetLanguage implements users.Repository.
func (r *Repository) SetLanguage(ctx context.Context, id uuid.UUID, language string) error {
	return r.queries(ctx).SetLanguage(ctx, SetLanguageParams{UserID: id, Language: language})
}

// SetDisplayName implements users.Repository.
func (r *Repository) SetDisplayName(ctx context.Context, id uuid.UUID, name string) error {
	return r.queries(ctx).SetDisplayName(ctx, SetDisplayNameParams{UserID: id, DisplayName: name})
}

// SetStatus implements users.Repository.
func (r *Repository) SetStatus(ctx context.Context, id uuid.UUID, to users.Status, from []users.Status) (bool, error) {
	names := make([]string, len(from))
	for i, status := range from {
		names[i] = string(status)
	}
	n, err := r.queries(ctx).SetStatus(ctx, SetStatusParams{ID: id, ToStatus: string(to), FromStatuses: names})
	return n > 0, err
}

// SoftDelete implements users.Repository.
func (r *Repository) SoftDelete(ctx context.Context, id uuid.UUID) (bool, error) {
	n, err := r.queries(ctx).SoftDeleteUser(ctx, id)
	return n > 0, err
}
