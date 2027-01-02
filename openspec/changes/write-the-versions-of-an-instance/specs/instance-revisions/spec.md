## ADDED Requirements

### Requirement: The controller remembers what it applied

For an instance that it looks after, the controller SHALL note in `status.revisions` the version in `spec`, when the last apply that succeeded was of that version. An entry SHALL hold the module, its version, the values as `spec` has them, the time of the apply, the render digest, and `restore: Exact`. When the newest entry is that version already, no entry SHALL be added. The list SHALL be written before the condition `Ready` reports the version.

#### Scenario: Two versions

- **WHEN** an instance is applied, and then again with another value
- **THEN** the list has two entries with the numbers 1 and 2, each with its own values and the render digest of its apply

#### Scenario: Nothing changed

- **WHEN** an instance is reconciled again and nothing changed
- **THEN** the list stays as it is, and no request writes it

#### Scenario: A value that is null

- **WHEN** the values hold `null`, an empty object or the whole number 9007199254740993, and the instance is reconciled several times
- **THEN** the list has one entry, and its values are those of `spec`

#### Scenario: An apply that failed

- **WHEN** the new version cannot be built, or the cluster refuses one of its objects
- **THEN** it is not in the list, and the entries before it stay

#### Scenario: Another catalog alone

- **WHEN** the Platform gets a newer catalog, and the module, its version and the values stay
- **THEN** the newest entry has the new render digest, and no entry is added

#### Scenario: The first look after an update of the controller

- **WHEN** an instance without a list runs the version in its `spec`, and the controller reconciles it
- **THEN** that version is entry 1, with the time of the last apply

#### Scenario: The instance came from the CLI

- **WHEN** the CLI wrote the list, and the controller looks after the instance from then on
- **THEN** the entries stay, and the numbers go on

#### Scenario: The CLI looks after it

- **WHEN** `spec.owner` is `cli`
- **THEN** the controller writes nothing into the list

### Requirement: The controller notes when a version was healthy

The controller SHALL set `healthyAt` of the newest entry when it first sees the condition `Healthy` true for the version that the entry names, also in a reconcile that renders nothing. A time that stands there SHALL stay.

#### Scenario: It becomes healthy later

- **WHEN** the app was not healthy right after the apply, and is a little later
- **THEN** `healthyAt` of the newest entry is set then, and stays from then on

#### Scenario: A version that never becomes healthy

- **WHEN** the image of the new version does not exist
- **THEN** its entry has no `healthyAt`

#### Scenario: The new version is not applied

- **WHEN** the new version cannot be built, and the app goes on with the earlier one
- **THEN** the controller notes no health for the new version

### Requirement: A way back is noted

When the controller adds an entry, and the annotation `opmodel.dev/restored-from` names an entry of the same version, the new entry SHALL have that number in `restoredFrom`.

#### Scenario: Back to an earlier version

- **WHEN** `spec` gets the version of entry 1, together with the annotation `1`
- **THEN** the new entry has `restoredFrom: 1`

#### Scenario: The annotation is left over

- **WHEN** `spec` then gets another version, and the annotation stays
- **THEN** the entry of that version has no `restoredFrom`

#### Scenario: By hand

- **WHEN** `spec` gets the version of entry 1, without the annotation, or with one that is no number of the list
- **THEN** the new entry has no `restoredFrom`

### Requirement: The limit holds for an instance of the controller

`spec.revisionHistoryLimit` SHALL hold for what the controller writes, and 10 when it is absent. With 0 the controller SHALL remove the list at the next reconcile.

#### Scenario: A limit of 2

- **WHEN** four versions were applied and were healthy
- **THEN** the list has the last two, with their numbers

#### Scenario: Turned off

- **WHEN** an instance with a list gets `revisionHistoryLimit: 0`
- **THEN** the list is gone, and nothing is applied

### Requirement: The list changes nothing else

A list that cannot be written SHALL NOT change the outcome of a reconcile, and no condition, event, entry of `status.history` or line of the log SHALL hold a value of the list.

#### Scenario: The write is refused

- **WHEN** the API server refuses the write of the list
- **THEN** the version is applied and reported as without a list, and the next reconcile notes it

#### Scenario: Somebody else changed the record

- **WHEN** the record changes between the read and the write of the list
- **THEN** the list is worked out again from the new record, and no entry of it is lost

#### Scenario: A definition without the list

- **WHEN** the installed definition has no `status.revisions`
- **THEN** the instance is applied and reported as before
