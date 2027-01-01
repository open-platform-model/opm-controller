## MODIFIED Requirements

### Requirement: A stalled rollout requeues at the stalled recheck interval
When `Healthy` is `False` with reason `ProgressDeadlineExceeded`, the reconcile SHALL stop the fast requeue and requeue after the stalled recheck interval (30 minutes), or on the reconcile interval when that is sooner.

#### Scenario: A stalled rollout stops the fast requeue

- **WHEN** `Healthy` becomes `False` with reason `ProgressDeadlineExceeded` and the reconcile interval is longer than 30 minutes or `0`
- **THEN** the reconcile requeues after 30 minutes
