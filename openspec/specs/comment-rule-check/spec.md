# comment-rule-check Specification

## Purpose
Run the shared comment rule of the enhancements store on Go and CUE files, locally with `task cite-lint` and in CI through the reusable workflow of `.github`, so a bad citation fails the pull request that adds it.

## Requirements

### Requirement: The local task runs the comment rule at the pinned tool commit
`task cite-lint` SHALL run `enh cite-lint` from `github.com/open-platform-model/enhancements/tools/enh` at commit `e0335b2ec44e659c0191bc3523d79d17f26f8e7d`, the `enh-ref` default of the reusable workflow at the repo's pinned `.github` SHA. Its excludes SHALL be exactly `test/fixtures/modules/` and `test/fixtures/catalogs/`, the published fixtures that keep old citations until their next republish.

#### Scenario: A decision number in a comment
- **WHEN** a pull request adds a Go comment that cites a decision by number outside the excluded paths
- **THEN** `task cite-lint` fails with the rule `decision-number` and the file and line

### Requirement: CI calls the shared workflow with the same excludes
`.github/workflows/cite-lint.yml` SHALL have one job that calls `open-platform-model/.github/.github/workflows/cite-lint.yml` at the repo's pinned `.github` SHA, on `pull_request` and on `push` to `main` and `v1`. The job SHALL have only `name`, `permissions` (`contents: read`), `uses` and `with` (`paths` and `exclude`). The excludes SHALL equal those of the task, and a comment in each place SHALL name the other.

#### Scenario: A decision number in CI
- **WHEN** a pull request adds a comment with a decision number outside the excluded paths
- **THEN** the `Cite lint` job fails and its log lists `path:line: decision-number`

### Requirement: The wiring check holds the call to the plain shape
`.tasks/cascade/wiring-check.yaml` SHALL declare `cite-lint.yml` as an `extra-references` item of kind `cite-lint`. The file SHALL have no `pull_request_target` or `workflow_run` trigger.

#### Scenario: A call that is not plain
- **WHEN** a pull request adds `enh-ref` to the `with` of the call, or a `secrets` key to the job
- **THEN** the "Verify the cascade wiring" step of `Lint` fails naming `cite-lint.yml`

#### Scenario: The call keeps its own pin
- **WHEN** a pull request moves the call to another `.github` SHA than the cascade references
- **THEN** the wiring check fails on `one .github SHA`

### Requirement: A generated CRD holds no enhancement citation
The generated forms of the CRDs that the repository tracks SHALL hold no enhancement citation: the files under `config/crd/bases`, the generated CRD data of the controller module (`modules/opm_controller/zz_generated_crds.cue`) and `dist/install.yaml`. A user reads the descriptions of a CRD, and an enhancement id means nothing to a user.

#### Scenario: The tracked generated CRDs hold no citation

- **WHEN** the test reads the files under `config/crd/bases`, `modules/opm_controller/zz_generated_crds.cue` and `dist/install.yaml` of the tree
- **THEN** it finds no enhancement citation and passes

### Requirement: A test refuses an enhancement citation in a generated CRD
A test that `task dev:test` runs SHALL read the three generated forms of the CRDs and fail when one holds an enhancement citation: the word "enhancement" followed by a four-digit id, in any letter case, also with a line break between the two. The failure SHALL name the file and the line of each citation. The test SHALL also fail when a form cannot be read.

#### Scenario: A citation in a generated CRD fails the test with its file and line

- **WHEN** a generated CRD file holds the text "(enhancement 0015)" in a description
- **THEN** the test fails and names that file and the line of the citation

#### Scenario: A citation that is split over two lines is found

- **WHEN** a description of a generated CRD file ends one line with "(enhancement" and starts the next line with "0015)"
- **THEN** the test fails and names that file and the line where the citation starts

#### Scenario: A generated form that cannot be read fails the test

- **WHEN** one of the three forms is not at its path, or `config/crd/bases` holds no CRD file
- **THEN** the test fails and names the path

### Requirement: The API package cites no enhancement in a comment
The Go comments of the package `api/v1alpha1` SHALL hold no enhancement citation, because `controller-gen` copies them into the descriptions of the generated CRDs. A comment there SHALL give the reason in words. The same test SHALL read the Go files of the package that are not test files and fail, with the file and the line, on a citation. It SHALL fail when the package holds no such file.

#### Scenario: The comments of the API package hold no citation

- **WHEN** the test reads the Go files of `api/v1alpha1` that are not test files
- **THEN** it finds no enhancement citation and passes

### Requirement: A sample holds no enhancement citation
The files under `config/samples` SHALL hold no enhancement citation, in a value or in a comment, because a user copies a sample as it is. The same test SHALL read every file of that folder and fail, with the file and the line, on a citation. It SHALL fail when the folder holds no file.

#### Scenario: The samples hold no citation

- **WHEN** the test reads the files under `config/samples` of the tree
- **THEN** it finds no enhancement citation and passes

#### Scenario: A citation in a comment of a sample fails the test

- **WHEN** a sample file holds the text "(enhancement 0010)" in a YAML comment
- **THEN** the test fails and names that file and the line of the citation

### Requirement: A string of the controller command holds no enhancement citation
The strings of the Go files under `cmd` that are not test files SHALL hold no enhancement citation, because the binary prints them as help texts and messages. The same test SHALL read each string of those files, with the literals that a `+` joins taken as one string, and fail, with the file and the line, on a citation. It SHALL fail when `cmd` holds no such file. A Go comment of those files MAY cite an enhancement.

#### Scenario: The strings of the command hold no citation

- **WHEN** the test reads the strings of the Go files under `cmd` that are not test files
- **THEN** it finds no enhancement citation and passes

#### Scenario: A citation that is split over two joined literals is found

- **WHEN** a help text ends one string literal with "(enhancement " and starts the next literal of the same `+` chain with "0019)"
- **THEN** the test fails and names that file and the line where the string starts

#### Scenario: A citation in a comment of the command does not fail the test

- **WHEN** a Go comment of a file under `cmd` holds the text "(enhancement 0019)" and no string of the file holds a citation
- **THEN** the test finds no citation in that file
