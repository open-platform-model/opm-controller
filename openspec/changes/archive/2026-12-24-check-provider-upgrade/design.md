# Design

## Where the check sits

It takes the place of the shrink check: after the render and the identity decision, before drift detection, the apply guard, restore, the stored identity, apply and prune. A hold writes status only. `internal/providerclaim` holds the check and what the claim reconciler and the Platform reconciler read of a claim, so the three cannot differ. The manager hands the check the shared Kernel and the platform store; a reconciler without them does not start, and a reconcile without them holds the render.

## Order of the check

What could be lost is asked first, and the claim is judged only then.

1. Not a claim, or the cluster does not hold the claim: proceed.
2. The rendered spec equals the stored spec and the stored claim is accepted for it: proceed.
3. A dropped contract that instances demand: hold (`DependentsRemain`).
4. The platform takes no build from the stored claim, or no instance demands its `spec.provides`: proceed, with no catalog acquisition, no platform lease and no verdict.
5. Judge. Accepted: proceed. Refused: hold (`ProviderUpgradeRefused`). No verdict: hold (`ProviderUpgradePending`).

A claim that the inventory records and the render no longer holds is held (`DependentsRemain`) when the platform takes a build from it and other instances demand its `spec.provides`.

## Research & Decisions

### The provider's own instance
**Context**: its recorded demand is one render behind.
**Decision**: it counts only for a contract that both its recorded demand and its new render hold.
**Rationale**: what the upgrade stops demanding it cannot lose, and a demand only the new render holds was not counted before either. A held reconcile records the new demand, so from the next one a demand the new render adds does count.

### No verdict when nobody depends
**Decision**: apply, without judging.
**Rationale**: an accepted claim applies and a refused one that nobody depends on applies, so no verdict can change the outcome.

### A render without the claim
**Context**: the prune deletes the claim and its finalizer keeps it, with its old catalog, while the new software runs.
**Decision**: hold it while other instances depend on the claim. Deleting the instance keeps the finalizer behaviour.

### The demand of a held reconcile
**Decision**: record the recorded and the new demand together.
**Rationale**: the applied version still runs and still needs what it demands.

### A provider whose objects drift or are deleted while its upgrade is held
**Decision**: nothing is corrected or restored until the hold ends.
**Rationale**: the new render is not to be applied, and the applied one is not stored. `Drifted` and `Healthy` keep their last values.

### ModulePackage
**Decision**: no check.
**Rationale**: a claim is accepted only when the inventory of the ModuleInstance named by `spec.providerRef` holds it. A claim from a package is never accepted, so no instance can depend on it.

### What the check does not cover
A change between the check and the apply is judged again by the claim reconciler.

## Reconcile phases

Source and Render are unchanged. Plan (Phase 4a) gains the claim check. Apply, Prune and Status run as before when the render is not held.
