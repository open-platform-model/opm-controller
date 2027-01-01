## Why

Sometimes another program, or a person, shall own one field of an object: a policy that gives every app five pods, or an image that is held back by hand. The controller takes such a field back at the next version, and with `driftCorrection: Undo` within seconds. There is no way to say "leave this one alone" without changing the module.

## What Changes

- An object can carry the annotation `opmodel.dev/unmanaged-fields`. Each line names one field as Kubernetes prints it in a conflict, such as `.spec.template.spec.containers[name="shop"].image`.
- The value of such a field in the cluster stays: at each apply of a ModuleInstance or a ModulePackage, when a hand edit is undone, and in the comparison, so it is no drift either. The rest of the object is managed as before.
- The annotation counts on the object in the cluster, whoever set it, and in the render, which wins.
- The controller names the fields that it left alone and that differ from the module: in the `Applied` event, and in `Drifted` with `Report` or `Undo`.
- A line that names no field stops nothing. A Warning event `UnmanagedFieldNotFound` names it.
- An undo that the API server refuses as invalid now says in `Drifted` which field is invalid.

SemVer: MINOR. No API field. Objects without the annotation are handled as before.

What a line means is decided in the library (`opm/k8s/fieldowner`, `KeepUnmanaged`), so the CLI behaves the same.

## User stories

- As an operator, I want to hold one value by hand through new versions, without a copy of the module.
- As an administrator, I want my policy engine and OPM to work on one object without a fight.

## Enhancement

None.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `ssa-apply`: an apply leaves the named fields alone.
- `drift-detection`: a named field is no drift.
- `drift-correction`: an undo leaves it alone, and the condition names it.
- `events-emission`: what was left alone, and a line that names no field.

## Impact

`internal/apply`, `internal/reconcile`, `internal/status` (one reason), the version of the library.
