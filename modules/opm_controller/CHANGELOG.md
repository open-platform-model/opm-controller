# Changelog

## [1.9.0](https://github.com/open-platform-model/opm-controller/compare/opm_controller-v1.8.0...opm_controller-v1.9.0) (2027-01-02)


### Features

* wait until an app works, and put back what was changed by hand (v1) ([#544](https://github.com/open-platform-model/opm-controller/issues/544)) ([f35244a](https://github.com/open-platform-model/opm-controller/commit/f35244a1726fcbe64be869426819ae3ab56e37bc))


### Bug Fixes

* **deps:** deploy controller v1.9.0 from the controller module ([#555](https://github.com/open-platform-model/opm-controller/issues/555)) ([90ee222](https://github.com/open-platform-model/opm-controller/commit/90ee22297709db9a431025650bb25ad40761bee2))

## [1.8.0](https://github.com/open-platform-model/opm-controller/compare/opm_controller-v1.7.0...opm_controller-v1.8.0) (2027-01-01)


### Features

* **reconcile:** suspend the apps of a namespace and decide about their deletion by annotations (v1) ([#538](https://github.com/open-platform-model/opm-controller/issues/538)) ([8b8a147](https://github.com/open-platform-model/opm-controller/commit/8b8a1471b1dbbbaec81e90f0c9f950c2b7a86476))


### Bug Fixes

* **deps:** deploy controller v1.8.0 from the controller module ([#550](https://github.com/open-platform-model/opm-controller/issues/550)) ([4fd497e](https://github.com/open-platform-model/opm-controller/commit/4fd497ec8a4ced248ce06618a4a6c2a12bc3e913))

## [1.7.0](https://github.com/open-platform-model/opm-controller/compare/opm_controller-v1.6.1...opm_controller-v1.7.0) (2027-01-01)


### Features

* **apply:** keep an object that is marked with opmodel.dev/keep ([#536](https://github.com/open-platform-model/opm-controller/issues/536)) ([411f56e](https://github.com/open-platform-model/opm-controller/commit/411f56e8b49c2e38ee0a6b1b0c7011513a0fc9c3))


### Bug Fixes

* **deps:** deploy controller v1.7.0 from the controller module ([#547](https://github.com/open-platform-model/opm-controller/issues/547)) ([7aa712f](https://github.com/open-platform-model/opm-controller/commit/7aa712fa28434c2beecf8a3d26dfa5267445553b))

## [1.6.1](https://github.com/open-platform-model/opm-controller/compare/opm_controller-v1.6.0...opm_controller-v1.6.1) (2026-12-31)


### Bug Fixes

* **deps:** deploy controller v1.6.1 from the controller module ([#541](https://github.com/open-platform-model/opm-controller/issues/541)) ([3f382be](https://github.com/open-platform-model/opm-controller/commit/3f382be38b644d83fbf6de1b4f9840d74330c9f4))

## [1.6.0](https://github.com/open-platform-model/opm-controller/compare/opm_controller-v1.5.0...opm_controller-v1.6.0) (2026-12-26)


### Features

* **deps:** deploy controller v1.6.0 from the controller module ([#522](https://github.com/open-platform-model/opm-controller/issues/522)) ([424e9eb](https://github.com/open-platform-model/opm-controller/commit/424e9eb39f00603691241fc09ae478f556f80efc))

## [1.5.0](https://github.com/open-platform-model/opm-controller/compare/opm_controller-v1.3.0...opm_controller-v1.5.0) (2026-12-26)


### Features

* **apply:** refuse a new version that would start on an empty disk ([#510](https://github.com/open-platform-model/opm-controller/issues/510)) ([ff961e3](https://github.com/open-platform-model/opm-controller/commit/ff961e3cf171a360d446c55e5972adeb6aa36b96))
* **deps:** deploy controller v1.5.0 from the controller module ([#513](https://github.com/open-platform-model/opm-controller/issues/513)) ([978da53](https://github.com/open-platform-model/opm-controller/commit/978da53d60cdf8e99640a8846aba81b2a2bdc7f0))

## [1.3.0](https://github.com/open-platform-model/opm-controller/compare/opm_controller-v1.2.0...opm_controller-v1.3.0) (2026-12-25)


### Features

* **deps:** deploy controller v1.3.0 from the controller module ([#504](https://github.com/open-platform-model/opm-controller/issues/504)) ([cfb260f](https://github.com/open-platform-model/opm-controller/commit/cfb260f30df6615060e6354af90e0c19a1a717a6))


### Bug Fixes

* **controller:** give one instance one owner ([#497](https://github.com/open-platform-model/opm-controller/issues/497)) ([1229a0e](https://github.com/open-platform-model/opm-controller/commit/1229a0e3e32508e94fa5a02c531199c26f101acd))
* **controller:** keep other apps moving and report what is not ready ([#501](https://github.com/open-platform-model/opm-controller/issues/501)) ([64c82d6](https://github.com/open-platform-model/opm-controller/commit/64c82d6bdfa4be47d4a4e9f604fdf8b90433a30a))
* **controller:** record an apply before its first write ([#496](https://github.com/open-platform-model/opm-controller/issues/496)) ([0776073](https://github.com/open-platform-model/opm-controller/commit/07760731104e7b343fc51d088c4090bfdb974416))

## [1.2.0](https://github.com/open-platform-model/opm-controller/compare/opm_controller-v1.1.0...opm_controller-v1.2.0) (2026-12-25)


### Features

* **controller:** say what is wrong and what to do ([#486](https://github.com/open-platform-model/opm-controller/issues/486)) ([6e26601](https://github.com/open-platform-model/opm-controller/commit/6e26601df0c35814495ea9539e18796603450687))


### Bug Fixes

* **deps:** deploy controller v1.2.0 from the controller module ([#491](https://github.com/open-platform-model/opm-controller/issues/491)) ([a868293](https://github.com/open-platform-model/opm-controller/commit/a868293a2bcef2a262ade8b495a9ff4c0c930996))

## [1.1.0](https://github.com/open-platform-model/opm-controller/compare/opm_controller-v1.0.6...opm_controller-v1.1.0) (2026-12-24)


### Features

* **controller:** let a deleted namespace go ([#475](https://github.com/open-platform-model/opm-controller/issues/475)) ([1c267a2](https://github.com/open-platform-model/opm-controller/commit/1c267a212b28b017f7a01d6f804d6839a3b11490))
* **controller:** retry sooner and on request ([#476](https://github.com/open-platform-model/opm-controller/issues/476)) ([f654b0f](https://github.com/open-platform-model/opm-controller/commit/f654b0f7df60ee81c89b728678e8568f137ec5fb))


### Bug Fixes

* **deps:** deploy controller v1.1.0 from the controller module ([#478](https://github.com/open-platform-model/opm-controller/issues/478)) ([16455e8](https://github.com/open-platform-model/opm-controller/commit/16455e81b8c4e36138fb4aefb9780b1ad0f13885))

## [1.0.6](https://github.com/open-platform-model/opm-controller/compare/opm_controller-v1.0.5...opm_controller-v1.0.6) (2026-12-24)


### Bug Fixes

* **deps:** deploy controller v1.0.6 from the controller module ([#459](https://github.com/open-platform-model/opm-controller/issues/459)) ([02963c1](https://github.com/open-platform-model/opm-controller/commit/02963c1ed9c071319d93e5a7cca08165bded5ac9))

## [1.0.5](https://github.com/open-platform-model/opm-controller/compare/opm_controller-v1.0.4...opm_controller-v1.0.5) (2026-12-24)


### Bug Fixes

* **controller:** use only the accepted catalog build of a claim ([#448](https://github.com/open-platform-model/opm-controller/issues/448)) ([31a7a4b](https://github.com/open-platform-model/opm-controller/commit/31a7a4b95af59b872a5934cc7e31298d1d11b3d6))
* **deps:** deploy controller v1.0.5 from the controller module ([#452](https://github.com/open-platform-model/opm-controller/issues/452)) ([7387e86](https://github.com/open-platform-model/opm-controller/commit/7387e86dcad8302e5c687af0c3d090933e65c655))

## [1.0.4](https://github.com/open-platform-model/opm-controller/compare/opm_controller-v1.0.3...opm_controller-v1.0.4) (2026-12-23)


### Bug Fixes

* **deps:** deploy controller v1.0.4 from the controller module ([#442](https://github.com/open-platform-model/opm-controller/issues/442)) ([b20f822](https://github.com/open-platform-model/opm-controller/commit/b20f822353bf4cfd17bf309ad940cc1f176cb50d))

## [1.0.3](https://github.com/open-platform-model/opm-controller/compare/opm_controller-v1.0.2...opm_controller-v1.0.3) (2026-12-23)


### Bug Fixes

* **deps:** deploy controller v1.0.3 from the controller module ([#435](https://github.com/open-platform-model/opm-controller/issues/435)) ([fb78287](https://github.com/open-platform-model/opm-controller/commit/fb782870813e1bb32e67442ab8045c75830c525b))

## [1.0.2](https://github.com/open-platform-model/opm-controller/compare/opm_controller-v1.0.1...opm_controller-v1.0.2) (2026-12-23)


### Bug Fixes

* **deps:** deploy controller v1.0.2 from the controller module ([#423](https://github.com/open-platform-model/opm-controller/issues/423)) ([aca594e](https://github.com/open-platform-model/opm-controller/commit/aca594e54c59e27479b95ee9ee2508e4e0f4144d))

## [1.0.1](https://github.com/open-platform-model/opm-controller/compare/opm_controller-v1.0.0...opm_controller-v1.0.1) (2026-12-22)


### Bug Fixes

* **deps:** deploy controller v1.0.1 from the controller module ([#411](https://github.com/open-platform-model/opm-controller/issues/411)) ([e8888e6](https://github.com/open-platform-model/opm-controller/commit/e8888e63b9c34ba8601a3752cf91ef06c834a5eb))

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
