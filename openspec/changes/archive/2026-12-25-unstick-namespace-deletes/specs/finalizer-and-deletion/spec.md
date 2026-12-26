## MODIFIED Requirements

### Requirement: Objects outside a terminating namespace are still pruned
In a terminating namespace the controller SHALL prune the entries outside it under the rules of a live one. When they cannot be removed because the ServiceAccount is missing or refused, the finalizer SHALL stay, and the `Ready` message SHALL name those objects, at most ten and a count of the rest, and the ways out.

#### Scenario: A cluster-scoped object can be removed
- **WHEN** an instance in a terminating namespace records a ClusterRole that its identity may delete
- **THEN** the ClusterRole is deleted and the finalizer is released once it is gone

#### Scenario: A cluster-scoped object cannot be removed
- **WHEN** the ServiceAccount is gone and no binding allows its name to delete the ClusterRole
- **THEN** the finalizer stays and the message names the ClusterRole and the ways out

## ADDED Requirements

### Requirement: The rights of a gone ServiceAccount are used in a terminating namespace
In a terminating namespace, when the ServiceAccount is gone and the force-delete-orphan annotation is not set, the controller SHALL try the cleanup under the name of that ServiceAccount, without requiring that it exists, so that what RBAC still allows that name is removed. It SHALL NOT use its own identity for these entries.

#### Scenario: The ServiceAccount is gone and its rights stand
- **WHEN** the ServiceAccount is gone and a ClusterRoleBinding still allows its name to get and delete the ClusterRole
- **THEN** the ClusterRole is deleted and the finalizer is released

### Requirement: A stalled deletion is looked at again after a minute
A deletion stalled with `DeletionSAMissing` or `ImpersonationFailed` MUST be reconciled again after one minute, so that a change that nothing watches, such as the delete of its namespace, takes effect soon.

#### Scenario: The namespace is deleted after the stall
- **WHEN** a deletion is stalled and the delete of its namespace begins
- **THEN** the next recheck, at most a minute later, judges it as a deletion in a terminating namespace
