# ssa-apply Specification

## Purpose

The `internal/apply` package applies rendered resources to the cluster with Server-Side Apply as the `opm-controller` field manager, in Flux's `ApplyAllStaged` stages, and reports how many resources it created, updated and left unchanged.

## Requirements

### Requirement: SSA apply with opm-controller field manager
The `internal/apply` package MUST apply resources using Server-Side Apply with field manager name `opm-controller`.

#### Scenario: Successful apply
- **WHEN** a set of valid Kubernetes resources is applied
- **THEN** the resources exist in the cluster with `opm-controller` as the field manager

#### Scenario: Force enables immutable field recreation
- **WHEN** `force` is true and an object has an immutable field change
- **THEN** the apply succeeds by deleting and recreating the object

#### Scenario: Different field manager can overwrite fields
- **WHEN** another field manager owns a field and a second manager applies a change
- **THEN** the apply succeeds (Flux always applies with ForceOwnership, so SSA ownership conflicts do not surface through this layer)

### Requirement: Staged apply ordering
Resources MUST be applied using Flux's `ApplyAllStaged`. It applies cluster definitions (CRDs, Namespaces, ClusterRoles) first and waits for them to become ready. It then applies class definitions and waits for them, then any custom-stage kinds, then everything else. A CRD is ready once its `Established` condition is True. Discovery of its kind can lag that condition; the requirement "Custom resources wait for discovery of a CRD in the same set" covers that lag.

#### Scenario: CRD applied before custom resource
- **WHEN** the resource set contains both a CRD and an instance of that CRD
- **THEN** the CRD is applied in the cluster definitions stage before the instance in the default stage

#### Scenario: Namespace applied before namespaced resource
- **WHEN** the resource set contains a Namespace and resources in that namespace
- **THEN** the Namespace is applied in the cluster definitions stage before the namespaced resources

### Requirement: Apply result
The `Apply` function MUST return an `ApplyResult` with counts of created, updated, and unchanged resources.

#### Scenario: Mixed result
- **WHEN** applying a set where some resources are new and some already exist unchanged
- **THEN** the `ApplyResult` reflects the correct counts for each category

### Requirement: Custom resources wait for discovery of a CRD in the same set
When a staged apply fails only because the API server does not serve a kind yet, and a `CustomResourceDefinition` in the same resource set defines that kind (or, when discovery reports only the group, a group that a CRD in the set defines), the `internal/apply` package MUST retry the staged apply. A CRD can report `Established` before API discovery serves its kind.

#### Scenario: Discovery serves the new kind late
- **WHEN** the resource set contains a CRD and an instance of it, and API discovery does not serve the instance's kind until some time after the CRD is `Established`, but within the bound
- **THEN** `Apply` succeeds without returning an error
- **AND** the instance exists in the cluster

#### Scenario: Custom resource without its CRD in the set fails at once
- **WHEN** the resource set contains a custom resource whose kind the API server does not serve, and no CRD in the set defines that kind or its group
- **THEN** `Apply` returns the no-match error without waiting for the retry bound

#### Scenario: Discovery never serves the kind
- **WHEN** the resource set contains a CRD and an instance of it, and API discovery does not serve the instance's kind before the bound or the caller's context ends
- **THEN** `Apply` returns an error that wraps the no-match error for that kind
- **AND** the reconcile reports it as `ApplyFailed`, as for any other apply failure

#### Scenario: Other apply errors are not retried
- **WHEN** a staged apply fails with an error that is not a no-match error, even though the set contains a CRD
- **THEN** `Apply` returns that error after one attempt

#### Scenario: An attempt is not bounded by the retry window
- **WHEN** a staged apply attempt, first or retried, runs while the caller's context has no deadline
- **THEN** the context the attempt sees has no deadline either

### Requirement: Apply result counts across a discovery retry
When `Apply` retries a staged apply, the `ApplyResult` MUST count each object by the first attempt that created or configured it, so a retry never reports an object that this call created or configured as unchanged.

#### Scenario: CRD created by the first attempt
- **WHEN** the first attempt creates a CRD and fails on its instance, and the retry sees the CRD unchanged and creates the instance
- **THEN** the `ApplyResult` counts both the CRD and the instance as created

### Requirement: A forced recreate deletes exactly the object that was read
When an apply with `force` deletes an object to create it again, the DELETE MUST carry a precondition on the UID of the live object the apply read. The apply MUST NOT ask an ownership verdict for that delete. A DELETE the API server refuses on the precondition MUST fail the apply, and the object that now holds the name MUST NOT be deleted by that apply. Source: owner decision of 2026-10-08 (the forced recreate carries the UID precondition only).

#### Scenario: The recreated object is the one that was read
- **GIVEN** a live immutable ConfigMap and a resource set that changes its data
- **WHEN** the set is applied with `force` true
- **THEN** the DELETE request names the UID of the ConfigMap that was read
- **AND** the apply succeeds and the ConfigMap has a new UID and the new data

#### Scenario: An object replaced since the read is not deleted
- **GIVEN** the resource manager's client, and an object that was deleted and created again under the same name after it was read
- **WHEN** the client is asked to delete the object that was read
- **THEN** the delete is refused by the API server and the new object still exists
- **AND** the error says that the object was replaced

#### Scenario: A delete of a collection is refused
- **GIVEN** a resource manager built by the apply package
- **WHEN** its client is asked to delete all ConfigMaps of a namespace
- **THEN** the delete is refused and no ConfigMap is deleted

### Requirement: An apply is judged by the ownership verdict before its first write
Before the first write of a reconcile, the controller MUST read every object of the apply list and MUST ask the apply verdict of the library's `opm/k8s/ownership` package for it, with the instance's identity. Source: enhancement 0012 ("The apply guard runs on every apply, refusing foreign objects outside the inventory and any object adopted by another instance; a per-object adopt annotation is its only override").

#### Scenario: A new object is created
- **GIVEN** a render that names a ConfigMap that does not exist
- **WHEN** the controller reconciles
- **THEN** the ConfigMap is created and listed in `status.inventory`

#### Scenario: A foreign object refuses the whole apply
- **GIVEN** a changed render of three objects, and a live ConfigMap with one of their names that carries no OPM label and is not in `status.inventory`
- **WHEN** the controller reconciles
- **THEN** none of the three objects is created or changed
- **AND** the ConfigMap keeps its content, labels and managed fields
- **AND** `status.inventory` and the applied digests keep their values

#### Scenario: Another instance's object refuses the apply
- **GIVEN** a render that names a Namespace that another instance created and that is not in this instance's inventory
- **WHEN** the controller reconciles
- **THEN** nothing is written and the Namespace keeps the other instance's UUID label

#### Scenario: The adopt annotation lets the instance take the object
- **GIVEN** the ConfigMap of the scenario above annotated `opmodel.dev/adopt` with this instance's UUID
- **WHEN** the controller reconciles
- **THEN** every object is applied, the ConfigMap carries this instance's labels and is listed in `status.inventory`

#### Scenario: An object being deleted refuses a changed render
- **GIVEN** an inventoried Deployment with a deletion timestamp and a changed render
- **WHEN** the controller reconciles
- **THEN** nothing is written

#### Scenario: An object adopted by another instance is not applied
- **GIVEN** an inventoried ConfigMap whose `opmodel.dev/adopt` annotation names another instance, and a changed render of that ConfigMap and a Deployment
- **WHEN** the controller reconciles
- **THEN** the Deployment is applied
- **AND** the ConfigMap keeps its content and is not deleted

#### Scenario: The earlier identity is not asked with while a change is not settled
- **GIVEN** an instance whose `status.previousInstanceUUID` is set, and a rendered PersistentVolumeClaim that exists outside the inventory with the earlier identity's UUID label
- **WHEN** the controller reconciles
- **THEN** nothing is written, the claim keeps the earlier identity's label, and `Ready` is `False` with reason `ApplyRefused`
- **AND** the message names the `opmodel.dev/adopt` annotation with the new identity

#### Scenario: An object adopted under the earlier identity is let go at once
- **GIVEN** an inventoried ConfigMap annotated `opmodel.dev/adopt` with the instance's identity, and a change of `spec.module.path` that gives the instance a new identity
- **WHEN** the controller reconciles and renders under the new identity
- **THEN** the ConfigMap is not written and leaves `status.inventory`, and the other objects are applied
- **AND** the ConfigMap is not deleted

