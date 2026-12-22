## Why

Major 1 needs fixes and minors after work on the next major lands on `main`. It gets them from a
long-lived branch `v1`. The release workflows name `main` in each place, so a push to `v1` releases
nothing and a release there would act on `main`.

## What Changes

- `release.yml` serves `main` and `v1` with one file. release-please targets the branch of the run.
- A release-line check keeps each branch on its major: `v1` releases 1.x only, and `main` releases
  no major that has a branch. It runs in the required `Lint` job on every pull request, and in
  `release.yml` before release-please.
- A controller release on `v1` starts `module-image.yml` on `v1`, which opens its pull request into
  `v1` from `module/controller-image-v1`.
- The recovery dispatch runs from `main` or `v1`.
- Docs bundles still publish from `main` only. A release on `v1` starts `docs.yml` on `main`, and
  `docs.yml` gets the input `refresh-units`.
- The image tag `latest` and GitHub's Latest mark go to the highest final version only.
- The signature check that `README.md` and the install page give accepts `main` and `v1`.

Not changed: `module-deps.yml`, the cascade receiver, `publish-fixtures.yml`, the release-please
config and manifest, and every `.github` pin.

## User stories

- As a user of major 1, I want a fix release after `main` moved on, so that I need not take a break.
- As a user, I want `latest` to stay on the highest version, so that a patch of an old major does
  not downgrade me.
- As a user, I want the documented signature check to pass for a release from `v1`.
- As a maintainer, I want a wrong-major release refused before it is tagged, because tags are
  immutable.

## SemVer

None. Every commit is `ci` or `docs` and releases nothing.

## Enhancement

None.
