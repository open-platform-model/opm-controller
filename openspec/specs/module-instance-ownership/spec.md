## Purpose

Define how the controller treats a `ModuleInstance` it does not own. The `spec.owner` marker lets the OPM CLI deploy a `ModuleInstance` (recording its own inventory in `status`) without the controller fighting it for the same resources: when an instance is CLI-owned the controller stays hands-off (no render, apply, prune, deletion cleanup, or finalizer) and records a single `ManagedExternally` acknowledgement. Flipping the marker to `controller` hands the instance over to a normal reconcile, except on the controller's own instance (the instance that deploys the controller), which the controller never reconciles whatever its owner, so that re-running install can always repair the controller.

## Requirements

### Requirement: Ownership handoff falls through to a normal reconcile

When a `ModuleInstance`'s `spec.owner` changes from `cli` to `controller`, the next reconcile MUST proceed through the normal path: register the finalizer, render, apply, prune, and write the real `Ready` status, overwriting the `ManagedExternally` condition. The controller's own instance is the exception: flipping its owner to `controller` MUST lead to the refusal of the requirement that the controller never reconciles its own instance, never to an adoption.

#### Scenario: Flip to controller adopts the instance

- **GIVEN** a `ModuleInstance` that is not the controller's own instance, previously reconciled with `spec.owner == cli` (carrying `ManagedExternally`, no finalizer)
- **WHEN** `spec.owner` is set to `controller` and the controller reconciles it
- **THEN** the `opmodel.dev/cleanup` finalizer is added
- **AND** the instance is rendered and applied
- **AND** the `Ready` condition reflects the real reconcile outcome (no longer `ManagedExternally`)

#### Scenario: Flip to controller on the controller's own instance is refused

- **GIVEN** the controller's own instance, previously reconciled with `spec.owner == cli` (carrying `ManagedExternally`, no finalizer)
- **WHEN** `spec.owner` is set to `controller` and the controller reconciles it
- **THEN** no finalizer is added and nothing is rendered, applied or pruned
- **AND** `Ready` is `False` with reason `SelfManagementRefused`

### Requirement: ModuleInstance carries an optional owner field with two values
`ModuleInstanceSpec` SHALL provide an optional `owner` field of a typed enum with exactly two valid values, `cli` and `controller`, serialized as `owner` with `omitempty`.
The field SHALL NOT define a CRD-level default.
The API SHALL define exported constants for both values.

#### Scenario: Field accepts the two enum values

- **WHEN** a `ModuleInstance` is created with `spec.owner` set to `cli` or to `controller`
- **THEN** the API server accepts it
- **AND** a value other than `cli` or `controller` is rejected by enum validation

#### Scenario: Field is optional with no default

- **WHEN** a `ModuleInstance` is created with no `spec.owner`
- **THEN** the API server accepts it
- **AND** the stored object's `spec.owner` remains empty (no value is defaulted in)

#### Scenario: Unknown owner values cannot reach the reconciler

- **WHEN** a client attempts to create a `ModuleInstance` with `spec.owner: "future-actor"`
- **THEN** the API server SHALL reject it via enum validation, so the controller never observes an unknown owner value

### Requirement: An absent or empty owner is controller-managed
An absent or empty `owner` SHALL be treated by the controller as controller-managed (see the skip requirement), except on the controller's own instance, which the controller never reconciles (see the requirement that the controller never reconciles its own instance).

#### Scenario: Empty owner is reconciled as controller-managed

- **WHEN** a `ModuleInstance` with no `spec.owner` that is not the controller's own instance is reconciled
- **THEN** the controller SHALL register the cleanup finalizer and perform a normal render/apply reconcile (no owner-skip, no `ManagedExternally` acknowledgement)

### Requirement: A CLI-owned instance is not reconciled and gets no finalizer
When `spec.owner == cli`, the controller MUST return from `Reconcile` without rendering, applying, pruning, or running deletion cleanup, and MUST NOT add the `opmodel.dev/cleanup` finalizer.
The owner check MUST occur before finalizer registration so that an instance that has always been CLI-owned never carries the controller's finalizer.

