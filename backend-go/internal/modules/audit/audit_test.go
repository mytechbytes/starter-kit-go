package audit

import (
	"context"
	"errors"
	"net/netip"
	"testing"

	"github.com/google/uuid"

	"starterkit/internal/shared/principal"
	"starterkit/internal/shared/requestmeta"
)

type memory struct {
	records []Record
	failing error
}

func (m *memory) Insert(_ context.Context, r Record) error {
	m.records = append(m.records, r)
	return m.failing
}
func (m *memory) ListByActor(context.Context, uuid.UUID, int) ([]Item, error) { return nil, nil }
func (m *memory) SecurityEvents(context.Context, uuid.UUID, bool, int, int) ([]Event, int, error) {
	return nil, 0, nil
}

func TestWhoActedAndFromWhereComeFromTheRequest(t *testing.T) {
	store := &memory{}
	caller := uuid.New()
	ctx := principal.With(context.Background(), principal.Principal{UserID: caller})
	ctx = requestmeta.With(ctx, requestmeta.Meta{IP: netip.MustParseAddr("203.0.113.9")})
	if err := NewRecorder(store).Record(ctx, Entry{Category: Admin, Action: "role.created", TargetType: "role"}); err != nil {
		t.Fatal(err)
	}
	got := store.records[0]
	if got.ActorID == nil || *got.ActorID != caller || got.Request.IP.String() != "203.0.113.9" || got.ID == uuid.Nil {
		t.Errorf("%+v", got)
	}
}

func TestWhatTheSystemDoesHasNoActor(t *testing.T) {
	store := &memory{}
	if err := NewRecorder(store).Record(context.Background(), Entry{Category: Category("billing"), Action: "billing.invoice_issued", TargetType: "invoice"}); err != nil {
		t.Fatal(err)
	}
	if store.records[0].ActorID != nil {
		t.Error("an actor was made up")
	}
}

func TestAnEntryThatSaysTooLittleIsRefused(t *testing.T) {
	store := &memory{}
	for _, entry := range []Entry{
		{Action: "a.b", TargetType: "a"}, {Category: Admin, TargetType: "a"}, {Category: Admin, Action: "a.b"},
	} {
		if NewRecorder(store).Record(context.Background(), entry) == nil {
			t.Errorf("accepted %+v", entry)
		}
	}
	if len(store.records) != 0 {
		t.Error("something was stored")
	}
}

// A change whose record cannot be written must fail, so that its transaction is undone.
func TestAFailureToStoreIsReported(t *testing.T) {
	broken := errors.New("disk full")
	err := NewRecorder(&memory{failing: broken}).Record(context.Background(), Entry{Category: Admin, Action: "a.b", TargetType: "a"})
	if !errors.Is(err, broken) {
		t.Errorf("err = %v", err)
	}
}
