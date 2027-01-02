# drift-detection Specification

## Purpose

Drift detection tells an operator whether the live cluster still matches what a ModuleInstance or ModulePackage last rendered. The controller compares the two with a server-side apply dry-run, reports the result on the `Drifted` condition, and does not correct drift. With `spec.rollout.driftCorrection: Report` or `Undo`, `drift-correction` says what is different from the requirements here.

## Requirements

### Requirement: Drift detection via SSA dry-run
The controller MUST perform SSA dry-run in Phase 4 to detect whether live cluster state differs from desired state.

#### Scenario: No drift detected
- **GIVEN** a ModuleRelease whose rendered resources match the live cluster state
- **WHEN** the controller runs Phase 4 (Plan Actions)
- **THEN** the `Drifted` condition is not set (or set to `False`)

#### Scenario: Drift detected
- **GIVEN** a ModuleRelease whose rendered ConfigMap `foo` has been manually modified on the cluster
- **WHEN** the controller runs Phase 4 (Plan Actions)
- **THEN** the `Drifted` condition is set to `True` with reason `DriftDetected`
- **AND** the condition message indicates the number of drifted resources

### Requirement: Drift detection is informational only
Drift detection MUST NOT trigger a correction unless `spec.rollout.driftCorrection` is `Undo` (`drift-correction`). Creating a rendered object that does not exist ("A missing object is restored") is not a correction of drift: it never applies an object that exists. One label difference is corrected with every setting: a managed-by label that names another OPM runtime on the instance's own object (`module-instance-ownership`). Every other difference of that label is drift.

#### Scenario: Drifted resources are not re-applied
- **GIVEN** a ModuleRelease with detected drift and unchanged digests (no-op)
- **AND** `spec.rollout.driftCorrection` is absent or `None`
- **AND** no restorable rendered object is missing from the cluster
- **AND** no object of the inventory needs an update of its managed-by label
- **WHEN** the controller completes Phase 4
- **THEN** Phase 5 (Apply) is skipped (no-op behavior preserved)
- **AND** `Drifted=True` condition remains set
- **AND** `Ready=True` is preserved (drift is not a failure)

#### Scenario: A restore leaves drifted resources alone
- **GIVEN** a ModuleInstance with detected drift, unchanged digests and one rendered object missing
- **AND** `spec.rollout.driftCorrection` is absent or `None`
- **WHEN** the controller completes Phase 5 (Apply)
- **THEN** only the missing object was applied
- **AND** `Drifted=True` condition remains set

### Requirement: Drift condition cleared after apply
When apply runs (due to source, config or render changes, or to update the managed-by label), the controller SHALL clear the `Drifted` condition, since the apply resolves the drift. With `spec.rollout.driftCorrection: Report` or `Undo` on a ModuleInstance it SHALL set the condition to `False` instead (`drift-correction`).

#### Scenario: Apply clears drift condition
- **GIVEN** a ModuleRelease with `Drifted=True` and new source changes triggering apply
- **WHEN** Phase 5 (Apply) completes successfully
- **THEN** the `Drifted` condition is removed or set to `False`

### Requirement: Drift detection failure increments counter
If the SSA dry-run API call fails, or drift detection cannot run because the effective ServiceAccount cannot be impersonated, the controller MUST increment `status.failureCounters.drift`. A failure leaves the `Drifted` condition as it was, except that a `Forbidden` answer or a failed impersonation sets it to `Unknown`. A refusal for a list entry of another program is drift and no failure ("An object with a list entry of another program in the way is drift").

#### Scenario: Dry-run API failure
- **GIVEN** a ModuleRelease where the API server returns an error other than `Forbidden` during dry-run
- **AND** the error is not about a list entry of another program
- **WHEN** the controller runs Phase 4
- **THEN** `status.failureCounters.drift` is incremented
- **AND** the `Drifted` condition keeps its previous value
- **AND** the reconcile continues to Phase 5 (drift failure is non-blocking)

#### Scenario: Dry-run refused
- **GIVEN** a ModuleInstance where the API server answers `Forbidden` to the dry-run
- **WHEN** the controller runs Phase 4
- **THEN** `status.failureCounters.drift` is incremented
- **AND** `Drifted` is `Unknown` with reason `DriftCheckForbidden`
- **AND** the reconcile continues (drift failure is non-blocking)

