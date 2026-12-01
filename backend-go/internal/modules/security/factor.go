package security

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"image/png"
	"math/big"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/pquerna/otp"
	"github.com/pquerna/otp/totp"
	"github.com/redis/go-redis/v9"

	"starterkit/internal/modules/audit"
	"starterkit/internal/platform/database"
	"starterkit/internal/platform/secrets"
)

// The second step is a code from an authenticator app (TOTP, RFC 6238), with one-time recovery codes for when the app
// is not to hand.
const (
	period        = 30 // seconds each code is shown for
	recoveryCodes = 10
	setupLifetime = 10 * time.Minute
)

var (
	ErrFactorOn  = errors.New("two-step verification is on already")
	ErrFactorOff = errors.New("two-step verification is not on")
	ErrNoSetup   = errors.New("the setup has expired; start again")
	ErrWrongCode = errors.New("that code is wrong")
)

// TOTP is a stored authenticator.
type TOTP struct {
	Secret    []byte // encrypted
	EnabledAt time.Time
}

// FactorRepository stores second steps.
type FactorRepository interface {
	// TOTP returns ErrFactorOff if there is none.
	TOTP(context.Context, uuid.UUID) (TOTP, error)
	// InsertTOTP returns ErrFactorOn if there is one.
	InsertTOTP(ctx context.Context, userID uuid.UUID, secret []byte, step int64) error
	// ClaimStep reports false if this time step, or a later one, has been used.
	ClaimStep(ctx context.Context, userID uuid.UUID, step int64) (bool, error)
	// DeleteFactor removes the authenticator and recovery codes, reporting whether there was an authenticator.
	DeleteFactor(context.Context, uuid.UUID) (bool, error)
	ReplaceRecoveryCodes(ctx context.Context, userID uuid.UUID, hashes [][]byte) error
	UseRecoveryCode(ctx context.Context, userID uuid.UUID, hash []byte) (bool, error)
	RecoveryCodesLeft(context.Context, uuid.UUID) (int, error)
	// SealedSecrets lists stored authenticator secrets by user, those after one, and ReplaceSecret stores one anew
	// where the old still is.
	SealedSecrets(ctx context.Context, after uuid.UUID, limit int) ([]secrets.Stored, error)
	ReplaceSecret(ctx context.Context, old secrets.Stored, value []byte) (bool, error)
}

// Reseal puts every stored authenticator secret under the current encryption key.
func (f *Factors) Reseal(ctx context.Context) (secrets.Resealed, error) {
	return f.Box.Reseal(ctx, f.Repository.SealedSecrets, f.Repository.ReplaceSecret)
}

// Setups keeps, encrypted and briefly, the secret of an app not yet proved to work.
type Setups interface {
	Put(ctx context.Context, userID uuid.UUID, secret []byte, lifetime time.Duration) error
	// Get returns ErrNoSetup if there is none.
	Get(context.Context, uuid.UUID) ([]byte, error)
	Delete(context.Context, uuid.UUID) error
}

// RedisSetups keeps them in Redis.
type RedisSetups struct{ Client *redis.Client }

func setupKey(id uuid.UUID) string { return "totp:setup:" + id.String() }

// Put implements Setups.
func (r RedisSetups) Put(ctx context.Context, userID uuid.UUID, secret []byte, lifetime time.Duration) error {
	return r.Client.Set(ctx, setupKey(userID), secret, lifetime).Err()
}

// Get implements Setups.
func (r RedisSetups) Get(ctx context.Context, userID uuid.UUID) ([]byte, error) {
	secret, err := r.Client.Get(ctx, setupKey(userID)).Bytes()
	if errors.Is(err, redis.Nil) {
		return nil, ErrNoSetup
	}
	return secret, err
}

// Delete implements Setups.
func (r RedisSetups) Delete(ctx context.Context, userID uuid.UUID) error {
	return r.Client.Del(ctx, setupKey(userID)).Err()
}

