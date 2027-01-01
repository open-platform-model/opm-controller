## Context

One function already answers whether an object is suspended, from its `spec.suspend` and its namespace. The instance reconcile asks it at the start and before the first write.

## Research & Decisions

### The namespace of the record
**Context**: A package often lies in `flux-system` and installs into another namespace.
**Explored**: The namespace of the record, and every namespace the package installs into.
**Decision**: The namespace of the record.
**Rationale**: It is one rule for both kinds, and `kubectl get modulepackages -n <namespace>` shows what an annotation reaches. The targets are known only after a render, and one package can have several.

### One path for both kinds
**Decision**: The events and the second look are shared by both reconciles.
**Rationale**: A difference between the two kinds would surprise a user who set one annotation.

### Before the source is read
**Decision**: A suspended package reads no source and fetches nothing, as with `spec.suspend`.
