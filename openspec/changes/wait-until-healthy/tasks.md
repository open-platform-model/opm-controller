## 1. A failed Job, and a timely Healthy

Seam: both kinds through their controllers in a manager against a real API server.
Evidence: none.

- [x] 1.1 Add tests for the scenarios of `instance-health`
- [x] 1.2 Take the reason from `health.Failed`, with the Jobs first
- [x] 1.3 Follow an app closely for 10 minutes after an apply, an undo and a request

## 2. waitFor

Seam: two ModulePackages through the controller in a manager, with Flux source objects.
Evidence: none.

- [x] 2.1 Add tests for the scenarios of `modulepackage-depends-on` and `drift-correction`
- [x] 2.2 Add `DependencyReference` with `waitFor`, and generate the CRDs
- [x] 2.3 Hold the first install, and a new version, and go on with the kept render
- [x] 2.4 Wake the packages that wait when the other one turns healthy
- [x] 2.5 Update the texts of the API, `docs/RENDERING.md` and the page of the conditions
- [x] 2.6 Run `task dev:fmt dev:vet dev:lint dev:test`, `task openspec:check`, `task cite-lint` and `task docs:bundle:check`
