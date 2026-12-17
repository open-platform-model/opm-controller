# controller-module Specification

## Purpose
Define the controller's own OPM module, `opmodel.dev/modules/opm_controller`: what it renders, the names and selector every version keeps, how its CRDs and RBAC stay equal to what the controller declares, the Pod Security posture of its pods, and the typed values a platform team tunes the controller with.

## Requirements

### Requirement: The module deploys only a controller that refuses its own instance

The controller release the module names SHALL be at or above the repository's recorded minimum controller version, the first controller release that refuses to reconcile the instance deploying the controller. The module's tests SHALL fail, naming both versions, when the module names an older controller release, so no module version can deploy a controller that would adopt, prune or block on its own CLI-owned instance.

#### Scenario: An older controller is refused

- **WHEN** the module's controller version is set below the recorded minimum controller version
- **THEN** the module's tests fail naming the module's controller version and the minimum

### Requirement: The module renders only for the controller's fixed instance coordinates

The module SHALL render only for an instance named `opm-controller` in the namespace `opm-system`, and SHALL refuse any other name or namespace with an error naming the expected coordinates, so a cluster holds at most one controller and no instance of the module renders the controller's objects under other names or records them from another namespace.

#### Scenario: Another instance name is refused

- **WHEN** the module is rendered for an instance named `opm` in `opm-system`
- **THEN** the render fails, naming `opm-controller` and `opm-system`, and produces no objects

### Requirement: One Deployment selector across every module version

The controller Deployment's `spec.selector` SHALL be the same in every version of the module: the selector the first module version renders is fixed, and a later version, a catalog or core pin change, or any `#config` value SHALL NOT change it, so moving between module versions never requires deleting the Deployment. The pod template's labels SHALL keep `control-plane: manager`.

#### Scenario: A pin bump would change the selector

- **WHEN** a change to the module or to its catalog or core pins makes the rendered selector differ from the fixed one
- **THEN** the module's tests fail naming the selector difference, before the change can merge

#### Scenario: Values never touch the selector

- **WHEN** the module is rendered with every `#config` field set to a non-default value
- **THEN** the Deployment's selector equals the fixed one

### Requirement: The CRDs are the controller's generated CRDs

The CRDs the module renders SHALL be identical, in `spec` and in the controller-gen version annotation, to the CRD manifests `task dev:manifests` generates from the API types of the same tree. Every CRD field the controller emits SHALL either render or refuse the render; none SHALL be dropped.

#### Scenario: Rendered CRDs equal the generated YAML

- **WHEN** the module is rendered and its CRDs are compared with `config/crd/bases/*.yaml` of the same tree
- **THEN** each CRD's `spec` is equal

#### Scenario: A field the catalog cannot carry refuses

- **WHEN** a generated CRD carries a field the catalog's CRD resource does not accept, such as `spec.conversion`
- **THEN** the render fails naming that field, instead of rendering the CRD without it

#### Scenario: CRD metadata the catalog cannot carry refuses the render

- **WHEN** a generated CRD carries a metadata field other than its name and annotations, such as `metadata.labels`
- **THEN** the render fails naming the CRD and the field, instead of dropping it

### Requirement: The controller's RBAC is the RBAC it declares

The rules of every Role and ClusterRole the module renders SHALL equal the rules of the corresponding role in `config/rbac` of the same tree: `opm-controller-manager-role` the rules `task dev:manifests` generates from the controller's RBAC markers, and the other seven roles the rules of their `config/rbac` files. The module SHALL hold no hand-written rule, and SHALL grant the controller's ServiceAccount no rule beyond those.

#### Scenario: A marker change reaches the module

- **WHEN** a controller RBAC marker gains a verb, `task dev:manifests` regenerates `config/rbac/role.yaml`, and the module is regenerated
- **THEN** the rendered manager ClusterRole carries the new verb and nothing else changed

#### Scenario: A new role in the kustomization reaches the module

- **WHEN** a Role or ClusterRole file is added to the `resources` of `config/rbac/kustomization.yaml` and the module's data are not regenerated
- **THEN** the drift check fails naming the role, with no list of role files to update by hand

### Requirement: Drift between the module and the controller fails the check

A check SHALL regenerate the module's CRD and RBAC data from `config/` and fail with a readable difference when the committed module data differ, and SHALL first fail when `config/` itself differs from what `task dev:manifests` generates. The check SHALL run on every pull request, and SHALL be runnable against the `config/` tree of a given controller release tag, so a module release can refuse to publish a module whose CRDs or RBAC differ from the controller release it deploys.

#### Scenario: A pull request with stale module data fails

