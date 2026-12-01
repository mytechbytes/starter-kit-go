package broadcast_test

import (
	"context"
	"log/slog"
	"sync/atomic"
	"testing"
	"time"

	"starterkit/internal/platform/broadcast"
	"starterkit/internal/testsupport"
)

func TestWhatOneSaysTheOthersHear(t *testing.T) {
	ctx, stop := context.WithCancel(context.Background())
	quiet := slog.New(slog.DiscardHandler)
	client := testsupport.Redis(t)
	here, there := broadcast.New(client, quiet), broadcast.New(client, quiet)
	var flags, words atomic.Int64
	there.On("flags", func() { flags.Add(1) })
	there.On("words", func() { words.Add(1) })
	ended := make(chan error, 1)
	go func() { ended <- there.Run(ctx) }()
	select {
	case <-there.Ready():
	case <-time.After(5 * time.Second):
		t.Fatal("not listening")
	}
	// On starting to listen, whatever is held is taken to be old.
	if flags.Load() != 1 || words.Load() != 1 {
		t.Fatalf("%d %d", flags.Load(), words.Load())
	}
	here.Say(context.Background(), "flags")
	for deadline := time.Now().Add(5 * time.Second); flags.Load() != 2; time.Sleep(10 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("not heard")
		}
	}
	if words.Load() != 1 {
		t.Error("heard of another topic")
	}
	// A caller who has left does not keep the others from hearing.
	left, leave := context.WithCancel(context.Background())
	leave()
	here.Say(left, "words")
	for deadline := time.Now().Add(5 * time.Second); words.Load() != 2; time.Sleep(10 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("not heard after the caller left")
		}
	}
	stop()
	if err := <-ended; err != nil {
		t.Error(err)
	}
}
