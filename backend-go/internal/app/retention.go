package app

import (
	"context"
	"errors"
	"time"
)

// How long records that are of no further use are kept, counted from when they were made or ran out.
// docs/DEPLOYMENT.md lists the same. The audit log, invoices, payments and consents are kept for good.
const (
	day = 24 * time.Hour

	keepCodes                = 30 * day
	keepLinks                = 30 * day
	keepSessions             = 90 * day
	keepSignIns              = 365 * day
	keepDeliveries           = 90 * day
	keepTeamInvitations      = 180 * day
	keepNotifications        = 365 * day
	keepDeletedNotifications = 30 * day
)

// Prune removes the records that have been kept long enough and says how many of each kind went. A kind that fails does
// not stop the others; what is left goes the next time.
func Prune(ctx context.Context, m Modules, now time.Time) (map[string]int64, error) {
	ago := func(kept time.Duration) time.Time { return now.Add(-kept) }
	removed := map[string]int64{}
	var failures []error
	type step struct {
		kind  string
		prune func() (int64, error)
	}
	steps := []step{
		{"codes", func() (int64, error) { return m.Auth.PruneCodes(ctx, ago(keepCodes)) }},
		{"links", func() (int64, error) { return m.Auth.PruneLinks(ctx, ago(keepLinks)) }},
		{"sessions", func() (int64, error) { return m.Sessions.PruneSessions(ctx, ago(keepSessions)) }},
		{"sign-ins", func() (int64, error) { return m.Sessions.PruneLogins(ctx, ago(keepSignIns)) }},
		{"deliveries", func() (int64, error) { return m.Dispatcher.Prune(ctx, ago(keepDeliveries)) }},
		{"team invitations", func() (int64, error) { return m.Teams.PruneInvitations(ctx, ago(keepTeamInvitations)) }},
		{"notifications", func() (int64, error) {
			return m.Center.Prune(ctx, ago(keepNotifications), ago(keepDeletedNotifications))
		}},
	}
	// Each module says what it keeps, and for how long.
	for _, part := range m.Added {
		for _, own := range part.Prune {
			steps = append(steps, step{own.Name, func() (int64, error) { return own.Remove(ctx, ago(own.Keep)) }})
		}
	}
	for _, step := range steps {
		n, err := step.prune()
		if err != nil {
			failures = append(failures, errors.New("removing old "+step.kind+": "+err.Error()))
			continue
		}
		removed[step.kind] = n
	}
	return removed, errors.Join(failures...)
}
