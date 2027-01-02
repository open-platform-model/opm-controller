---
title: "Suspend or protect a namespace"
description: "Hold every app of a namespace, or decide in one place whether their objects are deleted."
type: how-to
weight: 24
---

The controller reads two annotations from a Kubernetes Namespace. Each one does for all apps of the namespace what a field of the spec does for one app:

| Annotation | `"true"` | `"false"` |
| --- | --- | --- |
| `opmodel.dev/suspend` | The controller changes nothing in the apps, as with `spec.suspend`. | The same as no annotation. |
| `opmodel.dev/prune` | The objects of an app may be deleted, as with `spec.prune`. | The objects stay, also when an app has `spec.prune: true`. |

An app is a `ModuleInstance` or a `ModulePackage`, and it belongs to the namespace that holds it. The annotations count for an app that you add later too. Only people and Git write them; OPM only reads them.

## Before you begin

- Controller 1.8.0 or newer, with the custom resource definitions and the role of the same release. `opm controller install` brings all three. Controller 1.7.0 and older ignore both annotations.
- `opm` 1.8.0 or newer for everyone who deletes apps. `opm` 1.7.0 and older do not know the annotation `opmodel.dev/prune` and the default of the controller. Before a delete they can say that the objects stay, and the controller then deletes them.
- The right to change the Namespace. Whoever has it can suspend all apps in the namespace, and can let their objects be deleted.

- For a namespace whose manifest is in Git, set the annotation in Git. When Flux applies the Namespace, it takes an annotation off again that you set with plain `kubectl`: the apps go on, and the protection is gone, without a warning. For a short stop by hand, add `--field-manager=flux-client-side-apply` to each `kubectl annotate` of this page. Flux then leaves the annotation alone, unless Git sets the same one.

## Suspend a namespace

1. Set the annotation.

   ```sh
   kubectl annotate namespace shop --overwrite opmodel.dev/suspend=true
   ```

   The controller begins no new apply for the apps in `shop`, and [puts no hand edit back](/docs/operating/undo-hand-edits/) until you take the annotation off. An apply that runs already is finished. That includes the clean-up after it: objects that the new version no longer has are deleted, when the app deletes such objects.

2. Check that each app says so.

   ```sh
   kubectl get moduleinstances,modulepackages -n shop -o wide
   ```

   `Ready` is `False` with the reason `Suspended`, and the message names the cause:

   ```text
   Reconciliation is suspended by the annotation opmodel.dev/suspend on the namespace shop
   ```

3. Take the annotation off when you are done.

   ```sh
   kubectl annotate namespace shop opmodel.dev/suspend-
   ```

   The apps go on by themselves. An app with `spec.suspend: true` stays suspended. With many apps this takes a while, because the controller renders one app at a time unless `--max-concurrent-renders` says otherwise.

What stays possible in a suspended namespace:

- **You can delete an app.** The controller finishes the delete.
- **You can change an app.** The controller applies the change when the annotation is gone. `opm instance apply` writes the change, warns, waits, and then exits with code 1, because nothing was applied.
- **The CLI applies its own apps.** An app with `spec.owner: cli` is not the controller's. `opm` names the annotation and goes on.

`spec.suspend: false` does not take one app out of a suspended namespace.

## Decide whether objects are deleted

The question comes up twice: when you delete an app, and when a new version of an app no longer has an object.

To keep the objects of every app in a namespace:

```sh
kubectl annotate namespace shop --overwrite opmodel.dev/prune=false
```

To let the controller delete them, for every app that does not set `spec.prune` itself:

```sh
kubectl annotate namespace shop --overwrite opmodel.dev/prune=true
```

You can also change the default of the whole cluster. The controller has the parameter `--default-prune`, which counts when neither the app nor its namespace says something. Write a values file and install the controller again:

```cue
// controller-values.cue
values: extraArgs: ["--default-prune"]
```

```sh
opm controller install -f controller-values.cue
```

`opm` keeps the values of the last install, but a list in your file replaces the recorded list as a whole. When your controller has other `extraArgs` already, write all of them in the file. For the same reason, taking the line out of the file does not turn the default off. To turn it off, install with a list that does not have it:

```cue
// controller-values.cue
values: extraArgs: []
```

The controller needs a moment for all apps after a change of the default. Before you delete an app, check that its `status.prune`, shown below, has the new answer. Until then `opm` can say that the objects stay, although the controller deletes them.

A "no" wins, wherever it is set:

| `spec.prune` of the app | `opmodel.dev/prune` | `--default-prune` | Are the objects deleted? |
| --- | --- | --- | --- |
| `false` | any | any | No |
| any | `"false"` | any | No |
| `true` | `"true"` or not set | any | Yes |
| not set | `"true"` | any | Yes |
| not set | not set | set | Yes |
| not set | not set | not set | No |