#### Scenario: An unreadable object stops the apply
- **GIVEN** an effective ServiceAccount that may patch ConfigMaps and may not get them, and a changed render with a ConfigMap
- **WHEN** the controller reconciles
- **THEN** nothing is written and the object reports `Stalled=True` with reason `ImpersonationFailed`

#### Scenario: A custom resource of a CRD in the same render
- **GIVEN** a first render that holds a CustomResourceDefinition and a custom resource of its kind
- **WHEN** the controller reconciles
- **THEN** the read of the custom resource counts as "does not exist" and both objects are applied

#### Scenario: A package with no recorded identity lets an adopted object go
- **GIVEN** a ModulePackage with an empty `status.instanceUUID`, and an inventoried ConfigMap whose `opmodel.dev/adopt` annotation names another instance
- **WHEN** the controller reconciles and renders
- **THEN** the ConfigMap is not written and leaves `status.inventory`
- **AND** the verdict was asked with the render's identity, never with an empty one

#### Scenario: An empty render with no identity is not failed
- **GIVEN** a new ModuleInstance whose render holds no object, so it carries no identity and none is recorded
- **WHEN** the controller reconciles
- **THEN** `Ready` is `True` and no `ApplyFailed` condition or event appears

#### Scenario: An inventoried object with another instance's UUID label is applied
- **GIVEN** two Ready instances that both list Namespace `shared` in `status.inventory`, where the Namespace carries the first instance's UUID label and no adopt annotation
- **WHEN** the second instance reconciles with a changed render
- **THEN** its render is applied, the Namespace included, and `Ready` is `True`
- **AND** no `ApplyRefused` condition or event appears on either instance

#### Scenario: An inventoried object without OPM labels is applied
- **GIVEN** a Ready instance whose inventoried ConfigMap lost every OPM label
- **WHEN** the instance reconciles with a changed render
- **THEN** the ConfigMap is applied and carries the instance's labels again

#### Scenario: A taken-in object is not recreated
- **GIVEN** an instance with `spec.rollout.forceConflicts: true`, and a live Service outside its inventory that is annotated `opmodel.dev/adopt` with the instance's UUID and whose immutable `spec.clusterIP` differs from the render
- **WHEN** the controller reconciles
- **THEN** nothing is written, the Service keeps its UID, and `Ready` is `False` with reason `ApplyFailed` and a message that names the Service

### Requirement: The discovery retry runs at a fixed interval within a bound
In the retry that the requirement "Custom resources wait for discovery of a CRD in the same set" states, the `internal/apply` package MUST retry at a fixed interval, MUST NOT start a new attempt once a bounded time (10 seconds) has passed since the first retryable failure, and MUST give every attempt the caller's context unchanged.

#### Scenario: The retry interval is fixed and bounded
- **WHEN** a staged apply fails only because the API server does not serve a kind yet and a CRD in the same set defines it
- **THEN** the `internal/apply` package retries at a fixed interval, starts no new attempt once 10 seconds have passed since the first retryable failure, and gives every attempt the caller's context unchanged

### Requirement: The discovery retry covers no other error
When a staged apply fails only because the API server does not serve a kind yet, and a `CustomResourceDefinition` in the same resource set defines that kind (or, when discovery reports only the group, a group that a CRD in the set defines), the `internal/apply` package MUST retry the staged apply. It MUST NOT retry any other error.

#### Scenario: No retry of another error
- **WHEN** a staged apply fails with an error that is not a no-match error
- **THEN** the `internal/apply` package does not retry it

### Requirement: Apply returns the no-match error when the retry ends
In the retry that the requirement "Custom resources wait for discovery of a CRD in the same set" states, the `internal/apply` package MUST retry at a fixed interval, MUST NOT start a new attempt once a bounded time (10 seconds) has passed since the first retryable failure, and MUST give every attempt the caller's context unchanged. When the bound or the caller's context ends while the error is still a no-match, `Apply` MUST return that no-match error, wrapped as any other apply failure is.

#### Scenario: The retry ends on a no-match error
- **WHEN** the bound or the caller's context ends while the error is still a no-match
- **THEN** `Apply` returns that no-match error, wrapped as any other apply failure is

### Requirement: The data deletion option is off at its zero value and has no effect without force
The apply MUST take, beside `force`, an option that allows the deletion of data, and the option MUST be off at its zero value. When `force` is false, the option has no effect.

#### Scenario: The data deletion option is off at its zero value
- **WHEN** the apply is called without setting the option that allows the deletion of data
- **THEN** the option is off

#### Scenario: The option has no effect without force
- **WHEN** `force` is false
- **THEN** the option has no effect

### Requirement: A forced apply with the option off never deletes a PersistentVolumeClaim
The apply MUST take, beside `force`, an option that allows the deletion of data, and the option MUST be off at its zero value. When `force` is true and the option is off, the apply MUST NOT delete a PersistentVolumeClaim of the core API group.

#### Scenario: A forced apply with the option off keeps the claim
- **WHEN** `force` is true and the option is off
- **THEN** the apply does not delete a PersistentVolumeClaim of the core API group

### Requirement: The apply checks every claim of the set before it applies or deletes any object
The apply MUST take, beside `force`, an option that allows the deletion of data, and the option MUST be off at its zero value. When `force` is true and the option is off, the apply MUST NOT delete a PersistentVolumeClaim of the core API group. Before it applies or deletes any object, it MUST check every such claim of the resource set that exists in the cluster.

#### Scenario: Every claim is checked first
- **WHEN** a resource set holds claims that exist in the cluster
- **THEN** the apply checks every such claim before it applies or deletes any object

### Requirement: A claim whose update the API server refuses returns a named error
The apply MUST take, beside `force`, an option that allows the deletion of data. When `force` is true and the option is off, the apply MUST NOT delete a PersistentVolumeClaim of the core API group. When the API server refuses the update of one (the error the forced recreate would answer with a delete), the apply MUST return an error that names the claim's namespace and name, the refused field or fields as the API server reports them, and the API server's message.

#### Scenario: A claim with a changed immutable field is kept
- **GIVEN** a live PersistentVolumeClaim and a resource set that holds the claim with another `storageClassName` and a ConfigMap with new data
- **WHEN** the set is applied with `force` true and the data option off
- **THEN** the apply returns an error that names the claim and the field `spec`
- **AND** the claim has the UID it had, and no deletion timestamp
- **AND** the ConfigMap is unchanged

#### Scenario: A claim that needs no recreate is applied
- **GIVEN** a live claim and a resource set that changes only a label of the claim
- **WHEN** the set is applied with `force` true and the data option off
- **THEN** the apply succeeds and the claim keeps its UID

### Requirement: A refused claim update applies, creates and deletes no object of the set
As listed in requirement "A claim whose update the API server refuses returns a named error": In that case no object of the resource set SHALL be applied, created or deleted.

#### Scenario: No object of the set is written after a refused claim update
- **WHEN** `force` is true, the option is off and the API server refuses the update of a PersistentVolumeClaim of the resource set
- **THEN** no object of the resource set is applied, created or deleted

### Requirement: A claim is recreated when data deletion is allowed
The apply MUST take, beside `force`, an option that allows the deletion of data, and the option MUST be off at its zero value. When the option is on, a forced recreate MUST delete and recreate a claim as it does any other object. A claim that is marked with `opmodel.dev/keep` is the exception (requirement "A forced recreate leaves a marked object in place").

#### Scenario: The claim is recreated when data deletion is allowed
- **GIVEN** the same claim and resource set
- **WHEN** the set is applied with `force` true and the data option on
- **THEN** the apply succeeds and the claim has a new UID and the new `storageClassName`

### Requirement: The forced recreate of every other kind is unchanged
The apply MUST take, beside `force`, an option that allows the deletion of data, and the option MUST be off at its zero value. When `force` is true and the option is off, the apply MUST NOT delete a PersistentVolumeClaim of the core API group. The forced recreate of every other kind MUST delete and recreate an unmarked object as before, with the UID precondition. An object that a takeover answers is not recreated.

#### Scenario: Another kind is recreated as before
- **GIVEN** a live immutable ConfigMap and a resource set that changes its data
- **WHEN** the set is applied with `force` true and the data option off
- **THEN** the apply succeeds and the ConfigMap has a new UID and the new data