#### Scenario: CLI-owned instance is not reconciled and gets no finalizer

- **GIVEN** a `ModuleInstance` with `spec.owner == cli` and no `DeletionTimestamp`
- **WHEN** the controller reconciles it
- **THEN** no resources are rendered or applied
- **AND** the `opmodel.dev/cleanup` finalizer is NOT present in `metadata.finalizers`
- **AND** the controller returns without requeueing for work

#### Scenario: Deleting a CLI-owned instance is a no-op for the controller

- **GIVEN** a `ModuleInstance` with `spec.owner == cli`, no `opmodel.dev/cleanup` finalizer and a non-zero `DeletionTimestamp`
- **WHEN** the controller reconciles it
- **THEN** the controller prunes no resources
- **AND** the controller does not block deletion (no finalizer was ever added)

#### Scenario: Controller-managed instances are unaffected

- **GIVEN** a `ModuleInstance` with `spec.owner` absent, empty, or `controller` that is not the controller's own instance
- **WHEN** the controller reconciles it
- **THEN** the controller proceeds with the normal reconcile (finalizer registration, render, apply, prune, status) exactly as before this change

### Requirement: A CLI-owned instance that carries the finalizer releases it when it is deleted
An instance that was controller-owned before its `spec.owner` became `cli` still carries the finalizer.
When such an instance is being deleted, the controller MUST remove the `opmodel.dev/cleanup` finalizer, MUST NOT delete any object in the instance's inventory whatever its `spec.prune`, and MUST write no status.
Rationale: only the controller removes its finalizer, and the owner-skip gate is the only code that runs for a CLI-owned instance. Without the release the delete never completes.

#### Scenario: Deleting a CLI-owned instance that carries the finalizer releases it

- **GIVEN** a `ModuleInstance` with `spec.owner == cli`, `spec.prune: true`, a non-empty `status.inventory`, the `opmodel.dev/cleanup` finalizer and a non-zero `DeletionTimestamp`
- **WHEN** the controller reconciles it
- **THEN** the finalizer is removed and the apiserver deletes the instance
- **AND** every object in the inventory still exists
- **AND** the controller returns without requeueing

### Requirement: A live CLI-owned instance keeps its finalizers
An instance that was controller-owned before its `spec.owner` became `cli` still carries the finalizer.
On a CLI-owned instance that is not being deleted the controller MUST NOT change the finalizers.

#### Scenario: A live CLI-owned instance keeps a leftover finalizer

- **GIVEN** a `ModuleInstance` with `spec.owner == cli`, the `opmodel.dev/cleanup` finalizer and no `DeletionTimestamp`
- **WHEN** the controller reconciles it
- **THEN** the finalizer stays and the instance is acknowledged with `ManagedExternally`

### Requirement: A CLI-owned instance is acknowledged with Ready Unknown and no other status
On a non-deleting `ModuleInstance` with `spec.owner == cli`, the controller MUST set `Ready: Unknown` with reason `ManagedExternally` and MUST NOT write any other status field, except to remove `status.prune`: it MUST NOT set `status.observedGeneration`, and MUST NOT modify `status.inventory`, the `lastApplied*` digests, `instanceUUID`, or any field the CLI writes.
The acknowledgement MUST be idempotent: reconciling an already-acknowledged instance MUST produce no status change.

#### Scenario: No observedGeneration and no CLI-written status is touched

- **GIVEN** a `ModuleInstance` with `spec.owner == cli` carrying CLI-written `status.inventory` and `lastApplied*` digests
- **WHEN** the controller reconciles it
- **THEN** `status.observedGeneration` is not set by the controller
- **AND** `status.inventory`, the `lastApplied*` digests, and `instanceUUID` are unchanged

#### Scenario: Re-acknowledgement is a no-op

- **GIVEN** a `ModuleInstance` with `spec.owner == cli` already carrying `Ready: Unknown / ManagedExternally`
- **WHEN** the controller reconciles it again (e.g. after a requeue or an informer resync)
- **THEN** the resulting status patch is empty and no condition transition timestamp changes

