package postgres

import (
	"context"

	"github.com/google/uuid"

	"starterkit/internal/modules/notifications"
	"starterkit/internal/platform/secrets"
)

// Browsers stores the browsers notifications are pushed to. It implements notifications.DeviceStore.
type Browsers struct{ *Repository }

// Lock implements notifications.DeviceStore.
func (b Browsers) Lock(ctx context.Context, userID uuid.UUID) error {
	return b.queries(ctx).LockDevices(ctx, userID)
}

// Save implements notifications.DeviceStore.
func (b Browsers) Save(ctx context.Context, d notifications.Device) error {
	return b.queries(ctx).SaveDevice(ctx, SaveDeviceParams{
		ID: d.ID, UserID: d.UserID, SessionID: d.SessionID, EndpointHash: d.EndpointHash, Subscription: d.Sealed, Device: d.Name,
	})
}

// Of implements notifications.DeviceStore.
func (b Browsers) Of(ctx context.Context, userID uuid.UUID, live bool) ([]notifications.Device, error) {
	rows, err := b.queries(ctx).ListDevices(ctx, ListDevicesParams{UserID: userID, Live: live})
	if err != nil {
		return nil, err
	}
	out := make([]notifications.Device, len(rows))
	for i, row := range rows {
		out[i] = notifications.Device{
			ID: row.ID, UserID: row.UserID, SessionID: row.SessionID, EndpointHash: row.EndpointHash, Sealed: row.Subscription,
			Name: row.Device, CreatedAt: row.CreatedAt,
		}
	}
	return out, nil
}

// Delete implements notifications.DeviceStore.
func (b Browsers) Delete(ctx context.Context, userID, id uuid.UUID) (bool, error) {
	n, err := b.queries(ctx).DeleteDevice(ctx, DeleteDeviceParams{ID: id, UserID: userID})
	return n > 0, err
}

// Forget implements notifications.DeviceStore.
func (b Browsers) Forget(ctx context.Context, endpointHash []byte) error {
	return b.queries(ctx).ForgetDevice(ctx, endpointHash)
}

// SealedSubscriptions implements notifications.DeviceStore.
func (b Browsers) SealedSubscriptions(ctx context.Context, after uuid.UUID, limit int) ([]secrets.Stored, error) {
	rows, err := b.queries(ctx).ListSealedDevices(ctx, ListSealedDevicesParams{After: after, MaxRows: int32(limit)})
	out := make([]secrets.Stored, len(rows))
	for i, row := range rows {
		// Bound to its address, as notifications.Devices seals it.
		out[i] = secrets.Stored{ID: row.ID, Context: row.EndpointHash, Value: row.Subscription}
	}
	return out, err
}

// ReplaceSubscription implements notifications.DeviceStore.
func (b Browsers) ReplaceSubscription(ctx context.Context, old secrets.Stored, value []byte) (bool, error) {
	n, err := b.queries(ctx).ReplaceDeviceSubscription(ctx, ReplaceDeviceSubscriptionParams{ID: old.ID, Old: old.Value, Value: value})
	return n > 0, err
}
