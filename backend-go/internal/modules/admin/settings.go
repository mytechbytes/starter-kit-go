// Package admin runs the installation: its settings, and what its administrators do with people, roles, teams and
// the record of what happened. It writes only the settings; for everything else it asks the module that owns it.
package admin

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"

	"starterkit/internal/modules/users"
)

// Names of the stored settings.
const (
	keyWorkspaceName       = "workspace_name"
	keyAllowRegistration   = "allow_registration"
	keyRequireVerification = "require_email_verification"
	keyPersonalTeam        = "create_personal_team"
	keyRequiredFields      = "registration_required_fields"
	keySessionTimeout      = "session_timeout_minutes"
	keyTermsVersion        = "terms_version"
	keyPrivacyVersion      = "privacy_version"
	keyProfileFields       = "profile_fields"
	keyDefaultPlatformRole = "default_platform_role_id"
	keyTeamOwnerRole       = "team_owner_role_id"
	keyDefaultTeamRole     = "default_team_role_id"
	keyFormerOwnerRole     = "team_former_owner_role_id"
	keyTeamDirectAdd       = "team_direct_add"
	keySupportEmail        = "support_email"
	keyTimezone            = "timezone"
	keyLanguage            = "language"
)

// Repository keeps stored settings, each a JSON value.
type Repository interface {
	Get(ctx context.Context, key string) ([]byte, error)
	Set(ctx context.Context, key string, value []byte, by uuid.UUID) error
}

// Settings reads the installation's settings.
type Settings struct {
	repository Repository
}

// NewSettings returns Settings stored in repository.
func NewSettings(repository Repository) *Settings { return &Settings{repository: repository} }

func read[T any](ctx context.Context, s *Settings, key string) (T, error) {
	var value T
	raw, err := s.repository.Get(ctx, key)
	if err != nil {
		return value, fmt.Errorf("setting %s: %w", key, err)
	}
	if err := json.Unmarshal(raw, &value); err != nil {
		return value, fmt.Errorf("setting %s: %w", key, err)
	}
	return value, nil
}

// AllowRegistration reports whether people may create their own account.
func (s *Settings) AllowRegistration(ctx context.Context) (bool, error) {
	return read[bool](ctx, s, keyAllowRegistration)
}

// DefaultPlatformRole is given to a new account.
func (s *Settings) DefaultPlatformRole(ctx context.Context) (uuid.UUID, error) {
	return read[uuid.UUID](ctx, s, keyDefaultPlatformRole)
}

// TeamOwnerRole is given to whoever creates a team.
func (s *Settings) TeamOwnerRole(ctx context.Context) (uuid.UUID, error) {
	return read[uuid.UUID](ctx, s, keyTeamOwnerRole)
}

// DefaultTeamRole is offered to a new member.
func (s *Settings) DefaultTeamRole(ctx context.Context) (uuid.UUID, error) {
	return read[uuid.UUID](ctx, s, keyDefaultTeamRole)
}

// FormerOwnerRole is what an owner holds after handing a team on.
func (s *Settings) FormerOwnerRole(ctx context.Context) (uuid.UUID, error) {
	return read[uuid.UUID](ctx, s, keyFormerOwnerRole)
}

// AddsAnyone reports whether anyone with an account may be added to a team without an invitation. Otherwise only
// people already known to whoever adds them may.
func (s *Settings) AddsAnyone(ctx context.Context) (bool, error) {
	value, err := read[string](ctx, s, keyTeamDirectAdd)
	return value == "any", err
}

// WorkspaceName is what the installation calls itself.
func (s *Settings) WorkspaceName(ctx context.Context) (string, error) {
	return read[string](ctx, s, keyWorkspaceName)
}

// RequireEmailVerification reports whether an address must be confirmed before first signing in.
func (s *Settings) RequireEmailVerification(ctx context.Context) (bool, error) {
	return read[bool](ctx, s, keyRequireVerification)
}

// CreatePersonalTeam reports whether a new person gets a team of their own.
func (s *Settings) CreatePersonalTeam(ctx context.Context) (bool, error) {
	return read[bool](ctx, s, keyPersonalTeam)
}

// RequiredFields are the optional registration fields this installation insists on: any of "lastName", "email" (for
// those registering without one), "company", "jobTitle" and "country".
func (s *Settings) RequiredFields(ctx context.Context) ([]string, error) {
	return read[[]string](ctx, s, keyRequiredFields)
}

// SessionTimeout is how long someone may be idle before being signed out.
func (s *Settings) SessionTimeout(ctx context.Context) (time.Duration, error) {
	minutes, err := read[int](ctx, s, keySessionTimeout)
	return time.Duration(minutes) * time.Minute, err
}

// ConsentVersions are the versions of the terms and the privacy policy that people accept now.
func (s *Settings) ConsentVersions(ctx context.Context) (terms, privacy string, err error) {
	if terms, err = read[string](ctx, s, keyTermsVersion); err != nil {
		return "", "", err
	}
	privacy, err = read[string](ctx, s, keyPrivacyVersion)
	return terms, privacy, err
}

// ProfileFields are the further fields this installation asks for in a profile.
func (s *Settings) ProfileFields(ctx context.Context) ([]users.Field, error) {
	return read[[]users.Field](ctx, s, keyProfileFields)
}

// Regional is the time zone and language a new account starts with.
func (s *Settings) Regional(ctx context.Context) (timezone, language string, err error) {
	if timezone, err = read[string](ctx, s, keyTimezone); err != nil {
		return "", "", err
	}
	language, err = read[string](ctx, s, keyLanguage)
	return timezone, language, err
}

// ReferencedRoles are the roles the settings give to people.
func (s *Settings) ReferencedRoles(ctx context.Context) ([]uuid.UUID, error) {
	var out []uuid.UUID
	for _, key := range []string{keyDefaultPlatformRole, keyTeamOwnerRole, keyDefaultTeamRole, keyFormerOwnerRole} {
		id, err := read[uuid.UUID](ctx, s, key)
		if err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, nil
}

func decode(raw []byte, into any) error { return json.Unmarshal(raw, into) }

func encode(value any) ([]byte, error) { return json.Marshal(value) }
