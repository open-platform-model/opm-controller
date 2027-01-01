# Design

## Context

`status.history` is the log of the controller. It takes in each failure, holds digests and no values, and keeps ten entries.

## Goals / Non-Goals

**Goals:** a place for the earlier versions that an older CLI or controller leaves alone.

**Non-Goals:** writing it, and bringing a version back.

## Research & Decisions

### A list of its own

**Options considered**:
1. More fields in `status.history`.
2. A new list in the status.
3. A Secret or a ControllerRevision for each version.

**Decision**: 2. **Rationale**: an instance that fails again and again would push every good version out of the history. The second list stays with the record when an instance moves between the CLI and the controller, and goes with it when the record is deleted. It was tried that a CLI and a controller that do not know the list keep it.

### Values in plain text

**Decision**: the values of an earlier version stand there as those of today stand in `spec.values`. **Rationale**: who may read one may read the other. The limit `0` removes them.

### How large the list can be

**Context**: etcd refused a record of 1600 KB and took one of 1400 KB.
**Decision**: the definition limits the number of versions to 50 and not the size. Whoever writes the list keeps it far below that.

## Risks / Trade-offs

- [The definition of an earlier release is installed again] -> the API server drops both fields at the next write.
- [A backup leaves the status out] -> the list begins again after a restore.