- **WHEN** a pull request changes an API type or RBAC marker and does not regenerate the module's data
- **THEN** the check fails, naming the stale file and showing the difference

#### Scenario: Stale generated config fails first

- **WHEN** a pull request changes an API type and does not run `task dev:manifests`
- **THEN** the check fails on `config/` before comparing the module's data

#### Scenario: Checked against a controller release

- **WHEN** the check runs against the controller release tag the module names, and the module's data equal that tag's `config/`
- **THEN** it passes; and when they differ, it fails

### Requirement: The controller's pods satisfy Pod Security restricted

The pod template the module renders SHALL satisfy the Kubernetes Pod Security `restricted` profile with default values and with any `#config` value: `runAsNonRoot: true` and `seccompProfile: RuntimeDefault` at pod level, and on the container `allowPrivilegeEscalation: false`, all capabilities dropped. The pod-level seccomp profile covers the container, as in the pod template of `config/manager`; the container does not repeat it.

#### Scenario: Admitted under restricted enforcement

- **WHEN** a Pod built from the rendered Deployment's pod template is created in a namespace labeled `pod-security.kubernetes.io/enforce: restricted`
- **THEN** the API server admits it

#### Scenario: Admitted with every value set

- **WHEN** the module is rendered with every `#config` field set to a non-default value and a Pod is built from its pod template
- **THEN** the Pod is admitted under `restricted` as well

### Requirement: The controller's pod and Service stay those of the kustomize tree
While `config/manager` and `config/default` still install the controller for development (`task controller:installer`, `task controller:install`) and in e2e, the set of objects the module renders, the controller Deployment's spec and pod spec, and the metrics Service SHALL equal those of a kustomize build of `config/default`, apart from the image, labels, the selector, the fields the catalog sets to Kubernetes API defaults, and the bindings' names (a binding is matched by its role and subjects).

#### Scenario: A manifest-only edit fails the test

- **WHEN** a pull request changes the manager container's arguments, probes, environment, volumes or security context in `config/manager` and not in the module
- **THEN** the module's render test fails naming the differing field

#### Scenario: An object added to the kustomize tree only fails the test

- **WHEN** a pull request adds an object to `config/default`, such as a binding in `config/rbac` that grants the controller's ServiceAccount an existing role, and not to the module
- **THEN** the module's render test fails naming the object, a binding by its role and subjects

### Requirement: The configured registry mapping has one place

The registry mapping and the default service account SHALL be settable only through their typed values. The module SHALL refuse extra arguments that set `--registry` or `--default-service-account`, or that override the arguments the module renders itself (`--metrics-bind-address`, `--leader-elect`, `--health-probe-bind-address`), in either flag spelling the controller's flag parser accepts (one dash or two), so the mapping recorded in the instance's values is the one the controller runs with.

#### Scenario: The mapping through extra arguments is refused

- **WHEN** the module is rendered with an extra argument `--registry=example.com`
- **THEN** the render fails, naming the argument and the typed value to use instead

#### Scenario: The single-dash spelling is refused too

- **WHEN** the module is rendered with an extra argument `-registry=example.com`
- **THEN** the render fails the same way

### Requirement: A mirror needs only the repository value

Setting the image repository value SHALL change only the repository of the controller image: the rendered image SHALL keep the tag and digest the module names.

#### Scenario: A mirrored repository

- **WHEN** the module is rendered with the repository `registry.internal/opm/opm-controller`
- **THEN** the image is `registry.internal/opm/opm-controller:v<controller version>@sha256:<digest>`

### Requirement: The image's tag and digest are not values

The module's `#config` SHALL NOT accept an image tag, digest or pull policy, so no recorded value can keep an earlier release's image when the instance moves to another module version.

#### Scenario: A tag value is refused

- **WHEN** the module is rendered with a value setting the image tag
- **THEN** the render fails, the field not being allowed

#### Scenario: A digest value is refused

- **WHEN** the module is rendered with a value setting the image digest
- **THEN** the render fails, the field not being allowed

### Requirement: The module renders against its own pins with no cluster

The module SHALL render to the same objects against a platform generated from its own dependency pins, with no cluster and no Platform, for the same values. A test SHALL render it that way on every pull request.

#### Scenario: Offline render

- **WHEN** the module is rendered against a platform generated from the catalog release its `cue.mod` pins, with no kubeconfig
- **THEN** the render succeeds and yields the 19 objects

### Requirement: The module carries its own version and names one controller image
The repository SHALL carry the controller's OPM module at the path `opmodel.dev/modules/opm_controller` on the v0 major, with a version of its own that is independent of the controller binary's. The module's source SHALL name the controller image it deploys by a published controller release's version tag and content digest, and SHALL expose that controller version as a value readable from the module's source without rendering it and without a cluster.

