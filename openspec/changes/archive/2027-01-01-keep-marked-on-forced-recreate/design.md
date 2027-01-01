## Context

The preflight sends every object as a dry run before the first write. It lets an object through whose update is refused, when a forced recreate would answer that refusal. The staged apply of Flux then deletes the live object through the client of the resource manager, which refuses some deletes already: claims, and objects the apply takes in.

## Decisions

### The preflight refuses at the place where it would let the recreate through
There the live and the rendered object and the refusal are at hand, so nothing more is read, and all refused objects are named in one message. A check of its own later in the apply would send the dry run again and name only the first object.

### The client refuses too
The preflight gives no verdict on some objects, for example with a missing right in an app that brings RBAC objects, or with a webhook of the app that does not answer. And a user can set the mark in between. The delete is the last place where the mark can be seen. Objects that were applied before can be written then, as with a claim today.

### The marks of the rendered objects travel with the call
The client is handed only the live object. The apply knows the rendered ones, so it hands their marks on in the context, as it does for the objects it takes in.

### The reason stays `ApplyFailed`
An own reason like `ClaimConflict` was the other way. It would be one more public word for a rare case, and the message says what holds the version back.

### A value that is not allowed counts as a mark
The library says so for every place: an object that stayed by mistake is quickly deleted, and a deleted one does not come back. The message names the value, so that a user finds the typing error.

### A Job is not touched by this
A Job that the API server refuses to update has a rule of its own: a changed task runs anew when the old one is finished. The mark does not stop that.

## Reconcile phases

Apply only. Source, Render, Prune and Status: none.

## Interface

```go
// internal/apply
type MarkedKeptError struct{ Object ownership.Object } // from the client, when a delete was refused for the mark
```

Message of a refused object: `<Kind> <namespace>/<name>: it is marked with opmodel.dev/keep, so it is not deleted and created again: <answer of the API server>`
