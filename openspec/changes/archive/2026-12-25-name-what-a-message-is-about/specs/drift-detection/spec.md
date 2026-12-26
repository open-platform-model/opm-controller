## ADDED Requirements

### Requirement: The drift message names the objects
The message of `Drifted=True` MUST name the drifted objects by kind, namespace and name, at most five of them and a count of the rest.

#### Scenario: One object was changed by hand
- **WHEN** a ConfigMap of an instance was changed by hand and drift is detected
- **THEN** the message of `Drifted` names that ConfigMap
