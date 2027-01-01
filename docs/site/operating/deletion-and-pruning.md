---
title: "Deletion and pruning"
description: "What happens to an instance's resources when it is deleted, and why the default keeps them."
type: explanation
weight: 30
---

<!-- Reads as "About deletion and pruning". This is the page that documents the deletion hazard at its current behaviour, not at any intended behaviour. It covers two events: deleting an instance, and pruning, meaning deleting what a new render no longer produces. Each is covered for both managers. No steps: those are in "Delete an instance safely". Voice: candid, since this is the one place where following a happy path can destroy or strand state.

All three hazard facts still hold in code today:
(1) `spec.prune` has no CRD default, so the controller's finalizer orphans by default.
(2) A CLI-managed ModuleInstance carries no finalizer, so deleting it with kubectl removes the only inventory record and leaves everything running.
(3) The CLI and controller delete paths differ in what gets removed.
Describe what exists only. Enhancement 0012 is a draft: never present its proposals (a shared hold, a changed default) as coming.

Check against: opm-controller/api/v1alpha1/moduleinstance_types.go, opm-controller/internal/reconcile/moduleinstance.go, opm-controller/internal/apply/prune.go, cli/internal/cmd/instance/delete.go, cli/internal/kubernetes/delete.go, cli/internal/inventory/stale.go 
Kubernetes comparison, only if it helps: weave it into the sentence that introduces the concept, or into How it works, never as a section of its own. Researched candidate: Nearest ideas: ownerReferences with the garbage collector (delete the owner and the dependents go), and a finalizer that runs cleanup before its object disappears.

Where the comparison stops: neither the CLI nor the controller sets ownerReferences on anything they apply, so the garbage collector never cascades from a ModuleInstance. The only link from an instance to its resources is the list in the ModuleInstance's `status.inventory`. The labels `module-instance.opmodel.dev/name` and `module-instance.opmodel.dev/uuid` identify resources for display and safety checks, but never decide what gets deleted. The controller's finalizer deletes only when `spec.prune` is true, and leaving the field out means false.

Check against: opm-controller/adr/002-authoritative-inventory-model.md, opm-controller/internal/reconcile/moduleinstance.go, cli/internal/workflow/apply/apply.go, core/src/module_instance.cue -->

## How it works

<!-- Plain words and one diagram. Suggested diagram: two lanes, "CLI-managed" and "controller-managed", from "delete requested" to "what is left running", with the decision points owner, `spec.prune`, and kind is Namespace or CRD.

Check against: cli/internal/cmd/instance/delete.go, opm-controller/internal/reconcile/moduleinstance.go, opm-controller/internal/apply/prune.go -->

### The inventory is the only record

<!-- `status.inventory` on the ModuleInstance holds one entry per applied object: group, kind, namespace, name, `v` (API version) and component, plus revision, digest and count. Both managers write the same shape. The CLI writes it after each successful apply. The controller adds what it is about to apply before the first write, and makes the list the render after a fully successful reconcile. Every delete and prune reads this list and nothing else.

Check against: opm-controller/api/v1alpha1/common_types.go, opm-controller/adr/002-authoritative-inventory-model.md, cli/internal/workflow/apply/apply.go -->

### Deleting a CLI-managed instance

<!-- `opm instance delete` GETs every inventory entry, deletes the live ones as the user, highest apply weight first, with foreground propagation, and deletes the ModuleInstance last, only when every resource delete succeeded. The controller ignores these instances entirely: no render, apply, prune or finalizer. It only sets Ready=Unknown with reason ManagedExternally. So `kubectl delete moduleinstance` completes at once and leaves every resource running with no record. One exception to "no finalizer": an instance the controller managed before `spec.owner` was set to `cli` still carries `opmodel.dev/cleanup`. The controller removes it when that instance is deleted, and prunes nothing, so this delete completes too. After that, `opm instance delete` answers `instance "<name>" not found`.

Check against: cli/internal/cmd/instance/delete.go, cli/internal/kubernetes/delete.go, cli/internal/workflow/query/status.go, opm-controller/internal/reconcile/moduleinstance.go -->

### Deleting a controller-managed instance