### Requirement: The resource manager refuses to delete a core PersistentVolumeClaim outside a data-deleting apply
The resource manager MUST refuse on its own to delete a core PersistentVolumeClaim during an apply that does not allow the deletion of data, so that a claim that changes between the check and the apply is still kept.

#### Scenario: The resource manager refuses a claim delete
- **GIVEN** a resource manager built by the apply package
- **WHEN** its client is asked to delete a core PersistentVolumeClaim outside an apply that allows the deletion of data
- **THEN** the delete is refused and the claim is untouched

### Requirement: The PersistentVolumeClaim rule is checked before the UID precondition
When an apply with `force` deletes an object to create it again, the DELETE MUST carry a precondition on the UID of the live object the apply read. The rule for PersistentVolumeClaims is checked first and is not changed. Source: owner decision of 2026-10-08 (the forced recreate carries the UID precondition only).

#### Scenario: The claim rule comes first
- **WHEN** an apply with `force` meets a PersistentVolumeClaim
- **THEN** the rule for PersistentVolumeClaims is checked first and is not changed

### Requirement: The resource manager client refuses a delete of a collection
The resource manager's client MUST refuse a delete of a collection of objects, whatever the kind, because such a delete cannot name the object that was read. Source: owner decision of 2026-10-08 (the forced recreate carries the UID precondition only).

#### Scenario: The client refuses a collection delete
- **WHEN** the resource manager's client is asked to delete a collection of objects, whatever the kind
- **THEN** it refuses the delete, because such a delete cannot name the object that was read

### Requirement: The staged apply order is never the opposite of the library kind weights
The order in which the staged apply writes two objects of different kinds MUST NOT be the opposite of the order the library's kind weights give them. Source: enhancement 0012 ("Ordering is kind-class order in the Kubernetes tier; no module-internal ordering is planned, and cross-module order belongs to a future Bundle").

#### Scenario: A real staged apply follows the weights
- **WHEN** `Apply` applies a new set that holds a CustomResourceDefinition, a Namespace, a ClusterRole, a class kind, workloads, configuration, a webhook configuration and a custom resource to a real API server
- **THEN** every cluster definition is written before every class kind, and every class kind before every other object
- **AND** the library weight never decreases along the order of the writes

### Requirement: A kind Flux applies first never weighs more than the kind it applies second
When Flux's staged apply, at the version the controller pins, applies an object of kind A before an object of kind B, the library's weight of A, at the version the controller pins, MUST NOT be higher than its weight of B. Source: enhancement 0012 ("Ordering is kind-class order in the Kubernetes tier; no module-internal ordering is planned, and cross-module order belongs to a future Bundle").

#### Scenario: A Flux bump moves a kind
- **WHEN** the Flux pin moves to a version whose reconcile order puts a Deployment before a Service, and the library still weighs a Service below a Deployment
- **THEN** the check fails without any edit to it
- **AND** the failure names the pair Deployment and Service with both weights

#### Scenario: A Flux bump adds a kind to its order
- **WHEN** the Flux pin moves to a version whose reconcile order newly names a kind, at a place that is the opposite of the weight the library's fallback gives that kind
- **THEN** the check fails and names the new kind

#### Scenario: A library bump moves a weight
- **WHEN** the library pin moves to a version that weighs a Deployment below a Service, and Flux still applies a Service before a Deployment
- **THEN** the check fails and names the pair

### Requirement: Flux may refine the library order
The order in which the staged apply writes two objects of different kinds MUST NOT be the opposite of the order the library's kind weights give them. Flux's order MAY refine the library's order: it MAY put two kinds that the library weighs equally in an order of its own. Source: enhancement 0012 ("Ordering is kind-class order in the Kubernetes tier; no module-internal ordering is planned, and cross-module order belongs to a future Bundle").

#### Scenario: Flux orders two kinds of equal weight
- **WHEN** Flux puts two kinds that the library weighs equally in an order of its own
- **THEN** Flux's order refines the library's order

### Requirement: The test suite fails when the pinned versions break the order rule
The order in which the staged apply writes two objects of different kinds MUST NOT be the opposite of the order the library's kind weights give them. The controller's test suite MUST fail when the two pinned versions break this rule. Source: enhancement 0012 ("Ordering is kind-class order in the Kubernetes tier; no module-internal ordering is planned, and cross-module order belongs to a future Bundle").

#### Scenario: The pinned versions agree
- **WHEN** the test suite runs with the Flux version and the library version of `go.mod`
- **THEN** the check finds no pair of kinds in opposite order and passes

### Requirement: The check reads the order from the pinned Flux module
The order in which the staged apply writes two objects of different kinds MUST NOT be the opposite of the order the library's kind weights give them. The controller's test suite MUST fail when the two pinned versions break this rule. The check MUST read Flux's order from the pinned Flux module itself (its stage rules and its sort), not from a copy of Flux's kind list, so that a bump of the Flux pin that moves a kind fails the suite without an edit to the check.
**Source**: enhancement 0012 ("Ordering is kind-class order in the Kubernetes tier; no module-internal ordering is planned, and cross-module order belongs to a future Bundle").

#### Scenario: The check reads the pinned module
- **WHEN** the Flux pin moves a kind
- **THEN** the suite fails without an edit to the check, because the check reads Flux's order from the pinned Flux module itself

### Requirement: The check covers the kinds of both orders and the kinds of another owner
The order in which the staged apply writes two objects of different kinds MUST NOT be the opposite of the order the library's kind weights give them. The controller's test suite MUST fail when the two pinned versions break this rule. The check MUST cover every kind Flux's order names, every kind the library's weight table names, the same kind names in an API group of another owner, a custom kind and a custom kind whose name ends in `Class`.
**Source**: enhancement 0012 ("Ordering is kind-class order in the Kubernetes tier; no module-internal ordering is planned, and cross-module order belongs to a future Bundle").

#### Scenario: The check covers a custom kind whose name ends in Class
- **WHEN** the check runs
- **THEN** it covers every kind Flux's order names, every kind the library's weight table names, the same kind names in an API group of another owner, a custom kind and a custom kind whose name ends in `Class`

### Requirement: The check reports two kinds of equal weight that Flux orders
These cases are not a failure by themselves, and the check MUST report them instead of hiding them: two kinds of equal library weight that Flux orders. Source: enhancement 0012 ("Ordering is kind-class order in the Kubernetes tier; no module-internal ordering is planned, and cross-module order belongs to a future Bundle").

#### Scenario: Flux refines a tie
- **WHEN** the library weighs a ConfigMap and a Secret equally and Flux applies the ConfigMap first
- **THEN** the check does not fail for that pair
- **AND** the check reports how many such pairs it found

### Requirement: The check reports a kind that only one of the two orders names
These cases are not a failure by themselves, and the check MUST report them instead of hiding them: a kind that only one of the two orders names, which is compared by the weight the library's fallback rules give it and by the place Flux's fallback rules give it. Source: enhancement 0012 ("Ordering is kind-class order in the Kubernetes tier; no module-internal ordering is planned, and cross-module order belongs to a future Bundle").

#### Scenario: A kind that only one order names
- **WHEN** a kind is named by the library's weight table and not by Flux's reconcile order, or the other way round, and no pair with it is in opposite order
- **THEN** the check does not fail
- **AND** a kind of Flux's order for which the check has no API group of its own is reported by name

### Requirement: The check reports two objects of the same group and kind
These cases are not a failure by themselves, and the check MUST report them instead of hiding them: two objects of the same group and kind, which neither order separates by kind. Source: enhancement 0012 ("Ordering is kind-class order in the Kubernetes tier; no module-internal ordering is planned, and cross-module order belongs to a future Bundle").

#### Scenario: Two objects of one kind
- **WHEN** two objects have the same group and kind
- **THEN** neither order separates them by kind and the check reports them instead of hiding them

### Requirement: A failure names every pair of kinds in opposite order
A failure MUST name every pair of kinds that the two orders put the opposite way round, with the library weight of each. Source: enhancement 0012 ("Ordering is kind-class order in the Kubernetes tier; no module-internal ordering is planned, and cross-module order belongs to a future Bundle").

