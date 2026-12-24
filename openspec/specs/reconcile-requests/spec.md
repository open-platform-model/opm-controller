# reconcile-requests Specification

## Purpose

Define how a user asks the controller to reconcile an object now, without waiting for a retry or the next interval.

## Requirements

### Requirement: An annotation starts a reconcile
A new, non-empty value of the annotation `opmodel.dev/reconcile-requested-at` on a ModuleInstance, ModulePackage, Platform or TransformerRegistration SHALL start a reconcile at once, also while a retry is pending.

#### Scenario: A retry is requested
- **WHEN** the annotation is set on an instance that waits for a retry
- **THEN** it is reconciled without waiting

### Requirement: A requested reconcile renders
A ModuleInstance or ModulePackage whose annotation value differs from `status.lastHandledReconcileAt` SHALL NOT skip its render, and the reconcile that acts on it SHALL record the value there.

#### Scenario: A request on a settled instance
- **WHEN** the annotation is set on an instance whose inputs are unchanged
- **THEN** it renders once, records the value, and the next reconcile may skip again
