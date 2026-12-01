package users

import (
	"context"
	"errors"
	"io"
	"maps"
	"net/http"
	"time"

	"github.com/google/uuid"

	"starterkit/internal/modules/audit"
	"starterkit/internal/modules/files"
	"starterkit/internal/modules/rbac"
	"starterkit/internal/platform/httpx"
	"starterkit/internal/platform/imaging"
	"starterkit/internal/shared/principal"
)

// Response is a user as the screens show one.
type Response struct {
	ID            uuid.UUID  `json:"id"`
	Name          string     `json:"name"`
	Email         *string    `json:"email"`
	EmailVerified bool       `json:"emailVerified"`
	Phone         *string    `json:"phone"`
	RoleID        *uuid.UUID `json:"roleId"`
	RoleName      string     `json:"roleName"`
	Status        Status     `json:"status"`
	JobTitle      *string    `json:"jobTitle"`
	AvatarURL     *string    `json:"avatarUrl"`
	LastActiveAt  *time.Time `json:"lastActiveAt"`
	CreatedAt     time.Time  `json:"createdAt"`
}

// NewResponse describes an account holding a platform role; the zero Role for none.
func NewResponse(a Account, role rbac.Role) Response {
	r := Response{
		ID: a.ID, Name: a.DisplayName, Email: a.Email, EmailVerified: a.Email != nil && a.EmailVerifiedAt != nil, Phone: a.Phone,
		RoleName: role.Name, Status: a.Status, JobTitle: a.Designation, LastActiveAt: a.LastActiveAt, CreatedAt: a.CreatedAt,
	}
	if role.ID != uuid.Nil {
		r.RoleID = &role.ID
	}
	if a.AvatarID != nil {
		url := files.URL(*a.AvatarID)
		r.AvatarURL = &url
	}
	return r
}

// ProfileResponse is one's own account with the personal details lists never carry.
type ProfileResponse struct {
	User         Response          `json:"user"`
	FirstName    string            `json:"firstName"`
	LastName     string            `json:"lastName"`
	Company      *string           `json:"company"`
	Timezone     string            `json:"timezone"`
	Language     string            `json:"language"`
	Country      *string           `json:"country"`
	Address      *string           `json:"address"`
	City         *string           `json:"city"`
	Postcode     *string           `json:"postcode"`
	DateOfBirth  *string           `json:"dateOfBirth"`
	CustomFields map[string]string `json:"customFields"`
	// Fields describe the installation's own fields.
	Fields     []Field    `json:"fields"`
	Completion Completion `json:"completion"`
}

// ActivityResponse is something a person did.
type ActivityResponse struct {
	ID     uuid.UUID `json:"id"`
	Actor  string    `json:"actor"`
	Action string    `json:"action"`
	At     time.Time `json:"at"`
}

// Roles reads a user's platform role.
type Roles interface {
	PlatformRole(context.Context, uuid.UUID) (rbac.Role, bool, error)
}

// Activity reads what a person has done.
type Activity interface {
	ByActor(ctx context.Context, actorID uuid.UUID, limit int) ([]audit.Item, error)
}

// Section is one part of a person's data, as another module knows it.
type Section struct {
	Name string
	Read func(context.Context, uuid.UUID) (any, error)
}

// Handler answers the addresses of one's own profile. Each concerns the signed-in person only.
type Handler struct {
	Service  *Service
	Roles    Roles
	Activity Activity
	Fields   ProfileFields
	// Export lists what else belongs in a copy of a person's data.
	Export []Section
	// Describe says what a recorded action was, in words.
	Describe func(action string) string
}

func caller(r *http.Request) (uuid.UUID, error) {
	who, ok := principal.From(r.Context())
	if !ok {
		return uuid.Nil, httpx.Unauthorized()
	}
	return who.UserID, nil
}

func (h Handler) profile(ctx context.Context, id uuid.UUID) (ProfileResponse, error) {
	account, err := h.Service.Get(ctx, id)
	if err != nil {
		return ProfileResponse{}, err
	}
	role, _, err := h.Roles.PlatformRole(ctx, id)
	if err != nil {
		return ProfileResponse{}, err
	}
	p, err := h.Service.Profile(ctx, id)
	if err != nil {
		return ProfileResponse{}, err
	}
	fields, err := h.Fields.ProfileFields(ctx)
	if err != nil {
		return ProfileResponse{}, err
	}
	if fields == nil {
		fields = []Field{}
	}
	response := ProfileResponse{
		User: NewResponse(account, role), FirstName: p.FirstName, LastName: p.LastName, Company: p.Company,
		Timezone: p.Timezone, Language: p.Language, Country: p.Country, Address: p.Address, City: p.City, Postcode: p.Postcode,
		// Values of fields the installation no longer asks for are kept, and not shown.
		CustomFields: only(p.Custom, fields), Fields: fields, Completion: CompletionOf(account, p, fields),
	}
	if p.DateOfBirth != nil {
		day := p.DateOfBirth.Format(time.DateOnly)
		response.DateOfBirth = &day
	}
	return response, nil
}

