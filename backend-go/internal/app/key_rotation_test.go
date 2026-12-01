package app_test

import (
	"bytes"
	"context"
	"testing"

	"starterkit/internal/platform/secrets"
)

// The encryption key is changed while people keep two-step verification and messages wait to be sent.
func TestTheEncryptionKeyIsChangedWithoutLosingAnything(t *testing.T) {
	w := seeded(t)
	old, replacement := bytes.Repeat([]byte{7}, 32), bytes.Repeat([]byte{9}, 32)
	with := func(key []byte, others ...[]byte) site {
		t.Helper()
		return serve(t, w, func(w *world, _ string) {
			w.infra.Config.EncryptionKey, w.infra.Config.OtherKeys = key, others
		})
	}
	signsIn := func(s site, secret string) {
		t.Helper()
		s.later(t)
		b := s.browser(t)
		b.want(200, b.signIn("member@example.com", password))
		b.want(200, b.post("/api/v1/auth/mfa/verify", object{"code": appCode(t, secret, 0)}))
		if !b.signedIn() {
			t.Fatal("not signed in")
		}
	}

	first := with(old)
	member := first.signedInAs(t, "member@example.com")
	enrolled := member.turnOn()
	// The news of it waits to be sent.
	waiting := w.queue.take()
	if len(waiting) == 0 {
		t.Fatal("nothing waits")
	}

	// Both keys: what is under the old one opens, and what is written now is under the new.
	both := with(replacement, old)
	signsIn(both, enrolled.secret)
	for round, want := range []secrets.Resealed{{Moved: 1}, {Current: 1}} {
		got, err := both.modules.Factors.Reseal(context.Background())
		if err != nil || got.Moved != want.Moved || got.Current != want.Current || len(got.Unreadable) != 0 {
			t.Fatalf("authenticators, round %d: %+v %v", round, got, err)
		}
	}
	messages, err := both.modules.Dispatcher.Reseal(context.Background())
	if err != nil || messages.Moved < len(waiting) || len(messages.Unreadable) != 0 {
		t.Fatalf("messages: %+v %v", messages, err)
	}

	// The old key can go.
	only := with(replacement)
	signsIn(only, enrolled.secret)
	for _, id := range waiting {
		if err := only.modules.Dispatcher.Deliver(context.Background(), id); err != nil {
			t.Fatal(err)
		}
	}
	if sent := only.sent(t); len(sent) == 0 {
		t.Error("the waiting message was not sent")
	}
	if n := only.count(t, `SELECT count(*) FROM notification_deliveries WHERE status = 'sent'`); n < len(waiting) {
		t.Errorf("%d sent of %d", n, len(waiting))
	}
	// The old one alone opens none of it now.
	back, err := with(old).modules.Factors.Reseal(context.Background())
	if err != nil || len(back.Unreadable) != 1 {
		t.Errorf("%+v %v", back, err)
	}
}
