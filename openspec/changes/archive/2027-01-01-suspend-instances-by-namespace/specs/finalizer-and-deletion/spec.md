## MODIFIED Requirements

### Requirement: The controller role may read a namespace and delete a claim
The controller's ClusterRole SHALL grant `get`, `list` and `watch` on `namespaces`, and no other verb on them, and `delete` on `transformerregistrations`, in every form the role ships in.

#### Scenario: The role ships with both rights
- **WHEN** the manifests and the module data are generated
- **THEN** both hold the two rights

#### Scenario: The role cannot change a namespace
- **WHEN** the manifests and the module data are generated
- **THEN** neither holds a verb on `namespaces` other than `get`, `list` and `watch`