### Requirement: The status package exposes the ManagedExternally reason and its helper
The `internal/status` package MUST expose a `ManagedExternally` reason constant and a helper that sets this condition (clearing `Reconciling`, `Stalled` and `Healthy`; the controller judges no health on an instance it does not reconcile, so a `Healthy` condition left from a controller-owned past would describe objects it no longer follows).

#### Scenario: ManagedExternally condition is set

- **GIVEN** a `ModuleInstance` with `spec.owner == cli`
- **WHEN** the controller reconciles it
- **THEN** the `Ready` condition is `Unknown` with reason `ManagedExternally`
- **AND** the `Reconciling`, `Stalled` and `Healthy` conditions are absent

### Requirement: The fixed coordinates identify the controller's own instance
The controller SHALL treat a `ModuleInstance` as the controller's own instance when any one of these holds, each read from the object as stored, without rendering the module:
- its `metadata.name` is `opm-controller` and its `metadata.namespace` is `opm-system`;
The coordinates are the ones every CLI install records the controller's instance under; the module path is the one the controller module is published under, in any major.

#### Scenario: Fixed coordinates identify the instance

- **GIVEN** a `ModuleInstance` named `opm-controller` in namespace `opm-system` whose module path is any value
- **WHEN** the controller reconciles it
- **THEN** the controller treats it as the controller's own instance

### Requirement: The controller module path identifies the controller's own instance
The controller SHALL treat a `ModuleInstance` as the controller's own instance when any one of these holds, each read from the object as stored, without rendering the module:
- its `spec.module.path`, with any `@<major>` suffix removed, is `opmodel.dev/modules/opm_controller`;
The coordinates are the ones every CLI install records the controller's instance under; the module path is the one the controller module is published under, in any major.

#### Scenario: The controller module identifies the instance in any namespace and any major

- **GIVEN** a `ModuleInstance` named `team-ops` in namespace `platform` whose `spec.module.path` is `opmodel.dev/modules/opm_controller@v0`, `opmodel.dev/modules/opm_controller@v1` or `opmodel.dev/modules/opm_controller`
- **WHEN** the controller reconciles it
- **THEN** the controller treats it as the controller's own instance

### Requirement: A recorded controller CRD identifies the controller's own instance
The controller SHALL treat a `ModuleInstance` as the controller's own instance when any one of these holds, each read from the object as stored, without rendering the module:
- its `status.inventory.entries` holds an entry of group `apiextensions.k8s.io` and kind `CustomResourceDefinition` whose name, after its first `.`, is the controller's own API group `opmodel.dev`.
A refusal must be decided before the finalizer is registered, which is why every signal reads stored fields only.

#### Scenario: A recorded controller CRD identifies the instance

- **GIVEN** a `ModuleInstance` with another name, namespace and module path whose `status.inventory.entries` holds `CustomResourceDefinition` `moduleinstances.opmodel.dev`
- **WHEN** the controller reconciles it
- **THEN** the controller treats it as the controller's own instance

#### Scenario: Similar names are not the controller's own instance

- **GIVEN** a `ModuleInstance` named `opm-controller` in namespace `default`, whose module path is `opmodel.dev/modules/opm_controller_dashboard@v0`, and whose inventory holds only the `CustomResourceDefinition`s `widgets.example.opmodel.dev` and `widgets.example.opmodel.dev.io`
- **WHEN** the controller reconciles it
- **THEN** the controller does not treat it as the controller's own instance and reconciles it as its `spec.owner` says

### Requirement: The controller never applies, prunes or adds a finalizer on its own instance
On the controller's own instance, whatever `spec.owner` says, the controller MUST never apply, never prune and never add the `opmodel.dev/cleanup` finalizer.
Rationale: the controller is the one workload whose failure stops every other instance, so re-running install must be able to repair or replace it without any step taken by the running controller. Nothing the controller does to its own instance may stand between a re-run install and the cluster.

#### Scenario: An own instance flipped to controller is refused without a finalizer

