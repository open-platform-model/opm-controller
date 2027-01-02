package reconcile_test

import (
	"fmt"
	"sync"
	"sync/atomic"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	apimeta "k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/open-platform-model/library/opm/kernel"

	releasesv1alpha1 "github.com/open-platform-model/opm-controller/api/v1alpha1"
	"github.com/open-platform-model/opm-controller/internal/status"
)

const (
	namespacePruneKey = "opmodel.dev/prune"

	// suspends and deletes are values of the two marks.
	suspends, deletes = "true", "true"
)

// markNamespace sets an annotation of the namespace of the tests, and takes it
// away after the spec. An empty value takes it away now.
func markNamespace(key, value string) {
	GinkgoHelper()
	set := func(value string) {
		GinkgoHelper()
		quoted := "null"
		if value != "" {
			quoted = fmt.Sprintf("%q", value)
		}
		mark := client.RawPatch(types.MergePatchType, fmt.Appendf(nil, `{"metadata":{"annotations":{%q:%s}}}`, key, quoted))
		Expect(k8sClient.Patch(ctx, &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: namespace}}, mark)).To(Succeed())
	}
	set(value)
	if value != "" {
		DeferCleanup(func() { set("") })
	}
}

// ask is reconcileNow without the wait for the answer.
func (s *undoSubject) ask(request string) {
	GinkgoHelper()
	Expect(k8sClient.Patch(ctx, s.app(Default), client.RawPatch(types.MergePatchType, fmt.Appendf(nil,
		`{"metadata":{"annotations":{%q:%q}}}`, releasesv1alpha1.AnnotationReconcileRequestedAt, request)))).To(Succeed())
}

// expectSuspended waits until the app says that the annotation of its
// namespace suspends it, and returns the message.
func (s *undoSubject) expectSuspended() string {
	GinkgoHelper()
	var message string
	Eventually(func(g Gomega) {
		ready := apimeta.FindStatusCondition(s.app(g).GetConditions(), status.ReadyCondition)
		g.Expect(ready).NotTo(BeNil())
		g.Expect(ready.Status).To(Equal(metav1.ConditionFalse))
		g.Expect(ready.Reason).To(Equal(status.SuspendedReason), ready.Message)
		g.Expect(ready.Message).To(ContainSubstring(namespaceSuspendKey))
		message = ready.Message
	}, undoWithin, undoPoll).Should(Succeed())
	return message
}

