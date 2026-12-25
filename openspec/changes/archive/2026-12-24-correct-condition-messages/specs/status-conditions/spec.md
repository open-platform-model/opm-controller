## MODIFIED Requirements

### Requirement: The ApplyRefused message carries the library messages
The status package SHALL define the reason constant `ApplyRefused`. A ModuleInstance or ModulePackage reconcile that the apply verdict refuses MUST set `Ready=False` with that reason and MUST NOT set `Stalled`. The message MUST carry, for each refused object, the message the library words for the refusal, with owners named (at most ten objects, and fewer when the messages would take the text past 1024 characters; then the number of the rest).

#### Scenario: The reason on a refused apply
- **GIVEN** a ModuleInstance whose render names a live ConfigMap `team-a/settings` that OPM does not manage
- **WHEN** the controller reconciles
- **THEN** `Ready` is `False` with reason `ApplyRefused` and `Stalled` is absent
- **AND** the message contains the library's message for `ConfigMap/team-a/settings`, which names the `opmodel.dev/adopt` annotation and the instance's UUID
