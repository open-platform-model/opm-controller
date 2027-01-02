# instance-health Specification

## Purpose
Report, in a `Healthy` condition separate from `Ready`, whether the objects a ModuleInstance or ModulePackage applied have rolled out, judged by the library's `opm/k8s/health` from uncached reads taken after the apply, and requeue until they have.

## Requirements

### Requirement: Health is judged only after a successful outcome
The reconciler SHALL judge `Healthy` on every reconcile that leaves the object `Ready=True` with reason `ReconciliationSucceeded` (after an apply and prune, on a `NoOp`, on a skipped render), from the entries committed to `status.inventory`. Another reconcile SHALL leave `Healthy` as it was, except a `NoOp` that finds the ServiceAccount missing, which reports it `Unknown`.

#### Scenario: A failed render keeps the last judgement

- **WHEN** an instance with `Healthy=True` fails its next render
- **THEN** `Healthy` is unchanged

#### Scenario: A NoOp re-judges

- **WHEN** a reconcile renders, finds nothing to apply, and a Deployment in the inventory has since lost an available replica
- **THEN** `Healthy` is `False` with reason `NotRolledOut`

### Requirement: Both kinds print the Healthy status

ModuleInstance and ModulePackage SHALL each carry a printer column `Healthy` showing the `Healthy` condition's status, placed right after `Ready` at the default priority.

#### Scenario: kubectl get shows Healthy

- **WHEN** a user runs `kubectl get moduleinstances`
- **THEN** the output has a `HEALTHY` column showing `True`, `False`, `Unknown` or nothing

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

### Requirement: The Healthy message names the error of an unreadable object
As in requirement "The Healthy message begins with the ready count and names the objects that are not healthy": For a read failure it SHALL name the error of the first unreadable object in inventory order. A read refused because the object's kind is no longer served (the API server has no mapping for it) counts as a missing object, not an unreadable one, because such an object cannot exist.

#### Scenario: A kind that is no longer served

- **WHEN** an inventory object's kind has no mapping on the API server, because its CustomResourceDefinition was deleted
- **THEN** the object counts as `Missing`, and `Healthy` is `False` with reason `NotRolledOut`

#### Scenario: An unreadable object

- **WHEN** every readable object is healthy and one object's read fails with an error other than not found
- **THEN** `Healthy` is `Unknown` with reason `HealthUnknown`, and the message names the error

### Requirement: Ready keeps its meaning beside Healthy
`Ready` SHALL keep its meaning: the render was applied. No reason, status or timing of `Ready` depends on `Healthy`. An entry of `spec.dependsOn` SHALL wait on `Ready` unless it says `waitFor: Healthy`, and a TransformerRegistration SHALL keep activating on its provider's `Ready`.

#### Scenario: Ready and its readers are unchanged

- **WHEN** a ModulePackage is `Ready=True` and `Healthy=False`
- **THEN** a ModulePackage whose `spec.dependsOn` names it without `waitFor` proceeds
- **AND** a TransformerRegistration provided by a `Ready=True`, `Healthy=False` ModuleInstance activates as before

### Requirement: Each inventory object is read uncached through the applying identity
The reconciler SHALL read each inventory object uncached. When an effective ServiceAccount applies the instance, it SHALL read through the client impersonating that ServiceAccount. Otherwise it SHALL read through the manager's uncached API reader, never through the manager's cached client.
**Source**: enhancement 0012 ("The Kubernetes runtime decisions live in a fenced tier, `opm/k8s`, beside the kernel and inside the library module") (the frontend fetches every object with its own client).

#### Scenario: An impersonated instance reads as its ServiceAccount

- **WHEN** a ModuleInstance with `spec.serviceAccountName: deployer` is applied
- **THEN** every health read is made as `system:serviceaccount:<namespace>:deployer`

#### Scenario: An instance without a ServiceAccount reads uncached

- **WHEN** a ModuleInstance with no effective ServiceAccount is applied
- **THEN** the health reads go to the API server through the manager's uncached reader

### Requirement: Health is read only after the apply
The reconciler SHALL read each inventory object uncached. On a successful apply it SHALL read only after the apply and prune have returned. The reconciler SHALL NOT set `Healthy=True` from a read taken before the apply it reports on.
**Source**: enhancement 0012 ("The Kubernetes runtime decisions live in a fenced tier, `opm/k8s`, beside the kernel and inside the library module") (the frontend fetches every object with its own client).

#### Scenario: A just-updated Deployment is not reported rolled out

- **WHEN** an apply changes a Deployment's pod template and the health read returns it before its controller has observed the new generation
- **THEN** `Healthy` is `False` with reason `NotRolledOut`

### Requirement: Health reads are bounded
The reconciler SHALL read each inventory object uncached. Reads SHALL run with at most 8 in flight and SHALL share one deadline of 30 seconds. A read that does not finish within it counts as unreadable.
**Source**: enhancement 0012 ("The Kubernetes runtime decisions live in a fenced tier, `opm/k8s`, beside the kernel and inside the library module") (the frontend fetches every object with its own client).

