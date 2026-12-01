// Package announcements keeps messages from administrators to everyone, or to those with one role, shown inside the
// application between two dates until each reader puts them away. Nothing is sent: they are read where they are.
package announcements

import (
	"context"
	"errors"
	"maps"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"starterkit/internal/modules/audit"
	"starterkit/internal/modules/rbac"
	"starterkit/internal/platform/database"
	"starterkit/internal/platform/httpx"
	"starterkit/internal/shared/principal"
)

// What guards the writing of announcements. Reading those meant for you needs only to be signed in.
const (
	Read   rbac.Permission = "platform:announcements.announcement.read"
	Update rbac.Permission = "platform:announcements.announcement.update"
)

// Level is how much an announcement matters.
type Level string

const (
	Info    Level = "info"
	Warning Level = "warning"
)

// Limits on what can be written.
const (
	MaxTitle = 120
	MaxBody  = 1000
	// MaxShown is how many a reader is shown at once, the newest first.
	MaxShown = 5
)

// source is the language every announcement has.
const source = "en"

// Text is an announcement in one language.
type Text struct {
	Title string `json:"title"`
	Body  string `json:"body"`
}

// Announcement is a message and when and to whom it is shown.
type Announcement struct {
	ID    uuid.UUID
	Level Level
	// RoleID is the platform role it is for; empty for everyone. RoleName is read with it.
	RoleID   *uuid.UUID
	RoleName string
	StartsAt time.Time
	// EndsAt is empty for one shown until it is removed.
	EndsAt *time.Time
	Texts  map[string]Text
	// CreatedByName is who wrote it.
	CreatedByName string
	CreatedBy     *uuid.UUID
	UpdatedAt     time.Time
}

// ErrNotFound means there is no such announcement.
var ErrNotFound = errors.New("no such announcement")

// Repository stores announcements.
type Repository interface {
	// Page lists all, the latest to start first, and says how many there are.
	Page(ctx context.Context, limit, offset int) ([]Announcement, int, error)
	// Get returns ErrNotFound.
	Get(context.Context, uuid.UUID) (Announcement, error)
	Insert(context.Context, Announcement) error
	// Save returns ErrNotFound.
	Save(context.Context, Announcement) error
	Delete(context.Context, uuid.UUID) (bool, error)
	// Current lists those running now that are for everyone or the role, and that the person has not put away.
	Current(ctx context.Context, userID uuid.UUID, roleID *uuid.UUID, limit int) ([]Announcement, error)
	// Dismiss notes that the person put one away; again changes nothing.
	Dismiss(ctx context.Context, id, userID uuid.UUID) error
}

// Roles reads platform roles.
type Roles interface {
	// PlatformRole returns the role a user holds, if any.
	PlatformRole(context.Context, uuid.UUID) (rbac.Role, bool, error)
	// IsPlatformRole reports whether there is a platform role of this id.
	IsPlatformRole(context.Context, uuid.UUID) (bool, error)
}

// Languages says which languages there are.
type Languages interface {
	Known(ctx context.Context, language string) (bool, error)
}

// Auditor records changes.
type Auditor interface {
	Record(context.Context, audit.Entry) error
}

// Service holds the rules for announcements.
type Service struct {
	TX         database.Transactor
	Repository Repository
	Roles      Roles
	Languages  Languages
	Auditor    Auditor
}

// Page returns all announcements.
func (s *Service) Page(ctx context.Context, limit, offset int) ([]Announcement, int, error) {
	return s.Repository.Page(ctx, limit, offset)
}

func (s *Service) mine(ctx context.Context, userID uuid.UUID, limit int) ([]Announcement, error) {
	role, found, err := s.Roles.PlatformRole(ctx, userID)
	if err != nil {
		return nil, err
	}
	var roleID *uuid.UUID
	if found {
		roleID = &role.ID
	}
	return s.Repository.Current(ctx, userID, roleID, limit)
}

// Mine returns what the person is to be shown now.
func (s *Service) Mine(ctx context.Context, userID uuid.UUID) ([]Announcement, error) {
	return s.mine(ctx, userID, MaxShown)
}

// Dismiss puts away one the person is being shown. One that is not for them is as good as not there.
func (s *Service) Dismiss(ctx context.Context, userID, id uuid.UUID) error {
	return s.TX.InTx(ctx, func(ctx context.Context) error {
		current, err := s.mine(ctx, userID, 1000)
		if err != nil {
			return err
		}
		if !slices.ContainsFunc(current, func(a Announcement) bool { return a.ID == id }) {
			// Putting away twice, as two open windows may, is no mistake; anything else is not there to put away.
			return httpx.NotFound()
		}
		return s.Repository.Dismiss(ctx, id, userID)
	})
}

