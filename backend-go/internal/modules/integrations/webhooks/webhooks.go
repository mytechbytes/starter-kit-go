// Package webhooks tells other systems what happens in a team: a signed request to an address someone in the team set
// up, for each event they chose.
//
// A delivery is stored with the change it tells of, so that neither happens without the other, and the worker sends it
// afterwards, trying again for some hours. A webhook sends only while whoever last set it up could still set it up and
// see what it sends.
package webhooks

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"starterkit/internal/modules/audit"
	"starterkit/internal/modules/integrations"
	"starterkit/internal/modules/rbac"
	"starterkit/internal/platform/database"
	"starterkit/internal/platform/httpx"
	"starterkit/internal/platform/outbound"
	"starterkit/internal/platform/secrets"
	"starterkit/internal/shared/principal"
	"starterkit/internal/shared/programs"
)

// What guards a team's webhooks.
const (
	Read   rbac.Permission = "team:integrations.webhook.read"
	Update rbac.Permission = "team:integrations.webhook.update"
)

// Limits on webhooks.
const (
	// MaxEach is how many a team may have.
	MaxEach        = 10
	MaxDescription = 200
)

// secretPrefix begins every signing secret.
const secretPrefix = "whsec_"

// Webhook is an address that is told of a team's events.
type Webhook struct {
	ID          uuid.UUID
	TeamID      uuid.UUID
	URL         string
	Description string
	Events      []string
	// Secret is the signing secret, encrypted.
	Secret  []byte
	Enabled bool
	// KeptBy last set it up: it sends only while that person still could.
	KeptBy     uuid.UUID
	KeptByName string
	CreatedAt  time.Time
	UpdatedAt  time.Time
}

// Status is where a delivery stands.
type Status string

const (
	Pending Status = "pending"
	Sending Status = "sending"
	Sent    Status = "sent"
	Failed  Status = "failed"
	Skipped Status = "skipped"
)

// Delivery is one event on its way to one webhook.
type Delivery struct {
	ID            uuid.UUID
	WebhookID     uuid.UUID
	Event         string
	Payload       []byte
	Status        Status
	Attempts      int
	NextAttemptAt time.Time
	// ResponseStatus is what the receiver answered last, if it answered.
	ResponseStatus *int
	LastError      string
	CreatedAt      time.Time
	SentAt         *time.Time
}

// ErrNotFound means there is no such webhook or delivery.
var ErrNotFound = errors.New("no such webhook")

// Repository stores webhooks and what is sent to them. Webhooks of a deleted team are not found.
type Repository interface {
	List(ctx context.Context, teamID uuid.UUID) ([]Webhook, error)
	// Get returns a team's webhook, holding it until the transaction ends, or ErrNotFound.
	Get(ctx context.Context, teamID, id uuid.UUID) (Webhook, error)
	// ByID is Get for the worker, without holding it.
	ByID(context.Context, uuid.UUID) (Webhook, error)
	Insert(context.Context, Webhook) error
	Save(context.Context, Webhook) error
	Delete(context.Context, uuid.UUID) error
	// Subscribed returns the webhooks of a team that are on and want an event.
	Subscribed(ctx context.Context, teamID uuid.UUID, event string) ([]uuid.UUID, error)

	InsertDelivery(context.Context, Delivery) error
	// Deliveries returns a page of a webhook's, the newest first, and how many there are.
	Deliveries(ctx context.Context, webhookID uuid.UUID, limit, offset int) ([]Delivery, int, error)
	// Delivery returns one of a webhook's, or ErrNotFound.
	Delivery(ctx context.Context, webhookID, id uuid.UUID) (Delivery, error)
	// Claim takes up to limit deliveries that are due, so that nobody else sends them before the lease ends, and counts
	// the attempt.
	Claim(ctx context.Context, limit int, lease time.Duration) ([]Delivery, error)
	// Finish records the end of a delivery.
	Finish(ctx context.Context, id uuid.UUID, status Status, response *int, problem string) error
	Retry(ctx context.Context, id uuid.UUID, at time.Time, response *int, problem string) error
	// Prune removes deliveries made before a time that are not waiting.
	Prune(ctx context.Context, before time.Time) (int64, error)

	SealedSecrets(ctx context.Context, after uuid.UUID, limit int) ([]secrets.Stored, error)
	ReplaceSecret(ctx context.Context, old secrets.Stored, value []byte) (bool, error)
}

// Teams holds a team still while it is changed.
type Teams interface {
	Hold(context.Context, uuid.UUID) error
}

// Access says who may do what in a team, whether or not it is archived.
type Access interface {
	TeamHolders(ctx context.Context, teamID uuid.UUID, permission rbac.Permission) ([]uuid.UUID, error)
	TeamPermissions(ctx context.Context, userID, teamID uuid.UUID) ([]rbac.Permission, error)
}

