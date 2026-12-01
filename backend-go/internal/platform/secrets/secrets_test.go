package secrets

import (
	"bytes"
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
)

func TestBox(t *testing.T) {
	box, err := NewBox(bytes.Repeat([]byte{1}, 32))
	if err != nil {
		t.Fatal(err)
	}
	sealed := box.Seal([]byte("a reset link"), []byte("record 1"))
	if bytes.Contains(sealed, []byte("reset")) {
		t.Fatal("not encrypted")
	}
	if bytes.Equal(sealed, box.Seal([]byte("a reset link"), []byte("record 1"))) {
		t.Error("the same text encrypts the same way twice")
	}
	if got, err := box.Open(sealed, []byte("record 1")); err != nil || string(got) != "a reset link" {
		t.Fatalf("open: %q, %v", got, err)
	}
	if _, err := box.Open(sealed, []byte("record 2")); err == nil {
		t.Error("opened for another record")
	}
	sealed[len(sealed)-1] ^= 1
	if _, err := box.Open(sealed, []byte("record 1")); err == nil {
		t.Error("opened after being changed")
	}
	if _, err := NewBox([]byte("short")); err == nil {
		t.Error("a short key was accepted")
	}
}

func TestTokensAndHashes(t *testing.T) {
	first, _ := NewToken()
	second, _ := NewToken()
	if first == second || len(first) < 43 {
		t.Errorf("tokens %q and %q", first, second)
	}
	a, _ := Derive([]byte("secret"), "one")
	b, _ := Derive([]byte("secret"), "two")
	if bytes.Equal(a, b) {
		t.Error("two purposes share a key")
	}
	mac := NewMAC(a)
	if bytes.Equal(mac.Sum("ab", "c"), mac.Sum("a", "bc")) {
		t.Error("boundaries between parts are lost")
	}
}

func TestChangingTheKey(t *testing.T) {
	old, now, lost := bytes.Repeat([]byte{1}, 32), bytes.Repeat([]byte{2}, 32), bytes.Repeat([]byte{3}, 32)
	box := func(key []byte, others ...[]byte) Box {
		b, err := NewBox(key, others...)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	before, changing, after := box(old), box(now, old), box(now)
	// More than a page of values: most from before, one already moved, one under a key nobody has.
	var stored []Stored
	for i := range resealPage + 5 {
		id := uuid.UUID{byte(i >> 8), byte(i), 1}
		sealer := before
		switch i {
		case 3:
			sealer = changing
		case 4:
			sealer = box(lost)
		}
		stored = append(stored, Stored{ID: id, Context: id[:], Value: sealer.Seal([]byte("secret"), id[:])})
	}
	if _, err := after.Open(stored[0].Value, stored[0].Context); err == nil {
		t.Fatal("the new key alone opens what the old one sealed")
	}
	if plain, err := changing.Open(stored[0].Value, stored[0].Context); err != nil || string(plain) != "secret" {
		t.Fatalf("%q %v", plain, err)
	}
	page := func(_ context.Context, from uuid.UUID, limit int) ([]Stored, error) {
		var out []Stored
		for _, s := range stored {
			if bytes.Compare(s.ID[:], from[:]) > 0 && len(out) < limit {
				out = append(out, s)
			}
		}
		return out, nil
	}
	replace := func(_ context.Context, was Stored, value []byte) (bool, error) {
		for i := range stored {
			if stored[i].ID == was.ID && bytes.Equal(stored[i].Value, was.Value) {
				if i == 7 { // changed by someone else meanwhile
					return false, nil
				}
				stored[i].Value = value
				return true, nil
			}
		}
		return false, nil
	}
	done, err := changing.Reseal(context.Background(), page, replace)
	if err != nil || done.Moved != len(stored)-3 || done.Current != 1 || len(done.Unreadable) != 1 || done.Unreadable[0] != stored[4].ID {
		t.Fatalf("%d moved, %d current, %v unreadable, %v", done.Moved, done.Current, done.Unreadable, err)
	}
	for i, s := range stored {
		if i == 4 || i == 7 {
			continue
		}
		if plain, err := after.Open(s.Value, s.Context); err != nil || string(plain) != "secret" {
			t.Fatalf("%d: %q %v", i, plain, err)
		}
	}
	again, err := changing.Reseal(context.Background(), page, func(context.Context, Stored, []byte) (bool, error) { return true, nil })
	if err != nil || again.Moved != 1 {
		t.Errorf("again: %+v %v", again, err)
	}
	failed := errors.New("no database")
	if _, err := changing.Reseal(context.Background(), page, func(context.Context, Stored, []byte) (bool, error) { return false, failed }); !errors.Is(err, failed) {
		t.Errorf("%v", err)
	}
	if _, err := NewBox(now, []byte("short")); err == nil {
		t.Error("a short old key was accepted")
	}
}
