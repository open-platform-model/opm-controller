## Purpose

Define how the controller looks up the OCIRepository, GitRepository or Bucket source of a release and returns its artifact URL, revision and digest, which typed errors it returns, and which source changes enqueue reconciliation.

## Requirements

### Requirement: OCIRepository lookup
The `internal/source` package MUST provide a `Resolve` function that accepts a controller-runtime client, a `SourceReference`, and a release namespace, and returns artifact metadata or a typed error. The function MUST support OCIRepository, GitRepository, and Bucket source kinds.

#### Scenario: Source exists and is ready
- **WHEN** the referenced source (OCIRepository, GitRepository, or Bucket) exists, has `Ready=True`, and has a non-nil `status.artifact`
- **THEN** `Resolve` returns an `ArtifactRef` containing the artifact URL, revision, and digest

#### Scenario: Source not found
- **WHEN** the referenced source does not exist
- **THEN** `Resolve` returns an error wrapping `ErrSourceNotFound`

#### Scenario: Source exists but not ready
- **WHEN** the referenced source exists but has `Ready=False` or `Ready=Unknown`
- **THEN** `Resolve` returns an error wrapping `ErrSourceNotReady`

#### Scenario: Source ready but no artifact
- **WHEN** the referenced source has `Ready=True` but `status.artifact` is nil
- **THEN** `Resolve` returns an error wrapping `ErrSourceNotReady`

#### Scenario: Unsupported source kind
- **WHEN** the `SourceReference.Kind` is not one of `OCIRepository`, `GitRepository`, or `Bucket`
- **THEN** `Resolve` returns an error wrapping `ErrUnsupportedSourceKind`

### Requirement: ArtifactRef carries full metadata
The `ArtifactRef` struct MUST expose the artifact URL, revision string, and digest string extracted from the source object's `status.artifact`.

#### Scenario: All fields populated
- **WHEN** a source has a valid `status.artifact` with URL, revision, and checksum
- **THEN** the returned `ArtifactRef` exposes all three fields

### Requirement: Source watch triggers reconciliation
The `ReleaseReconciler` MUST watch OCIRepository, GitRepository, and Bucket objects and enqueue reconciliation for any Release that references a changed source. A source changed when its artifact revision or digest changed, or when it turned `Ready=True`. A Release of another namespace that names the source in `spec.sourceRef.namespace` MUST be enqueued as one of the same namespace is.

#### Scenario: Source artifact updates
- **WHEN** a source object's `status.artifact` changes (new revision/digest)
- **THEN** all Release objects referencing that source are enqueued for reconciliation

#### Scenario: Source turns Ready
- **WHEN** a source that was not ready turns `Ready=True` with the artifact it had
- **THEN** all Release objects referencing that source are enqueued for reconciliation

#### Scenario: Source in another namespace
- **WHEN** the artifact changes of a source that a Release of another namespace references
- **THEN** that Release is enqueued for reconciliation

### Requirement: Typed source errors
The package MUST define sentinel errors `ErrSourceNotFound`, `ErrSourceNotReady`, and `ErrUnsupportedSourceKind` so callers can classify failures for condition reporting.

#### Scenario: Error classification
- **WHEN** the caller receives an error from `Resolve`
- **THEN** it can use `errors.Is` to distinguish `ErrSourceNotFound`, `ErrSourceNotReady`, and `ErrUnsupportedSourceKind`

### Requirement: A failed source or download is retried soon
A source that is not ready and an artifact that could not be fetched MUST be retried after the backoff of a transient failure, which starts at a few seconds, and never later than `spec.interval`.

#### Scenario: A download fails
- **WHEN** the artifact of a ready source cannot be downloaded
- **THEN** `status.nextRetryAt` is seconds away on the first failure
