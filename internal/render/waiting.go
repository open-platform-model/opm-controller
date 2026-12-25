package render

import (
	"context"
	"errors"
	"slices"
	"time"
)

// ErrSlotBusy reports that Run took no slot and started no render: no slot
// came free in the time a caller may wait. Ask again soon. The error is a
// *BusyError.
var ErrSlotBusy = errors.New("no render slot is free")

// BusyError says what an object that got no slot waits for.
type BusyError struct {
	// Holders are the keys of the renders that hold the slots now.
	Holders []string
	// Waited is how long the object has been asking for a slot.
	Waited time.Duration

	mayReport func(every time.Duration) bool
}

// MayReport reports whether the waiting object's status may be written again,
// at most once in every, and counts that write. It is true without a record of
// the wait.
func (e *BusyError) MayReport(every time.Duration) bool {
	return e.mayReport == nil || e.mayReport(every)
}

func (e *BusyError) Error() string        { return ErrSlotBusy.Error() }
func (e *BusyError) Is(target error) bool { return target == ErrSlotBusy }

// forgetAfter is how long after its last request a waiting object still counts.
// One that was deleted or suspended stops asking and is forgotten.
const forgetAfter = 15 * time.Second

// waiter is one object that asks for a slot.
type waiter struct {
	since, seen time.Time
	// seated is true while a caller of the object blocks for a slot.
	seated bool
	// reported is when the object's status last said that it waits.
	reported time.Time
}

// LimitWaiting bounds how Run waits, so that a slow render does not hold the
// reconcile workers: at most seats callers block for a slot at once, each for
// at most patience, and every other one gets a *BusyError at once. A seat goes
// to the objects that have waited longest. Without it Run blocks until a slot
// is free. Call it before the pool is used.
func (s *Slots) LimitWaiting(seats int, patience time.Duration) *Slots {
	s.seats, s.patience = seats, patience
	s.waiting = map[string]*waiter{}
	return s
}

// Busy returns the *BusyError Run would return for key right now because no
// slot is free and every seat is taken, and nil when Run would render or wait.
// A caller that prepares a render at some cost asks first.
func (s *Slots) Busy(key string) error {
	if s == nil || s.waiting == nil || len(s.ch) < cap(s.ch) {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	w := s.ask(key, now)
	if s.seatFree(key, w, now) {
		return nil
	}
	return s.busy(w, now)
}

// acquire takes a slot for key as Run does.
func (s *Slots) acquire(ctx context.Context, key string) (release func(), err error) {
	if s == nil || s.waiting == nil || key == "" {
		release, err = s.Acquire(ctx)
		if err == nil {
			release = s.holding(key, release)
		}
		return release, err
	}
	s.mu.Lock()
	now := time.Now()
	w := s.ask(key, now)
	if !s.seatFree(key, w, now) {
		defer s.mu.Unlock()
		return nil, s.busy(w, now)
	}
	w.seated = true
	s.mu.Unlock()

	bounded, cancel := context.WithTimeout(ctx, s.patience)
	defer cancel()
	release, err = s.Acquire(bounded)

	s.mu.Lock()
	defer s.mu.Unlock()
	w.seated = false
	w.seen = time.Now()
	switch {
	case err == nil:
		delete(s.waiting, key)
		return s.holdingLocked(key, release), nil
	case ctx.Err() != nil:
		return nil, ctx.Err()
	}
	return nil, s.busy(w, w.seen)
}

// ask records that key asks for a slot and drops the objects that stopped
// asking. s.mu is held.
func (s *Slots) ask(key string, now time.Time) *waiter {
	for k, w := range s.waiting {
		if !w.seated && now.Sub(w.seen) > forgetAfter {
			delete(s.waiting, k)
		}
	}
	w, ok := s.waiting[key]
	if !ok {
		w = &waiter{since: now}
		s.waiting[key] = w
	}
	w.seen = now
	return w
}

// seatFree reports whether w may block for a slot: a seat is free, and fewer
// objects without a seat have waited longer than there are free seats. s.mu is
// held.
func (s *Slots) seatFree(key string, w *waiter, now time.Time) bool {
	seated, older := 0, 0
	for k, other := range s.waiting {
		switch {
		case other.seated:
			seated++
		case k != key && other.since.Before(w.since) && now.Sub(other.seen) <= forgetAfter:
			older++
		}
	}
	return older < s.seats-seated
}

func (s *Slots) busy(w *waiter, now time.Time) *BusyError {
	holders := make([]string, 0, len(s.holders))
	for k := range s.holders {
		holders = append(holders, k)
	}
	slices.Sort(holders)
	return &BusyError{Holders: holders, Waited: now.Sub(w.since), mayReport: func(every time.Duration) bool {
		s.mu.Lock()
		defer s.mu.Unlock()
		if time.Since(w.reported) < every {
			return false
		}
		w.reported = time.Now()
		return true
	}}
}

// holding records key as a holder of a slot until release is called.
func (s *Slots) holding(key string, release func()) func() {
	if s == nil || key == "" {
		return release
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.holdingLocked(key, release)
}

func (s *Slots) holdingLocked(key string, release func()) func() {
	s.holders[key]++
	return func() {
		s.mu.Lock()
		if s.holders[key]--; s.holders[key] <= 0 {
			delete(s.holders, key)
		}
		s.mu.Unlock()
		release()
	}
}
