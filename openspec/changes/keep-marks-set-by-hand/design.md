## Context

The API server records for each field who wrote it. The library reads that record and says whether an apply would take off a mark that a user set by hand. When the record does not say who holds the annotation, the mark counts as set by hand.

## Decisions

### The annotation is left out of what is applied
A server-side apply does not touch a field that it does not send and that another manager holds. So the check before the apply hands on a copy of the object without the annotation, and the real apply sends that copy. To send `true` instead was the other way: the controller would become a holder of the mark, and a later `kubectl annotate opmodel.dev/keep-` would look like drift.

### The mark by hand wins over every value of the module
Not only over `false`. A wrong value of the module, such as `False`, would take over the mark: the module would hold it from then on, and the next version with `false` would take it off. A wrong value by hand, such as `ture`, also stays under a `true` of the module. It keeps the object just as well, and the user hears of it from `InvalidMark`. A `false` by hand marks nothing, so the value of the module replaces it.

### The wrong value in the cluster is the one that is named
The value in the cluster decides what happens to the object. Only when that one is allowed does the event name the wrong value of the render, with "in the module" behind it. It does not say that the object is kept until the value is corrected, because there the mark by hand keeps it.

### A replaced Job gets the value of the module
The new Job is another object. So the check hands on the Job as the render has it, also when somebody marked the old one by hand.

### The render itself is not changed
The digest of the render, the inventory and the record of the tasks are built from the render. With a changed render, a mark set by hand would look like a new version.

### An object that cannot be read loses only a `false`
Some applies go on without the live object, for example when the app itself repairs the webhook that fails. The controller cannot know then whether there is a mark. No annotation means the same as `false`, so nothing is lost when it is left out, and a mark that is there stays. Any other value is applied: without it, an object could lose the mark that the module brings.

### The drift check compares with the same copy
Else it would report `Drifted` for as long as the mark stays. It also ignores a `false` that is missing in the cluster, which is the state after an apply without the live object. It reads an object once more, and only when its render has the annotation.

### Limit: a mark set between the check and the write
The check reads the object, and the apply writes it a moment later. A mark that is set in between is overwritten. The next apply does not bring it back. In the same way, a wrong mark that is taken off in between leaves the object without a mark, also when the module writes `true`, until the next apply. `Drifted` shows that on a ModuleInstance. An apply that takes a list entry over looks again, and sends the value of the module then. To close this gap, each write would have to carry the version that was read, and every other change of the object would then fail the apply.

### Limit: a wrong value of the module over an object that cannot be read
When the live object cannot be read and the apply goes on, a wrong value such as `False` is applied and takes a mark set by hand over. The object is still marked, and `InvalidMark` names the value, but a later version with `false` takes the mark off. This needs a read that fails in the middle of a reconcile, in an app that brings a webhook, a CustomResourceDefinition or RBAC objects. To refuse the apply was the other way: an app that repairs its own webhook would stay stuck.

### Limit: a mark set at the moment of a delete
A prune, a delete and a forced recreate read the object and then delete it by its UID. A mark that is set between the two does not hold the object.

### Limit: a mark that the module had set already
When the module marks an object `true` and a user sets the same value with `kubectl annotate`, nothing changes on the object, so the API server does not record the user. Nothing in the cluster tells this apart from a mark of the module alone, and a later version takes it off when it writes `false` or no longer writes the annotation. The page says so, and how to hold the mark: take it off and set it again.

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
