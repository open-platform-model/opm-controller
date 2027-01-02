package reconcile

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"time"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	"github.com/open-platform-model/opm-controller/internal/apply"
	"github.com/open-platform-model/opm-controller/internal/livewatch"
)

// firstPause is the time between the first undo of a field and the second.
// Each further pause is twice as long.
const firstPause = 10 * time.Second

// UndoLimits says when undoing the same again ends. Zero values mean the
// defaults.
type UndoLimits struct {
	// MaxTries is how often a field is put back. Default 20.
	MaxTries int
	// MaxPause is the longest time between two undos. Default one hour.
	MaxPause time.Duration
	// HeldFor is how long the rendered values have to hold until the undos
	// before are forgotten. Default one hour.
	HeldFor time.Duration
}

func (l UndoLimits) withDefaults() UndoLimits {
	return UndoLimits{
		MaxTries: cmp.Or(l.MaxTries, 20),
		MaxPause: cmp.Or(l.MaxPause, time.Hour),
		HeldFor:  cmp.Or(l.HeldFor, time.Hour),
	}
}

// pause is the time between the undo number tries and the next one.
func (l UndoLimits) pause(tries int) time.Duration {
	pause := firstPause
	for range tries - 1 {
		if pause >= l.MaxPause {
			break
		}
		pause *= 2
	}
	return min(pause, l.MaxPause)
}

// fights is what an instance remembers of the objects that were put back or
// could not be. Only the reconcile of the instance uses it, one at a time.
//
// With Report nothing is put back. Then it holds the objects that differ and
// those that could not be compared.
type fights struct {
	limits  UndoLimits
	report  bool
	objects map[livewatch.Object]*fight
	// unmanaged are the objects that name fields to leave alone.
	unmanaged map[livewatch.Object]apply.Unmanaged
}

// fight is the memory of one object.
type fight struct {
	// undone counts how often each field was put back. A deletion counts as
	// the field deletedField.
	undone map[string]int
	// last is the time of the last undo.
	last time.Time
	// right is since when the object has the rendered values, zero while it
	// differs.
	right time.Time
	// failures counts the comparisons and undos that failed in a row. Each
	// one is a try.
	failures int

	// next is when the object is looked at again, zero when it does not wait.
	next time.Time
	// over says that the object is not put back any more.
	over bool
	// left is how Drifted names the object while it waits, is over or is
	// reported.
	left notUndone

	// settled says that the fields that the object names to be left alone
	// changed, so that it is looked at whatever it waits for.
	settled bool
	// reported says that the object differs and is only named. It then waits
	// for the next comparison, which an edit in the meantime asks for (again).
	reported, again bool
}

// lastUndo is when an object was last put back, zero for never.
func (f *fights) lastUndo() time.Time {
	var last time.Time
	for _, one := range f.objects {
		last = later(last, one.last)
	}
	return last
}

// deletedField stands for the whole object in the counts.
const deletedField = "deleted"

func newFights(limits UndoLimits, report bool) *fights {
	return &fights{limits: limits.withDefaults(), report: report,
		objects: map[livewatch.Object]*fight{}, unmanaged: map[livewatch.Object]apply.Unmanaged{}}
}

// saw takes note of the edits since the last look, and ends the waits of
// reported objects that nobody edited again.
func (f *fights) saw(edited map[livewatch.Object]bool, now time.Time) {
	for obj, one := range f.objects {
		named, again := edited[obj]
		one.settled = one.settled || named
		one.again = one.again || again
		if one.reported && !one.again && !now.Before(one.next) {
			one.next = time.Time{}
		}
	}
}

// waits reports whether obj is left alone at now: until its pause is over, or
// for good. A comparison of every object includes those that were given up.
func (f *fights) waits(obj livewatch.Object, now time.Time, every bool) bool {
	one := f.objects[obj]
	return one != nil && !one.settled && ((one.over && !every) || now.Before(one.next))
}

// due reports whether a pause of obj has ended, so that it is looked at again.
func (f *fights) due(obj livewatch.Object, now time.Time) bool {
	one := f.objects[obj]
	return one != nil && !one.next.IsZero() && !now.Before(one.next)
}

func (f *fights) anyDue(now time.Time) bool {
	for obj := range f.objects {
		if f.due(obj, now) {
			return true
		}
	}
	return false
}

// next is the time until the first pause ends, zero when nothing waits.
func (f *fights) next(now time.Time) time.Duration {
	var first time.Time
	for _, one := range f.objects {
		if !one.next.IsZero() && (first.IsZero() || one.next.Before(first)) {
			first = one.next
		}
	}
	if first.IsZero() {
		return 0
	}
	return max(first.Sub(now), time.Millisecond)
}

// waiting returns the objects whose edits wake nobody.
func (f *fights) waiting() map[livewatch.Object]struct{} {
	out := map[livewatch.Object]struct{}{}
	for obj, one := range f.objects {
		if one.over || !one.next.IsZero() {
			out[obj] = struct{}{}
		}
	}
	return out
}

// left returns the objects of render that wait or were given up.
func (f *fights) left(render []*unstructured.Unstructured) (waiting, over []notUndone) {
	for _, obj := range render {
		switch one := f.objects[livewatch.ObjectOf(obj)]; {
		case one == nil:
		case one.over:
			over = append(over, one.left)
		case one.reported, !one.next.IsZero():
			waiting = append(waiting, one.left)
		}
	}
	return waiting, over
}

func (f *fights) of(obj livewatch.Object) *fight {
	if f.objects[obj] == nil {
		f.objects[obj] = &fight{undone: map[string]int{}}
	}
	return f.objects[obj]
}

