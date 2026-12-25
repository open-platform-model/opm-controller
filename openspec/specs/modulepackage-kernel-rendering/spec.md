# modulepackage-kernel-rendering

## Purpose

The `ModulePackage` reconciler renders its Flux-fetched package through the kernel-backed `KernelPackageRenderer` against the generated platform: a `#ModuleInstance` package that carries its own values is acquired through the kernel's on-disk acquisition and rendered through the single-build render with the leased platform record and its skew policy; rendering blocks inertly when no platform is generated, retries promptly when the platform changes, and packages of any other kind are rejected.

## Requirements

### Requirement: ModulePackage renders through the kernel against the generated platform

`KernelPackageRenderer` SHALL acquire the extracted package as a source-carrying instance through the kernel's on-disk acquisition and render it through the single-build render with the leased platform record and its skew policy.

#### Scenario: ModuleInstance package renders and applies

- **WHEN** a `ModulePackage` artifact holding a `#ModuleInstance` package is rendered while a generated platform is recorded
- **THEN** the rendered resources are applied and recorded as before

### Requirement: Block ModulePackage when no platform is generated

When the store holds no generated-module record, the package renderer SHALL return `ErrPlatformNotReady` after kind detection and before any build, and the reconciler SHALL set `Ready=False` reason `PlatformNotReady`.

#### Scenario: No platform present blocks the package inertly

- **WHEN** a `ModulePackage` is reconciled while no platform is recorded
- **THEN** its status carries `PlatformNotReady` and nothing is applied

### Requirement: Packages of any other kind are rejected

For a fetched package whose `kind` is anything other than `ModuleInstance`, the renderer SHALL return `ErrUnsupportedKind` and the reconciler SHALL surface `Ready=False` with reason `UnsupportedKind` and `Stalled=True`. The rejection SHALL NOT name speculative kinds: the kernel's `#ModuleInstance` shape gate (`oerrors.ErrWrongKind`, the sentinel the library's `opm/errors` package declares) is the detection mechanism, and the resulting error is generic.

#### Scenario: Wrong-kind package is rejected

- **WHEN** a `ModulePackage` whose fetched package has a `kind` other than `ModuleInstance` is reconciled
- **THEN** rendering returns an unsupported-kind error
- **AND** the status reflects `UnsupportedKind` and nothing is applied

### Requirement: The ModulePackage reconciler watches the Platform
The `ModulePackage` reconciler SHALL watch the `Platform` resource. On a Platform update, it SHALL re-enqueue all `ModulePackages` only when a field that a package render consumes differs between the old and the new object. Platform create and delete events SHALL re-enqueue.

#### Scenario: Blocked package retries when the platform is generated

- **WHEN** a `ModulePackage` is blocked with `PlatformNotReady` and a `Platform` is then applied and generated
- **THEN** the reconciler re-enqueues the `ModulePackage`
- **AND** on the next reconcile it renders and applies against the generated platform

### Requirement: ModulePackages are re-enqueued on the fields a package render consumes
As in requirement "The ModulePackage reconciler watches the Platform": A package render reads the same generated platform record as a ModuleInstance render, so the fields SHALL be the same ones the ModuleInstance Platform watch compares:
- the `Ready` condition's status
- the pin set: `status.packageIdentity` or `status.registry`
- `spec.skewPolicy`
- `status.observedGeneration`
- `status.controllerVersion`

#### Scenario: Packages re-render under a new pin set

- **WHEN** the Platform's `status.packageIdentity` changes because a claim became active, and the Platform's generation is unchanged
- **THEN** the reconciler re-enqueues every `ModulePackage`

### Requirement: The Platform status update and a controllerVersion change re-enqueue ModulePackages
As in requirement "ModulePackages are re-enqueued on the fields a package render consumes": The trigger SHALL include the Platform reconciler's own status update, which does not bump the Platform's generation. This lets packages blocked on `PlatformNotReady` retry promptly, not only on their interval requeue. A `status.controllerVersion` change SHALL re-enqueue because, after a controller upgrade, it is the only status change the regenerated Platform writes.

#### Scenario: A controller upgrade into an already-Ready Platform recovers blocked packages

- **GIVEN** a Platform that is already `Ready=True` with reason `Generated`, and a controller that restarts under a new version with an empty platform store
- **WHEN** the packages render before the platform is regenerated and report `PlatformNotReady`, and the Platform reconciler then regenerates the platform and writes a status whose only change is `status.controllerVersion`
- **THEN** the reconciler re-enqueues every `ModulePackage` and renders it on the next reconcile, without waiting for the interval requeue

### Requirement: A Platform update that changes none of the consumed fields enqueues no ModulePackage
As in requirement "ModulePackages are re-enqueued on the fields a package render consumes": A Platform update that changes none of these fields SHALL NOT enqueue any `ModulePackage`. Examples are a change to the `Ready` message, a change to its reason while it stays `False`, a `ContractsFulfilled` update, or a bump of `metadata.generation` alone. A `spec.skewPolicy` edit can render each package once under the previous policy before the `observedGeneration` write renders it under the new one.

#### Scenario: A message-only status write enqueues no package

- **WHEN** the Platform reconciler rewrites the `Ready` condition's message or updates `ContractsFulfilled`, and the `Ready` status, `packageIdentity`, `registry`, `skewPolicy`, `observedGeneration` and `controllerVersion` are unchanged
- **THEN** no `ModulePackage` is enqueued and no package renders