### Requirement: A missing object is restored
An object that the render produces and that does not exist on the cluster is not drift, and the `Drifted` condition SHALL NOT report it. When a ModuleInstance reconcile renders, finds every digest unchanged, holds nothing back, and its dry-run shows that one or more rendered objects do not exist, the controller SHALL apply those missing objects through the identity that applies the instance.

#### Scenario: A deleted object is created again

- **GIVEN** a Ready ModuleInstance whose ConfigMap `foo` was deleted by hand
- **WHEN** the controller reconciles and renders with unchanged digests
- **THEN** ConfigMap `foo` exists again with the rendered content
- **AND** the outcome is `Applied` and `status.lastAppliedAt` moves

#### Scenario: Only the missing object is applied

- **GIVEN** a Ready ModuleInstance with ConfigMap `foo` deleted and ConfigMap `bar` modified by hand
- **WHEN** the controller reconciles and renders with unchanged digests
- **THEN** `foo` is created again
- **AND** `bar` keeps its modified content and `Drifted=True` reports it

#### Scenario: A finished Job with a TTL stays absent

- **GIVEN** a Ready ModuleInstance whose rendered Job sets `ttlSecondsAfterFinished` and no longer exists
- **WHEN** the controller reconciles and renders with unchanged digests
- **THEN** the Job is not created and the outcome is `NoOp`
- **AND** `status.inventory.entries` no longer lists the Job, and `status.inventory.digest` and `status.inventory.revision` keep their values
- **AND** `Healthy` is `True` with reason `RolledOut` when the other inventory objects are healthy

#### Scenario: A Job with a TTL that was removed before it ran

- **GIVEN** a Ready ModuleInstance whose rendered Job sets `ttlSecondsAfterFinished` and was deleted before any Pod of it ran
- **WHEN** the controller reconciles and renders with unchanged digests
- **THEN** the Job is not created, because the controller cannot tell it from a Job that finished
- **AND** the Job leaves `status.inventory.entries` and does not make the instance unhealthy

#### Scenario: A Job with a TTL that failed and expired

- **GIVEN** a ModuleInstance with `Healthy=False` because its rendered Job with `ttlSecondsAfterFinished` has condition `Failed`
- **WHEN** the cluster removes the Job and the controller reconciles with unchanged digests
- **THEN** the Job is not created, it leaves `status.inventory.entries`, and `Healthy` is judged over the remaining entries

#### Scenario: A missing Job without a TTL is created again

- **GIVEN** a Ready ModuleInstance whose rendered Job sets no `ttlSecondsAfterFinished` and was deleted
- **WHEN** the controller reconciles
- **THEN** the reconcile renders, the Job is created again and the outcome is `Applied`
- **AND** `status.inventory.entries` still lists the Job

#### Scenario: An expired Job beside a deleted object

- **GIVEN** a Ready ModuleInstance whose Job with a TTL expired and whose ConfigMap `foo` was deleted by hand
- **WHEN** the controller reconciles and renders with unchanged digests
- **THEN** `foo` is created again, the Job is not, and the outcome is `Applied`
- **AND** the new `status.inventory` lists `foo` and not the Job, with the digest of the rendered set

#### Scenario: A restore that fails

- **GIVEN** a Ready ModuleInstance whose ConfigMap `foo` was deleted by hand
- **WHEN** the controller reconciles, renders with unchanged digests, and the apply of `foo` fails
- **THEN** `Ready` is `False` with reason `ApplyFailed`, the reconcile requeues on the transient backoff and `status.nextRetryAt` is set

#### Scenario: Nothing is missing

- **GIVEN** a Ready ModuleInstance whose rendered objects all exist
- **WHEN** the controller reconciles and renders with unchanged digests
- **THEN** no apply is sent and the outcome is `NoOp`

#### Scenario: A taken-in object is applied by the restore step

