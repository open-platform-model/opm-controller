# Changelog

## [1.1.0](https://github.com/open-platform-model/opm-controller/compare/opm_controller-v1.0.0...opm_controller-v1.1.0) (2027-01-02)


### Features

* **apply:** keep an object that is marked with opmodel.dev/keep ([#535](https://github.com/open-platform-model/opm-controller/issues/535)) ([879e7d3](https://github.com/open-platform-model/opm-controller/commit/879e7d37246d597f061440f2fdd21f414a1df54e))
* **apply:** refuse a new version that would start on an empty disk ([#509](https://github.com/open-platform-model/opm-controller/issues/509)) ([329c851](https://github.com/open-platform-model/opm-controller/commit/329c851138e54b522c57ede27393575dd0f3a686))
* **controller:** let a deleted namespace go ([#470](https://github.com/open-platform-model/opm-controller/issues/470)) ([c2dc711](https://github.com/open-platform-model/opm-controller/commit/c2dc711e757a1dcf48ae58e83a358dc9ca20a1fb))
* **controller:** retry sooner and on request ([#471](https://github.com/open-platform-model/opm-controller/issues/471)) ([e835706](https://github.com/open-platform-model/opm-controller/commit/e83570689a2b4772643ce4f7f1b885f5f7dd9b39))
* **controller:** say what is wrong and what to do ([#480](https://github.com/open-platform-model/opm-controller/issues/480)) ([d039201](https://github.com/open-platform-model/opm-controller/commit/d0392014e3d77056f931872749c18aba38741268))
* **reconcile:** suspend the apps of a namespace and decide about their deletion by annotations ([#537](https://github.com/open-platform-model/opm-controller/issues/537)) ([a267966](https://github.com/open-platform-model/opm-controller/commit/a267966b995a0481a2fb7eb61cc2e6116ff50c40))
* wait until an app works, and put back what was changed by hand ([#543](https://github.com/open-platform-model/opm-controller/issues/543)) ([ae3b867](https://github.com/open-platform-model/opm-controller/commit/ae3b8672e90189f1e600b6beee5dd715fc6c4f23))


### Bug Fixes

* **controller:** give one instance one owner ([#494](https://github.com/open-platform-model/opm-controller/issues/494)) ([f3c1827](https://github.com/open-platform-model/opm-controller/commit/f3c1827b90292c9311f5476ae9f179457c1167ab))
* **controller:** keep other apps moving and report what is not ready ([#495](https://github.com/open-platform-model/opm-controller/issues/495)) ([757d741](https://github.com/open-platform-model/opm-controller/commit/757d7413f45c9f09b7e848c93ed59015738ff2cd))
* **controller:** record an apply before its first write ([#493](https://github.com/open-platform-model/opm-controller/issues/493)) ([9cba8ee](https://github.com/open-platform-model/opm-controller/commit/9cba8ee20a4d96dbdf51af20837fd5aa19285563))
* **controller:** use only the accepted catalog build of a claim ([#445](https://github.com/open-platform-model/opm-controller/issues/445)) ([0f95c8c](https://github.com/open-platform-model/opm-controller/commit/0f95c8caf5c9efafbb709a4cd95f1664af18e18c))
* **deps:** bump the controller module's opm catalog to v4.10.1 ([#505](https://github.com/open-platform-model/opm-controller/issues/505)) ([90826a1](https://github.com/open-platform-model/opm-controller/commit/90826a118e407ad74b5b3935b1fa110a584bc52f))
* **deps:** bump the controller module's opm catalog to v4.11.0 ([#515](https://github.com/open-platform-model/opm-controller/issues/515)) ([6ee17a8](https://github.com/open-platform-model/opm-controller/commit/6ee17a82bae59870d7d87a91ba296f37c0d84365))
* **deps:** bump the controller module's opm catalog to v4.9.1 ([#416](https://github.com/open-platform-model/opm-controller/issues/416)) ([068240d](https://github.com/open-platform-model/opm-controller/commit/068240de74281b0e775027c6d16e5c089fc2301a))
* **deps:** bump the controller module's opm catalog to v4.9.2 ([#432](https://github.com/open-platform-model/opm-controller/issues/432)) ([a6d70b6](https://github.com/open-platform-model/opm-controller/commit/a6d70b66045450c1b67fcc90df8f9d65de6e2182))

## [1.0.0](https://github.com/open-platform-model/opm-controller/compare/opm_controller-v0.2.3...opm_controller-v1.0.0) (2026-12-21)


### ⚠ BREAKING CHANGES

* **module:** the install module path is now opmodel.dev/modules/opm_controller@v1, in place of the v0 path. Import the new path. An upgrade from module 0.2.3 changes the module.opmodel.dev/uuid label on every object of the install.

### Features

* **module:** move the install module to major 1 ([#402](https://github.com/open-platform-model/opm-controller/issues/402)) ([279eeb1](https://github.com/open-platform-model/opm-controller/commit/279eeb112ae16ae79ead8cd092288aa97ff427f4))


### Bug Fixes

* **deps:** deploy controller v1.0.0 from the controller module ([#399](https://github.com/open-platform-model/opm-controller/issues/399)) ([e7d1fee](https://github.com/open-platform-model/opm-controller/commit/e7d1fee339ad4ff4889cbf58a2dcda3d99780584))

## [0.2.3](https://github.com/open-platform-model/opm-controller/compare/opm_controller-v0.2.2...opm_controller-v0.2.3) (2026-12-20)


### Bug Fixes

* **controller:** give a core major mismatch its own Platform reason ([#390](https://github.com/open-platform-model/opm-controller/issues/390)) ([addab6a](https://github.com/open-platform-model/opm-controller/commit/addab6af6a41ea79422278bf0944fd4d6b73dcc1))
* **deps:** deploy controller v1.0.0-beta.14 from the controller module ([#393](https://github.com/open-platform-model/opm-controller/issues/393)) ([61764c5](https://github.com/open-platform-model/opm-controller/commit/61764c5b5aaf65176a5d7fc37c4fe354f52297aa))

## [0.2.2](https://github.com/open-platform-model/opm-controller/compare/opm_controller-v0.2.1...opm_controller-v0.2.2) (2026-12-16)


### Bug Fixes

* **deps:** deploy controller v1.0.0-beta.13 from the controller module ([#373](https://github.com/open-platform-model/opm-controller/issues/373)) ([ef2cc1b](https://github.com/open-platform-model/opm-controller/commit/ef2cc1becccef46c1ecd49daee8f855cf4beab9c))

## [0.2.1](https://github.com/open-platform-model/opm-controller/compare/opm_controller-v0.2.0...opm_controller-v0.2.1) (2026-12-14)


### Bug Fixes

* **controller:** remove enhancement citations from the CRD descriptions ([#366](https://github.com/open-platform-model/opm-controller/issues/366)) ([70c7073](https://github.com/open-platform-model/opm-controller/commit/70c7073750bf8aa026fb8fb25583688fadbcc418))
* **deps:** deploy controller v1.0.0-beta.12 from the controller module ([#371](https://github.com/open-platform-model/opm-controller/issues/371)) ([02117d6](https://github.com/open-platform-model/opm-controller/commit/02117d6f97e1c033524caf90c9b691846ae01a08))

## [0.2.0](https://github.com/open-platform-model/opm-controller/compare/opm_controller-v0.1.2...opm_controller-v0.2.0) (2026-12-14)


### ⚠ BREAKING CHANGES

* **deps:** deploy controller v1.0.0-beta.11 from the controller module ([#364](https://github.com/open-platform-model/opm-controller/issues/364))
* the controller builds on opmodel.dev/core at major 1, through the library release whose kernel is on core 1.2.0. It resolves opmodel.dev/core at major 1 at startup, and each platform that it generates and each instance that it makes is on core major 1. Core 1.2.0 holds the same schema as core 2.0.0-beta.4, and the rendered objects are equal. No CRD, no flag and no value of the install module changes. To migrate: first, before the upgrade, move the cluster Platform to a catalog that is built on core 1, opmodel.dev/catalogs/opm at 4.9.0 or later; with an older catalog the Platform reports BuildFailed, or each workload render fails with "output is not concrete". Second, run only modules that hold opmodel.dev/core at major 1 in their dependency list, through their own imports or through a catalog on core 1; without it a render fails with "cannot find module providing package". Third, a registry mirror must hold opmodel.dev/core at v1.2.0, which the controller resolves at startup. Fourth, the install module opmodel.dev/modules/opm_controller pins core 1.2.0 and catalog 4.9.0 from its next release; take it only with a tool whose kernel is on core 1.

### Features

* build the controller on core 1.2.0 ([#362](https://github.com/open-platform-model/opm-controller/issues/362)) ([f6ca33a](https://github.com/open-platform-model/opm-controller/commit/f6ca33a62216a7e6d3c36360dff54b3bdedc1092))


### Bug Fixes

* **controller:** record catalog versions in their bare spelling ([#338](https://github.com/open-platform-model/opm-controller/issues/338)) ([8168183](https://github.com/open-platform-model/opm-controller/commit/81681835af6fab7c73a8dd70dab221bc6b09eabe))
* **deps:** bump the controller module's opm catalog to v4.8.0 ([#343](https://github.com/open-platform-model/opm-controller/issues/343)) ([179552c](https://github.com/open-platform-model/opm-controller/commit/179552c102e9926008cf32d3355ada7959d68a3e))
* **deps:** deploy controller v1.0.0-beta.11 from the controller module ([#364](https://github.com/open-platform-model/opm-controller/issues/364)) ([ad34763](https://github.com/open-platform-model/opm-controller/commit/ad34763844f3e566c6b6765157f69add487057ff))

## [0.1.2](https://github.com/open-platform-model/opm-controller/compare/opm_controller-v0.1.1...opm_controller-v0.1.2) (2026-10-27)


### Features

* **module:** take registry logins from a Secret through registryAuth.secretName ([#326](https://github.com/open-platform-model/opm-controller/issues/326)) ([935d628](https://github.com/open-platform-model/opm-controller/commit/935d62824e9c47e9e2e9bd1ee650ddb7b176665b))

## [0.1.1](https://github.com/open-platform-model/opm-controller/compare/opm_controller-v0.1.0...opm_controller-v0.1.1) (2026-10-23)


### Bug Fixes

* **deps:** bump the controller module's opm catalog to v4.7.0 and core to v2.0.0-beta.4 ([#312](https://github.com/open-platform-model/opm-controller/issues/312)) ([f3cf9c6](https://github.com/open-platform-model/opm-controller/commit/f3cf9c6bbfe54aaf3d79e0c009fe47dfcab1f03e))
* **deps:** deploy controller v1.0.0-beta.10 from the controller module ([#316](https://github.com/open-platform-model/opm-controller/issues/316)) ([3cbd36d](https://github.com/open-platform-model/opm-controller/commit/3cbd36d3f3ef8a7af08c72adaf0879445dfa1fa2))

## 0.1.0 (2026-10-21)


### ⚠ BREAKING CHANGES

* **deps:** deploy controller v1.0.0-beta.9 from the controller module ([#308](https://github.com/open-platform-model/opm-controller/issues/308))
* rename opm-operator to opm-controller ([#297](https://github.com/open-platform-model/opm-controller/issues/297))

### Bug Fixes

* **deps:** deploy controller v1.0.0-beta.9 from the controller module ([#308](https://github.com/open-platform-model/opm-controller/issues/308)) ([f4c2bd7](https://github.com/open-platform-model/opm-controller/commit/f4c2bd74181434378b7ba1d3e87bc825bffdb428))


### Code Refactoring

* rename opm-operator to opm-controller ([#297](https://github.com/open-platform-model/opm-controller/issues/297)) ([1f0e247](https://github.com/open-platform-model/opm-controller/commit/1f0e247d226d4543c4fa4ef8f03aa9673d834e83))

## Changelog
