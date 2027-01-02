## MODIFIED Requirements

### Requirement: The instance reconcile interval comes from a flag
The controller SHALL take an instance reconcile interval from the flag `--instance-reconcile-interval` (default 10 minutes). An interval of `0` SHALL disable the periodic requeue. The controller MUST refuse to start with a negative interval. A ModuleInstance with `spec.interval` SHALL have that one instead ("An instance can have an interval of its own"). (Requirement: A reconciled instance requeues after the interval plus a random addition)

#### Scenario: The interval is disabled

- **WHEN** the interval is `0` and a ModuleInstance reconcile ends rolled out
- **THEN** the reconcile returns without a requeue

#### Scenario: A negative interval stops the controller

- **WHEN** the controller starts with `--instance-reconcile-interval=-1s`
- **THEN** it logs the invalid value and exits with a non-zero status

### Requirement: The periodic requeue sets no nextRetryAt and is not a failure
As in requirement "A reconciled instance requeues after the interval plus a random addition": When the health judgement asks for a requeue, the sooner one of that requeue and the periodic one SHALL apply. The periodic requeue SHALL NOT set `status.nextRetryAt` and SHALL NOT count as a failure.

#### Scenario: The periodic requeue is not a failure
- **WHEN** a ModuleInstance reconcile ends `Applied` and the periodic requeue is set
- **THEN** `status.nextRetryAt` is unset and the requeue does not count as a failure

#### Scenario: Health asks for a later look
- **WHEN** health asks for a requeue after 30 minutes and the interval is 10 minutes
- **THEN** the reconcile requeues on the interval

## ADDED Requirements

### Requirement: An instance can have an interval of its own
`spec.interval` of a ModuleInstance SHALL take the place of `--instance-reconcile-interval` for that instance, also when the flag is `0`. The API server SHALL refuse an interval of zero or less.

#### Scenario: An interval of its own

- **WHEN** a ModuleInstance with `spec.interval: 5m` ends rolled out and the flag says 10 minutes, or `0`
- **THEN** the reconcile requeues after at least 5 minutes and at most 5 minutes and 30 seconds

#### Scenario: An interval of zero

- **WHEN** a ModuleInstance is created with `spec.interval: 0s`
- **THEN** the API server refuses it