Four rules stay above this table. An object with the annotation `opmodel.dev/keep: "true"` is not deleted, also when the table says yes: see [Mark an object so that it stays](/docs/operating/deletion-and-pruning/#mark-an-object-so-that-it-stays). PersistentVolumeClaims also need `spec.dataPolicy: Delete`. Namespaces and CustomResourceDefinitions are never deleted. An object that another app holds is left alone.

Each app reports the answer, and what decided it:

```sh
kubectl get moduleinstance web -n shop -o jsonpath='{.status.prune}'
```

```text
{"from":"Namespace","value":false}
```

`from` is `Spec`, `Namespace` or `Default`. This is a report. Before the controller deletes something, it reads the annotation again. When it cannot read it, it deletes nothing and tries again.

A change of the annotation or of the default deletes nothing by itself. Objects that a past version left behind stay, because the controller no longer tracks them.

Set the annotation before you delete. The controller sends the deletes of all objects in one go, so a `"false"` that comes later is mostly too late. It helps only when a delete was refused or could not be sent: the controller then sends no more deletes, and lets the app go.

## A value that is not allowed

Only `"true"` and `"false"` are allowed, in small letters. Kubernetes accepts any text in an annotation, so a typing error is stored. Until you correct it, the careful side counts: `opmodel.dev/suspend: ture` suspends, and `opmodel.dev/prune: yes` keeps the objects. Each app of the namespace that the controller applies gets a `Warning` event with the reason `InvalidNamespaceMark`, and says it in its status:

```text
The value "ture" of the annotation opmodel.dev/suspend on the namespace shop is not allowed: set "true" or "false". Until then it suspends
```

A typing error in the **name** of an annotation is not reported. `opmodel.dev/suspended` does nothing, and the apps go on. So look at the apps after you set an annotation: `Ready` has the reason `Suspended`, and `status.prune` says `from: Namespace` when the annotation decides. With `spec.prune: false`, or with `true` in both places, it says `from: Spec`.

## Cases that surprise

- **An app that installs into another namespace.** The namespace that holds the app counts, not the one that gets the objects. A `ModulePackage` in `flux-system` that installs into `shop` follows the annotations of `flux-system`. An annotation on `shop` does not reach it.
- **A module that renders its own Namespace.** When it writes `opmodel.dev/suspend: "true"` there and the app is in that namespace, the app suspends itself. Take the annotation off by hand, and out of the module.
- **The CLI's own apps.** For an app with `spec.owner: cli`, `opm instance delete` and `opm instance apply` delete what they always deleted. When `opmodel.dev/prune` keeps the objects, they warn first.
- **A user who may not read the Namespace** gets no warning from `opm`.

## Before you go back to an older controller

Controller 1.7.0 ignores the annotations. Apps that only an annotation suspends start again, and an annotation no longer protects anything. Do this first:

1. List the apps with what their own spec says and what the controller answers.

   ```sh
   kubectl get moduleinstances,modulepackages -A -o custom-columns='KIND:.kind,NAMESPACE:.metadata.namespace,NAME:.metadata.name,SUSPEND:.spec.suspend,PRUNE:.spec.prune,ANSWER:.status.prune.value,FROM:.status.prune.from'
   ```

2. Set `spec.suspend: true` on each app that only the namespace suspends.

   ```sh
   kubectl patch moduleinstance web -n shop --type=merge -p '{"spec":{"suspend":true}}'
   ```

3. Set `spec.prune: false` on each app with `PRUNE` `true` and `ANSWER` `false`: only the annotation keeps its objects.

   ```sh
   kubectl patch moduleinstance web -n shop --type=merge -p '{"spec":{"prune":false}}'
   ```

4. When the controller has `--default-prune`, turn it off as shown above. An older controller does not start with it.
5. Install the older release with its own custom resource definitions and role, and not only its image:

   ```sh
   opm controller install --version 1.7.0
   ```

The older custom resource definitions take `status.prune` away. When only the image goes back, `status.prune` keeps its last answer, and the older controller does not follow it: `opm` still says that the annotation keeps the objects, and the controller deletes them when `spec.prune` is `true`.

## Related

- [Deletion and pruning](/docs/operating/deletion-and-pruning/) explains what a delete removes and what it leaves.
- [Delete an instance safely](/docs/operating/delete-an-instance-safely/) has the steps of one delete.
- [Controller conditions](/docs/diagnostics/controller-conditions/) lists each condition and event.

<!-- Check against: opm-controller/internal/reconcile/suspension.go, opm-controller/internal/reconcile/prunedecision.go, opm-controller/api/v1alpha1/common_types.go, cli/internal/inventory/pruneanswer.go, library/opm/k8s/labels/namespace.go -->
