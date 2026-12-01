package auth

import (
	"context"
	"errors"
	"net/netip"
	"time"

	"github.com/google/uuid"

	"starterkit/internal/modules/security"
)

// Purpose is what an emailed link confirms.
type Purpose string

const (
	// ForRegistration confirms a new account. Whoever follows it must also know the password chosen.
	ForRegistration Purpose = "register"
	// ForAddress confirms an address of an account that exists. Whoever follows it must be signed in to that account.
	ForAddress Purpose = "add"
	// ForChange confirms a new address that is to replace an account's. Like ForAddress, it needs the person signed in.
	ForChange Purpose = "change"
	// ForRecovery moves an account to a new address for someone who cannot sign in. An administrator starts it; whoever
	// follows the link chooses a new password.
	ForRecovery Purpose = "recover"
)

// EmailLink is a link that was emailed and still works.
type EmailLink struct {
	ID      uuid.UUID
	UserID  uuid.UUID
	Email   string
	Purpose Purpose
}

// ResetLink is a password link that still works.
type ResetLink struct {
	ID     uuid.UUID
	UserID uuid.UUID
}

// Invitation is an open invitation to take up an account.
type Invitation struct {
	ID     uuid.UUID
	UserID uuid.UUID
	// InvitedBy is nil for one the program made.
	InvitedBy *uuid.UUID
}

// Identity is a provider connected to an account.
type Identity struct {
	ID       uuid.UUID
	UserID   uuid.UUID
	Provider security.Method
}

// Connection is a provider connected to an account, as its person sees it.
type Connection struct {
	Provider    security.Method `json:"provider"`
	Email       *string         `json:"email"`
	ConnectedAt time.Time       `json:"connectedAt"`
	LastUsedAt  *time.Time      `json:"lastUsedAt"`
}

// Consent is a document someone accepted.
type Consent struct {
	Document   string    `json:"document"`
	Version    string    `json:"version"`
	AcceptedAt time.Time `json:"acceptedAt"`
}

var (
	// ErrNotFound means there is no such link or identity.
	ErrNotFound = errors.New("not found")
	// ErrIdentityTaken means the identity, or the provider for this account, is connected already.
	ErrIdentityTaken = errors.New("this sign-in is connected already")
)

// Repository stores what people sign in with.
type Repository interface {
	CredentialRepository

	// PruneCodes removes the records of codes sent before a time; PruneLinks every kind of emailed link that ran out
	// before it. Both say how many went.
	PruneCodes(ctx context.Context, before time.Time) (int64, error)
	PruneLinks(ctx context.Context, before time.Time) (int64, error)

	// EndEmailLinks makes earlier links of this purpose stop working.
	EndEmailLinks(ctx context.Context, userID uuid.UUID, purpose Purpose) error
	AddEmailLink(ctx context.Context, link EmailLink, tokenHash []byte, expires time.Time) error
	// FindEmailLink returns ErrNotFound for a link used, replaced or out of date.
	FindEmailLink(ctx context.Context, tokenHash []byte) (EmailLink, error)
	// UseEmailLink reports whether the link still worked.
	UseEmailLink(context.Context, uuid.UUID) (bool, error)

	EndResetLinks(context.Context, uuid.UUID) error
	// An invitation is how a person an administrator added takes up the account. FindInvitation returns ErrNotFound
	// for one that is used, withdrawn or past its time.
	EndInvitations(context.Context, uuid.UUID) error
	AddInvitation(ctx context.Context, invitation Invitation, tokenHash []byte, expires time.Time) error
	FindInvitation(ctx context.Context, tokenHash []byte) (Invitation, error)
	// UseInvitation reports whether it was still open.
	UseInvitation(context.Context, uuid.UUID) (bool, error)
	AddResetLink(ctx context.Context, link ResetLink, tokenHash []byte, expires time.Time) error
	FindResetLink(ctx context.Context, tokenHash []byte) (ResetLink, error)
	UseResetLink(context.Context, uuid.UUID) (bool, error)

	// FindIdentity returns ErrNotFound if the provider's person is not connected to an account.
	FindIdentity(ctx context.Context, issuer, subject string) (Identity, error)
	// AddIdentity returns ErrIdentityTaken if either side is connected already.
	AddIdentity(ctx context.Context, id, userID uuid.UUID, external ExternalIdentity) error
	TouchIdentity(ctx context.Context, id uuid.UUID, external ExternalIdentity) error
	RemoveIdentities(context.Context, uuid.UUID) error

	// Passkeys lists an account's, oldest first.
	Passkeys(context.Context, uuid.UUID) ([]Passkey, error)
	// AddPasskey returns ErrPasskeyTaken if the passkey is kept already.
	AddPasskey(context.Context, Passkey) error
	// UsePasskey keeps what a passkey now says of itself and notes that it was used.
	UsePasskey(ctx context.Context, userID uuid.UUID, credentialID, data []byte, synced bool) error
	// RemovePasskey reports whether the account had it.
	RemovePasskey(ctx context.Context, userID, id uuid.UUID) (bool, error)
	RemovePasskeys(context.Context, uuid.UUID) error

	// AddConsent notes that a version of a document was accepted.
	AddConsent(ctx context.Context, userID uuid.UUID, document, version string, ip netip.Addr) error

	RecordCodeSent(ctx context.Context, userID *uuid.UUID, phone, purpose string, ip netip.Addr, expires time.Time) error
	// RecordCodeTried notes what became of the newest code for a number: "sent" if more tries remain.
	RecordCodeTried(ctx context.Context, phone, purpose, status string) error

	RemovePassword(context.Context, uuid.UUID) error
	// OpenEmailLink returns the working link of a purpose, or ErrNotFound.
	OpenEmailLink(ctx context.Context, userID uuid.UUID, purpose Purpose) (EmailLink, error)
	Identities(context.Context, uuid.UUID) ([]Connection, error)
	// RemoveIdentity reports whether the provider was connected.
	RemoveIdentity(ctx context.Context, userID uuid.UUID, provider security.Method) (bool, error)
	Consents(context.Context, uuid.UUID) ([]Consent, error)
	// Erase removes links, codes and the addresses consents were given from. phone also removes records of codes sent to
	// the number before it had an account.
	Erase(ctx context.Context, userID uuid.UUID, phone string) error
}
