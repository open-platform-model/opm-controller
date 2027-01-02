## Context

The library answers what to apply when the annotation names fields: `fieldowner.KeepUnmanaged` takes the live and the rendered object and returns a copy of the render with the live value in each named field, or without the field when a program other than `kubectl` holds it. It also returns the fields that differ and the lines that name none.

The controller asks the API server about an object in several places: the disk guard, the preflight, the take-over of entries, the comparison, the additions, the apply itself.

## Goals / Non-Goals

**Goals:** one meaning in every place, and no value lost that somebody writes while the controller applies.

**Non-Goals:** a field in the CR that names fields of an object. A comparison for a ModulePackage.

## Research & Decisions

### Each place asks anew with the object that it read

**Decision**: the render goes through all layers unchanged. Whoever reads the live object asks `KeepUnmanaged` with exactly that one, before any other question of the library.
**Alternatives considered**: replacing the objects once at the start of a reconcile. The live value would be seconds old at the apply, and an object that is created anew would be made from the copy, in which fields can be missing.

The comparison reads an object once more only when the object or the render has the annotation, or when the API server refused the dry run. So an object without it costs the same number of requests. The ownership verdict already reads each object, and from that read come the notes about a comparison.

### The apply holds on to the version that was read

**Decision**: what is applied in place of the render carries the `resourceVersion` of the object that the values came from. A conflict means: read, ask again, apply, at most five times.
**Rationale**: else a value that another program writes between the read and the apply would be put back, although it is named. A forced apply does not notice that by itself.

It carries the `uid` too, because a version alone does not stop the API server from creating an object that was deleted in between. Flux takes each conflict for an immutable field, and with `forceConflicts` it would delete the object for it. So the client through which Flux writes hands this refusal on as an error of another type.

Objects without the annotation are sent without a version, as before. An undo that still meets a conflict is tried again after 10 seconds and does not count as a try of a fight.

### What is made anew

An object that does not exist, one that `forceConflicts` deletes and creates, and a replaced Job are created from the render. OPM so sets a named field once.

### What is said

The fields that were left alone and differ stand at the end of the `Applied` event, and with `Report` or `Undo` at the end of the message of `Drifted`. A line that names no field gives a Warning event when the object is applied, when the instance renders, and when the object itself was edited while its edits are watched. A periodic look emits none.

### A refused apply

A named field that the API server requires and that the live object lacks makes the apply invalid. The message of the API server names the field, and it stands in `Ready` after an apply. For an undo `Drifted` named only the reason `Invalid`, because a message can quote a value. It now names the fields of the refusal, which hold no value.

## Interfaces

```yaml
metadata:
  annotations:
    opmodel.dev/unmanaged-fields: |
      .spec.replicas
      .spec.template.spec.containers[name="shop"].image
```

Event `Applied`: `Applied 3 resources (0 created, 1 updated, 2 unchanged); Deployment shop/web: leaves .spec.replicas alone (opmodel.dev/unmanaged-fields)`.

Event `UnmanagedFieldNotFound`, Warning: `Deployment shop/web: opmodel.dev/unmanaged-fields: no field ".spec.replica" that can be left alone`.

`Drifted` `False` `InSync`: `every object is as the module describes it; Deployment shop/web: leaves .spec.replicas alone (opmodel.dev/unmanaged-fields)`.

Reconcile phases: Plan and Apply. Source, Render, Prune: none. Status: no new field.

## Risks / Trade-offs

- [The annotation is set in the moment of an apply] -> it counts from the next one.
- [Somebody names a field that a new version needs to change] -> that is what the annotation asks for, and each apply says so.
- [Flux changes the ownership of an object before it applies it, which makes the version old] -> that is one of the five attempts.
