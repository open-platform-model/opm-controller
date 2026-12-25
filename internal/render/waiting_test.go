package render

import (
	"context"
	"errors"
	"testing"
	"time"
)

// A pool with limited waiting gives a caller back its worker instead of
// blocking it behind a slow render, and says who holds the slot.
func TestLimitWaiting(t *testing.T) {
	ctx := context.Background()
	s := NewSlots(1).LimitWaiting(1, 50*time.Millisecond)

	hold, started, done := make(chan struct{}), make(chan struct{}), make(chan error, 1)
	go func() {
		done <- s.Run(ctx, "ModuleInstance/a/slow", 0, func(context.Context) {
			close(started)
			<-hold
		})
	}()
	<-started

	// The first that asks blocks for the patience only.
	err := s.Run(ctx, "ModuleInstance/a/second", 0, func(context.Context) { t.Error("rendered without a slot") })
	busy, ok := errors.AsType[*BusyError](err)
	if !ok || !errors.Is(err, ErrSlotBusy) {
		t.Fatalf("err = %v, want a *BusyError", err)
	}
	if len(busy.Holders) != 1 || busy.Holders[0] != "ModuleInstance/a/slow" {
		t.Errorf("holders = %v, want the slow render", busy.Holders)
	}

	// Its status is written once in a while, not at every change.
	if !busy.MayReport(time.Hour) || busy.MayReport(time.Hour) {
		t.Error("want one report within the interval")
	}

	// A newer one gets no seat while the older one still asks.
	start := time.Now()
	if err := s.Run(ctx, "ModuleInstance/a/third", 0, func(context.Context) {}); !errors.Is(err, ErrSlotBusy) {
		t.Fatalf("err = %v, want ErrSlotBusy", err)
	}
	if waited := time.Since(start); waited > 40*time.Millisecond {
		t.Errorf("the newer object blocked for %s, want no wait", waited)
	}
	if s.Busy("ModuleInstance/a/second") != nil {
		t.Error("the oldest object may wait for the slot")
	}

	close(hold)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"ModuleInstance/a/second", "ModuleInstance/a/third"} {
		if err := s.Run(ctx, key, time.Minute, func(context.Context) {}); err != nil {
			t.Errorf("Run(%s) = %v", key, err)
		}
	}
	if s.Held() != 0 || len(s.holders) != 0 || len(s.waiting) != 0 {
		t.Errorf("held %d, holders %v, waiting %d; want nothing left", s.Held(), s.holders, len(s.waiting))
	}
}

// Many callers on one slot all render in the end, one at a time.
func TestLimitWaitingUnderLoad(t *testing.T) {
	s := NewSlots(1).LimitWaiting(2, 5*time.Millisecond)
	running, count := 0, 0
	results := make(chan struct{})
	const objects = 20
	for i := range objects {
		key := "ModuleInstance/a/" + string(rune('a'+i))
		go func() {
			for {
				err := s.Run(context.Background(), key, 0, func(context.Context) {
					// Unguarded on purpose: the slot is what excludes, and
					// the race detector would say otherwise.
					running++
					if running != 1 {
						t.Error("two renders at once")
					}
					time.Sleep(time.Millisecond)
					count++
					running--
				})
				if err == nil {
					results <- struct{}{}
					return
				}
				time.Sleep(time.Millisecond)
			}
		}()
	}
	for range objects {
		select {
		case <-results:
		case <-time.After(20 * time.Second):
			t.Fatal("an object never got a slot")
		}
	}
	if count != objects {
		t.Errorf("renders = %d, want %d", count, objects)
	}
}
