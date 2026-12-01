package admin

// The installation's settings as administrators see and change them.

import (
	"context"
	"errors"
	"fmt"
	"net/mail"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"starterkit/internal/modules/audit"
	"starterkit/internal/modules/rbac"
	"starterkit/internal/modules/users"
	"starterkit/internal/platform/database"
	"starterkit/internal/platform/httpx"
	"starterkit/internal/shared/principal"
)

// What guards the settings.
const (
	ReadSettings   rbac.Permission = "platform:settings.settings.read"
	UpdateSettings rbac.Permission = "platform:settings.settings.update"
)

// Limits on what can be set.
const (
	maxProfileFields = 20
	maxOptions       = 50
)

// Platform is every setting of the installation. It is sent and saved whole.
type Platform struct {
	WorkspaceName string `json:"workspaceName"`
	SupportEmail  string `json:"supportEmail"`
	// Timezone and Language are what a new account starts with.
	Timezone string `json:"timezone"`
	Language string `json:"language"`

	AllowRegistration        bool     `json:"allowRegistration"`
	RequireEmailVerification bool     `json:"requireEmailVerification"`
	CreatePersonalTeam       bool     `json:"createPersonalTeam"`
	RequiredFields           []string `json:"requiredFields"`
	SessionTimeoutMinutes    int      `json:"sessionTimeoutMinutes"`
	// TeamDirectAdd is "known" if only people someone already shares a team with may be added without an invitation,
	// "any" for anyone with an account.
	TeamDirectAdd string `json:"teamDirectAdd"`

	DefaultPlatformRoleID uuid.UUID `json:"defaultPlatformRoleId"`
	DefaultTeamRoleID     uuid.UUID `json:"defaultTeamRoleId"`
	FormerOwnerRoleID     uuid.UUID `json:"formerOwnerRoleId"`

	TermsVersion   string        `json:"termsVersion"`
	PrivacyVersion string        `json:"privacyVersion"`
	ProfileFields  []users.Field `json:"profileFields"`
}

// fields pairs each stored name with where its value goes.
func (p *Platform) fields() map[string]any {
	return map[string]any{
		keyWorkspaceName: &p.WorkspaceName, keySupportEmail: &p.SupportEmail, keyTimezone: &p.Timezone, keyLanguage: &p.Language,
		keyAllowRegistration: &p.AllowRegistration, keyRequireVerification: &p.RequireEmailVerification,
		keyPersonalTeam: &p.CreatePersonalTeam, keyRequiredFields: &p.RequiredFields, keySessionTimeout: &p.SessionTimeoutMinutes,
		keyTeamDirectAdd: &p.TeamDirectAdd, keyDefaultPlatformRole: &p.DefaultPlatformRoleID,
		keyDefaultTeamRole: &p.DefaultTeamRoleID, keyFormerOwnerRole: &p.FormerOwnerRoleID, keyTermsVersion: &p.TermsVersion,
		keyPrivacyVersion: &p.PrivacyVersion, keyProfileFields: &p.ProfileFields,
	}
}

// Roles finds one of the installation's roles.
type Roles interface {
	Find(context.Context, uuid.UUID) (rbac.Definition, error)
}

// Auditor records changes.
type Auditor interface {
	Record(context.Context, audit.Entry) error
}

// Configuration holds the rules for changing the settings.
type Configuration struct {
	TX       database.Transactor
	Settings *Settings
	Roles    Roles
	Auditor  Auditor
	// Languages says which may be the one new accounts get.
	Languages users.Languages
}

// Read returns every setting.
func (c *Configuration) Read(ctx context.Context) (Platform, error) {
	var p Platform
	for key, into := range p.fields() {
		raw, err := c.Settings.repository.Get(ctx, key)
		if err != nil {
			return p, fmt.Errorf("setting %s: %w", key, err)
		}
		if err := decode(raw, into); err != nil {
			return p, fmt.Errorf("setting %s: %w", key, err)
		}
	}
	if p.RequiredFields == nil {
		p.RequiredFields = []string{}
	}
	if p.ProfileFields == nil {
		p.ProfileFields = []users.Field{}
	}
	return p, nil
}

var (
	fieldKey = regexp.MustCompile(`^[a-z][A-Za-z0-9_]{0,39}$`)
	optional = []string{"lastName", "email", "company", "jobTitle", "country"}
)

