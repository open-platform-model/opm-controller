## ADDED Requirements

### Requirement: A terminating namespace removes the claim of its provider
A deletion in a terminating namespace SHALL NOT be held for the users of its provider, whose software goes with the namespace. With `spec.prune: true` the controller SHALL delete the claim that names the instance as provider with its own identity and release the guard finalizer; a claim it may not delete counts as any object outside the namespace. It SHALL name the users in a warning event on the claim.

#### Scenario: The namespace of a provider in use is deleted
- **WHEN** the namespace of a provider is deleted while another instance uses it
- **THEN** the claim is removed, the provider instance does not hold the namespace, and a warning event names the other instance

#### Scenario: Prune is off
- **WHEN** the namespace of a provider in use with `spec.prune: false` is deleted
- **THEN** the finalizer is released, the claim stays, and a warning event on it names the other instance