// Factors manages the second step of signing in. It asks nobody whether they may: callers establish that.
type Factors struct {
	TX         database.Transactor
	Repository FactorRepository
	Setups     Setups
	Box        secrets.Box
	// MAC hashes recovery codes.
	MAC     secrets.MAC
	Auditor Auditor
}

// FactorStatus says whether the second step is on.
type FactorStatus struct {
	Enabled           bool
	EnabledAt         time.Time
	RecoveryCodesLeft int
}

// Status reports a user's second step.
func (f *Factors) Status(ctx context.Context, userID uuid.UUID) (FactorStatus, error) {
	stored, err := f.Repository.TOTP(ctx, userID)
	if errors.Is(err, ErrFactorOff) {
		return FactorStatus{}, nil
	}
	if err != nil {
		return FactorStatus{}, err
	}
	left, err := f.Repository.RecoveryCodesLeft(ctx, userID)
	if err != nil {
		return FactorStatus{}, err
	}
	return FactorStatus{Enabled: true, EnabledAt: stored.EnabledAt, RecoveryCodesLeft: left}, nil
}

// Enrollment is what an authenticator app is set up with.
type Enrollment struct {
	Secret string // to type in
	URL    string // otpauth://…
	QR     string // the URL as a picture, a "data:" address
}

// Setup makes a new secret. Nothing is switched on until Enable shows the app has it.
func (f *Factors) Setup(ctx context.Context, userID uuid.UUID, issuer, account string) (Enrollment, error) {
	if _, err := f.Repository.TOTP(ctx, userID); err == nil {
		return Enrollment{}, ErrFactorOn
	} else if !errors.Is(err, ErrFactorOff) {
		return Enrollment{}, err
	}
	key, err := totp.Generate(totp.GenerateOpts{
		// A colon would split the label the app shows.
		Issuer: strings.ReplaceAll(issuer, ":", " "), AccountName: strings.ReplaceAll(account, ":", " "),
		Period: period, SecretSize: 20, Digits: otp.DigitsSix, Algorithm: otp.AlgorithmSHA1,
	})
	if err != nil {
		return Enrollment{}, fmt.Errorf("make authenticator secret: %w", err)
	}
	if err := f.Setups.Put(ctx, userID, f.Box.Seal([]byte(key.Secret()), userID[:]), setupLifetime); err != nil {
		return Enrollment{}, err
	}
	picture, err := key.Image(220, 220)
	if err != nil {
		return Enrollment{}, fmt.Errorf("draw QR code: %w", err)
	}
	var encoded bytes.Buffer
	if err := png.Encode(&encoded, picture); err != nil {
		return Enrollment{}, fmt.Errorf("draw QR code: %w", err)
	}
	return Enrollment{
		Secret: key.Secret(), URL: key.URL(), QR: "data:image/png;base64," + base64.StdEncoding.EncodeToString(encoded.Bytes()),
	}, nil
}

// matching returns the time step whose code this is, allowing a clock a step out either way.
func matching(secret, code string, now time.Time) (int64, bool) {
	for _, offset := range []int64{0, -1, 1} {
		at := now.Add(time.Duration(offset*period) * time.Second)
		want, err := totp.GenerateCodeCustom(secret, at, totp.ValidateOpts{Period: period, Digits: otp.DigitsSix, Algorithm: otp.AlgorithmSHA1})
		if err == nil && subtle.ConstantTimeCompare([]byte(want), []byte(code)) == 1 {
			return at.Unix() / period, true
		}
	}
	return 0, false
}

// tidy removes what people add when typing a code.
func tidy(code string) string {
	return strings.ToLower(strings.NewReplacer(" ", "", "-", "").Replace(strings.TrimSpace(code)))
}

// No 0, o, 1, l or i, which are read wrongly.
const alphabet = "abcdefghjkmnpqrstuvwxyz23456789"

func newRecoveryCode() (string, error) {
	code := make([]byte, 10)
	for i := range code {
		n, err := rand.Int(rand.Reader, big.NewInt(int64(len(alphabet))))
		if err != nil {
			return "", err
		}
		code[i] = alphabet[n.Int64()]
	}
	return string(code[:5]) + "-" + string(code[5:]), nil
}

