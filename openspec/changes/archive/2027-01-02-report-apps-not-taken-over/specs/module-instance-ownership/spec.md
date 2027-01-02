## MODIFIED Requirements

### Requirement: The label update waits for a drift detection that works
When drift detection fails, the controller SHALL NOT apply an unchanged render to update the managed-by label, because it does not know which Jobs expired. The next reconcile that renders decides again. What `Ready` says then stands in requirement "An app that was not taken over is not Ready".

#### Scenario: The dry-run fails after a takeover

- **WHEN** a reconcile with unchanged digests reads the value of the cli on an object and the dry-run of drift detection fails with an error that can pass by itself, such as a timeout
- **THEN** nothing is applied and `Ready` does not change

## ADDED Requirements

### Requirement: An app that was not taken over is not Ready
When a reconcile with unchanged digests finds a ModuleInstance that was not taken over, and the API server refuses the dry-run of an object for good (an answer 400, 403, 405, 413 or 422), the controller SHALL set `Ready=False` with reason `NotTakenOver` in that reconcile, and a message that names the object and what was refused. It SHALL apply nothing, SHALL NOT set `Stalled`, and SHALL try again on its backoff.

#### Scenario: The account may only read
- **GIVEN** an app that the cli applied, with a ServiceAccount that may read its objects and not change them
- **WHEN** `spec.owner` changes from `cli` to `controller` and the controller reconciles
- **THEN** `Ready` is `False` with reason `NotTakenOver`, and was never `True` for that generation
- **AND** the message names the ServiceAccount, the object and the missing right, and no object is changed

#### Scenario: The right is given later
- **WHEN** the ServiceAccount then gets the right
- **THEN** the controller takes the app over without any further action, and `Ready` is `True`

#### Scenario: A policy refuses
- **WHEN** an admission policy answers that an object of such an app is invalid
- **THEN** `Ready` is `False` with reason `NotTakenOver`, and the message names the policy

#### Scenario: A failure that passes by itself
- **WHEN** the dry-run of such an app fails with a timeout, a server error or a conflict, or because a webhook does not answer
- **THEN** `Ready` is what it was without this requirement, and not `NotTakenOver`

#### Scenario: Such a failure after a refusal
- **GIVEN** an app that reports `NotTakenOver`
- **WHEN** the next dry-run fails with an error that can pass by itself
- **THEN** `Ready` stays `False` with reason `NotTakenOver` and the same message

#### Scenario: Given to the controller long ago
- **GIVEN** an app that an earlier controller reported as `Ready=True` and never took over, with such a ServiceAccount
- **WHEN** this controller reconciles it
- **THEN** `Ready` is `False` with reason `NotTakenOver`

#### Scenario: An app that the controller runs loses a right
- **GIVEN** an app that the controller took over, with a finished Job that still carries the value of the cli
- **WHEN** its ServiceAccount loses the right to change an object
- **THEN** `Ready` stays `True` and `Drifted` is `Unknown` with reason `DriftCheckForbidden`

#### Scenario: The same with Undo
- **GIVEN** such an app with `spec.rollout.driftCorrection: Undo`
- **WHEN** the controller tries again and again
- **THEN** `Ready` stays `False` with reason `NotTakenOver` until the app is taken over, and nothing is applied

### Requirement: The label of the cli is no hand edit
While a ModuleInstance is not taken over, drift detection SHALL NOT report the managed-by label of the cli on an object as a difference. Every other difference SHALL be reported.

#### Scenario: A policy refuses one object, and nobody edited another one
- **WHEN** an app is not taken over, because a policy answers that one of its objects is invalid
- **THEN** there is no `Drifted`, although the other objects still name the cli

#### Scenario: A hand edit beside it
- **GIVEN** such an app
- **WHEN** somebody changes a field of another object
- **THEN** `Drifted` is `True` with reason `DriftDetected`, and names that field and not the label

### Requirement: The labels say whether an app was taken over
A ModuleInstance was not taken over while an object of its inventory carries the managed-by value of the cli and none carries the one of the controller. Jobs SHALL count for neither, because a finished Job can keep its label for good.

#### Scenario: A webhook writes the value of the cli back
- **GIVEN** an app that the controller runs, and one object of it that a webhook gave the value of the cli again
- **WHEN** the ServiceAccount loses the right to change an object
- **THEN** `Ready` stays `True`