- **GIVEN** the controller's own instance with `spec.owner: controller`, `spec.prune: true` and no `opmodel.dev/cleanup` finalizer
- **WHEN** the controller reconciles it
- **THEN** the finalizer is not added
- **AND** nothing is rendered, applied or pruned
- **AND** `Ready` is `False` and `Stalled` is `True`, both with reason `SelfManagementRefused`
- **AND** `status.observedGeneration` equals `metadata.generation`

### Requirement: An own instance with no owner or owner controller is refused before any render
On the controller's own instance, whatever `spec.owner` says, the controller MUST never apply, never prune and never add the `opmodel.dev/cleanup` finalizer.
An own instance with `spec.owner: cli` is handled by the owner-skip gate and acknowledged with `ManagedExternally`; an own instance with `spec.owner` absent or `controller` MUST be refused before finalizer registration, before the suspend check, and before any render.

#### Scenario: A suspended own instance is refused, not suspended

- **GIVEN** the controller's own instance with `spec.owner: controller` and `spec.suspend: true`
- **WHEN** the controller reconciles it
- **THEN** `Ready` is `False` with reason `SelfManagementRefused`, not `Suspended`
- **AND** the `opmodel.dev/cleanup` finalizer is not added

#### Scenario: An own instance with no owner is refused

- **GIVEN** the controller's own instance with no `spec.owner`
- **WHEN** the controller reconciles it
- **THEN** the controller refuses it exactly as an own instance with `spec.owner: controller`

#### Scenario: Handing the instance back to the CLI clears the refusal

- **GIVEN** a refused own instance
- **WHEN** its `spec.owner` is set to `cli`
- **THEN** the next reconcile acknowledges it with `Ready=Unknown` reason `ManagedExternally` and removes `Stalled`

### Requirement: A refusal sets Ready and Stalled with SelfManagementRefused
On refusal of the controller's own instance the controller MUST:
- set `Ready=False` and `Stalled=True`, both with reason `SelfManagementRefused`, and remove `Reconciling`, `ModuleResolved`, `Drifted` and `Healthy`, with a message that names the signal that matched and says to set `spec.owner` to `cli`;

#### Scenario: Refusal clears conditions left by an earlier adoption

- **GIVEN** the controller's own instance with `spec.owner: controller` carrying `ModuleResolved=True`, `Drifted=True` and `Healthy=True` from an earlier reconcile
- **WHEN** the controller refuses it
- **THEN** `ModuleResolved`, `Drifted` and `Healthy` are removed

### Requirement: A refusal records the generation and emits one Warning event
On refusal of the controller's own instance the controller MUST:
- set `status.observedGeneration` to the instance's generation, so a client waiting on that generation reads a final verdict instead of timing out;
- emit a Warning event with reason `SelfManagementRefused` when the instance was not already refused;

#### Scenario: Refusal records the generation
- **WHEN** the controller refuses the controller's own instance
- **THEN** `status.observedGeneration` is the instance's generation

#### Scenario: Refusal emits a Warning event once
- **WHEN** the controller refuses the controller's own instance and the instance was not already refused
- **THEN** a Warning event with reason `SelfManagementRefused` is emitted

### Requirement: A refusal leaves the CLI-written status alone and does not requeue
On refusal of the controller's own instance the controller MUST:
- leave `status.inventory`, the `lastApplied*` digests, `instanceUUID`, `lastAttempted*`, history and failure counters unchanged;
- not requeue: the refusal is re-evaluated when the instance changes.

#### Scenario: Refusal leaves CLI-written status alone

- **GIVEN** the controller's own instance flipped to `spec.owner: controller`, carrying a CLI-written `status.inventory`, `lastApplied*` digests and `instanceUUID`
- **WHEN** the controller refuses it
- **THEN** those fields are unchanged

### Requirement: The status package exposes the SelfManagementRefused reason
The `internal/status` package MUST expose a `SelfManagementRefused` reason constant.

#### Scenario: The reason constant is exposed
- **WHEN** code imports `internal/status`
- **THEN** `SelfManagementRefused` is an exported reason constant

