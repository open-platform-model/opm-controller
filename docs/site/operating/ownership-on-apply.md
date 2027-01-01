---
title: "Ownership on apply"
description: "What the controller checks before it applies an object, when it refuses, and how an instance takes over an object that exists."
type: explanation
weight: 32
---

Before the controller writes an object of a ModuleInstance or a ModulePackage, it reads the live object and asks one question: does this instance hold it? When the answer is no, the controller writes nothing in that reconcile. This page says what it checks, which applies it refuses, and the way out of each.

To see what the controller does on a delete, read [Deletion and pruning](/docs/operating/deletion-and-pruning/).

## What the controller checks

On every reconcile that renders, the controller reads each rendered object once, as the identity that applies (the ServiceAccount of the instance when one is set). It judges each object by four facts:

- whether the object exists;
- whether `status.inventory` of the instance lists it;
- its labels `app.kubernetes.io/managed-by` and `module-instance.opmodel.dev/uuid`, and its annotation `opmodel.dev/adopt`;
- whether it is being deleted.

Every refusal prints the UUID of the instance, and that is the one to use. `status.instanceUUID` holds the same value once an apply has succeeded; while a first apply or a change of the module path is refused, the status holds none or the earlier one.

| The live object | The controller |
| --- | --- |
| Does not exist | Creates it. |
| Is in the inventory of the instance | Applies it, whatever its labels say. Labels that were removed or changed come back. One exception: while `status.applyStartedAt` is set, an entry does not count for an object that OPM does not manage. |
| Is not in the inventory, is managed by OPM and carries this instance's UUID label, or no UUID label | Applies it and records it in the inventory. |
| Carries `opmodel.dev/adopt` with this instance's UUID | Applies it and records it in the inventory. This is the adopt. |
| Carries `opmodel.dev/adopt` with another instance's UUID, and is in the inventory, or is managed by OPM with this instance's, the named instance's or no UUID label | Lets it go: see "An object another instance adopted". Any other object with such an annotation refuses the reconcile, as the two rows below say. |
| Is not in the inventory and OPM does not manage it | Refuses the reconcile. |
| Is not in the inventory and carries another instance's UUID label | Refuses the reconcile. |
| Is being deleted, and the reconcile would write it or the object is not in the inventory | Refuses the reconcile until the object is gone. |
| Cannot be read | Writes nothing and reports the failed read. |

## A refused reconcile

One refused object refuses the whole reconcile. Nothing is applied, nothing is pruned, and `status.inventory`, the applied digests and `status.instanceUUID` keep their values. The cluster never holds half of a render.

The object reports `Ready=False` with the reason `ApplyRefused`. It is not `Stalled`: the controller tries again on its backoff, 5 seconds doubling to 5 minutes, because the remedy is on another object and nothing tells the controller when it happened. One `Warning` event with the reason `ApplyRefused` carries the same text:

```text
Warning  ApplyRefused  Refused to apply over 1 object(s), nothing was applied: ConfigMap/media/settings exists and is not managed by OPM; to let this instance take it over, annotate it opmodel.dev/adopt=6f1c0a52-8f0e-5a0b-9d53-0c0a4f5f2b11.
```

The message names at most ten objects and then gives the number of the rest.

A reconcile that changes nothing (the render equals what was applied last) is refused only for an object that exists outside the inventory. An inventoried object that is being deleted does not refuse it: the controller writes nothing over that object. One case differs for a ModulePackage: when such a reconcile takes an object in, or lets one go, the package applies its whole render, so an inventoried object that is being deleted refuses it until the object is gone.

## Take over an object that exists

Set the adopt annotation to the UUID of the instance. The refusal prints the exact annotation:

```sh
kubectl annotate configmap settings -n media opmodel.dev/adopt=6f1c0a52-8f0e-5a0b-9d53-0c0a4f5f2b11
```

The next attempt applies the object, sets the OPM labels and records it in the inventory. The controller never sets, changes or removes this annotation. It stays on the object as the record of the hand-over, so leave it there.

The controller does not delete and create again an object that exists and is not yet in the inventory. That holds for an object you hand over with the annotation, and also for the instance's own object that an apply created before it failed. With `spec.rollout.forceConflicts: true`, when the API server refuses the update of such an object (a changed immutable field, for example `spec.clusterIP` of a Service), the reconcile fails with the reason `ApplyFailed`, names the object and the refused fields, and writes nothing. Change the object so that the update is accepted, or delete it yourself: the controller creates it again at the next attempt. Once the object is in the inventory, `forceConflicts` treats it like every other object of the instance. An object that is marked with `opmodel.dev/keep` is never deleted and created again: see [Deletion and pruning](/docs/operating/deletion-and-pruning/).

## The refusals and the way out

