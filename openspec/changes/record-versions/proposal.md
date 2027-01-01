# Proposal

## Why

A ModuleInstance holds one version and one set of values, those of the last apply. To bring an earlier version back, somebody has to find its values elsewhere. The record needs a place for them before the CLI or the controller can remember them.

## What Changes

- `status.revisions` of ModuleInstance: the versions that were applied, each with its module, its values, its times and the digest of its objects.
- `spec.revisionHistoryLimit`: how many of them are remembered.

The controller does not write the list yet. That comes with a change of its own, before this is released. The CLI writes it for the instances that it looks after.

SemVer: MINOR. Two optional fields. A ModuleInstance without them is valid and means what it meant before. ModulePackage gets none of them: its source is an artifact of Flux, which has its own way back.

## User stories

- As an operator, I want the record of an instance to hold its earlier versions, so that one command can bring one of them back.
- As an operator, I want to turn that off for an instance, so that no values of earlier versions stay in the cluster.

## Enhancement

None.

## Capabilities

### New Capabilities

- `instance-revisions`: the fields of a ModuleInstance that hold its earlier versions.

## Impact

`api/v1alpha1`, the generated CustomResourceDefinition, the data of the controller module, and the resource reference, which is made from the definition.
