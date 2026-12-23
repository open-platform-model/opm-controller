## Context

CUE module versions are immutable, so a pull request must not test other files under a published version.

## Goals / Non-Goals

**Goals:** a red check means a real difference.

**Non-Goals:** publishing fixtures from `v1`.

## Decisions

- Compare files, not digests. An archive of the same files can have another digest.
- `cue` fetches the published module into a scratch cache, through its import-free identity package. No other tool is needed.
- A failed fetch fails the check. The rule never passes on a guess.

## Risks / Trade-offs

- [One more registry read] -> only for a changed fixture at a published version.