#### Scenario: The failure names the pairs and the weights
- **WHEN** the two orders put kinds the opposite way round
- **THEN** a failure names every pair of kinds that the two orders put the opposite way round, with the library weight of each

### Requirement: A failure tells the maintainer what changes
A failure MUST tell the maintainer that the library's weight table is what changes to follow Flux, that the pin bump waits for that library release, and that the check and its list of kinds are not edited to make it pass. Source: enhancement 0012 ("Ordering is kind-class order in the Kubernetes tier; no module-internal ordering is planned, and cross-module order belongs to a future Bundle").

#### Scenario: The failure says what to do
- **WHEN** the check fails
- **THEN** the message says that the library's weight table and the Flux list of the library's own guard change first, that the pin bump waits for that release, and that this check is not edited to pass

### Requirement: The controller asks the apply verdict whether status.inventory lists the object
Before the first write of a reconcile, the controller MUST read every object of the apply list and MUST ask the apply verdict of the library's `opm/k8s/ownership` package for it, with whether `status.inventory` lists the object (matched by group, kind, namespace and name). Source: enhancement 0012 ("The apply guard runs on every apply, refusing foreign objects outside the inventory and any object adopted by another instance; a per-object adopt annotation is its only override").

#### Scenario: The inventory decides the verdict input
- **WHEN** the controller asks the apply verdict for an object
- **THEN** it states whether `status.inventory` lists the object, matched by group, kind, namespace and name

### Requirement: The apply verdict is asked for a ModuleInstance and a ModulePackage, for a changed render and for a restore
Before the first write of a reconcile, the controller MUST read every object of the apply list and MUST ask the apply verdict of the library's `opm/k8s/ownership` package for it. This holds for a ModuleInstance and a ModulePackage, for the apply of a changed render and for a restore. Source: enhancement 0012 ("The apply guard runs on every apply, refusing foreign objects outside the inventory and any object adopted by another instance; a per-object adopt annotation is its only override").

#### Scenario: The verdict is asked on every apply
- **WHEN** the controller applies a changed render or a restore for a ModuleInstance or a ModulePackage
- **THEN** it reads every object of the apply list and asks the apply verdict before the first write

### Requirement: The read is made by the client that applies
The read MUST be made by the client that applies: the impersonated ServiceAccount when one is effective, the controller's own identity otherwise. Source: enhancement 0012 ("The apply guard runs on every apply, refusing foreign objects outside the inventory and any object adopted by another instance; a per-object adopt annotation is its only override").

#### Scenario: The read uses the applying client
- **WHEN** an impersonated ServiceAccount is effective
- **THEN** the read is made by the impersonated ServiceAccount; otherwise it is made by the controller's own identity

### Requirement: The controller sets no install admission input in an apply verdict
The controller MUST NOT set the verdict's install admission input. Source: enhancement 0012 ("The apply guard runs on every apply, refusing foreign objects outside the inventory and any object adopted by another instance; a per-object adopt annotation is its only override").

#### Scenario: The install admission input is not set
- **WHEN** the controller asks the apply verdict
- **THEN** the controller does not set the verdict's install admission input

### Requirement: The identity of the apply verdict is the same for a ModuleInstance and a ModulePackage
The identity the verdict is asked with MUST be the same for a ModuleInstance and a ModulePackage, and requirements "The verdict is asked with the render's or recorded identity", "The verdict identity when none is recorded or a change is unsettled", "The earlier identity of an unsettled change is not asked with", "The verdict is not asked with an empty identity or prune list", "A reconcile with objects and no identity fails", "A reconcile with no objects asks no verdict" are its one definition.
**Source**: enhancement 0012 ("The apply guard runs on every apply, refusing foreign objects outside the inventory and any object adopted by another instance; a per-object adopt annotation is its only override").

#### Scenario: One identity for both kinds
- **WHEN** a ModuleInstance or a ModulePackage reconcile asks the apply verdict
- **THEN** the identity the verdict is asked with is the same for both

### Requirement: The verdict is asked with the render's or recorded identity
The identity the verdict is asked with is the same for a ModuleInstance and a ModulePackage. The controller MUST ask once per object, with the instance's identity: the render's, or the recorded one when the render carries none. Source: enhancement 0012 ("The apply guard runs on every apply, refusing foreign objects outside the inventory and any object adopted by another instance; a per-object adopt annotation is its only override").

#### Scenario: The verdict identity is the render's or the recorded one
- **WHEN** a ModuleInstance or a ModulePackage reconcile asks the apply verdict for an object
- **THEN** the controller asks once per object, with the instance's identity: the render's, or the recorded one when the render carries none

### Requirement: The verdict identity when none is recorded or a change is unsettled
The identity the verdict is asked with is the same for a ModuleInstance and a ModulePackage. The controller MUST ask once per object, with the instance's identity: the render's, or the recorded one when the render carries none. This holds when no identity is recorded yet and while an identity change is not settled.
**Source**: enhancement 0012 ("The apply guard runs on every apply, refusing foreign objects outside the inventory and any object adopted by another instance; a per-object adopt annotation is its only override").

#### Scenario: Verdict identity when none is recorded
- **WHEN** no identity is recorded yet or an identity change is not settled
- **THEN** the controller asks once per object, with the instance's identity: the render's, or the recorded one when the render carries none

### Requirement: The earlier identity of an unsettled change is not asked with
The controller MUST NOT ask with the earlier identity of an unsettled change (`status.previousInstanceUUID`): another record can render that identity, so an object that carries it is not proven to be the instance's own. Source: enhancement 0012 ("The apply guard runs on every apply, refusing foreign objects outside the inventory and any object adopted by another instance; a per-object adopt annotation is its only override").

#### Scenario: No earlier identity while a change is unsettled
- **WHEN** an identity change is not settled
- **THEN** the controller does not ask with the earlier identity of the unsettled change (`status.previousInstanceUUID`)

### Requirement: The verdict is not asked with an empty identity or prune list
The controller MUST NOT ask the apply verdict with an empty identity, and MUST NOT hand it the list the prune judges with, which holds the earlier identity and for a ModulePackage with no recorded identity ends with no identity. Source: enhancement 0012 ("The apply guard runs on every apply, refusing foreign objects outside the inventory and any object adopted by another instance; a per-object adopt annotation is its only override").

#### Scenario: No empty identity and no prune list
- **WHEN** the controller asks the apply verdict
- **THEN** it does not ask with an empty identity and does not hand it the list the prune judges with

### Requirement: A reconcile with objects and no identity fails
A reconcile that has one or more objects to apply and no identity at all MUST fail as a failed apply with nothing written. Source: enhancement 0012 ("The apply guard runs on every apply, refusing foreign objects outside the inventory and any object adopted by another instance; a per-object adopt annotation is its only override").

#### Scenario: Objects to apply and no identity
- **WHEN** a reconcile has one or more objects to apply and no identity at all
- **THEN** it fails as a failed apply with nothing written

### Requirement: A reconcile with no objects asks no verdict
A reconcile whose apply list is empty has no object to judge: it asks no verdict and MUST NOT fail for a missing identity. Source: enhancement 0012 ("The apply guard runs on every apply, refusing foreign objects outside the inventory and any object adopted by another instance; a per-object adopt annotation is its only override").

#### Scenario: Empty apply list
- **WHEN** a reconcile's apply list is empty
- **THEN** it asks no verdict and does not fail for a missing identity

### Requirement: An object refused as terminating stops all writes
When the verdict refuses an object as `terminating`, and the reconcile would write that object or the object exists and is not in `status.inventory`, the controller MUST NOT write anything in that reconcile: it applies no object, stores no identity and prunes nothing. Source: enhancement 0012 ("The apply guard runs on every apply, refusing foreign objects outside the inventory and any object adopted by another instance; a per-object adopt annotation is its only override").

#### Scenario: A terminating object stops all writes
- **WHEN** the verdict refuses an object as `terminating`, and the reconcile would write that object or the object exists and is not in `status.inventory`
- **THEN** the controller writes nothing in that reconcile: it applies no object, stores no identity and prunes nothing

### Requirement: An object refused as foreign-object stops all writes
When the verdict refuses an object as `foreign-object`, and the reconcile would write that object or the object exists and is not in `status.inventory`, the controller MUST NOT write anything in that reconcile: it applies no object, stores no identity and prunes nothing. Source: enhancement 0012 ("The apply guard runs on every apply, refusing foreign objects outside the inventory and any object adopted by another instance; a per-object adopt annotation is its only override").

