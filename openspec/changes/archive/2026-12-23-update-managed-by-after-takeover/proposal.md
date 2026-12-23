# Proposal

## Why

When a ModuleInstance moves from the cli to the controller, its objects keep the label `app.kubernetes.io/managed-by: opm-cli` (issue 396). The render digest leaves the value of this label out, so the controller sees no change and applies nothing. Drift detection does compare the label, so the instance also reports `Drifted=True` until its next real change.

## What Changes

- A reconcile with unchanged digests applies the whole render when an object of the inventory still carries the managed-by value of the cli or the old shared value. The label is then right, and the next reconcile is a no-op again.
- Any other value of the label, a removed label, and the label of an object that carries another instance's UUID stay drift that is reported and not corrected.

This is a PATCH. It affects the ModuleInstance reconciler only and changes no API type. A ModulePackage has no owner that can move, so it does not change.