### Requirement: Re-refusing an already-refused instance changes no status
Re-refusing an already-refused instance at the same generation MUST produce an empty status patch.

#### Scenario: Re-refusal is a no-op

- **GIVEN** the controller's own instance already refused at its current generation
- **WHEN** the controller reconciles it again
- **THEN** the status patch is empty, no condition transition time changes, and no event is emitted

### Requirement: The controller releases a leftover finalizer from its own instance without pruning
When the controller's own instance with `spec.owner` absent or `controller` carries the `opmodel.dev/cleanup` finalizer, which an earlier controller release may have added, the controller MUST remove that finalizer and MUST NOT delete any object in the instance's inventory, whether or not the instance is being deleted, whatever its `spec.prune`.

#### Scenario: Deleting an own instance with a leftover finalizer prunes nothing

- **GIVEN** the controller's own instance with `spec.owner: controller`, `spec.prune: true`, a non-empty `status.inventory`, the `opmodel.dev/cleanup` finalizer and a non-zero `DeletionTimestamp`
- **WHEN** the controller reconciles it
- **THEN** the finalizer is removed
- **AND** every object in the inventory still exists

#### Scenario: A live own instance loses a leftover finalizer

- **GIVEN** the controller's own instance with `spec.owner: controller` and the `opmodel.dev/cleanup` finalizer, not being deleted
- **WHEN** the controller reconciles it
- **THEN** the finalizer is removed and the instance is refused with reason `SelfManagementRefused`

### Requirement: The controller writes no status on its own instance that is being deleted
On an own instance being deleted, the controller MUST write no status. An own instance with `spec.owner: cli` is left to the owner-skip gate, which changes no finalizer on a live instance and releases the finalizer, without pruning, from one that is being deleted.
Rationale: a finalizer only a running controller can clear would block the uninstall and the reinstall of the controller, which is the controller's one recovery path.

#### Scenario: A CLI-owned own instance is left alone

- **GIVEN** the controller's own instance with `spec.owner: cli` and the `opmodel.dev/cleanup` finalizer, not being deleted
- **WHEN** the controller reconciles it
- **THEN** the finalizer stays, nothing is pruned, and the instance is acknowledged with `ManagedExternally`

### Requirement: The managed-by label names the controller after a takeover
When a ModuleInstance reconcile renders, finds every digest unchanged, and reads on its own object of `status.inventory` a managed-by label with the value of another OPM runtime (the cli, or the value that OPM stamped before each runtime had its own), the controller SHALL apply the whole render, as it does when a digest changed.
An object is the instance's own when its UUID label holds the identity of the instance, or when it has no UUID label.

#### Scenario: A takeover updates the label once

- **GIVEN** a ModuleInstance whose objects the cli applied, with the digests of the same render in its status
- **WHEN** `spec.owner` changes from `cli` to `controller` and the controller reconciles
- **THEN** every rendered object carries the managed-by value of the controller
- **AND** the outcome is `Applied`, no `Drifted` condition is left, and no `NoOp` event is emitted
- **AND** the next reconcile that renders is a `NoOp` and writes no object

#### Scenario: A value that names no OPM runtime is drift

- **GIVEN** a Ready ModuleInstance with unchanged digests
- **WHEN** a person or another tool changes the label of an object to a value that names no OPM runtime, or removes the label
- **THEN** the controller applies nothing and `Drifted=True` reports the object

#### Scenario: An object with another instance's UUID does not count

- **GIVEN** a Ready ModuleInstance with unchanged digests, and an object of its inventory that carries the value of the cli and the UUID label of another instance
- **WHEN** the controller reconciles, and no other object needs the label update
- **THEN** the controller applies nothing and `Drifted=True` reports the object

### Requirement: The label update writes only allowed objects and runs no expired Job
The controller SHALL take the managed-by label from the read that the apply verdict needs, and SHALL send no extra read. An object that the verdict does not allow SHALL NOT cause a label update and SHALL NOT be written by one. A label update SHALL NOT create an expired Job again.

#### Scenario: An object that is being deleted does not count

