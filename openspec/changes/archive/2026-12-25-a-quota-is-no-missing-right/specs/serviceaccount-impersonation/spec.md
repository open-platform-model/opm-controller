## ADDED Requirements

### Requirement: Only a missing right stalls an apply
An apply or a prune under a ServiceAccount MUST stall with `ImpersonationFailed` only when the refusal says that a right is missing. A Forbidden answer of an admission check, such as a ResourceQuota, a LimitRange, a PodSecurity level or a webhook, MUST be reported as `ApplyFailed` or `PruneFailed`, not stalled, and retried on the backoff.

#### Scenario: The quota is full
- **WHEN** an apply under a ServiceAccount is refused because a ResourceQuota is exceeded
- **THEN** `Ready` is `False` with reason `ApplyFailed` and the apply is retried within seconds

#### Scenario: A right is missing
- **WHEN** an apply under a ServiceAccount is refused by RBAC
- **THEN** `Ready` is `False` with reason `ImpersonationFailed` and the instance is stalled
