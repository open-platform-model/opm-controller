## ADDED Requirements

### Requirement: The ProviderUpgradeRefused reason
The status package SHALL define the reason `ProviderUpgradeRefused`. A ModuleInstance whose render is held because its claim would be refused MUST set `Ready=False` with it and MUST NOT set `Stalled`. The message MUST name the claim, the reason and the text of the verdict, the number of dependents and their names (at most ten, then a count), and that nothing was applied.

#### Scenario: A refused upgrade is reported
- **WHEN** a provider upgrade is refused while an instance depends on the provider
- **THEN** the instance has `Ready=False` with reason `ProviderUpgradeRefused` and a Warning event of that reason

### Requirement: The ProviderUpgradePending reason
The status package SHALL define the reason `ProviderUpgradePending`. A ModuleInstance whose render is held because its claim cannot be judged MUST set `Ready=False` with it and MUST NOT set `Stalled`. The message MUST name the claim, the cause, and that nothing was applied.

#### Scenario: A waiting upgrade is reported
- **WHEN** the claim cannot be judged now
- **THEN** the instance has `Ready=False` with reason `ProviderUpgradePending`
