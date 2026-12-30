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
When the render sets the annotation, the apply writes that value, so the rendered one is judged. Else the live one stays and is judged. A render that corrects the value of the cluster gives no event.

### The apply reports it before the write ends
The event is sent also when the write fails afterwards, because the wrong value is there in any case. An apply that is refused before the first write sends none: it did not touch the object, and the refusal of a forced recreate names the value itself.

### At a prune and a delete only objects that the mark held
A foreign object with a wrong value is left for another reason, and its value is the business of its owner.

## Reconcile phases

Apply, Prune and the deletion cleanup. Source, Render and Status: none.

## Interface

```go
// internal/apply
type InvalidMark struct {
	Object ownership.Object
	Value  string // as written in the cluster or in the render
}
// Plan.InvalidMarks, PruneResult.InvalidMarks []InvalidMark
// ClassifyKeptClaims returns them as its third value

// internal/status
const InvalidMarkReason = "InvalidMark"
type WrongMark struct{ Object, Value string } // Object: <Kind>/<namespace>/<name>
func InvalidMarkNote(marks []WrongMark) string
```

Text: `The annotation opmodel.dev/keep has a value that is not allowed on 1 object(s): Cluster/shop/shop-db has "ture". Allowed are "true" and "false". Each object is kept until it is corrected.`
