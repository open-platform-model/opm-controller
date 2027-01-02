# Proposal

## Why

`status.revisions` has a place for the versions of an instance, and only the CLI fills it. An instance that the controller looks after has no earlier version to go back to.

## What Changes

- The controller keeps the list for the instances that it looks after: an entry for each version that it applied, and the time when it first saw it healthy.
- It reads the annotation `opmodel.dev/restored-from`, which a command writes together with an earlier version. The new entry then says from which one it came.
- `spec.revisionHistoryLimit` holds for these instances too.

What it applies, when, and every condition, event and reason stay as they are.

SemVer: MINOR. An instance that nobody takes back runs as before. Its record gets larger by the values of up to ten versions.

## User stories

- As an operator, I want the controller to remember the versions of an instance, so that I can bring one back with its values.
- As an operator, I want the list to go on when an instance moves between the CLI and the controller.

## Enhancement

None.

## Capabilities

### Modified Capabilities

- `instance-revisions`: who writes the list of an instance of the controller, and when.

## Impact

`internal/reconcile`, and one annotation in `api/v1alpha1`. The rules of the list come from `opm/k8s/revisions` of the library. No new right: the controller patches the status of a ModuleInstance already.
