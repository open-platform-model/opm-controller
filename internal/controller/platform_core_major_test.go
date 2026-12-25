/*
Copyright 2026.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package controller

import (
	"errors"
	"fmt"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	oerrors "github.com/open-platform-model/library/opm/errors"
	apimeta "k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	ctrl "sigs.k8s.io/controller-runtime"

	releasesv1alpha1 "github.com/open-platform-model/opm-controller/api/v1alpha1"
	platformstore "github.com/open-platform-model/opm-controller/internal/platform"
	opmreconcile "github.com/open-platform-model/opm-controller/internal/reconcile"
	"github.com/open-platform-model/opm-controller/internal/status"
)

// The core major refusal is driven with a built CoreMajorMismatchError: the
// kernel is a concrete type, and a catalog on another core major in the test
// registry is a fixture the plan chose not to publish. The library tests that
// the real kernel returns this error for a real catalog; these specs pin what
// the controller does with it.
var _ = Describe("Platform Controller core major refusal", func() {
	const (
		kernelCore  = "opmodel.dev/core@v1"
		catalogCore = "opmodel.dev/core@v2"
		catalog     = "opmodel.dev/catalogs/opm@v4"
		buildError  = "#registry.foo.version: conflicting values \"1.0.0\" and \"2.0.0\""
	)

	// mismatch is the refusal of the scenario: the opm catalog 4.8.0 imports
	// core v2 and the kernel is built on core v1.
	mismatch := func(version string, cause error) *oerrors.CoreMajorMismatchError {
		return &oerrors.CoreMajorMismatchError{
			Platform:   PlatformModulePath,
			KernelCore: kernelCore,
			Modules: []oerrors.CoreMajorModule{{
				Module:  catalog,
				Version: version,
				Cores:   []string{catalogCore},
			}},
			Cause: cause,
		}
	}

	// refuseBuild runs one reconcile's worth of a failed build, routed as the
	// reconciler routes the error of AcquirePlatformFromDir: the reason and
	// the message from platformBuildRefusal, the whole error to failReconcile.
	refuseBuild := func(r *PlatformReconciler, plat *releasesv1alpha1.Platform, buildErr error) ctrl.Result {
		reason, msg := platformBuildRefusal(ctx, buildErr, "/srv/generated")
		res, err := r.failReconcile(ctx, freshPatcher(plat), plat, reason, buildErr, msg)
		Expect(err).NotTo(HaveOccurred())
		return res
	}

	Describe("the reason and the message of a failed build", func() {
		It("gives CoreMajorMismatch and the error text for a bare mismatch", func() {
			// Scenario: A catalog on another core major is refused with its own reason
			// Fails when: a bare CoreMajorMismatchError is reported as BuildFailed, or its message carries the building platform module prefix.
			built := mismatch("4.8.0", nil)

			reason, msg := platformBuildRefusal(ctx, built, "/srv/generated")

			Expect(reason).To(Equal("CoreMajorMismatch"))
			Expect(msg).To(Equal(built.Error()))
			Expect(msg).To(HavePrefix("catalog module opmodel.dev/catalogs/opm@v4 4.8.0"))
			Expect(msg).To(ContainSubstring(catalogCore))
			Expect(msg).To(ContainSubstring(kernelCore))
			Expect(msg).NotTo(ContainSubstring("building platform module"))
		})

		It("finds the mismatch inside a wrap and leaves the wrap text out", func() {
			// Scenario: A catalog on another core major is refused with its own reason
			// Fails when: a wrapped mismatch is not found (BuildFailed), or the wrap text or the controller prefix stays in the message.
			built := mismatch("4.8.0", nil)
			wrapped := fmt.Errorf("Kernel.AcquirePlatformFromDir: %w", built)

			reason, msg := platformBuildRefusal(ctx, wrapped, "/srv/generated")

			Expect(reason).To(Equal("CoreMajorMismatch"))
			Expect(msg).To(Equal(built.Error()))
			Expect(msg).To(HavePrefix("catalog module opmodel.dev/catalogs/opm@v4 4.8.0"))
			Expect(msg).NotTo(ContainSubstring("Kernel.AcquirePlatformFromDir"))
		})

		It("keeps the reason when the platform does not build and ends the message with the build error", func() {
			// Scenario: A refusal of a platform that does not build keeps the reason
			// Fails when: a mismatch with a Cause is reported as BuildFailed, because the cause is taken for another build failure, or the build error is dropped from the message.
			built := mismatch("4.8.0", errors.New(buildError))

			reason, msg := platformBuildRefusal(ctx, built, "/srv/generated")

			Expect(reason).To(Equal("CoreMajorMismatch"))
			Expect(msg).To(HaveSuffix(buildError))
			Expect(msg).To(HavePrefix("catalog module opmodel.dev/catalogs/opm@v4 4.8.0"))
			Expect(msg).NotTo(ContainSubstring("building platform module"))
		})

		It("keeps the reason for a wrapped mismatch with a cause", func() {
			// Scenario: A refusal of a platform that does not build keeps the reason
			// Fails when: the mismatch is found only at the top of the chain, so a wrapped one with a cause turns into BuildFailed.
			wrapped := fmt.Errorf("acquiring platform: %w", mismatch("4.8.0", errors.New(buildError)))

			reason, msg := platformBuildRefusal(ctx, wrapped, "/srv/generated")

			Expect(reason).To(Equal("CoreMajorMismatch"))
			Expect(msg).To(HaveSuffix(buildError))
			Expect(msg).NotTo(ContainSubstring("acquiring platform"))
		})

		It("gives BuildFailed with the prefix for a build error that holds no mismatch", func() {
			// Scenario: Another build failure keeps BuildFailed
			// Fails when: an error that holds no CoreMajorMismatchError gets another reason, or loses the building platform module prefix.
			reason, msg := platformBuildRefusal(ctx, errors.New(buildError), "/srv/generated")

			Expect(reason).To(Equal("BuildFailed"))
			Expect(msg).To(Equal("building platform module: " + buildError))
		})

		It("gives BuildFailed for a wrapped error that only names a core major in its text", func() {
			// Scenario: Another build failure keeps BuildFailed
			// Fails when: the mismatch is detected from the error text and not from its type, so a plain error that names a core major is refused as CoreMajorMismatch.
			plain := fmt.Errorf("loading: %w", errors.New("catalog module "+catalog+" is built on "+catalogCore))

			reason, msg := platformBuildRefusal(ctx, plain, "/srv/generated")

			Expect(reason).To(Equal("BuildFailed"))
			Expect(msg).To(HavePrefix("building platform module: "))
		})
	})

	It("names no directory of the generated module", func() {
		_, msg := platformBuildRefusal(ctx, errors.New("building platform package from /srv/generated/g1: "+buildError), "/srv/generated/g1")

		Expect(msg).To(Equal("building platform module: building platform package from .: " + buildError))
	})

	Describe("the refusal on the Platform", func() {
		AfterEach(func() {
			deletePlatform()
		})

		It("refuses with Ready=False, Stalled=True, the reason, the error text, a Warning event and the earlier store record", func() {
			// Scenario: A catalog on another core major is refused with its own reason
			// Done when: an envtest spec that feeds a built CoreMajorMismatchError to the Platform failure path
			// sees Ready=False, Stalled=True, reason CoreMajorMismatch, the error text as the message,
			// a Warning event and the earlier store record
			// Fails when: any of the six outcomes is missing: Ready not False, Stalled not True, another reason, a prefixed message, no Warning event, or the last good record dropped.
			store := platformstore.NewStore()
			lastGood := generatedMarker(7)
			store.SetGenerated(lastGood)
			r, recorder := failureReconciler(store)
			plat := createSingleton()
			built := mismatch("4.8.0", nil)

			refuseBuild(r, plat, built)

			fetched := fetchPlatform()
			ready := readyCondition(fetched)
			Expect(ready.Status).To(Equal(metav1.ConditionFalse))
			Expect(ready.Reason).To(Equal("CoreMajorMismatch"))
			Expect(ready.Message).To(Equal(built.Error() + lastGoodNote))
			stalled := apimeta.FindStatusCondition(fetched.Status.Conditions, status.StalledCondition)
			Expect(stalled).NotTo(BeNil())
			Expect(stalled.Status).To(Equal(metav1.ConditionTrue))
			Expect(stalled.Reason).To(Equal("CoreMajorMismatch"))
			Expect(recorder.Events).To(Receive(Equal("Warning CoreMajorMismatch " + built.Error() + lastGoodNote)))

			held, ok := store.Generated()
			Expect(ok).To(BeTrue())
			Expect(held.Platform).To(BeIdenticalTo(lastGood.Platform))
			Expect(store.Identity()).To(Equal(platformIdentity(7)))
		})

		It("names the catalog and both core majors on the condition and requeues on the stalled interval", func() {
			// Scenario: A catalog on another core major is refused with its own reason
			// Fails when: the condition message does not start with the catalog and its version, misses a core major, or a mismatch alone is rechecked on the short interval as if it would heal.
			r, _ := failureReconciler(platformstore.NewStore())
			plat := createSingleton()

			res := refuseBuild(r, plat, mismatch("4.8.0", nil))

			ready := readyCondition(fetchPlatform())
			Expect(ready.Reason).To(Equal("CoreMajorMismatch"))
			Expect(ready.Message).To(HavePrefix("catalog module opmodel.dev/catalogs/opm@v4 4.8.0"))
			Expect(ready.Message).To(ContainSubstring(catalogCore))
			Expect(ready.Message).To(ContainSubstring(kernelCore))
			Expect(res.RequeueAfter).To(Equal(opmreconcile.StalledRecheckInterval))
		})

		It("keeps the reason on the Platform when the platform does not build", func() {
			// Scenario: A refusal of a platform that does not build keeps the reason
			// Fails when: a mismatch with a build error as its cause reaches the Platform as BuildFailed, or the build error is not at the end of the condition message.
			r, recorder := failureReconciler(platformstore.NewStore())
			plat := createSingleton()

			refuseBuild(r, plat, mismatch("4.8.0", errors.New(buildError)))

			ready := readyCondition(fetchPlatform())
			Expect(ready.Status).To(Equal(metav1.ConditionFalse))
			Expect(ready.Reason).To(Equal("CoreMajorMismatch"))
			Expect(ready.Message).To(HaveSuffix(buildError))
			Expect(recorder.Events).To(Receive(HavePrefix("Warning CoreMajorMismatch ")))
		})

		It("keeps the last good platform through a core major refusal", func() {
			// Scenario: The last good platform stays in use after a core major refusal
			// Fails when: a core major refusal clears or replaces the stored platform, so renders lose the last good package.
			store := platformstore.NewStore()
			lastGood := generatedMarker(7)
			store.SetGenerated(lastGood)
			r, _ := failureReconciler(store)
			plat := createSingleton()

			refuseBuild(r, plat, mismatch("4.8.0", nil))

			held, ok := store.Generated()
			Expect(ok).To(BeTrue(), "the last good platform must keep serving renders through a core major refusal")
			Expect(held.Platform).To(BeIdenticalTo(lastGood.Platform))
			Expect(store.Identity()).To(Equal(platformIdentity(7)))
		})

		It("records no package when the first generation is refused for its core major", func() {
			// Scenario: The last good platform stays in use after a core major refusal
			// Fails when: a refused package is recorded in an empty store, so renders use a platform on another core major.
			store := platformstore.NewStore()
			r, _ := failureReconciler(store)
			plat := createSingleton()

			refuseBuild(r, plat, mismatch("4.8.0", nil))

			_, ok := store.Generated()
			Expect(ok).To(BeFalse(), "a refused generation records no package")
			Expect(store.Identity().IsZero()).To(BeTrue())
			Expect(readyCondition(fetchPlatform()).Reason).To(Equal("CoreMajorMismatch"))
		})

		It("emits the Warning event only when the refusal changes", func() {
			// Scenario: A catalog on another core major is refused with its own reason
			// Fails when: an unchanged refusal re-emits its event on each recheck, or a refusal with a new message emits none.
			r, recorder := failureReconciler(platformstore.NewStore())
			plat := createSingleton()

			refuseBuild(r, plat, mismatch("4.8.0", nil))
			refuseBuild(r, plat, mismatch("4.8.0", nil))
			Expect(recorder.Events).To(HaveLen(1), "an unchanged refusal must not re-emit the warning event")

			refuseBuild(r, plat, mismatch("4.9.0", nil))
			Expect(recorder.Events).To(HaveLen(2), "a refusal with a new message is a change of the condition")
		})

		It("keeps BuildFailed on the Platform for a build error that holds no mismatch", func() {
			// Scenario: Another build failure keeps BuildFailed
			// Fails when: another build failure reaches the Platform with a reason other than BuildFailed, or without the building platform module prefix.
			r, recorder := failureReconciler(platformstore.NewStore())
			plat := createSingleton()

			refuseBuild(r, plat, errors.New(buildError))

			ready := readyCondition(fetchPlatform())
			Expect(ready.Status).To(Equal(metav1.ConditionFalse))
			Expect(ready.Reason).To(Equal("BuildFailed"))
			Expect(ready.Message).To(Equal("building platform module: " + buildError))
			Expect(recorder.Events).To(Receive(HavePrefix("Warning BuildFailed building platform module: ")))
		})
	})
})
