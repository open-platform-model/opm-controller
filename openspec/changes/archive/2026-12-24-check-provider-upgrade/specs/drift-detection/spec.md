## MODIFIED Requirements

### Requirement: A missing object is restored
An object that the render produces and that does not exist on the cluster is not drift, and the `Drifted` condition SHALL NOT report it. When a ModuleInstance reconcile renders, finds every digest unchanged, holds nothing back, and its dry-run shows that one or more rendered objects do not exist, the controller SHALL apply those missing objects through the identity that applies the instance.

#### Scenario: A deleted object is created again

- **GIVEN** a Ready ModuleInstance whose ConfigMap `foo` was deleted by hand
- **WHEN** the controller reconciles and renders with unchanged digests
- **THEN** ConfigMap `foo` exists again with the rendered content
- **AND** the outcome is `Applied` and `status.lastAppliedAt` moves

#### Scenario: Only the missing object is applied

- **GIVEN** a Ready ModuleInstance with ConfigMap `foo` deleted and ConfigMap `bar` modified by hand
- **WHEN** the controller reconciles and renders with unchanged digests
- **THEN** `foo` is created again
- **AND** `bar` keeps its modified content and `Drifted=True` reports it

#### Scenario: A finished Job with a TTL stays absent

- **GIVEN** a Ready ModuleInstance whose rendered Job sets `ttlSecondsAfterFinished` and no longer exists
- **WHEN** the controller reconciles and renders with unchanged digests
- **THEN** the Job is not created and the outcome is `NoOp`
- **AND** `status.inventory.entries` no longer lists the Job, and `status.inventory.digest` and `status.inventory.revision` keep their values
- **AND** `Healthy` is `True` with reason `RolledOut` when the other inventory objects are healthy

#### Scenario: A Job with a TTL that was removed before it ran

- **GIVEN** a Ready ModuleInstance whose rendered Job sets `ttlSecondsAfterFinished` and was deleted before any Pod of it ran
- **WHEN** the controller reconciles and renders with unchanged digests
- **THEN** the Job is not created, because the controller cannot tell it from a Job that finished
- **AND** the Job leaves `status.inventory.entries` and does not make the instance unhealthy

#### Scenario: A Job with a TTL that failed and expired

- **GIVEN** a ModuleInstance with `Healthy=False` because its rendered Job with `ttlSecondsAfterFinished` has condition `Failed`
- **WHEN** the cluster removes the Job and the controller reconciles with unchanged digests
- **THEN** the Job is not created, it leaves `status.inventory.entries`, and `Healthy` is judged over the remaining entries

#### Scenario: A missing Job without a TTL is created again

- **GIVEN** a Ready ModuleInstance whose rendered Job sets no `ttlSecondsAfterFinished` and was deleted
- **WHEN** the controller reconciles
- **THEN** the reconcile renders, the Job is created again and the outcome is `Applied`
- **AND** `status.inventory.entries` still lists the Job

#### Scenario: An expired Job beside a deleted object

- **GIVEN** a Ready ModuleInstance whose Job with a TTL expired and whose ConfigMap `foo` was deleted by hand
- **WHEN** the controller reconciles and renders with unchanged digests
- **THEN** `foo` is created again, the Job is not, and the outcome is `Applied`
- **AND** the new `status.inventory` lists `foo` and not the Job, with the digest of the rendered set

#### Scenario: A restore that fails

- **GIVEN** a Ready ModuleInstance whose ConfigMap `foo` was deleted by hand
- **WHEN** the controller reconciles, renders with unchanged digests, and the apply of `foo` fails
- **THEN** `Ready` is `False` with reason `ApplyFailed`, the reconcile requeues on the transient backoff and `status.nextRetryAt` is set

#### Scenario: Nothing is missing

- **GIVEN** a Ready ModuleInstance whose rendered objects all exist
- **WHEN** the controller reconciles and renders with unchanged digests
- **THEN** no apply is sent and the outcome is `NoOp`

#### Scenario: A taken-in object is applied by the restore step

- **GIVEN** a Ready ModuleInstance with unchanged digests, a rendered ConfigMap `foo` that exists outside `status.inventory` with the instance's adopt annotation and other data than the render, and an inventoried ConfigMap `bar` modified by hand
- **WHEN** the controller reconciles and renders
- **THEN** `foo` has the rendered content and is listed in `status.inventory`, and the outcome is `Applied`
- **AND** `bar` keeps its modified content, and `Drifted=True` names `bar` and does not name `foo`

## REMOVED Requirements

### Requirement: Drift detection skips a resource the reconcile withheld from apply
**Reason**: no single resource is withheld any more.
**Migration**: see "A held render runs no drift detection".

### Requirement: The refusal that withheld a resource carries the signal that drift does not
**Reason**: no single resource is withheld any more.
**Migration**: see "A held render runs no drift detection".

## ADDED Requirements

### Requirement: A held render runs no drift detection
A reconcile whose render is held back by the claim check MUST NOT run drift detection and MUST NOT restore an object. It SHALL leave the `Drifted` condition as it was.

#### Scenario: A changed object stays as it is
- **WHEN** an applied object was changed by hand and the render is held
- **THEN** no dry-run is sent and the object is not written
