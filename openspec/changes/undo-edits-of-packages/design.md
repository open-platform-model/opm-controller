## Context

The undo of a ModuleInstance is built on the types of that kind. A ModulePackage has its own reconcile loop: it resolves the source first, has no drift check, and always restores what is missing.

## Goals / Non-Goals

**Goals:** one implementation of undoing for both kinds.

**Non-Goals:** a report of drift without the setting. Undoing while a package waits for another one that is not Ready.

## Research & Decisions

### One undo, two kinds

**Decision**: the undo asks an interface about its app: object, client, inventory, interval, render key. Each kind answers it in a few lines.
**Rationale**: a second copy would differ from the first one after the next repair.

### Each controller has its own watches

**Decision**: the package controller gets its own set of watches and kept renders.
**Rationale**: a ModuleInstance and a ModulePackage can have the same name in one namespace, and an edit has to wake the right controller.

### The source comes first

An edit of a package is compared only when the source still serves the digest of the kept render. A new artifact is rendered and applied instead, and that puts everything back. The check reads the source from the cache, so an edit costs no download.

### A package that waits

While a package in `spec.dependsOn` is not Ready, this one does nothing, as before. Edits go back when the wait ends.

### No drift check without the setting

`Drifted` on a package exists only with `Report` or `Undo`. A check without it would be a new report for everybody, and nobody asked for it.

## Interfaces

```yaml
kind: ModulePackage
spec:
  interval: 5m
  rollout:
    driftCorrection: Undo   # None (default), Report, Undo
```

Reconcile phases: Source (the digest decides whether the kept render counts), Plan (compare), Apply (the edited object alone). Status: the condition `Drifted` is new on a ModulePackage.

## Risks / Trade-offs

- [Who set the field on a package before, where it did nothing, gets the undo with the upgrade] -> the field is not in a released version, so nobody has it.
