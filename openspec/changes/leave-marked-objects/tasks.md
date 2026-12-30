## 1. Keep a marked object at a prune and a delete

Seam: the reconcilers under envtest; the functions of `internal/apply` and `internal/status`
Evidence: none

- [ ] 1.1 Take in the library that holds the keep annotation
- [ ] 1.2 Add tests for the scenarios of the three specs
- [ ] 1.3 Report a marked claim by the verdict that says it is the instance's own
- [ ] 1.4 Make the event `Normal` for marked objects
- [ ] 1.5 Name the mark in the descriptions of `spec.prune` and `spec.dataPolicy`, and generate the CRDs and the data of the controller module
- [ ] 1.6 Say it on the page about deletion and pruning, and in the glossary
- [ ] 1.7 Run the validation gates
