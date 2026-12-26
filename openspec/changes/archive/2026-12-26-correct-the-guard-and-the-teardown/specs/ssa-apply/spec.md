## ADDED Requirements

### Requirement: A restore of the last applied render is not held by a leftover claim
The controller MUST tell the disk rule whether the render is the one last applied with success. A restore of that render, with no live StatefulSet, MUST go on when the claim the StatefulSet mounts exists. The controller's own role MUST NOT be needed to hold a right on PersistentVolumeClaims: a read that is refused leaves the check with what the live StatefulSet shows.

#### Scenario: A deleted StatefulSet beside a leftover claim
- **WHEN** the StatefulSet of an unchanged ModuleInstance is deleted, its claim exists, and another claim with the instance label is left beside it
- **THEN** the StatefulSet is created again