#### Scenario: The controller version is read without a render

- **WHEN** a tool evaluates the module's controller-version value from the source tree, with no cluster and no instance
- **THEN** it reads one controller release version, such as `1.0.0-beta.6`, and the tag and digest the module renders the image with

### Requirement: Every rendered controller container runs the image the module names
As in requirement "The module carries its own version and names one controller image": Every rendered controller container SHALL run exactly that image, so one module version deploys exactly one controller version.

#### Scenario: The rendered image matches the named release

- **WHEN** the module is rendered with default values
- **THEN** the controller container's image is `ghcr.io/open-platform-model/opm-controller:v<controller version>@sha256:<digest>` with the version and digest the module names

### Requirement: Controller objects render through the catalog resource made for their kind
The module SHALL render the controller's CRDs, its Namespace, the controller Deployment, its ServiceAccount, the metrics Service, and every Role, ClusterRole, RoleBinding and ClusterRoleBinding through the first-party catalog resource made for that kind, apart from the exception below. The module SHALL render the controller's Namespace itself, so an install records it as an object of the instance. (Requirement: Administrator ClusterRoles render unbound through the raw-objects resource)

#### Scenario: The render contains the whole install shape

- **WHEN** the module is rendered with default values for the instance `opm-controller` in `opm-system`
- **THEN** the result holds 22 objects: 4 CRDs, 1 Namespace, 1 ServiceAccount, 1 Role, 10 ClusterRoles, 1 RoleBinding, 2 ClusterRoleBindings, 1 Service and 1 Deployment

### Requirement: Administrator ClusterRoles render unbound through the raw-objects resource
The administrator ClusterRoles the controller ships for users to bind, its viewer roles among them, SHALL render with no binding. Those administrator ClusterRoles SHALL render through the catalog's raw-objects resource, in one component that holds them and nothing else, with their rules taken from the generated RBAC data; no other object SHALL use the raw-objects resource.

#### Scenario: Raw objects only for the administrator roles

- **WHEN** the module's components are listed
- **THEN** exactly one of them carries the catalog's raw-objects resource, and it renders exactly `opm-controller-metrics-reader`, the three `opm-controller-moduleinstance-*-role` ClusterRoles, `opm-controller-platform-viewer-role`, `opm-controller-modulepackage-viewer-role`, `opm-controller-transformerregistration-viewer-role` and `opm-controller-transformerregistration-admin-role`

#### Scenario: Administrator roles render unbound

- **WHEN** the module is rendered
- **THEN** `opm-controller-metrics-reader`, the three `opm-controller-moduleinstance-*-role` ClusterRoles, `opm-controller-platform-viewer-role`, `opm-controller-modulepackage-viewer-role`, `opm-controller-transformerregistration-viewer-role` and `opm-controller-transformerregistration-admin-role` render with no binding naming them

### Requirement: Fixed names: namespaced objects
The module SHALL render the Namespace `opm-system`, the Deployment `opm-controller-manager`, the ServiceAccount `opm-controller-manager`, the Service `opm-controller-manager-metrics-service`, the Role `opm-controller-leader-election-role`, the names `config/` gives them under the prefix `opm-controller-`. (Requirement: Fixed names: first ClusterRoles) (Requirement: Fixed names: other ClusterRoles) (Requirement: Fixed names: CRDs)

#### Scenario: The fixed names render

- **WHEN** the module is rendered with default values
- **THEN** every name above appears with its kind, and every namespaced object is in `opm-system`

### Requirement: Fixed names: first ClusterRoles
The module SHALL render the ClusterRoles `opm-controller-manager-role`, `opm-controller-metrics-auth-role`, `opm-controller-metrics-reader`, `opm-controller-moduleinstance-admin-role`, `opm-controller-moduleinstance-editor-role`, `opm-controller-moduleinstance-viewer-role`, the names `config/` gives them under the prefix `opm-controller-`. (Requirement: Fixed names: namespaced objects) (Requirement: Fixed names: other ClusterRoles) (Requirement: Fixed names: CRDs)

#### Scenario: The first ClusterRole names render
- **WHEN** the module is rendered with default values
- **THEN** the ClusterRoles `opm-controller-manager-role`, `opm-controller-metrics-auth-role`, `opm-controller-metrics-reader`, `opm-controller-moduleinstance-admin-role`, `opm-controller-moduleinstance-editor-role` and `opm-controller-moduleinstance-viewer-role` appear with their kind

