package auth

import (
	"github.com/google/uuid"
	"time"

	"starterkit/internal/modules/rbac"
	"starterkit/internal/modules/security"
	"starterkit/internal/modules/users"
)

// ConfigResponse is what the sign-in screens need before anyone is signed in.
type ConfigResponse struct {
	AllowRegistration bool              `json:"allowRegistration"`
	RequiredFields    []string          `json:"requiredFields"`
	Providers         []security.Method `json:"providers"`
	// Mobile is null where signing in by mobile number is switched off.
	Mobile *MobileConfig `json:"mobile"`
	// Passkeys says passkeys can be used.
	Passkeys bool `json:"passkeys"`
	// Captcha is null where no check that a person is asking is set up.
	Captcha *CaptchaConfig `json:"captcha"`
	// Modules are the optional modules the server is built with.
	Modules []string `json:"modules"`
}

// CaptchaConfig is what the screens need to show the check.
type CaptchaConfig struct {
	SiteKey string `json:"siteKey"`
}

// MobileConfig is where codes can be sent.
type MobileConfig struct {
	DefaultCountry string    `json:"defaultCountry"`
	Countries      []Country `json:"countries"`
}

// TeamResponse is one of the caller's teams.
type TeamResponse struct {
	ID         uuid.UUID  `json:"id"`
	Name       string     `json:"name"`
	Slug       string     `json:"slug"`
	IsPersonal bool       `json:"isPersonal"`
	LogoURL    *string    `json:"logoUrl"`
	RoleID     *uuid.UUID `json:"roleId"`
	RoleName   string     `json:"roleName"`
}

// SessionResponse is the body of GET /auth/me.
type SessionResponse struct {
	User users.Response `json:"user"`
	// Timezone is where the person is: screens show moments in it.
	Timezone string `json:"timezone"`
	// Language is the one the person chose to read the application in.
	Language string `json:"language"`
	// Permissions are those of the platform role: platform and own.
	Permissions  []rbac.Permission `json:"permissions"`
	Teams        []TeamResponse    `json:"teams"`
	ActiveTeamID *uuid.UUID        `json:"activeTeamId"`
	// TeamPermissions apply in the active team only.
	TeamPermissions []rbac.Permission `json:"teamPermissions"`
	// Support is set while someone else is viewing the application as this user.
	Support *SupportResponse `json:"support"`
}

// SupportResponse says who is viewing, and until when.
type SupportResponse struct {
	ByName string    `json:"byName"`
	EndsAt time.Time `json:"endsAt"`
}

// ResultResponse answers every step of signing in or joining. Session comes with "signed_in".
type ResultResponse struct {
	Status  Outcome          `json:"status"`
	Session *SessionResponse `json:"session,omitempty"`
}

type loginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
	Remember bool   `json:"remember"`
	// Link asks to connect the provider that is waiting, now that signing in proves the account.
	Link         bool   `json:"link"`
	CaptchaToken string `json:"captchaToken"`
}

type registerRequest struct {
	Details
	Password     string `json:"password"`
	CaptchaToken string `json:"captchaToken"`
}

type emailRequest struct {
	Email        string `json:"email"`
	CaptchaToken string `json:"captchaToken"`
}

type invitedRequest struct {
	Token string `json:"token"`
	Details
	Password string `json:"password"`
}

type acceptRequest struct {
	Token       string `json:"token"`
	Name        string `json:"name"`
	Password    string `json:"password"`
	AcceptTerms bool   `json:"acceptTerms"`
}

type tokenRequest struct {
	Token string `json:"token"`
}

type verifyEmailRequest struct {
	Token    string `json:"token"`
	Password string `json:"password"`
	Remember bool   `json:"remember"`
}

type emailLinkResponse struct {
	Email   string  `json:"email"`
	Purpose Purpose `json:"purpose"`
}

type resetRequest struct {
	Token    string `json:"token"`
	Password string `json:"password"`
}

type codeRequest struct {
	Phone        string `json:"phone"`
	Country      string `json:"country"`
	CaptchaToken string `json:"captchaToken"`
}

type codeResponse struct {
	Phone              string `json:"phone"`
	ResendAfterSeconds int    `json:"resendAfterSeconds"`
	ExpiresInSeconds   int    `json:"expiresInSeconds"`
}

type verifyCodeRequest struct {
	Phone    string `json:"phone"`
	Country  string `json:"country"`
	Code     string `json:"code"`
	Remember bool   `json:"remember"`
	Link     bool   `json:"link"`
}

type registrationResponse struct {
	Method security.Method `json:"method"`
	Email  string          `json:"email"`
	// EmailLocked means the provider vouches for the address, so it cannot be changed here.
	EmailLocked    bool     `json:"emailLocked"`
	Phone          string   `json:"phone"`
	FirstName      string   `json:"firstName"`
	LastName       string   `json:"lastName"`
	RequiredFields []string `json:"requiredFields"`
}

type linkResponse struct {
	Provider security.Method `json:"provider"`
	Email    string          `json:"email"`
}

type connectRequest struct {
	Next            string `json:"next"`
	CurrentPassword string `json:"currentPassword"`
}

type urlResponse struct {
	URL string `json:"url"`
}