var _ = Describe("Hand edits in a suspended namespace (manager-driven)", func() {
	const (
		undo   = releasesv1alpha1.DriftCorrectionUndo
		report = releasesv1alpha1.DriftCorrectionReport
	)
	type renders = func(version string) ([]*kernel.Compiled, error)

	for _, kind := range []struct {
		name, short string
		start       func(string, releasesv1alpha1.DriftCorrection, renders, ...client.Object) followedApp
	}{
		{"ModuleInstance", "mi", func(
			name string, correction releasesv1alpha1.DriftCorrection, of renders, remove ...client.Object,
		) followedApp {
			s := undoInstance(name, correction, "", of, remove...)
			return followedApp{undoSubject: s, reconcileNow: s.reconcileNow}
		}},
		{"ModulePackage", "pkg", func(
			name string, correction releasesv1alpha1.DriftCorrection, of renders, remove ...client.Object,
		) followedApp {
			s := undoPackage(name, correction, of, remove...)
			return followedApp{undoSubject: s.undoSubject, reconcileNow: s.reconcileNow}
		}},
	} {
		Describe("of a "+kind.name, func() {
			settingsOf := func(name string, correction releasesv1alpha1.DriftCorrection) followedApp {
				GinkgoHelper()
				s := kind.start(name, correction, always(settings(name, asRendered)), configMapOf(name))
				s.expectInSync(undoSettles)
				return s
			}
			saysNothing := func(s followedApp) func(Gomega) {
				return func(g Gomega) {
					g.Expect(apimeta.FindStatusCondition(s.app(g).GetConditions(), status.DriftedCondition)).To(BeNil(),
						"nobody compares, so nobody can say that it is in sync")
				}
			}

			for _, value := range []string{suspends, "ture"} {
				It(fmt.Sprintf("stay while the mark is %q, and go back after it", value), func() {
					name := "ns-undo-" + value + "-" + kind.short
					s := settingsOf(name, undo)

					markNamespace(namespaceSuspendKey, value)
					message := s.expectSuspended()
					if value != suspends {
						Expect(message).To(And(ContainSubstring(value), ContainSubstring("not allowed")))
					}
					Eventually(saysNothing(s), undoWithin, undoPoll).Should(Succeed())
					Eventually(func() int { return s.tap.openWatches() }, undoSettles, undoPoll).Should(BeZero())
					editKey(kubectlEdit, name, "one")
					expectStays(name)
					s.ask("while-suspended")
					expectStays(name)
					Expect(s.undone(Default)).To(BeEmpty())

					markNamespace(namespaceSuspendKey, "")
					expectBack(name)
					s.expectInSync(undoSettles)
				})
			}

			It("are named after it with Report, and a report from before stays", func() {
				name := "ns-report-" + kind.short
				s := settingsOf(name, report)
				editKey(kubectlEdit, name, "one")
				s.expectReported(undoSettles, ContainSubstring(".data.one"))

				markNamespace(namespaceSuspendKey, suspends)
				s.expectSuspended()
				editKey(kubectlEdit, name, "two")
				Consistently(func(g Gomega) string { return s.drifted(g).Message }, undoNever, undoPoll).
					Should(And(ContainSubstring(".data.one"), Not(ContainSubstring(".data.two"))))

				markNamespace(namespaceSuspendKey, "")
				s.expectReported(undoSettles, And(ContainSubstring(".data.one"), ContainSubstring(".data.two")))
				Expect(keyOf(name, "one")(Default)).To(Equal(byHand))
			})

			It("stay when the mark comes while an undo waits for its next try", func() {
				name := "ns-pause-" + kind.short
				s := settingsOf(name, undo)
				editKey(kubectlEdit, name, "one")
				expectBack(name)
				editKey(kubectlEdit, name, "one")
				Eventually(func(g Gomega) string { return s.drifted(g).Message }, undoWithin, undoPoll).
					Should(ContainSubstring("next at "))

				markNamespace(namespaceSuspendKey, suspends)
				s.expectSuspended()
				Consistently(keyOf(name, "one"), firstPause+undoNever, undoPoll).Should(Equal(byHand))

				markNamespace(namespaceSuspendKey, "")
				expectBack(name)
			})

			It("stay when the mark comes while the render that would undo them runs", func() {
				name := "ns-render-" + kind.short
				var hold atomic.Bool
				rendering, goOn := make(chan struct{}), make(chan struct{})
				var once, release sync.Once
				DeferCleanup(func() { release.Do(func() { close(goOn) }) })
				s := kind.start(name, undo, func(string) ([]*kernel.Compiled, error) {
					if hold.Load() {
						once.Do(func() { close(rendering) })
						<-goOn
					}
					return []*kernel.Compiled{settings(name, asRendered)}, nil
				}, configMapOf(name))
				s.expectInSync(undoSettles)

				hold.Store(true)
				s.ask("render")
				Eventually(rendering, undoSettles, undoPoll).Should(BeClosed())
				editKey(kubectlEdit, name, "one")
				markNamespace(namespaceSuspendKey, suspends)
				// The copy of the controller has to know the mark.
				time.Sleep(undoNever)
				release.Do(func() { close(goOn) })

				s.expectSuspended()
				expectStays(name)

				markNamespace(namespaceSuspendKey, "")
				expectBack(name)
			})

			It("bring a deleted object back where the namespace says that nothing is deleted", func() {
				name := "ns-prune-deleted-" + kind.short
				markNamespace(namespacePruneKey, "false")
				s := settingsOf(name, undo)

				Expect(k8sClient.Delete(ctx, configMapOf(name))).To(Succeed())

				Eventually(func(g Gomega) string {
					var live corev1.ConfigMap
					g.Expect(k8sClient.Get(ctx, client.ObjectKeyFromObject(configMapOf(name)), &live)).To(Succeed())
					return live.Data["one"]
				}, undoWithin, undoPoll).Should(Equal(asRendered))
				s.expectInSync(undoSettles)
			})

			for value, stays := range map[string]bool{deletes: false, "false": true} {
				It(fmt.Sprintf("in a named field: the app is deleted, and the namespace says %q", value), func() {
					name := "ns-prune-" + value + "-" + kind.short
					markNamespace(namespacePruneKey, value)
					s := kind.start(name, undo, always(shopAt(name, "nginx:1", 3)), deploymentOf(name))
					unmanage(deploymentOf(name), replicasField)
					scaleToFive(name)
					Eventually(func(g Gomega) string { return s.drift(g).Message }, undoSettles, undoPoll).
						Should(ContainSubstring(leavesAlone(name, replicasField)))

					app := s.app(Default)
					Expect(k8sClient.Delete(ctx, app)).To(Succeed())
					Eventually(func() bool {
						return apierrors.IsNotFound(k8sClient.Get(ctx, client.ObjectKeyFromObject(app), app))
					}, undoSettles, undoPoll).Should(BeTrue())

					if stays {
						Consistently(replicasOf(name), undoNever, undoPoll).Should(Equal(int32(5)))
						return
					}
					Eventually(func() bool {
						live := deploymentOf(name)
						err := k8sClient.Get(ctx, client.ObjectKeyFromObject(live), live)
						return apierrors.IsNotFound(err) || (err == nil && live.DeletionTimestamp != nil)
					}, undoSettles, undoPoll).Should(BeTrue())
				})
			}
		})
	}
})