// only keeps the values of fields that exist.
func only(values map[string]string, fields []Field) map[string]string {
	out := map[string]string{}
	for _, field := range fields {
		if value, ok := values[field.Key]; ok {
			out[field.Key] = value
		}
	}
	return out
}

func (h Handler) answer(w http.ResponseWriter, r *http.Request, id uuid.UUID) error {
	response, err := h.profile(r.Context(), id)
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusOK, response)
	return nil
}

// Show answers GET /profile.
func (h Handler) Show(w http.ResponseWriter, r *http.Request) error {
	id, err := caller(r)
	if err != nil {
		return err
	}
	return h.answer(w, r, id)
}

// Update answers PATCH /profile. The whole form is sent. The email address, mobile number and role are not part of it:
// each has its own way to change.
func (h Handler) Update(w http.ResponseWriter, r *http.Request) error {
	id, err := caller(r)
	if err != nil {
		return err
	}
	var input ProfileInput
	if err := httpx.Decode(r, &input); err != nil {
		return err
	}
	fields, err := h.Fields.ProfileFields(r.Context())
	if err != nil {
		return err
	}
	var problems InvalidProfile
	if err := h.Service.UpdateProfile(r.Context(), id, fields, input); errors.As(err, &problems) {
		return httpx.Invalid(problems)
	} else if err != nil {
		return err
	}
	return h.answer(w, r, id)
}

type languageRequest struct {
	Language string `json:"language"`
}

// SetLanguage answers PUT /profile/language: the one preference changed from anywhere in the application.
func (h Handler) SetLanguage(w http.ResponseWriter, r *http.Request) error {
	id, err := caller(r)
	if err != nil {
		return err
	}
	var input languageRequest
	if err := httpx.Decode(r, &input); err != nil {
		return err
	}
	var problems InvalidProfile
	if err := h.Service.SetLanguage(r.Context(), id, input.Language); errors.As(err, &problems) {
		return httpx.Invalid(problems)
	} else if err != nil {
		return err
	}
	httpx.NoContent(w)
	return nil
}

// MaxUpload is the largest picture file accepted.
const MaxUpload = 5 << 20

// UploadPicture answers POST /profile/avatar, a form with the file in "picture".
func (h Handler) UploadPicture(w http.ResponseWriter, r *http.Request) error {
	id, err := caller(r)
	if err != nil {
		return err
	}
	tooBig := httpx.InvalidField("picture", "Choose a picture of at most 5 MB.")
	file, header, err := r.FormFile("picture")
	var limit *http.MaxBytesError
	switch {
	case errors.As(err, &limit):
		return tooBig
	case err != nil:
		return httpx.InvalidField("picture", "Choose a picture to upload.")
	}
	defer func() {
		_ = file.Close()
		_ = r.MultipartForm.RemoveAll()
	}()
	if header.Size > MaxUpload {
		return tooBig
	}
	data, err := io.ReadAll(io.LimitReader(file, MaxUpload+1))
	if err != nil {
		return err
	}
	err = h.Service.SetPicture(r.Context(), id, data)
	switch {
	case errors.Is(err, imaging.ErrUnsupported):
		return httpx.InvalidField("picture", "Choose a JPEG, PNG or WebP picture.")
	case errors.Is(err, imaging.ErrTooLarge):
		return httpx.InvalidField("picture", "This picture has too many pixels. Make it smaller.")
	case err != nil:
		return err
	}
	return h.answer(w, r, id)
}

// DeletePicture answers DELETE /profile/avatar.
func (h Handler) DeletePicture(w http.ResponseWriter, r *http.Request) error {
	id, err := caller(r)
	if err != nil {
		return err
	}
	if err := h.Service.RemovePicture(r.Context(), id); err != nil {
		return err
	}
	return h.answer(w, r, id)
}