- **GIVEN** a Ready ModuleInstance with unchanged digests, a rendered ConfigMap `foo` that exists outside `status.inventory` with the instance's adopt annotation and other data than the render, and an inventoried ConfigMap `bar` modified by hand
- **WHEN** the controller reconciles and renders
- **THEN** `foo` has the rendered content and is listed in `status.inventory`, and the outcome is `Applied`
- **AND** `bar` keeps its modified content, and `Drifted=True` names `bar` and does not name `foo`

### Requirement: Drift detection runs as the identity that applies

The dry-run of drift detection for a ModuleInstance SHALL be sent through the same client as the apply of that instance: as the ServiceAccount named by `spec.serviceAccountName`, else as the ServiceAccount named by the manager's `--default-service-account` in the instance's namespace, else as the controller itself. The controller SHALL NOT send the dry-run under its own identity when a ServiceAccount is effective, also not when that ServiceAccount cannot be impersonated.

#### Scenario: Dry-run as the named ServiceAccount

- **GIVEN** a Ready ModuleInstance in namespace `team-a` with `spec.serviceAccountName=deploy-sa`
- **WHEN** the controller reconciles and renders
- **THEN** the dry-run request carries `Impersonate-User: system:serviceaccount:team-a:deploy-sa`
- **AND** drift on an object `deploy-sa` may patch is reported as `Drifted=True`

#### Scenario: Dry-run as the flag-defaulted ServiceAccount

- **GIVEN** a Ready ModuleInstance in namespace `team-a` with `spec.serviceAccountName` empty
- **AND** the manager started with `--default-service-account=opm-deployer`
- **WHEN** the controller reconciles and renders
- **THEN** the dry-run request carries `Impersonate-User: system:serviceaccount:team-a:opm-deployer`

#### Scenario: Dry-run as the controller

- **GIVEN** a ModuleInstance with `spec.serviceAccountName` empty and no `--default-service-account`
- **WHEN** the controller reconciles and renders
- **THEN** the dry-run is sent with the controller's own identity and no impersonation header

### Requirement: Drift detection runs on every reconcile that renders
Drift detection MUST run on every reconcile that renders, even when digest comparison indicates no-op.

#### Scenario: Drift detected during no-op
- **GIVEN** a ModuleRelease where source, config, and render digests are unchanged
- **AND** `spec.rollout.driftCorrection` is absent or `None`
- **AND** a resource has been manually modified on the cluster
- **AND** the reconcile renders (an input changed or the drift render interval passed)
- **WHEN** the controller reconciles
- **THEN** drift is detected and `Drifted=True` is set
- **AND** apply is still skipped (no source/config/render changes)

### Requirement: A reconcile that skips its render runs no drift detection and drift runs at most once per interval
A reconcile that skips its render (`render-input-key`) MUST NOT run drift detection, and leaves the `Drifted` condition and the drift counter as they were, except for a ModuleInstance with `spec.rollout.driftCorrection: Report` or `Undo` (`drift-correction`).
The drift render interval (`--drift-render-interval`) bounds how long such skips last, so drift detection runs at most once per interval while the inputs do not change, on the first reconcile after it.

#### Scenario: A skipped render runs no drift detection
- **GIVEN** a Ready ModuleInstance without `Report` or `Undo` whose inputs are unchanged and whose last confirming render is younger than the drift render interval
- **AND** a resource has been manually modified on the cluster
- **WHEN** the controller reconciles
- **THEN** no dry-run is sent and the `Drifted` condition is unchanged

#### Scenario: Drift is found once the interval has passed
- **GIVEN** the same instance, reconciled again after the drift render interval
- **WHEN** the controller reconciles
- **THEN** it renders, drift is detected and `Drifted=True` is set

### Requirement: The restore step also applies a rendered object that is taken in
As in requirement "A missing object is restored": The same step SHALL apply the rendered objects that are taken in: objects that exist, are not in `status.inventory` and that the apply verdict allows (`reconcile-loop-assembly`, "An allowed object outside the inventory is taken in"), also when nothing is missing. It SHALL apply these two sets and only these.

#### Scenario: A taken-in object is applied when nothing is missing
- **WHEN** a Ready ModuleInstance reconcile renders with unchanged digests, no rendered object is missing, and an existing rendered object outside `status.inventory` is allowed by the apply verdict
- **THEN** the restore step applies that object

