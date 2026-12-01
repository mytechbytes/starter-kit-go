package users

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"starterkit/internal/modules/audit"
	"starterkit/internal/modules/files"
	"starterkit/internal/platform/imaging"
)

// Profile is what an account stores about the person beyond what every list shows.
type Profile struct {
	FirstName, LastName, DisplayName string
	Designation, Company, Country    *string
	Timezone, Language               string
	Address, City, Postcode          *string
	DateOfBirth                      *time.Time
	// Custom holds the values of the installation's own fields, by key.
	Custom   map[string]string
	AvatarID *uuid.UUID
}

// Field is a further profile field the installation asks for.
type Field struct {
	Key   string `json:"key"`
	Label string `json:"label"`
	// Type is "text", "number", "date" or "select".
	Type     string   `json:"type"`
	Options  []string `json:"options,omitempty"`
	Required bool     `json:"required"`
}

// Languages says which languages people may choose.
type Languages interface {
	Offered(context.Context) ([]string, error)
}

// ProfileInput is a profile as a person fills it in. An empty value clears what may be empty.
type ProfileInput struct {
	FirstName    string            `json:"firstName"`
	LastName     string            `json:"lastName"`
	Name         string            `json:"name"`
	JobTitle     string            `json:"jobTitle"`
	Company      string            `json:"company"`
	Timezone     string            `json:"timezone"`
	Language     string            `json:"language"`
	Country      string            `json:"country"`
	Address      string            `json:"address"`
	City         string            `json:"city"`
	Postcode     string            `json:"postcode"`
	DateOfBirth  string            `json:"dateOfBirth"`
	CustomFields map[string]string `json:"customFields"`
}

// InvalidProfile names each input that is wrong, with what is wrong with it.
type InvalidProfile map[string]string

func (p InvalidProfile) Error() string { return "the profile has mistakes" }

// ProfileFields reads the installation's own fields.
type ProfileFields interface {
	ProfileFields(context.Context) ([]Field, error)
}

// Pictures stores uploaded files.
type Pictures interface {
	Save(ctx context.Context, owner uuid.UUID, kind files.Kind, contentType, extension string, data []byte) (uuid.UUID, error)
	Delete(context.Context, uuid.UUID) error
}

func (in ProfileInput) check(fields []Field, now time.Time) (Profile, InvalidProfile) {
	problems := InvalidProfile{}
	text := func(name, value string, most int) *string {
		value = strings.TrimSpace(value)
		if utf8.RuneCountInString(value) > most {
			problems[name] = fmt.Sprintf("Use at most %d characters.", most)
		}
		return optional(value)
	}
	p := Profile{
		FirstName:   strings.TrimSpace(in.FirstName),
		LastName:    strings.TrimSpace(in.LastName),
		DisplayName: strings.TrimSpace(in.Name),
		Designation: text("jobTitle", in.JobTitle, 80),
		Company:     text("company", in.Company, 80),
		Address:     text("address", in.Address, 200),
		City:        text("city", in.City, 80),
		Postcode:    text("postcode", in.Postcode, 20),
		Country:     optional(strings.ToUpper(in.Country)),
		Timezone:    strings.TrimSpace(in.Timezone),
		Language:    strings.TrimSpace(in.Language),
		Custom:      map[string]string{},
	}
	text("firstName", in.FirstName, 80)
	text("lastName", in.LastName, 80)
	text("name", in.Name, 80)
	if p.DisplayName == "" {
		problems["name"] = "Enter a display name."
	}
	if p.Country != nil && !isCountry(*p.Country) {
		problems["country"] = "Choose a country."
	}
	// "Local" would mean the server's own zone.
	if _, err := time.LoadLocation(p.Timezone); err != nil || p.Timezone == "" || p.Timezone == "Local" {
		problems["timezone"] = "Choose a time zone."
	}
	if value := strings.TrimSpace(in.DateOfBirth); value != "" {
		born, err := time.Parse(time.DateOnly, value)
		if err != nil || born.After(now) || born.Year() < 1900 {
			problems["dateOfBirth"] = "Enter a date in the past."
		} else {
			p.DateOfBirth = &born
		}
	}
	for _, field := range fields {
		name := "customFields." + field.Key
		value := strings.TrimSpace(in.CustomFields[field.Key])
		if value == "" {
			if field.Required {
				problems[name] = "Fill in " + strings.ToLower(field.Label) + "."
			}
			continue
		}
		var wrong string
		switch field.Type {
		case "number":
			if _, err := strconv.ParseFloat(value, 64); err != nil || len(value) > 30 {
				wrong = "Enter a number."
			}
		case "date":
			if _, err := time.Parse(time.DateOnly, value); err != nil {
				wrong = "Enter a date."
			}
		case "select":
			if !slices.Contains(field.Options, value) {
				wrong = "Choose one of the options."
			}
		default:
			if utf8.RuneCountInString(value) > 200 {
				wrong = "Use at most 200 characters."
			}
		}
		if wrong != "" {
			problems[name] = wrong
		}
		p.Custom[field.Key] = value
	}
	// A value for a field that does not exist is a mistake, not something to drop quietly.
	for key := range in.CustomFields {
		if !slices.ContainsFunc(fields, func(f Field) bool { return f.Key == key }) {
			problems["customFields."+key] = "There is no such field."
		}
	}
	return p, problems
}

