package app_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"starterkit/internal/modules/notifications"
	"starterkit/internal/modules/security"
)

func message(expires time.Time) notifications.Message {
	return notifications.Message{
		Channel: notifications.Email, To: "sam@example.com", Event: notifications.ResetPassword, ExpiresAt: expires,
		Data: map[string]string{"Name": "Sam", "Link": "https://app.test/reset-password#token=secret"},
	}
}

func TestMessagesAreSentOnlyForWhatHappened(t *testing.T) {
	w := seeded(t)
	ctx := context.Background()
	undone := errors.New("undone")
	err := w.db.InTx(ctx, func(ctx context.Context) error {
		if err := w.outbox(t).Send(ctx, message(time.Time{})); err != nil {
			return err
		}
		if len(w.queue.ids) != 0 {
			t.Error("queued before the change was real")
		}
		return undone
	})
	if !errors.Is(err, undone) || len(w.queue.take()) != 0 || w.count(t, `SELECT count(*) FROM notification_deliveries`) != 0 {
		t.Errorf("a message survived a change that was undone: %v", err)
	}
	if err := w.db.InTx(ctx, func(ctx context.Context) error { return w.outbox(t).Send(ctx, message(time.Time{})) }); err != nil {
		t.Fatal(err)
	}
	if len(w.queue.take()) != 1 {
		t.Error("not queued after the change was kept")
	}
}

func TestMessagesAreTriedAgainThenGivenUp(t *testing.T) {
	w := seeded(t)
	ctx := context.Background()
	// The queue is down: the change succeeds, and the sweep finds the message.
	w.queue.fail = errors.New("redis is away")
	if err := w.outbox(t).Send(ctx, message(time.Time{})); err != nil {
		t.Fatal(err)
	}
	w.queue.fail = nil
	if err := w.modules.Dispatcher.Sweep(ctx); err != nil {
		t.Fatal(err)
	}
	ids := w.queue.take()
	if len(ids) != 1 {
		t.Fatalf("swept %d", len(ids))
	}
	id := ids[0]

	w.inbox.fail = errors.New("mail server is away")
	for attempt := 1; attempt <= 5; attempt++ {
		if err := w.modules.Dispatcher.Deliver(ctx, id); err != nil {
			t.Fatal(err)
		}
		if attempt < 5 {
			// Not before its time.
			if err := w.modules.Dispatcher.Deliver(ctx, id); err != nil {
				t.Fatal(err)
			}
			if n := w.count(t, `SELECT attempts FROM notification_deliveries WHERE status = 'pending' AND next_attempt_at > now() AND content_encrypted IS NOT NULL`); n != attempt {
				t.Fatalf("attempts = %d, want %d", n, attempt)
			}
			w.exec(t, `UPDATE notification_deliveries SET next_attempt_at = now()`)
		}
	}
	if n := w.count(t, `SELECT count(*) FROM notification_deliveries WHERE status = 'failed' AND attempts = 5 AND content_encrypted IS NULL AND last_error LIKE '%away%'`); n != 1 {
		t.Error("not given up and erased")
	}
}

func TestAMessageIsSentOnceAndNotLate(t *testing.T) {
	w := seeded(t)
	ctx := context.Background()
	if err := w.outbox(t).Send(ctx, message(time.Time{})); err != nil {
		t.Fatal(err)
	}
	id := w.queue.take()[0]
	for range 2 {
		if err := w.modules.Dispatcher.Deliver(ctx, id); err != nil {
			t.Fatal(err)
		}
	}
	if sent := w.sent(t); len(sent) != 1 {
		t.Errorf("sent %d times", len(sent))
	}
	// A worker that stopped half way leaves it to be taken again.
	w.exec(t, `UPDATE notification_deliveries SET status = 'sending', content_encrypted = '\x00', next_attempt_at = now() - interval '1 second'`)
	if err := w.modules.Dispatcher.Sweep(ctx); err != nil || len(w.queue.take()) != 1 {
		t.Errorf("a stalled message was not swept: %v", err)
	}

	if err := w.outbox(t).Send(ctx, message(time.Now().Add(-time.Second))); err != nil {
		t.Fatal(err)
	}
	if err := w.modules.Dispatcher.Deliver(ctx, w.queue.take()[0]); err != nil {
		t.Fatal(err)
	}
	if sent := w.sent(t); len(sent) != 0 || w.count(t, `SELECT count(*) FROM notification_deliveries WHERE status = 'skipped'`) != 1 {
		t.Errorf("a link no longer working was sent: %v", sent)
	}
}

type brokenRevocations struct{}

func (brokenRevocations) Mark(context.Context, uuid.UUID, time.Duration) error {
	return errors.New("away")
}
func (brokenRevocations) Revoked(context.Context, uuid.UUID) (bool, error) {
	return false, errors.New("away")
}
func (brokenRevocations) FirstSight(context.Context, uuid.UUID, time.Duration) (bool, error) {
	return false, errors.New("away")
}

// Without Redis, the database decides; a session is never assumed to run.
func TestSessionsWithoutRedis(t *testing.T) {
	w := seeded(t)
	ctx := context.Background()
	tokens, err := w.modules.Sessions.Start(ctx, w.user(t, "member@example.com"), security.Password, false, false)
	if err != nil {
		t.Fatal(err)
	}
	broken := *w.modules.Sessions
	broken.Revocations = brokenRevocations{}
	if who, err := broken.Identify(ctx, tokens.Access); err != nil || who.SessionID != tokens.SessionID {
		t.Fatalf("a running session: %v", err)
	}
	// Ending a session must report that it could not take full effect.
	if err := broken.End(ctx, tokens.Access, ""); err == nil {
		t.Error("ending reported success")
	}
	w.exec(t, `UPDATE user_sessions SET revoked_at = now()`)
	if _, err := broken.Identify(ctx, tokens.Access); err == nil {
		t.Error("an ended session was accepted")
	}
	w.exec(t, `DELETE FROM user_sessions`)
	if _, err := broken.Identify(ctx, tokens.Access); err == nil {
		t.Error("a session that is gone was accepted")
	}
}