var _ = Describe("A ModulePackage that waits for a healthy one, in a suspended namespace (manager-driven)", func() {
	start := func(name string) (d *dependencies, shop, database *packageSubject) {
		GinkgoHelper()
		d = startDependencies()
		database = d.database(name+"-db", identityB)
		database.becomesHealthy()
		shop = d.shop(name, "", onHealthy(name+"-db")...)
		shop.waitReady()
		shop.rolledOut(name)
		return d, shop, database
	}
	installs := func(shop *packageSubject) {
		GinkgoHelper()
		Eventually(shopLive(shop.nn.Name), undoSettles, undoPoll).Should(Equal(shopVersions[2]))
		shop.waitReady()
	}

	It("keeps the order of two versions that came while the namespace was suspended", func() {
		const name = "ns-wait-order"
		d, shop, database := start(name)
		d.gives(name+"-db:2", func() []*kernel.Compiled {
			return withIdentity(identityB, shopAt(name+"-db", "nginx:2", 3))
		})
		markNamespace(namespaceSuspendKey, suspends)
		shop.expectSuspended()
		database.expectSuspended()

		serve(name+"-db", name+"-db:2")
		serve(name, nextServed)
		Consistently(shopLive(name), undoNever, undoPoll).Should(Equal(shopVersions[1]))
		Expect(imageOf(name + "-db")).To(Equal("nginx:1"))

		markNamespace(namespaceSuspendKey, "")
		Eventually(func() string { return imageOf(name + "-db") }, undoSettles, undoPoll).Should(Equal("nginx:2"))
		Eventually(func(g Gomega) { shop.waitsFor(g, name+"-db") }, undoSettles, undoPoll).Should(Succeed())
		Consistently(shopLive(name), undoNever, undoPoll).Should(Equal(shopVersions[1]))

		database.becomesHealthy()
		installs(shop)
	})

	It("says that it is suspended while it waits, and goes on after it", func() {
		const name = "ns-wait-held"
		_, shop, database := start(name)
		database.crashes()
		serve(name, nextServed)
		Eventually(func(g Gomega) { shop.waitsFor(g, name+"-db") }, undoSettles, undoPoll).Should(Succeed())

		markNamespace(namespaceSuspendKey, suspends)
		shop.expectSuspended()
		Expect(shop.reconciling(Default)).To(BeFalse())
		database.expectSuspended()
		available(name + "-db")
		Consistently(shopLive(name), undoNever, undoPoll).Should(Equal(shopVersions[1]))

		markNamespace(namespaceSuspendKey, "")
		installs(shop)
	})
})
