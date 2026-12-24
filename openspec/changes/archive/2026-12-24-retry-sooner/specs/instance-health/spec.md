## MODIFIED Requirements

### Requirement: Health is judged only after a successful outcome
The reconciler SHALL judge `Healthy` on every reconcile that leaves the object `Ready=True` with reason `ReconciliationSucceeded` (after an apply and prune, on a `NoOp`, on a skipped render), from the entries committed to `status.inventory`. Another reconcile SHALL leave `Healthy` as it was, except a `NoOp` that finds the ServiceAccount missing, which reports it `Unknown`.

#### Scenario: A failed render keeps the last judgement

- **WHEN** an instance with `Healthy=True` fails its next render
- **THEN** `Healthy` is unchanged

#### Scenario: A NoOp re-judges

- **WHEN** a reconcile renders, finds nothing to apply, and a Deployment in the inventory has since lost an available replica
- **THEN** `Healthy` is `False` with reason `NotRolledOut`