### Requirement: Fixed names: other ClusterRoles
The module SHALL render the ClusterRoles `opm-controller-platform-viewer-role`, `opm-controller-modulepackage-viewer-role`, `opm-controller-transformerregistration-viewer-role` and `opm-controller-transformerregistration-admin-role`, the names `config/` gives them under the prefix `opm-controller-`. Only a role binding MAY take the name the catalog derives from its role. (Requirement: Fixed names: namespaced objects) (Requirement: Fixed names: first ClusterRoles) (Requirement: Fixed names: CRDs)

#### Scenario: Bindings take catalog names

- **WHEN** the module is rendered
- **THEN** the three bindings are named by the catalog from their roles, and each binds its role to the ServiceAccount `opm-controller-manager` in `opm-system`

#### Scenario: The other ClusterRole names render
- **WHEN** the module is rendered with default values
- **THEN** the ClusterRoles `opm-controller-platform-viewer-role`, `opm-controller-modulepackage-viewer-role`, `opm-controller-transformerregistration-viewer-role` and `opm-controller-transformerregistration-admin-role` appear with their kind

### Requirement: Fixed names: CRDs
The module SHALL render the CRDs `moduleinstances.opmodel.dev`, `modulepackages.opmodel.dev`, `platforms.opmodel.dev` and `transformerregistrations.opmodel.dev`, the names `config/` gives them under the prefix `opm-controller-`. (Requirement: Fixed names: namespaced objects) (Requirement: Fixed names: first ClusterRoles) (Requirement: Fixed names: other ClusterRoles)

#### Scenario: The CRD names render
- **WHEN** the module is rendered with default values
- **THEN** the CRDs `moduleinstances.opmodel.dev`, `modulepackages.opmodel.dev`, `platforms.opmodel.dev` and `transformerregistrations.opmodel.dev` appear with their kind

### Requirement: The controller's tuning values are typed in #config and rendered into the Deployment
The module's `#config` SHALL type these values and render each into the controller Deployment: the controller image's repository, the registry mapping the controller resolves modules through (rendered as `--registry`), the default service account the controller applies as (rendered as `--default-service-account`), the controller container's resources, the replica count, and extra controller arguments appended after every typed argument. Each unset optional value SHALL leave its argument out.

#### Scenario: Every value reaches the Deployment

- **WHEN** the module is rendered with a repository, a registry mapping, a default service account, resources, two replicas and two extra arguments
- **THEN** the Deployment runs two replicas of the image from that repository, the container carries `--registry=<mapping>`, `--default-service-account=<name>` and the two extra arguments after them, and the given resources

#### Scenario: A CPU string the catalog cannot render is refused at the value

- **WHEN** the module is rendered with a CPU request or limit given as a string of cores, such as `"4"` or `"0.5"`
- **THEN** the module refuses the value, naming the field and the accepted forms (cores as a number, millicores as `"<n>m"`), instead of failing later in the catalog's Deployment transformer

### Requirement: Defaults reproduce the earlier manifest's Deployment and each resource quantity defaults on its own
As in requirement "The controller's tuning values are typed in #config and rendered into the Deployment": Defaults SHALL reproduce the Deployment of `config/manager`: one replica, requests `100m` CPU and `256Mi` memory, limits `2` CPU and `4Gi` memory. Each of those four resource quantities SHALL default on its own, so a value that sets one of them keeps the defaults of the others.

#### Scenario: One resources field keeps the other defaults

- **WHEN** the module is rendered with only the memory limit set, to `8Gi`
- **THEN** the container keeps the default CPU limit `2` and the default requests `100m` CPU and `256Mi` memory, and its `GOMEMLIMIT` is `6553MiB`

### Requirement: The memory limit always resolves and sets GOMEMLIMIT
As in requirement "The controller's tuning values are typed in #config and rendered into the Deployment": The memory limit SHALL always resolve to a value, default or given, so the container's `GOMEMLIMIT` is always defined; it SHALL be derived from that memory limit, not set as a value.

#### Scenario: The Go memory limit follows the memory limit

- **WHEN** the module is rendered with a memory limit
- **THEN** the container's `GOMEMLIMIT` is the floor of 80 percent of that limit in MiB (`3276MiB` for `4Gi`), so the soft limit never exceeds the hard one

#### Scenario: An unsupported memory unit is refused

- **WHEN** the module is rendered with a memory limit given as a plain number of bytes, such as `4294967296`, in decimal units, such as `"4G"`, or as a fraction, such as `"1.5Gi"`
- **THEN** the render fails with a message naming the accepted forms, `<n>Mi` and `<n>Gi`

