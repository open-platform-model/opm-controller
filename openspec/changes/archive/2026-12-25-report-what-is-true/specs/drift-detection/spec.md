## ADDED Requirements

### Requirement: A confirmed Forbidden read ends Ready
When a reconcile of a ModuleInstance that would write nothing is refused as `Forbidden` on the read of its own objects, it MUST set `Ready=False`, with reason `ImpersonationFailed` under a ServiceAccount and `ApplyFailed` otherwise, and name `spec.serviceAccountName`. Where `Ready` was `True`, it MUST do so only when the refusal is seen again at least 30 seconds after the first one. Another read error MUST NOT change `Ready`. A skipped render whose health reads are refused MUST render.

#### Scenario: A hand-over without rights
- **GIVEN** an instance with no verdict yet and unchanged digests, whose objects may not be read
- **WHEN** it is reconciled
- **THEN** it is `Ready=False` and the message names `spec.serviceAccountName`

#### Scenario: A refusal for a moment
- **WHEN** one read of a Ready instance is refused and the next one succeeds
- **THEN** `Ready` stays `True`
