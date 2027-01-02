---
title: "Undo hand edits"
description: "Let the controller put back what somebody changed in the cluster, or only name it."
type: how-to
weight: 24
---

The controller can put back a value that somebody changed with `kubectl`, within seconds. This is off unless you turn it on, for one instance or package at a time. Kubernetes does the same for the Pods of a Deployment: delete one, and it returns. Here it holds for the fields of every object that the module renders. Where the comparison stops: some changes stay on purpose, and [step 5](#steps) lists them.

## Before you begin

- The instance belongs to the controller. In an instance with `spec.owner: cli` nothing is put back.
- The ServiceAccount of the instance may `get`, `list`, `watch`, `create`, `patch` and `delete` each kind that the module renders. Without `list` and `watch` an edit is found only when the controller looks at the whole app, every 10 minutes unless set, and every 5 minutes for a ModulePackage.

## Steps

1. Look first at what would go.

   Set `spec.rollout.driftCorrection` to `Report`. The controller then names the hand edits and changes nothing:

   ```bash
   kubectl patch moduleinstance shop -n shop --type=merge \
     -p '{"spec":{"rollout":{"driftCorrection":"Report"}}}'
   kubectl get moduleinstance shop -n shop \
     -o jsonpath='{.status.conditions[?(@.type=="Drifted")].message}'
   ```

   The message names up to five objects, each with up to five of its fields and the program that changed them, and the number of the others. It names fields and no values, because a value can be a password. Where the entries of a list have no name, it says `[an entry]`. One exception: when Kubernetes or a policy refuses the comparison itself, the reason is `DriftCheckForbidden`. Its message is their answer word for word, and can quote a value.

2. Keep what you need.

   Put a change that you want to keep into the values of the instance, or into the module. When neither has a setting for it, name the field on the object, in the form in which step 1 printed it:

   ```yaml
   metadata:
     annotations:
       opmodel.dev/unmanaged-fields: |
         .spec.replicas
         .spec.template.spec.containers[name="shop"].image
   ```

   For a changed port, name the whole list, `.spec.ports` in a Service. The number is a part of the name of an entry, so OPM would add the port of the module beside yours, and Kubernetes refuses that. The apply then fails and names the annotation. Name the whole list too where step 1 printed `[an entry]`.

   OPM leaves these fields alone in every apply, also with a new version of the module. Above, a new version brings no new image any more. A program such as Kyverno can set the annotation too. It is gone when the object is deleted. When the module sets the annotation itself, only the lines of the module count, and lines added by hand do not: name the field in the module.

3. Turn it on.

   ```bash
   kubectl patch moduleinstance shop -n shop --type=merge \
     -p '{"spec":{"rollout":{"driftCorrection":"Undo"}}}'
   ```

   A ModulePackage has the same field. The values are `None` (as when it is left out), `Report` and `Undo`.

4. Choose how often the whole app is looked at.

   The controller watches the objects, so an edit usually goes back at once. It also compares the whole app from time to time, for edits that it missed while it was down. `spec.interval` sets how often, for example `5m`.

5. Know what stays.

   | Change | What happens |
   | --- | --- |
   | A value that the module sets, changed by any program | It goes back |
   | Something added with `kubectl`, such as a label or a variable | It is removed |
   | Something added by another program | It stays |
   | `kubectl rollout restart` | The restart stays |
   | `kubectl scale`, where the module sets no number of replicas | The number stays, and nothing names it |
   | A finalizer or an owner that somebody added | It stays, and nothing names it |
   | A disk that was made larger | It stays larger |
   | A volume of a StatefulSet that was moved to another claim | It stays, because the data is there now. `Drifted` names it |
   | A volume of a Deployment that was moved to another claim | It goes back. The Pods start again with the claim of the module, and the other claim is kept |
   | An annotation that begins with `opmodel.dev/` and that the module does not set | It stays |
   | The [mark `opmodel.dev/keep`](/docs/operating/deletion-and-pruning/#mark-an-object-so-that-it-stays), set by hand | It stays, also when the module writes another value |
   | A deleted object | It is created again. A finished Job is not run again, except in the [cases below](#keep-a-finished-task-from-running-twice) |

6. Stop it in an emergency.

   Set `spec.suspend` to `true`. The controller then leaves the whole instance alone until you remove it. To stop it for all apps of a namespace, [suspend the namespace](/docs/operating/suspend-or-protect-a-namespace/). Edits that you make meanwhile go back afterwards.

### Keep a finished task from running twice

Set `ttlSecondsAfterFinished` on the Job in the module. Kubernetes then removes the finished Job, and the controller does not create the same Job again, whoever deletes it. Three limits:

- A change in the Job itself, such as another image or another `ttlSecondsAfterFinished`, makes it a new task, and it runs. So write the task so that a second run does no harm.
- After a ModulePackage [took over from a ModuleInstance](/docs/operating/ownership-on-apply/), the Job runs once more.
- A Job that is deleted before it finished does not run again either. To run it, change the Job.

Without that setting, a failed Job that somebody deletes runs again, and a finished one in these cases:

- with the next version of the app, also when the version changes nothing in the Job,
- when it was deleted while the app was suspended or the controller was not running, and the app was not healthy for another reason,
- when the controller did not see that it finished, and the app was not healthy for another reason. That happens when the ServiceAccount may not `list` and `watch` Jobs, or when the connection to the API server was cut in that moment, and the Job is deleted soon after it finished.

## Check that it worked

Change something that the module sets, and read the events:

```bash
kubectl scale deployment shop -n shop --replicas=1
kubectl get events -n shop --field-selector reason=DriftUndone
```

The number goes back within seconds, and one `DriftUndone` event names the object, the field and the program. For a field that was removed, and for `kubectl scale --replicas=0`, it names no program, because Kubernetes does not record one. `Drifted` is `False` with the reason `InSync`.

Another result has a reason of its own:

- **`WatchForbidden`:** the ServiceAccount may not `list` or `watch` a kind. The message names the right.
- **`DriftUndoGivenUp`:** another program set its value again each time. The controller waits longer after each try, from 10 seconds up to one hour, and stops after 20 tries. Decide which of the two owns the field. Then name it in `opmodel.dev/unmanaged-fields`, or stop the other program and [ask for a reconcile](/docs/diagnostics/controller-conditions/#ask-for-a-reconcile). The flags `--drift-max-tries` and `--drift-max-pause` of the controller change the limits.
- **`UnmanagedFieldNotFound`,** an event: a line of `opmodel.dev/unmanaged-fields` names no field. Write it as Kubernetes prints it, `containers[name="shop"]` and not `containers[0]`.

While `Ready` is `False`, for example because a new version fails, nothing is put back. `Drifted` is then `Unknown` with the reason of `Ready`, unless it already named a difference. A deleted object needs the module again. When the registry does not answer, the object comes back later, and other edits still go back.

## Related

- [Controller conditions](/docs/diagnostics/controller-conditions/) lists every reason.
- [Ownership on apply](/docs/operating/ownership-on-apply/) explains which objects the controller writes at all.
- [Wait until an app works](/docs/operating/wait-until-an-app-works/)