### Requirement: The restore step leaves an inventoried object alone and a taken-in object out of the dry-run diff
As in requirement "A missing object is restored": Objects that exist and are in `status.inventory` SHALL NOT be applied by this step, so the `Drifted` condition that the same reconcile computed stays as computed. A taken-in object SHALL be left out of the dry-run diff of the reconcile that takes it in, so `Drifted` does not name an object that the same reconcile applies; from the next render on it is compared like every other inventoried object.

#### Scenario: A taken-in object is left out of the dry-run diff
- **WHEN** a reconcile takes in an object that exists outside `status.inventory`
- **THEN** `Drifted` does not name that object in that reconcile

### Requirement: A reconcile that restores an object is an apply
As in requirement "A missing object is restored": A reconcile that restores an object is an apply: its outcome is `Applied`, it records a history entry, moves `status.lastAppliedAt` and judges health from that moment.
A failed restore SHALL be classified and retried as a failed apply.

#### Scenario: A restore is an apply
- **WHEN** a reconcile restores an object
- **THEN** its outcome is `Applied`, it records a history entry, moves `status.lastAppliedAt` and judges health from that moment

### Requirement: A Job with a TTL is not restored
As in requirement "A missing object is restored": A `batch/v1` Job whose rendered spec sets `ttlSecondsAfterFinished` SHALL NOT be restored: the cluster deletes such a Job after it finished, and to create it again would run it again.

#### Scenario: A rendered Job with a TTL is not restored
- **WHEN** a rendered Job sets `ttlSecondsAfterFinished` and does not exist while every digest is unchanged
- **THEN** the controller does not restore it

### Requirement: An expired Job leaves the inventory
As in requirement "A Job with a TTL is not restored": Such a Job that does not exist while every digest is unchanged is an expired Job, and the controller SHALL treat it as finished: the reconcile SHALL remove it from the entries of `status.inventory`, so that `instance-health` does not read it, and SHALL leave `status.inventory.digest` as the digest of the rendered set, so that the next reconcile with unchanged digests is still a `NoOp`.

#### Scenario: An expired Job is treated as finished
- **WHEN** a rendered Job with a TTL does not exist while every digest is unchanged
- **THEN** the reconcile removes it from the entries of `status.inventory` and leaves `status.inventory.digest` as the digest of the rendered set, so the next reconcile with unchanged digests is still a `NoOp`

### Requirement: The controller records no outcome of a Job, and a changed digest applies the Job again
As in requirement "An expired Job leaves the inventory": The controller records no outcome of a Job. A Job with a TTL that was removed before it ran, and one that failed before the cluster removed it, therefore read as expired too: neither is created again until a digest changes, and the failure is no longer reported on the instance once the Job is gone. A reconcile whose digests changed SHALL apply every rendered object, the Job included, and SHALL record the full rendered inventory.

#### Scenario: A changed digest applies the Job again
- **WHEN** the digests of a ModuleInstance changed and a rendered Job with a TTL does not exist
- **THEN** the reconcile applies every rendered object, the Job included, and records the full rendered inventory

### Requirement: A reconcile that skips its render restores nothing and a missing Job waits less
As in requirement "A missing object is restored": A reconcile that skips its render has no rendered objects and SHALL NOT restore anything; the drift render interval (`--drift-render-interval`) bounds how long a missing object waits. A missing Job waits less: a ModuleInstance reconcile that reads an inventory Job as absent does not skip its render (`render-input-key`), so the Job is restored, or removed from the inventory as expired, on that reconcile.

#### Scenario: A skipped render restores nothing
- **WHEN** a reconcile skips its render while a rendered object is missing
- **THEN** nothing is restored on that reconcile

### Requirement: A failed dry-run leaves the missing set unknown
As in requirement "A missing object is restored": A failed dry-run SHALL leave the missing set unknown, and nothing is restored on that reconcile.

#### Scenario: A failed dry-run restores nothing
- **WHEN** the dry-run of a reconcile fails
- **THEN** the missing set is unknown and nothing is restored on that reconcile

