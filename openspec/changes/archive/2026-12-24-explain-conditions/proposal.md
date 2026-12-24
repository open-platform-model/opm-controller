## Why

A user who reads a condition could not tell what happened. An instance that waited for the Platform did not say whether it was missing or broken. Other instances were named by an identity that nobody can look up. `kubectl get` showed no reason and no age, and a future retry time printed as `<invalid>`. Two inputs that can never work were stored and failed later with an unreadable error.

## What Changes

- A message that is caused by the Platform says which case it is and the command that shows it. A refused generation says when an older build stays in use.
- Ownership messages name the other ModuleInstance as namespace/name.
- A refused provider claim shows on the provider's instance as the condition `ProviderClaimAccepted`.
- `kubectl get` shows a reason and an age for all four kinds, and the message with `-o wide`.
- The API server refuses a new Platform registry key without a major version, and a new ModuleInstance name that can never render.
- Go names and empty lines are gone from condition messages.

SemVer: MINOR. One new condition type. Stored objects stay editable.

## User stories

- As a user, I want a condition to name my own object and the cause, so that I know what to do next.

## Enhancement

None.

## Capabilities

### New Capabilities

- `condition-messages`: what a condition and `kubectl get` tell a user.

### Modified Capabilities

- `module-instance-synthesis`: the message of a failed synthesis starts without a Go name.
- `platform-reconciler`: a refusal can end with the note about the older build.
