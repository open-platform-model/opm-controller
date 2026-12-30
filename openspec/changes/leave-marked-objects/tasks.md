## 1. Keep a marked object at a prune and a delete

Seam: the reconcilers under envtest; the functions of `internal/apply` and `internal/status`
Evidence: none

- [x] 1.1 Take in the library that holds the keep annotation
- [x] 1.2 Add tests for the scenarios of the three specs
- [x] 1.3 Report a marked claim by the verdict that says it is the instance's own
- [x] 1.4 Make the event `Normal` for marked objects
- [x] 1.5 Name the mark in the descriptions of `spec.prune` and `spec.dataPolicy`, and generate the CRDs and the data of the controller module
- [x] 1.6 Say it on the page about deletion and pruning, and in the glossary
- [x] 1.7 Run the validation gates
