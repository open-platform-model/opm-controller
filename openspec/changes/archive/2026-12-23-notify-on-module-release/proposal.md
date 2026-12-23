# Proposal

## Why

The cli pins the controller and the controller module. A release of the controller tells the cli, a release of the module does not. So the cli learns about a new module version from its daily sweep, or when somebody starts its cascade by hand (issue 376).

## What Changes

- `notify-downstream` also runs after a published module release. It then sends the tag of the controller release that the module deploys.

No controller code and no API changes. Impact: `release.yml` and the values of the wiring check.
