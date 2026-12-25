## MODIFIED Requirements

### Requirement: Each package's module is written to a directory named by the package identity
The controller SHALL write each package's module under the platform directory (`--platform-dir`, default `/tmp/opm-platform`) in a directory named by the package identity, so packages of different active-claim sets never share one. The identity SHALL include the UID of the Platform object. The name SHALL be stable, bounded and filesystem-safe.

#### Scenario: Two identities for one generation get separate directories

- **WHEN** a package is generated for generation N with no active claim and another for generation N with one active claim
- **THEN** the two occupy different directories and neither overwrites the other