#### Scenario: A foreign object stops all writes
- **WHEN** the verdict refuses an object as `foreign-object`, and the reconcile would write that object or the object exists and is not in `status.inventory`
- **THEN** the controller writes nothing in that reconcile: it applies no object, stores no identity and prunes nothing

### Requirement: An object refused as other-instance stops all writes
When the verdict refuses an object as `other-instance`, and the reconcile would write that object or the object exists and is not in `status.inventory`, the controller MUST NOT write anything in that reconcile: it applies no object, stores no identity and prunes nothing. Source: enhancement 0012 ("The apply guard runs on every apply, refusing foreign objects outside the inventory and any object adopted by another instance; a per-object adopt annotation is its only override").

#### Scenario: Another instance's object stops all writes
- **WHEN** the verdict refuses an object as `other-instance`, and the reconcile would write that object or the object exists and is not in `status.inventory`
- **THEN** the controller writes nothing in that reconcile: it applies no object, stores no identity and prunes nothing

### Requirement: A refused object is left as it is
When the verdict refuses an object as `terminating`, `foreign-object` or `other-instance`, and the reconcile would write that object or the object exists and is not in `status.inventory`, the refused object MUST be left as it is. Source: enhancement 0012 ("The apply guard runs on every apply, refusing foreign objects outside the inventory and any object adopted by another instance; a per-object adopt annotation is its only override").

#### Scenario: The refused object is untouched
- **WHEN** the verdict refuses an object as `terminating`, `foreign-object` or `other-instance`
- **THEN** the refused object is left as it is

### Requirement: An object adopted elsewhere is not applied and the others are
When the verdict refuses an object as `adopted-elsewhere`, the controller MUST NOT apply that object and MUST apply the other objects. Source: enhancement 0012 ("The apply guard runs on every apply, refusing foreign objects outside the inventory and any object adopted by another instance; a per-object adopt annotation is its only override").

#### Scenario: An adopted-elsewhere object is skipped
- **WHEN** the verdict refuses an object as `adopted-elsewhere`
- **THEN** the controller does not apply that object and applies the other objects

### Requirement: A taken-in object is not deleted and created again
An object that the verdict allows, that exists and that is not in `status.inventory` is taken in. The controller MUST NOT delete and create such an object again in the reconcile that takes it in, also when the object changes between the check and the apply. Source: enhancement 0012 ("The apply guard runs on every apply, refusing foreign objects outside the inventory and any object adopted by another instance; a per-object adopt annotation is its only override").

#### Scenario: A taken-in object keeps its UID
- **WHEN** an object that the verdict allows, that exists and that is not in `status.inventory` is taken in
- **THEN** the controller does not delete and create it again in the reconcile that takes it in

### Requirement: A taken-in object whose update is refused as immutable fails before the first write
An object that the verdict allows, that exists and that is not in `status.inventory` is taken in. With `spec.rollout.forceConflicts`, when the API server refuses its update as immutable, the reconcile MUST fail before its first write, with `Ready=False` and reason `ApplyFailed`. Source: enhancement 0012 ("The apply guard runs on every apply, refusing foreign objects outside the inventory and any object adopted by another instance; a per-object adopt annotation is its only override").

#### Scenario: A taken-in object fails before the first write
- **WHEN** the API server refuses the update of a taken-in object as immutable with `spec.rollout.forceConflicts`
- **THEN** the reconcile fails before its first write, with `Ready=False` and reason `ApplyFailed`

### Requirement: The failure of a taken-in object names the object and the refused fields
An object that the verdict allows, that exists and that is not in `status.inventory` is taken in. With `spec.rollout.forceConflicts`, when the API server refuses its update as immutable, the message MUST name the object and the refused fields. Source: enhancement 0012 ("The apply guard runs on every apply, refusing foreign objects outside the inventory and any object adopted by another instance; a per-object adopt annotation is its only override").

#### Scenario: The message names the object and the fields
- **WHEN** the API server refuses the update of a taken-in object as immutable with `spec.rollout.forceConflicts`
- **THEN** the message names the object and the refused fields

### Requirement: An unreadable object stops the apply
When the read of an object fails for a reason other than that the object does not exist, a reconcile that would write MUST NOT write anything and MUST fail as a failed apply. Source: enhancement 0012 ("The apply guard runs on every apply, refusing foreign objects outside the inventory and any object adopted by another instance; a per-object adopt annotation is its only override").

#### Scenario: An unreadable object writes nothing
- **WHEN** the read of an object fails for a reason other than that the object does not exist
- **THEN** a reconcile that would write does not write anything and fails as a failed apply

### Requirement: An object whose kind a CRD of the same apply list defines counts as an object that does not exist
An object whose kind the API server does not serve yet, while a CustomResourceDefinition of the same apply list defines that kind, SHALL count as an object that does not exist. Source: enhancement 0012 ("The apply guard runs on every apply, refusing foreign objects outside the inventory and any object adopted by another instance; a per-object adopt annotation is its only override").

#### Scenario: A kind a CRD in the list defines counts as absent
- **WHEN** the API server does not serve the kind of an object yet and a CustomResourceDefinition of the same apply list defines that kind
- **THEN** the object counts as an object that does not exist

### Requirement: An entry of an unfinished apply proves nothing by itself
While `status.applyStartedAt` is set, the apply verdict MUST be asked for a live object that no OPM runtime manages as for an object outside the inventory.

#### Scenario: A foreign object takes a name of an unfinished apply
- **GIVEN** an unfinished apply whose inventory names a ConfigMap, and a ConfigMap of that name that someone else created
- **WHEN** the controller reconciles
- **THEN** it refuses the reconcile with `ApplyRefused` and does not write the ConfigMap

### Requirement: A refused object writes nothing
Before its first write an apply MUST send every object as a server-side dry run. When the API server refuses one and no takeover answers that, the reconcile MUST write no object, MUST NOT record the apply and MUST name every refused object. An object that cannot be judged alone MUST NOT stop the apply: a kind the apply defines, a namespace it creates, a webhook without dry run, a missing right where it holds RBAC objects.

#### Scenario: One bad object
- **WHEN** one object of a render is invalid
- **THEN** no other object is changed

### Requirement: No answer writes nothing
When a dry run or the read of a live object gets no verdict (a server error, a throttle, a conflict, a timeout, a broken connection), the reconcile MUST write no object and MUST be retried as a transient failure. A server error for a list entry that the controller can take over, or that another program holds, is a refusal and no missing verdict, except in a render that brings a webhook. What the apply itself refuses before it writes MUST be asked before anything is removed, patched or deleted.

#### Scenario: A webhook is down
- **GIVEN** a render that brings no webhook
- **WHEN** the dry run of one object answers with a server error
- **THEN** no key is removed and no Job is deleted

#### Scenario: The app that brings the webhook
- **GIVEN** a render that holds a webhook configuration, an APIService or a definition with a conversion webhook
- **WHEN** the dry run of an object answers with a server error
- **THEN** the objects are applied one after the other, each with its own removal or deletion right before it, and only those the webhook refuses fail

### Requirement: What an apply cannot remove or keep is handled before it
For every object of the apply list, also an unchanged one, the controller MUST remove the Secret keys that the library names and apply the replica hand-over it returns, as the identity that applies, before the staged apply. The staged apply MUST take over the fields applied by `opm-cli`.

#### Scenario: A removed Secret key
- **WHEN** a key written with `stringData` leaves the render
- **THEN** the key is gone from the Secret and an event names it without its value

### Requirement: A finished task that changed is replaced
When the API server refuses the update of a live batch/v1 Job because a field cannot change, the controller MUST leave it when the task is unchanged, MUST replace it when the task changed, it is Complete or Failed and it is the instance's own, and MUST refuse the apply otherwise. It MUST NOT delete a Job that is taken in or adopted elsewhere. A delete carries UID and resourceVersion preconditions.

#### Scenario: A running task
- **WHEN** a changed Job meets one that still runs
- **THEN** nothing is written and the message says that the task runs

#### Scenario: One change, one replacement
- **WHEN** the same render is reconciled again after a replacement
- **THEN** the Job is not deleted again

