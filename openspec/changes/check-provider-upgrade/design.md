# Design

## Where the check sits

It takes the place of the shrink check: after the render and the identity decision, before drift detection, the apply guard, restore, the stored identity, apply and prune. A hold writes status only. `internal/providerclaim` holds the check and what the claim reconciler and the Platform reconciler read of a claim, so the three cannot differ. The manager hands the check the shared Kernel and the platform store; a reconciler without them does not start, and a reconcile without them holds the render.

## Order of the check

1. Not a claim, or the cluster does not hold the claim: proceed.
2. The rendered spec equals the stored spec and the stored claim is accepted for it: proceed, with no catalog acquisition.
3. A dropped contract that instances demand: hold (`DependentsRemain`), with no catalog acquisition.
4. No verdict: hold (`ProviderUpgradePending`).
5. Accepted: proceed.
6. Refused: hold (`ProviderUpgradeRefused`) only when the platform takes a build from the stored claim and instances demand a contract of its `spec.provides`; else proceed.

## Research & Decisions

### The provider's own instance
**Context**: its recorded demand is one render behind.
**Decision**: it counts only for a contract that both its recorded demand and its new render hold.
**Rationale**: what the upgrade stops demanding it cannot lose, and a demand only the new render holds was not counted before either. A held reconcile records the new demand, so from the next one a demand the new render adds does count.

### No verdict when nobody depends
**Decision**: hold all the same.
**Rationale**: applying a changed claim that nobody could judge lets the claim reconciler refuse it, which takes the provider out of the platform.

### A provider whose objects drift or are deleted while its upgrade is held
**Decision**: nothing is corrected or restored until the hold ends.
**Rationale**: the new render is not to be applied, and the applied one is not stored. `Drifted` and `Healthy` keep their last values.

### ModulePackage
**Decision**: no check.
**Rationale**: a claim is accepted only when the inventory of the ModuleInstance named by `spec.providerRef` holds it. A claim from a package is never accepted, so no instance can depend on it.

### What the check does not cover
A render that no longer holds the claim applies, and the claim's finalizer keeps the pruned claim. A change between the check and the apply is judged again by the claim reconciler.

## Reconcile phases

Source and Render are unchanged. Plan (Phase 4a) gains the claim check. Apply, Prune and Status run as before when the render is not held.
