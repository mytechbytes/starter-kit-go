package notifications

import (
	"context"
	"fmt"

	"github.com/google/uuid"

	"starterkit/internal/platform/database"
)

// Notice is news for one person.
type Notice struct {
	Event  Event
	UserID uuid.UUID
	// TeamID is the team the news is about, if any.
	TeamID *uuid.UUID
	// Data fills the wording. The person's name, the installation's and the usual addresses are added.
	Data map[string]string
	// Path is where in the application the news leads, such as "/teams/…"; empty for nowhere.
	Path string
	// Email, if set, receives the email in place of the account's address: the one it had until now. NoEmail sends
	// none, whatever the account's address.
	Email   string
	NoEmail bool
}

// Recipient is who news is for.
type Recipient struct {
	Name  string
	Email *string
	// Phone has been shown to be the person's.
	Phone *string
}

// Directory finds people.
type Directory interface {
	// Recipient reports false for an account that no longer exists.
	Recipient(context.Context, uuid.UUID) (Recipient, bool, error)
}

// Publisher tells open screens that a person's notifications changed.
type Publisher interface {
	Publish(context.Context, uuid.UUID)
}

// Notifier raises events: it keeps the notification and queues what goes by other channels.
type Notifier struct {
	TX        database.Transactor
	Inbox     Inbox
	Directory Directory
	Templates Templates
	Languages Languages
	Outbox    *Outbox
	Publisher Publisher
	Name      AppName
	// AppOrigin is where links in messages lead.
	AppOrigin string
	// Texts says text messages can be sent.
	Texts bool
	// Devices are the browsers notifications are pushed to.
	Devices *Devices
}

// Send queues a message to an address, whatever anyone chose: see Outbox.Send.
func (n *Notifier) Send(ctx context.Context, m Message) error { return n.Outbox.Send(ctx, m) }

// Notify tells a person something on the channels the event uses and the person has not turned off. Inside a
// transaction it happens only if the transaction is committed.
func (n *Notifier) Notify(ctx context.Context, notice Notice) error {
	definition, ok := DefinitionOf(notice.Event)
	if !ok {
		return fmt.Errorf("unknown event %q", notice.Event)
	}
	return n.TX.InTx(ctx, func(ctx context.Context) error {
		to, found, err := n.Directory.Recipient(ctx, notice.UserID)
		if err != nil || !found {
			return err
		}
		app, err := n.Name.WorkspaceName(ctx)
		if err != nil {
			return err
		}
		chosen, err := n.Inbox.Preferences(ctx, notice.UserID)
		if err != nil {
			return err
		}
		language, err := n.Languages.For(ctx, &notice.UserID)
		if err != nil {
			return err
		}
		data := map[string]string{"App": app, "Name": to.Name, "Reset": n.AppOrigin + "/forgot-password", "Link": n.AppOrigin + notice.Path}
		for k, v := range notice.Data {
			data[k] = v
		}
		var kept *uuid.UUID
		for _, channel := range definition.Channels() {
			if !wanted(definition.Category, channel, chosen) {
				continue
			}
			message := Message{Channel: channel, UserID: &notice.UserID, Event: notice.Event, Data: data, Language: language}
			switch channel {
			case InApp:
				id, err := n.keep(ctx, definition, notice, language, data)
				if err != nil {
					return err
				}
				kept = &id
				continue
			case Email:
				switch {
				case notice.NoEmail:
				case notice.Email != "":
					message.To = notice.Email
				case to.Email != nil:
					message.To = *to.Email
				}
			case SMS:
				if n.Texts && to.Phone != nil {
					message.To = *to.Phone
				}
			}
			if message.To == "" {
				continue
			}
			message.NotificationID = kept
			if err := n.Outbox.Send(ctx, message); err != nil {
				return err
			}
		}
		// What is shown inside the application can also be pushed to the person's browsers.
		if kept != nil && n.Devices.Available() && wanted(definition.Category, Push, chosen) {
			return n.pushTo(ctx, definition, notice, language, data, *kept)
		}
		return nil
	})
}

// pushTo queues a notification for each of the person's browsers, worded as it is inside the application.
func (n *Notifier) pushTo(ctx context.Context, definition Definition, notice Notice, language string, data map[string]string, kept uuid.UUID) error {
	devices, err := n.Devices.Mine(ctx, notice.UserID)
	if err != nil || len(devices) == 0 {
		return err
	}
	written, err := n.Templates.Write(ctx, definition.Event, InApp, language, worded(ctx, n.Languages, language, data))
	if err != nil {
		return err
	}
	for _, device := range devices {
		to, err := n.Devices.open(device)
		if err != nil {
			return err
		}
		delivery := Delivery{
			UserID: &notice.UserID, Channel: Push, Destination: device.Name, Event: definition.Event, NotificationID: &kept,
		}
		if err := n.Outbox.store(ctx, delivery, content{Subject: written.Subject, Text: written.Body, To: &to, Link: notice.Path}); err != nil {
			return err
		}
	}
	return nil
}

// keep stores the notification and, once it is real, tells open screens.
func (n *Notifier) keep(ctx context.Context, definition Definition, notice Notice, language string, data map[string]string) (uuid.UUID, error) {
	written, err := n.Templates.Write(ctx, notice.Event, InApp, language, worded(ctx, n.Languages, language, data))
	if err != nil {
		return uuid.Nil, err
	}
	id, err := uuid.NewV7()
	if err != nil {
		return uuid.Nil, fmt.Errorf("notification id: %w", err)
	}
	notification := Notification{
		ID: id, UserID: notice.UserID, TeamID: notice.TeamID, Category: definition.Category, Event: notice.Event,
		Title: written.Subject, Body: written.Body,
	}
	if notice.Path != "" {
		notification.Link = &notice.Path
	}
	if err := n.Inbox.Insert(ctx, notification); err != nil {
		return uuid.Nil, fmt.Errorf("store notification: %w", err)
	}
	database.AfterCommit(ctx, func() { n.Publisher.Publish(context.WithoutCancel(ctx), notice.UserID) })
	return id, nil
}

// Erase removes everything kept about telling a person things: it holds addresses, numbers and what happened to them.
func (n *Notifier) Erase(ctx context.Context, userID uuid.UUID) error {
	return n.TX.InTx(ctx, func(ctx context.Context) error {
		if err := n.Outbox.Erase(ctx, userID); err != nil {
			return err
		}
		return n.Inbox.Erase(ctx, userID)
	})
}
