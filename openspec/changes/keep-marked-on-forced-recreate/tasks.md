## 1. Leave a marked object alone at a forced recreate

Seam: the reconcilers under envtest; the functions of `internal/apply`
Evidence: none

- [x] 1.1 Add tests for the scenarios of the three specs
- [x] 1.2 Refuse the apply in the preflight
- [x] 1.3 Refuse the delete in the client of the resource manager
- [x] 1.4 Name the mark in the description of `spec.rollout.forceConflicts`, and generate the CRDs and the data of the controller module
- [x] 1.5 Say it on the two pages, with the ways out
- [x] 1.6 Run the validation gates
