package notifications

import (
	"context"
	"slices"
	"time"

	"github.com/google/uuid"

	"starterkit/internal/platform/database"
)

// Notification is something a person was told inside the application.
type Notification struct {
	ID       uuid.UUID
	UserID   uuid.UUID
	TeamID   *uuid.UUID
	Category Category
	Event    Event
	Title    string
	Body     string
	// Link is a path within the application.
	Link       *string
	ReadAt     *time.Time
	ArchivedAt *time.Time
	CreatedAt  time.Time
}

// Query says which of a person's notifications, and in what order.
type Query struct {
	// Status is "" for the inbox (all not put away), "unread", "read", "archived" or "all".
	Status        string
	Category      string
	Search        string
	Descending    bool
	Limit, Offset int
}

// Change is something done to chosen notifications.
type Change string

const (
	MarkRead   Change = "read"
	MarkUnread Change = "unread"
	Archive    Change = "archive"
	Restore    Change = "restore"
	Delete     Change = "delete"
)

// Preference is a person's choice about a category on a channel.
type Preference struct {
	Category Category
	Channel  Channel
	Enabled  bool
}

// Inbox stores notifications and choices. Every method concerns one person's own.
type Inbox interface {
	Insert(context.Context, Notification) error
	List(ctx context.Context, userID uuid.UUID, query Query) ([]Notification, int, error)
	Unread(context.Context, uuid.UUID) (int, error)
	// Prune removes notifications made before a time, and those their owners deleted before another.
	Prune(ctx context.Context, before, deletedBefore time.Time) (int64, error)
	// Change returns how many of the ids it changed. Ids that are not the person's are passed over.
	Change(ctx context.Context, userID uuid.UUID, change Change, ids []uuid.UUID) (int, error)
	ReadAll(context.Context, uuid.UUID) (int, error)
	Preferences(context.Context, uuid.UUID) ([]Preference, error)
	SetPreference(ctx context.Context, userID uuid.UUID, preference Preference) error
	// Erase removes a person's notifications and choices.
	Erase(context.Context, uuid.UUID) error
}

// locked reports a choice nobody can make: security alerts reach the application and the mailbox, so that whoever got
// into an account cannot silence the warnings of it.
func locked(category Category, channel Channel) bool {
	return category == SecurityAlerts && (channel == InApp || channel == Email)
}

// byDefault is what happens without a choice. Text messages cost money, so they are asked for; a browser is pushed to
// only once someone has asked it to be.
func byDefault(channel Channel) bool { return channel != SMS }

// wanted reports whether news of the category goes to the person on the channel.
func wanted(category Category, channel Channel, chosen []Preference) bool {
	if category == AccountMessages || locked(category, channel) {
		return true
	}
	for _, p := range chosen {
		if p.Category == category && p.Channel == channel {
			return p.Enabled
		}
	}
	return byDefault(channel)
}

// Choice is one box of the preferences.
type Choice struct {
	Channel Channel
	Enabled bool
	// Locked cannot be changed. Unavailable cannot be used now: no number, or no way to send texts.
	Locked      bool
	Unavailable bool
}

// CategoryChoices is a category with its boxes.
type CategoryChoices struct {
	CategoryInfo
	Choices []Choice
}

// Center is a person's own notifications and choices.
type Center struct {
	TX        database.Transactor
	Inbox     Inbox
	Directory Directory
	Publisher Publisher
	// Texts says text messages can be sent.
	Texts bool
	// Devices are the browsers notifications are pushed to.
	Devices *Devices
}

// List returns a page of a person's notifications.
func (c *Center) List(ctx context.Context, userID uuid.UUID, query Query) ([]Notification, int, error) {
	return c.Inbox.List(ctx, userID, query)
}

// Unread counts those not yet read and not put away.
func (c *Center) Unread(ctx context.Context, userID uuid.UUID) (int, error) {
	return c.Inbox.Unread(ctx, userID)
}

// Change does one thing to chosen notifications and returns how many it changed.
func (c *Center) Change(ctx context.Context, userID uuid.UUID, change Change, ids []uuid.UUID) (int, error) {
	n, err := c.Inbox.Change(ctx, userID, change, ids)
	if err == nil && n > 0 {
		c.Publisher.Publish(ctx, userID)
	}
	return n, err
}

// ReadAll marks the whole inbox read.
func (c *Center) ReadAll(ctx context.Context, userID uuid.UUID) (int, error) {
	n, err := c.Inbox.ReadAll(ctx, userID)
	if err == nil && n > 0 {
		c.Publisher.Publish(ctx, userID)
	}
	return n, err
}

// used lists the channels a category's events go by, leaving out the ones nobody chooses about. With push, what is
// shown inside the application can also be pushed.
func used(category Category, push bool) []Channel {
	var out []Channel
	for _, d := range definitions {
		if d.Category != category {
			continue
		}
		for _, channel := range d.Channels() {
			if !slices.Contains(out, channel) {
				out = append(out, channel)
			}
		}
	}
	if push && slices.Contains(out, InApp) {
		out = append(out, Push)
	}
	slices.SortFunc(out, func(a, b Channel) int {
		order := []Channel{InApp, Email, SMS, Push}
		return slices.Index(order, a) - slices.Index(order, b)
	})
	return out
}

// Preferences returns the choices a person can see: one for each category with news and channel it goes by.
func (c *Center) Preferences(ctx context.Context, userID uuid.UUID) ([]CategoryChoices, error) {
	chosen, err := c.Inbox.Preferences(ctx, userID)
	if err != nil {
		return nil, err
	}
	person, _, err := c.Directory.Recipient(ctx, userID)
	if err != nil {
		return nil, err
	}
	devices, err := c.Devices.Mine(ctx, userID)
	if err != nil {
		return nil, err
	}
	var out []CategoryChoices
	for _, info := range Categories {
		channels := used(info.Key, c.Devices.Available())
		if len(channels) == 0 {
			continue
		}
		category := CategoryChoices{CategoryInfo: info}
		for _, channel := range channels {
			category.Choices = append(category.Choices, Choice{
				Channel: channel, Enabled: wanted(info.Key, channel, chosen), Locked: locked(info.Key, channel),
				Unavailable: (channel == SMS && (!c.Texts || person.Phone == nil)) || (channel == Email && person.Email == nil) ||
					(channel == Push && len(devices) == 0),
			})
		}
		out = append(out, category)
	}
	return out, nil
}

// ErrNoSuchChoice means there is nothing to choose there, or it cannot be changed.
type ErrNoSuchChoice struct{ Preference Preference }

func (e ErrNoSuchChoice) Error() string {
	return "that choice cannot be made: " + string(e.Preference.Category) + " by " + string(e.Preference.Channel)
}

// Choose keeps a person's choices, all of them or none.
func (c *Center) Choose(ctx context.Context, userID uuid.UUID, preferences []Preference) error {
	for _, p := range preferences {
		// Saying again what is fixed changes nothing and is no mistake.
		listed := slices.ContainsFunc(Categories, func(c CategoryInfo) bool { return c.Key == p.Category })
		if !listed || !slices.Contains(used(p.Category, c.Devices.Available()), p.Channel) || (locked(p.Category, p.Channel) && !p.Enabled) {
			return ErrNoSuchChoice{p}
		}
	}
	return c.TX.InTx(ctx, func(ctx context.Context) error {
		for _, p := range preferences {
			if locked(p.Category, p.Channel) {
				continue
			}
			if err := c.Inbox.SetPreference(ctx, userID, p); err != nil {
				return err
			}
		}
		return nil
	})
}
