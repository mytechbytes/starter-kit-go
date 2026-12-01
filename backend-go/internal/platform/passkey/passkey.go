// Package passkey is what the application needs of passkeys (WebAuthn): the questions a browser is asked, and the
// checking of what it answers. The cryptography and the protocol are go-webauthn's.
//
// Every ceremony asks the device to make sure of its user, by fingerprint, face or PIN, and refuses an answer that does
// not say it did. A passkey so used proves both that someone holds the device and that they can unlock it.
package passkey

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/url"
	"time"

	"github.com/go-webauthn/webauthn/protocol"
	"github.com/go-webauthn/webauthn/webauthn"
)

// Lifetime is how long a person has to answer.
const Lifetime = 5 * time.Minute

var (
	// ErrRejected means an answer does not hold.
	ErrRejected = errors.New("the passkey's answer does not hold")
	// ErrCloned means a passkey counted backwards, as a copy of it would.
	ErrCloned = errors.New("this passkey may have been copied")
)

// Credential is a passkey as it is kept.
type Credential struct {
	// ID is the passkey's name for itself.
	ID []byte
	// Data is what is needed to check its answers: public, and kept as given.
	Data []byte
	// Synced says the passkey is backed up beyond the one device.
	Synced bool
}

// User is a person as a passkey knows them.
type User struct {
	// Handle is kept on the device and given back when signing in. It says nothing about the person.
	Handle      []byte
	Name        string
	DisplayName string
	Credentials []Credential
}

type member struct {
	user        User
	credentials []webauthn.Credential
}

func (m member) WebAuthnID() []byte                         { return m.user.Handle }
func (m member) WebAuthnName() string                       { return m.user.Name }
func (m member) WebAuthnDisplayName() string                { return m.user.DisplayName }
func (m member) WebAuthnCredentials() []webauthn.Credential { return m.credentials }

func (u User) member() (member, error) {
	m := member{user: u, credentials: make([]webauthn.Credential, len(u.Credentials))}
	for i, c := range u.Credentials {
		if err := json.Unmarshal(c.Data, &m.credentials[i]); err != nil {
			return m, fmt.Errorf("read a passkey: %w", err)
		}
	}
	return m, nil
}

// Service asks and checks for one application.
type Service struct{ w *webauthn.WebAuthn }

// New returns a Service for the application at origin, such as https://app.example.com. Browsers offer passkeys to a
// host name only, and without https to localhost only.
func New(origin string) (*Service, error) {
	u, err := url.Parse(origin)
	if err != nil || u.Hostname() == "" {
		return nil, fmt.Errorf("passkeys: %q is not an address", origin)
	}
	if net.ParseIP(u.Hostname()) != nil {
		return nil, fmt.Errorf("passkeys need a host name, not the address %s", u.Hostname())
	}
	limit := webauthn.TimeoutConfig{Enforce: true, Timeout: Lifetime, TimeoutUVD: Lifetime}
	w, err := webauthn.New(&webauthn.Config{
		RPID: u.Hostname(), RPDisplayName: u.Hostname(), RPOrigins: []string{origin},
		// Which make of device it is does not matter here, so it is not asked.
		AttestationPreference: protocol.PreferNoAttestation,
		Timeouts:              webauthn.TimeoutsConfig{Login: limit, Registration: limit},
	})
	if err != nil {
		return nil, fmt.Errorf("passkeys: %w", err)
	}
	return &Service{w}, nil
}

// question turns what is to be asked, and what must be kept to check the answer, into bytes.
func question(options any, session *webauthn.SessionData, err error) (json.RawMessage, []byte, error) {
	if err != nil {
		return nil, nil, fmt.Errorf("passkeys: %w", err)
	}
	asked, err := json.Marshal(options)
	if err != nil {
		return nil, nil, err
	}
	kept, err := json.Marshal(session)
	return asked, kept, err
}

func kept(state []byte) (webauthn.SessionData, error) {
	var session webauthn.SessionData
	err := json.Unmarshal(state, &session)
	return session, err
}

func credential(c *webauthn.Credential) (Credential, error) {
	data, err := json.Marshal(c)
	if err != nil {
		return Credential{}, err
	}
	return Credential{ID: c.ID, Data: data, Synced: c.Flags.BackupState}, nil
}