### Requirement: A Forbidden read or dry-run sets Drifted to Unknown
The controller SHALL read each object through the identity of the dry-run before it sends the dry-run. When the API server refuses that read or the dry-run as `Forbidden`, the controller SHALL set the `Drifted` condition to `Unknown` with reason `DriftCheckForbidden` and a message that carries the API server's refusal, which names the identity.

#### Scenario: The ServiceAccount may not dry-run an object

- **GIVEN** a Ready ModuleInstance whose ServiceAccount `deploy-sa` lost the `patch` verb on ConfigMaps
- **WHEN** the controller reconciles and renders with unchanged digests
- **THEN** `Drifted` is `Unknown` with reason `DriftCheckForbidden` and the message names `system:serviceaccount:<namespace>:deploy-sa`
- **AND** `status.failureCounters.drift` is incremented
- **AND** `Ready=True` is preserved and the outcome is `NoOp`

#### Scenario: The ServiceAccount may not read an object

- **GIVEN** a Ready ModuleInstance whose ServiceAccount `deploy-sa` keeps `patch` and lost the `get` verb on ConfigMaps
- **WHEN** the controller reconciles and renders with unchanged digests
- **THEN** `Drifted` is `Unknown` with reason `DriftCheckForbidden` and the message names the refused `get`
- **AND** `Drifted` is not `True`: no verdict is given against an object that was not read

#### Scenario: The ServiceAccount may not create a missing object

- **GIVEN** a Ready ModuleInstance whose ServiceAccount `deploy-sa` lost the `create` verb on ConfigMaps, and whose rendered ConfigMap was deleted
- **WHEN** the controller reconciles and renders with unchanged digests
- **THEN** `Drifted` is `Unknown` with reason `DriftCheckForbidden`
- **AND** the ConfigMap is not created, by any identity

#### Scenario: A restore runs as the ServiceAccount

- **GIVEN** a Ready ModuleInstance with `spec.serviceAccountName=deploy-sa` whose rendered ConfigMap was deleted
- **WHEN** the controller reconciles and renders with unchanged digests
- **THEN** every read, dry-run and apply of the ConfigMap carries the identity of `deploy-sa`
- **AND** the ConfigMap exists again

### Requirement: Forbidden is every 403 answer
As in requirement "A Forbidden read or dry-run sets Drifted to Unknown": `Forbidden` SHALL be every 403 answer, not only a missing RBAC verb of the identity: an admission control that denies the dry-run with 403, and a controller that may not impersonate the ServiceAccount, give the same reason, and the message says which.

#### Scenario: An admission control that denies the dry-run gives DriftCheckForbidden
- **WHEN** an admission control denies the dry-run with 403
- **THEN** `Drifted` is `Unknown` with reason `DriftCheckForbidden` and the message says which

### Requirement: A ServiceAccount that cannot be impersonated sets Drifted to Unknown
When the effective ServiceAccount cannot be impersonated (it does not exist, or the client cannot be built), drift detection SHALL NOT run and the controller SHALL set `Drifted` to `Unknown` with reason `ImpersonationFailed`.

#### Scenario: The ServiceAccount does not exist

- **GIVEN** a Ready ModuleInstance whose ServiceAccount was deleted
- **WHEN** the controller reconciles and renders with unchanged digests
- **THEN** no dry-run is sent, by any identity
- **AND** `Drifted` is `Unknown` with reason `ImpersonationFailed`
- **AND** `status.failureCounters.drift` is incremented and `Ready` is `False` with reason `ImpersonationFailed`

### Requirement: A refused or unidentified drift check counts as failed and restores nothing
As in requirements "A Forbidden read or dry-run sets Drifted to Unknown" and "A ServiceAccount that cannot be impersonated sets Drifted to Unknown": Both cases SHALL count as a failed drift detection, SHALL leave the missing set unknown so that nothing is restored, and SHALL NOT change `Ready` or the outcome of a reconcile with unchanged digests, except for a ServiceAccount that does not exist and for an app that was not taken over (`module-instance-ownership`).

