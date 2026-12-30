## Context

`lifecycle.Advance` asks the library's delete verdict before each delete, so a marked object is skipped with the reason `marked-keep` as soon as the library is taken in. What is left is what the controller does with that reason.

## Decisions

### The library alone decides what a mark is
The controller compares no annotation text. It asks `ownership.CanDelete`, and `DeleteVerdict.Owned()` where it only wants to know whose an object is. A second rule here could differ from the one of the CLI, and a difference deletes data.

### A claim is reported by the verdict that says "own", not only by one that says "delete"
The report on kept claims asks with each identity of the instance and returned the first verdict that lets the delete proceed, else the first of all. A marked claim with the earlier identity gets `owner-mismatch` from the first identity and `marked-keep` from the second, so it was named as another instance's. The question is now `Owned()`.

### The mark counts like a kind that is never deleted for the event
Both stay by a rule that somebody chose, so neither is a warning. An object left for a reason of ownership still makes the event a `Warning` and is named first. An event of its own for marked objects was the other way; it would tell the same thing with a second word.

### Nothing is stored
The mark stands on the object. A marked object that left the render leaves the inventory like every object that is left in place, so OPM does not delete it later, also not when the mark is taken off.

## Reconcile phases

Source and Render: none. Apply: none, because a server-side apply touches only the fields that the render holds. Prune and the deletion cleanup: the reason of the skip. Status: the event type.

## Interface

```go
// internal/apply
func judgeDelete(obj ownership.Object, live *unstructured.Unstructured, identities []string) ownership.DeleteVerdict // first verdict that is Owned()

// internal/status, same signatures
func LeftBehindEventType(left []LeftObject) string
func LeftBehindNote(left []LeftObject) string
```

## Risks

- A controller older than this release does not know the mark and deletes the object without a word. The page says so.
- What Kubernetes deletes by itself is not stopped: dependents of a deleted owner, and the content of a deleted namespace.
