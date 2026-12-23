## MODIFIED Requirements

### Requirement: The provider catalog fixture is checked by hack/fixtures.sh
As in requirement "The repo carries a provider catalog fixture": The fixture SHALL be published through `hack/fixtures.sh`, the same flow as the module fleet, with `opm catalog publish` in place of `opm module publish`: `check` runs every catalog publish gate as a dry run and enforces changed-implies-bumped.
(Requirement: The provider catalog fixture is seeded and published by hack/fixtures.sh)

#### Scenario: The catalog passes the catalog publish gates

- **WHEN** `opm catalog publish --dry-run test/fixtures/catalogs/provider` runs
- **THEN** the plan resolves with no refusals, checking two members through the member FQN gate, and derives repository `testing.opmodel.dev/catalogs/controller/provider` and the tag from the identity package

#### Scenario: A changed catalog must carry a new version

- **WHEN** a pull request changes `test/fixtures/catalogs/provider` but keeps a version GHCR already holds with other files
- **THEN** `task examples:check` fails, naming the fixture and `opm catalog version set` as the fix

## ADDED Requirements

### Requirement: A changed fixture at a published version passes only with the same files
`hack/fixtures.sh check` SHALL pass a changed fixture at a version GHCR already holds only when the published files are the same as the tree's. A published version that cannot be read SHALL fail.

#### Scenario: A version that main published with the same files passes

- **WHEN** a pull request on `v1` takes a fixture bump that `main` already published, and the published files are the same as the tree's
- **THEN** `task examples:check` passes and says that the version is published with the same content
