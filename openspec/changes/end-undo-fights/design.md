## Context

An edit wakes the instance, the edited object is compared with the kept render and put back. Nothing remembers that the same was done a moment ago. An object whose undo fails is tried again every 10 seconds.

Measured with 300 apps in envtest: without pauses a fight costs 3.5 cores of the API server, with doubled pauses 0.6. In a cluster with pods each round costs 1.8 core seconds for each app.

## Goals / Non-Goals

**Goals:** growing pauses, an end, one clear report, and nothing of it slows down the other objects or a first edit.

**Non-Goals:** leaving a field to another program (`opmodel.dev/unmanaged-fields` comes later), a ModulePackage.

## Research & Decisions

### What is counted

**Decision**: for each object, how often each of its fields was put back. The pause and the end follow the highest count of the fields that differ now. A field that was not put back before has count zero, so its undo comes at once.
**Rationale**: a count for the object alone would make a person who edits five different fields in a row wait 80 seconds for the last one.
**Consequence**: an undo writes the whole object, so every field that differs then is counted.

A deletion counts as a field of its own. An object that was given in for is not written any more, also when another field of it is edited.

### When a pause begins and ends

**Decision**: the pause counts from the last undo: 10 seconds after the first, doubled after each further one, at most `--drift-max-pause`.

The first comparison after an undo that finds the object different again ends the time in which the value held. When that was an hour or longer, the counts are forgotten. Until the pause is over, further edits of the object are remembered and wake nobody, so a program that writes each second costs one comparison for each pause. Another field that is edited during the pause goes back with the end of it.

### Objects that cannot be compared or written

**Decision**: each failure in a row counts as a try, with the same pauses and the same end.
**Rationale**: a refusal that stays is a fight with a policy or a missing right. Whoever repairs that asks for a reconcile, or waits for the next try.

### A new beginning

The counts belong to the process and the instance. They go with an apply of the whole render, with a reconcile request, and when the setting, a suspend or the owner ends the undoing. They stay when only `--drift-render-interval` asked for a render.

### What is reported

During a pause `Drifted` is `True` with `DriftDetected`, and the object carries the number of undos and the time of the next one. When at least one object was given in for, the reason is `DriftUndoGivenUp`. `Ready` is never moved.

## Interfaces

Flags: `--drift-max-tries` (whole number, 1 or more, default 20), `--drift-max-pause` (duration above zero, default `1h`).

```go
package reconcile

// UndoLimits says when undoing the same again ends. Zero values mean the defaults.
type UndoLimits struct {
	MaxTries int           // 20
	MaxPause time.Duration // 1h
	HeldFor  time.Duration // 1h: after this time without a change the count begins anew
}

func NewUndo(watcher *livewatch.Watcher, limits UndoLimits) *Undo
```

`controller.ModuleInstanceReconciler` gets a field `DriftLimits reconcile.UndoLimits`.

Condition during a pause: `1 resource(s) drifted from desired state: Deployment shop/shop (.spec.replicas changed by hpa, put back 3 times, next at 14:05:10 UTC)`.

Condition at the end: reason `DriftUndoGivenUp`, `gave up putting 1 object(s) back: Deployment shop/shop (.spec.replicas changed by hpa, put back 20 times)`. Other objects that differ follow after a semicolon.

Event at the end: Warning `DriftUndoGivenUp`, `Deployment shop/shop: gave up after 20 tries, .spec.replicas changed by hpa`. An object that was deleted: `Service shop/shop (deleted, put back 3 times, next at ...)`.

Reconcile phases: Plan (what is due) and Apply (one object). Source, Render, Prune: none. Status: no new field, one new reason of `Drifted`.

## Risks / Trade-offs

- [A hand edit of the same field within a minute waits] -> at most the pause, and the condition names the time.
- [A program sets a field with another name each time] -> each name begins at zero. Only ports are named by their value, and a program that changes the port each time is not known.
- [A restart of the controller forgets the counts] -> the fight begins anew with its first short pauses.
- [A value that is right by itself after the controller gave in] -> the periodic comparison finds that, and `Drifted` goes.
