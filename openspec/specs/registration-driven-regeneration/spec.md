# registration-driven-regeneration Specification

## Purpose

Define what the controller-generated platform package is a function of once claims can be active, what wakes it, how it is identified, and how long a generated package remains readable. Enhancement 0015 ("The platform package regenerates edge-triggered and level-computed, keyed by generation plus the active-claim set; blast radius accepted") states the function and the triggers; D17 states the unit the controller holds.

Judging a claim is not part of this capability. Acceptance and activation decide `status.accepted` and `status.active`; this capability consumes the result.

## Requirements

### Requirement: Regeneration is edge-triggered by every input

The controller SHALL wake regeneration when the `Platform` CR changes and when any `TransformerRegistration` changes, so a claim activating does not wait for an unrelated reconcile. Bursts SHALL coalesce: several claims becoming active together SHALL converge in one or a few regenerations rather than one per claim.

#### Scenario: Activating a claim wakes regeneration

- **WHEN** a claim transitions to active
- **THEN** the platform package is regenerated without the `Platform` CR being edited

#### Scenario: A burst of activations coalesces

- **WHEN** several claims become active in quick succession
- **THEN** the number of regenerations is bounded well below the number of claims, and the final package reflects all of them

### Requirement: A generated package is identified by its inputs

Each generated package SHALL carry an identity derived from the `Platform` CR's generation and the sorted set of active claims' catalog coordinates. Two packages generated from the same inputs SHALL carry the same identity, and any change to either input SHALL yield a different one. The identity SHALL be readable from `Platform` status, and every render SHALL report the identity of the package it consumed.

#### Scenario: A claim change yields a new identity without a spec change

- **WHEN** a claim activates while the `Platform` CR's generation is unchanged
- **THEN** the regenerated package carries a different identity than the previous one

#### Scenario: A render reports what it consumed

- **WHEN** a render completes
- **THEN** the identity of the package it built against is reported, so the render is attributable to an exact registry state

### Requirement: A package stays readable while a render holds it

A generated package SHALL remain readable for as long as any render is consuming it, even after a newer package has been generated. Regeneration SHALL NOT invalidate a render already in progress, and a package SHALL be reclaimed only once nothing holds it.

#### Scenario: Regeneration during a render does not disturb it

- **WHEN** a package is regenerated while a render is reading the previous one
- **THEN** that render completes against the package it started with

#### Scenario: A superseded package is reclaimed once released

- **WHEN** the last render holding a superseded package finishes
- **THEN** that package is reclaimed

### Requirement: The platform package is generated from the Platform spec and the accepted and active claims
The controller SHALL generate the platform package from exactly two inputs: the `Platform` CR's spec, and the set of claims that are both accepted and active. Each claim SHALL contribute the catalog build of its last acceptance (`status.acceptedCatalog`), not the build its spec names. A platform with no active claims SHALL generate the package it would have generated from its spec alone.

#### Scenario: An active claim's catalog reaches the generated package

- **WHEN** a claim becomes active
- **THEN** the regenerated package carries that provider catalog as a registry entry at the claim's accepted version

#### Scenario: No active claims leaves generation unchanged

- **WHEN** no claim is active
- **THEN** the generated package is a function of the `Platform` spec alone

#### Scenario: An edit that is not judged changes nothing

- **WHEN** an active claim's `spec.version` or `spec.catalog` is changed and no verdict has been reached for the edit
- **THEN** the package identity and the registry entries keep the accepted build

#### Scenario: An accepted edit regenerates the package

- **WHEN** the edit is accepted
- **THEN** the platform package is regenerated with the new build

#### Scenario: A claim accepted before the field existed follows its spec

- **WHEN** an active claim with `status.accepted` true and no `status.acceptedCatalog` is read
- **THEN** it contributes the catalog and version of its spec

### Requirement: Generation computes from the current state, never from the waking event
The controller SHALL generate the platform package from exactly two inputs: the `Platform` CR's spec, and the set of claims that are both accepted and active. Generation SHALL compute from the current state of both, never from the content of the event that woke it, so that repeated or reordered events yield the same package.

#### Scenario: Generation ignores the waking event's content

- **WHEN** regeneration is woken by a stale or duplicated event
- **THEN** the package computed matches the one the current state implies

### Requirement: A claim whose deletion is blocked remains in the active set
A claim whose deletion is blocked SHALL remain in the active set until the block releases. A deletion timestamp alone SHALL NOT remove a claim's catalog from the generated package: while the block holds, the claim's dependents are still rendering against that catalog, and dropping it would abandon them through the very door the block exists to close. Once the block releases the claim leaves the active set as any deleted claim does.

#### Scenario: A blocked claim's catalog survives regeneration

- **WHEN** the package is regenerated while an active claim is terminating and its deletion is blocked
- **THEN** the regenerated package still carries that claim's catalog, and its dependents keep rendering

#### Scenario: A released claim leaves the active set

- **WHEN** a terminating claim's block releases
- **THEN** the next regenerated package no longer carries that claim's catalog

### Requirement: The Platform status carries the union of the authored subscriptions and the active claims' catalogs with the source of each entry
`Platform` status SHALL carry the resolved union of the registry the platform is running: the subscriptions its spec authored and the catalogs its active claims contributed. An entry SHALL indicate which of the two it came from, so an operator can tell an authored subscription from one a provider registered.

#### Scenario: The union shows both sources

- **WHEN** a platform has an authored subscription and an active claim
- **THEN** the status union lists both, distinguishing which is which

#### Scenario: The union follows the active set

- **WHEN** a claim stops being active
- **THEN** the union no longer lists its catalog

### Requirement: The Platform status shows the pinned version and whether the transformers of an entry register
`Platform` status SHALL carry the resolved union of the registry the platform is running: the subscriptions its spec authored and the catalogs its active claims contributed. An entry SHALL also carry the version the package pins it at and whether its transformers register, because a disabled subscription belongs in the union, it is still pinned and imported, but contributes no transformer, and a union read without that distinction overstates what the platform runs.

#### Scenario: A disabled subscription is listed as not registering

- **WHEN** a platform authors a subscription with transformer registration disabled
- **THEN** the status union lists its catalog and marks it as contributing no transformer

### Requirement: A catalog version is read in its bare spelling

The controller SHALL read every catalog version that a subscription or a claim names in its bare SemVer spelling, the spelling the generated platform module stamps: `0.1.0` and `v0.1.0` SHALL be the same version. The package identity SHALL use that spelling for each claim coordinate, and the status union SHALL record it for each entry.

#### Scenario: A spelling-only version edit keeps the identity

- **WHEN** an active claim's `spec.version` changes from `0.1.0` to `v0.1.0`
- **THEN** `status.packageIdentity` keeps its value, and the platform package is not regenerated

#### Scenario: A v-prefixed version is listed bare

- **WHEN** a subscription names `v2.0.0-alpha.3` and an active claim names `v0.1.0`
- **THEN** the status union lists their versions as `2.0.0-alpha.3` and `0.1.0`
