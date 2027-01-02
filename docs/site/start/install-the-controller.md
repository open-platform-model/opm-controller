---
title: "Install the controller"
description: "Install the OPM controller so the cluster reconciles instances on its own."
type: how-to
weight: 16
---

The OPM controller runs in `opm-system`. It renders and applies every ModuleInstance whose `spec.owner` is absent or `controller`, and every ModulePackage. A CLI-only cluster needs only the resource definitions: `opm controller install --crds-only`.

The controller is the OPM module `opmodel.dev/modules/opm_controller`; each module version deploys one controller release. `opm controller install` deploys it as the ModuleInstance `opm-controller`, owned by the CLI and never reconciled by the controller. Re-run the install to repair it; if `spec.owner` is not `cli`, it refuses and prints the fixing `kubectl patch`. Without the CLI, apply a release's `install.yaml`.

## Before you begin

- `kubectl` with cluster-admin rights.
- A Kubernetes cluster; the controller is tested with Kubernetes 1.37 and 1.38.
- For `opm`: the CLI, configured with `opm config init` ([Install the CLI](/docs/start/install-the-cli/)), on a host that reaches `ghcr.io` and `registry.cue.works`.
- Cluster access to `ghcr.io`, for the controller image, core, the catalogs and modules; the controller exits at startup when it cannot resolve core.
- Air-gapped: a module mirror and an image mirror (step 5). Private registry: a login (step 6).
- ModulePackages: Flux source-controller, installed before the controller, which looks for its resource definitions only at startup. ModuleInstances need no Flux.

## Steps

