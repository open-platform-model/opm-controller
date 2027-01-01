## MODIFIED Requirements

### Requirement: Healthy reports whether the inventory rolled out
The controller SHALL write a `Healthy` condition on a ModuleInstance and on a ModulePackage. It reports whether the objects in `status.inventory` have rolled out, as judged by the library's `opm/k8s/health`. When more than one applies, `JobFailed` wins over `ProgressDeadlineExceeded`, which wins over `NotRolledOut`, which wins over `HealthUnknown`. `RolledOut` holds only when none of the others applies.

#### Scenario: More than one reason applies
- **GIVEN** an instance with a Deployment for which `health.ProgressDeadlineExceeded` holds and another object that is not healthy
- **WHEN** `Healthy` is judged
- **THEN** `Healthy` is `False` with reason `ProgressDeadlineExceeded`, because `ProgressDeadlineExceeded` wins over `NotRolledOut`

#### Scenario: A failed Job and a stuck Deployment
- **GIVEN** an instance with a Job that ended in failure and a Deployment past its progress deadline
- **WHEN** `Healthy` is judged
- **THEN** `Healthy` is `False` with reason `JobFailed`, and the message names the Job before the Deployment

### Requirement: Healthy is RolledOut or ProgressDeadlineExceeded
The `Healthy` condition SHALL be one of:
- `True` with reason `RolledOut`: every inventory object was read and `health.IsHealthy` holds for its `health.Evaluate` status;
- `False` with reason `JobFailed`: at least one object is a Job for which `health.Failed` holds;
- `False` with reason `ProgressDeadlineExceeded`: no Job has failed, and at least one object is a Deployment for which `health.ProgressDeadlineExceeded` holds.
(Requirement: Healthy is NotRolledOut or HealthUnknown)

#### Scenario: Every object healthy

- **WHEN** an instance's inventory holds a ConfigMap and a Deployment whose observed generation, updated, available and total replicas match its spec
- **THEN** `Healthy` is `True` with reason `RolledOut` and a message beginning "2/2 objects ready"

#### Scenario: A Job that ended in failure
- **WHEN** a Job of the inventory has the condition `Failed=True`
- **THEN** `Healthy` is `False` with reason `JobFailed`, and the message names the Job

#### Scenario: A Job that tries again
- **WHEN** a pod of a Job failed and the Job starts another one
- **THEN** `Healthy` is `False` with reason `NotRolledOut`

### Requirement: Healthy is NotRolledOut or HealthUnknown
The `Healthy` condition SHALL be one of:
- `False` with reason `NotRolledOut`: no Job has failed, no Deployment is stalled, and at least one object is not healthy or does not exist;
- `Unknown` with reason `HealthUnknown`: no object is known to be unhealthy, and an object could not be read, the reader could not be built, or the inventory is empty.
(Requirement: Healthy is RolledOut or ProgressDeadlineExceeded)

#### Scenario: An empty inventory

- **WHEN** the inventory holds no objects
- **THEN** `Healthy` is `Unknown` with reason `HealthUnknown`

### Requirement: The Healthy message begins with the ready count and names the objects that are not healthy
As in requirement "Healthy reports whether the inventory rolled out": The message SHALL begin with the ready count and the total `health.Aggregate` returns. For `JobFailed`, `ProgressDeadlineExceeded` and `NotRolledOut` it SHALL name up to five objects that are not healthy, each with its kind, namespace, name and status (`Missing` for an object that does not exist), followed by how many more there are.

#### Scenario: A rollout in progress

- **WHEN** the Deployment's controller has not yet observed its current generation
- **THEN** `Healthy` is `False` with reason `NotRolledOut`, and the message names `Deployment <namespace>/<name> (NotReady)`
- **AND** `Ready` is `True` with reason `ReconciliationSucceeded`

#### Scenario: A missing object

- **WHEN** an inventory object does not exist on the cluster
- **THEN** `Healthy` is `False` with reason `NotRolledOut`, and the message names the object with status `Missing`

