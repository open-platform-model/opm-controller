## Why

A failed render showed the kernel's own text: internal field paths, temporary directories, positions in a JSON form nobody sees, and sometimes the value of a secret. Library 1.3.0 gives the same failure as findings in plain data.

## What Changes

- A failed render, synthesis or package load of a ModuleInstance or a ModulePackage shows one line per problem, in the user's own fields.
- The kernel's error text is in no condition, history entry, event or log line.
- The controller's own wording of CUE errors and of refused renders is deleted.

SemVer: MINOR. Reasons, retries and size limits stay. Message texts change.

## User stories

- As a user, I want a failed object to name the field I have to change.

## Enhancement

None.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `module-instance-synthesis` and `modulepackage-kernel-rendering`: the messages of a failure.
