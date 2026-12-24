## Why

An accepted and active claim that is edited to another catalog or version changes the platform at once, before the edit is judged, because the Platform reads the build from the spec. When the judgement waits (the platform is not ready), the unjudged edit also reads as accepted (issue open-platform-model/opm-controller#233).

## What Changes

- `TransformerRegistration` gets the optional field `status.acceptedCatalog`: the catalog build that the platform uses for the claim. Acceptance sets it, a refusal clears it, a waiting or held check leaves it.
- The Platform takes a claim's build from that field and never from the spec.
- A claim whose edit is not yet accepted keeps holding the catalog it contributes against a second claim.
- A claim that moves to another catalog with the same contracts is not refused against the catalog it leaves.
- A transient registry failure no longer holds a claim whose catalog or version differs from the accepted build.

An edit that is judged and refused still un-accepts the claim, so the provider leaves the platform. Another behaviour for that is not part of this change.

SemVer: PATCH. A new optional status field; no spec change.

## User stories

- As a platform operator, I want the platform to run only catalog builds that were accepted, so that an edit cannot change every render before it is checked.

## Enhancement

None.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `registration-acceptance`: the accepted build is recorded, cleared and held.
- `transformer-registration-crd`: the status carries the accepted build.
- `registration-driven-regeneration`: the platform is a function of the accepted builds.

## Impact

API type `TransformerRegistration` (CRD, deepcopy, the controller module's CRD data). Reconcilers `TransformerRegistration` and `Platform`.