### Requirement: The Healthy message orders the named objects and is deterministic
As in requirement "The Healthy message begins with the ready count and names the objects that are not healthy": For `JobFailed` and `ProgressDeadlineExceeded` the failed Jobs come first, then the stalled Deployments, each in inventory order, then the other objects that are not healthy, in inventory order; for `NotRolledOut` every named object is in inventory order. Two judgements of the same cluster state SHALL produce the same message.

#### Scenario: A stalled Deployment

- **WHEN** the Deployment has observed its generation and reports `Progressing` with reason `ProgressDeadlineExceeded`, and another object is not ready
- **THEN** `Healthy` is `False` with reason `ProgressDeadlineExceeded`, and the message names the stalled Deployment first, whatever its place in the inventory

### Requirement: Ready keeps its meaning beside Healthy
`Ready` SHALL keep its meaning: the render was applied. No reason, status or timing of `Ready` depends on `Healthy`. An entry of `spec.dependsOn` SHALL wait on `Ready` unless it says `waitFor: Healthy`, and a TransformerRegistration SHALL keep activating on its provider's `Ready`.

#### Scenario: Ready and its readers are unchanged

- **WHEN** a ModulePackage is `Ready=True` and `Healthy=False`
- **THEN** a ModulePackage whose `spec.dependsOn` names it without `waitFor` proceeds
- **AND** a TransformerRegistration provided by a `Ready=True`, `Healthy=False` ModuleInstance activates as before

### Requirement: A reconcile requeues after half the time since the last apply
From 10 minutes after the last apply, undo and request on (`The first 10 minutes are followed closely`), when `Healthy` is `False` with reason `NotRolledOut`, or `Unknown` because a read failed or the reader could not be built, the reconcile SHALL requeue after half the time since `status.lastAppliedAt`, at least 5 seconds and at most 2 minutes (5 seconds when `lastAppliedAt` is unset or in the future). A health requeue SHALL NOT set `status.nextRetryAt` and SHALL NOT count as a failure.

#### Scenario: A fresh rollout is checked quickly

- **WHEN** an instance was applied 4 seconds ago and is `NotRolledOut`
- **THEN** the reconcile requeues after 5 seconds and `status.nextRetryAt` is unset

#### Scenario: A long rollout settles at the ceiling

- **WHEN** an instance applied 10 minutes ago is still `NotRolledOut`
- **THEN** the reconcile requeues after 2 minutes

### Requirement: A stalled rollout requeues at the stalled recheck interval
When `Healthy` is `False` with reason `JobFailed` or `ProgressDeadlineExceeded`, the reconcile SHALL requeue after the stalled recheck interval (30 minutes), or on the reconcile interval when that is sooner, once 10 minutes have passed since the last apply, undo and request.

#### Scenario: A stalled rollout stops the fast requeue

- **WHEN** `Healthy` is `False` with reason `ProgressDeadlineExceeded` 11 minutes after the last apply
- **THEN** the reconcile requeues after 30 minutes, or after the reconcile interval when that is shorter

## ADDED Requirements

### Requirement: The first 10 minutes are followed closely
In the 10 minutes after an apply, after an undo of an edit and after a reconcile that acted on `opmodel.dev/reconcile-requested-at`, `Healthy` of a ModuleInstance and a ModulePackage SHALL be at most 15 seconds late, also when it is `False` with `JobFailed` or `ProgressDeadlineExceeded`. Following it SHALL NOT render, unless `--drift-render-interval` is `0`.

#### Scenario: Healthy after 4 minutes
- **WHEN** a Deployment turns available 4 minutes after the apply
- **THEN** `Healthy` is `True` at most 15 seconds later

#### Scenario: A request on a stuck app
- **GIVEN** an app that is `ProgressDeadlineExceeded` for an hour
- **WHEN** a reconcile is requested, and the rollout ends 2 minutes later
- **THEN** `Healthy` is `True` at most 15 seconds after that

#### Scenario: After an undo
- **WHEN** an undo scales a Deployment back an hour after the last apply, and its pods are ready after 1 minute
- **THEN** `Healthy` is `True` at most 15 seconds after that
