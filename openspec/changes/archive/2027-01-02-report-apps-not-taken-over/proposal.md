## Why

An app moves from the CLI to the controller with `spec.owner`. When the cluster does not let the controller change the app, the controller finds nothing to do and says `Ready=True`, `ReconciliationSucceeded`. All objects still belong to the CLI, and the next version fails. Somebody who waits for `Ready` after the move is told that it went well.

## What Changes

- `Ready` of such a ModuleInstance is `False` with the new reason `NotTakenOver`. The message names the object and what the cluster refused: the account and the right, or the policy.
- It is there with the first look after the change of owner. The controller tries again by itself, and the report goes away when the cluster lets it take the app over.
- A failure that passes by itself changes nothing. An app that the controller already runs keeps its report when its account loses a right. A ModulePackage has no owner and never has the reason.

SemVer: MINOR. One new reason. An app that was given to the controller in the past and never taken over turns from `Ready=True` to `Ready=False` after the upgrade.

## User stories

- As an operator, I want to hear at once that the controller cannot run the app that I gave it.

## Enhancement

None.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `module-instance-ownership`: the report for an app that was not taken over.
- `drift-detection`: a refused check of such an app ends `Ready`.

## Impact

`internal/apply` (the guard says which objects name the CLI or the controller), `internal/reconcile` (the instance loop), `internal/status` (the reason), the page of the conditions and `docs/RENDERING.md`.
