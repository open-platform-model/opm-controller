# Spec Delta

## MODIFIED Requirements

### Requirement: The install manifest is the module's render at its defaults
The module publish job SHALL render the published module version from the registry at its default values, as the instance `opm-controller` in the namespace `opm-system`, against the platform generated from the module's own pins and with no cluster. The render SHALL run with the kernel that the checked-out tree pins, and no render step SHALL run the opm CLI. A failed render SHALL write no manifest.

#### Scenario: Manifest equals the module's render

- **WHEN** the module release `opm_controller-v0.2.0` completes
- **THEN** its GitHub Release carries `install.yaml`, and rendering `opmodel.dev/modules/opm_controller` version `0.2.0` with no values as `opm-controller` in `opm-system` yields the same objects

#### Scenario: Module debug values are not used

- **WHEN** the module declares non-empty `debugValues`
- **THEN** the manifest is still the render at the `#config` defaults

#### Scenario: Render of a directory equals the kernel's render

- **WHEN** the renderer renders the directory `modules/opm_controller`
- **THEN** its objects equal, one for one, the objects that a direct render of that directory by the kernel gives with no values, as `opm-controller` in `opm-system`, against the platform generated from the module's own pins

#### Scenario: No render step runs the opm CLI

- **WHEN** the workflows under `.github/workflows/` are searched for `opm module build`
- **THEN** there is no match, and the pull request job and the manifest job of the release both run the renderer of the checked-out tree

#### Scenario: Failed render writes nothing

- **WHEN** the renderer is given a directory that holds no module
- **THEN** it exits with code 1, writes one message to standard error and writes nothing to standard output

### Requirement: The install manifest yields a running controller
Applying `install.yaml` with `kubectl apply --server-side` on a cluster with no controller SHALL yield a running controller. A pull request that changes `modules/opm_controller/`, the scripts or the renderer under `hack/controller-module/`, or the Go module files that pin the kernel SHALL prove this on a kind cluster.

#### Scenario: Fresh cluster

- **WHEN** CI applies the manifest rendered from a pull request's module to a kind cluster with no OPM CRDs
- **THEN** the controller's Deployment completes its rollout

#### Scenario: Kernel pin starts the proof

- **WHEN** a pull request changes `go.mod` or `go.sum`
- **THEN** the job that applies the manifest to a kind cluster runs, and a pull request that changes only `.opm-cli-version` does not start it

### Requirement: The recovery dispatch runs main's scripts against the tag's tree
In a recovery dispatch, the module jobs SHALL check the tag's tree out and run `main`'s release scripts (`hack/controller-module/` and `.github/scripts/`) against it, so a script fixed after the tag is the one that runs; the release gate, the opm CLI and the renderer of the install manifest stay the tag's.

#### Scenario: Fixed script runs against the tag
- **WHEN** a script under `hack/controller-module/` or `.github/scripts/` was fixed on `main` after the module tag
- **THEN** the recovery dispatch runs the fixed script against the tag's tree, with the tag's release gate, opm CLI and renderer of the install manifest

#### Scenario: Renderer stays the tag's
- **WHEN** the render step of the manifest job is read
- **THEN** it runs the renderer from the checked-out tree, and never from the copy of `main`'s scripts

## ADDED Requirements

### Requirement: The install manifest keeps one order and one form
The renderer SHALL write the objects in one order: by the apply weight of their kind, then by namespace, then by name. It SHALL write each object as one YAML document, with a line `---` between two documents and none before the first. It SHALL render with the runtime name of the opm CLI, so that every object carries the label `app.kubernetes.io/managed-by: opm-cli`.
#### Scenario: Fixed objects give fixed bytes

- **WHEN** the writer gets a fixed set of objects in any order
- **THEN** it writes the bytes of the golden file of its test: the objects by weight, then namespace, then name, each as one YAML document, with `---` between two documents

#### Scenario: Managed-by label

- **WHEN** the renderer renders the directory `modules/opm_controller`
- **THEN** every object carries the label `app.kubernetes.io/managed-by` with the value `opm-cli`