| What the instance renders | Reason in the message | Way out |
| --- | --- | --- |
| A shared Namespace, CustomResourceDefinition or ConfigMap that another instance already holds, met for the first time | `belongs to module instance <UUID>` | Render the object in one instance only. Or hand it over: annotate it for the instance that will hold it. Two instances that both listed the object in their inventory before the upgrade are not refused. |
| An object created by hand, by Helm or by another controller | `exists and is not managed by OPM` | Annotate it for the instance, or remove the object, or remove the component that renders it. |
| What a deleted instance left behind (a kept PersistentVolumeClaim, an object marked with `opmodel.dev/keep`, a Namespace, a CustomResourceDefinition, every object when `spec.prune` was false), met by an instance with another name, namespace or module path | `belongs to module instance <UUID>` | Annotate each object for the new instance, or delete the leftovers. |
| An object Kubernetes creates by itself, such as the `default` ServiceAccount of a namespace | `exists and is not managed by OPM` | Annotate it, or do not render it. |
| An object someone else creates under a name the instance renders, also a Job with `ttlSecondsAfterFinished` that left the inventory when it expired and was created again by another hand | `exists and is not managed by OPM`, or `belongs to module instance <UUID>` | Delete that object, or annotate it for the instance. |
| An object that is being deleted | `is being deleted` | Wait, or remove what holds the deletion (a finalizer, a workload that still mounts a claim). The retry applies. |

## What an apply does before it writes

Before its first write the controller checks that no StatefulSet would start on another disk than the one that holds its data: see [Deletion and pruning](/docs/operating/deletion-and-pruning/). Then it sends every object to the API server as a dry run. When the API server refuses one, nothing is written: the object reports `Ready=False` with a message that names every refused object. An object that cannot be judged alone does not stop the apply, for example a custom resource whose definition is in the same apply, or an object in a namespace that the apply creates.

No answer stops the apply too, with one exception. An app that brings a webhook (a webhook configuration, an `APIService`, or a definition with a conversion webhook) must be able to repair it. For such an app a server error does not stop the apply: the controller applies one object after the other, and what the broken webhook judges fails as before.

A port that somebody changed with `kubectl` does not stop the apply. Kubernetes keeps a list entry as long as one program holds it. So after `kubectl edit` changed port 80 to 8080 and the module sets 9090, Kubernetes finds two ports of one name and refuses. The controller then takes over the entry that is in the way, asks again and applies. The same holds for a variable, the source of a volume, a mount and the kind of a probe:

- It takes only what Kubernetes refuses the apply for, and only from `kubectl` or the CLI. What else was changed by hand stays.
- It takes nothing when another object of the apply is refused, or when a right is missing. An app that brings its own roles is the exception, because the apply itself may bring the missing right.
- An event with the reason `FieldsTakenBack` names each object, field and program. A very long one ends with the number of the others, and the log of the controller has them all.
- When another program holds the entry, or a detail in it such as the host port of a port, the object is refused, and the message names the program and the field. To give the entry to OPM, use `kubectl edit` once: change the number of a port to any other, or set a variable, a volume, a mount or a probe back to what the module has. The next try takes it, within about 5 minutes. With `spec.rollout.forceConflicts: true`, the controller deletes such an object and creates it again. A Service with a fixed node port stays refused, and so does an object marked with `opmodel.dev/keep`.

Then it does what an apply cannot do by itself:

- It removes from a Secret the keys that the module wrote with `stringData` and no longer renders. An event with the reason `SecretKeysRemoved` names the keys.
- It keeps the replica count of a Deployment or StatefulSet that stops rendering `replicas`, so that an autoscaler can take over.
- It takes over the fields that the CLI applied, so that a field the module no longer renders is removed after a hand-over.

## A task that changed

Kubernetes does not let the pod template of a Job change. When a changed Job meets the old one:

- The old Job has finished: the controller first asks whether the cluster accepts the new Job, as a dry run under the name `<name>-opm-check`. Then it deletes the old Job with its pods and creates the new one. An event with the reason `TaskReplaced` says so.
- The old Job still runs, is suspended or its state is not clear: the controller does not touch it, writes nothing and says that the task still runs. Wait for it, or delete the Job.
- The task did not change and the live Job differs, for example because an admission policy changed it: the controller leaves it. It is not run again.

`status.tasks` holds the record that decides whether a task changed. A Job that another instance adopted, or that the apply takes in, is never deleted. `spec.rollout.forceConflicts` does not apply to a Job that the API server refuses to update.

## One instance, one owner

The identity of an instance is made of its module path, name and namespace. So a ModuleInstance and a ModulePackage, or two ModulePackages, can render the same instance. The controller lets only one of them own it: the first that records an apply of it. Another one applies nothing and reports `Ready=False` with the reason `DuplicateOwner`, and the message names the owner. A refused object holds nothing, so you can delete it at any time.

To move an instance from a ModuleInstance to a ModulePackage without downtime, give the package the same module version and the same values first. The objects then keep running unchanged.

