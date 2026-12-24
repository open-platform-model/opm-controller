## 1. The accepted build

Seam: the `TransformerRegistration` reconciler and the Platform's reads of a claim, under envtest
Evidence: none

- [x] 1.1 Add specs for the scenarios of the three delta specs
- [x] 1.2 Add `status.acceptedCatalog` and regenerate the deepcopy file, the CRD and the module data
- [x] 1.3 Set it at acceptance, clear it at refusal, and read it in the Platform reconciler
- [x] 1.4 Make the duplicate check and the transient hold follow it
- [x] 1.5 Do not count a catalog that leaves the platform as a second provider
- [x] 1.6 Update the diagnostics page and the design notes
