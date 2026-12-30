## 1. Leave a mark that a user set by hand

Seam: the reconcilers under envtest; `Preflight` and `DetectDrift` of `internal/apply`
Evidence: none

- [x] 1.1 Add tests for the scenarios of the two specs
- [x] 1.2 Leave the annotation out in the check before the apply, and apply that copy
- [x] 1.3 Compare with the same copy in the drift check and in the check of finished tasks
- [x] 1.4 Say it on the page about deletion and pruning
- [x] 1.5 Run the validation gates
