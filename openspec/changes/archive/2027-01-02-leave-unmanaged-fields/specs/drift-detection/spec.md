## ADDED Requirements

### Requirement: A field that an object names is no drift
Drift detection SHALL compare an object with what an apply would leave it as, so a field that `opmodel.dev/unmanaged-fields` names MUST NOT make it drifted, with every setting of `driftCorrection`. The other fields SHALL be compared as before. It sends no more requests than before for an object without the annotation whose dry run the API server accepts.

#### Scenario: Only the named field differs
- **GIVEN** a ModuleInstance without `driftCorrection` whose Deployment was scaled and names `.spec.replicas`
- **WHEN** drift detection runs
- **THEN** `Drifted` is not `True`

#### Scenario: Another field differs too
- **WHEN** the image was changed as well
- **THEN** `Drifted` names the image and not the replicas
