## 1. Judge with the library

Seam: the `TransformerRegistration` reconciler under envtest
Evidence: none

- [x] 1.1 Judge claims with `opm/registration` and remove the local rules
- [x] 1.2 Wire the shared Kernel and the platform store into the ModuleInstance reconcile

## 2. Check a provider upgrade

Seam: the ModuleInstance reconcile under envtest
Evidence: none

- [x] 2.1 Add specs for the held and the applied cases
- [x] 2.2 Check a rendered claim before anything is applied, and hold the whole render
- [x] 2.3 Update the diagnostics page, the rendering note, the design note and the upgrade notes
