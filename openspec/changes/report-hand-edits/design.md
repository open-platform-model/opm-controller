## Context

With `Undo` the controller watches the objects of an instance, keeps its last render in memory, compares an edited object with it and puts it back. `Drifted` exists only while something differs.

## Goals / Non-Goals

**Goals:** the same comparison without a write, one condition that always answers, a cycle for each app.

**Non-Goals:** a ModulePackage.

## Research & Decisions

### Report is Undo without the write

**Decision**: both share the watches, the kept render and the comparison. Only what happens with a difference is another thing.
**Rationale**: what is reported is then exactly what `Undo` would put back.

The objects that differ are remembered in the process, because a later edit compares only one object and `Drifted` has to go on naming the others. A new edit of an object that was compared less than 10 seconds ago waits for the rest of them, so a program that writes all the time costs one comparison in 10 seconds. `Report` never gives in and emits no event.

### A deleted object with Report

**Decision**: `Drifted` names it as deleted. It is created again when the controller renders the next time, as with `None`.
**Rationale**: that the controller creates a missing object again is no undoing and holds with every setting. Leaving it away only with `Report` would take something from an app that it has without a setting. A finished Job is not created again and not named, as with `Undo`.

### The condition is always there

With `Report` or `Undo`, `Drifted` is `False` with `InSync` when the last comparison found nothing. Without them it is absent, as before. `Ready` is never moved.

### A missing right

The watch itself says so: the API server refuses its list or its watch. The condition names both rights, the resource and the namespace. A watch that was open when the right was taken goes on until the API server ends it, which takes up to 10 minutes, and until then edits are still found at once: the condition changes when that is no longer true. A refused watch is tried again by itself, and the instance is woken when it is open.

When something differs as well, the reason is `DriftDetected`, and the missing right stands at the end of the message.

### The interval of one app

`spec.interval` takes the place of `--instance-reconcile-interval` for this instance, also when the flag is `0`. The random addition of at most 10 percent stays. When health asks for a sooner look, that one counts, and when it asks for a later one (a stuck rollout, 30 minutes) the interval counts.

## Interfaces

```yaml
spec:
  interval: 5m
  rollout:
    driftCorrection: Report   # None (default), Report, Undo
```

Conditions: `Drifted` `False` `InSync`, `Drifted` `False` `WatchForbidden`. Message of the latter: `edits are found every 10m0s only: ServiceAccount "shop" needs the rights list and watch on deployments.apps in namespace shop`.

Reconcile phases: Plan (what differs). Source, Render, Apply, Prune: none. Status: two new reasons, no new field.

## Risks / Trade-offs

- [A right that is taken shows after up to 10 minutes] -> nothing is wrong until then, because the watch still works.
- [One more write of the status for each app that turns this on] -> `InSync` does not change while nothing changes.