func isCountry(code string) bool {
	return len(code) == 2 && code[0] >= 'A' && code[0] <= 'Z' && code[1] >= 'A' && code[1] <= 'Z'
}

// Profile returns what an account stores about its person.
func (s *Service) Profile(ctx context.Context, id uuid.UUID) (Profile, error) {
	return s.repository.Profile(ctx, id)
}

// UpdateProfile saves a person's own changes. The caller has established that the profile is theirs to change.
// InvalidProfile if something is wrong.
func (s *Service) UpdateProfile(ctx context.Context, id uuid.UUID, fields []Field, input ProfileInput) error {
	profile, problems := input.check(fields, time.Now())
	current, err := s.repository.Profile(ctx, id)
	if err != nil {
		return err
	}
	// A language no longer offered stays with whoever has it.
	if profile.Language != current.Language {
		if err := s.checkLanguage(ctx, profile.Language, problems); err != nil {
			return err
		}
	}
	if len(problems) > 0 {
		return problems
	}
	return s.tx.InTx(ctx, func(ctx context.Context) error {
		if err := s.repository.UpdateProfile(ctx, id, profile); err != nil {
			return err
		}
		return s.record(ctx, "profile.updated", id)
	})
}

func (s *Service) checkLanguage(ctx context.Context, language string, problems InvalidProfile) error {
	offered, err := s.languages.Offered(ctx)
	if err == nil && !slices.Contains(offered, language) {
		problems["language"] = "Choose a language."
	}
	return err
}

// SetLanguage changes only the language a person reads the application in.
func (s *Service) SetLanguage(ctx context.Context, id uuid.UUID, language string) error {
	problems := InvalidProfile{}
	if err := s.checkLanguage(ctx, language, problems); err != nil {
		return err
	}
	if len(problems) > 0 {
		return problems
	}
	return s.tx.InTx(ctx, func(ctx context.Context) error {
		if err := s.repository.SetLanguage(ctx, id, language); err != nil {
			return err
		}
		return s.record(ctx, "profile.updated", id)
	})
}

// The picture kept is this many pixels each way.
const avatarSize = 256

// SetPicture replaces a person's picture with the middle of the uploaded one. imaging.ErrUnsupported or
// imaging.ErrTooLarge for a file that cannot be used.
func (s *Service) SetPicture(ctx context.Context, id uuid.UUID, upload []byte) error {
	picture, err := imaging.Square(upload, avatarSize)
	if err != nil {
		return err
	}
	return s.tx.InTx(ctx, func(ctx context.Context) error {
		old, err := s.repository.LockPicture(ctx, id)
		if err != nil {
			return err
		}
		saved, err := s.pictures.Save(ctx, id, files.Avatar, "image/jpeg", ".jpg", picture)
		if err != nil {
			return err
		}
		return s.swapPicture(ctx, id, old, &saved, "profile.picture_changed")
	})
}

// RemovePicture takes the picture away.
func (s *Service) RemovePicture(ctx context.Context, id uuid.UUID) error {
	return s.tx.InTx(ctx, func(ctx context.Context) error {
		old, err := s.repository.LockPicture(ctx, id)
		if err != nil || old == nil {
			return err
		}
		return s.swapPicture(ctx, id, old, nil, "profile.picture_removed")
	})
}

