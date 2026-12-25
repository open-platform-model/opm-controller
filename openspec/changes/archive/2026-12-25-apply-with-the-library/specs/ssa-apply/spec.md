## ADDED Requirements

### Requirement: A refused object writes nothing
Before the first write of an apply the controller MUST send every object as a server-side dry run. When the API server refuses one, the reconcile MUST write no object, MUST NOT record the apply and MUST name every refused object. An object that cannot be judged alone MUST NOT stop the apply: a kind the apply defines, a namespace it creates, a webhook without dry run, a missing right where it holds RBAC objects.

#### Scenario: One bad object
- **WHEN** one object of a render is invalid
- **THEN** no other object is changed

### Requirement: No answer writes nothing
When a dry run or the read of a live object gets no verdict (a server error, a throttle, a conflict, a timeout, a broken connection), the reconcile MUST write no object and MUST be retried as a transient failure. What the apply itself refuses before it writes MUST be asked before anything is removed, patched or deleted.

#### Scenario: A webhook is down
- **GIVEN** a render that brings no webhook
- **WHEN** the dry run of one object answers with a server error
- **THEN** no key is removed and no Job is deleted

#### Scenario: The app that brings the webhook
- **GIVEN** a render that holds a webhook configuration, an APIService or a definition with a conversion webhook
- **WHEN** the dry run of an object answers with a server error
- **THEN** the objects are applied one after the other, each with its own removal or deletion right before it, and only those the webhook refuses fail

### Requirement: What an apply cannot remove or keep is handled before it
For every object of the apply list, also an unchanged one, the controller MUST remove the Secret keys that the library names and apply the replica hand-over it returns, as the identity that applies, before the staged apply. The staged apply MUST take over the fields applied by `opm-cli`.

#### Scenario: A removed Secret key
- **WHEN** a key written with `stringData` leaves the render
- **THEN** the key is gone from the Secret and an event names it without its value

### Requirement: A finished task that changed is replaced
When the API server refuses the update of a live batch/v1 Job because a field cannot change, the controller MUST leave it when the task is unchanged, MUST replace it when the task changed, it is Complete or Failed and it is the instance's own, and MUST refuse the apply otherwise. It MUST NOT delete a Job that is taken in or adopted elsewhere. A delete carries UID and resourceVersion preconditions.

#### Scenario: A running task
- **WHEN** a changed Job meets one that still runs
- **THEN** nothing is written and the message says that the task runs

#### Scenario: One change, one replacement
- **WHEN** the same render is reconciled again after a replacement
- **THEN** the Job is not deleted again