#### Scenario: A refused drift check restores nothing
- **WHEN** the dry-run or the read is refused as `Forbidden` on an app that the controller runs
- **THEN** the missing set is unknown, nothing is restored, and the `Ready` condition and the outcome of a reconcile with unchanged digests do not change
#### Scenario: One read per object
- **GIVEN** a ModuleInstance with ten rendered objects and unchanged digests
- **WHEN** a reconcile renders
- **THEN** the controller sends one GET of its own per object before the dry-run, as before this requirement

### Requirement: A later drift detection replaces the condition and a successful apply removes it
As in requirements "A Forbidden read or dry-run sets Drifted to Unknown" and "A ServiceAccount that cannot be impersonated sets Drifted to Unknown": A later drift detection that succeeds SHALL replace the condition with its verdict, and a successful apply of the rendered set SHALL remove it, or set it to `False` ("Drift condition cleared after apply").

#### Scenario: The refusal ends

- **GIVEN** the same instance after `deploy-sa` was given the `patch` verb again
- **WHEN** the controller reconciles and renders
- **THEN** the `Drifted` condition carries the verdict of the dry-run: removed when nothing drifted, `True` when an object did
- **AND** `status.failureCounters.drift` is zero

### Requirement: An object adopted by another instance is neither drift nor restored
Drift detection MUST compare only the objects the apply verdict allows, without the objects taken in by the same reconcile ("The restore step leaves an inventoried object alone and a taken-in object out of the dry-run diff"). An object the verdict refuses as `adopted-elsewhere` MUST NOT be reported as drifted or as missing, and MUST NOT be restored.
**Source**: enhancement 0012 ("The apply guard runs on every apply, refusing foreign objects outside the inventory and any object adopted by another instance; a per-object adopt annotation is its only override").

#### Scenario: A let-go object is not drift
- **GIVEN** an inventoried ConfigMap whose `opmodel.dev/adopt` annotation names another instance and whose data the other instance changed
- **WHEN** a reconcile renders with unchanged digests
- **THEN** `Drifted` does not name the ConfigMap

#### Scenario: A let-go object is not restored
- **GIVEN** a ConfigMap the instance let go, which the other instance then deleted and created again with its annotation
- **WHEN** the controller reconciles
- **THEN** the controller does not write the ConfigMap

### Requirement: The read the verdict needs is the one read per object before the dry-run
As in requirement "An object adopted by another instance is neither drift nor restored": The read the verdict needs MUST be the one read made per object before the dry-run, so a reconcile that renders sends no more requests per object than before. Only an object whose render sets `opmodel.dev/keep` is read once more before its dry run, and only an object whose dry run is refused once more after it.
**Source**: enhancement 0012 ("The apply guard runs on every apply, refusing foreign objects outside the inventory and any object adopted by another instance; a per-object adopt annotation is its only override").

#### Scenario: One read per object
- **GIVEN** a ModuleInstance with ten rendered objects and unchanged digests
- **WHEN** a reconcile renders
- **THEN** the controller sends one GET of its own per object before the dry-run, as before this requirement

### Requirement: A failed read on unchanged digests is a failed drift check that restores nothing
As in requirement "An object adopted by another instance is neither drift nor restored": A reconcile with unchanged digests whose read of an object fails MUST report that as a failed drift check, as before (`Drifted=Unknown` with reason `DriftCheckForbidden` when the read is Forbidden), MUST restore nothing and MUST let no object go in that reconcile.
**Source**: enhancement 0012 ("The apply guard runs on every apply, refusing foreign objects outside the inventory and any object adopted by another instance; a per-object adopt annotation is its only override").

#### Scenario: A refused read on unchanged digests
- **GIVEN** an effective ServiceAccount that may not get ConfigMaps, and unchanged digests
- **WHEN** the controller reconciles
- **THEN** `Drifted` is `Unknown` with reason `DriftCheckForbidden`, nothing is restored and `status.inventory` keeps its entries

### Requirement: A held render runs no drift detection
A reconcile whose render is held back by the claim check MUST NOT run drift detection and MUST NOT restore an object. It SHALL leave the `Drifted` condition as it was.

#### Scenario: A changed object stays as it is
- **WHEN** an applied object was changed by hand and the render is held
- **THEN** no dry-run is sent and the object is not written

