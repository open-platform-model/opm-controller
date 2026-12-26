## Why

Messages gave a count or an id where the user needs a name. Drift did not say which object. A refused identity change named three ids and no path. A provider whose catalog the Platform switched off said Accepted, and its users read that nothing provides the contract.

## What Changes

- The drift message names the drifted objects.
- `status.lastAppliedModulePath` records the module path of the last apply, and the `IdentityChangeUnsettled` message names it.
- The claim and the refused render name the disabled catalog and the setting.

SemVer: MINOR. One new optional status field on ModuleInstance and ModulePackage.

## User stories

- As a user, I want a message to name the thing I have to change.

## Enhancement

None.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `drift-detection`: names in the message.
- `registration-acceptance`: a disabled catalog is named.
- `condition-messages`: module paths and disabled providers.

## Impact

The status types and CRDs, the drift, identity and claim messages.
