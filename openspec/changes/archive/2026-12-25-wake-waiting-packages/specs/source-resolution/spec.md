## MODIFIED Requirements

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

## ADDED Requirements

### Requirement: A failed source or download is retried soon
A source that is not ready and an artifact that could not be fetched MUST be retried after the backoff of a transient failure, which starts at a few seconds, and never later than `spec.interval`.

#### Scenario: A download fails
- **WHEN** the artifact of a ready source cannot be downloaded
- **THEN** `status.nextRetryAt` is seconds away on the first failure