### Requirement: An apply never starts a StatefulSet on another disk than the one that holds its data
Before the first write of an apply of a ModuleInstance or ModulePackage whose apply list holds a StatefulSet, the controller MUST judge the disks with the rule of the library (`opm/k8s/disks`). When the rule names a move, the controller MUST write nothing, delete nothing and prune nothing, and MUST leave the inventory and the record of the last apply as they are. No setting of the object lifts the refusal, and it never blocks a deletion.

#### Scenario: A named claim becomes a claim template
- **WHEN** a new version renders a claim template for a volume whose data is on a claim the StatefulSet mounts
- **THEN** `Ready` is `False` with reason `DiskRefused`, and the StatefulSet and the claim are unchanged, also with `spec.rollout.forceConflicts` and `spec.dataPolicy: Delete`

#### Scenario: The disk was moved
- **WHEN** the claim that held the data is gone and the new claim exists
- **THEN** the next reconcile applies the new version

#### Scenario: The way back
- **WHEN** an apply was refused and the earlier version is set again
- **THEN** it is applied

### Requirement: A refusal for a disk is reported as DiskRefused
When the rule for disks names a move, the controller MUST report `Ready=False` with reason `DiskRefused` and the library's message, cut so that the claim names and the docs page stay in. It MUST write one `Warning` event when the reason is new.

#### Scenario: The refusal is repeated
- **WHEN** the next reconcile refuses the same version again
- **THEN** `Ready` keeps the reason `DiskRefused` and no second event is written

### Requirement: The disks are read as the identity that applies
The controller MUST read the live StatefulSets and claims for the rule for disks as the identity that applies. A claim read that is answered Forbidden is given to the rule as unreadable. Any other failed read MUST stop the apply before its first write.

#### Scenario: The claims cannot be read for a moment
- **WHEN** a read of the claims fails with a server error
- **THEN** nothing is written and `Ready` is `False` with reason `ApplyFailed`

### Requirement: A restore of the last applied render is not held by a leftover claim
The controller MUST tell the disk rule whether the render is the one last applied with success. A restore of that render, with no live StatefulSet, MUST go on when the claim the StatefulSet mounts exists. The controller's own role MUST NOT be needed to hold a right on PersistentVolumeClaims: a read that is refused leaves the check with what the live StatefulSet shows.

#### Scenario: A deleted StatefulSet beside a leftover claim
- **WHEN** the StatefulSet of an unchanged ModuleInstance is deleted, its claim exists, and another claim with the instance label is left beside it
- **THEN** the StatefulSet is created again

### Requirement: An apply takes over the list entry that makes the API server refuse it
When the API server refuses objects of an apply before the first write, and each refusal comes from list entries, or fields in them, that `kubectl` or the OPM CLI owns and the render does not have, the controller MUST take over the ownership of exactly these, ask about these objects again, and apply. It MUST do so before it considers `spec.rollout.forceConflicts`. This holds for a ModuleInstance and a ModulePackage. An apply whose dry runs are all accepted MUST send no additional request.

#### Scenario: A port changed with kubectl
- **GIVEN** an app whose Deployment has the port 80 with the name `http`, changed to 8080 with `kubectl edit`
- **WHEN** the next render has the port 9090
- **THEN** the apply succeeds, and 9090 is the only port of that name

#### Scenario: The port of before the change
- **WHEN** the same Deployment is applied with port 80 again
- **THEN** the apply succeeds, and 80 is the only port of that name

#### Scenario: A rollout undone with kubectl
- **WHEN** `kubectl rollout undo` brought an earlier port back, and the next render has another one
- **THEN** the apply succeeds with the port of the render

#### Scenario: The app came from the CLI
- **WHEN** only `opm-cli` owns the port, and the controller applies another one
- **THEN** the apply succeeds with the port of the render

#### Scenario: Other list entries
- **WHEN** `kubectl` changed the port of a Service, pointed a variable to a Secret, or changed the source of a volume, the path of a mount or the kind of a probe
- **THEN** the apply succeeds, and the object has what the render says

#### Scenario: A fixed node port
- **WHEN** `kubectl` changed the port of a Service whose render fixes the node port, and the API server answers with an internal error for the node port that is there twice
- **THEN** the apply succeeds

#### Scenario: What was added by hand beside the entry
- **WHEN** a second port, a variable and a restart were added with `kubectl` beside the changed port
- **THEN** all of them are still there after the apply

#### Scenario: Applied again
- **WHEN** the same render is applied again
- **THEN** the object does not change, and nothing is taken over

#### Scenario: The object is not recreated under force
- **GIVEN** `spec.rollout.forceConflicts` is true
- **WHEN** the port that `kubectl` changed is applied with another number
- **THEN** the Deployment keeps its UID

### Requirement: Nothing is taken over when the apply stops
When one object of the apply stays refused, gets no answer, or may not be written with the rights of the identity that applies, the controller MUST take over nothing and MUST write no object. So it is for a claim or a taken-in object that only `spec.rollout.forceConflicts` would delete, and for an instance that another object owns. In a render that holds RBAC objects a missing right stops nothing, but the denial of a policy MUST. The message MUST name every refused object and the missing right.

#### Scenario: A mistake in another object
- **WHEN** the port of a Deployment can be taken over, and a Service of the same render is invalid
- **THEN** the ownership of the Deployment is as before, no object is written, and the message names both

#### Scenario: A right is missing for another object
- **GIVEN** an identity that may not patch the Service of the render
- **WHEN** the port of the Deployment can be taken over
- **THEN** the ownership of the Deployment is as before, no object is written, and the message names the missing right

#### Scenario: The render brings the missing right
- **GIVEN** a render whose ClusterRole grants the identity that applies the right to write its new Service
- **WHEN** the port of the Deployment can be taken over
- **THEN** it is taken over, the ClusterRole is written, and the apply succeeds as soon as the right holds

#### Scenario: A policy denies another object of a render that brings roles
- **GIVEN** a render that holds RBAC objects, and a policy that denies its new Service
- **WHEN** the port of the Deployment can be taken over
- **THEN** the ownership of the Deployment is as before, no object is written, and the message names the policy

#### Scenario: Another program holds a Service of a render that brings a webhook
- **WHEN** the port of the Deployment can be taken over, and `some-ui` owns the port of a Service with a fixed node port
- **THEN** the ownership of the Deployment is as before, no object is written, and the message names `some-ui`

#### Scenario: Another object owns the instance
- **GIVEN** two ModuleInstances of one identity, of which the first has applied
- **WHEN** the second renders a port that can be taken over
- **THEN** the ownership of the Deployment is as before, the second gets the reason `DuplicateOwner` and no `FieldsTakenBack` event

#### Scenario: A claim that force may not delete
- **GIVEN** `spec.rollout.forceConflicts` is true and `spec.dataPolicy` is not Delete
- **WHEN** the port of a Deployment can be taken over, and the update of a claim of the same render is refused
- **THEN** the ownership of the Deployment is as before, and the reason is `ClaimConflict`

### Requirement: A refusal names the other program that owns the entry
When a program other than `kubectl` and OPM owns the entry in the way, or a field in it, the refusal MUST stay, and its message MUST name the program and the field. That holds also for an internal error; in a render that brings a webhook, and in which nothing has to be taken over, such an object fails alone. The field MUST have the form in which Kubernetes prints it in a conflict. With `spec.rollout.forceConflicts` an unmarked object that is refused as invalid is deleted and created again.

#### Scenario: Another program holds the port
- **WHEN** `some-ui` owns port 8080 with the name `http`, and the render has 9090
- **THEN** the apply is refused, no object is written, and the message names `some-ui` and `.spec.template.spec.containers[name="web"].ports[containerPort=8080,protocol="TCP"]`

#### Scenario: Another program holds a detail of the port
- **WHEN** `kubectl` changed the port to 8080, and `some-ui` then set a host port on it
- **THEN** nothing is taken over, the apply is refused, and the message names `some-ui` and the port

#### Scenario: Another program holds a fixed node port
- **WHEN** `some-ui` owns the port of a Service whose render fixes the node port
- **THEN** the apply is refused, and the message names `some-ui` and the field