### Requirement: A confirmed Forbidden read ends Ready
When a reconcile of a ModuleInstance that would write nothing is refused as `Forbidden` on the read of its own objects, it MUST set `Ready=False`, with reason `ImpersonationFailed` under a ServiceAccount and `ApplyFailed` otherwise, and name `spec.serviceAccountName`. Where `Ready` was `True`, it MUST do so only when the refusal is seen again at least 30 seconds after the first one. Another read error MUST NOT change `Ready`. A skipped render whose health reads are refused MUST render.

#### Scenario: A hand-over without rights
- **GIVEN** an instance with no verdict yet and unchanged digests, whose objects may not be read
- **WHEN** it is reconciled
- **THEN** it is `Ready=False` and the message names `spec.serviceAccountName`

#### Scenario: A refusal for a moment
- **WHEN** one read of a Ready instance is refused and the next one succeeds
- **THEN** `Ready` stays `True`

### Requirement: The drift message names the objects
The message of `Drifted=True` MUST name the drifted objects by kind, namespace and name, at most five of them and a count of the rest.

#### Scenario: One object was changed by hand
- **WHEN** a ConfigMap of an instance was changed by hand and drift is detected
- **THEN** the message of `Drifted` names that ConfigMap

### Requirement: An object with a list entry of another program in the way is drift
When the API server refuses the dry run of an object because another program holds a list entry, or a field in one, that the render does not have, the controller MUST count that object as drifted, whichever program it is. It MUST go on with the other objects. It MUST NOT change the object or the ownership of its fields.

#### Scenario: A port changed with kubectl
- **GIVEN** a Ready ModuleInstance whose Deployment has the port 80 with the name `http`, changed to 8080 with `kubectl edit`
- **WHEN** the controller reconciles and renders with unchanged digests
- **THEN** `Drifted` is `True` with reason `DriftDetected`, and the message names the Deployment
- **AND** the port is still 8080, `Ready` is `True` and `status.failureCounters.drift` is not incremented

#### Scenario: Another program
- **WHEN** `some-ui` changed the port in place of `kubectl`
- **THEN** `Drifted` is `True` with reason `DriftDetected`

#### Scenario: A fixed node port
- **WHEN** the port of a Service with a fixed node port was changed with `kubectl`, and the API server answers with an internal error
- **THEN** `Drifted` is `True`, and the message names the Service

#### Scenario: Another object that drifted
- **WHEN** a ConfigMap of the same app was changed by hand too
- **THEN** the message names both objects

#### Scenario: A deleted object of the same app
- **WHEN** a ConfigMap of the same app was deleted
- **THEN** the ConfigMap exists again, and the port is still 8080
- **AND** `Drifted` is `True`

### Requirement: A keep mark that the apply leaves is no drift
Drift detection MUST compare an object with what an apply would send. An `opmodel.dev/keep` that a user set by hand over another rendered value MUST NOT be drift, and neither MUST a rendered `false` that the live object lacks. Every other difference of the object MUST still be drift. For that comparison it MUST read an object once more only when its render has the annotation, and such a read that fails MUST count as a failed drift check.

#### Scenario: A mark set by hand
- **GIVEN** a Ready ModuleInstance whose module writes `false` on a ConfigMap that a user marked `true` by hand
- **WHEN** a reconcile without a change runs
- **THEN** `Drifted` is not `True`

#### Scenario: A wrong value of the module
- **GIVEN** a Ready ModuleInstance whose module writes `False` on a ConfigMap that a user marked `true` by hand
- **WHEN** a reconcile without a change runs
- **THEN** `Drifted` is not `True`

#### Scenario: The mark of the module is taken off by hand
- **GIVEN** a Ready ModuleInstance whose module writes `true` on a ConfigMap, and a user who then took the annotation off
- **WHEN** a reconcile without a change runs
- **THEN** `Drifted` is `True`

#### Scenario: Another change of the same object
- **GIVEN** a ConfigMap that a user marked `true` by hand over the `false` of the module, with a changed key in its data too
- **WHEN** a reconcile without a change runs
- **THEN** `Drifted` is `True` and names the ConfigMap

