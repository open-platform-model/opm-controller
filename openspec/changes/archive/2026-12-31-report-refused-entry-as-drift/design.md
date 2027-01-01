## Context

`DetectDrift` calls the diff of Flux for each object and ends at the first error that is not about a Job. The refusal for a list entry in the way is such an error.

## Goals / Non-Goals

**Goals:** the object is reported, and the others are compared.

**Non-Goals:** other refusals of the dry run. They still fail the detection.

## Research & Decisions

### Which refusals count as drift

**Context**: the library function that finds the entry in the way takes the programs whose entries may be taken as an input.
**Decision**: `DetectDrift` MUST ask it with every program allowed.
**Rationale**: drift detection takes nothing. That the live object is not what the render says is true whoever changed it.

### The live object

**Decision**: it is read once more, only after a refusal, with the client of the resource manager. That is the identity that sent the dry run. When the read fails, the refusal stays a failure.
**Rationale**: the diff of Flux returns no live object with an error.

Reconcile phases: drift detection only.
