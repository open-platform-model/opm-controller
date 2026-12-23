## MODIFIED Requirements

### Requirement: The controller declares no ownership rule of its own for an apply
The controller MUST declare no ownership rule of its own for an apply: it compares no managed-by label, no UUID label and no adopt annotation itself to decide which object it may write.
It reads the managed-by label for one other question: whether an apply of an unchanged render has to update that label. It asks this only for objects the verdict allows, and it MUST take the values from the library's `opm/k8s/labels` package.
**Source**: enhancement 0012 ("The library owns the whole deletion sequence but only the per-object verdict and the order for apply" and "The apply guard runs on every apply, refusing foreign objects outside the inventory and any object adopted by another instance; a per-object adopt annotation is its only override").

#### Scenario: No ownership rule of the controller's own
- **WHEN** the controller decides whether it may write a cluster object on behalf of a ModuleInstance or a ModulePackage
- **THEN** it compares no managed-by label, no UUID label and no adopt annotation itself