### Requirement: A test compares the module's pod and Service with the kustomize build on every pull request
As in requirement "The controller's pod and Service stay those of the kustomize tree" (While `config/manager` and `config/default` still install the controller for development (`task controller:installer`, `task controller:install`) and in e2e, the set of objects the module renders, the controller Deployment's spec and pod spec, and the metrics Service): A test SHALL compare them on every pull request, so e2e never tests a controller pod the module does not ship.

#### Scenario: A pull request is compared with the kustomize build
- **WHEN** a pull request is opened
- **THEN** a test compares the set of objects the module renders, the controller Deployment's spec and pod spec, and the metrics Service with those of a kustomize build of `config/default`

#### Scenario: A controller release publishes no manifest of the kustomize tree
- **WHEN** a controller release is published
- **THEN** it carries no manifest built from `config/default`, and the module's render is the only install manifest

### Requirement: The module accepts an optional registryAuth value

The module's `#config` SHALL accept an optional value `registryAuth` with one field, `secretName`, a Kubernetes object name: lowercase letters, digits, `-` and `.`, starting and ending alphanumeric, at most 253 characters.

#### Scenario: A bad name is refused at the value

- **WHEN** the module is rendered with an empty `secretName`, an uppercase name, or a name longer than 253 characters
- **THEN** the render fails and names `registryAuth.secretName`

### Requirement: A set registryAuth mounts the Secret the administrator owns

When `registryAuth` is set, the controller Deployment SHALL gain exactly three things: the env `DOCKER_CONFIG=/etc/opm/docker`; a read-only mount of the volume `registry-auth` at `/etc/opm/docker`; and the volume `registry-auth`, a Secret volume of the named Secret with the one item `.dockerconfigjson` at `config.json`.

#### Scenario: The value is set

- **WHEN** the module is rendered with `registryAuth: secretName: "opm-registry-auth"`
- **THEN** the controller container has the env `DOCKER_CONFIG=/etc/opm/docker` and a read-only mount `registry-auth` at `/etc/opm/docker`, and the pod has a volume `registry-auth` from the Secret `opm-registry-auth` with the item `.dockerconfigjson` at `config.json`

### Requirement: The module owns no Secret and grants no Secret access

The module SHALL NOT render a Secret object for `registryAuth` and SHALL NOT add a rule on Secrets to any role it renders.

#### Scenario: The module owns no Secret and grants no Secret access

- **WHEN** the module is rendered with `registryAuth` set
- **THEN** the render contains no object of kind `Secret`, and no rendered Role or ClusterRole has a rule on `secrets`

### Requirement: An unset registryAuth changes nothing

When `registryAuth` is unset, the module SHALL render the same objects as before the value existed: no `DOCKER_CONFIG` env, no `registry-auth` mount and no `registry-auth` volume. The Deployment SHALL still equal the one the kustomize tree builds, the container SHALL keep a read-only root filesystem, and the manager role SHALL gain no rule.

#### Scenario: The value is unset

- **WHEN** the module is rendered with no `registryAuth`
- **THEN** the controller Deployment has no `DOCKER_CONFIG` env, no mount named `registry-auth` and no volume named `registry-auth`, and the kustomize parity check passes

### Requirement: A missing Secret keeps the pod from starting

The module SHALL NOT mark the `registry-auth` volume's Secret optional: the rendered volume SHALL carry no `optional` field, or `optional: false`. The volume SHALL NOT set a file mode that the controller's non-root user cannot read. A Secret that does not exist, or that lacks the key `.dockerconfigjson`, SHALL therefore keep the controller pod from starting, with a mount event that names the Secret.

#### Scenario: The Secret is not optional

- **WHEN** the module is rendered with `registryAuth` set
- **THEN** the `registry-auth` volume has no `optional: true`, and any `defaultMode` it sets is at least `0444`

#### Scenario: The Secret does not exist

- **WHEN** the controller is deployed with `registryAuth` set and the named Secret does not exist
- **THEN** the pod stays in `ContainerCreating` and an event of reason `FailedMount` names the Secret

### Requirement: registryAuth leaves the other values and guards as they are

Setting `registryAuth` SHALL NOT change the Deployment selector, the image, the arguments, the resources, the Pod Security posture or the read-only root filesystem. `extraArgs` SHALL keep refusing the arguments it refuses today.

#### Scenario: Every value set together

- **WHEN** the module is rendered with every other value set and `registryAuth` set
- **THEN** the selector equals the fixed selector, the arguments equal those rendered without `registryAuth`, and the pods are admitted under Pod Security restricted