// Draft is an announcement as someone wants it.
type Draft struct {
	Level    Level
	RoleID   *uuid.UUID
	StartsAt *time.Time
	EndsAt   *time.Time
	Texts    map[string]Text
}

// oneLine keeps a title to a line.
func oneLine(text string) string { return strings.Join(strings.Fields(text), " ") }

func (s *Service) check(ctx context.Context, d *Draft) error {
	problems := map[string]string{}
	if d.Level != Info && d.Level != Warning {
		problems["level"] = "Choose one of: info, warning."
	}
	if d.RoleID != nil {
		found, err := s.Roles.IsPlatformRole(ctx, *d.RoleID)
		if err != nil {
			return err
		}
		if !found {
			problems["roleId"] = "Choose from the list."
		}
	}
	texts := map[string]Text{}
	for _, language := range slices.Sorted(maps.Keys(d.Texts)) {
		t := Text{Title: oneLine(d.Texts[language].Title), Body: strings.TrimSpace(d.Texts[language].Body)}
		if t == (Text{}) && language != source {
			continue
		}
		known, err := s.Languages.Known(ctx, language)
		if err != nil {
			return err
		}
		if !known {
			problems["texts"] = "There is no such language."
			continue
		}
		texts[language] = t
	}
	if _, found := texts[source]; !found {
		texts[source] = Text{}
	}
	for language, t := range texts {
		if n := utf8.RuneCountInString(t.Title); n == 0 || n > MaxTitle {
			problems["texts."+language+".title"] = "Enter a title of at most 120 characters."
		}
		if n := utf8.RuneCountInString(t.Body); n == 0 || n > MaxBody {
			problems["texts."+language+".body"] = "Enter a text of at most 1,000 characters."
		}
	}
	d.Texts = texts
	if d.EndsAt != nil && d.StartsAt != nil && !d.EndsAt.After(*d.StartsAt) {
		problems["endsAt"] = "The end must come after the start."
	}
	if len(problems) > 0 {
		return httpx.Invalid(problems)
	}
	return nil
}

func (s *Service) record(ctx context.Context, action string, a Announcement) error {
	return s.Auditor.Record(ctx, audit.Entry{
		Category: audit.Admin, Action: action, TargetType: "announcement", TargetID: &a.ID,
		Metadata: map[string]any{"title": a.Texts[source].Title},
	})
}

// Publish makes a new announcement. Without a start it begins at once.
func (s *Service) Publish(ctx context.Context, d Draft) error {
	who, ok := principal.From(ctx)
	if !ok {
		return httpx.Unauthorized()
	}
	if d.StartsAt == nil {
		now := time.Now()
		d.StartsAt = &now
	}
	return s.TX.InTx(ctx, func(ctx context.Context) error {
		if err := s.check(ctx, &d); err != nil {
			return err
		}
		if d.EndsAt != nil && !d.EndsAt.After(time.Now()) {
			return httpx.InvalidField("endsAt", "Choose a time still to come.")
		}
		id, err := uuid.NewV7()
		if err != nil {
			return err
		}
		a := Announcement{ID: id, Level: d.Level, RoleID: d.RoleID, StartsAt: *d.StartsAt, EndsAt: d.EndsAt, Texts: d.Texts, CreatedBy: &who.UserID}
		if err := s.Repository.Insert(ctx, a); err != nil {
			return err
		}
		return s.record(ctx, "announcement.published", a)
	})
}

// Change rewrites an announcement. Those who put it away do not see it again: publish a new one for news.
func (s *Service) Change(ctx context.Context, id uuid.UUID, d Draft) error {
	return s.TX.InTx(ctx, func(ctx context.Context) error {
		a, err := s.Repository.Get(ctx, id)
		if errors.Is(err, ErrNotFound) {
			return httpx.NotFound()
		}
		if err != nil {
			return err
		}
		if d.StartsAt == nil {
			d.StartsAt = &a.StartsAt
		}
		if err := s.check(ctx, &d); err != nil {
			return err
		}
		a.Level, a.RoleID, a.StartsAt, a.EndsAt, a.Texts = d.Level, d.RoleID, *d.StartsAt, d.EndsAt, d.Texts
		if err := s.Repository.Save(ctx, a); err != nil {
			return err
		}
		return s.record(ctx, "announcement.changed", a)
	})
}

// Remove deletes an announcement.
func (s *Service) Remove(ctx context.Context, id uuid.UUID) error {
	return s.TX.InTx(ctx, func(ctx context.Context) error {
		a, err := s.Repository.Get(ctx, id)
		if errors.Is(err, ErrNotFound) {
			return httpx.NotFound()
		}
		if err != nil {
			return err
		}
		if _, err := s.Repository.Delete(ctx, id); err != nil {
			return err
		}
		return s.record(ctx, "announcement.removed", a)
	})
}
