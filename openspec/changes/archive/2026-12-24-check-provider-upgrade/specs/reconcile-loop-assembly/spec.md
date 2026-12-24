## MODIFIED Requirements

### Requirement: previousInstanceUUID is cleared only by a full success
`status.previousInstanceUUID` MUST be cleared in the status commit of a reconcile whose apply and prune succeeded, together with the new inventory, and MUST NOT be cleared by any other outcome: a failed or refused apply, a failed prune, a reconcile that applies nothing, or a recovered panic.
**Source**: owner decision of 2026-10-08 (the status holds the earlier and the new identity until the prune of that reconcile succeeded; then the earlier one is cleared).

#### Scenario: Full success settles the change
- **GIVEN** a ModuleInstance with `status.instanceUUID` `B` and `status.previousInstanceUUID` `A`
- **WHEN** a reconcile applies and prunes with success
- **THEN** `status.previousInstanceUUID` is empty and `status.instanceUUID` is `B`

#### Scenario: A refused apply keeps both identities
- **GIVEN** the same change of identity, not settled, and a render whose claim is held back because dependents remain
- **WHEN** the reconcile ends
- **THEN** `status.instanceUUID` is `B` and `status.previousInstanceUUID` is `A`

#### Scenario: A panic keeps both identities
- **GIVEN** the same change of identity, and a reconcile that panics after the identities were stored
- **WHEN** the panic was recorded as a failed attempt
- **THEN** `status.instanceUUID` is `B` and `status.previousInstanceUUID` is `A`

## REMOVED Requirements

### Requirement: The reconciler evaluates rendered resources and may withhold one
**Reason**: applying the rest of a module without its claim ran new software against the old catalog.
**Migration**: see "A held claim holds the whole render".

### Requirement: Withholding does not change the inventory
**Reason**: no single resource is withheld any more.
**Migration**: see "A held claim holds the whole render".

### Requirement: A reconcile that withheld a resource is not ready and not a no-op
**Reason**: no single resource is withheld any more.
**Migration**: see "A held claim holds the whole render".

## ADDED Requirements

### Requirement: A held claim holds the whole render
When the check of a rendered claim holds it (capability `registration-removal-guard`), the reconciler SHALL end before drift detection, restore, the stored identity, apply and prune. It SHALL report `Ready=False`, SHALL NOT report a no-op and SHALL requeue on the transient backoff. The inventory, the digests and both identities SHALL keep their values.

#### Scenario: Nothing but status is written
- **WHEN** a render is held
- **THEN** no object of the render is applied or deleted, and `status.inventory` is unchanged

#### Scenario: A render that is not held behaves as before
- **WHEN** a render holds no claim
- **THEN** apply, inventory, prune and the reported outcome are unaffected by the check