func (s *Service) swapPicture(ctx context.Context, id uuid.UUID, old, next *uuid.UUID, action string) error {
	if err := s.repository.SetPicture(ctx, id, next); err != nil {
		return err
	}
	if old != nil {
		if err := s.pictures.Delete(ctx, *old); err != nil {
			return err
		}
	}
	return s.record(ctx, action, id)
}

// ChangeEmail gives an account an address shown to be the person's. ErrEmailTaken or ErrNotFound.
func (s *Service) ChangeEmail(ctx context.Context, id uuid.UUID, email string) error {
	return s.changed(ctx, id, "user.email_changed", func(ctx context.Context) (bool, error) {
		return s.repository.ChangeEmail(ctx, id, email)
	})
}

// SetPhone gives an account a mobile number shown to be the person's. ErrPhoneTaken or ErrNotFound.
func (s *Service) SetPhone(ctx context.Context, id uuid.UUID, phone string) error {
	return s.changed(ctx, id, "user.phone_changed", func(ctx context.Context) (bool, error) {
		return s.repository.SetPhone(ctx, id, phone)
	})
}

// RemovePhone takes away the mobile number.
func (s *Service) RemovePhone(ctx context.Context, id uuid.UUID) error {
	return s.changed(ctx, id, "user.phone_removed", func(ctx context.Context) (bool, error) {
		return true, s.repository.ClearPhone(ctx, id)
	})
}

// Deactivate stops an active account being used, keeping everything in it. ErrNotFound if it was not active.
func (s *Service) Deactivate(ctx context.Context, id uuid.UUID) error {
	return s.changed(ctx, id, "user.deactivated", func(ctx context.Context) (bool, error) {
		return s.repository.Deactivate(ctx, id)
	})
}

// Erase deletes an account and removes what says who the person was. The record itself stays, for what refers to it.
func (s *Service) Erase(ctx context.Context, id uuid.UUID) error {
	return s.erase(ctx, id, "user.deleted")
}

// EraseDeleted does the same to an account deleted before and kept until now.
func (s *Service) EraseDeleted(ctx context.Context, id uuid.UUID) error {
	return s.erase(ctx, id, "user.erased")
}

func (s *Service) erase(ctx context.Context, id uuid.UUID, action string) error {
	return s.tx.InTx(ctx, func(ctx context.Context) error {
		picture, err := s.repository.LockPicture(ctx, id)
		if err != nil {
			return err
		}
		if err := s.changed(ctx, id, action, func(ctx context.Context) (bool, error) {
			return s.repository.Erase(ctx, id)
		}); err != nil {
			return err
		}
		if picture != nil {
			return s.pictures.Delete(ctx, *picture)
		}
		return nil
	})
}

func (s *Service) changed(ctx context.Context, id uuid.UUID, action string, change func(context.Context) (bool, error)) error {
	return s.tx.InTx(ctx, func(ctx context.Context) error {
		done, err := change(ctx)
		if err != nil {
			return err
		}
		if !done {
			return ErrNotFound
		}
		return s.auditor.Record(ctx, audit.Entry{Category: audit.Account, Action: action, TargetType: "user", TargetID: &id})
	})
}

// Completion says how much of a profile has been filled in.
type Completion struct {
	Percent int      `json:"percent"`
	Missing []string `json:"missing"`
}

// CompletionOf counts what makes a profile complete: the things people look for, and the installation's required
// fields.
func CompletionOf(a Account, p Profile, fields []Field) Completion {
	type part struct {
		label string
		done  bool
	}
	filled := func(v *string) bool { return v != nil && *v != "" }
	parts := []part{
		{"Picture", p.AvatarID != nil},
		{"First name", p.FirstName != ""},
		{"Last name", p.LastName != ""},
		{"Confirmed email", a.Email != nil && a.EmailVerifiedAt != nil},
		{"Mobile number", a.Phone != nil},
		{"Job title", filled(p.Designation)},
		{"Company", filled(p.Company)},
		{"Country", filled(p.Country)},
	}
	for _, f := range fields {
		if f.Required {
			parts = append(parts, part{f.Label, p.Custom[f.Key] != ""})
		}
	}
	done := Completion{Missing: []string{}}
	for _, part := range parts {
		if !part.done {
			done.Missing = append(done.Missing, part.label)
		}
	}
	done.Percent = 100 * (len(parts) - len(done.Missing)) / len(parts)
	return done
}

// ErrNoPicture is returned for an upload without a file.
var ErrNoPicture = errors.New("choose a picture to upload")
