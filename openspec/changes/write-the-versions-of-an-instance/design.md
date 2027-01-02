# Design

## Context

The library has the rules of the list: what makes a new entry, what is dropped, when one counts as healthy. The status of a ModuleInstance is written by a merge patch at the end of a reconcile.

## Goals / Non-Goals

**Goals:** the list says what ran, with its values as they were, also after a restart, a failed write or a move.

**Non-Goals:** a controller that goes back by itself, or that refuses a version which somebody went back from.

## Research & Decisions

### Which version is noted

**Decision**: the one in `spec`, and only when the digests of the last apply that succeeded are those of `spec`. Then it is what runs. The same function is called at the end of every reconcile, also one that failed or that skipped the render. **Rationale**: one rule covers the first look after an update of the controller, a move, and a list whose write failed the last time. A version that was not applied as a whole is not noted. A list that is turned off goes at the next reconcile, whatever its outcome.

### How the list is written

**Options considered**:
1. With the rest of the status. That is a merge patch, and such a patch drops every `null` in the values. The entry would then never equal the values of `spec`, and each reconcile would add another one.
2. A JSON patch of its own.

**Decision**: 2, right before the rest of the status. It names the resource version that it read. On a conflict the record is read again, and the list is worked out again from that. **Rationale**: two writers cannot overwrite each other, and a version is never reported as applied before the list has it. A reconcile that changes nothing in the list sends no request.

When the write fails, the reconcile goes on as if there were no list, and the next one tries again. A definition without the field drops the list without an error, and nothing else changes.

### How a way back is recognised

**Decision**: from the annotation, which the command writes in the same request as `spec`. It counts only when a new entry is added and the entry that it names is the same version. **Rationale**: not guessed from equal values, because somebody who changes a port there and back by hand did not go back. An annotation that is left over does not mark another version.

### No value outside the list

An error about the list is logged with its reason only. The API server can quote a value in its message.

## Interfaces

```go
// api/v1alpha1
const AnnotationRestoredFrom = "opmodel.dev/restored-from"
```
