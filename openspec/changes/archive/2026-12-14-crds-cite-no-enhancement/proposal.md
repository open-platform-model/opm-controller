# Proposal

## Why

The descriptions of the CRDs that this repo generates hold citations such as "(enhancement 0010)". A user reads these descriptions with `kubectl explain`, in the controller resource reference of the docs site, and in the CRDs that the cli installs. An enhancement id means nothing to that user: the enhancement store is a design record of the project, not user documentation.

The repo guide already forbids an enhancement reference in a generated file. The citations pass that rule today because they are written in Go comments on the API types, where a citation is allowed, and `controller-gen` copies each comment into a CRD. The comment rule check reads Go and CUE comments only, so nothing reads the generated CRDs.

Two more texts reach a user the same way and hold a citation, against the same rule of the repo guide: the help text of the controller flag `--max-concurrent-renders`, and a comment in the Platform sample under `config/samples`, a file that a user copies.

The cli copies the CRDs of the install module into its own tree, and its rules forbid the citation there too. The verify run of the cli's move to core 1.2.0 found it.

Tracker: open-platform-model/.github#38.

## What Changes

- Every comment in the package `api/v1alpha1` loses its enhancement citation. Each sentence is written again so that it is true and useful without the citation. 16 comment lines hold one today.
- The three generated forms of the CRDs follow, each by its generator and none by hand: the four files under `config/crd/bases`, the generated CUE data of the install module (`modules/opm_controller/zz_generated_crds.cue`) and `dist/install.yaml`.
- The help text of the flag `--max-concurrent-renders` in `cmd/main.go` loses its citation. The sentence keeps its numbers.
- The comment in `config/samples/opmodel.dev_v1alpha1_platform.yaml` loses its citation and keeps the rule it states.
- A Go test in `api/v1alpha1` reads the generated CRD files, the Go files of the API package, the sample files and the strings of the command package. It fails, with the file and the line, when one holds an enhancement citation. It runs in `task dev:test`, so the `Tests` job of every pull request runs it.
- The rule on enhancement references in `AGENTS.md` names the test beside `task cite-lint`.

What stays:

- No field, no version, no validation and no default of a CRD changes, and no flag, no default and no behaviour of the binary. Only text changes.
- Go comments outside `api/v1alpha1` keep their citations, the one in `cmd/main.go` included. The repo guide allows them there, and no user reads them.
- `dist/install.yaml` is stale today: no check keeps it current, and a fresh render differs from it in 13 description lines of one earlier change. Generating it again brings those 13 lines into this diff.

SemVer: PATCH after GA. On the beta line the controller ships it as the next beta, 1.0.0-beta.12. The pull request title is `fix(controller): ...`, with no `!`. The install module releases a patch, 0.2.1, after its image pull request.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `comment-rule-check`: a generated CRD, a comment of the API package, a sample and a string of the command hold no enhancement citation, and a test of `task dev:test` fails on one (five requirements added).

## Impact

- API types: comments only in `api/v1alpha1` (`common_types.go`, `moduleinstance_types.go`, `platform_types.go`, `transformerregistration_types.go`). No reconciler changes.
- The binary: one help text in `cmd/main.go`.
- Generated: `config/crd/bases/*.yaml`, `modules/opm_controller/zz_generated_crds.cue`, `dist/install.yaml`.
- Samples: one comment in the Platform sample. The object of the sample does not change.
- New: one test file in `api/v1alpha1`, with small test data files.
- Changed docs: `AGENTS.md`.
- The docs bundle: the generated controller resource reference shows the new descriptions from the next `edge` build and the next release on. The docs tool drops the comments of a sample, so the sample on the site does not change.
- Releases: the merge opens a release pull request of the controller and one of the install module, because the commit changes files of both packages. The release gate of the install module is red on its release pull request until the image pull request of the new controller release has merged, as after every change of the CRDs.
- The cli: after the release of the install module, the cli's cascade moves its pin of `opmodel.dev/modules/opm_controller`, and the CRDs in the cli's tree are then free of citations. The cli needs no change of its own.
- Complexity (Principle VII): none added. One test, no new code path.

## Enhancement

None.

## User stories

- As a cluster admin, I want the field descriptions of the OPM kinds to say what a field does in plain words, so that `kubectl explain` and the reference pages need no knowledge of the project's design records.
- As a cluster admin, I want the help of the controller binary and the sample that I copy to be free of ids that I cannot look up, so that each text explains itself.
- As a contributor, I want a test that fails when a text that a user reads cites an enhancement, so that I find the place to fix before the pull request merges.