// check trims what was sent and says what is wrong with it.
func (c *Configuration) check(ctx context.Context, p *Platform) (map[string]string, error) {
	problems := map[string]string{}
	words := func(name string, value *string, most int, wanted string) {
		*value = strings.TrimSpace(*value)
		if n := utf8.RuneCountInString(*value); n == 0 || n > most || strings.ContainsAny(*value, "\r\n") {
			problems[name] = wanted
		}
	}
	words("workspaceName", &p.WorkspaceName, 80, "Enter a name of at most 80 characters.")
	words("termsVersion", &p.TermsVersion, 20, "Enter a version of at most 20 characters.")
	words("privacyVersion", &p.PrivacyVersion, 20, "Enter a version of at most 20 characters.")
	p.SupportEmail = strings.TrimSpace(p.SupportEmail)
	if parsed, err := mail.ParseAddress(p.SupportEmail); err != nil || parsed.Address != p.SupportEmail || len(p.SupportEmail) > 254 {
		problems["supportEmail"] = "Enter a valid email address."
	}
	if _, err := time.LoadLocation(p.Timezone); err != nil || p.Timezone == "" || p.Timezone == "Local" {
		problems["timezone"] = "Choose a time zone."
	}
	offered, err := c.Languages.Offered(ctx)
	if err != nil {
		return nil, err
	}
	if !slices.Contains(offered, p.Language) {
		problems["language"] = "Choose a language."
	}
	if p.SessionTimeoutMinutes < 5 || p.SessionTimeoutMinutes > 1440 {
		problems["sessionTimeoutMinutes"] = "Enter 5 to 1440 minutes."
	}
	if p.TeamDirectAdd != "known" && p.TeamDirectAdd != "any" {
		problems["teamDirectAdd"] = "Choose who may be added directly."
	}
	for _, name := range p.RequiredFields {
		if !slices.Contains(optional, name) {
			problems["requiredFields"] = "Choose from the optional registration fields."
		}
	}
	if p.RequiredFields == nil {
		p.RequiredFields = []string{}
	}
	slices.Sort(p.RequiredFields)
	p.RequiredFields = slices.Compact(p.RequiredFields)

	// A role given to people without anyone choosing it must be one that is safe to give so.
	role := func(name string, id uuid.UUID, scope rbac.Scope) (rbac.Definition, bool, error) {
		found, err := c.Roles.Find(ctx, id)
		var refusal *httpx.Error
		if errors.As(err, &refusal) {
			problems[name] = "Choose a role."
			return found, false, nil
		}
		if err != nil {
			return found, false, err
		}
		if found.Scope != scope || found.IsLocked {
			problems[name] = "Choose a role that can be given this way."
			return found, false, nil
		}
		return found, true, nil
	}
	given, ok, err := role("defaultPlatformRoleId", p.DefaultPlatformRoleID, rbac.Platform)
	if err != nil {
		return nil, err
	}
	if ok && slices.ContainsFunc(given.Permissions, func(held rbac.Permission) bool { return held.Scope() == rbac.Platform }) {
		problems["defaultPlatformRoleId"] = "Everyone who joins gets this role, so it cannot hold any platform permission."
	}
	if _, _, err := role("defaultTeamRoleId", p.DefaultTeamRoleID, rbac.Team); err != nil {
		return nil, err
	}
	if _, _, err := role("formerOwnerRoleId", p.FormerOwnerRoleID, rbac.Team); err != nil {
		return nil, err
	}

	if len(p.ProfileFields) > maxProfileFields {
		problems["profileFields"] = fmt.Sprintf("Add at most %d fields.", maxProfileFields)
	}
	if p.ProfileFields == nil {
		p.ProfileFields = []users.Field{}
	}
	seen := map[string]bool{}
	for i := range p.ProfileFields {
		f := &p.ProfileFields[i]
		at := func(name string) string { return fmt.Sprintf("profileFields.%d.%s", i, name) }
		if !fieldKey.MatchString(f.Key) || seen[f.Key] {
			problems[at("key")] = "Use a key of its own: a small letter, then letters, numbers or underscores."
		}
		seen[f.Key] = true
		words(at("label"), &f.Label, 60, "Enter a label of at most 60 characters.")
		if !slices.Contains([]string{"text", "number", "date", "select"}, f.Type) {
			problems[at("type")] = "Choose what the field holds."
		}
		if f.Type != "select" {
			f.Options = nil
			continue
		}
		options := []string{}
		for _, option := range f.Options {
			if option = strings.TrimSpace(option); option == "" || slices.Contains(options, option) {
				continue
			}
			if utf8.RuneCountInString(option) > 80 {
				problems[at("options")] = "Use at most 80 characters for each choice."
			}
			options = append(options, option)
		}
		if len(options) == 0 || len(options) > maxOptions {
			problems[at("options")] = fmt.Sprintf("Add from 1 to %d choices.", maxOptions)
		}
		f.Options = options
	}
	return problems, nil
}

// Save replaces the settings. What changed is recorded; accounts and roles already given stay as they are.
func (c *Configuration) Save(ctx context.Context, next Platform) (Platform, error) {
	who, ok := principal.From(ctx)
	if !ok {
		return Platform{}, httpx.Unauthorized()
	}
	err := c.TX.InTx(ctx, func(ctx context.Context) error {
		problems, err := c.check(ctx, &next)
		if err != nil {
			return err
		}
		if len(problems) > 0 {
			return httpx.Invalid(problems)
		}
		current, err := c.Read(ctx)
		if err != nil {
			return err
		}
		before := current.fields()
		var changed []string
		for key, value := range next.fields() {
			old, err := encode(before[key])
			if err != nil {
				return err
			}
			now, err := encode(value)
			if err != nil {
				return err
			}
			if string(old) == string(now) {
				continue
			}
			changed = append(changed, key)
			if err := c.Settings.repository.Set(ctx, key, now, who.UserID); err != nil {
				return err
			}
		}
		if len(changed) == 0 {
			return nil
		}
		slices.Sort(changed)
		return c.Auditor.Record(ctx, audit.Entry{
			Category: audit.Admin, Action: "settings.changed", TargetType: "settings", Metadata: map[string]any{"changed": changed},
		})
	})
	return next, err
}
