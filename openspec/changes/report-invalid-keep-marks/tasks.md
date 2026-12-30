## 1. Report a keep mark with a value that is not allowed

Seam: the reconcilers under envtest; the functions of `internal/apply` and `internal/status`
Evidence: none

- [ ] 1.1 Add tests for the scenarios of the three specs
- [ ] 1.2 Collect the wrong values in the preflight, the prune and the kept claims
- [ ] 1.3 Word the event, and emit it at an apply, a prune and a deletion cleanup
- [ ] 1.4 Add the event to the page about conditions and to the page about deletion and pruning
- [ ] 1.5 Write the upgrade notes on the install page
- [ ] 1.6 Run the validation gates
