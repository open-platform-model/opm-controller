## Context

The library decides what a mark is, and returns a value that is not allowed. The preflight has the live and the rendered version of every object at hand before an apply. The prune and the deletion cleanup have the live object that the delete verdict judged.

## Decisions

### An event and no condition
The value does not hinder the reconcile, so `Ready` must not move. An event is what the controller uses for every such note. A condition would have to be cleared later, and that needs a read of all objects at rest.

### At an apply, a prune and a delete, not at rest
These are the moments in which the value matters and the objects are read anyway. A check at rest would read every object of every instance again at each interval.

### One event for all objects of one phase
Kubernetes merges events of one object with the same reason, type and action into a series and keeps the first text. One event for each object would show only the first object.

### The value that counts at an apply is the one after it
The dry run of the check returns the object as the apply will leave it, so its annotation is judged. That is right also when the render takes its own wrong value away, which a comparison of the live and the rendered object cannot see. Where the dry run gives no answer and the apply goes on, the rendered value counts, else the live one. So an event can name a wrong value that this apply takes away: nobody knows better before the write. A Job that is left as it is has its live value, and a replaced one only the rendered value. When the value after the apply is allowed or missing and the rendered one is not, because a mark set by hand stays or a Job is left as it is, the event names the rendered one with "in the module" behind it: the module author must still hear of it.

### The apply reports it before the write ends
The event is sent also when the write fails afterwards, because the wrong value is there in any case. An apply that is refused before the first write sends none: it did not touch the object, and the refusal of a forced recreate names the value itself.

### At a prune and a delete only objects that the mark held
A foreign object with a wrong value is left for another reason, and its value is the business of its owner.

### A failed prune reports nothing
`LeftBehind` waits for the run that succeeds, and this event does the same: the retry judges the same objects again.

## Reconcile phases

Apply, Prune and the deletion cleanup. Source, Render and Status: none.

## Interface

```go
// internal/apply
type InvalidMark struct {
	Object ownership.Object
	Value  string // as written in the cluster or in the render
	InModule bool // only the render has it
}
// Plan.InvalidMarks, PruneResult.InvalidMarks []InvalidMark
// ClassifyKeptClaims returns them as its third value

// internal/status
const InvalidMarkReason = "InvalidMark"
type WrongMark struct {
	Object, Value string // Object: <Kind>/<namespace>/<name>
	InModule      bool
}
func InvalidMarkNote(marks []WrongMark) string
```

Text: `The annotation opmodel.dev/keep has a value that is not allowed on 1 object(s): Cluster/shop/shop-db has "ture". Allowed are "true" and "false". Each object is kept until it is corrected.`
