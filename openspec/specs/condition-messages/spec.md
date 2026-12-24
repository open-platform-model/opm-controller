# condition-messages Specification

## Purpose

What a condition, an event and kubectl get tell a user about an object.

## Requirements

### Requirement: A message caused by the Platform names it
When a ModuleInstance or a ModulePackage cannot render because no platform is held, the message SHALL say whether the Platform `cluster` does not exist, is not ready (with its reason) or is not built yet, and SHALL name a `kubectl get platform cluster` command.

#### Scenario: The Platform does not exist

- **WHEN** an instance is reconciled while there is no Platform `cluster`
- **THEN** `Ready` is `False` with reason `PlatformNotReady` and the message says that the Platform `cluster` does not exist

#### Scenario: A disabled catalog

- **WHEN** a render has an unresolved demand that belongs to a catalog with `enable: false`
- **THEN** the message names the Platform and that catalog

### Requirement: A catalog is advised only when the advice is certain
When nothing defines a demand, the message SHALL advise enabling a catalog only when it is the one known catalog whose path the contract name starts with, and SHALL otherwise name what is missing and a command that shows the Platform. The first line of a refused render SHALL hold the first problem.

#### Scenario: Two majors of one catalog

- **WHEN** one major of a catalog is disabled and another is known
- **THEN** the message advises neither

### Requirement: Another instance is named by namespace and name
An ownership message of an apply, a prune or a deletion SHALL name another owner by namespace and name when a ModuleInstance or a ModulePackage records that identity in its status, and by the identity only when none does. An identity the object itself records SHALL be called an earlier identity of this instance.

#### Scenario: An object of another instance

- **WHEN** an apply is refused for an object that belongs to a recorded instance
- **THEN** the message names that instance's namespace and name

#### Scenario: An object of an earlier identity

- **WHEN** an apply is refused for an object that carries the identity this object had before
- **THEN** the message says that it is an earlier identity of this instance and how to take the object over

### Requirement: A refused provider claim shows on its instance
A controller-owned ModuleInstance that holds a refused TransformerRegistration naming it SHALL carry `ProviderClaimAccepted=False` with the claim's reason and a command that shows the claim. `Ready` SHALL NOT change for it, and the condition SHALL be removed when no claim is refused and when the controller stops handling the instance.

#### Scenario: A second provider of one catalog

- **WHEN** the claim of an instance is refused with `DuplicateClaim`
- **THEN** the instance carries `ProviderClaimAccepted=False` with reason `DuplicateClaim` and stays `Ready`

#### Scenario: Handed over to the CLI

- **WHEN** an instance with the condition gets `spec.owner: cli`
- **THEN** the condition is removed

### Requirement: kubectl get shows why
The four kinds SHALL have the printer columns `Ready`, `Reason` and `Age`, and `Message` at priority 1. The columns a kind had before SHALL keep their places, and `Age` SHALL be last. A retry time SHALL print as a timestamp.

#### Scenario: A failed object

- **WHEN** a user runs `kubectl get` on a failed object
- **THEN** the reason of `Ready` and the age are shown

### Requirement: Inputs that can never work are refused
The API server SHALL refuse a new `spec.registry` key without a major version, naming how to add it, and a new ModuleInstance name that is not a DNS label of at most 63 characters. A stored object SHALL accept status writes and edits that add no such key. A `spec.type` other than `kubernetes` SHALL be accepted and named in the Platform's Ready message.

#### Scenario: A key without a major

- **WHEN** a Platform is written with the key `opmodel.dev/catalogs/opm`
- **THEN** it is refused with a message that says to add the major

#### Scenario: A name with a dot

- **WHEN** a ModuleInstance named `dot.name` is created
- **THEN** it is refused

#### Scenario: A stored key without a major

- **WHEN** a stored Platform holds such a key and the controller writes its status
- **THEN** the write is accepted
