## Context

`undo-hand-edits` puts a changed value back. A server-side apply changes what it sends and removes what its own manager held before. An addition is held by the program that made it, so the comparison does not see it and the apply does not remove it.

## Goals / Non-Goals

**Goals:** the additions of `kubectl` go, the exceptions stay, and no edit ends the look at the other objects.

**Non-Goals:** additions of other programs, a report without undoing, a list of trusted programs, a ModulePackage.

## Research & Decisions

### What counts as an addition

**Decision**: from the managed fields of the live object: what an entry of `kubectl` or `kubectl-*` holds, without what the controller holds and without what any other program holds. A list entry in which another program holds a field stays as a whole.
**Rationale**: a program such as a service mesh adds fields on purpose, and removing them starts a fight. `kubectl` is a person. The managed fields are the only record of who wrote.
**Exceptions**: the mark of a restart, annotations beginning with `opmodel.dev/`, `spec.replicas` where the render has none, a PersistentVolumeClaim as a whole, because Kubernetes refuses most changes there, and finalizers and owner references, because they say how an object is deleted and are no value of the module.

### How an addition goes away

**Options considered**: (1) a JSON patch that removes the fields; (2) move the ownership to the controller and apply; (3) the cleanup option of the Flux library.
**Decision**: (2), with a merge patch of `metadata.managedFields` that holds only for the object that was read, like the takeover for a refused port.
**Rationale**: (1) needs positions in lists and can leave broken entries. (3) takes the mark of a restart too, so that the pods start again.

Order for one object: a dry run of the render, the takeover, a dry run again, the apply. A denial in the first one stops everything with nothing taken. When the controller stops after the takeover, the addition belongs to the controller and the render does not have it: the next comparison finds that and the apply removes it. After a lost answer the object is read again to see whether the takeover was stored, and an error afterwards names what was taken.

### A claim that was made larger

**Decision**: the live request replaces the rendered one before the comparison and before the undo, when it is larger.
**Rationale**: the API server refuses a smaller request, so today one grown claim ends the comparison of the whole app.

### A deleted object

**Decision**: the watch wakes the instance, and the missing object sends the reconcile to the render, which restores it as before.
**Rationale**: the restore records inventory, history and failures. A second way would have to do the same.

Nothing records that a Job completed. But `Healthy` was `True` only if every Job of the instance had completed. So the condition from before the deletion tells it.

## Interfaces

```go
package apply

type ChangedField struct { /* as before */ Added bool } // the render does not set it

// DetectEdits is DetectDrift that also finds what kubectl added.
func DetectEdits(ctx context.Context, rm *fluxssa.ResourceManager, resources []*unstructured.Unstructured) (*DriftResult, error)

// DetectDrift and DetectEdits return with an error also the result for the
// objects that could be compared.

// PutBack also removes the additions.
```

Event: `Deployment shop/shop: put back .spec.replicas changed by kubectl, .metadata.labels.mine added by kubectl-label`.

Reconcile phases: Plan (the comparison) and Apply (one object). Source, Render, Prune: none. Status: `status.inventory` loses a finished Job that was deleted, as it loses an expired one.

## Risks / Trade-offs

- [Something added with `kubectl` keeps the app alive] -> it goes within seconds. `Undo` is off by default, and the event names what went.
- [A volume was moved to another claim by hand] -> in a Deployment it goes back, and the pods restart with the claim of the module. A StatefulSet stays, because the check of its disks (`CheckDisks`) also holds for an undo; `Drifted` names it with the reason.
- [A webhook adds fields during a request of `kubectl`] -> Kubernetes records them for `kubectl`, and they go too. The webhook adds them again with the apply, then for the controller.
- [A Job deleted on purpose to run it again] -> it does not come back while the instance was `Healthy`. A new version of the Job runs.
