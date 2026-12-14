## RENAMED Requirements

- FROM: `### Requirement: The reconcilers drop the rendered CUE-backed resources after the export`
- TO: `### Requirement: The reconcilers drop the rendered resources after the export`

## MODIFIED Requirements

### Requirement: A reconcile holds a render slot from the renderer call to the dropped values
A reconcile SHALL take a slot before it calls its renderer (platform lease, acquisition, synthesis and render), SHALL hold it while the result is converted for apply (the read of the kernel's JSON into unstructured objects, the render digest and the inventory entries), and SHALL release it only after the rendered resources are dropped from the result, on success, on error and on a panic that the controller runtime recovers.

#### Scenario: Conversion runs while the slot is held

- **WHEN** a ModuleInstance or ModulePackage reconcile converts its render result for apply, on a pool of one slot
- **THEN** that slot is taken for the whole conversion, and it is free again once the reconcile has dropped the rendered resources

#### Scenario: A panicking render frees its slot

- **WHEN** a renderer panics while a reconcile holds a render slot and the controller runtime recovers the panic
- **THEN** the slot is free again, and the next render of either kind takes it without waiting

### Requirement: No reconcile holds a rendered CUE value without a slot
The manager SHALL construct one pool of render slots from `--max-concurrent-renders` (integer, default 1), shared by the ModuleInstance and ModulePackage reconcilers. The CUE values of a render live only inside the renderer call, which runs in a slot: the render result holds the JSON of each rendered object and SHALL hold no CUE value. So no reconcile holds a rendered CUE value without a slot, and the flag bounds the builds resident in the process.

#### Scenario: No rendered value without a slot
- **WHEN** the types that a render result can reach are read
- **THEN** none of them is a type of the CUE SDK, so a reconcile holds a rendered CUE value only inside the renderer call, where it holds a slot

### Requirement: The reconcilers drop the rendered resources after the export
The rendered resources on a render result hold the JSON of every rendered object, and nothing reads them after the conversion. The ModuleInstance and ModulePackage reconcilers SHALL therefore drop the render result's resources as soon as the one export of them returns, so that no reconcile holds the JSON of a render after its conversion, and SHALL do the render and the conversion while they hold their render slot.

#### Scenario: A ModuleInstance reconcile drops the rendered resources

- **WHEN** a ModuleInstance renders and its resources are converted to unstructured objects
- **THEN** the render result's resources are nil from that point, and the instance still applies, records its inventory and reaches Ready

#### Scenario: A ModulePackage reconcile drops the rendered resources

- **WHEN** a ModulePackage renders and is not a no-op
- **THEN** the render result's resources are nil once converted for apply, and the package still applies, prunes and records its inventory
