## Context

Nothing watches the objects an instance applied. A reconcile with unchanged inputs skips its render for 30 minutes and has nothing to compare with. When it renders, drift detection reports objects and writes none (ADR-012, ADR-019).

## Goals / Non-Goals

**Goals:** a changed value of a ModuleInstance with `Undo` goes back within seconds, without a render; nothing changes for every other instance.

**Non-Goals:** additions by hand, objects deleted by hand, a program that sets its value again each time, a report without undoing, a ModulePackage, a setting for the interval of one instance.

## Research & Decisions

### How an edit is noticed

**Context**: "within seconds" rules out the periodic reconcile.
**Explored**: 500 metadata watches for 100 apps cost about 45 MB, and an edit arrives in milliseconds. The metadata is enough: each edit, of a Secret too, changes `managedFields` or the generation.
**Decision**: one metadata informer for each kind and namespace of the objects of an instance with `Undo`, narrowed by the label that carries the identity of the instance. An informer keeps a hash of labels, annotations, generation and the `managedFields` that are not of the status. A changed hash or a deletion marks the object as edited and wakes the instance.
**Rationale**: ADR-019 refused a watch because of memory, rights and the controller's own writes. The memory is small and only for who asks for it. The watch runs as the identity that applies, so the controller gets no right. An own write costs one comparison that finds nothing and ends there.

The objects are compared after the informers have listed once, so no edit falls between the comparison and the watch. This wait is short and bounded: a watch that is refused or slow MUST NOT hold the reconcile.

### What an edited object is compared with

**Context**: a render takes seconds and a render slot.
**Decision**: the rendered objects of the last render that the cluster confirmed stay in memory with the digest of the render input key. They are used while the instance is `Ready`, its generation is observed, no reconcile is requested and the key has the same digest. Else the reconcile renders.
**Rationale**: it is the same test that allows a skipped render, so an undo never writes an older version. In the cluster the render could not be stored, because it can hold secret values. After a restart each instance with `Undo` renders once.

### Where the undo runs

**Decision**: inside the reconcile of the instance, after the gates for owner, suspend and deletion, never in the handler of the watch.
**Rationale**: one reconcile at a time and instance. So no undo is under way when the owner changes or the instance is suspended.

A woken reconcile compares the edited objects only. A periodic one compares all. A reconcile that renders and finds unchanged digests undoes what its drift detection found.

### How one object is written

**Decision**: the guard of the apply, a comparison, then the same preflight and apply as a normal apply, for one object at a time and never with force. Entries that make the API server refuse are taken from every program, not from `kubectl` only.
**Rationale**: what the checks of an apply protect (another owner, a denial of a policy, a lost answer) is protected here without a second copy. One object that cannot be written does not stop the others. Without force nothing is deleted to be made anew.

### How field and program are found

**Decision**: for an object that differs, a dry run returns what an apply would leave. The fields that the controller owns afterwards and whose value is another one than in the live object are the differing ones. The live `managedFields` say who holds them now. A field that nobody holds was removed, and has no program.
**Rationale**: the path comes from the same library that the API server prints its conflicts with, so a name can be copied from one to the other. Values are compared and never kept.

### One event for each object

**Context**: Kubernetes merges events with the same reason on the same object and keeps the first text only.
**Decision**: the event is related to the edited object as it was read, with its resource version.
**Rationale**: each edit makes another version, so no undo is hidden behind an earlier one.

## Interfaces

```yaml
spec:
  rollout:
    driftCorrection: Undo   # None (default) or Undo
```

```go
package apply

// ChangedField is a field that differs from the render.
type ChangedField struct {
	Field   string // as Kubernetes prints it: .spec.replicas
	Manager string // who changed it, empty when Kubernetes records nobody
}

type DriftedResource struct { /* as before */ Fields []ChangedField }

// PreflightInput.From: whose entries may be taken over. Nil means kubectl.

// PutBack applies one drifted object again.
func PutBack(ctx context.Context, rm *fluxssa.ResourceManager, in PreflightInput) error
```

```go
package livewatch // internal/livewatch

// Watcher watches the objects of apps and remembers which were edited.
func New(mapper meta.RESTMapper) *Watcher

func (w *Watcher) OnEdit(wake func(App))
func (w *Watcher) Watch(ctx context.Context, app App, as Identity, objects []*unstructured.Unstructured) error
func (w *Watcher) Edited(app App) map[Object]struct{} // and forgets them
func (w *Watcher) Remind(app App, objects ...Object)  // counts them as edited again
func (w *Watcher) Arm(app App)                        // from now on an edit wakes the app
func (w *Watcher) Quiet(app App)                      // an edit is only remembered
func (w *Watcher) Forget(app App)
```

Event: Normal `DriftUndone`, action `Undo`, note `Deployment shop/shop: put back .spec.replicas changed by kubectl`.
Condition: `1 resource(s) drifted from desired state: Deployment shop/shop (.spec.replicas changed by kubectl)`.

Reconcile phases: Plan (the comparison) and Apply (one object). Source, Render, Prune: none. Status: `Drifted` and `Healthy` only.

## Risks / Trade-offs

- [Another program sets its value again each time] -> each undo answers each edit, as fast as the program writes. The next change bounds it, and neither is released alone.
- [A mutating webhook or policy gets a new rule] -> the next comparison differs, and the undo lets the rule take effect, which can restart pods once.
- [A watch is refused or breaks] -> the informer tries again by itself, and the periodic reconcile compares every object.
- [The render of an app stays in memory] -> only with `Undo`, and it is dropped when the instance is suspended, deleted or handed over.
