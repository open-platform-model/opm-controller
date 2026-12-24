## ADDED Requirements

### Requirement: A terminating namespace removes the claim of its provider
When the namespace of a deleting provider instance with `spec.prune: true` is being deleted, the controller SHALL delete the claim that names the instance as provider with its own identity and release the claim's guard finalizer, also when other instances demand its contracts, because the provider's software goes with the namespace. It SHALL record a warning event on the claim that names those instances. A claim it may not delete SHALL be treated as any other object outside the namespace.

#### Scenario: The namespace of a provider in use is deleted
- **WHEN** the namespace of a provider is deleted while another instance uses it
- **THEN** the claim is removed, the provider instance does not hold the namespace, and a warning event names the other instance
