## ADDED Requirements

### Requirement: Only the highest final version takes the image tag latest
The image-release job SHALL push or move `:latest` only when `release-line.sh latest` names the release the highest final version, also when it reuses an already pushed version tag. A prerelease and a patch of an older major SHALL leave `:latest` where it is.

#### Scenario: A patch released after the next major
- **WHEN** `v2.0.0` is released and the job for `v1.0.2` reuses its pushed version tag
- **THEN** the job re-points `:sha-<short>` alone, and `:latest` stays on `v2.0.0`

## MODIFIED Requirements

### Requirement: A gated release run pushes three tags
On a gated release run, the image-release job SHALL push, for a release version `v<MAJOR>.<MINOR>.<PATCH>`, `:sha-<short>` (7-character short SHA of the release commit), `:v<MAJOR>.<MINOR>.<PATCH>` (exact release version including leading `v`) and, as in requirement "Only the highest final version takes the image tag latest", `:latest`. `:latest` and `:sha-<short>` are mutable by design. (Requirement: The release image carries the release commit and the release tag)

#### Scenario: First release v0.1.0
- **WHEN** release-please cuts `v0.1.0` at commit `abcd123...`
- **THEN** the job SHALL push `:sha-abcd123`, `:v0.1.0`, and `:latest` all pointing at the same manifest list

#### Scenario: Subsequent release v0.2.0
- **WHEN** release-please cuts `v0.2.0` at commit `ef01234...`
- **THEN** the job SHALL push `:sha-ef01234`, `:v0.2.0`, and update `:latest` to point at the new manifest list

#### Scenario: A patch of an older major
- **WHEN** `v2.0.0` is released and the release `v1.0.2` is cut after it
- **THEN** the job SHALL push `:sha-<short>` and `:v1.0.2`, and `:latest` SHALL stay on `v2.0.0`

### Requirement: Cosign keyless signatures

Every image manifest pushed by either the PR or release workflow SHALL be signed with cosign using Sigstore's keyless OIDC flow (Fulcio-issued certificate, Rekor transparency log entry). No long-lived cosign private key is stored in the repository or in GitHub secrets.

#### Scenario: PR image signature
- **WHEN** the PR image workflow successfully pushes an image
- **THEN** a cosign signature keyed by the image's SHA256 digest SHALL be published alongside the image in GHCR AND a Rekor transparency log entry SHALL exist referencing the GitHub Actions OIDC token

#### Scenario: Release image signature
- **WHEN** the release image-release job successfully pushes a manifest list
- **THEN** a cosign signature SHALL be published for the manifest list digest

#### Scenario: Signature verification recipe
- **WHEN** a consumer runs `cosign verify` against a release image with the repository's documented `--certificate-identity-regexp` and `--certificate-oidc-issuer=https://token.actions.githubusercontent.com`
- **THEN** verification SHALL succeed for images produced by the release workflow on `main` and on `v1`