#### Scenario: Another program holds a fixed node port in an app that brings a webhook
- **WHEN** the render also holds a webhook configuration
- **THEN** the other objects are applied, and the error of the Service names `some-ui` and the field

#### Scenario: Another program and force
- **GIVEN** `spec.rollout.forceConflicts` is true
- **WHEN** `some-ui` owns the port of a Deployment, or only a host port on it
- **THEN** the Deployment is deleted and created again

### Requirement: A takeover holds only for the object that was read
When another writer changes an object between its read and its takeover, or changes the entry again right after it, the controller MUST read the object and ask about it again, three times at most, and MUST then end the apply as one without an answer.

#### Scenario: Another write in between
- **WHEN** the takeover gets a conflict once
- **THEN** the object is read again and the apply succeeds

#### Scenario: Conflicts without end
- **WHEN** each takeover gets a conflict
- **THEN** the apply stops after the third one, writes no object and is retried

### Requirement: A refusal after a takeover stops the apply
When the API server refuses the object after the takeover for another reason, the apply MUST stop with that reason, also with `spec.rollout.forceConflicts` and in a render that holds RBAC objects. No value of an object has changed then, and no apply is recorded in the status.

#### Scenario: Refused for another reason afterwards
- **WHEN** the takeover succeeds and the API server then refuses the object for another reason
- **THEN** the apply stops with that reason, and `status.applyStartedAt` is not set

### Requirement: A takeover without an answer is named
When the takeover gets no answer, or a conflict, the controller MUST read the object again. When the takeover is stored, the apply MUST go on and the event MUST name what was taken. When that cannot be told after a lost answer, the error MUST name the object, each field and the program that owned it.

#### Scenario: The connection breaks
- **WHEN** the API server stored the takeover and the answer is lost
- **THEN** the apply goes on, and the event names the field and `kubectl-edit`

#### Scenario: The object cannot be read either
- **WHEN** the answer is lost, and so is that of the read after it
- **THEN** the message names the field and `kubectl-edit`, and the next apply succeeds

### Requirement: A takeover that was begun is finished
When the controller is stopped during the takeovers of an apply, it MUST finish the one in hand, MUST log each one that it made, and MUST begin no other.

#### Scenario: The controller is stopped
- **WHEN** the controller is stopped while the first of two objects is taken over
- **THEN** the first takeover is finished and logged, and the ownership of the second object is as before

### Requirement: An apply leaves a mark alone that a user set
When the render does not hold the annotation `opmodel.dev/keep` for an object, and the managed fields of the live object name a manager that is no OPM runtime for it, the controller MUST NOT remove or change the annotation in any reconcile, and MUST NOT take over the field from that manager.

#### Scenario: A mark set with kubectl outlives every reconcile
- **GIVEN** an instance with `spec.prune: true` and an own object that a user marked with `kubectl`, whose module does not set the mark
- **WHEN** the controller reconciles with nothing changed, with a changed setting that changes this object, with a new version of the module, and after a restart, and the instance is then deleted
- **THEN** after each step the object has the mark, the same manager of the mark and the same UID, and after the delete it is still there

### Requirement: A mark does not keep a finished task from running anew
A Job that is finished, is the instance's own and whose task a new render changed MUST be replaced also when it is marked with `opmodel.dev/keep`.

#### Scenario: A marked finished Job whose task changed
- **GIVEN** a finished Job of the instance that is marked `true`
- **WHEN** a render with a changed task of the same name is applied
- **THEN** the Job has a new UID and holds the new task

### Requirement: A forced recreate leaves a marked object in place
An apply with `force` MUST NOT delete an object to create it again when the live object or the rendered one is marked with `opmodel.dev/keep`: the annotation is there and is not `false`. When the check before the first write learns that the API server refuses the update of such an object, the apply MUST be refused there, so no object is applied, created or deleted. This holds for every kind except a batch/v1 Job, for a ModuleInstance and a ModulePackage, and whatever `spec.dataPolicy` says.

#### Scenario: The object in the cluster is marked
- **GIVEN** an own live ConfigMap that is immutable and that a user marked `true`, and a render that changes its data and changes a second ConfigMap
- **WHEN** the controller reconciles with `spec.rollout.forceConflicts: true`
- **THEN** the marked ConfigMap has the same UID and its old data, and the second one is unchanged

#### Scenario: Only the new version brings the mark
- **GIVEN** an own live ConfigMap that is immutable and has no mark, and a render that sets the mark on it and changes its data
- **WHEN** the controller reconciles with `spec.rollout.forceConflicts: true`
- **THEN** the ConfigMap has the same UID and its old data

#### Scenario: A marked claim although data may be deleted
- **GIVEN** a live claim that is marked `true`, and a render that changes its `storageClassName`
- **WHEN** the controller reconciles with `spec.rollout.forceConflicts: true` and `spec.dataPolicy: Delete`
- **THEN** the claim has the same UID, and nothing of the render is applied

#### Scenario: An update that is accepted
- **GIVEN** a live marked ConfigMap that is not immutable, and a render that changes its data
- **WHEN** the controller reconciles with `spec.rollout.forceConflicts: true`
- **THEN** the ConfigMap has the new data and the same UID

#### Scenario: The conflict is resolved
- **GIVEN** an apply that was refused for a marked object
- **WHEN** the mark is set to `false`, or the change is taken back
- **THEN** the next reconcile applies the render and `Ready` is `True`

#### Scenario: Another program holds a list entry of a marked object
- **GIVEN** a Deployment marked `true` whose port `some-ui` changed, and a render with another port
- **WHEN** the controller reconciles with `spec.rollout.forceConflicts: true`
- **THEN** the Deployment has the same UID, nothing is taken over or written, and the message names the mark, `some-ui` and the port

#### Scenario: kubectl changed a port of a marked object
- **GIVEN** a Deployment marked `true` whose port was changed with `kubectl`
- **WHEN** the controller reconciles with `spec.rollout.forceConflicts: true`
- **THEN** the Deployment has the port of the render, the same UID and the mark

### Requirement: The refusal of a marked object names it
When an apply is refused for a marked object, `Ready` MUST be `False` with the reason `ApplyFailed`, not stalled, and be retried as every refused apply is. The message and the `Warning` event with the same reason MUST name the kind, the namespace and the name of every such object, the annotation `opmodel.dev/keep`, and the answer of the API server. When the value of the mark is neither `true` nor `false`, the message MUST name the value.

#### Scenario: The message
- **WHEN** a forced apply is refused for one marked ConfigMap
- **THEN** the message holds `ConfigMap <namespace>/<name>: it is marked with opmodel.dev/keep, so it is not deleted and created again` and the answer of the API server

#### Scenario: A mark with a typing error
- **GIVEN** a live immutable ConfigMap whose annotation `opmodel.dev/keep` is `ture`
- **WHEN** a forced apply would delete it
- **THEN** the ConfigMap has the same UID, and the message names the value `ture`

### Requirement: The resource manager refuses to delete a marked object
The resource manager MUST refuse on its own to delete an object during an apply when the live object it is handed is marked, or when the rendered object of the same group, kind, namespace and name is, so that an object that could not be judged before the first write, or was marked after it, is still kept. The apply MUST then fail with an error that names the object and the mark.

#### Scenario: The mark is set after the check
- **GIVEN** a forced apply that passed the check of an unmarked immutable ConfigMap
- **WHEN** the ConfigMap is marked before the staged apply reaches it
- **THEN** no delete is sent for it, and the apply fails with an error that names it

#### Scenario: An object that could not be judged
- **GIVEN** an app that brings RBAC objects, and an account that may not send the dry run of a marked object before they are applied
- **WHEN** the forced apply reaches the object and the API server refuses its update
- **THEN** no delete is sent for it, and the reconcile reports `ApplyFailed`

### Requirement: The plan of an apply names the keep marks with a wrong value
The check before the first write MUST return every object of the apply list whose `opmodel.dev/keep` value after the apply, or else in the render, is neither `true` nor `false`, with the value as written and whether only the module has it. That MUST include a Job that the apply leaves as it is. The library MUST decide which value is allowed. The check MUST send no further request for it.

#### Scenario: A Job that is left as it is
- **GIVEN** a finished Job marked with the value `ture` whose task did not change and whose update the API server refuses
- **WHEN** the check runs
- **THEN** the plan does not apply the Job and names its mark