1. Install the controller.

   ```sh
   opm controller install
   ```

   Output:

   ```text
   INFO controller module opmodel.dev/modules/opm_controller {{opm:opm-controller-module.version}} (pinned; deploys opm-controller v{{opm:opm-controller.version}})
   ...
   ✔ opm-controller v{{opm:opm-controller.version}} installed from module {{opm:opm-controller-module.version}}
   ```

   `--version` takes a module version (`X.Y.Z` pins, `vN` floats to the newest of major N), not a controller tag. A refused install changes nothing: it refuses a controller with a higher major or minor than the CLI, an invalid value, and an existing object OPM does not manage. `--timeout` bounds all waits. `--crds-only` needs no registry and creates no instance or Platform.

   To upgrade, run it again with a newer opm release or `--version`. It deletes objects the new version no longer renders, except resource definitions and the namespace. Read the [upgrade notes](/docs/start/install-the-controller/#upgrade-notes) first. Upgrade every `opm` that applies to the cluster, also on other hosts and in pipelines, before the controller: an `opm` with a lower major or minor version than the controller refuses to apply, with the error `your CLI (...) is older than the cluster controller (...)`.

   A cluster whose controller was built on core 2, which is every release before `v1.0.0-beta.11`, moves in this order: upgrade the controller, then set the Platform to a build of the opm catalog at `4.9.0` or later (step 3), then move each instance to a release of its module that is built on core 1. No pair of controller and catalog renders both generations. After the controller upgrade, the Platform reports `READY` `False` with reason `CoreMajorMismatch`. Each controller-managed instance reports `PlatformNotReady`. Both stay so until you set the Platform to a build on core 1. An instance whose module is still on core 2 then fails its render until its own move, with the reason of the step that fails, for example `RenderFailed` or `ResolutionFailed`. A refusal or a failed render applies nothing and deletes nothing, and the workloads keep running. The [controller release notes](https://github.com/open-platform-model/opm-controller/releases) name the breaking changes of each release.

   Without the CLI, use the release `opm_controller-v{{opm:opm-controller-module.version}}` from the [releases](https://github.com/open-platform-model/opm-controller/releases):

   ```sh
   curl -fsSLO https://github.com/open-platform-model/opm-controller/releases/download/opm_controller-v{{opm:opm-controller-module.version}}/install.yaml
   grep 'image:' install.yaml
   ```

   The image line reads `<repository>:v{{opm:opm-controller.version}}@sha256:<digest>`. Verify the signature with that digest, then apply:

   ```sh
   cosign verify ghcr.io/open-platform-model/opm-controller@sha256:<digest> \
     --certificate-identity-regexp='^https://github.com/open-platform-model/opm-controller/\.github/workflows/release\.yml@refs/heads/(main|v1)$' \
     --certificate-oidc-issuer=https://token.actions.githubusercontent.com
   kubectl apply --server-side -f install.yaml
   ```

   A kubectl install records no instance: `opm controller uninstall` refuses until you run `opm controller install`. Do not use `releases/latest/download/install.yaml`: no module release is ever marked Latest.

2. Wait for the rollout (the CLI install does):

   ```sh
   kubectl -n opm-system rollout status deployment/opm-controller-manager --timeout=180s
   ```

3. Create the cluster Platform.

   Until it exists, instances report `PlatformNotReady`. `opm controller install` creates the Platform `cluster` on the newest `opmodel.dev/catalogs/opm@v4` and `opmodel.dev/catalogs/opm@v5`; it leaves an existing one alone, and `--skip-platform` creates none. Otherwise apply `platform.yaml`:

   ```yaml
   apiVersion: opmodel.dev/v1alpha1
   kind: Platform
   metadata:
     name: cluster
   spec:
     type: kubernetes
     registry:
       opmodel.dev/catalogs/opm@v4:
         version: "4.11.0"
       opmodel.dev/catalogs/opm@v5:
         version: "{{opm:catalog-opm.version}}"
   ```

   ```sh
   kubectl apply -f platform.yaml
   ```

   Catalog 4 and catalog 5 work side by side. A module names the one that it uses, and you can leave out the entry that no module of yours needs. `4.11.0` is a build of catalog 4: any published one from `4.9.0` on works, and the [opm catalog](/catalogs/opm/4/) page lists them. `{{opm:catalog-opm.version}}` is the newest build of catalog 5. The CLI 1.5 adds only catalog 4 to a new Platform, the CLI 1.6.0 and newer add both. Before you move an application from 4 to 5, read [Move to catalog 5](/docs/authoring/move-to-catalog-5/). The controller builds on core 1, and an older build of the catalog is on core 2. With an older build the Platform reports `READY` `False` with reason `CoreMajorMismatch`, and its message names the catalog and both core majors. A running controller keeps the last good platform in use. After a restart of the controller, no platform is held until the Platform builds again. An instance then reports `PlatformNotReady` at its next render. It renders when its inputs change. With unchanged inputs, it renders on the first reconcile after `--drift-render-interval` (default `30m`) has passed since its last render. A healthy instance is reconciled every `--instance-reconcile-interval` (default `10m`, plus up to 10 percent at random). So the wait is at most the two intervals together. With `--instance-reconcile-interval=0`, the instance renders only when something else starts a reconcile of it. See [controller conditions](/docs/diagnostics/controller-conditions/).

   `cluster` is the only valid name. See [Platforms and catalogs](/docs/concepts/platforms-and-catalogs/).

4. Give the controller an identity to apply with.

   The controller applies by impersonating a ServiceAccount in the instance's namespace; its own ClusterRole grants nothing on workload kinds. Without one, the instance reports `ApplyFailed`. Drift detection needs `get`, `create` and `patch` on every rendered kind, or `Drifted` is `Unknown` (`DriftCheckForbidden`).

   In each namespace with instances, create a ServiceAccount, bind a role, and name it in `spec.serviceAccountName`:

   ```yaml
   apiVersion: v1
   kind: ServiceAccount
   metadata:
     name: opm-applier
     namespace: shop
   ---
   apiVersion: rbac.authorization.k8s.io/v1
   kind: RoleBinding
   metadata:
     name: opm-applier
     namespace: shop
   roleRef:
     apiGroup: rbac.authorization.k8s.io
     kind: ClusterRole
     name: edit
   subjects:
     - kind: ServiceAccount
       name: opm-applier
       namespace: shop
   ```

   Bind `cluster-admin` only on a test cluster. To default the name, set the module value `defaultServiceAccount` in `controller-values.cue`:

   ```cue
   values: defaultServiceAccount: "opm-applier"
   ```

   ```sh
   opm controller install -f controller-values.cue
   ```

   The install keeps recorded values you do not change; `--reset-values` returns to the defaults. `spec.serviceAccountName` wins where set. A missing ServiceAccount stalls the instance (`ImpersonationFailed`).

   All values: [module README](https://github.com/open-platform-model/opm-controller/tree/main/modules/opm_controller#values-config).

5. Point the controller at your module registry.

   By default `opmodel.dev` and `testing.opmodel.dev` map to `ghcr.io/open-platform-model`, and every other path to `registry.cue.works`. To change it, set `registry` in CUE registry syntax. The value replaces the default; keep the `opmodel.dev` entry:

   ```cue
   values: registry: "example.com=registry.example.com,opmodel.dev=ghcr.io/open-platform-model,registry.cue.works"
   ```

   Install with the file, as in step 4.

   Air-gapped, three readers need a mirror:

   - The CLI: `--registry`, `OPM_REGISTRY` or its config file.
   - The controller: the `registry` value, as the cluster reaches the mirror.
   - The nodes: mirror the image with its digest unchanged, then set `image.repository` or configure the runtime to pull `ghcr.io` through the mirror.

6. Let the controller pull from a private registry.

   Skip this step when every module is public. Set the value `registryAuth.secretName` in `registry-auth-values.cue`:

   ```cue
   values: registryAuth: secretName: "opm-registry-auth"
   ```

   Do not create `opm-system` first: the install refuses a namespace OPM does not manage.

   ```sh
   opm controller install -f registry-auth-values.cue
   ```

   The pod waits in `ContainerCreating` for the Secret. While the install waits, create it in a second terminal, with the token from your own store:

   ```sh
   kubectl -n opm-system create secret docker-registry opm-registry-auth \
     --docker-server=ghcr.io \
     --docker-username=<your GitHub user> \
     --docker-password="$GHCR_TOKEN"
   ```

   For GHCR the token is a classic personal access token with scope `read:packages` only (authorize it for SSO if needed). `--docker-server` is the host the controller pulls from (the mirror's, if step 5 maps one). For several registries, create the Secret from a Docker `config.json`: `kubectl -n opm-system create secret generic opm-registry-auth --type=kubernetes.io/dockerconfigjson --from-file=.dockerconfigjson=<path>`.

   The logins are shared by every instance: anyone who can create a ModuleInstance can pull what the token reaches. Grant it only packages your users may pull. The controller image pull uses `imagePullSecrets`, not this value. Only `opm controller install` sets values; `install.yaml` uses defaults.

   A missing Secret, or one without the key `.dockerconfigjson`, keeps the pod waiting until the Secret exists. If the install timed out first, it exits with a rollout error and creates no Platform: create the Secret and run `opm controller install` again. To see the cause:

   ```sh
   kubectl -n opm-system get events --field-selector reason=FailedMount
   ```

   To rotate, update the Secret and restart:

   ```sh
   kubectl -n opm-system create secret docker-registry opm-registry-auth \
     --docker-server=ghcr.io \
     --docker-username=<your GitHub user> \
     --docker-password="$NEW_GHCR_TOKEN" \
     --dry-run=client -o yaml | kubectl apply -f -
   kubectl -n opm-system rollout restart deployment/opm-controller-manager
   ```

   Without the restart, the controller reads the new file only after a refused pull fails once with reason `ResolutionFailed`. Revoke the old token after the restart.

7. Grant users access to ModuleInstances.

   Users need rights on ModuleInstances only. Bind one of these ClusterRoles:

   - `opm-controller-moduleinstance-admin-role`: every verb
   - `opm-controller-moduleinstance-editor-role`: create, delete, get, list, patch, update, watch
   - `opm-controller-moduleinstance-viewer-role`: get, list, watch

   ```sh
   kubectl -n shop create rolebinding shop-team-instances \
     --clusterrole=opm-controller-moduleinstance-editor-role --group=shop-team
   ```

   For CLI users, `opm controller install --rbac --user <name>` (or `--group <name>`) creates the ClusterRole `opm-cli-user` and binds it cluster-wide. It grants every verb on ModuleInstances, get, patch and update on their status, and get and list on Platforms. The role is not part of the controller's instance.

8. Grant read-only access to the platform.

   Each viewer ClusterRole grants get, list and watch, and get on status:

   - `opm-controller-platform-viewer-role`: ClusterRoleBinding
   - `opm-controller-modulepackage-viewer-role`: RoleBinding or ClusterRoleBinding
   - `opm-controller-transformerregistration-viewer-role`: ClusterRoleBinding

   ```sh
   kubectl create clusterrolebinding platform-readers-platform \
     --clusterrole=opm-controller-platform-viewer-role --group=platform-readers
   kubectl create clusterrolebinding platform-readers-registrations \
     --clusterrole=opm-controller-transformerregistration-viewer-role --group=platform-readers
   ```

   The install binds none of these; `view` grants no read of OPM kinds.

## Check that it worked

```sh
kubectl get platform cluster
```

```text
NAME      TYPE         READY   REASON      CONTROLLER
cluster   kubernetes   True    Generated   v{{opm:opm-controller.version}}
```

`READY` `False` with `BuildFailed` usually means a catalog version did not resolve. `READY` `False` with `CoreMajorMismatch` means a catalog is built on another core major than the controller; set the Platform to a build on core 1 (step 3). See [Controller conditions](/docs/diagnostics/controller-conditions/).

After an `opm` install, the CLI owns the controller's instance:

```sh
kubectl -n opm-system get moduleinstance opm-controller -o jsonpath='{.spec.owner}{"\n"}'
```

The output is `cli`. To read the log:

```sh
kubectl -n opm-system logs deploy/opm-controller-manager
```

The log starts with `Starting opm-controller`. Without Flux it also logs `Flux source CRDs not installed; ModulePackage source watches disabled`; after you install Flux, restart the controller:

```sh
kubectl -n opm-system rollout restart deployment/opm-controller-manager
```

## Upgrade notes

These versions need a look before you upgrade. Every version that is not listed needs nothing.

### Controller 1.10.0

**The event about an undone hand edit names every edit.** When two hand edits came within the same moment, 1.9.0 put both back and named both in its log, but the event `DriftUndone` named only the first. Now the event names both. You have nothing to do.

**The warning that the controller gave up comes once.** When Kubernetes or a policy kept refusing an undo, the `Warning` event `DriftUndoGivenUp` came again each time the controller compared the whole app. Now it comes once, until an undo succeeds or the count starts again. An alert that counts these events sees fewer of them; the condition `Drifted` stays as it was.

### Controller 1.9.0

**An app that the controller could never change is not `Ready` any more.** After you gave an app from the CLI to the controller with `spec.owner`, it was `Ready` even when its ServiceAccount, or a policy, did not allow any change. Now `Ready` is `False` with the reason `NotTakenOver`, which names what is refused. Before you upgrade, look for apps whose objects still carry the label of the CLI:

```bash
kubectl get deployments,statefulsets,services,configmaps -A -l app.kubernetes.io/managed-by=opm-cli
```

An object in this list whose instance belongs to the controller shows such an app. Give its ServiceAccount the rights, and the controller takes the app over by itself.

**A failed Job is named.** `Healthy` is `False` with the reason `JobFailed`, where it said `NotRolledOut` before. An alert that looks for the reason needs a check.

**A custom resource counts as healthy later.** It counts only when its own controller has seen the last change. Before, its earlier answer counted. The same holds for a route and a gateway. A resource of another API group that shares its name with one of Kubernetes, such as the `Service` of Knative, is now judged by its own `Ready` condition.

**Two things are new, and off unless you turn them on.** The controller can [undo hand edits](/docs/operating/undo-hand-edits/), and a package can [wait until another one works](/docs/operating/wait-until-an-app-works/). Undoing needs `list` and `watch` for the ServiceAccount of the app. Before you turn it on, set it to `Report` and read what would go. A volume of a Deployment that you moved to another claim by hand would go back to the claim of the module.

`opm controller install` of the new version updates the custom resource definitions. If you apply your own manifests, update them too: without them the API server drops the new fields.

### Controller 1.8.0

**Upgrade `opm` before you let the namespace or the controller decide about deletes.** Two new settings can make the controller delete the objects of an app that does not set `spec.prune`: the annotation `opmodel.dev/prune: "true"` on a namespace, and the controller parameter `--default-prune`. `opm` 1.7.0 and older do not know them: `opm instance delete` then says that the objects stay, and the controller deletes them. So use `opm` 1.8.0 everywhere before you set one of the two. Without them, a delete does what it did before. See [Suspend or protect a namespace](/docs/operating/suspend-or-protect-a-namespace/).

**Look for annotations that you have already.** From this version on, the controller reads `opmodel.dev/suspend` and `opmodel.dev/prune` on each namespace. Nothing of OPM wrote them before. To check:

```sh
kubectl get namespaces -o custom-columns='NAME:.metadata.name,SUSPEND:.metadata.annotations.opmodel\.dev/suspend,PRUNE:.metadata.annotations.opmodel\.dev/prune'
```

**The controller needs a new right.** Its role gets `list` and `watch` on namespaces. `opm controller install` grants them. If you manage the role yourself, add them first: the new controller does not run without them.

**Each app gets `status.prune`.** It says whether the controller deletes objects of the app and what decided it. The text of the `LeftBehind` event for objects that a new version no longer has now names the setting that kept them. A script that matches the whole text needs a check.

**The `Suspended` event comes once for each cause.** Before, the controller sent it again at each reconcile of a suspended app. Watch the condition `Ready` with the reason `Suspended` if you need the state.

**Before you go back to 1.7.0,** read [Before you go back to an older controller](/docs/operating/suspend-or-protect-a-namespace/#before-you-go-back-to-an-older-controller). That version ignores the annotations. Go back with `opm controller install --version 1.7.0`, and not with the image alone.

### Controller 1.7.0

**You can mark an object so that it stays.** The controller does not delete an object with the annotation `opmodel.dev/keep` set to `true`: not with its instance, not when a new version no longer has it, and not with `spec.rollout.forceConflicts`. Nothing changes for an object without the annotation. See [Deletion and pruning](/docs/operating/deletion-and-pruning/).

- Upgrade the controller before you set the first mark. An older controller deletes a marked object without a word. The same holds when you go back to an older controller: the marks stay on the objects, and nothing reads them.
- Upgrade `opm` to 1.7.0 too. An older `opm` deletes the marked objects of an instance that the CLI manages.
- `opm controller install` of the new version updates the custom resource definitions. If you apply your own manifests, update them too. Only descriptions changed.

### Controller 1.6.1

**An app that was refused because of a changed port gets its new version.** After `kubectl edit` or `kubectl rollout undo` changed a port, the controller could not change it any more, and the instance stayed at `ApplyFailed` with `Duplicate value`. Now the next try goes through, right after the upgrade, and the pods start again. The same holds for a variable, the source of a volume, a mount and the kind of a probe. An event with the reason `FieldsTakenBack` names what was taken back. Other changes by hand stay as they were.

**Check what you changed with `kubectl` on purpose:** a port, a variable, the source of a volume, a mount or the kind of a probe. Put it into the values of the instance or into the module before you upgrade. A volume matters most. If you moved it to a PersistentVolumeClaim by hand, the next apply starts the app on the volume of the module again. The claim is not deleted, but the app does not see its data. One case is safe: a StatefulSet whose module brings its own claim. While the claim that you set by hand exists, such an apply is refused with the reason `DiskRefused`, and nothing changes. See [Deletion and pruning](/docs/operating/deletion-and-pruning/#a-stateful-app-is-not-started-on-an-empty-disk).

**`spec.rollout.forceConflicts` deletes less.** Such an object was deleted and created again. Now it is updated. When a program other than `kubectl` or `opm` holds the port or a detail of it, it is still deleted and created again. A Service with a fixed node port is refused then, as before.

**`Drifted` names an app whose port was changed by hand.** Before, one such object ended the check of the whole app, and a deleted object of the app did not come back. Now the check goes on, and the deleted object is created again.

### Controller 1.6.0

**Nothing changes for an existing cluster.** The `Platform`, the modules and the instances stay as they are. The number is 1.6.0 because the CLI and the controller share their middle number. So upgrade `opm` to 1.6.0 too: an `opm` 1.5 stops before an apply to a cluster with controller 1.6.0.

A new cluster that `opm controller install` of the CLI 1.6.0 sets up gets catalog 4 and catalog 5 in its `Platform`. To add catalog 5 to an existing cluster, read [Move to catalog 5](/docs/authoring/move-to-catalog-5/).

### Controller 1.5.0

**The delete of a namespace removes more.** When a namespace is deleted and the ServiceAccount of an instance in it is already gone, the controller now removes the objects outside the namespace under the name of that ServiceAccount. It can do so only where a binding still allows that name, for example a `ClusterRoleBinding`. Before, the instance and the namespace stayed, unless the controller had sent every delete while the ServiceAccount stood. If such objects must stay, set `spec.prune` to `false` on the instance before you delete the namespace.

**A new version that would start on an empty disk is refused.** An apply that would make a StatefulSet use another claim than the one that holds its data now reports `DiskRefused` and writes nothing. Before, with `spec.rollout.forceConflicts`, the app came up on a new, empty disk. Before you move an app to catalog 5, see [Deletion and pruning](/docs/operating/deletion-and-pruning/). The check reads PersistentVolumeClaims as the identity that applies: without `get` and `list` on them your apps keep working, and the check sees only what the StatefulSet in the cluster shows.

**An unfinished move of a disk.** If an apply that replaces a StatefulSet with a claim template did not finish (`status.applyStartedAt` is set) and `spec.dataPolicy` is `Delete`, set it to `Keep` before you upgrade, or the next prune deletes the old claim.

**A claim without its instance label is not deleted.** With `spec.dataPolicy: Delete`, a claim that lost `module-instance.opmodel.dev/name` is left in place by a prune, a delete and a forced recreate.

**A full quota is `ApplyFailed`.** Before, an apply or prune refused by a quota, a LimitRange, a PodSecurity level or an admission webhook could report `ImpersonationFailed`. An alert that watches for that reason no longer sees these cases.

**Some messages name more.** The message of `Drifted` names the objects, and the message of `IdentityChangeUnsettled` names module paths. A script that matches the whole text needs a check.

`opm controller install` of the new version updates the custom resource definitions. If you apply your own manifests, update them too: without the new field `status.lastAppliedModulePath` the message of `IdentityChangeUnsettled` names identities only.

### Controller 1.3.0

**Upgrade the controller before the catalog.** Move the Platform to `opmodel.dev/catalogs/opm` 4.10.1 only when the controller has version 1.3.0 and every `opm` CLI in use has version 1.4.0. That catalog renders `Secret` objects with `data`. An older controller or CLI that applies such a render loses the list of keys that the `Secret` held as `stringData`, and a key that you remove later then stays in the cluster for good.

**A finished task that changed is replaced.** Before, the update of a finished Job with another pod template failed, or with `spec.rollout.forceConflicts` the Job was deleted even while it ran. Now a finished Job is deleted and created again, which runs the new task, and a running Job is never touched. Before you upgrade, check which changed tasks of your modules must not run again. See [Ownership on apply](/docs/operating/ownership-on-apply/).

**Removed settings are removed.** A key that the module wrote into a Secret with `stringData` and no longer renders is deleted at the next apply. So is a field that the CLI applied before a hand-over and the module no longer renders. Before the upgrade, check that nothing still reads such a key or field: to keep it, render it again.

**Nothing is written when one object is refused.** The controller asks the API server about every object first. Before, the objects before the refused one stayed applied. An apply now sends two more requests for each object, a read and a dry run.

**One instance has one owner.** Before, a ModuleInstance and a ModulePackage, or two ModulePackages, could apply the same instance, and a delete of one removed the app of both. Now a second one is refused with reason `DuplicateOwner`.

- Nothing is deleted by the upgrade, and objects that have two owners today keep both. Look for a `Ready` message that says `Also applied by`. Keep one of the two: set `spec.prune` to `false` on the other, then delete it.
- A delete or a prune leaves every object that another instance or package lists.
- If the other owner is managed by the CLI, do not run `opm instance delete` on it. That removes the objects. Use `kubectl delete moduleinstance <name> -n <namespace>`.
- To move an instance between a ModuleInstance and a ModulePackage, see [Ownership on apply](/docs/operating/ownership-on-apply/).

**A failed apply is finished, not forgotten.** Before, a rollback after a failed update could report `Ready` `True` while the cluster still ran parts of the failed version, and objects that a failed apply had created stayed after a delete. Now the controller records an apply before it writes, and applies the whole render until one succeeds. See [Deletion and pruning](/docs/operating/deletion-and-pruning/).

- An instance or package whose last apply failed is applied once more after the upgrade. This also restores fields that were changed by hand.
- `status.inventory` of a failed apply now lists the new objects that exist.
- A finished Job that the cluster already removed can run once more in one case: its status has no record of it yet (an earlier release wrote the status) and the module or the values changed with the upgrade.
- Objects that an earlier release forgot are not found again. After a failed update that you rolled back, compare the objects in the namespace with `status.inventory` and remove the leftovers yourself.

**A ModulePackage restores missing objects.** Before, an object of a package that was deleted by hand stayed deleted until the source changed. Now the next reconcile creates it again, as for a ModuleInstance. A change to an object that exists is still not reverted. A Job that is missing and that the package has no record of, as after the upgrade, is not started. If you delete objects of a package on purpose, set `spec.suspend` to `true` first.

**An object that may not be read is not `Ready`.** Before, an instance with no rights to its objects, for example one handed over from the CLI without `spec.serviceAccountName`, could stay `Ready` `True` while nothing changed. Now it turns `Ready` `False` and names the setting or the ServiceAccount. An instance that was `Ready` turns only after the refusal is seen twice, at least 30 seconds apart. After the upgrade, check for such instances.

**A slow module no longer stops the others.** The controller now works on more objects than it renders at once. An instance or package that waits for a render says so with reason `WaitingForRender` and names what is rendered. The number of renders is unchanged, `--max-concurrent-renders` with default 1. More objects are applied at the same time, so memory use and API requests can peak higher.

**A Platform that is created again is built again.** `status.packageIdentity` now includes the UID of the Platform, so its value changes with the upgrade. Each instance is rendered once again.

`opm controller install` of the new version updates the custom resource definitions. If you apply your own manifests, update them too: without the new fields `status.applyStartedAt` and `status.tasks` the controller cannot remember an unfinished apply or which tasks have run.

### Controller 1.2.0

**A refused registry names the next step.** When a registry refuses access, or can be refusing it, the message names the value `registryAuth.secretName` of the controller module.

**Messages and `kubectl get` changed.** Condition and event messages are reworded; reasons and condition types are the same. A script that matches a message text needs a check. `kubectl get` shows `Reason` and `Age` for all four kinds, and the message with `-o wide`. The columns that were there before keep their places.

**Two inputs that never worked are now refused.** A new `spec.registry` key of the Platform needs its major version, for example `opmodel.dev/catalogs/opm@v4`. A new ModuleInstance name has at most 63 characters of lowercase letters, digits and hyphens. Objects that exist already stay as they are. Check the manifests that you keep in Git.

The same holds for a Platform that has a registry key without a major and no status at all: it refuses label edits until the running controller has written its status, which it does by itself.

One case needs a step. A ModuleInstance with such a name that has no status at all, for example one created while no controller ran, refuses edits to its labels and finalizers. It never worked: delete it and create it again with a valid name.

**A failed render names your own fields.** `Ready` and its event now show one line for each problem, for example `spec.values.mesage: the module has no field "mesage", did you mean "message"?`. The reasons are the same. The message no longer holds positions in `spec.values`, and it shows at most 20 problems. The value of a field that the module marks as secret is never part of it. A failed registry request names the module; the registry's own answer is in the controller's debug log.

**A refused provider claim shows on the instance.** Look for the condition `ProviderClaimAccepted`. The instance stays `Ready`.

`opm controller install` of the new version updates the custom resource definitions.

### Controller 1.1.0

**A delete of a namespace with instances now finishes.** Before, the namespace stayed `Terminating` when an instance with `spec.prune: true` lost its ServiceAccount first. The controller needs two more rights for this: `get` on namespaces and `delete` on transformer registrations. `opm controller install` of the new version grants them. If you manage the controller's role yourself, add both. Without them a namespace delete behaves as before, with one difference: a provider with `spec.prune` false that other instances use now waits for them, so its namespace stays `Terminating` until they are gone.

**A delete of a provider that is in use now waits.** When other instances use what a provider offers, a delete of the provider's instance keeps all of it, also when `spec.prune` is false. The instance shows `Ready` `False` with reason `DependentsRemain` and names those instances. Delete them first, and the provider then goes by itself. Before you upgrade, know these points:

- Scripts, `kubectl delete --wait` and GitOps tools that prune wait on a held provider until its users are gone. Version 1.1.0 of the CLI and older run into their timeout and do not name the users.
- Instances that CLI 1.0.x applied last are not seen as users until you apply them again. A ModulePackage that uses a provider is never seen.
- Do not keep the force annotation below in Git: it switches this protection off.

To delete a provider anyway:

```sh
kubectl -n <namespace> annotate moduleinstance <name> opmodel.dev/force-provider-delete=true
```

Before, the provider's software was removed at once and the delete then hung.

**An instance with a missing ServiceAccount is no longer `Ready`.** When the ServiceAccount of an instance or a package does not exist, it shows `Ready` `False` with reason `ImpersonationFailed`, also when nothing changed. Before, it could stay `Ready` `True`. After the upgrade, check for such instances and create the ServiceAccount they name.

You can now start a retry: give the annotation `opmodel.dev/reconcile-requested-at` a new value. `opm controller install` updates the custom resource definitions that it needs.

### Controller 1.0.6

Install the CLI 1.1.0 and run `opm controller install`. Nothing changes for you if no module in your cluster registers its own catalog as a provider. `kubectl get transformerregistrations` lists the ones that do.

**An upgrade of a provider is now checked before anything is installed.** When the controller would refuse the new version, and instances depend on the provider, it installs nothing of that version. The old software and the old catalog keep working together. Before, the new software was installed first, and then the provider could drop out of the Platform. The instance of the provider shows `Ready` `False` with one of these reasons:

| Reason | What it means |
| --- | --- |
| `ProviderUpgradeRefused` | The new version does not pass the check. The message names the rule and the instances. Use a version that passes. |
| `DependentsRemain` | The new version no longer offers something that instances use. |
| `ProviderUpgradePending` | The check cannot be made now, for example because the registry does not answer. |

The controller tries again by itself, so a repaired version goes through with no further step.

**Instances that the CLI installed.** The controller counts them only when they were applied with the CLI 1.1.0 or newer. If such an instance depends on a provider, apply it once more after the upgrade.

**Install a provider through the controller.** The CLI 1.1.0 installs the software of such a module, but does not register it as a provider. An older CLI sends the registration too, but the controller never lets it serve instances. `kubectl` does not run this check either: when you change a registration by hand and the controller refuses it, the provider drops out of the Platform, as before.

### Controller 1.0.5

Install the CLI 1.0.5 and run `opm controller install`. It also updates the custom resource definitions. Most clusters need nothing more. Look at the second point if a module in your cluster registers its own catalog as a provider.

- **Modules can embed a data file.** The controller now installs a module that reads a file with CUE's `embed` attribute. Older versions stopped its render with an `@embed` error. See [Embed a data file](/docs/authoring/embed-a-data-file/).
- **A changed TransformerRegistration waits for its check.** Before, the Platform used the new catalog version at once, also when the check later refused it. Now it keeps the last accepted version until the new one is accepted. The new field `status.acceptedCatalog` names the version in use. When the check refuses the change, the Platform drops the provider, as before.

  A new version can be refused now where it slipped through before: when its catalog needs a newer shared catalog than your Platform has. The registration then shows the reason `BuildIncompatible`. Before you upgrade such a provider, move the shared catalog in the Platform first.

  To see which registrations your cluster has, and whether they are accepted:

  ```sh
  kubectl get transformerregistrations
  ```

### Controller 1.0.4

This version fixes known vulnerabilities in the standard library of Go and in a tracing library, which every older version contains. Upgrade soon in these two cases:

- The controller reaches its registry through a proxy whose own address starts with `https://`. The proxy could read a request that should be private ([GO-2026-7049](https://pkg.go.dev/vuln/GO-2026-7049)).
- The controller reads modules from a registry that you do not trust. Wrong JSON from it could use much memory ([GO-2026-7038](https://pkg.go.dev/vuln/GO-2026-7038)).

There is nothing to prepare. Install the CLI 1.0.4 and run `opm controller install`.

### Controller 1.0.2

After the upgrade, the controller applies some instances once. These are the instances that moved from the `opm` CLI to the controller and still carry `app.kubernetes.io/managed-by: opm-cli` on their objects. The apply sets the label to `opm-controller`. It also undoes every change that somebody made by hand on those objects.

1. List the instances:

   ```sh
   kubectl get moduleinstances -A -o custom-columns='NAMESPACE:.metadata.namespace,NAME:.metadata.name,OWNER:.spec.owner,DRIFTED:.status.conditions[?(@.type=="Drifted")].status'
   ```

2. Look at each instance where `DRIFTED` is `True` and `OWNER` is not `cli`. If somebody changed one of its objects by hand and you want to keep the change, put it in `spec.values` of the instance before you upgrade.

### The catalog

An upgrade of the controller does not move the catalog. The Platform decides which catalog build renders every instance of the cluster, and `opm controller install` leaves an existing Platform alone. To get the fixes of a newer catalog, set the version yourself:

```sh
kubectl patch platform cluster --type merge \
  -p '{"spec":{"registry":{"opmodel.dev/catalogs/opm@v4":{"version":"4.9.2"}}}}'
```

This edit reaches every instance at once. Before you make it, read the notes of each version between yours and the new one.

### Catalog 4.9.2

The render now stops on a restart or update setting that Kubernetes refuses for the workload. The cluster refused such an object before, so an instance that runs well has none of them:

| Workload | Refused settings |
| --- | --- |
| stateless | update strategy `OnDelete`, `partition`, restart policy `OnFailure` or `Never` |
| stateful | update strategy `Recreate`, `maxSurge`, restart policy `OnFailure` or `Never` |
| daemon | update strategy `Recreate`, `partition`, restart policy `OnFailure` or `Never` |
| task, scheduled task | restart policy `Always` |

- **`gotify` and `ntfy`.** Version `3.1.0` of both has this mistake. Move them to `3.1.1` first.
- **Your own modules.** For a stateful workload with `Recreate`, use `RollingUpdate`. With one replica, it also stops the old pod before it starts the new one.

### Catalog 4.9.1

Check three things:

- **Security settings of stateless workloads.** Older builds dropped `securityContext`, `hostPid` and `hostIpc` under `statelessWorkload`. With `4.9.1` they take effect, and the pods of such a component restart.
- **TLS and TCP routes.** They now render at `gateway.networking.k8s.io/v1`. TLS routes need Gateway API 1.5 or newer, TCP routes 1.6 or newer. A TLS route also needs at least one entry in `hostnames`, or the instance fails its render.
- **Autoscaling on a custom metric.** The target must be `averageValue`. With `averageUtilization` the instance fails its render; the cluster refused that object before.

## Related

- [Controller Reference](/docs/reference/controller/)
- [Platforms and catalogs](/docs/concepts/platforms-and-catalogs/)
- [Who owns an instance](/docs/concepts/who-owns-an-instance/)
- [Delete an instance safely](/docs/operating/delete-an-instance-safely/)