1. Create the ModulePackage. It reports `DuplicateOwner`.
2. Set `spec.prune` to `false` on the ModuleInstance.
3. Delete the ModuleInstance. Its objects stay.
4. Wait until the ModulePackage is `Ready`. To start at once, give it a new value of the annotation `opmodel.dev/reconcile-requested-at`.

The other direction works in the same way.

A finished Job that still exists is not run again. The package has no record of the tasks of the ModuleInstance, so a finished Job that the cluster already removed (`ttlSecondsAfterFinished`) runs once more.

An instance that the CLI manages has `spec.owner: cli`. `spec.prune` does not protect it: `opm instance delete` removes its objects. To move it to a ModulePackage, delete only the record with `kubectl delete moduleinstance <name> -n <namespace>`.

To move an instance from the CLI to the controller, its ServiceAccount must be allowed to change every object of the instance. When the cluster refuses a change, the controller changes nothing and `Ready` is `False` with the reason [`NotTakenOver`](/docs/diagnostics/controller-conditions/), which names what is missing.

A provider cannot move to a ModulePackage, because a provider claim names a ModuleInstance.

A cluster can hold two owners of one instance from before this rule. Both keep running, and the `Ready` message of each names the other. Keep one of them: set `spec.prune` to `false` on the other, then delete it. No delete and no prune removes an object that another ModuleInstance or ModulePackage lists, also after one of two owners changed its module path. A `LeftBehind` event names what stayed.

## An object another instance adopted

When the adopt annotation of a rendered object names another instance, and the object is in the inventory or is managed by OPM, this instance lets the object go. It does not apply it, does not compare it for drift, does not restore it and does not delete it. The object leaves `status.inventory`, the other objects are applied, and the instance stays `Ready=True`.

The message of `Ready` states how many rendered objects are in this state, for as long as the module renders them:

```text
Reconciliation succeeded. 1 rendered object(s) are adopted by another instance and are not applied.
```

One `Warning` event with the reason `AdoptedElsewhere` names the objects when that number changes. To take an object back, set its annotation to this instance's UUID; the event prints the annotation.

Anyone who may patch the object can set the annotation. So when the `Ready` message counts an object nobody handed over, look at who changed it.

### Hand an object from one instance to another

1. Annotate the object with the UUID of the instance that takes it: `opmodel.dev/adopt=<UUID of the new holder>`.
2. The instance that held it lets it go at its next render. The new holder applies it and records it at its next render.
3. Remove the object from the module of the first instance when you no longer want it counted there.

Do not remove the annotation while the first instance still renders the object: the object then carries the new holder's UUID label, and the first instance is refused with `belongs to module instance`.

## When the module path of an instance changes

A change of `spec.module.path` changes the identity of the instance. The objects in its inventory pass the change untouched: the controller applies them and sets the new UUID label. Two kinds of object need a hand:

- An object the instance adopted earlier carries the annotation with the earlier UUID. The instance lets it go at its first render under the new identity. Set the annotation to the new `status.instanceUUID` to take it back.
- An object outside the inventory that still carries the earlier UUID label, such as a kept PersistentVolumeClaim the render names again, refuses the reconcile with `belongs to module instance <earlier UUID>`. Annotate it with the new UUID, or remove it. The controller does not accept the earlier identity here, because another instance can render it.

A ModuleInstance that was deleted without pruning and created again with another module path meets its old objects in the same way: annotate them for the new instance.

## What a ServiceAccount needs

The read is made as the identity that applies. A ServiceAccount the controller impersonates therefore needs `get` on every kind it applies, beside `patch` and `create`. Without it the object reports `Stalled=True` with the reason `ImpersonationFailed` and nothing is written. A ModulePackage reports a missing ServiceAccount, or a kind it may not read, also when nothing changed in its source.

To check the disks of a StatefulSet the controller also reads PersistentVolumeClaims as the same identity. `get` and `list` on them are not required: without them the apply goes on, and the check sees only what the StatefulSet in the cluster shows.

## A render without an instance identity

Every transformer of the opm catalog sets the `module-instance.opmodel.dev/uuid` label on what it renders. A transformer of another catalog that leaves the label out can give a render in which no object carries it. When the object also has no `status.instanceUUID` yet, the controller cannot ask who holds an object: the reconcile fails with the reason `ApplyFailed` and writes nothing. The fix is in that catalog: set the label.

A render that holds no object, for example because every component is switched off, has nothing to check and is not failed.

## When the check runs

The check runs on every reconcile that renders. A reconcile that skips its render because nothing changed reads no object, so a new adopt annotation is seen at the next render: at the latest after `--drift-render-interval`.

<!-- Check against: opm-controller/internal/apply/guard.go, opm-controller/internal/apply/takein.go, opm-controller/internal/reconcile/ownership.go, opm-controller/internal/reconcile/moduleinstance.go, opm-controller/internal/reconcile/modulepackage.go, opm-controller/internal/status/ownership.go, library/opm/k8s/ownership/apply.go -->