- **GIVEN** an inventoried object that is being deleted and carries the value of the cli, beside another object with that value
- **WHEN** the controller reconciles with unchanged digests
- **THEN** the other object gets the value of the controller, the object that is being deleted is not written and stays in the inventory
- **AND** `Ready` does not change to `ApplyRefused`

#### Scenario: An expired Job is not run again

- **GIVEN** a takeover of an instance whose rendered Job sets `ttlSecondsAfterFinished` and no longer exists
- **WHEN** the controller applies the render to update the label
- **THEN** the Job is not created and leaves `status.inventory.entries`

### Requirement: The label update waits for a drift detection that works
When drift detection fails, the controller SHALL NOT apply an unchanged render to update the managed-by label, because it does not know which Jobs expired. The next reconcile that renders decides again. What `Ready` says then stands in requirement "An app that was not taken over is not Ready".

#### Scenario: The dry-run fails after a takeover

- **WHEN** a reconcile with unchanged digests reads the value of the cli on an object and the dry-run of drift detection fails with an error that can pass by itself, such as a timeout
- **THEN** nothing is applied and `Ready` does not change

### Requirement: The label update runs at most once per render
A reconcile that skips its render SHALL NOT update the managed-by label. So when something writes the value of another OPM runtime back after each apply, the controller SHALL apply at most once per drift render interval while the inputs do not change, and SHALL NOT requeue sooner because of it.

#### Scenario: A webhook writes the other value back

- **GIVEN** a rolled-out instance with the render skip on, and a webhook that sets the label of an object to the value of the cli on every write
- **WHEN** the controller applied the render and reconciles again within the drift render interval
- **THEN** the reconcile skips its render and writes no object

### Requirement: An instance identity has one owner
An object MUST NOT apply an identity it does not own while another object in the cluster owns it. It MUST report `Ready=False` with reason `DuplicateOwner`, not stalled, name the other object by kind, namespace and name, record neither identity nor inventory, and retry on the bounded backoff. An object owns an identity when its status records it with inventory entries or an unfinished apply. The check and the first record MUST be one step.

#### Scenario: A second owner
- **GIVEN** a Ready ModuleInstance and a ModulePackage that renders the same identity
- **WHEN** the package is reconciled
- **THEN** it applies nothing and reports `DuplicateOwner`

#### Scenario: The owner goes
- **GIVEN** a refused object
- **WHEN** the owner is deleted with `spec.prune: false`
- **THEN** the next reconcile of the refused object applies, and no object was deleted

#### Scenario: Two start at once
- **WHEN** two objects that render one identity are reconciled at the same time
- **THEN** exactly one applies, and it stays the owner at every later reconcile

### Requirement: Two existing owners take nothing from each other
Where two objects own one identity, both MUST go on as before, the `Ready` message of each MUST name the other, and no prune or deletion cleanup MUST delete an object that another ModuleInstance or ModulePackage lists, whatever its identity, unless that one is being deleted with its own objects, by the settings of its own record and namespace, or the object's adopt annotation names this instance. The check for users of a provider MUST see the whole inventory.

#### Scenario: One of two owners is deleted
- **GIVEN** two owners of one identity that list the same ConfigMap
- **WHEN** one is deleted with `spec.prune: true`
- **THEN** the ConfigMap stays and a `LeftBehind` event is recorded

#### Scenario: The other one is being deleted from a protected namespace
- **GIVEN** two instances in the namespaces `shop` and `lab` that list the same ConfigMap, both with `spec.prune: true`, and `opmodel.dev/prune: "false"` on `shop`
- **WHEN** both are being deleted, and the one in `lab` is cleaned up while the record in `shop` still exists
- **THEN** the ConfigMap stays, because the instance in `shop` keeps its objects

#### Scenario: The namespace of the other one cannot be read
- **WHEN** both are being deleted and the namespace of the other one cannot be read
- **THEN** nothing is deleted and the reconcile is retried

