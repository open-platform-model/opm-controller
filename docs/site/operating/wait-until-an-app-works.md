---
title: "Wait until an app works"
description: "Let a script, a pipeline or another package wait until an app is healthy."
type: how-to
weight: 26
---

The controller reports two things about an app. `Ready` says that the objects were applied. `Healthy` says that they work: the Pods run, the disks are bound, the Jobs have finished. A Deployment has the same difference between "accepted" and "available". Here one condition speaks for all objects of the app. To wait for a working app, wait for `Healthy`.

## Before you begin

- The instance or package belongs to the controller.
- Each object can say whether it works. A custom resource does so with its own `Ready` condition.

## Steps

1. Wait in a script.

   ```bash
   kubectl wait moduleinstance/shop -n shop --for=condition=Healthy --timeout=5m
   ```

   The command answers for the version that you applied last, not for an earlier one. One case is different: a package whose new artifact waits for another package. `Healthy` then speaks of the applied version, and `Reconciling` names the wait. It waits for the whole time also when a Job has failed. To stop early then, read the reason as in step 4.

2. Let one package wait for another.

   A ModulePackage waits for the packages in `spec.dependsOn`. With `waitFor: Healthy` it waits until the other one works, and not only until it is applied:

   ```yaml
   apiVersion: opmodel.dev/v1alpha1
   kind: ModulePackage
   metadata:
     name: shop
     namespace: shop
   spec:
     dependsOn:
       - name: database
         waitFor: Healthy
   ```

   The shop is installed when the database works. When the database fails later, the shop stays `Ready` and is looked after. Only a new version of the shop waits, and it goes on by itself. Without `waitFor` the package waits for `Ready`.

   One commit can change both packages. With `waitFor: Healthy` the shop then waits until the database runs its new version and works. This holds for what the source of the database already serves: with two sources, the one of the shop can be read first. With `waitFor: Ready` the shop does not wait for the new version of the database.

   While it waits, `Reconciling` is `True` with the reason `DependencyNotHealthy`, and the message names the other package.

3. Let Flux wait.

   A Flux Kustomization with `wait: true` waits for `Ready` only. To make it wait until a ModuleInstance works, add a check to the Kustomization:

   ```yaml
   spec:
     wait: true
     healthCheckExprs:
       - apiVersion: opmodel.dev/v1alpha1
         kind: ModuleInstance
         current: >-
           status.conditions.exists(e, e.type == 'Healthy' && e.status == 'True'
           && e.observedGeneration == metadata.generation)
   ```

4. Read why an app is not healthy.

   ```bash
   kubectl get moduleinstance shop -n shop \
     -o jsonpath='{.status.conditions[?(@.type=="Healthy")]}'
   ```

   | Reason | Meaning |
   | --- | --- |
   | `RolledOut` | Every object works |
   | `NotRolledOut` | Some objects do not work yet. The message names them |
   | `JobFailed` | A Job ended in failure. Kubernetes does not try it again |
   | `ProgressDeadlineExceeded` | A Deployment did not get ready in its own time limit |

   After `JobFailed`, read the log of the Job, repair the cause, and apply a version that changes the Job.

   A failed Job with `ttlSecondsAfterFinished` does not stay. Kubernetes removes it and its log after that time, and the app can then read `RolledOut` although the Job failed. So choose a time that is long enough for you to see the failure.

## Check that it worked

`kubectl wait` prints `condition met` and ends with `0`. When the time is over, it ends with an error.

In the first 10 minutes after an apply the controller looks every 5 to 10 seconds, so `Healthy` follows the app closely. Later it looks every 2 minutes. An app that has failed is looked at every `spec.interval`, at the latest after 30 minutes. To get the quick looks again, [ask for a reconcile](/docs/diagnostics/controller-conditions/#ask-for-a-reconcile). A healthy app is judged again every `spec.interval`, so a later crash shows after that time at the latest.

## Related

- [Controller conditions](/docs/diagnostics/controller-conditions/) lists every reason.
- [Undo hand edits](/docs/operating/undo-hand-edits/)
