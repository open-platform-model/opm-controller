# Design

`accept` writes `status.acceptedCatalog` in the same patch as the verdict, and `refuse` sets it to nil. `deferVerdict` and `holdVerdict` do not touch it. One helper returns it, and the Platform's three reads of a claim (package identity, entries, watch predicate) use the helper. The predicate therefore does not wake the Platform on an edit, and does wake it when the acceptance moves.

## Research & Decisions

### A claim accepted before the field existed
**Decision**: the helper falls back to the spec for an accepted claim with no field.
**Rationale**: it is what the controller did before. A backfill would guess which build was judged. Every claim is judged again when the manager starts, so the field appears at the first acceptance. An edit made before that acceptance behaves as before.

### Readers of the claim spec that do not follow the accepted build
**Context**: other code reads `spec.catalog`, `spec.version` or `spec.provides` of an accepted claim.
**Decision**: only the duplicate check also reads the contributed catalog. Without it an unjudged edit would free the old catalog, and a second claim could put another build of it into the platform.
**Rationale**: the contract check needs no change, because the built platform's provider count still includes the contributed catalog. The deletion guard and the shrink guard keep reading `spec.provides`: the status records no contracts.

### An edit that moves to another catalog with the same contracts
The old catalog stays in the platform while the edit is judged, so the check against the platform can count it as another provider and refuse the claim (`ContractSubscribed`). The claim then leaves the platform and is accepted at a later check. Keeping the provider through such a refusal belongs to the separate design of refused edits.

## Reconcile phases

Source, Render, Apply and Prune are unchanged. A render reads the package identity, which now holds accepted builds. Status gets one field.
