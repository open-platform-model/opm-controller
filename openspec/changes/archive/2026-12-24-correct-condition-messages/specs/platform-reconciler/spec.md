## MODIFIED Requirements

### Requirement: A core major mismatch sets Ready False with reason CoreMajorMismatch
When the kernel refuses the generated platform with `CoreMajorMismatchError` (a module of the platform imports `opmodel.dev/core` at another major than the kernel), the reconciler SHALL set `Ready=False` and `Stalled=True` with reason `CoreMajorMismatch`, and SHALL NOT record the refused package.
The message SHALL start with that error's text, with no `building platform module: ` prefix.
On a change of the condition, the reconciler SHALL emit a Warning event with reason `CoreMajorMismatch`.

#### Scenario: A catalog on another core major is refused with its own reason

- **WHEN** the kernel refuses the `cluster` Platform because its catalog `opmodel.dev/catalogs/opm@v4` `4.8.0` imports `opmodel.dev/core@v2` and the kernel is built on `opmodel.dev/core@v1`
- **THEN** `status.conditions` carries `Ready=False` and `Stalled=True` with reason `CoreMajorMismatch`, the message starts with `catalog module opmodel.dev/catalogs/opm@v4 4.8.0` and names `opmodel.dev/core@v2` and `opmodel.dev/core@v1`, and a Warning event carries reason `CoreMajorMismatch`

#### Scenario: A refusal of a platform that does not build keeps the reason

- **WHEN** the platform package does not build and the kernel returns `CoreMajorMismatchError` with the build error as its cause
- **THEN** the reason is `CoreMajorMismatch` and the text of the error in the message ends with the build error

#### Scenario: The last good platform stays in use after a core major refusal

- **WHEN** the store holds a good platform and a later generation is refused with `CoreMajorMismatchError`
- **THEN** the store still holds the earlier record, so renders keep using it

#### Scenario: Another build failure keeps BuildFailed

- **WHEN** the kernel fails the build with an error that holds no `CoreMajorMismatchError`
- **THEN** the reason is `BuildFailed` and the message starts with `building platform module: `
