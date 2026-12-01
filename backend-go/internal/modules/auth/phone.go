package auth

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"math/big"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/nyaruka/phonenumbers"

	"starterkit/internal/modules/notifications"
	"starterkit/internal/modules/security"
	"starterkit/internal/modules/users"
	"starterkit/internal/platform/config"
	"starterkit/internal/platform/httpx"
	"starterkit/internal/platform/ratelimit"
)

// The rules for codes sent to mobile numbers.
const (
	codeDigits   = 6
	CodeLifetime = 5 * time.Minute
	CodeResend   = time.Minute
	codeTries    = 5
)

var (
	codeCooldown      = ratelimit.Rule{Name: "otp_cooldown", Max: 1, Window: CodeResend}
	codesPerHour      = ratelimit.Rule{Name: "otp_phone_hour", Max: 5, Window: time.Hour}
	codesPerDay       = ratelimit.Rule{Name: "otp_phone_day", Max: 10, Window: 24 * time.Hour}
	codesFromAddress  = ratelimit.Rule{Name: "otp_ip", Max: 20, Window: time.Hour}
	triesFromAddress  = ratelimit.Rule{Name: "otp_verify_ip", Max: 60, Window: 15 * time.Minute}
	errPhoneCountry   = errors.New("codes are not sent to this country")
	errPhoneMalformed = errors.New("not a mobile number")
)

// Country is a country codes can be sent to.
type Country struct {
	Code     string `json:"code"`     // ISO 3166, such as "IN"
	DialCode string `json:"dialCode"` // such as "+91"
}

// Countries lists where codes may be sent.
func Countries(c config.SMS) []Country {
	regions := c.AllowedCountries
	if len(regions) == 0 {
		for region := range phonenumbers.GetSupportedRegions() {
			regions = append(regions, region)
		}
	}
	out := make([]Country, 0, len(regions))
	for _, region := range regions {
		if code := phonenumbers.GetCountryCodeForRegion(region); code != 0 {
			out = append(out, Country{Code: region, DialCode: "+" + strconv.Itoa(code)})
		}
	}
	slices.SortFunc(out, func(a, b Country) int { return strings.Compare(a.Code, b.Code) })
	return out
}

// parsePhone reads a number written either way, "+91 90000 00000" or as it is dialled in the country, and returns it in
// international form.
func parsePhone(number, country string, c config.SMS) (string, error) {
	if country == "" {
		country = c.DefaultCountry
	}
	parsed, err := phonenumbers.Parse(number, strings.ToUpper(country))
	if err != nil || !phonenumbers.IsValidNumber(parsed) {
		return "", errPhoneMalformed
	}
	// A line that cannot receive text messages is refused where it can be told apart.
	switch phonenumbers.GetNumberType(parsed) {
	case phonenumbers.MOBILE, phonenumbers.FIXED_LINE_OR_MOBILE, phonenumbers.PERSONAL_NUMBER:
	default:
		return "", errPhoneMalformed
	}
	if len(c.AllowedCountries) > 0 && !slices.Contains(c.AllowedCountries, phonenumbers.GetRegionCodeForNumber(parsed)) {
		return "", errPhoneCountry
	}
	return phonenumbers.Format(parsed, phonenumbers.E164), nil
}

func (s *Service) phone(number, country string) (string, error) {
	if s.o.SMS.Provider == "" {
		return "", httpx.NotFound()
	}
	phone, err := parsePhone(number, country, s.o.SMS)
	switch {
	case errors.Is(err, errPhoneCountry):
		return "", httpx.InvalidField("phone", "Codes cannot be sent to this country.")
	case err != nil:
		return "", httpx.InvalidField("phone", "Enter a valid mobile number.")
	}
	return phone, nil
}

func newCode() (string, error) {
	n, err := rand.Int(rand.Reader, big.NewInt(1_000_000))
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%0*d", codeDigits, n), nil
}

// RequestCode sends a code to a mobile number. It is the first step of both signing in and joining, and answers the
// same whether or not the number has an account.
func (s *Service) RequestCode(ctx context.Context, number, country, human string) (string, error) {
	if err := s.allowed(ctx, security.OTP); err != nil {
		return "", err
	}
	phone, err := s.phone(number, country)
	if err != nil {
		return "", err
	}
	if err := s.messageAsked(ctx, HumanCode, human); err != nil {
		return "", err
	}
	if err := s.sendLimits(ctx, phone); err != nil {
		return "", err
	}
	subject := s.subject(phone)
	return phone, s.sendCode(ctx, subject, phone, purposeSignIn, func(ctx context.Context) (*uuid.UUID, error) {
		account, err := s.o.Accounts.FindByPhone(ctx, phone)
		if notFound(err) {
			return nil, nil
		}
		return &account.ID, err
	})
}