// setRight remembers that obj has the rendered values.
func (f *fights) setRight(obj livewatch.Object, now time.Time) {
	one := f.objects[obj]
	if one == nil {
		return
	}
	one.failures, one.next, one.over = 0, time.Time{}, false
	if one.right.IsZero() {
		one.right = now
	}
	// Whoever named the field ended the fight.
	if f.report || one.settled || now.Sub(one.right) >= f.limits.HeldFor {
		delete(f.objects, obj)
	}
}

// answer is what to do about an object that differs.
type answer int

const (
	undoNow answer = iota
	undoLater
	giveUp
	gaveUp
)

// differs decides about an object whose fields differ. changes names them for
// a person.
func (f *fights) differs(obj *unstructured.Unstructured, name, changes string, fields []string, now time.Time) answer {
	id := livewatch.ObjectOf(obj)
	one := f.of(id)
	if !one.right.IsZero() && now.Sub(one.right) >= f.limits.HeldFor {
		delete(f.objects, id)
		one = f.of(id)
	}
	one.right, one.settled = time.Time{}, false
	tries := 0
	for _, field := range fields {
		tries = max(tries, one.undone[field])
	}
	one.left = notUndone{object: obj, compared: true}
	if tries >= f.limits.MaxTries {
		before := one.over
		one.over, one.next = true, time.Time{}
		one.left.name = fmt.Sprintf("%s (%s, put back %s)", name, changes, times(tries))
		if before {
			return gaveUp
		}
		return giveUp
	}
	// An object that was given up after refusals stays so until a try succeeds.
	one.next = time.Time{}
	if tries > 0 {
		if next := one.last.Add(f.limits.pause(tries)); now.Before(next) {
			one.over, one.next = false, next
			one.left.name = fmt.Sprintf("%s (%s, put back %s, next at %s)", name, changes, times(tries),
				next.UTC().Format("15:04:05 MST"))
			return undoLater
		}
	}
	return undoNow
}

// setUndone counts an undo of fields.
func (f *fights) setUndone(obj livewatch.Object, fields []string, now time.Time) {
	one := f.of(obj)
	for _, field := range fields {
		one.undone[field]++
	}
	one.last, one.right, one.failures, one.next, one.over = now, now, 0, time.Time{}, false
}

// setFailed counts a try that failed, because the object could not be compared
// or written. It reports whether that was the last one.
func (f *fights) setFailed(left notUndone, now time.Time) (last bool) {
	one := f.of(livewatch.ObjectOf(left.object))
	one.failures++
	one.left, one.settled, one.reported, one.again = left, false, false, false
	if f.report || one.failures < f.limits.MaxTries {
		one.next = now.Add(f.limits.pause(one.failures))
		return false
	}
	last = !one.over
	one.over, one.next = true, time.Time{}
	one.left.name = strings.TrimSuffix(one.left.name, ")") + ", tried " + times(one.failures) + ")"
	return last
}

// setBusy lets the object of left wait because another program wrote it at the
// same time. That is no try.
func (f *fights) setBusy(left notUndone, now time.Time) {
	one := f.of(livewatch.ObjectOf(left.object))
	one.left, one.next = left, now.Add(firstPause)
}

// setReported remembers that the object of left differs, and lets its further
// edits wait.
func (f *fights) setReported(left notUndone, now time.Time) {
	f.objects[livewatch.ObjectOf(left.object)] = &fight{
		undone: map[string]int{}, left: left, reported: true, next: now.Add(firstPause)}
}

func (f *fights) setUnmanaged(objects []apply.Unmanaged) {
	for _, one := range objects {
		f.unmanaged[livewatch.ObjectOf(one.Object)] = one
	}
}

// sawUnmanaged remembers which of objects name fields to leave alone. It
// returns the edited ones whose lines that name no field are others than before.
func (f *fights) sawUnmanaged(
	objects []*unstructured.Unstructured, found []apply.Unmanaged, edited map[livewatch.Object]bool,
) []apply.Unmanaged {
	before := map[livewatch.Object]string{}
	for _, obj := range objects {
		id := livewatch.ObjectOf(obj)
		before[id] = f.unmanaged[id].Unknown()
		delete(f.unmanaged, id)
	}
	f.setUnmanaged(found)
	return slices.DeleteFunc(slices.Clone(found), func(one apply.Unmanaged) bool {
		id := livewatch.ObjectOf(one.Object)
		_, was := edited[id]
		return !was || one.Unknown() == before[id]
	})
}

// notes says which fields of the objects of render are left alone, and which
// lines name none.
func (f *fights) notes(render []*unstructured.Unstructured) []string {
	var notes []string
	for _, obj := range render {
		one, ok := f.unmanaged[livewatch.ObjectOf(obj)]
		if !ok {
			continue
		}
		for _, note := range []string{one.Left(), one.Unknown()} {
			if note != "" {
				notes = append(notes, note)
			}
		}
	}
	if more := len(notes) - maxNotes; more > 0 {
		notes = append(notes[:maxNotes:maxNotes], fmt.Sprintf("and %d more", more))
	}
	return notes
}

// maxNotes is the most notes about fields left alone that Drifted holds.
const maxNotes = 5

func times(n int) string {
	if n == 1 {
		return "once"
	}
	return fmt.Sprintf("%d times", n)
}

// fieldsIn are the names under which the changes of a drifted object count.
func fieldsIn(r apply.DriftedResource) []string {
	if len(r.Fields) == 0 {
		return []string{""}
	}
	names := make([]string, len(r.Fields))
	for i, f := range r.Fields {
		names[i] = f.Field
	}
	return names
}
