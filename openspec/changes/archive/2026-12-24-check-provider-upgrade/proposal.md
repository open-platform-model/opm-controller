## Why

A provider module installs its software and a `TransformerRegistration` that names its catalog. The controller judged the registration after the apply. A refused upgrade then left two bad choices: drop the provider, which strands the instances that use it, or keep the old catalog beside new software that may not understand its objects. The check for a dropped contract held back only the registration, which made that second mix.

## What Changes

- Before a ModuleInstance reconcile applies anything, it judges a changed or unaccepted rendered claim with the library package `opm/registration`, when instances depend on the provider.
- A claim that would be refused while instances depend on the provider holds back the whole render, with `Ready=False` and reason `ProviderUpgradeRefused`.
- A claim that has to be judged and cannot be judged now holds back the whole render, with reason `ProviderUpgradePending`.
- A render that no longer holds a claim that other instances depend on is held back, with reason `DependentsRemain`.
- A held reconcile records the old and the new contract demand together.
- A dropped, demanded contract now holds back the whole render too, not only the claim. The reason stays `DependentsRemain`.
- The claim reconciler judges with the same library rules. Its verdicts do not change.

SemVer: PATCH. No API or CRD field changes.

## User stories

- As a platform operator, I want a provider upgrade that the platform cannot take to change nothing, so that the instances that use the provider keep working.

## Enhancement

None.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `registration-removal-guard`: a refused provider upgrade applies nothing.
- `reconcile-loop-assembly`: a held render replaces the withheld resource.
- `drift-detection`: a held render runs no drift check.
- `status-conditions`: two new reasons.

## Impact

ModuleInstance reconcile, the manager wiring, the claim reconciler (same verdicts from the library). Needs a library release with `opm/registration`.
