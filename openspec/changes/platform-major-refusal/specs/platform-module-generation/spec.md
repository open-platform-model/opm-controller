## MODIFIED Requirements

### Requirement: A build that fails sets Ready=False with reason BuildFailed
The Ready condition SHALL reflect the outcome: Ready=False with reason `BuildFailed`, with the error naming the failing dependency, entry or inventory field, when a pinned build does not exist (closure derivation or build), an entry's key disagrees with its imported catalog's declared module path, the build fails otherwise, or the inventory cannot be read. A build that the kernel refuses for a core major mismatch SHALL report reason `CoreMajorMismatch` instead.

#### Scenario: Nonexistent pin surfaces on the CR

- **WHEN** `spec.registry` names a catalog version that is not published
- **THEN** the Platform CR reports Ready=False with reason `BuildFailed` and a message naming the catalog path and version
