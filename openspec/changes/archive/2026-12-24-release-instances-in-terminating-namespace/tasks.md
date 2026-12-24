## 1. Release an instance in a terminating namespace

Seam: the ModuleInstance reconcile under envtest
Evidence: none

- [x] 1.1 Add specs for a terminating namespace, with and without objects outside it
- [x] 1.2 Read the namespace, prune only what lies outside it, and remove the claim
- [x] 1.3 Grant the two rights and regenerate the manifests and the module data
- [x] 1.4 Update the pages on deletion and the upgrade notes