<!-- The controller adds the finalizer `opmodel.dev/cleanup` on the first reconcile. On delete it reads `spec.prune`. If false, or unset, it logs "Prune disabled, orphaning managed resources on deletion" and removes the finalizer, and everything keeps running. If true, it prunes every inventory entry as the impersonated ServiceAccount (`spec.serviceAccountName`, else the manager's `--default-service-account`, else its own identity). It skips Namespaces and CRDs (matched on group and kind), and leaves every live object the library's delete verdict skips: not labelled as OPM-managed, labelled with another instance's UUID (it accepts `status.instanceUUID` and `status.previousInstanceUUID`; a ModulePackage with no `status.instanceUUID` yet compares no UUID label), or annotated `opmodel.dev/adopt` for another instance. It emits one LeftBehind event for what it left, and every DELETE carries the UID of the object it read. It keeps every PersistentVolumeClaim unless `spec.dataPolicy` is `Delete`, emits one Normal event with reason ClaimsKept that names them, and still removes the finalizer: a kept claim is not a failure. It keeps the finalizer on any failure, and after the deletes until the deleted objects are gone (the visible section "The controller waits until the deleted resources are gone"). A missing ServiceAccount stalls the delete with reason DeletionSAMissing until the ServiceAccount returns, prune is set to false, or `opm.dev/force-delete-orphan: "true"` is annotated. On a ModuleInstance each of the three takes effect within seconds: the controller watches ServiceAccounts and that annotation. The trigger is the creation of the ServiceAccount, so restore its RBAC first and the ServiceAccount last. In the other order the prune is forbidden, the reason becomes ImpersonationFailed and the next attempt is up to 30 minutes later. A ModulePackage reacts to `spec.prune` at once and to the other two at its next recheck, up to 30 minutes later. Restoring only the ServiceAccount's RBAC (reason ImpersonationFailed) also waits for the recheck on both kinds. `opm instance delete` on such an instance only deletes the ModuleInstance and waits. ModulePackage follows the same path with the same finalizer name.

Check against: opm-controller/internal/reconcile/moduleinstance.go, opm-controller/internal/reconcile/modulepackage.go, opm-controller/internal/apply/prune.go, opm-controller/openspec/specs/finalizer-and-deletion/spec.md, cli/internal/cmd/instance/delete.go -->

### What decides whether the controller deletes

`spec.prune` of the app, the annotation `opmodel.dev/prune` on its namespace and the parameter `--default-prune` of the controller decide together, and a "no" wins wherever it is set. When none of them says something, the controller deletes nothing. `status.prune` of each ModuleInstance and ModulePackage says which answer counts and what decided it. [Suspend or protect a namespace](/docs/operating/suspend-or-protect-a-namespace/) has the whole table. Where this page says that `spec.prune` is true or is not, it means that answer.

<!-- Check against: opm-controller/internal/reconcile/prunedecision.go -->

### The controller waits until the deleted resources are gone

When `spec.prune` is true, the controller deletes the resources of a deleted ModuleInstance or ModulePackage through one deletion plan, the same plan the CLI uses:

- **Order.** Resources are deleted by kind, workloads before the configuration and the RBAC they use. The order of `status.inventory` plays no part.
- **Foreground.** Every delete uses foreground propagation: Kubernetes keeps the deleted resource, in `Terminating`, until its dependents are gone. A deleted Deployment stays visible until its Pods have stopped.

A prune on update deletes in the same way.

After the controller sent the deletes, it keeps its finalizer on the ModuleInstance until every resource it deleted is gone. The instance stays in `Terminating` meanwhile, and its `Ready` condition says why:

```text
Ready=False  DeletionInProgress  Every delete was sent; waiting for 1 object(s) to be gone: Deployment/media/jellyfin (waits for its dependents to be deleted).
```

The controller does not block while it waits. It looks again after 1 second, then less often, at most 60 seconds apart, and each time it reads every resource of the inventory again. A delete therefore takes at least about a second, also for an instance of ConfigMaps only, and `kubectl delete moduleinstance` returns later than it did. A prune on update does not wait: the stale resource leaves the inventory when its delete is accepted.

A kept PersistentVolumeClaim, a resource the controller leaves behind and a resource that was already gone are not waited for.

When a resource has been terminating for more than 10 minutes, the reason becomes `DeletionBlocked` with `Stalled=True`, and the controller writes one `Warning` event. The message names each resource and what holds it, at most ten resources and three finalizers each:

```text
Ready=False  DeletionBlocked  1 deleted object(s) are still terminating after more than 10m0s: ConfigMap/media/settings (finalizers: example.com/hold). Ways out: (1) remove what holds each object: delete the dependent that cannot stop, or fix or remove the controller that owns the named finalizer; (2) set spec.prune=false on this object to remove its finalizer and leave the objects as they are. The annotation opm.dev/force-delete-orphan does not release this wait.
```

A blocked delete never times out. The controller keeps checking once a minute, and the instance goes when the resource goes or when you set `spec.prune` to false. [Delete an instance safely](/docs/operating/delete-an-instance-safely/) has the steps.

The controller deletes and reads as the instance's ServiceAccount. What happens when that identity goes away depends on when:

- **Before any delete is sent**, or before every delete was sent: the delete stalls with the reason `DeletionSAMissing` or `ImpersonationFailed`, as described above. Deleting a file that lists the ServiceAccount before the instance with one `kubectl delete -f` ends there, because kubectl deletes the ServiceAccount first.
- **The ServiceAccount is deleted while the controller only waits** (the reason is `DeletionInProgress` or `DeletionBlocked`): the controller can no longer check the resources and lets the instance go, with a `DeletionUnconfirmed` event. This is the only case in which a waiting delete is released without a check.
- **The ServiceAccount stays and its rights go** while the controller waits, for example its RoleBinding is deleted: the controller does not let go. Its requests are refused, it keeps its finalizer and the reason, says in the message which request failed and why, and tries again. Once the delete is 10 minutes old, the reason is `DeletionBlocked`. Restore the rights, delete the ServiceAccount, or set `spec.prune` to false. The same holds for any other answer the controller gets in place of a result: a server error, a timeout, a throttled or unauthorized request.

The event of a released delete:

```text
Warning  DeletionUnconfirmed  Removed the cleanup finalizer without confirming that 3 object(s) are gone: ServiceAccount "media/jellyfin-deploy" is missing. Every delete was sent before; the objects may still exist. Check the namespace for leftovers.
```

The controller never reads or deletes with its own identity in place of the ServiceAccount. It remembers that every delete was sent through the `Ready` reason of the deleting instance, and it keeps no other record.

One more case needs no ServiceAccount: an inventory that holds only PersistentVolumeClaims that `spec.dataPolicy` keeps. The cleanup would delete nothing, so the controller removes its finalizer even when the ServiceAccount is missing. It cannot read the claims then, so it writes a `DeletionUnconfirmed` event in place of the `ClaimsKept` event.

> [!WARNING]
> **Deletes changed**
>
> Earlier controller releases sent each delete with the default propagation of its kind, in inventory order, and removed the finalizer as soon as the deletes were accepted. What you notice now: a deleted resource with dependents stays `Terminating` until they are gone; a ModuleInstance or ModulePackage with `spec.prune: true` stays `Terminating` until its resources are gone, at least about a second; a resource that cannot terminate holds the instance, and after 10 minutes the reason is `DeletionBlocked`; an instance whose inventory holds only kept PersistentVolumeClaims is deleted even when its ServiceAccount is missing, where it stalled with `DeletionSAMissing` before. No field, flag or RBAC rule changed.

<!-- Check against: opm-controller/internal/reconcile/deletion.go, opm-controller/internal/apply/deletion.go, opm-controller/internal/status/deletion.go, opm-controller/openspec/specs/finalizer-and-deletion/spec.md, library/opm/k8s/lifecycle -->

### When an apply fails halfway

Before its first write the controller records the apply in the status of the ModuleInstance or ModulePackage: it sets `status.applyStartedAt` and adds every object it is about to apply to `status.inventory`. When the apply and the prune have succeeded, the inventory is the render again and `status.applyStartedAt` is gone.

While `status.applyStartedAt` is set, the apply is not finished, and two things hold:

- **The controller applies the whole render at every attempt.** This also holds when you go back to the last version that worked, so the cluster ends with that version and not with a mix of both.
- **The inventory lists what can exist.** After a failed attempt the controller removes the objects that do not exist. So a delete with `spec.prune: true`, and the prune of the next successful apply, also remove what a failed version created.

If the controller is stopped during an apply, the record stays and the next attempt applies everything. Until then the inventory can name an object that was never created. An entry of an unfinished apply does not let the controller write over an object that OPM does not manage, or that another instance holds. An object that you handed to the instance with `opmodel.dev/adopt` is listed only after an apply of it succeeded: if that apply fails and you delete the instance, the object stays.

A Job is a task that runs once. `status.tasks` records what was applied of each one. A finished Job that the cluster removed, because it sets `ttlSecondsAfterFinished`, is not created again while its record is the same, also when the whole render is applied again. A Job without a record is left out when the render is the one last applied.

### PersistentVolumeClaims are kept

The controller does not delete a PersistentVolumeClaim when it prunes or when an instance is deleted, because deleting a claim deletes the data on its volume. With `spec.prune: true`, a claim that a new render no longer produces stays in the cluster, and deleting the ModuleInstance or ModulePackage leaves its claims in place. Everything else is pruned and deleted as before.

A kept claim is not an error. The object stays `Ready`, a delete completes, and the controller emits one `Normal` event with the reason `ClaimsKept` that names the claims:

```text
Normal  ClaimsKept  Kept 1 PersistentVolumeClaim(s) and the data on them: media/config. They are no longer tracked. Delete one with: kubectl delete pvc <name> -n <namespace>. To let the controller delete claims from now on, set spec.dataPolicy to Delete.
```

After that, nothing tracks the claim. A stale claim leaves `status.inventory` with the other stale entries, and a deleted instance has no inventory. The event names the claim, `kubectl get pvc -n <namespace>` lists it, and `kubectl delete pvc` removes it. The claim keeps its labels. If a later render of the same instance produces a claim of the same name, the controller takes the claim back.

To have the controller delete claims, set `spec.dataPolicy: Delete` on the ModuleInstance or ModulePackage. It applies from then on: it does not reach a claim that was kept earlier. Without `spec.prune` it has no effect on pruning and deletion, because then the controller prunes nothing.

The same policy covers a forced recreate. With `spec.rollout.forceConflicts: true`, the controller deletes and creates again an object whose update the API server refuses. It does not do that to a PersistentVolumeClaim, nor to an object that is refused only for a list entry of `kubectl` or the CLI ([Ownership on apply](/docs/operating/ownership-on-apply/)). When a new render changes a field of a live claim that Kubernetes does not let change, such as `storageClassName` or `accessModes`, the controller leaves the claim as it is and applies nothing of that render. The object reports `Ready=False` with the reason `ClaimConflict`, and one `Warning` event with the same reason names the claim and the refused field:

```text
Warning  ClaimConflict  PersistentVolumeClaim media/config: the API server refused the update of spec (PersistentVolumeClaim "config" is invalid: spec: Forbidden: spec is immutable after creation except resources.requests and volumeAttributesClassName for bound claims). Nothing was applied. The claim and its data are kept. Revert the change, or move the data and delete the claim yourself, or set spec.dataPolicy to Delete to let the controller delete and recreate the claim.
```

Nothing is applied because the rest of the render belongs to the new claim: a workload of the new version on the claim of the old one is a state the module never rendered. The controller tries again on its backoff, at most five minutes apart, so the conflict clears soon after you resolve it. There are three ways to resolve it:

- Revert the change, so that the render fits the claim again.
- Move the data, delete the claim yourself, and let the controller create the new one.
- Set `spec.dataPolicy: Delete`. The controller then deletes the claim and creates it again, and the data on the volume goes under the reclaim policy of the volume. For this path the field does not need `spec.prune`.

A claim that is marked with `opmodel.dev/keep` is kept also with `Delete`, and the reason is then `ApplyFailed`. See [Mark an object so that it stays](#mark-an-object-so-that-it-stays).

Without `forceConflicts` nothing changes: the apply fails with the reason `ApplyFailed` and the claim stays.

#### A stateful app is not started on an empty disk

An apply that would make a StatefulSet use another claim than the one that holds its data is refused before anything is written. This happens when a new version of a module changes how the disk is made, for example from a claim that the module renders to a claim template, or back. The object reports `Ready=False` with the reason `DiskRefused`, one `Warning` event has the same reason, and nothing is applied, deleted or pruned. No setting lifts it: not `spec.rollout.forceConflicts` and not `spec.dataPolicy`. The delete of the instance is not affected.

The message names the app, the volume, the claim that holds the data and the claim that the new version would use. There are three ways out:

- Move the disk to the new claim: see the page "Move to catalog 5".
- When you copied the data to the new claim yourself, take the label `module-instance.opmodel.dev/name` from the old claim. The old claim then stays in the cluster.
- When the data is not needed, delete the old claim. The message ends with the command.

The controller tries again on its backoff, at most five minutes apart. To go back to the version that used the old claim, set that version again. A StatefulSet of the version applied last that somebody deleted is created again when the claim it mounts exists, also with another claim left beside it.

The controller reads the claims as the identity that applies. A ServiceAccount with no right on claims keeps working: the check then sees only what the StatefulSet in the cluster shows, and a refusal names the missing right. The role of the controller itself holds no right on claims. An administrator who gave the controller the rights to apply instances without a ServiceAccount can add `get` and `list` on `persistentvolumeclaims`; without it the check goes on with what the StatefulSet shows.

#### A claim you released is never deleted

A claim of the inventory that lost the label `module-instance.opmodel.dev/name` is no longer the instance's. The controller does not prune it, does not delete it with the instance and does not recreate it, whatever `spec.dataPolicy` says. A prune or a delete names it in a `LeftBehind` event. A forced recreate that would need to delete it reports `ClaimConflict` and applies nothing.

A released claim that the module still renders gets its label back with the next apply, and is then the instance's again. To keep such a claim, take the label when the module no longer renders it, or set `spec.dataPolicy` to `Keep`.

Four things are not covered:

- **Claims that a StatefulSet creates.** A StatefulSet creates one claim per replica from its `volumeClaimTemplates`. They are in no inventory, so the controller never deletes them, with or without `spec.dataPolicy: Delete`. Kubernetes keeps them when the StatefulSet is deleted, unless the StatefulSet sets `persistentVolumeClaimRetentionPolicy`.
- **Other storage kinds.** Only a `PersistentVolumeClaim` of the core API group is kept.
- **A claim that names a deleted resource as its owner.** The controller sends no delete for a kept claim. But a claim whose `metadata.ownerReferences` names a resource the controller deletes, for example a Deployment of the same instance, is deleted by the Kubernetes garbage collector together with that owner. The `ClaimsKept` event still names it. OPM does not use owner references to track what an instance owns, so this happens only when a module renders such a reference or something else adds one.
- **CLI-managed instances.** The controller does not touch them. The CLI keeps claims too, and its switch is the flag `--delete-data`. One difference remains: after a prune that kept a claim, the CLI still lists the claim in the inventory and the controller does not.

> [!WARNING]
> **The default changed**
>
> Earlier controller releases deleted a tracked PersistentVolumeClaim under `spec.prune: true`, on prune and on delete, and recreated one under `spec.rollout.forceConflicts: true`. An instance that relies on either must now set `spec.dataPolicy: Delete`.

<!-- Check against: opm-controller/internal/apply/prune.go, opm-controller/internal/apply/claims.go, opm-controller/internal/apply/apply.go, opm-controller/internal/status/claims.go, opm-controller/api/v1alpha1/common_types.go, opm-controller/adr/020-data-claims-kept-by-default.md, cli/docs/site/diagnostics/kept-volume-claims.md -->

### Objects the controller leaves behind

Before the controller deletes an object, in a prune or when an instance is deleted, it reads the live object and decides whether the object is the instance's own. The controller leaves an object in the cluster in five cases:

- The object is a Namespace or a CustomResourceDefinition. The controller never deletes these two kinds.
- The object does not carry an OPM `app.kubernetes.io/managed-by` label. Something else manages it.
- The object carries the `module-instance.opmodel.dev/uuid` label of another instance. One exception: a ModulePackage that has no `status.instanceUUID` yet compares no UUID label. That is a package last reconciled by a controller release older than the field: its first prune after the upgrade, and its deletion before its first render under the new release. It then deletes every object of its inventory that is managed by OPM and carries no `opmodel.dev/adopt` annotation, as that older release did.
- The object carries an `opmodel.dev/adopt` annotation that names another instance. That instance is taking the object over, so the controller never deletes it, also when the labels still name the instance that held it.
- The object is the instance's own and carries the annotation `opmodel.dev/keep`. See the next section.

An object that is left behind is not an error. The object stays `Ready`, a delete completes, and the object leaves `status.inventory`, so nothing tracks it afterwards. The controller emits one event with the reason `LeftBehind` that names each object and says why it was left. The event is `Normal` when only Namespaces, CustomResourceDefinitions or marked objects were left, and `Warning` when at least one object was left because of who owns it:

```text
Warning  LeftBehind  Left 2 object(s) in the cluster: ConfigMap/media/shared is being adopted by module instance 6f1c0a52-8f0e-5a0b-9d53-0c0a4f5f2b11, not this one; left in place; Namespace/media is a Namespace, which OPM never deletes; left in place.
```

The event names at most ten objects and then gives the number of the rest. What to do depends on the reason:

- A Namespace or a CustomResourceDefinition: delete it yourself when nothing else uses it.
- A marked object: nothing, it stayed on purpose. When you no longer need it, delete it yourself.
- An object that is not managed by OPM, or that belongs to another instance: check who created it. The controller did not create it under this instance, or its labels were changed since.
- An object that another instance is adopting: nothing, when the hand-over is intended. To give the object back, set the annotation to the UUID of the instance that held it, or remove the annotation while that instance still lists the object.

The same rule guards every apply: the controller refuses to write over an object the instance does not hold. See [Ownership on apply](/docs/operating/ownership-on-apply/).

Every delete the controller sends names the object it read. If the object was deleted and created again in between, the API server refuses the delete, the prune fails with the reason `PruneFailed` or the deletion waits, and the next attempt reads the new object and decides again.

### Mark an object so that it stays

To keep one object when its app is deleted, set the annotation `opmodel.dev/keep` on it:

```sh
kubectl annotate clusters.postgresql.cnpg.io guestbook-db -n club opmodel.dev/keep=true
```

From then on the controller does not delete the object: not with the ModuleInstance or ModulePackage, and not when a new version no longer has it. The mark counts more than `spec.prune: true` and than `opmodel.dev/prune: "true"` on the namespace, and on a PersistentVolumeClaim more than `spec.dataPolicy: Delete`. It works for every kind, except for a `TransformerRegistration` in a namespace that is deleted. A module author can write the same annotation into the module. Mark the objects themselves: a mark on the ModuleInstance or ModulePackage does nothing.

A mark that you set with `kubectl` stays on the object when the controller applies a new version or a changed setting. It also stays when the module itself writes another value, such as `opmodel.dev/keep: "false"`: only you take it off again, with `kubectl annotate <object> opmodel.dev/keep-`. Where the module writes the annotation, add `--overwrite` to the first command. A `true` that came from the module goes when a new version says `false`.

One case differs. When the module already marks the object `true` and you set `true` too, `kubectl` changes nothing, and Kubernetes does not record that you want the mark. A later version that says `false`, or no longer sets the mark, then takes it off. To hold the mark yourself, take it off and set it again. Do not set a mark, or take one off, while the controller applies a new version that writes the annotation: that apply does not always see your change. A mark that you set at the moment in which the controller deletes the object comes too late. Look at the object afterwards.

The controller reports what stayed in one `Normal` event:

```text
Normal  LeftBehind  Left 1 object(s) in the cluster: Cluster/club/guestbook-db is marked with opmodel.dev/keep; left in place.
```

The event names at most ten objects, and Kubernetes keeps events for a short time only. To find the objects later, ask for the kinds that you marked with the label of the app:

```sh
kubectl get secrets,configmaps,persistentvolumeclaims -n club -l module-instance.opmodel.dev/name=guestbook
```

After that, nothing tracks the object. The controller does not delete it later, also not when you take the mark off. When you install the same module again, with the same name in the same namespace, the controller takes the object back. An instance with another name, namespace or module path that renders the same object is refused, until you hand the object over or delete it: see [Ownership on apply](/docs/operating/ownership-on-apply/#the-refusals-and-the-way-out).

Only `true` and `false` are allowed, in small letters, and `false` is the same as no mark. An object with any other value is kept, and nothing stops because of it. At each apply, prune and delete that meets such a value, the controller names the object and the value in a `Warning` event:

```text
Warning  InvalidMark  The annotation opmodel.dev/keep has a value that is not allowed on 1 object(s): Cluster/club/guestbook-db has "ture". Allowed are "true" and "false". Each object is kept until it is corrected.
```

When the wrong value stands in the module and your own mark on the object is right, the event says `has "False" in the module`. Your mark stays and the object is kept. Correct the value in the module.

The mark does not stop everything:

- **A wrong value of the module that meets an API server error.** If the controller cannot read the object for a moment while it applies an app that brings its own webhook, CustomResourceDefinition or RBAC objects, a value such as `False` in the module replaces your mark. The object is still kept, and the `InvalidMark` event names it without `in the module`. Set your mark again with `--overwrite`, or a later version that says `false` takes it off.
- **What belongs to a deleted object.** Kubernetes removes a PersistentVolumeClaim together with the object that owns it. To keep the disks of a database that an operator runs, mark the object that the operator reads, not the claim.
- **What the marked object needs.** A Secret with its password is deleted, unless you mark the Secret too.
- **`kubectl delete`, and the delete of the namespace.**
- **A finished Job whose task changed.** The controller replaces it, so that the new task runs. The new Job is another object: a mark that you set by hand on the old one is gone.
- **A finished Job that the controller leaves as it is.** When the API server refuses its update and its task did not change, the Job does not get a mark that the module adds. Mark it yourself.
- **An object whose name changes with its content.** A Secret or ConfigMap that is `immutable` in the module gets a new name at each change. The old one stays when it is marked, so marked copies pile up. A mark that you set by hand does not move to the new one.
- **An older controller.** A controller older than 1.7.0 deletes a marked object without a word.

#### A marked object and `forceConflicts`

With `spec.rollout.forceConflicts: true` the controller deletes and creates again an object whose update the API server refuses. It does not do that to a marked object. The mark counts on the object in the cluster and in the new version, also when only one of them has it. Nothing of the new version is applied, the app keeps running as it was, and the object reports `Ready=False` with the reason `ApplyFailed`:

```text
1 object(s) refused, nothing was applied: ConfigMap club/settings: it is marked with opmodel.dev/keep, so it is not deleted and created again: ConfigMap "settings" is invalid: data: Forbidden: field is immutable when `immutable` is set
```

The controller tries again on its backoff. There are three ways out:

- Take the change back, so that the API server accepts the update.
- Take the mark off, in the cluster and in the module: the controller then deletes the object and creates it again.
- Delete the object yourself. The controller creates it again at the next attempt.

If the API server gives no answer about the object before the first write, for example because a webhook of the same app is not up yet, the controller notices the mark only when it is about to delete the object. It does not delete it, and the apply fails, but other objects of the new version can be applied already.

<!-- Check against: library/opm/k8s/ownership/keep.go, library/opm/k8s/ownership/delete.go, opm-controller/internal/apply/prune.go, opm-controller/internal/apply/marked.go, opm-controller/internal/apply/transitions.go, opm-controller/internal/status/ownership.go -->

### When the module path of an instance changes

The identity of an instance is derived from its module path, its name and its namespace, and every object of the instance carries it in the `module-instance.opmodel.dev/uuid` label. A change of `spec.module.path` therefore changes the identity. The controller records the new identity in `status.instanceUUID` and keeps the earlier one in `status.previousInstanceUUID` until one reconcile has applied and pruned with success. While both are set, an object that carries either identity counts as the instance's own. So the objects the new render no longer produces are deleted, and an instance that is deleted in between leaves none of its objects behind. A set `status.previousInstanceUUID` means that the change is not finished. One object is not covered: an object that carries an `opmodel.dev/adopt` annotation with the earlier identity. The annotation no longer names the instance, so the instance lets the object go at its first render under the new identity: the object is not applied, leaves `status.inventory` and is never deleted. Set the annotation to the new `status.instanceUUID` to take it back. [Ownership on apply](/docs/operating/ownership-on-apply/) says what the controller checks before it applies.

Do not change the module path a second time while `status.previousInstanceUUID` is set. The controller refuses a third identity: the object reports `Ready=False` and `Stalled=True` with the reason `IdentityChangeUnsettled`, emits one `Warning` event with the same reason, and applies and prunes nothing. To get out, restore the earlier module path, wait until the object is `Ready`, then change the path again. Deleting the instance works at any time. A ModulePackage follows the same rule when the instance in its source changes its name, namespace or module path.

<!-- Check against: opm-controller/internal/apply/prune.go, opm-controller/internal/reconcile/identity.go, opm-controller/internal/status/ownership.go, opm-controller/api/v1alpha1/moduleinstance_types.go, library/opm/k8s/ownership/delete.go -->

### Pruning when a render drops a resource

<!-- The stale set is the previous inventory minus the new render. The CLI prunes it on every `opm instance apply` unless `--no-prune` is passed. It skips a resource that only moved to a renamed component, skips Namespaces, and CustomResourceDefinitions, and asks the same ownership rule as the controller before each delete. It also refuses an empty render that would prune everything unless `--force` is passed. The controller prunes the stale set only when `spec.prune` is true, with the same exclusions and guards as its delete path, kept PersistentVolumeClaims included; a kept stale claim leaves the inventory. So `spec.prune` is one switch for two things: pruning on update and deleting on delete.

Check against: cli/internal/workflow/apply/apply.go, cli/internal/inventory/stale.go, cli/internal/cmd/instance/apply.go, opm-controller/internal/reconcile/moduleinstance.go, opm-controller/openspec/specs/prune-stale-resources/spec.md -->

### Where the two paths differ

<!-- Prose, not a field table. Six differences decide whether a resource is actually removed:
- Default: the CLI always deletes on delete and prunes on apply unless `--no-prune` is passed; the controller does neither unless `spec.prune` is true.
- Namespaces and CRDs: neither the controller nor the CLI deletes them.
- Ownership check: the controller re-reads each live object and leaves it in place when it is not the instance's own (see "Objects the controller leaves behind"). The CLI asks the same rule before each delete of a prune and of `opm instance delete`.
- Identity: the CLI acts with the user's credentials; the controller with the impersonated ServiceAccount.
- Record: deleting the ModuleInstance ends a CLI-managed instance's record with no cleanup. For a controller-managed instance it runs the finalizer.
- PersistentVolumeClaims: both keep them by default. The CLI's switch is the flag `--delete-data`, the controller's is `spec.dataPolicy: Delete`. After a prune the CLI keeps the claim in the inventory; the controller drops it.

Check against: cli/internal/kubernetes/delete.go, cli/internal/inventory/stale.go, opm-controller/internal/apply/prune.go, opm-controller/internal/reconcile/moduleinstance.go -->

## Why it is built this way

### Why an inventory and not ownerReferences

<!-- The inventory is authoritative because labels can be edited or adopted by other tools, and because a deterministic render lets the controller recompute desired state instead of storing manifests. ownerReferences were not used. Modules render cluster-scoped objects (ClusterRoles, CRDs) that a namespaced ModuleInstance cannot legally own. And an ownerReference garbage-collects its dependent whatever `spec.prune` says; Kubernetes has no reference that does not collect. Rewrite without decision numbers.

Check against: opm-controller/adr/002-authoritative-inventory-model.md, enhancement 0012 (the Kubernetes library tier) -->

### Why the controller keeps resources by default

<!-- Verify: no written rationale for `spec.prune` defaulting to false was found in opm-controller/adr, opm-controller/openspec/specs or cli. The code and the CLI README call it deliberate. Enhancement 0012's open question on the default is a draft and must not be cited as a direction. The author supplies the reason, or the page states the behaviour without one. Candidate framing to confirm with the maintainers: an orphaned Deployment can be deleted later. PersistentVolumeClaims are no longer part of this argument: the controller keeps them even with `spec.prune` (see "PersistentVolumeClaims are kept").

Check against: opm-controller/api/v1alpha1/moduleinstance_types.go, cli/README.md, cli/internal/cmd/instance/delete.go -->

### Why a CLI-managed instance has no finalizer

<!-- No controller runs for a CLI-managed instance, so nothing would ever remove a finalizer. A finalizer with no controller leaves the ModuleInstance stuck in Terminating. The controller's own finalizer would prune resources the CLI owns. So the controller checks `spec.owner` before registering the finalizer. The cost is the kubectl hazard above; the CLI's delete, which removes resources first and the record last, is the safe path.

Check against: opm-controller/internal/reconcile/moduleinstance.go, opm-controller/openspec/specs/module-instance-ownership/spec.md, cli/internal/inventory/cr.go -->

### Why Namespaces and CRDs are never pruned by the controller

<!-- Deleting a Namespace deletes everything inside it, including objects the instance never owned. Deleting a CRD deletes every object of that type in the whole cluster. Both are unrecoverable and reach far beyond the instance, so the controller refuses them unconditionally and leaves them to an administrator. The CLI applies this rule to Namespaces only, and only when pruning on apply.

Check against: opm-controller/adr/011-safety-exclusions-from-pruning.md, opm-controller/internal/apply/prune.go, cli/internal/inventory/stale.go -->

### Why the CLI refuses some deletes and applies

<!-- `opm instance delete` refuses a controller-managed instance when the controller is not ready, because deleting a finalizer-armed ModuleInstance with no controller wedges it in Terminating with its workloads orphaned. `opm instance apply` refuses to start when it cannot patch `moduleinstances/status`, so it never deploys resources it cannot record. `opm controller uninstall` refuses while any ModuleInstance still carries `opmodel.dev/cleanup`.

Check against: cli/internal/cmd/instance/delete.go, cli/internal/inventory/gates.go, cli/internal/controller/uninstall.go -->

## Common mistakes

### Deleting a controller-managed instance keeps its resources unless something says to delete them

<!-- Readers expect deleting the resource to delete everything it deployed. The finalizer runs, sees no prune, and removes only the ModuleInstance. `opm instance delete` says so ("left running (spec.prune is not set)"); `kubectl delete` says nothing.

Check against: opm-controller/internal/reconcile/moduleinstance.go, cli/internal/cmd/instance/delete.go -->

### Deleting a CLI-managed ModuleInstance with kubectl strands its resources

<!-- The record is deleted at once because there is no finalizer. The resources keep running with no inventory, and the CLI can no longer find them by name. Recovery is re-applying the same instance file, or deleting by label, both covered in "Delete an instance safely".

Check against: opm-controller/internal/reconcile/moduleinstance.go, cli/internal/workflow/query/status.go -->

### Setting spec.prune also turns on pruning on every update

<!-- Readers treat it as a delete-time switch. Setting it to true also makes the controller delete whatever later renders stop producing.

Check against: opm-controller/internal/reconcile/moduleinstance.go -->

### The CLI prunes on every apply unless told not to

<!-- Readers carry the controller's default over to the CLI. `opm instance apply` deletes stale resources unless `--no-prune` is passed, CRDs included.

Check against: cli/internal/cmd/instance/apply.go, cli/internal/workflow/apply/apply.go, cli/internal/inventory/stale.go -->

### A namespace created with --create-namespace belongs to no instance

<!-- `opm instance apply --create-namespace` creates the namespace outside the inventory, so no delete path removes it.

Check against: cli/internal/workflow/apply/apply.go, cli/internal/kubernetes/client.go -->

### Instance labels are not ownership

<!-- `module-instance.opmodel.dev/name` and `module-instance.opmodel.dev/uuid` are on the resources, but only `status.inventory` decides what is deleted. The controller uses the labels only to skip deletes, never to find what to delete.

Check against: opm-controller/adr/002-authoritative-inventory-model.md, opm-controller/internal/apply/prune.go, core/src/module_instance.cue -->

### Uninstalling the controller does not delete instances

<!-- `opm controller uninstall` refuses while any ModuleInstance carries `opmodel.dev/cleanup`, and keeps the CRDs and the controller Namespace. `--remove-finalizers` strips only that finalizer and proceeds, leaving those instances' resources unmanaged. Deleting the controller Deployment by hand has no such check, and later ModuleInstance deletes wedge in Terminating. Verify: the uninstall guard lists ModuleInstances only, while ModulePackages carry the same finalizer.

Check against: cli/internal/cmd/controller/uninstall.go, cli/internal/controller/uninstall.go, opm-controller/internal/reconcile/modulepackage.go -->

## What enforces this

<!-- Each rule with what enforces it. Verify: which badge applies. The template's set is cue, kernel, publish and convention, and none of them names the controller's reconciler, the CRD schema or a CLI command, which is where every rule below lives.
- `spec.prune` defaults to false: CRD schema, a boolean with no default.
- `spec.owner` is `cli` or `controller` only: CRD enum validation.
- A CLI-managed ModuleInstance never gets `opmodel.dev/cleanup`: the controller's reconciler, which checks the owner before registering the finalizer.
- The controller's own instance, the one that deploys the controller, never keeps `opmodel.dev/cleanup` and is never pruned by the controller, when its owner is absent or `controller`: the controller's reconciler, which refuses that instance before registering the finalizer and releases a leftover finalizer without pruning.
- The controller deletes on delete only with `spec.prune`: the controller's reconciler.
- The controller never deletes Namespaces or CRDs, or objects whose labels disagree: the controller's prune.
- The controller deletes a PersistentVolumeClaim only with `spec.dataPolicy: Delete`: the controller's prune. `spec.dataPolicy` is `Keep` or `Delete` only: CRD enum validation.
- A controller-managed delete needs a ready controller: the `opm instance delete` command. Nothing guards `kubectl delete`.
- Apply needs permission to record inventory: `opm instance apply`'s status RBAC check.
- The ModuleInstance goes last on a CLI delete: the `opm instance delete` command.
- Uninstall refuses while ModuleInstances are finalizer-armed: `opm controller uninstall`.
- Never delete a CLI-managed ModuleInstance with kubectl: convention only; nothing enforces it.

Check against: opm-controller/api/v1alpha1/moduleinstance_types.go, opm-controller/internal/reconcile/moduleinstance.go, opm-controller/internal/apply/prune.go, cli/internal/cmd/instance/delete.go, cli/internal/inventory/gates.go, cli/internal/controller/uninstall.go -->
