## MODIFIED Requirements

### Requirement: All seven cascade references carry the same SHA
All seven SHALL carry the same SHA. It moves through a `ci(deps): pin the cascade to .github <sha7>` pull request, or, in one squash commit, with a change of a cascade file whose checksum the org workflow repo records.
(Requirement: The first cascade references name one .github main SHA)
(Requirement: The other cascade references name one .github main SHA)
(Requirement: The cite-lint call names one .github main SHA)

#### Scenario: One reference moves alone
- **WHEN** a pull request changes only the `cascade-gates.yml` call to another SHA
- **THEN** the "Verify the cascade wiring" step fails with `one .github SHA` naming both SHAs, and the `Lint` check is red

#### Scenario: The module's resolver checkout follows the pin
- **WHEN** a pull request moves the other `.github` references to a new SHA and leaves `module-deps.yml`'s resolver checkout behind
- **THEN** the wiring check fails on `one .github SHA`

#### Scenario: The pinned commit records the tree's cascade files
- **WHEN** the full set of `task deps:cascade:test` runs
- **THEN** it reads the pinned SHA from the workflows and the checksums that the org workflow repo records for this repo at that commit, and it fails naming the file when one checksum differs from the file in the tree