### Requirement: The acknowledgement says that no apply is under way
The `ManagedExternally` acknowledgement MUST carry, in the `observedGeneration` of the `Ready` condition, the generation of the instance it acknowledges. It MUST be written only by a reconcile that starts after every earlier reconcile of the instance has ended. A client that reads it at a generation at or after its change of `spec.owner` MAY take that no apply of the controller is under way or will start.

#### Scenario: A hand-over during an apply
- **WHEN** `spec.owner` is set to `cli` while the controller applies the instance
- **THEN** `Ready` with reason `ManagedExternally` and the new generation appears only after that apply has ended

### Requirement: An app that was not taken over is not Ready
When a reconcile with unchanged digests finds a ModuleInstance that was not taken over, and the API server refuses the dry-run of an object for good (an answer 400, 403, 405, 413 or 422), the controller SHALL set `Ready=False` with reason `NotTakenOver` in that reconcile, and a message that names the object and what was refused. It SHALL apply nothing, SHALL NOT set `Stalled`, and SHALL try again on its backoff.

#### Scenario: The account may only read
- **GIVEN** an app that the cli applied, with a ServiceAccount that may read its objects and not change them
- **WHEN** `spec.owner` changes from `cli` to `controller` and the controller reconciles
- **THEN** `Ready` is `False` with reason `NotTakenOver`, and was never `True` for that generation
- **AND** the message names the ServiceAccount, the object and the missing right, and no object is changed

#### Scenario: The right is given later
- **WHEN** the ServiceAccount then gets the right
- **THEN** the controller takes the app over without any further action, and `Ready` is `True`

#### Scenario: A policy refuses
- **WHEN** an admission policy answers that an object of such an app is invalid
- **THEN** `Ready` is `False` with reason `NotTakenOver`, and the message names the policy

#### Scenario: A failure that passes by itself
- **WHEN** the dry-run of such an app fails with a timeout, a server error or a conflict, or because a webhook does not answer
- **THEN** `Ready` is what it was without this requirement, and not `NotTakenOver`

#### Scenario: Such a failure after a refusal
- **GIVEN** an app that reports `NotTakenOver`
- **WHEN** the next dry-run fails with an error that can pass by itself
- **THEN** `Ready` stays `False` with reason `NotTakenOver` and the same message

#### Scenario: Given to the controller long ago
- **GIVEN** an app that an earlier controller reported as `Ready=True` and never took over, with such a ServiceAccount
- **WHEN** this controller reconciles it
- **THEN** `Ready` is `False` with reason `NotTakenOver`

#### Scenario: An app that the controller runs loses a right
- **GIVEN** an app that the controller took over, with a finished Job that still carries the value of the cli
- **WHEN** its ServiceAccount loses the right to change an object
- **THEN** `Ready` stays `True` and `Drifted` is `Unknown` with reason `DriftCheckForbidden`

#### Scenario: The same with Undo
- **GIVEN** such an app with `spec.rollout.driftCorrection: Undo`
- **WHEN** the controller tries again and again
- **THEN** `Ready` stays `False` with reason `NotTakenOver` until the app is taken over, and nothing is applied

### Requirement: The label of the cli is no hand edit
While a ModuleInstance is not taken over, drift detection SHALL NOT report the managed-by label of the cli on an object as a difference. Every other difference SHALL be reported.

#### Scenario: A policy refuses one object, and nobody edited another one
- **WHEN** an app is not taken over, because a policy answers that one of its objects is invalid
- **THEN** there is no `Drifted`, although the other objects still name the cli

#### Scenario: A hand edit beside it
- **GIVEN** such an app
- **WHEN** somebody changes a field of another object
- **THEN** `Drifted` is `True` with reason `DriftDetected`, and names that field and not the label

### Requirement: The labels say whether an app was taken over
A ModuleInstance was not taken over while an object of its inventory carries the managed-by value of the cli and none carries the one of the controller. Jobs SHALL count for neither, because a finished Job can keep its label for good.

#### Scenario: A webhook writes the value of the cli back
- **GIVEN** an app that the controller runs, and one object of it that a webhook gave the value of the cli again
- **WHEN** the ServiceAccount loses the right to change an object
- **THEN** `Ready` stays `True`
