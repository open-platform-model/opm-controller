## REMOVED Requirements

### Requirement: A claim gets the same verdict on both paths of the provider-set derivation

**Reason**: The second path, the deprecated fold, answers a catalog that is built against a core from before the `provides` field. Core major 1 has no such release that builds a catalog, and a platform on core 1 does not build with a catalog on an old core 2 release. So the controller cannot reach the fold with a real catalog.

**Migration**: The requirement "A claim is accepted through the provider set that core computes" keeps the path of the field. Library keeps the rule for an older core pin in its own offline test.

### Requirement: A registry-backed integration spec runs the reconciler once with each kind of catalog

**Reason**: One kind of catalog is left after the move.

**Migration**: The requirement "A registry-backed integration spec proves the acceptance on the backup claim" holds the integration spec.

### Requirement: The old catalog is the published backup fixture and the new catalog moves its core pin

**Reason**: No old catalog exists on core major 1. The backup catalog fixture pins core `v1.2.0`, which is the library's `ProvidesSince`.

**Migration**: None. The integration spec uses the backup fixture tree with its core pin at `ProvidesSince`.

### Requirement: Each integration spec asserts the facts that select its path

**Reason**: Its scenario is on the old catalog, which is gone.

**Migration**: The requirement "A registry-backed integration spec proves the acceptance on the backup claim" asserts the facts of the path of the field.

### Requirement: A broken premise fails the spec that relies on it

**Reason**: It protects the old-catalog case, which is gone.

**Migration**: None. The premise of the remaining spec is asserted in that spec.

## ADDED Requirements

### Requirement: A claim is accepted through the provider set that core computes
Acceptance SHALL accept a claim on a catalog whose provider set the library reads from the `provides` field that core computes, which a catalog built against core `1.2.0` or later carries.

#### Scenario: A claim on a catalog built against a newer core is accepted through the decoded field

- **WHEN** the claim rendered by `backup_provider` is judged against the `backup` fixture tree with its core pin at exactly `ProvidesSince`
- **THEN** the catalog carries a `provides` field equal to its derived provider set, which is exactly `opmodel.dev/catalogs/opm/traits/backup@v1alpha1`
- **AND** the reconciler records `accepted: true` and `Ready=True` with reason `Accepted`

### Requirement: A registry-backed integration spec proves the acceptance on the backup claim
As in requirement "A claim is accepted through the provider set that core computes": A registry-backed integration spec SHALL run the `TransformerRegistrationReconciler` on the claim that `backup_provider` renders, against a generated platform, with the `backup` fixture tree at a core pin of exactly the library's `ProvidesSince`. It SHALL assert that the pin is not older than `ProvidesSince` and that the `provides` field equals the derived provider set.

#### Scenario: The spec fails when its premise breaks

- **WHEN** the core pin of the `backup` fixture tree is older than `ProvidesSince`, or the catalog carries no `provides` field
- **THEN** the spec fails and names that premise
