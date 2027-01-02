# ADR-023: Undo of Edits as an Opt-In, with a Watch

## Status

Accepted

Replaces [ADR-012](012-drift-detection-only.md) for an instance that asks for it, and the part of [ADR-019](019-fixed-requeue-interval-for-module-instances.md) that refuses a watch on applied objects, for the same instances. Without the setting both stand as they are. The decision is cheap to reverse for a user: take the setting off.

## Context

ADR-012 reports a changed value and leaves it, because a controller that corrects fights every webhook and controller that writes the same field. It named an opt-in for later. ADR-019 noticed a change by polling, and refused a watch because of its memory, its rights and the events of the controller's own writes.

A team that treats the module as the only source wants an edit gone, and soon: an edit that stays for half an hour has already been used. Polling cannot give seconds. A render takes seconds and a render slot, so an undo that renders would let every edit queue behind the renders of others. The rendered objects can hold secret values, so they cannot be stored in the cluster to compare with.

The options for noticing an edit were a shorter interval, a watch on whole objects, and a watch on their metadata.

## Decision

`spec.rollout.driftCorrection: Undo` on a `ModuleInstance` makes the controller put changed values back. Absent and `None` mean what ADR-012 says.

The controller then watches the metadata of the objects of that instance, in one watch for each kind and namespace, narrowed by the label of the instance identity. It watches as the identity that applies. Each edit, of a Secret too, changes `managedFields` or the generation, so the metadata is enough, and values stay out of the memory of the watch. Status writes are left out.

The edited object is compared with the last render, which stays in the memory of the process. It is used only under the test that lets a reconcile skip its render, so an undo never writes the objects of another version. After a start the controller renders each such instance once.

The write goes through the checks of a normal apply, one object at a time and never with force. An entry that another program holds and that makes the API server refuse the apply is taken from any program, not from `kubectl` only. One event for each object names the fields and the programs.

`Report` is the same without the write, so that it names exactly what `Undo` would put back. With both, `Drifted` always gives an answer, `False` too, and says when a right to watch is missing.

An object names the fields that stay as they are with the annotation `opmodel.dev/unmanaged-fields`, not the CR. The annotation then counts for every writer of OPM, and a policy engine can set it beside the value that it holds. What a line means is decided in the library. The apply of such an object carries the version that was read, so a value that is written in the same moment is not put back.

A `ModulePackage` gets all of it with the same field. Its controller has watches of its own, because an instance and a package can share a name. An edit is compared only while the source serves the artifact of the last render. Without the field a package is not compared at all.

A shorter interval was not chosen because it costs a dry run for every object each time and still reacts late. A watch on whole objects was not chosen because of its memory.

## Consequences

**Positive:** An edit is undone within seconds, without a render, and the event says what was undone and who wrote it.

**Positive:** An instance without the setting costs nothing more than before.

**Negative:** The controller holds the render and the watches of each instance with the setting in memory. 500 watches for 100 instances were measured at about 45 MB.

**Negative:** An edit made on purpose in an emergency goes back too. `spec.suspend` stops it. A volume of a Deployment that was moved to another claim by hand goes back within seconds, and the pods restart on the claim of the module. A StatefulSet stays on the claim it was moved to, because the check of its disks refuses every apply that would leave the data behind; `Drifted` names it.

**Negative:** Each write of the controller comes back as an event of the watch and costs one comparison of that object.

**Security:** No new right of the controller. A ServiceAccount that applies an instance needs `list` and `watch` on the kinds of the module for an undo within seconds. Without them the instance stays Ready, and an edit goes back with the periodic comparison. Messages and events name fields and programs, never values.

**Trade-off:** A program that sets its own value again after each undo starts a fight that the controller cannot win. So the pauses between two undos double from 10 seconds to one hour, and after 20 undos the controller gives in and reports the program. The count stays in the memory of the process: a write for each try would cost more than a new beginning after a restart.

Related: [012-drift-detection-only.md](012-drift-detection-only.md), [019-fixed-requeue-interval-for-module-instances.md](019-fixed-requeue-interval-for-module-instances.md), [../docs/RENDERING.md](../docs/RENDERING.md)
