// Package notifications tells people about things: inside the application, by email and by text message.
//
// A service raises an event. The notification and a delivery for each other channel are stored with the change they
// tell of, so that neither happens without the other; the worker sends the deliveries afterwards. What people choose
// decides the channels, and administrators may reword any message.
package notifications

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"

	"starterkit/internal/platform/database"
	"starterkit/internal/platform/mail"
	"starterkit/internal/platform/push"
	"starterkit/internal/platform/secrets"
	"starterkit/internal/platform/sms"
)

// Channel is the way a message travels.
type Channel string

const (
	InApp Channel = "in_app"
	Email Channel = "email"
	SMS   Channel = "sms"
	// Push is a notification shown by a browser that asked for them, whether or not the application is open in it.
	Push Channel = "push"
)

// Status is where a delivery stands.
type Status string

const (
	Pending Status = "pending"
	Sending Status = "sending"
	Sent    Status = "sent"
	Failed  Status = "failed"
	Skipped Status = "skipped" // no longer worth sending
)

// Message is something to tell someone.
type Message struct {
	Channel Channel
	To      string
	UserID  *uuid.UUID // empty for an address without an account
	Event   Event
	// Data fills the event's template.
	Data map[string]string
	// ExpiresAt is when the link or code in the message stops working; zero for never.
	ExpiresAt time.Time
	// NotificationID is the notification this repeats on another channel, if any.
	NotificationID *uuid.UUID
	// Language is what it is written in; empty to ask which the recipient reads.
	Language string
}

// Delivery is a stored message.
type Delivery struct {
	ID          uuid.UUID
	UserID      *uuid.UUID
	Channel     Channel
	Destination string
	Event       Event
	Content     []byte // encrypted
	Attempts    int
	ExpiresAt   *time.Time
	// NotificationID is the notification this repeats on another channel, if any.
	NotificationID *uuid.UUID
}

// content is what Delivery.Content holds before encryption.
type content struct {
	Subject string `json:"subject,omitempty"`
	Text    string `json:"text"`
	// To and Link go with a pushed notification: where the browser is reached, and where in the application it leads.
	To   *push.Subscription `json:"to,omitempty"`
	Link string             `json:"link,omitempty"`
}

// Repository stores deliveries.
type Repository interface {
	Insert(context.Context, Delivery) error
	// Claim takes a delivery that is due, so that no one else sends it. False if there is nothing to take.
	Claim(context.Context, uuid.UUID) (Delivery, bool, error)
	// Finish records the outcome and erases the content.
	Finish(ctx context.Context, id uuid.UUID, status Status, problem string) error
	Retry(ctx context.Context, id uuid.UUID, at time.Time, problem string) error
	Due(ctx context.Context, limit int) ([]uuid.UUID, error)
	// Prune removes the records of messages made before a time that are no longer waiting.
	Prune(ctx context.Context, before time.Time) (int64, error)
	// Erase removes what was addressed to a user.
	Erase(context.Context, uuid.UUID) error
	// SealedContents lists the content of messages still held, those after one, and ReplaceContent stores it anew
	// where the old still is.
	SealedContents(ctx context.Context, after uuid.UUID, limit int) ([]secrets.Stored, error)
	ReplaceContent(ctx context.Context, old secrets.Stored, value []byte) (bool, error)
}

// Queue asks the worker to send a delivery.
type Queue interface {
	Deliver(context.Context, uuid.UUID) error
}

// AppName gives the name messages are signed with.
type AppName interface {
	WorkspaceName(context.Context) (string, error)
}

// Outbox accepts messages.
type Outbox struct {
	repository Repository
	queue      Queue
	box        secrets.Box
	name       AppName
	templates  Templates
	languages  Languages
	logger     *slog.Logger
}

// NewOutbox returns an Outbox.
func NewOutbox(repository Repository, queue Queue, box secrets.Box, name AppName, templates Templates, languages Languages, logger *slog.Logger) *Outbox {
	return &Outbox{repository: repository, queue: queue, box: box, name: name, templates: templates, languages: languages, logger: logger}
}