#### Scenario: A read that does not finish in time counts as unreadable
- **GIVEN** an instance whose health read does not finish within the shared deadline of 30 seconds
- **WHEN** `Healthy` is judged
- **THEN** the read counts as unreadable

### Requirement: An unbuildable impersonated reader makes Healthy Unknown
When the impersonated reader cannot be built, `Healthy` SHALL be `Unknown` with reason `HealthUnknown`.
**Source**: enhancement 0012 ("The Kubernetes runtime decisions live in a fenced tier, `opm/k8s`, beside the kernel and inside the library module") (the frontend fetches every object with its own client).

#### Scenario: A missing ServiceAccount on a skip

- **WHEN** a skipped reconcile cannot build the impersonated reader because the ServiceAccount no longer exists
- **THEN** `Healthy` is `Unknown` with reason `HealthUnknown` and the message names the error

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

### Requirement: A rolled-out instance is not requeued for health
When `Healthy` is `True`, or `Unknown` because the inventory is empty, health SHALL NOT cause a requeue: a ModuleInstance then requeues on the instance reconcile interval alone (`reconcile-loop-assembly`), and not at all when that interval is `0`.

#### Scenario: A rolled-out instance is not requeued for health

- **WHEN** a ModuleInstance's reconcile ends `RolledOut`
- **THEN** health adds no requeue, and the reconcile requeues on the instance reconcile interval only
- **AND** it returns without a requeue when that interval is `0`

### Requirement: A package requeues after the shorter of the health requeue and its interval
As in requirement "A reconcile requeues after half the time since the last apply": A ModulePackage SHALL requeue after the shorter of the health requeue and `spec.interval`.

#### Scenario: A package keeps its interval as an upper bound

- **WHEN** a ModulePackage with `spec.interval: 1m` is `NotRolledOut` and was applied 10 minutes ago
- **THEN** it requeues after 1 minute

### Requirement: An expired Job leaves the inventory and is not judged
A `batch/v1` Job that a ModuleInstance renders with `ttlSecondsAfterFinished` and that the cluster removed SHALL NOT make `Healthy` `False`. The reconcile that finds it absent with unchanged digests removes it from `status.inventory` (`drift-detection`, "An expired Job leaves the inventory"), and `Healthy` SHALL be judged over the entries that remain. The ready count and the total in the message SHALL count those entries only. This requirement does not apply to a ModulePackage.

#### Scenario: An instance with an expired Job stays healthy

- **GIVEN** a ModuleInstance with `Healthy=True` whose inventory holds a ConfigMap and a Job with a TTL that completed
- **WHEN** the cluster removes the Job and the instance is reconciled on its interval
- **THEN** `Healthy` stays `True` with reason `RolledOut` and the message counts the ConfigMap only
- **AND** the reconcile requeues on the instance reconcile interval, not on the health requeue

### Requirement: A render-skipping reconcile does not report an absent Job as Missing
A reconcile that would skip its render SHALL NOT report an absent Job as `Missing` before a render classified it, unless the last drift detection failed (`render-input-key`). This requirement does not apply to a ModulePackage.

#### Scenario: An absent Job after a failed drift detection

- **GIVEN** a ModuleInstance whose inventory Job does not exist
- **WHEN** drift detection fails on the reconcile that renders for it
- **THEN** the Job stays in `status.inventory`, and `Healthy` is `False` with reason `NotRolledOut` and names the Job as `Missing`

### Requirement: A failed Job with a TTL counts while it exists
The controller does not know how the Job ended. A Job with a TTL that failed makes `Healthy` `False` while it exists; once the cluster removed it, it is an expired Job like any other and no longer counts. A Job without a TTL that does not exist, and every other missing object, SHALL be judged as before. This requirement does not apply to a ModulePackage.

#### Scenario: A failed Job with a TTL counts while it exists
- **GIVEN** a ModuleInstance whose inventory holds a Job with a TTL that failed and still exists
- **WHEN** the controller judges `Healthy`
- **THEN** `Healthy` is `False` while the Job exists

### Requirement: A removal that empties the inventory leaves Healthy Unknown
As in requirement "An expired Job leaves the inventory and is not judged": When the removal leaves `status.inventory` with no entries, `Healthy` SHALL be `Unknown` with reason `HealthUnknown`, as for any empty inventory. This requirement does not apply to a ModulePackage.

#### Scenario: The only inventory object was an expired Job

- **GIVEN** a ModuleInstance whose render is one Job with a TTL
- **WHEN** the cluster removes the Job and the controller reconciles with unchanged digests
- **THEN** `status.inventory.entries` is empty and `Healthy` is `Unknown` with reason `HealthUnknown`
- **AND** the reconcile requeues on the instance reconcile interval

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