// said is what the activity list says for each recorded action. What is not here is not shown.
var said = map[string]string{
	"user.created":               "created this account",
	"user.activated":             "activated this account",
	"user.email_verified":        "confirmed their email",
	"user.email_added":           "added an email address",
	"user.email_changed":         "changed their email",
	"user.phone_changed":         "changed their mobile number",
	"user.phone_removed":         "removed their mobile number",
	"profile.updated":            "updated this profile",
	"profile.picture_changed":    "changed their picture",
	"profile.picture_removed":    "removed their picture",
	"session.started":            "signed in",
	"sessions.ended":             "ended every sign-in",
	"session.revoked":            "signed a device out",
	"session.reuse_detected":     "had a session ended, as its token was used twice",
	"email.change_requested":     "asked to change their email",
	"password.changed":           "changed their password",
	"mfa.recovery_used":          "used a recovery code",
	"user.deactivated":           "deactivated their account",
	"password.set":               "set a password",
	"password.reset":             "reset their password",
	"passkey.added":              "added a passkey",
	"passkey.removed":            "removed a passkey",
	"passkey.refused_as_copied":  "had a passkey refused as a possible copy",
	"identity.connected":         "connected a sign-in provider",
	"identity.disconnected":      "disconnected a sign-in provider",
	"mfa.enabled":                "turned on two-step verification",
	"mfa.disabled":               "turned off two-step verification",
	"mfa.recovery_codes":         "made new recovery codes",
	"team.created":               "created a team",
	"team.member_added":          "added a team member",
	"team.updated":               "changed a team",
	"team.archived":              "archived a team",
	"team.restored":              "restored a team",
	"team.deleted":               "deleted a team",
	"team.recovered":             "brought a deleted team back",
	"support.started":            "began viewing the application as someone",
	"support.ended":              "stopped viewing the application as someone",
	"team.ownership_transferred": "handed a team to a new owner",
	"team.logo_changed":          "changed a team’s logo",
	"team.logo_removed":          "removed a team’s logo",
	"team.member_invited":        "invited someone to a team",
	"team.invitation_resent":     "sent a team invitation again",
	"team.invitation_cancelled":  "cancelled a team invitation",
	"team.invitation_accepted":   "accepted a team invitation",
	"team.member_role_changed":   "changed a member’s team role",
	"team.member_suspended":      "suspended a team member",
	"team.member_reactivated":    "reactivated a team member",
	"team.member_removed":        "removed a team member",
	"team.member_left":           "left a team",
	"team.role_created":          "added a team role",
	"team.role_updated":          "changed a team role",
	"team.role_deleted":          "deleted a team role",
	"user.edited":                "edited an account",
	"user.suspended":             "suspended an account",
	"user.invitation_accepted":   "took up their invitation",
	"user.invited":               "invited someone",
	"user.signed_out":            "signed someone out everywhere",
	"user.two_step_turned_off":   "turned off someone's two-step verification",
	"user.recovery_started":      "started getting someone back into their account",
	"account.recovered":          "got back into their account",
	"user.restored":              "restored a deleted account",
	"user.erased":                "erased a deleted account",
	"audit.exported":             "exported the audit log",
	"feature.added":              "added a feature flag",
	"feature.changed":            "changed a feature flag",
	"feature.switched_on":        "switched a feature on",
	"feature.switched_off":       "switched a feature off",
	"feature.removed":            "removed a feature flag",
	"user.password_reset_sent":   "sent a password reset link",
	"user.role_changed":          "changed someone's role",
	"user.made_administrator":    "made this account an administrator",
	"language.added":             "added a language",
	"language.changed":           "changed a language",
	"translation.changed":        "changed wording",
	"translation.reset":          "reset wording",
	"role.created":               "added a role",
	"role.updated":               "changed a role",
	"role.permissions_changed":   "changed what a role may do",
	"role.deleted":               "deleted a role",
	"settings.changed":           "changed the platform settings",
}

// Describer says what an action was, in words, knowing the core's actions and those of modules; "" for one that is not
// shown to people.
func Describer(modules ...map[string]string) func(action string) string {
	all := maps.Clone(said)
	for _, words := range modules {
		maps.Copy(all, words)
	}
	return func(action string) string { return all[action] }
}

// OwnActivity answers GET /profile/activity: the newest things the caller did.
func (h Handler) OwnActivity(w http.ResponseWriter, r *http.Request) error {
	id, err := caller(r)
	if err != nil {
		return err
	}
	account, err := h.Service.Get(r.Context(), id)
	if err != nil {
		return err
	}
	items, err := h.Activity.ByActor(r.Context(), id, 100)
	if err != nil {
		return err
	}
	out := []ActivityResponse{}
	for _, item := range items {
		if text := h.Describe(item.Action); text != "" {
			out = append(out, ActivityResponse{ID: item.ID, Actor: account.DisplayName, Action: text, At: item.At})
		}
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"items": out})
	return nil
}

// Download answers GET /profile/export: a copy of the person's data. Nothing secret, such as a hash or key, is in it.
func (h Handler) Download(w http.ResponseWriter, r *http.Request) error {
	id, err := caller(r)
	if err != nil {
		return err
	}
	profile, err := h.profile(r.Context(), id)
	if err != nil {
		return err
	}
	data := map[string]any{"exportedAt": time.Now().UTC(), "profile": profile}
	for _, section := range h.Export {
		part, err := section.Read(r.Context(), id)
		if err != nil {
			return err
		}
		data[section.Name] = part
	}
	httpx.JSON(w, http.StatusOK, data)
	return nil
}