// Send stores a message to an address. Inside a transaction, it is sent only if the transaction is committed. It asks
// nothing about what the recipient chose: use Notifier for news someone may do without.
func (o *Outbox) Send(ctx context.Context, m Message) error {
	name, err := o.name.WorkspaceName(ctx)
	if err != nil {
		return err
	}
	data := map[string]string{"App": name}
	for k, v := range m.Data {
		data[k] = v
	}
	language := m.Language
	if language == "" {
		if language, err = o.languages.For(ctx, m.UserID); err != nil {
			return err
		}
	}
	written, err := o.templates.Write(ctx, m.Event, m.Channel, language, worded(ctx, o.languages, language, data))
	if err != nil {
		return err
	}
	delivery := Delivery{UserID: m.UserID, Channel: m.Channel, Destination: m.To, Event: m.Event, NotificationID: m.NotificationID}
	if !m.ExpiresAt.IsZero() {
		delivery.ExpiresAt = &m.ExpiresAt
	}
	return o.store(ctx, delivery, content{Subject: written.Subject, Text: written.Body})
}

// store keeps a message, encrypted, and has it sent once the transaction it is part of is committed.
func (o *Outbox) store(ctx context.Context, delivery Delivery, c content) error {
	plain, err := json.Marshal(c)
	if err != nil {
		return err
	}
	id, err := uuid.NewV7()
	if err != nil {
		return fmt.Errorf("delivery id: %w", err)
	}
	delivery.ID, delivery.Content = id, o.box.Seal(plain, id[:])
	if err := o.repository.Insert(ctx, delivery); err != nil {
		return fmt.Errorf("store %s message: %w", delivery.Event, err)
	}
	database.AfterCommit(ctx, func() {
		// The message is safe in the database: if the queue cannot be reached, the sweep sends it.
		queued, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
		defer cancel()
		if err := o.queue.Deliver(queued, id); err != nil {
			o.logger.WarnContext(ctx, "message left for the sweep", "delivery_id", id, "error", err.Error())
		}
	})
	return nil
}

// Erase removes every message addressed to a user, sent or not: they hold addresses and numbers.
func (o *Outbox) Erase(ctx context.Context, userID uuid.UUID) error {
	return o.repository.Erase(ctx, userID)
}

// retryAfter is the wait following each failed attempt; after the last the message is given up.
var retryAfter = []time.Duration{30 * time.Second, 2 * time.Minute, 10 * time.Minute, 30 * time.Minute}

// Dispatcher sends stored messages. The worker uses it.
type Dispatcher struct {
	Repository Repository
	Queue      Queue
	Box        secrets.Box
	Mail       mail.Sender
	SMS        sms.Sender  // nil if text messages are switched off
	Push       push.Sender // nil if browsers cannot be pushed to
	Devices    *Devices
	Logger     *slog.Logger
	// Observe, if set, is told the outcome of each attempt: "sent", "retry", "failed" or "skipped".
	Observe func(channel, result string)
}

func (d Dispatcher) observed(channel Channel, result string) {
	if d.Observe != nil {
		d.Observe(string(channel), result)
	}
}

