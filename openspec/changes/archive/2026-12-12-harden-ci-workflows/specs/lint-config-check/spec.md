# Spec Delta

## ADDED Requirements

### Requirement: Every plugin of the linter build names an exact version
Every plugin of `.custom-gcl.yml` SHALL name an exact version, `vX.Y.Z`, never `latest`, a branch or no version. The check SHALL refuse a tree where a plugin does not, with one line that names the module of the plugin.
**Source**: the requirement "Tools installed at an exact version" of `workflow-hardening`, and the hardening pass before 1.0.0, tracker issue 38 of the org `.github` repository.

#### Scenario: A plugin at latest

- **WHEN** a plugin of `.custom-gcl.yml` names the version `latest`
- **THEN** the check exits non-zero and names the module of the plugin

#### Scenario: A plugin with no version

- **WHEN** a plugin of `.custom-gcl.yml` has no `version` key
- **THEN** the check exits non-zero and names the module of the plugin

#### Scenario: The plugin of the tree is exact

- **WHEN** the check runs on the tree
- **THEN** it passes: every plugin of `.custom-gcl.yml` names a version of the form `vX.Y.Z`
