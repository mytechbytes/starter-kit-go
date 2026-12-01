package notifications

// Browsers that asked to be sent notifications. A browser is tied to the sign-in that asked: once that sign-in is
// ended or past, nothing more goes to it, so that signing out on a shared computer stops what appears on it.

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"starterkit/internal/platform/database"
	"starterkit/internal/platform/httpx"
	"starterkit/internal/platform/push"
	"starterkit/internal/platform/secrets"
)

// MaxDevices is how many browsers one person can have notifications sent to.
const MaxDevices = 10

// pushKept is how long a push service holds a message for a browser that is not running.
const pushKept = 24 * time.Hour

// Device is a browser notifications are pushed to.
type Device struct {
	ID     uuid.UUID
	UserID uuid.UUID
	// SessionID is the sign-in that asked; empty once that is cleared away.
	SessionID *uuid.UUID
	// EndpointHash finds it without its address being readable.
	EndpointHash []byte
	// Sealed is the subscription, encrypted.
	Sealed []byte
	// Name says what the browser is, such as "Firefox on Linux".
	Name      string
	CreatedAt time.Time
}

// DeviceStore keeps them.
type DeviceStore interface {
	// Lock makes changes to one person's devices wait for each other until the transaction ends.
	Lock(ctx context.Context, userID uuid.UUID) error
	// Save adds a device, or moves the one with this address to this person and sign-in.
	Save(context.Context, Device) error
	// Of lists a person's devices, the newest first. Live leaves out those whose sign-in has ended or run out.
	Of(ctx context.Context, userID uuid.UUID, live bool) ([]Device, error)
	// Delete removes one of a person's devices.
	Delete(ctx context.Context, userID, id uuid.UUID) (bool, error)
	// Forget removes the device with this address, whoever's it is.
	Forget(ctx context.Context, endpointHash []byte) error
	// SealedSubscriptions lists every stored subscription, those after one, and ReplaceSubscription stores one anew
	// where the old still is.
	SealedSubscriptions(ctx context.Context, after uuid.UUID, limit int) ([]secrets.Stored, error)
	ReplaceSubscription(ctx context.Context, old secrets.Stored, value []byte) (bool, error)
}

// Reseal puts every stored subscription under the current encryption key.
func (d *Devices) Reseal(ctx context.Context) (secrets.Resealed, error) {
	return d.Box.Reseal(ctx, d.Store.SealedSubscriptions, d.Store.ReplaceSubscription)
}

// Devices holds the rules for browsers that notifications are pushed to.
type Devices struct {
	TX    database.Transactor
	Store DeviceStore
	Box   secrets.Box
	Hash  secrets.MAC
	// PublicKey is what a browser subscribes with; empty while pushing is not set up.
	PublicKey string
	// Insecure allows a stand-in push service on a developer's machine.
	Insecure bool
}

// Available reports whether notifications can be pushed.
func (d *Devices) Available() bool { return d != nil && d.PublicKey != "" }

func (d *Devices) hash(endpoint string) []byte { return d.Hash.Sum("push_endpoint", endpoint) }

var errPushOff = httpx.Conflict("Browser notifications are not set up here.")

// Register has notifications pushed to a browser, for as long as the sign-in lasts.
func (d *Devices) Register(ctx context.Context, userID, sessionID uuid.UUID, to push.Subscription, name string) error {
	_, err := d.save(ctx, userID, sessionID, to, name, false)
	return err
}

// Refresh ties a browser that was already being sent to, for this person, to the sign-in it is used with now. It
// reports false, changing nothing, for any other: a browser someone else left registered is not taken over.
func (d *Devices) Refresh(ctx context.Context, userID, sessionID uuid.UUID, to push.Subscription, name string) (bool, error) {
	return d.save(ctx, userID, sessionID, to, name, true)
}

func (d *Devices) save(ctx context.Context, userID, sessionID uuid.UUID, to push.Subscription, name string, onlyKnown bool) (bool, error) {
	if !d.Available() {
		return false, errPushOff
	}
	if err := to.Check(d.Insecure); err != nil {
		return false, httpx.InvalidField("endpoint", "This browser's subscription cannot be used.")
	}
	plain, err := json.Marshal(to)
	if err != nil {
		return false, err
	}
	if utf8.RuneCountInString(name) > 200 {
		name = string([]rune(name)[:200])
	}
	hash := d.hash(to.Endpoint)
	saved := false
	err = d.TX.InTx(ctx, func(ctx context.Context) error {
		if err := d.Store.Lock(ctx, userID); err != nil {
			return err
		}
		have, err := d.Store.Of(ctx, userID, false)
		if err != nil {
			return err
		}
		if onlyKnown && !slices.ContainsFunc(have, func(device Device) bool { return bytes.Equal(device.EndpointHash, hash) }) {
			return nil
		}
		// Room is made by dropping the oldest: browsers come and go without saying so.
		others := have[:0:0]
		for _, device := range have {
			if !bytes.Equal(device.EndpointHash, hash) {
				others = append(others, device)
			}
		}
		for len(others) >= MaxDevices {
			oldest := others[len(others)-1]
			if _, err := d.Store.Delete(ctx, userID, oldest.ID); err != nil {
				return err
			}
			others = others[:len(others)-1]
		}
		id, err := uuid.NewV7()
		if err != nil {
			return fmt.Errorf("device id: %w", err)
		}
		saved = true
		return d.Store.Save(ctx, Device{
			ID: id, UserID: userID, SessionID: &sessionID, EndpointHash: hash, Sealed: d.Box.Seal(plain, hash), Name: name,
		})
	})
	return saved && err == nil, err
}

// Mine lists the person's browsers that are being sent to.
func (d *Devices) Mine(ctx context.Context, userID uuid.UUID) ([]Device, error) {
	if !d.Available() {
		return nil, nil
	}
	return d.Store.Of(ctx, userID, true)
}

// Remove stops sending to one of the person's browsers.
func (d *Devices) Remove(ctx context.Context, userID, id uuid.UUID) error {
	found, err := d.Store.Delete(ctx, userID, id)
	if err != nil {
		return err
	}
	if !found {
		return httpx.NotFound()
	}
	return nil
}

// open reads a device's subscription.
func (d *Devices) open(device Device) (push.Subscription, error) {
	var out push.Subscription
	plain, err := d.Box.Open(device.Sealed, device.EndpointHash)
	if err != nil {
		return out, fmt.Errorf("decrypt push subscription (was ENCRYPTION_KEY changed?): %w", err)
	}
	return out, json.Unmarshal(plain, &out)
}

// Gone forgets a browser its push service no longer knows.
func (d *Devices) Gone(ctx context.Context, endpoint string) error {
	return d.Store.Forget(ctx, d.hash(endpoint))
}