// Plans limits how many a team may have.
type Plans interface {
	// Room refuses one more of something to a team that has `have` of it and may have no more.
	Room(ctx context.Context, teamID uuid.UUID, what string, have int) error
}

// Auditor records changes.
type Auditor interface {
	Record(context.Context, audit.Entry) error
}

// Switch says whether integrations are switched on.
type Switch interface {
	Enabled(ctx context.Context, key string) (bool, error)
}

// Service holds the rules for webhooks.
type Service struct {
	TX         database.Transactor
	Repository Repository
	Teams      Teams
	Access     Access
	Auditor    Auditor
	Features   Switch
	Plans      Plans
	Box        secrets.Box
	// Insecure allows addresses on a developer's machine and plain http; never in production.
	Insecure bool
	// Offered is what the application's other parts let a receiver be told of.
	Offered programs.Offered
}

// payload is what a receiver is sent.
type payload struct {
	// ID is the event's: the same for every webhook told of it, and when it is sent again.
	ID        uuid.UUID  `json:"id"`
	Type      string     `json:"type"`
	CreatedAt time.Time  `json:"createdAt"`
	TeamID    uuid.UUID  `json:"teamId"`
	ActorID   *uuid.UUID `json:"actorId"`
	Data      any        `json:"data"`
}

type target struct {
	Type string     `json:"type"`
	ID   *uuid.UUID `json:"id"`
}

type eventData struct {
	Target  target         `json:"target"`
	Details map[string]any `json:"details"`
}