### Requirement: Unresolved demands are ResolutionFailed and a skew refusal is SkewRefused
The reconciler SHALL classify a refused render by its typed cause: unresolved platform demands and unmatched components SHALL be `ResolutionFailed`; a catalog-skew refusal SHALL be `SkewRefused` with a message naming the module path, the module's required build and the platform's build.
(Requirement: A duplicate identity is DuplicateIdentities and any other refusal is RenderFailed)

#### Scenario: Package demands contracts the platform does not provide

- **WHEN** a package renders against a platform whose catalogs do not provide contracts the module demands
- **THEN** the ModulePackage reports `Ready=False` with reason `ResolutionFailed` and `Stalled=True`, and a Warning event carries the unresolved-demands message

#### Scenario: Skew refusal is distinct

- **WHEN** the platform's policy is `Refuse` and the package's module requires a newer catalog build than the platform pins
- **THEN** the package reports `Ready=False` reason `SkewRefused` naming the path and both versions, applies nothing, and requeues on the stalled recheck interval

### Requirement: A duplicate identity is DuplicateIdentities and any other refusal is RenderFailed
The reconciler SHALL classify a refused render by its typed cause: a render whose compiled objects share one apply identity SHALL be `DuplicateIdentities` with the library's message naming each identity and every producing component and transformer (enhancement 0015, "One registration per module"); a transform failure, an over-subscribed provider contract, or any other refusal SHALL be `RenderFailed`.
(Requirement: Unresolved demands are ResolutionFailed and a skew refusal is SkewRefused)

#### Scenario: Duplicate identities are a refusal of their own

- **WHEN** a render's compiled objects share one apply identity
- **THEN** the object reports `Ready=False` with reason `DuplicateIdentities` and `Stalled=True`, the message names the identity and both producing components, nothing is applied, and the same reason is produced whether the render was a ModuleInstance's or a ModulePackage's

#### Scenario: Over-subscribed provider contract is a render failure

- **WHEN** the build refuses because two enabled catalogs provide the same provider-fulfilled contract
- **THEN** the package reports `RenderFailed` with the kernel's message naming the contract key and both catalogs

#### Scenario: Ordinary evaluation error keeps RenderFailed

- **WHEN** the render fails for a cause that is neither a resolution-class failure, a registry fetch failure, a skew refusal nor a duplicate identity
- **THEN** the ModulePackage reports `Ready=False` with reason `RenderFailed`

### Requirement: Every classified refusal stalls the object, emits a Warning event and requeues
Every classified refusal SHALL set `Ready=False` and `Stalled=True`, emit a Warning event and requeue on the stalled recheck interval; the ModuleInstance and ModulePackage classifiers SHALL route typed causes through one shared function so they cannot drift.

#### Scenario: A classified refusal stalls the object
- **WHEN** a render is refused with a classified cause
- **THEN** the object reports `Ready=False` and `Stalled=True`, a Warning event is emitted and the object requeues on the stalled recheck interval

### Requirement: A registry fetch failure is not a refusal and retries on the bounded backoff
A registry fetch failure (the library's typed `*oerrors.FetchError`) with no typed terminal cause is not a refusal: in any phase of the render it SHALL report `ResolutionFailed` without `Stalled` and retry on the bounded backoff, per the `reconcile-backoff` capability.

#### Scenario: Registry fetch failure during the render retries

- **WHEN** the render build fails with the library's typed registry fetch failure and no typed terminal cause
- **THEN** the ModulePackage reports `Ready=False` with reason `ResolutionFailed` and no `Stalled` condition, and requeues on the bounded backoff

### Requirement: A package whose values the module refuses fails when it loads
A ModulePackage whose values leave a required `#config` value unset, or do not fit `#config`, SHALL be refused when the package loads, with reason `ResolutionFailed`, `Ready=False` and `Stalled=True`. It SHALL NOT be retried on the registry backoff, and nothing SHALL be applied or pruned.

#### Scenario: Unset required value that no component reads

- **WHEN** a ModulePackage's module declares `#config: note: string` with no default, no component reads `note`, and the package's values do not set it
- **THEN** the ModulePackage reports `Ready=False` and `Stalled=True` with reason `ResolutionFailed`, the message names `values.note`, and no resource is applied

#### Scenario: A default that disagrees with the config default

- **WHEN** the module declares `#config: tier: string | *"a"` and the package's values hold `tier: string | *"b"`
- **THEN** the ModulePackage is refused and the message names `values.tier`

### Requirement: A package load failure is one line per problem with a position that does not move
The message SHALL hold one line for each finding of the library, the first problem first, each with at most one position. A position in a file of the package SHALL be written relative to the package's CUE module root, so the message of an unchanged package is the same on every reconcile. Findings left out SHALL be counted on a last line.

#### Scenario: The same package in another directory

- **WHEN** a refused package is loaded from two different extraction directories
- **THEN** both messages are equal and neither names an extraction directory

#### Scenario: A value of the wrong type

- **WHEN** a package's values hold `note: 7` for `#config: note: string`
- **THEN** the message is `values.note: got int 7, want string (instance.cue:<line>:<column>)`

### Requirement: The wording of a package failure does not change how it is classified
A registry fetch failure of the package load SHALL report `ResolutionFailed` and retry on the backoff, and its message SHALL name the module that was asked for.

#### Scenario: A registry fetch failure keeps its class

- **WHEN** the package load fails with the library's typed registry fetch failure
- **THEN** the failure retries on the backoff as before