func rejected(err error) error { return fmt.Errorf("%w: %w", ErrRejected, err) }

// Register asks for a new passkey for a person: the options a browser takes, and the state to keep. A device holding one
// of theirs already declines.
func (s *Service) Register(user User) (options json.RawMessage, state []byte, err error) {
	m, err := user.member()
	if err != nil {
		return nil, nil, err
	}
	exclude := make([]protocol.CredentialDescriptor, len(m.credentials))
	for i, c := range m.credentials {
		exclude[i] = c.Descriptor()
	}
	creation, session, err := s.w.BeginRegistration(m,
		webauthn.WithExclusions(exclude),
		webauthn.WithAuthenticatorSelection(protocol.AuthenticatorSelection{
			// Kept on the device with who it is for, so that signing in needs no address typed.
			ResidentKey:        protocol.ResidentKeyRequirementRequired,
			RequireResidentKey: protocol.ResidentKeyRequired(),
			UserVerification:   protocol.VerificationRequired,
		}))
	return question(creation, session, err)
}

// Registered checks the browser's answer and returns the passkey made.
func (s *Service) Registered(user User, state, answer []byte) (Credential, error) {
	m, err := user.member()
	if err != nil {
		return Credential{}, err
	}
	session, err := kept(state)
	if err != nil {
		return Credential{}, err
	}
	parsed, err := protocol.ParseCredentialCreationResponseBytes(answer)
	if err != nil {
		return Credential{}, rejected(err)
	}
	made, err := s.w.CreateCredential(m, session, parsed)
	if err != nil {
		return Credential{}, rejected(err)
	}
	return credential(made)
}

// SignIn asks whoever is there for any passkey of theirs.
func (s *Service) SignIn() (options json.RawMessage, state []byte, err error) {
	return question(s.w.BeginDiscoverableLogin(webauthn.WithUserVerification(protocol.VerificationRequired)))
}

// SignedIn checks the answer. find returns the person a handle is of, with their passkeys. It returns that person's
// handle and the passkey used, as it is now to be kept.
func (s *Service) SignedIn(state, answer []byte, find func(handle []byte) (User, error)) ([]byte, Credential, error) {
	session, err := kept(state)
	if err != nil {
		return nil, Credential{}, err
	}
	parsed, err := protocol.ParseCredentialRequestResponseBytes(answer)
	if err != nil {
		return nil, Credential{}, rejected(err)
	}
	var fault error
	user, used, err := s.w.ValidatePasskeyLogin(func(_, handle []byte) (webauthn.User, error) {
		found, err := find(handle)
		if err != nil {
			fault = err
			return nil, err
		}
		return found.member()
	}, session, parsed)
	if fault != nil && !errors.Is(fault, ErrRejected) {
		return nil, Credential{}, fault
	}
	if err != nil {
		return nil, Credential{}, rejected(err)
	}
	return s.used(user.WebAuthnID(), used)
}

// Confirm asks one person for one of their passkeys.
func (s *Service) Confirm(user User) (options json.RawMessage, state []byte, err error) {
	m, err := user.member()
	if err != nil {
		return nil, nil, err
	}
	return question(s.w.BeginLogin(m, webauthn.WithUserVerification(protocol.VerificationRequired)))
}

// Confirmed checks that answer is theirs.
func (s *Service) Confirmed(user User, state, answer []byte) (Credential, error) {
	m, err := user.member()
	if err != nil {
		return Credential{}, err
	}
	session, err := kept(state)
	if err != nil {
		return Credential{}, err
	}
	parsed, err := protocol.ParseCredentialRequestResponseBytes(answer)
	if err != nil {
		return Credential{}, rejected(err)
	}
	used, err := s.w.ValidateLogin(m, session, parsed)
	if err != nil {
		return Credential{}, rejected(err)
	}
	_, c, err := s.used(user.Handle, used)
	return c, err
}

func (s *Service) used(handle []byte, used *webauthn.Credential) ([]byte, Credential, error) {
	if used.Authenticator.CloneWarning {
		return handle, Credential{ID: used.ID}, ErrCloned
	}
	c, err := credential(used)
	return handle, c, err
}