#### Scenario: A finished Job that is replaced
- **GIVEN** a finished Job that a user marked with the value `ture`, and a render with a changed task and no mark
- **WHEN** the check runs
- **THEN** the plan replaces the Job and names no mark, because the new Job has none

### Requirement: An apply does not take off a keep mark that a user set by hand
When the render sets `opmodel.dev/keep` to another value than the live object has, and the library says that the live object is marked by hand, the controller MUST leave the annotation out of what it checks and applies, so that the mark stays with its value. A Job that is replaced MUST be created with the rendered value. The controller MUST NOT change the digest of the render or the inventory for it.

#### Scenario: A mark set by hand over the false of the module
- **GIVEN** a ModuleInstance or ModulePackage whose module writes `false` on a ConfigMap, and a user who set `true` with `kubectl annotate --overwrite`
- **WHEN** a changed setting or a new version of the module is applied
- **THEN** the other changes are applied, and the annotation is still `true`

#### Scenario: A wrong value of the module over a mark set by hand
- **GIVEN** an object that a user marked `true` by hand
- **WHEN** a version of the module that writes `False` is applied, and then one that writes `false` or that has no annotation
- **THEN** the annotation is `true` after each apply, and only the user holds it

#### Scenario: A wrong value set by hand under the true of the module
- **GIVEN** an object that a user marked `ture` by hand
- **WHEN** a version that writes `true` is applied
- **THEN** the annotation is still `ture`, and an `InvalidMark` event names it

#### Scenario: A finished Job that is replaced
- **GIVEN** a finished Job that a user marked `ture` by hand, and a render with a changed task and the value `true`
- **WHEN** the render is applied
- **THEN** the new Job has the value `true`

#### Scenario: The object stays when the app goes
- **GIVEN** an object that a user marked `true` by hand under a module that writes `false`, after an apply and a restart of the controller
- **WHEN** the instance is deleted with `spec.prune: true`
- **THEN** the object stays with the UID it had

#### Scenario: A mark that both hold
- **GIVEN** an object that an earlier version of the module marked `true`, and whose managed fields name a user for the annotation too
- **WHEN** a version that writes `false` is applied
- **THEN** the annotation is still `true`

#### Scenario: A wrong value set by hand
- **GIVEN** a module that writes `false` and a user who set `ture` by hand
- **WHEN** a changed render is applied
- **THEN** the annotation is still `ture`, and an `InvalidMark` event names it

#### Scenario: A mark and a takeover in the same apply
- **GIVEN** a Deployment whose port was changed with `kubectl`, and a module that writes `false`
- **WHEN** a user sets `true` before the apply, or between its check and its takeover of the port
- **THEN** the Deployment has the port of the render, and the annotation is still `true`

#### Scenario: A wrong mark that is taken off during the apply
- **GIVEN** a Deployment whose port was changed with `kubectl` and that a user marked `ture`, and a module that writes `true`
- **WHEN** the user takes the mark off between the check of the apply and its takeover of the port
- **THEN** the annotation is `true`

#### Scenario: A forced recreate
- **GIVEN** an instance with `spec.rollout.forceConflicts: true`, a module that writes `false` and a user who set `true` by hand
- **WHEN** the API server refuses the update of the object as immutable
- **THEN** the apply is refused, and the object stays

#### Scenario: A forced recreate after the mark was taken off
- **GIVEN** that instance with a module that writes `true` and a user who set `ture` by hand
- **WHEN** the user takes the mark off between the check and the write, and the API server refuses the update as immutable
- **THEN** the object is not deleted

### Requirement: A new version takes off the keep mark of an earlier version
When only OPM runtimes hold the annotation `opmodel.dev/keep` of the live object, an apply MUST write the rendered value.

#### Scenario: The module turns true to false
- **GIVEN** an object that an earlier version of the module marked `true`, and no mark set by hand
- **WHEN** a version that writes `false` is applied, and the instance is then deleted with `spec.prune: true`
- **THEN** the object is deleted

#### Scenario: A user sets the value that the module already set
- **GIVEN** an object that the module marked `true`, and a user who then ran `kubectl annotate --overwrite` with `true`, which changes nothing, so the managed fields do not name the user
- **WHEN** a version that writes `false`, or that no longer sets the annotation, is applied
- **THEN** the mark is gone

### Requirement: An apply without the live object leaves a false keep mark out
When the controller could not read the live object and the apply goes on, it MUST leave an `opmodel.dev/keep` of `false` out of what it applies, and MUST apply any other value. An object that does not exist MUST be created with the rendered value.

#### Scenario: An object that cannot be read
- **GIVEN** an app that brings a webhook, an object of it that is marked by hand and whose read answers with a server error, and a module that writes `false`
- **WHEN** the apply goes on
- **THEN** the mark is still there

#### Scenario: A new object
- **GIVEN** a module that writes `false` on an object that does not exist
- **WHEN** the render is applied
- **THEN** the object is created with the value `false`

### Requirement: An apply leaves the fields alone that an object names
When an object exists and the annotation `opmodel.dev/unmanaged-fields` counts for it, an apply of a ModuleInstance or a ModulePackage SHALL keep the value that each named field has in the cluster, and SHALL apply the rest of the render. What a line names, and whether the annotation of the render or of the live object counts, is the answer of the library (`fieldowner.KeepUnmanaged`). The controller MUST NOT write or remove the annotation where the render does not set it.

#### Scenario: A new version with a field held by hand
- **GIVEN** a ModuleInstance whose Deployment was scaled to 5 and annotated with `.spec.replicas` by `kubectl`
- **WHEN** a new version with another image and 3 replicas is applied
- **THEN** the Deployment has the new image, 5 replicas and the annotation

#### Scenario: Another program holds the field
- **GIVEN** a program that applies `.spec.replicas: 5` and the annotation with a server-side apply
- **WHEN** the controller applied a new version
- **THEN** the next apply of that program, without force, meets no conflict, and the count is 5

#### Scenario: The module names the field
- **WHEN** the module sets the annotation on its Deployment and the count was changed in the cluster
- **THEN** a new version leaves the count as it is

#### Scenario: The annotation goes away
- **GIVEN** the Deployment of the first scenario
- **WHEN** the annotation is removed and a new version is applied
- **THEN** it has 3 replicas

#### Scenario: A ModulePackage
- **WHEN** the package sets the annotation on an object and the named field was changed in the cluster
- **THEN** a new version of the package leaves it as it is

### Requirement: A refusal points to the fields that were kept
When the API server refuses an object as invalid and the apply kept live values in it, the message SHALL say that the object names fields in `opmodel.dev/unmanaged-fields`.

#### Scenario: A port that was changed by hand
- **GIVEN** a Service whose port was changed from 80 to 8080 by hand, and that names the entry of port 8080
- **WHEN** a new version is applied, which brings port 80 under the same name
- **THEN** `ApplyFailed` gives the refusal and names the annotation
- **AND** with `.spec.ports` in the annotation the version is applied and the port stays 8080

### Requirement: The questions before an apply are about the object that is applied
Every question that the controller asks before an apply, also the one about the disks of a StatefulSet, SHALL be about the object with the values that are kept.

#### Scenario: A volume moved by hand
- **GIVEN** a StatefulSet that was moved to another claim by hand and names that field of its volume
- **WHEN** a new version is applied
- **THEN** it is not refused with `DiskRefused`, and the StatefulSet keeps that claim

### Requirement: An object that is made anew gets every value of the render
The controller SHALL create an object that does not exist from the render, also when the render names fields in the annotation. This holds for a deleted object, for one that `spec.rollout.forceConflicts` deletes and creates, and for a replaced Job.

#### Scenario: The object was deleted
- **GIVEN** a Deployment whose count is named by the module and was changed to 5
- **WHEN** it is deleted and created again
- **THEN** it has the 3 replicas of the module

### Requirement: A value written during an apply is not put back
What is applied for an object with named fields SHALL carry the `resourceVersion` of the object whose values it holds. After a conflict the controller SHALL read the object, ask again and apply, at most five times.

#### Scenario: A write between the read and the apply
- **GIVEN** a Deployment that names `.spec.replicas`
- **WHEN** another program changes the count after the controller read the object and before it applies
- **THEN** the count of that program is there after the apply, and the apply succeeded
