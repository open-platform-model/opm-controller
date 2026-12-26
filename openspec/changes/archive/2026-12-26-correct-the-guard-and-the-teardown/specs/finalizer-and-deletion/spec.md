## ADDED Requirements

### Requirement: A try as a gone ServiceAccount says what it left
In a terminating namespace the controller SHALL try the cleanup under the name of a gone ServiceAccount only while no earlier reconcile of the deletion recorded a wait. After a refusal the `Ready` message MUST name only the objects that are left and the refused request.

#### Scenario: A recorded wait
- **WHEN** a deletion waits with `DeletionInProgress` in a terminating namespace and its ServiceAccount is deleted
- **THEN** the finalizer is removed without a read or a delete, with a `DeletionUnconfirmed` event

#### Scenario: Rights for some of the objects
- **WHEN** the name of the gone ServiceAccount may delete one of two ClusterRoles
- **THEN** that one is deleted and the message names the other and the missing right
