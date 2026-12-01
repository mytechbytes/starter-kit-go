package postgres

import (
	"context"
	"errors"
	"net/netip"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"starterkit/internal/modules/security"
	"starterkit/internal/platform/database"
	"starterkit/internal/platform/secrets"
	"starterkit/internal/shared/requestmeta"
)

// Repository stores sessions in PostgreSQL.
type Repository struct {
	db *database.DB
}

// NewRepository returns a Repository.
func NewRepository(db *database.DB) *Repository { return &Repository{db: db} }

func (r *Repository) queries(ctx context.Context) *Queries { return New(r.db.Conn(ctx)) }

func address(ip netip.Addr) *netip.Addr {
	if !ip.IsValid() {
		return nil
	}
	return &ip
}

func optional(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// InsertSession implements security.Repository.
func (r *Repository) InsertSession(ctx context.Context, s security.Session) error {
	var verified *time.Time
	if s.SecondFactor {
		now := time.Now()
		verified = &now
	}
	return r.queries(ctx).InsertSession(ctx, InsertSessionParams{
		ID: s.ID, UserID: s.UserID, AuthMethod: string(s.Method), Remember: s.Remember, Ip: address(requestmeta.From(ctx).IP),
		UserAgent: optional(s.Device.Agent), Browser: s.Device.Browser, Os: s.Device.OS, Device: s.Device.Kind, ExpiresAt: s.ExpiresAt,
		MfaVerifiedAt: verified, ImpersonatorID: s.ImpersonatorID, ImpersonatorSessionID: s.ImpersonatorSessionID,
	})
}

// InsertRefreshToken implements security.Repository.
func (r *Repository) InsertRefreshToken(ctx context.Context, id, sessionID uuid.UUID, hash []byte, previous *uuid.UUID, expires time.Time) error {
	return r.queries(ctx).InsertRefreshToken(ctx, InsertRefreshTokenParams{ID: id, SessionID: sessionID, TokenHash: hash, PreviousID: previous, ExpiresAt: expires})
}

// LockRefreshToken implements security.Repository.
func (r *Repository) LockRefreshToken(ctx context.Context, hash []byte) (security.RefreshToken, error) {
	row, err := r.queries(ctx).LockRefreshToken(ctx, hash)
	if errors.Is(err, pgx.ErrNoRows) {
		return security.RefreshToken{}, security.ErrSessionEnded
	}
	if err != nil {
		return security.RefreshToken{}, err
	}
	return security.RefreshToken{
		ID: row.ID, UsedAt: row.UsedAt, ExpiresAt: row.ExpiresAt,
		Session: security.Session{
			ID: row.SessionID, UserID: row.UserID, Remember: row.Remember, LastActiveAt: row.LastActiveAt,
			ExpiresAt: row.SessionExpiresAt, RevokedAt: row.RevokedAt,
		},
	}, nil
}

// UseRefreshToken implements security.Repository.
func (r *Repository) UseRefreshToken(ctx context.Context, id uuid.UUID) error {
	return r.queries(ctx).UseRefreshToken(ctx, id)
}

// GetSession implements security.Repository.
func (r *Repository) GetSession(ctx context.Context, id uuid.UUID) (security.Session, error) {
	row, err := r.queries(ctx).GetSession(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return security.Session{}, security.ErrSessionEnded
	}
	if err != nil {
		return security.Session{}, err
	}
	return security.Session{
		ID: row.ID, UserID: row.UserID, Remember: row.Remember, ActiveTeamID: row.ActiveTeamID,
		LastActiveAt: row.LastActiveAt, ExpiresAt: row.ExpiresAt, RevokedAt: row.RevokedAt, CreatedAt: row.CreatedAt,
		ImpersonatorID: row.ImpersonatorID, ImpersonatorSessionID: row.ImpersonatorSessionID,
	}, nil
}

// TouchSession implements security.Repository.
func (r *Repository) TouchSession(ctx context.Context, id uuid.UUID) error {
	return r.queries(ctx).TouchSession(ctx, id)
}

// SuccessfulAgents implements security.Repository.
func (r *Repository) SuccessfulAgents(ctx context.Context, userID uuid.UUID, limit int) ([]string, error) {
	rows, err := r.queries(ctx).SuccessfulAgents(ctx, SuccessfulAgentsParams{UserID: userID, MaxRows: int32(limit)})
	if err != nil {
		return nil, err
	}
	out := make([]string, len(rows))
	for i, agent := range rows {
		if agent != nil {
			out[i] = *agent
		}
	}
	return out, nil
}

// SetActiveTeam implements security.Repository.
func (r *Repository) SetActiveTeam(ctx context.Context, sessionID, teamID uuid.UUID) error {
	return r.queries(ctx).SetActiveTeam(ctx, SetActiveTeamParams{ID: sessionID, TeamID: teamID})
}

// RevokeSession implements security.Repository.
func (r *Repository) RevokeSession(ctx context.Context, id uuid.UUID, reason string) (bool, error) {
	n, err := r.queries(ctx).RevokeSession(ctx, RevokeSessionParams{ID: id, RevokeReason: &reason})
	return n > 0, err
}

// RevokeSessionsOfUser implements security.Repository.
func (r *Repository) RevokeSessionsOfUser(ctx context.Context, userID uuid.UUID, reason string) ([]uuid.UUID, error) {
	return r.queries(ctx).RevokeSessionsOfUser(ctx, RevokeSessionsOfUserParams{UserID: userID, RevokeReason: &reason})
}

// InsertLogin implements security.Repository.
func (r *Repository) InsertLogin(ctx context.Context, id uuid.UUID, l security.Login, identifierHash []byte, meta requestmeta.Meta) error {
	return r.queries(ctx).InsertLogin(ctx, InsertLoginParams{
		ID: id, UserID: l.UserID, IdentifierHash: identifierHash, Method: string(l.Method), Success: l.Success,
		FailureReason: optional(l.Reason), Ip: address(meta.IP), UserAgent: optional(meta.UserAgent),
	})
}

func text(ip *netip.Addr) string {
	if ip == nil {
		return ""
	}
	return ip.String()
}

func value(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// RunningSessions implements security.Repository.
func (r *Repository) RunningSessions(ctx context.Context, userID uuid.UUID) ([]security.Session, error) {
	rows, err := r.queries(ctx).ListRunningSessions(ctx, userID)
	if err != nil {
		return nil, err
	}
	out := make([]security.Session, len(rows))
	for i, row := range rows {
		out[i] = security.Session{
			ID: row.ID, UserID: userID, Method: security.Method(row.AuthMethod), Remember: row.Remember, IP: text(row.Ip),
			Device: security.Describe(value(row.UserAgent)), CreatedAt: row.CreatedAt, LastActiveAt: row.LastActiveAt, ExpiresAt: row.ExpiresAt,
		}
	}
	return out, nil
}

// RevokeOtherSessions implements security.Repository.
func (r *Repository) RevokeOtherSessions(ctx context.Context, userID, keep uuid.UUID, reason string) ([]uuid.UUID, error) {
	return r.queries(ctx).RevokeOtherSessions(ctx, RevokeOtherSessionsParams{UserID: userID, Keep: keep, Reason: reason})
}

// Logins implements security.Repository.
func (r *Repository) Logins(ctx context.Context, userID uuid.UUID, success *bool, ascending bool, limit, offset int) ([]security.Attempt, int, error) {
	rows, err := r.queries(ctx).ListLogins(ctx, ListLoginsParams{UserID: userID, Success: success, Ascending: ascending, MaxRows: int32(limit), Skip: int32(offset)})
	if err != nil {
		return nil, 0, err
	}
	total, err := r.queries(ctx).CountLogins(ctx, CountLoginsParams{UserID: userID, Success: success})
	if err != nil {
		return nil, 0, err
	}
	out := make([]security.Attempt, len(rows))
	for i, row := range rows {
		out[i] = security.Attempt{
			ID: row.ID, Method: security.Method(row.Method), Success: row.Success, Reason: value(row.FailureReason),
			IP: text(row.Ip), Device: security.Describe(value(row.UserAgent)), At: row.CreatedAt,
		}
	}
	return out, int(total), nil
}

// Erase implements security.Repository.
func (r *Repository) Erase(ctx context.Context, userID uuid.UUID) error {
	if err := r.queries(ctx).DeleteSessionsOfUser(ctx, userID); err != nil {
		return err
	}
	return r.queries(ctx).DeleteLoginsOfUser(ctx, userID)
}

// TOTP implements security.FactorRepository.
func (r *Repository) TOTP(ctx context.Context, userID uuid.UUID) (security.TOTP, error) {
	row, err := r.queries(ctx).GetTOTP(ctx, userID)
	if errors.Is(err, pgx.ErrNoRows) {
		return security.TOTP{}, security.ErrFactorOff
	}
	if err != nil {
		return security.TOTP{}, err
	}
	return security.TOTP{Secret: row.TotpSecretEncrypted, EnabledAt: row.TotpEnabledAt}, nil
}

// InsertTOTP implements security.FactorRepository.
func (r *Repository) InsertTOTP(ctx context.Context, userID uuid.UUID, secret []byte, step int64) error {
	err := r.queries(ctx).InsertTOTP(ctx, InsertTOTPParams{UserID: userID, TotpSecretEncrypted: secret, TotpLastStep: step})
	if database.IsUniqueViolation(err, "user_security_settings_pkey") {
		return security.ErrFactorOn
	}
	return err
}

// ClaimStep implements security.FactorRepository.
func (r *Repository) ClaimStep(ctx context.Context, userID uuid.UUID, step int64) (bool, error) {
	n, err := r.queries(ctx).ClaimTOTPStep(ctx, ClaimTOTPStepParams{UserID: userID, TotpLastStep: step})
	return n > 0, err
}

// DeleteFactor implements security.FactorRepository.
func (r *Repository) DeleteFactor(ctx context.Context, userID uuid.UUID) (bool, error) {
	if err := r.queries(ctx).DeleteRecoveryCodes(ctx, userID); err != nil {
		return false, err
	}
	n, err := r.queries(ctx).DeleteTOTP(ctx, userID)
	return n > 0, err
}

// ReplaceRecoveryCodes implements security.FactorRepository. It must run in a transaction.
func (r *Repository) ReplaceRecoveryCodes(ctx context.Context, userID uuid.UUID, hashes [][]byte) error {
	if err := r.queries(ctx).DeleteRecoveryCodes(ctx, userID); err != nil {
		return err
	}
	for _, hash := range hashes {
		id, err := uuid.NewV7()
		if err != nil {
			return err
		}
		if err := r.queries(ctx).InsertRecoveryCode(ctx, InsertRecoveryCodeParams{ID: id, UserID: userID, CodeHash: hash}); err != nil {
			return err
		}
	}
	return nil
}

// UseRecoveryCode implements security.FactorRepository.
func (r *Repository) UseRecoveryCode(ctx context.Context, userID uuid.UUID, hash []byte) (bool, error) {
	n, err := r.queries(ctx).UseRecoveryCode(ctx, UseRecoveryCodeParams{UserID: userID, CodeHash: hash})
	return n > 0, err
}

// RecoveryCodesLeft implements security.FactorRepository.
func (r *Repository) RecoveryCodesLeft(ctx context.Context, userID uuid.UUID) (int, error) {
	n, err := r.queries(ctx).CountRecoveryCodes(ctx, userID)
	return int(n), err
}

// PruneSessions implements security.Repository.
func (r *Repository) PruneSessions(ctx context.Context, before time.Time) (int64, error) {
	return r.queries(ctx).PruneSessions(ctx, before)
}

// PruneLogins implements security.Repository.
func (r *Repository) PruneLogins(ctx context.Context, before time.Time) (int64, error) {
	return r.queries(ctx).PruneLogins(ctx, before)
}

// SealedSecrets implements security.FactorRepository.
func (r *Repository) SealedSecrets(ctx context.Context, after uuid.UUID, limit int) ([]secrets.Stored, error) {
	rows, err := r.queries(ctx).ListSealedTOTP(ctx, ListSealedTOTPParams{After: after, MaxRows: int32(limit)})
	out := make([]secrets.Stored, len(rows))
	for i, row := range rows {
		// Bound to the person, as security.Factors seals it.
		id := row.UserID
		out[i] = secrets.Stored{ID: id, Context: id[:], Value: row.TotpSecretEncrypted}
	}
	return out, err
}

// ReplaceSecret implements security.FactorRepository.
func (r *Repository) ReplaceSecret(ctx context.Context, old secrets.Stored, value []byte) (bool, error) {
	n, err := r.queries(ctx).ReplaceTOTPSecret(ctx, ReplaceTOTPSecretParams{UserID: old.ID, Old: old.Value, Value: value})
	return n > 0, err
}
