## Why

A pull request on `v1` that takes a fixture bump from `main` fails the fixture check, although GHCR holds the same files under that version. The check compares only the version number.

## What Changes

- `hack/fixtures.sh check` accepts a changed fixture at a published version when the published files are the same as the tree's.
- Other files under a published version still fail, and the check prints the difference. A published version that cannot be read fails too.
- An offline test covers the rule.

SemVer: none. The change ships nothing.

## User stories

- As a maintainer, I want a red fixture check to mean a real difference, so that I can trust it on the release branch.

## Enhancement

None.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `example-test-modules`: a published version with the same files passes.

## Impact

`hack/fixtures.sh` and its new test, both byte-identical in the cli and opm-controller.
