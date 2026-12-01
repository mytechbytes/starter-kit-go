package security

import (
	"errors"
	"fmt"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

const issuer = "starterkit"

// Signer makes and checks access tokens. They carry who and which session, and nothing else: permissions are read when
// needed.
type Signer struct{ Key []byte }

type claims struct {
	jwt.RegisteredClaims
	SessionID uuid.UUID `json:"sid"`
	// Support marks a view of the account by someone else, which is looked up afresh each time.
	Support bool `json:"sup,omitempty"`
}

// Sign makes a token that is accepted until expires.
func (s Signer) Sign(userID, sessionID uuid.UUID, expires time.Time) (string, error) {
	return s.sign(userID, sessionID, expires, false)
}

// SignSupport makes the token of a view of someone else's account.
func (s Signer) SignSupport(userID, sessionID uuid.UUID, expires time.Time) (string, error) {
	return s.sign(userID, sessionID, expires, true)
}

func (s Signer) sign(userID, sessionID uuid.UUID, expires time.Time, support bool) (string, error) {
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims{
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer: issuer, Subject: userID.String(), Audience: jwt.ClaimStrings{issuer},
			IssuedAt: jwt.NewNumericDate(time.Now()), ExpiresAt: jwt.NewNumericDate(expires),
		},
		SessionID: sessionID,
		Support:   support,
	})
	signed, err := token.SignedString(s.Key)
	if err != nil {
		return "", fmt.Errorf("sign access token: %w", err)
	}
	return signed, nil
}

// Verify checks signature, kind and dates.
func (s Signer) Verify(token string) (userID, sessionID uuid.UUID, err error) {
	userID, sessionID, _, err = s.Read(token)
	return userID, sessionID, err
}

// Read is Verify, also saying whether the token is a view of someone else's account.
func (s Signer) Read(token string) (userID, sessionID uuid.UUID, support bool, err error) {
	var c claims
	_, err = jwt.ParseWithClaims(token, &c, func(*jwt.Token) (any, error) { return s.Key, nil },
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}), jwt.WithIssuer(issuer), jwt.WithAudience(issuer),
		jwt.WithExpirationRequired())
	if err != nil {
		return uuid.Nil, uuid.Nil, false, err
	}
	userID, err = uuid.Parse(c.Subject)
	if err != nil || c.SessionID == uuid.Nil {
		return uuid.Nil, uuid.Nil, false, errors.New("access token names nobody")
	}
	return userID, c.SessionID, c.Support, nil
}
