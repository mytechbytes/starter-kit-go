package postgres

import (
	"context"
	"errors"
	"net/netip"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"starterkit/internal/modules/auth"
	"starterkit/internal/modules/security"
	"starterkit/internal/platform/database"
)

// Repository stores what people sign in with in PostgreSQL.
type Repository struct {
	db *database.DB
}

// NewRepository returns a Repository.
func NewRepository(db *database.DB) *Repository { return &Repository{db: db} }

func (r *Repository) queries(ctx context.Context) *Queries { return New(r.db.Conn(ctx)) }

func found(err error, missing error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return missing
	}
	return err
}

func optional(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func address(ip netip.Addr) *netip.Addr {
	if !ip.IsValid() {
		return nil
	}
	return &ip
}

// SetPasswordHash implements auth.Repository.
func (r *Repository) SetPasswordHash(ctx context.Context, userID uuid.UUID, hash string) error {
	return r.queries(ctx).SetPasswordHash(ctx, SetPasswordHashParams{UserID: userID, PasswordHash: hash})
}

// PasswordHash implements auth.Repository.
func (r *Repository) PasswordHash(ctx context.Context, userID uuid.UUID) (string, error) {
	hash, err := r.queries(ctx).GetPasswordHash(ctx, userID)
	return hash, found(err, auth.ErrNoPassword)
}

// EndEmailLinks implements auth.Repository.
func (r *Repository) EndEmailLinks(ctx context.Context, userID uuid.UUID, purpose auth.Purpose) error {
	return r.queries(ctx).EndEmailVerifications(ctx, EndEmailVerificationsParams{UserID: userID, Purpose: string(purpose)})
}

// AddEmailLink implements auth.Repository.
func (r *Repository) AddEmailLink(ctx context.Context, l auth.EmailLink, tokenHash []byte, expires time.Time) error {
	return r.queries(ctx).InsertEmailVerification(ctx, InsertEmailVerificationParams{
		ID: l.ID, UserID: l.UserID, Email: l.Email, Purpose: string(l.Purpose), TokenHash: tokenHash, ExpiresAt: expires,
	})
}

// FindEmailLink implements auth.Repository.
func (r *Repository) FindEmailLink(ctx context.Context, tokenHash []byte) (auth.EmailLink, error) {
	row, err := r.queries(ctx).FindEmailVerification(ctx, tokenHash)
	if err != nil {
		return auth.EmailLink{}, found(err, auth.ErrNotFound)
	}
	return auth.EmailLink{ID: row.ID, UserID: row.UserID, Email: row.Email, Purpose: auth.Purpose(row.Purpose)}, nil
}

// UseEmailLink implements auth.Repository.
func (r *Repository) UseEmailLink(ctx context.Context, id uuid.UUID) (bool, error) {
	n, err := r.queries(ctx).UseEmailVerification(ctx, id)
	return n > 0, err
}

// EndResetLinks implements auth.Repository.
func (r *Repository) EndResetLinks(ctx context.Context, userID uuid.UUID) error {
	return r.queries(ctx).EndPasswordResets(ctx, userID)
}

// AddResetLink implements auth.Repository.
func (r *Repository) AddResetLink(ctx context.Context, l auth.ResetLink, tokenHash []byte, expires time.Time) error {
	return r.queries(ctx).InsertPasswordReset(ctx, InsertPasswordResetParams{ID: l.ID, UserID: l.UserID, TokenHash: tokenHash, ExpiresAt: expires})
}

// FindResetLink implements auth.Repository.
func (r *Repository) FindResetLink(ctx context.Context, tokenHash []byte) (auth.ResetLink, error) {
	row, err := r.queries(ctx).FindPasswordReset(ctx, tokenHash)
	if err != nil {
		return auth.ResetLink{}, found(err, auth.ErrNotFound)
	}
	return auth.ResetLink{ID: row.ID, UserID: row.UserID}, nil
}

// UseResetLink implements auth.Repository.
func (r *Repository) UseResetLink(ctx context.Context, id uuid.UUID) (bool, error) {
	n, err := r.queries(ctx).UsePasswordReset(ctx, id)
	return n > 0, err
}

// FindIdentity implements auth.Repository.
func (r *Repository) FindIdentity(ctx context.Context, issuer, subject string) (auth.Identity, error) {
	row, err := r.queries(ctx).FindIdentity(ctx, FindIdentityParams{Issuer: issuer, Subject: subject})
	if err != nil {
		return auth.Identity{}, found(err, auth.ErrNotFound)
	}
	return auth.Identity{ID: row.ID, UserID: row.UserID, Provider: security.Method(row.Provider)}, nil
}

// AddIdentity implements auth.Repository.
func (r *Repository) AddIdentity(ctx context.Context, id, userID uuid.UUID, e auth.ExternalIdentity) error {
	err := r.queries(ctx).InsertIdentity(ctx, InsertIdentityParams{
		ID: id, UserID: userID, Provider: string(e.Provider), Issuer: e.Issuer, Subject: e.Subject,
		Email: optional(e.Email), EmailVerified: e.EmailVerified,
	})
	if database.IsUniqueViolation(err, "user_identities_subject_key") || database.IsUniqueViolation(err, "user_identities_user_provider_key") {
		return auth.ErrIdentityTaken
	}
	return err
}

// TouchIdentity implements auth.Repository.
func (r *Repository) TouchIdentity(ctx context.Context, id uuid.UUID, e auth.ExternalIdentity) error {
	return r.queries(ctx).TouchIdentity(ctx, TouchIdentityParams{ID: id, Email: optional(e.Email), EmailVerified: e.EmailVerified})
}

// RemoveIdentities implements auth.Repository.
func (r *Repository) RemoveIdentities(ctx context.Context, userID uuid.UUID) error {
	return r.queries(ctx).DeleteIdentitiesOfUser(ctx, userID)
}

// AddConsent implements auth.Repository.
func (r *Repository) AddConsent(ctx context.Context, userID uuid.UUID, document, version string, ip netip.Addr) error {
	id, err := uuid.NewV7()
	if err != nil {
		return err
	}
	return r.queries(ctx).InsertConsent(ctx, InsertConsentParams{ID: id, UserID: userID, Document: document, Version: version, Ip: address(ip)})
}

// RecordCodeSent implements auth.Repository.
func (r *Repository) RecordCodeSent(ctx context.Context, userID *uuid.UUID, phone, purpose string, ip netip.Addr, expires time.Time) error {
	id, err := uuid.NewV7()
	if err != nil {
		return err
	}
	return r.queries(ctx).InsertOTPRecord(ctx, InsertOTPRecordParams{ID: id, UserID: userID, Purpose: purpose, Phone: phone, Ip: address(ip), ExpiresAt: expires})
}

// RecordCodeTried implements auth.Repository.
func (r *Repository) RecordCodeTried(ctx context.Context, phone, purpose, status string) error {
	return r.queries(ctx).UpdateOTPRecord(ctx, UpdateOTPRecordParams{Status: status, Phone: phone, Purpose: purpose})
}

// RemovePassword implements auth.Repository.
func (r *Repository) RemovePassword(ctx context.Context, userID uuid.UUID) error {
	return r.queries(ctx).DeletePassword(ctx, userID)
}

// OpenEmailLink implements auth.Repository.
func (r *Repository) OpenEmailLink(ctx context.Context, userID uuid.UUID, purpose auth.Purpose) (auth.EmailLink, error) {
	row, err := r.queries(ctx).FindOpenEmailVerification(ctx, FindOpenEmailVerificationParams{UserID: userID, Purpose: string(purpose)})
	if err != nil {
		return auth.EmailLink{}, found(err, auth.ErrNotFound)
	}
	return auth.EmailLink{ID: row.ID, UserID: row.UserID, Email: row.Email, Purpose: auth.Purpose(row.Purpose)}, nil
}

// Identities implements auth.Repository.
func (r *Repository) Identities(ctx context.Context, userID uuid.UUID) ([]auth.Connection, error) {
	rows, err := r.queries(ctx).ListIdentities(ctx, userID)
	if err != nil {
		return nil, err
	}
	out := make([]auth.Connection, len(rows))
	for i, row := range rows {
		out[i] = auth.Connection{Provider: security.Method(row.Provider), Email: row.Email, ConnectedAt: row.CreatedAt, LastUsedAt: row.LastUsedAt}
	}
	return out, nil
}

// RemoveIdentity implements auth.Repository.
func (r *Repository) RemoveIdentity(ctx context.Context, userID uuid.UUID, provider security.Method) (bool, error) {
	n, err := r.queries(ctx).DeleteIdentity(ctx, DeleteIdentityParams{UserID: userID, Provider: string(provider)})
	return n > 0, err
}

// Consents implements auth.Repository.
func (r *Repository) Consents(ctx context.Context, userID uuid.UUID) ([]auth.Consent, error) {
	rows, err := r.queries(ctx).ListConsents(ctx, userID)
	if err != nil {
		return nil, err
	}
	out := make([]auth.Consent, len(rows))
	for i, row := range rows {
		out[i] = auth.Consent{Document: row.Document, Version: row.Version, AcceptedAt: row.AcceptedAt}
	}
	return out, nil
}

// Erase implements auth.Repository. It must run in a transaction.
func (r *Repository) Erase(ctx context.Context, userID uuid.UUID, phone string) error {
	q := r.queries(ctx)
	if err := q.DeleteEmailVerificationsOfUser(ctx, userID); err != nil {
		return err
	}
	if err := q.DeletePasswordResetsOfUser(ctx, userID); err != nil {
		return err
	}
	if err := q.EraseInvitations(ctx, userID); err != nil {
		return err
	}
	if err := q.DeleteOTPRecordsOfUser(ctx, DeleteOTPRecordsOfUserParams{UserID: userID, Phone: phone}); err != nil {
		return err
	}
	return q.ForgetConsentAddresses(ctx, userID)
}

// EndInvitations implements auth.Repository.
func (r *Repository) EndInvitations(ctx context.Context, userID uuid.UUID) error {
	return r.queries(ctx).EndInvitations(ctx, userID)
}

// AddInvitation implements auth.Repository.
func (r *Repository) AddInvitation(ctx context.Context, i auth.Invitation, tokenHash []byte, expires time.Time) error {
	return r.queries(ctx).InsertInvitation(ctx, InsertInvitationParams{
		ID: i.ID, UserID: i.UserID, InvitedBy: i.InvitedBy, TokenHash: tokenHash, ExpiresAt: expires,
	})
}

// FindInvitation implements auth.Repository.
func (r *Repository) FindInvitation(ctx context.Context, tokenHash []byte) (auth.Invitation, error) {
	row, err := r.queries(ctx).FindInvitation(ctx, tokenHash)
	if err != nil {
		return auth.Invitation{}, found(err, auth.ErrNotFound)
	}
	return auth.Invitation{ID: row.ID, UserID: row.UserID}, nil
}

// UseInvitation implements auth.Repository.
func (r *Repository) UseInvitation(ctx context.Context, id uuid.UUID) (bool, error) {
	n, err := r.queries(ctx).UseInvitation(ctx, id)
	return n > 0, err
}

// PruneCodes implements auth.Repository.
func (r *Repository) PruneCodes(ctx context.Context, before time.Time) (int64, error) {
	return r.queries(ctx).PruneCodes(ctx, before)
}

// PruneLinks implements auth.Repository.
func (r *Repository) PruneLinks(ctx context.Context, before time.Time) (int64, error) {
	var total int64
	for _, prune := range []func(context.Context, time.Time) (int64, error){
		r.queries(ctx).PruneEmailLinks, r.queries(ctx).PrunePasswordResets, r.queries(ctx).PrunePlatformInvitations,
	} {
		n, err := prune(ctx, before)
		if err != nil {
			return total, err
		}
		total += n
	}
	return total, nil
}