// Heard is told of each audit record, in the transaction that makes it, and stores a delivery for every webhook that
// wants it.
func (s *Service) Heard(ctx context.Context, record audit.Record) error {
	if record.TeamID == nil {
		return nil
	}
	event, known := s.eventNamed(record.Action)
	if !known {
		return nil
	}
	on, err := s.Features.Enabled(ctx, integrations.Flag)
	if err != nil || !on {
		return err
	}
	hooks, err := s.Repository.Subscribed(ctx, *record.TeamID, event.Name)
	if err != nil || len(hooks) == 0 {
		return err
	}
	body, err := json.Marshal(payload{
		ID: record.ID, Type: event.Name, CreatedAt: time.Now().UTC(), TeamID: *record.TeamID, ActorID: record.ActorID,
		Data: eventData{Target: target{record.TargetType, record.TargetID}, Details: s.passedOn(record.Metadata)},
	})
	if err != nil {
		return err
	}
	for _, hook := range hooks {
		if err := s.queue(ctx, hook, event.Name, body); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) queue(ctx context.Context, webhookID uuid.UUID, event string, body []byte) error {
	id, err := uuid.NewV7()
	if err != nil {
		return err
	}
	return s.Repository.InsertDelivery(ctx, Delivery{ID: id, WebhookID: webhookID, Event: event, Payload: body})
}

// Listed is a webhook with whether it sends.
type Listed struct {
	Webhook
	// Stopped means whoever last set it up no longer could: saving it again puts that right.
	Stopped bool
}

// allows reports whether a person may set up a webhook for these events, now.
func (s *Service) allows(ctx context.Context, teamID, userID uuid.UUID, events []string) (bool, error) {
	needs := []rbac.Permission{Update}
	for _, name := range events {
		if event, known := s.eventNamed(name); known && !slices.Contains(needs, event.Needs) {
			needs = append(needs, event.Needs)
		}
	}
	for _, permission := range needs {
		holders, err := s.Access.TeamHolders(ctx, teamID, permission)
		if err != nil || !slices.Contains(holders, userID) {
			return false, err
		}
	}
	return true, nil
}

// List returns a team's webhooks.
func (s *Service) List(ctx context.Context, teamID uuid.UUID) ([]Listed, error) {
	hooks, err := s.Repository.List(ctx, teamID)
	if err != nil {
		return nil, err
	}
	out := make([]Listed, len(hooks))
	for i, hook := range hooks {
		allowed, err := s.allows(ctx, teamID, hook.KeptBy, hook.Events)
		if err != nil {
			return nil, err
		}
		out[i] = Listed{Webhook: hook, Stopped: !allowed}
	}
	return out, nil
}

// change runs a change to a team's webhooks: the team is held, and the caller's right asked for again.
func (s *Service) change(ctx context.Context, teamID uuid.UUID, work func(ctx context.Context, by uuid.UUID, held rbac.Set) error) error {
	who, ok := principal.From(ctx)
	if !ok || who.Key != nil {
		return httpx.Forbidden()
	}
	return s.TX.InTx(ctx, func(ctx context.Context) error {
		if err := s.Teams.Hold(ctx, teamID); err != nil {
			return err
		}
		held, err := s.Access.TeamPermissions(ctx, who.UserID, teamID)
		if errors.Is(err, rbac.ErrNotMember) {
			return httpx.NotFound()
		}
		if err != nil {
			return err
		}
		set := rbac.NewSet(held)
		if !set.Has(Update) {
			return httpx.Forbidden()
		}
		return work(ctx, who.UserID, set)
	})
}

// Draft is a webhook as someone wants it. What is nil stays.
type Draft struct {
	URL         *string
	Description *string
	Events      []string
	Enabled     *bool
}

// apply puts a draft into a webhook and says what is wrong with it.
func (s *Service) apply(hook *Webhook, draft Draft, held rbac.Set) map[string]string {
	problems := map[string]string{}
	if draft.URL != nil {
		hook.URL = strings.TrimSpace(*draft.URL)
	}
	if _, err := outbound.Check(hook.URL, s.Insecure); err != nil {
		problems["url"] = "Enter an https address on the public internet."
	}
	if draft.Description != nil {
		hook.Description = strings.Join(strings.Fields(*draft.Description), " ")
	}
	if utf8.RuneCountInString(hook.Description) > MaxDescription {
		problems["description"] = "Use at most 200 characters."
	}
	if draft.Events != nil {
		hook.Events = nil
		for _, name := range draft.Events {
			if !slices.Contains(hook.Events, name) {
				hook.Events = append(hook.Events, name)
			}
		}
		slices.Sort(hook.Events)
	}
	if len(hook.Events) == 0 {
		problems["events"] = "Choose at least one event."
	}
	for _, name := range hook.Events {
		switch event, known := s.eventNamed(name); {
		case !known:
			problems["events"] = "There is no such event."
		case !held.Has(event.Needs):
			problems["events"] = "Choose events about what you can see yourself."
		}
	}
	if draft.Enabled != nil {
		hook.Enabled = *draft.Enabled
	}
	return problems
}

func (s *Service) newSecret(id uuid.UUID) (plain string, sealed []byte, err error) {
	token, err := secrets.NewToken()
	if err != nil {
		return "", nil, err
	}
	plain = secretPrefix + token
	return plain, s.Box.Seal([]byte(plain), id[:]), nil
}

func (s *Service) record(ctx context.Context, action string, hook Webhook) error {
	// The host alone: an address can hold a password of the receiver's in its path.
	host := ""
	if u, err := outbound.Check(hook.URL, true); err == nil {
		host = u.Host
	}
	return s.Auditor.Record(ctx, audit.Entry{
		Category: audit.Team, Action: action, TargetType: "webhook", TargetID: &hook.ID, TeamID: &hook.TeamID,
		Metadata: map[string]any{"host": host, "events": hook.Events},
	})
}

// Create adds a webhook, switched on, and returns the secret it signs with: the only time that can be seen.
func (s *Service) Create(ctx context.Context, teamID uuid.UUID, draft Draft) (secret string, err error) {
	err = s.change(ctx, teamID, func(ctx context.Context, by uuid.UUID, held rbac.Set) error {
		existing, err := s.Repository.List(ctx, teamID)
		if err != nil {
			return err
		}
		if len(existing) >= MaxEach {
			return httpx.Conflict("This team has as many webhooks as it can. Delete one first.")
		}
		if err := s.Plans.Room(ctx, teamID, "webhooks", len(existing)); err != nil {
			return err
		}
		id, err := uuid.NewV7()
		if err != nil {
			return err
		}
		hook := Webhook{ID: id, TeamID: teamID, Enabled: true, KeptBy: by}
		if problems := s.apply(&hook, draft, held); len(problems) > 0 {
			return httpx.Invalid(problems)
		}
		if secret, hook.Secret, err = s.newSecret(id); err != nil {
			return err
		}
		if err := s.Repository.Insert(ctx, hook); err != nil {
			return err
		}
		return s.record(ctx, "integration.webhook_added", hook)
	})
	if err != nil {
		return "", err
	}
	return secret, nil
}

// one changes an existing webhook, which whoever changes it then keeps.
func (s *Service) one(ctx context.Context, teamID, id uuid.UUID, work func(ctx context.Context, hook Webhook, by uuid.UUID, held rbac.Set) error) error {
	return s.change(ctx, teamID, func(ctx context.Context, by uuid.UUID, held rbac.Set) error {
		hook, err := s.Repository.Get(ctx, teamID, id)
		if errors.Is(err, ErrNotFound) {
			return httpx.NotFound()
		}
		if err != nil {
			return err
		}
		return work(ctx, hook, by, held)
	})
}

// keep makes the caller the one a webhook is kept by, if they can see all it sends.
func (s *Service) keep(hook *Webhook, by uuid.UUID, held rbac.Set) error {
	for _, name := range hook.Events {
		if event, known := s.eventNamed(name); known && !held.Has(event.Needs) {
			return httpx.New(403, httpx.CodeForbidden, "This webhook sends things you cannot see yourself.")
		}
	}
	hook.KeptBy = by
	return nil
}

// Update changes a webhook. Whoever saves it keeps it from then on.
func (s *Service) Update(ctx context.Context, teamID, id uuid.UUID, draft Draft) error {
	return s.one(ctx, teamID, id, func(ctx context.Context, hook Webhook, by uuid.UUID, held rbac.Set) error {
		if problems := s.apply(&hook, draft, held); len(problems) > 0 {
			return httpx.Invalid(problems)
		}
		if err := s.keep(&hook, by, held); err != nil {
			return err
		}
		if err := s.Repository.Save(ctx, hook); err != nil {
			return err
		}
		return s.record(ctx, "integration.webhook_changed", hook)
	})
}

// NewSecret replaces the signing secret and returns the new one. The old one signs nothing from then on.
func (s *Service) NewSecret(ctx context.Context, teamID, id uuid.UUID) (secret string, err error) {
	err = s.one(ctx, teamID, id, func(ctx context.Context, hook Webhook, by uuid.UUID, held rbac.Set) error {
		if err := s.keep(&hook, by, held); err != nil {
			return err
		}
		if secret, hook.Secret, err = s.newSecret(id); err != nil {
			return err
		}
		if err := s.Repository.Save(ctx, hook); err != nil {
			return err
		}
		return s.record(ctx, "integration.webhook_secret_replaced", hook)
	})
	if err != nil {
		return "", err
	}
	return secret, nil
}

// Delete removes a webhook and what was waiting to be sent to it.
func (s *Service) Delete(ctx context.Context, teamID, id uuid.UUID) error {
	return s.one(ctx, teamID, id, func(ctx context.Context, hook Webhook, _ uuid.UUID, _ rbac.Set) error {
		if err := s.Repository.Delete(ctx, id); err != nil {
			return err
		}
		return s.record(ctx, "integration.webhook_removed", hook)
	})
}

// sendable refuses to queue for a webhook that would not send.
func (s *Service) sendable(ctx context.Context, hook Webhook) error {
	if !hook.Enabled {
		return httpx.Conflict("This webhook is switched off.")
	}
	allowed, err := s.allows(ctx, hook.TeamID, hook.KeptBy, hook.Events)
	if err != nil {
		return err
	}
	if !allowed {
		return httpx.Conflict("This webhook has stopped. Save it again first.")
	}
	return nil
}

// Test sends a webhook a ping.
func (s *Service) Test(ctx context.Context, teamID, id uuid.UUID) error {
	return s.one(ctx, teamID, id, func(ctx context.Context, hook Webhook, by uuid.UUID, _ rbac.Set) error {
		if err := s.sendable(ctx, hook); err != nil {
			return err
		}
		event, err := uuid.NewV7()
		if err != nil {
			return err
		}
		body, err := json.Marshal(payload{ID: event, Type: Ping, CreatedAt: time.Now().UTC(), TeamID: teamID, ActorID: &by, Data: struct{}{}})
		if err != nil {
			return err
		}
		return s.queue(ctx, id, Ping, body)
	})
}

// Again sends what a delivery held once more, with the same event id.
func (s *Service) Again(ctx context.Context, teamID, id, deliveryID uuid.UUID) error {
	return s.one(ctx, teamID, id, func(ctx context.Context, hook Webhook, _ uuid.UUID, held rbac.Set) error {
		delivery, err := s.Repository.Delivery(ctx, id, deliveryID)
		if errors.Is(err, ErrNotFound) {
			return httpx.NotFound()
		}
		if err != nil {
			return err
		}
		if err := s.sendable(ctx, hook); err != nil {
			return err
		}
		if event, known := s.eventNamed(delivery.Event); known && !held.Has(event.Needs) {
			return httpx.Forbidden()
		}
		return s.queue(ctx, id, delivery.Event, delivery.Payload)
	})
}

// Deliveries returns a page of what was sent to a team's webhook.
func (s *Service) Deliveries(ctx context.Context, teamID, id uuid.UUID, limit, offset int) ([]Delivery, int, error) {
	hook, err := s.Repository.ByID(ctx, id)
	if errors.Is(err, ErrNotFound) || (err == nil && hook.TeamID != teamID) {
		return nil, 0, httpx.NotFound()
	}
	if err != nil {
		return nil, 0, err
	}
	return s.Repository.Deliveries(ctx, id, limit, offset)
}

// Prune removes old records of deliveries.
func (s *Service) Prune(ctx context.Context, before time.Time) (int64, error) {
	return s.Repository.Prune(ctx, before)
}

// Reseal puts every signing secret under the current encryption key.
func (s *Service) Reseal(ctx context.Context) (secrets.Resealed, error) {
	return s.Box.Reseal(ctx, s.Repository.SealedSecrets, s.Repository.ReplaceSecret)
}
