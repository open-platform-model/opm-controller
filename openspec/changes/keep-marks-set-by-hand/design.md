## Context

The API server records for each field who wrote it. The library reads that record and says whether an apply would take off a mark that a user set by hand. When the record does not say who holds the annotation, the mark counts as set by hand.

## Decisions

### The annotation is left out of what is applied
A server-side apply does not touch a field that it does not send and that another manager holds. So the check before the apply hands on a copy of the object without the annotation, and the real apply sends that copy. To send `true` instead was the other way: the controller would become a holder of the mark, and a later `kubectl annotate opmodel.dev/keep-` would look like drift.

### The render itself is not changed
The digest of the render, the inventory and the record of the tasks are built from the render. With a changed render, a mark set by hand would look like a new version.

### An object that cannot be read loses the `false` too
Some applies go on without the live object, for example when the app itself repairs the webhook that fails. The controller cannot know then whether there is a mark. No annotation means the same as `false`, so nothing is lost when it is left out, and a mark that is there stays.

### The drift check compares with the same copy
Else it would report `Drifted` for as long as the mark stays. It also ignores a `false` that is missing in the cluster, which is the state after an apply without the live object. It reads an object once more, and only when its render says `false`.

### Limit: a mark set between the check and the write
The check reads the object, and the apply writes it a moment later. A mark that is set in between is overwritten. The next apply does not bring it back. To close this gap, each write would have to carry the version that was read, and every other change of the object would then fail the apply.

### Limit: a mark that the module had set already
When the module marks an object `true` and a user sets the same value with `kubectl annotate`, nothing changes on the object, so the API server does not record the user. Nothing in the cluster tells this apart from a mark of the module alone, and a later version takes it off when it writes `false` or no longer writes the annotation. The page says so, and how to hold the mark: take it off and set it again.

### Limit: a wrong value of the module
A module that writes a value that is not allowed, such as `ture`, marks the object too, so the apply writes it over a `true` that a user set. The module holds the mark from then on. `InvalidMark` names the value at that apply.

## Reconcile phases

Plan (drift check) and Apply. Source, Render, Prune and Status: none.

## Interface

```go
// internal/apply
func withoutLostMark(live, rendered *unstructured.Unstructured, unread bool) *unstructured.Unstructured

// AsApplied returns resource as an apply would send it now, for the drift check and the record of finished tasks.
func AsApplied(ctx context.Context, c client.Reader, resource *unstructured.Unstructured) (*unstructured.Unstructured, error)
```

`DetectDrift` and `Preflight` keep their signatures. `Plan.Apply` holds the copies.
