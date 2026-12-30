## ADDED Requirements

### Requirement: A keep mark that the apply leaves is no drift
Drift detection MUST compare an object with what an apply would send. An `opmodel.dev/keep` that a user set by hand over a rendered `false` MUST NOT be drift, and neither MUST a rendered `false` that the live object lacks. Every other difference of the object MUST still be drift. Drift detection MUST send its additional read only for an object whose render says `false`, and a read that fails MUST count as a failed drift check.

#### Scenario: A mark set by hand
- **GIVEN** a Ready ModuleInstance whose module writes `false` on a ConfigMap that a user marked `true` by hand
- **WHEN** a reconcile without a change runs
- **THEN** `Drifted` is not `True`

#### Scenario: Another change of the same object
- **GIVEN** that ConfigMap with a changed key in its data too
- **WHEN** a reconcile without a change runs
- **THEN** `Drifted` is `True` and names the ConfigMap