### Requirement: The drift message names field and program
The message of `Drifted=True` SHALL name, beside each object, the fields whose value differs from the render, in the form in which Kubernetes prints a field in a conflict, and for each the program that changed it where Kubernetes records one. It MUST NOT contain a value: an entry of a list without keys is named `[an entry]`. An object whose differing field cannot be told SHALL be named alone.

#### Scenario: A scaled Deployment
- **GIVEN** a ModuleInstance whose Deployment was scaled with `kubectl scale`
- **WHEN** drift detection runs
- **THEN** the message names the Deployment, `.spec.replicas` and `kubectl`

#### Scenario: An image in a container
- **WHEN** the image of the container `web` was changed with `kubectl edit`
- **THEN** the message names `.spec.template.spec.containers[name="web"].image` and `kubectl-edit`

#### Scenario: A Secret
- **WHEN** the value of a key of a Secret was changed
- **THEN** the message names the key and no value

#### Scenario: An entry of a list without keys
- **WHEN** an entry was added with `kubectl edit` to the list `.spec.tokens` with `x-kubernetes-list-type: set`
- **THEN** the message names `.spec.tokens[an entry]` and `kubectl-edit`, and not the entry itself
- **AND** no event, error or log line of the controller shows the entry

### Requirement: A claim that was made larger is no drift
When the live size request of a PersistentVolumeClaim is larger than the rendered one, the comparison SHALL take the live one as rendered, with every setting of `driftCorrection`. The controller MUST NOT ask for a smaller size when it puts other values of the claim back. With `Undo`, what was added to a claim by hand is neither removed nor reported.

#### Scenario: A claim grown by hand
- **GIVEN** a claim with 1Gi in the render whose request was raised to 2Gi
- **WHEN** drift detection runs
- **THEN** it does not fail, and `Drifted` does not name the claim

#### Scenario: A label of a grown claim
- **GIVEN** the same claim on an instance with `Undo`
- **WHEN** a label that the module sets is changed on it
- **THEN** the label goes back and the request stays 2Gi

### Requirement: One object that cannot be compared does not hide the others
When the dry run of one object fails, drift detection SHALL go on with the other objects, and `Drifted` SHALL be `True` and name those that differ. The failure SHALL still count in `status.failureCounters.drift`. When no other object differs, the condition is as the failure leaves it ("Drift detection failure increments counter").

#### Scenario: A refused object beside an edited one
- **GIVEN** an instance without `Undo` with two ConfigMaps, where the API server refuses the dry run of the first
- **WHEN** the second was edited and the instance renders
- **THEN** `Drifted` is `True` and names the second
- **AND** `status.failureCounters.drift` is incremented

### Requirement: A field that an object names is no drift
Drift detection SHALL compare an object with what an apply would leave it as, so a field that `opmodel.dev/unmanaged-fields` names MUST NOT make it drifted, with every setting of `driftCorrection`. The other fields SHALL be compared as before. It sends no more requests than before for an object without the annotation whose dry run the API server accepts.

#### Scenario: Only the named field differs
- **GIVEN** a ModuleInstance without `driftCorrection` whose Deployment was scaled and names `.spec.replicas`
- **WHEN** drift detection runs
- **THEN** `Drifted` is not `True`

#### Scenario: Another field differs too
- **WHEN** the image was changed as well
- **THEN** `Drifted` names the image and not the replicas

### Requirement: A package is compared only with the setting
A ModulePackage SHALL have the condition `Drifted` only with `spec.rollout.driftCorrection: Report` or `Undo`, and the controller MUST NOT compare the objects of any other package. `Ready` of the package SHALL NOT change because something differs or could not be compared.

#### Scenario: Without the setting
- **WHEN** an object of a ModulePackage without the setting is edited and the package renders again
- **THEN** there is no condition `Drifted`, and no dry run is sent for the comparison

#### Scenario: The setting is taken off
- **WHEN** the setting of a package is set to `None`
- **THEN** its condition `Drifted` is gone

#### Scenario: An account that may not write
- **GIVEN** a package with `Undo` whose ServiceAccount lost the right to patch
- **WHEN** it renders with unchanged digests
- **THEN** `Drifted` is `Unknown` with `DriftCheckForbidden`, and `Ready` stays `True`
