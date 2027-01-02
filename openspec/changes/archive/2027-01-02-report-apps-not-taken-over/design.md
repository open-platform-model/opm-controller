## Context

The CLI and the controller record the same digests for the same render. After a move the digests are unchanged, and only the managed-by label of the objects says who applied them. The controller then applies the whole render once. Before that it compares the objects with a dry-run, which tells it which Jobs have expired. When the dry-run fails it applies nothing and the reconcile ends as a `NoOp` with `Ready=True`.

## Goals / Non-Goals

**Goals:** `Ready=True` after a move means that the controller runs the app.

**Non-Goals:** taking an app over in part. A check of rights before the move: the CLI does that. Any change for an app that the controller already runs.

## Research & Decisions

### How the controller knows that an app was not taken over

**Decision**: an object of the inventory carries the managed-by label of the CLI, and none carries the one of the controller. Jobs count for neither.
**Rationale**: it is read from the cluster, so it survives a restart and finds the apps that were given over long ago. A label of the CLI alone is not enough: a webhook can write it back on one object of an app that the controller runs. The old label value `open-platform-model` does not count, because earlier controllers wrote it too. A finished Job that cannot be changed keeps the label of the CLI for good.
**Limit**: an app that consists of Jobs only is not reported.

### What counts as a refusal for good

**Decision**: the answers 400, 403, 405, 413 and 422 of the API server to the dry-run. That holds a missing right, a policy and an object that is not valid. A timeout, a server error, a webhook that does not answer, a conflict, too many requests and an object that is not found do not count, and `Ready` stays as it was before this change.
**Rationale**: a person has to do something about the first, and the next try settles the second. So that it does soon, such a reconcile records no render inputs, and the next one renders again. An app that already reports `NotTakenOver` keeps that report after such a failure, because nothing was taken over.

### At once, and not stalled

**Decision**: the first refusal sets `Ready=False`, without the 30 seconds that a refused read of a running app waits for. It is not `Stalled`, and the controller tries again on the usual backoff, at most every 5 minutes.
**Rationale**: a `Ready=True` in between would end a wait. No event tells the controller of a new right.

### With `Report` or `Undo`

**Decision**: an app that is not taken over is compared as a whole, as without the setting. Nothing of it is undone until it is taken over.
**Rationale**: taking it over applies the whole render, which puts back every edit. Comparing object by object lets objects wait in turn, and the check would then look as if it had gone well.

### The message

**Decision**: the message holds the answer of the API server for a right and a policy. For an object that is not valid it holds the reason and the names of the fields only, because that answer can quote a value.

## Interfaces

`Ready=False`, reason `NotTakenOver`, on a ModuleInstance. One Warning event with the same reason when it begins. `status.failureCounters` counts the check and the reconcile, and `status.nextRetryAt` is set. `Drifted` is as it is for every failed check.

## Risks / Trade-offs

Apps that were given over long ago without the rights turn `Ready=False` after the upgrade. That is the truth, and it belongs in the upgrade notes.