// Deliver sends one delivery if it is due. A failure to send is recorded for another try and is not an error here.
func (d Dispatcher) Deliver(ctx context.Context, id uuid.UUID) error {
	delivery, claimed, err := d.Repository.Claim(ctx, id)
	if err != nil || !claimed {
		return err
	}
	log := d.Logger.With("delivery_id", delivery.ID, "event", string(delivery.Event), "attempt", delivery.Attempts)
	if delivery.ExpiresAt != nil && !time.Now().Before(*delivery.ExpiresAt) {
		log.WarnContext(ctx, "message expired before it could be sent")
		d.observed(delivery.Channel, string(Skipped))
		return d.Repository.Finish(ctx, id, Skipped, "expired")
	}
	if err := d.send(ctx, delivery); err != nil {
		switch {
		// The browser is gone, or was never one: trying again changes nothing.
		case errors.Is(err, push.ErrGone):
			log.InfoContext(ctx, "message not sent: the browser no longer takes notifications")
			d.observed(delivery.Channel, string(Skipped))
			return d.Repository.Finish(ctx, id, Skipped, "the browser no longer takes notifications")
		case errors.Is(err, push.ErrInvalid):
			log.WarnContext(ctx, "message not sent", "error", err.Error())
			d.observed(delivery.Channel, string(Failed))
			return d.Repository.Finish(ctx, id, Failed, err.Error())
		}
		if delivery.Attempts > len(retryAfter) {
			log.ErrorContext(ctx, "message given up", "error", err.Error())
			d.observed(delivery.Channel, string(Failed))
			return d.Repository.Finish(ctx, id, Failed, err.Error())
		}
		log.WarnContext(ctx, "message not sent, will try again", "error", err.Error())
		d.observed(delivery.Channel, "retry")
		return d.Repository.Retry(ctx, id, time.Now().Add(retryAfter[max(delivery.Attempts, 1)-1]), err.Error())
	}
	log.InfoContext(ctx, "message sent")
	d.observed(delivery.Channel, string(Sent))
	return d.Repository.Finish(ctx, id, Sent, "")
}

func (d Dispatcher) send(ctx context.Context, delivery Delivery) error {
	plain, err := d.Box.Open(delivery.Content, delivery.ID[:])
	if err != nil {
		return fmt.Errorf("decrypt message (was ENCRYPTION_KEY changed?): %w", err)
	}
	var c content
	if err := json.Unmarshal(plain, &c); err != nil {
		return err
	}
	switch delivery.Channel {
	case Email:
		return d.Mail.Send(ctx, mail.Message{To: delivery.Destination, Subject: c.Subject, Text: c.Text})
	case SMS:
		if d.SMS == nil {
			return fmt.Errorf("text messages are switched off")
		}
		return d.SMS.Send(ctx, delivery.Destination, c.Text)
	case Push:
		return d.push(ctx, delivery, c)
	}
	return fmt.Errorf("unknown channel %q", delivery.Channel)
}

// pushed is what a browser is given to show.
type pushed struct {
	// ID is the same for a notification sent again, so that it shows once.
	ID    string `json:"id,omitempty"`
	Title string `json:"title"`
	Body  string `json:"body"`
	Link  string `json:"link,omitempty"`
}

// maxPushedBody keeps a notification within what a push service carries, in any script. A screen shows far less.
const maxPushedBody = 500

func (d Dispatcher) push(ctx context.Context, delivery Delivery, c content) error {
	if d.Push == nil || d.Devices == nil {
		return fmt.Errorf("browser notifications are switched off")
	}
	if c.To == nil {
		return fmt.Errorf("%w: no browser to send to", push.ErrInvalid)
	}
	message := pushed{Title: c.Subject, Body: c.Text, Link: c.Link}
	if body := []rune(message.Body); len(body) > maxPushedBody {
		message.Body = string(body[:maxPushedBody-1]) + "…"
	}
	if delivery.NotificationID != nil {
		message.ID = delivery.NotificationID.String()
	}
	payload, err := json.Marshal(message)
	if err != nil {
		return err
	}
	err = d.Push.Send(ctx, *c.To, payload, pushKept)
	if errors.Is(err, push.ErrGone) {
		if forgotten := d.Devices.Gone(ctx, c.To.Endpoint); forgotten != nil {
			return forgotten
		}
	}
	return err
}

// Reseal puts the content of every message still waiting under the current encryption key.
func (d Dispatcher) Reseal(ctx context.Context) (secrets.Resealed, error) {
	return d.Box.Reseal(ctx, d.Repository.SealedContents, d.Repository.ReplaceContent)
}

// Sweep queues every message that is due: those to be tried again, and any that never reached the queue.
func (d Dispatcher) Sweep(ctx context.Context) error {
	ids, err := d.Repository.Due(ctx, 500)
	if err != nil {
		return err
	}
	for _, id := range ids {
		if err := d.Queue.Deliver(ctx, id); err != nil {
			return err
		}
	}
	return nil
}
