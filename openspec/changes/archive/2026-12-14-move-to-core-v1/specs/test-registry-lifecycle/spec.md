## ADDED Requirements

### Requirement: A spec that waits for an older published build skips with its reason
A registry-backed spec that needs a published catalog build older than the build that the fixtures pin SHALL skip with that reason while the build that it names equals the fixtures' build, also under `OPM_TEST_REGISTRY_FORCE=1`: a build that is not published yet is no missing prerequisite. The spec SHALL run when the fixtures pin a later build.

#### Scenario: A spec that waits for an older build skips under the force flag

- **WHEN** the fixtures pin catalog `4.9.0`, a skew spec names `4.9.0` as the older build, and `OPM_TEST_REGISTRY_FORCE=1`
- **THEN** the spec skips, and its message says that no catalog build older than `4.9.0` exists to skew against
