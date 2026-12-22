## ADDED Requirements

### Requirement: A stopping controller gives up its leader lease
On a stop signal the controller SHALL release its leader lease after its reconcilers have returned, and SHALL write nothing to the cluster after the release. The termination grace period of its pod SHALL stay below the graceful shutdown timeout of the manager, so a reconcile that does not end in time is killed and the lease expires.

#### Scenario: The controller is stopped
- **WHEN** the controller pod gets a stop signal and its reconcilers return within the grace period
- **THEN** the lease has no holder once the pod is gone, and the next pod takes it without waiting for the lease to expire

#### Scenario: A reconcile outlives the grace period
- **WHEN** a reconcile still runs at the end of the grace period
- **THEN** the pod is killed with the lease held, and the next pod takes the lease when it expires