func (f *Factors) hash(userID uuid.UUID, code string) []byte {
	return f.MAC.Sum("recovery", userID.String(), tidy(code))
}

// replaceCodes makes a new set of recovery codes. Only their hashes are kept: they are shown now and never again.
func (f *Factors) replaceCodes(ctx context.Context, userID uuid.UUID) ([]string, error) {
	codes, hashes := make([]string, recoveryCodes), make([][]byte, recoveryCodes)
	for i := range codes {
		code, err := newRecoveryCode()
		if err != nil {
			return nil, err
		}
		codes[i], hashes[i] = code, f.hash(userID, code)
	}
	return codes, f.Repository.ReplaceRecoveryCodes(ctx, userID, hashes)
}

func (f *Factors) record(ctx context.Context, action string, userID uuid.UUID) error {
	return f.Auditor.Record(ctx, audit.Entry{Category: audit.Security, Action: action, TargetType: "user", TargetID: &userID})
}

// Enable switches the second step on once a code shows the app was set up, and returns the recovery codes.
func (f *Factors) Enable(ctx context.Context, userID uuid.UUID, code string) ([]string, error) {
	sealed, err := f.Setups.Get(ctx, userID)
	if err != nil {
		return nil, err
	}
	secret, err := f.Box.Open(sealed, userID[:])
	if err != nil {
		return nil, ErrNoSetup
	}
	step, ok := matching(string(secret), tidy(code), time.Now())
	if !ok {
		return nil, ErrWrongCode
	}
	var codes []string
	err = f.TX.InTx(ctx, func(ctx context.Context) error {
		if err := f.Repository.InsertTOTP(ctx, userID, sealed, step); err != nil {
			return err
		}
		if codes, err = f.replaceCodes(ctx, userID); err != nil {
			return err
		}
		return f.record(ctx, "mfa.enabled", userID)
	})
	if err != nil {
		return nil, err
	}
	return codes, f.Setups.Delete(ctx, userID)
}

// Verify accepts a code from the app, or a recovery code. Each works once.
func (f *Factors) Verify(ctx context.Context, userID uuid.UUID, code string) error {
	stored, err := f.Repository.TOTP(ctx, userID)
	if err != nil {
		return err
	}
	switch code = tidy(code); len(code) {
	case 6:
		secret, err := f.Box.Open(stored.Secret, userID[:])
		if err != nil {
			return fmt.Errorf("decrypt authenticator secret (was ENCRYPTION_KEY changed?): %w", err)
		}
		step, ok := matching(string(secret), code, time.Now())
		if !ok {
			return ErrWrongCode
		}
		claimed, err := f.Repository.ClaimStep(ctx, userID, step)
		if err == nil && !claimed {
			return ErrWrongCode
		}
		return err
	case 10:
		return f.TX.InTx(ctx, func(ctx context.Context) error {
			used, err := f.Repository.UseRecoveryCode(ctx, userID, f.hash(userID, code))
			if err != nil {
				return err
			}
			if !used {
				return ErrWrongCode
			}
			return f.record(ctx, "mfa.recovery_used", userID)
		})
	}
	return ErrWrongCode
}

// Disable switches the second step off.
func (f *Factors) Disable(ctx context.Context, userID uuid.UUID) error {
	return f.TX.InTx(ctx, func(ctx context.Context) error {
		was, err := f.Repository.DeleteFactor(ctx, userID)
		if err != nil || !was {
			return err
		}
		return f.record(ctx, "mfa.disabled", userID)
	})
}

// NewRecoveryCodes replaces the recovery codes. ErrFactorOff if the second step is off.
func (f *Factors) NewRecoveryCodes(ctx context.Context, userID uuid.UUID) ([]string, error) {
	var codes []string
	err := f.TX.InTx(ctx, func(ctx context.Context) error {
		if _, err := f.Repository.TOTP(ctx, userID); err != nil {
			return err
		}
		var err error
		if codes, err = f.replaceCodes(ctx, userID); err != nil {
			return err
		}
		return f.record(ctx, "mfa.recovery_codes", userID)
	})
	return codes, err
}
