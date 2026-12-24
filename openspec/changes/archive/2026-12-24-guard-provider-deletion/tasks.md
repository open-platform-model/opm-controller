## 1. Hold the deletion of a provider in use

Seam: the ModuleInstance reconcile under envtest
Evidence: none

- [x] 1.1 Add specs for the held, the released, the forced and the unaffected deletions
- [x] 1.2 Hold the cleanup while other instances use the provider, and release the claim when forced
- [x] 1.3 Wake a held deletion on the force annotation and when a user goes
- [x] 1.4 Update the pages on deletion and conditions, and the upgrade notes
