## Why

A module can write `opmodel.dev/keep: "false"` on an object, or a value that is not allowed, such as `False`. An apply then overwrites a `true` that a user set by hand with `kubectl annotate`, because the controller applies with force. The user believes that the object is safe, and the next delete removes it. After a wrong value, a later version of the module that writes `false` does the same.

## What Changes

- A mark that a user set by hand wins over any other value of a module. The apply leaves the annotation as it is, and only a user takes it off again.
- A `true` that came from an earlier version of the module is still taken off when a new version says `false`.
- `InvalidMark` still names a wrong value of the module under such a mark, and says that it stands in the module.
- The mark that stays is not drift: `Drifted` does not become `True` because of it.
- The page about deletion and pruning says so.

SemVer: MINOR, together with the mark itself. No field, reason, right or flag is added. Affected: the apply and the drift check of `ModuleInstance`, the apply of `ModulePackage`.

## User stories

- As a user, I want the mark that I set by hand to stay, whatever the module says, so that nobody deletes my data with a new version.
- As a module author, I want to take back a mark that an earlier version of my module set.

## Enhancement

None.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `ssa-apply`: an apply does not take off a mark that a user set by hand.
- `drift-detection`: such a mark is no drift.

## Impact

The check before an apply, the drift check, the record of finished tasks after a failed apply, and the page about deletion and pruning.