// What a code is for, as recorded.
const (
	purposeSignIn = "sign_in"
	purposeChange = "change_phone"
)

// sendCode makes a code, keeps its hash under key and sends it. owner names the account it concerns, if there is one.
func (s *Service) sendCode(ctx context.Context, key, phone, purpose string, owner func(context.Context) (*uuid.UUID, error)) error {
	code, err := newCode()
	if err != nil {
		return err
	}
	// The key is part of the hash, so that a code for one purpose is no use for another.
	if err := s.o.Codes.Put(ctx, key, s.o.MAC.Sum("code", key, code), CodeLifetime); err != nil {
		return err
	}
	expires := time.Now().Add(CodeLifetime)
	return s.o.TX.InTx(ctx, func(ctx context.Context) error {
		userID, err := owner(ctx)
		if err != nil {
			return err
		}
		if err := s.o.Repository.RecordCodeSent(ctx, userID, phone, purpose, ipOf(ctx), expires); err != nil {
			return err
		}
		return s.o.Messages.Send(ctx, notifications.Message{
			Channel: notifications.SMS, To: phone, UserID: userID, Event: notifications.SignInCode, ExpiresAt: expires,
			Data: map[string]string{"Code": code, "Minutes": strconv.Itoa(int(CodeLifetime.Minutes()))},
		})
	})
}

// tryCode checks a code against the one waiting under key, records the try, and says what was wrong.
func (s *Service) tryCode(ctx context.Context, key, phone, purpose, code string) (CodeCheck, error) {
	check, remaining, err := s.o.Codes.Check(ctx, key, s.o.MAC.Sum("code", key, strings.TrimSpace(code)), codeTries)
	if err != nil {
		return check, err
	}
	status := map[CodeCheck]string{CodeRight: "verified", CodeWrong: "sent", CodeSpent: "locked"}[check]
	if status != "" {
		if err := s.o.Repository.RecordCodeTried(ctx, phone, purpose, status); err != nil {
			return check, err
		}
	}
	switch check {
	case CodeRight:
		return check, nil
	case CodeWrong:
		tries := "tries"
		if remaining == 1 {
			tries = "try"
		}
		return check, wrongCode(fmt.Sprintf("That code is wrong. %d %s left.", remaining, tries))
	case CodeSpent:
		return check, wrongCode("Too many wrong codes. Ask for a new one.")
	}
	return check, wrongCode("That code is wrong or has expired. Ask for a new one.")
}

// sendLimits count a code about to be sent against every limit on sending.
func (s *Service) sendLimits(ctx context.Context, phone string) error {
	if err := s.limit(ctx, codesFromAddress, caller(ctx)); err != nil {
		return err
	}
	for _, rule := range []ratelimit.Rule{codeCooldown, codesPerHour, codesPerDay} {
		if err := s.limit(ctx, rule, s.subject(phone)); err != nil {
			return err
		}
	}
	return nil
}

func wrongCode(message string) error {
	e := httpx.InvalidField("code", message)
	e.Code = httpx.CodeInvalidCode
	return e
}

// VerifyCode tries a code. A right one signs in the account of the number, or leads on to joining.
func (s *Service) VerifyCode(ctx context.Context, number, country, code string, remember bool, link string) (Result, error) {
	if err := s.allowed(ctx, security.OTP); err != nil {
		return Result{}, err
	}
	phone, err := s.phone(number, country)
	if err != nil {
		return Result{}, err
	}
	if err := s.limit(ctx, triesFromAddress, caller(ctx)); err != nil {
		return Result{}, err
	}
	check, wrong := s.tryCode(ctx, s.subject(phone), phone, purposeSignIn, code)
	if wrong != nil && check == CodeRight {
		return Result{}, wrong
	}
	account, findErr := s.o.Accounts.FindByPhone(ctx, phone)
	if findErr != nil && !notFound(findErr) {
		return Result{}, findErr
	}
	if wrong != nil {
		var userID *uuid.UUID
		if findErr == nil {
			userID = &account.ID
		}
		if err := s.failed(ctx, userID, phone, security.OTP, "wrong_code"); err != nil {
			return Result{}, err
		}
		return Result{}, wrong
	}

	if findErr == nil {
		if account.Status == users.Pending {
			if err := s.o.TX.InTx(ctx, func(ctx context.Context) error { return s.activate(as(ctx, account.ID), &account) }); err != nil {
				return Result{}, err
			}
		}
		return s.completeSignIn(ctx, account, security.OTP, remember, phone, link)
	}
	allowed, err := s.o.Settings.AllowRegistration(ctx)
	if err != nil {
		return Result{}, err
	}
	if !allowed {
		return Result{}, closed()
	}
	return s.awaitRegistration(ctx, Registration{Method: security.OTP, Phone: phone, Remember: remember})
}
