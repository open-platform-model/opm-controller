## MODIFIED Requirements

### Requirement: CI calls the shared workflow with the same excludes
`.github/workflows/cite-lint.yml` SHALL have one job that calls `open-platform-model/.github/.github/workflows/cite-lint.yml` at the repo's pinned `.github` SHA, on `pull_request` and on `push` to `main` and `v1`. The job SHALL have only `name`, `permissions` (`contents: read`), `uses` and `with` (`paths` and `exclude`). The excludes SHALL equal those of the task, and a comment in each place SHALL name the other.

#### Scenario: A decision number in CI
- **WHEN** a pull request adds a comment with a decision number outside the excluded paths
- **THEN** the `Cite lint` job fails and its log lists `path:line: decision-number`
