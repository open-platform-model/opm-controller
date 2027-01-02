package reconcile_test

import (
	"regexp"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	apimeta "k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/rest"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/open-platform-model/library/opm/kernel"

	releasesv1alpha1 "github.com/open-platform-model/opm-controller/api/v1alpha1"
	opmreconcile "github.com/open-platform-model/opm-controller/internal/reconcile"
	"github.com/open-platform-model/opm-controller/internal/status"
)

var _ = Describe("Hand edits of a ModulePackage (manager-driven)", func() {
	const (
		undo   = releasesv1alpha1.DriftCorrectionUndo
		report = releasesv1alpha1.DriftCorrectionReport
		none   = releasesv1alpha1.DriftCorrectionNone
	)

	settingsPackage := func(name string, correction releasesv1alpha1.DriftCorrection) *packageSubject {
		GinkgoHelper()
		return undoPackage(name, correction, always(settings(name, asRendered)), configMapOf(name))
	}
	// runAs is the package change that names a ServiceAccount.
	runAs := func(account string) func(*releasesv1alpha1.ModulePackage) {
		return func(pkg *releasesv1alpha1.ModulePackage) { pkg.Spec.ServiceAccountName = account }
	}
	drifted := func(s *packageSubject) func(Gomega) *metav1.Condition {
		return func(g Gomega) *metav1.Condition {
			return apimeta.FindStatusCondition(s.pkg(g).Status.Conditions, status.DriftedCondition)
		}
	}
	// letGo changes the package and waits until its objects are no longer
	// watched.
	letGo := func(s *packageSubject, change func()) {
		GinkgoHelper()
		watches := func() int { return s.tap.openWatches() }
		Eventually(watches, undoWithin, undoPoll).Should(Equal(1), "the objects are watched before")
		change()
		Eventually(watches, undoSettles, undoPoll).Should(BeZero())
	}

	Describe("with Undo", func() {
		It("puts a scaled Deployment back and takes an added label away, without a download or a render", func() {
			const name = "pkg-undo-scale"
			s := undoPackage(name, undo, always(threePods(name)), deploymentOf(name))
			s.rolledOut(name)
			ready := s.condition(status.ReadyCondition)
			fetches, renders, before := s.fetcher.count(), s.renderer.count(), s.pkg(Default).Status

			scaleToOne(name)
			Eventually(replicasOf(name), undoWithin, undoPoll).Should(Equal(int32(3)))
			labelAs(kubectlLabel, deploymentOf(name), "mine")
			Eventually(func() map[string]string { return deploymentNamed(name).Labels },
				undoWithin, undoPoll).ShouldNot(HaveKey("mine"))

			Eventually(s.undoneNotes, undoWithin, undoPoll).Should(And(
				ContainSubstring("Deployment "+namespace+"/"+name),
				ContainSubstring(".spec.replicas changed by kubectl"),
				ContainSubstring(mineField+" added by "+kubectlLabel)))
			for _, event := range s.undone(Default) {
				Expect(event.Type).To(Equal(corev1.EventTypeNormal))
				Expect(event.Related).To(HaveField("Name", name))
			}
			Expect(s.fetcher.count()).To(Equal(fetches), "an artifact was fetched")
			Expect(s.renderer.count()).To(Equal(renders), "it rendered")
			s.expectInSync(undoWithin)
			Expect(s.condition(status.ReadyCondition)).To(Equal(ready), "Ready was not touched")
			after := s.pkg(Default).Status
			for _, st := range []*releasesv1alpha1.ModulePackageStatus{&before, &after} {
				st.Conditions, st.FailureCounters = nil, nil
			}
			Expect(after).To(Equal(before), "history, inventory, lastAttempted* and lastApplied* are as before")
		})

		It("creates a deleted Service again within seconds", func() {
			const name = "pkg-undo-service"
			service := &corev1.Service{ObjectMeta: named(name)}
			undoPackage(name, undo, always(portedService(name, 80)), service)
			before := serviceNamed(name).UID

			deleteNow(service.DeepCopy())

			Eventually(func(g Gomega) types.UID {
				var live corev1.Service
				g.Expect(k8sClient.Get(ctx, client.ObjectKeyFromObject(service), &live)).To(Succeed())
				return live.UID
			}, undoWithin, undoPoll).ShouldNot(Equal(before))
		})

		It("does not run a finished Job again, and the package stays Healthy", func() {
			const name = "pkg-undo-job"
			s := undoPackage(name, undo, always(migration(name), threePods(name)), jobOf(name), deploymentOf(name))
			completed(name)
			s.rolledOut(name)

			deleteNow(jobOf(name))

			Eventually(func(g Gomega) []string { return inventoryNames(s.pkg(g).Status.Inventory) },
				undoSettles, undoPoll).Should(ConsistOf("Deployment/" + name))
			left := func(g Gomega) {
				g.Expect(jobExists(name)).To(BeFalse())
				g.Expect(s.healthy(g)).To(BeTrue())
			}
			Consistently(left, undoNever, undoPoll).Should(Succeed())

			By("rendering again")
			s.reconcileNow("render")
			Consistently(left, undoNever, undoPoll).Should(Succeed())
		})

		It("does not run a Job again that is deleted as soon as it finished, in an app that does not work", func() {
			const name = "pkg-undo-job-at-once"
			s := undoPackage(name, undo, always(migration(name), threePods(name)), jobOf(name), deploymentOf(name))

			completed(name)
			deleteNow(jobOf(name))

			Consistently(func() bool { return jobExists(name) }, undoNever, undoPoll).Should(BeFalse())
			s.reconcileNow("compare")
			Consistently(func() bool { return jobExists(name) }, undoNever, undoPoll).Should(BeFalse())
		})

		It("leaves a named field alone, takes the label beside it away, and is in sync", func() {
			const name = "pkg-undo-named"
			s := undoPackage(name, undo, always(shopAt(name, "nginx:1", 3, replicasField)), deploymentOf(name))

			scaleToFive(name)
			labelAs(kubectlLabel, deploymentOf(name), "mine")

			Eventually(func() map[string]string { return deploymentNamed(name).Labels },
				undoWithin, undoPoll).ShouldNot(HaveKey("mine"))
			Eventually(func(g Gomega) {
				condition := s.drift(g)
				g.Expect(condition.Status).To(Equal(metav1.ConditionFalse))
				g.Expect(condition.Reason).To(Equal(status.InSyncReason), condition.Message)
				g.Expect(condition.Message).To(ContainSubstring(leavesAlone(name, replicasField)))
			}, undoSettles, undoPoll).Should(Succeed())
			Consistently(replicasOf(name), undoNever, undoPoll).Should(Equal(int32(5)))
		})

		It("finds an edit that was made while the controller was down", func() {
			const name = "pkg-undo-down"
			s := settingsPackage(name, undo)
			s.stop()
			editKey(kubectlEdit, name, "one")

			again := startPackageController(controllerSettings{}, always(settings(name, asRendered)))

			Eventually(keyOf(name, "one"), undoSettles, undoPoll).Should(Equal(asRendered))
			editKey(kubectlEdit, name, "two")
			Eventually(keyOf(name, "two"), undoWithin, undoPoll).Should(Equal(asRendered))
			Expect(again.renderer.count()).To(Equal(1))
		})
	})

	Describe("in a fight", func() {
		It("waits longer each time and gives in after the tries of the controller", func() {
			const name, pause = "pkg-fight", 15 * time.Second
			flags := controllerSettings{own: time.Hour, limits: opmreconcile.UndoLimits{MaxTries: 3, MaxPause: pause}}
			s := undoPackageWith(flags, name, undo, nil, always(threePods(name)), deploymentOf(name))
			s.rolledOut(name)
			ready := s.condition(status.ReadyCondition)

			program := rivalOfReplicas(name)

			Eventually(program.count, fightGrows, undoPoll).Should(BeNumerically(">=", 3))
			gaps := gapsOf(program.undos()[:3])
			Expect(gaps[0]).To(BeNumerically(">", firstPause-2*time.Second), "%v", gaps)
			Expect(gaps[1]).To(BeNumerically(">", pause-2*time.Second), "%v", gaps)
			Expect(s.expectGivenUp()).To(And(ContainSubstring("Deployment "+namespace+"/"+name),
				ContainSubstring(".spec.replicas changed by "+scaler), ContainSubstring("put back 3 times")))
			Expect(program.count()).To(Equal(3))
			Eventually(s.givenUp, undoWithin, undoPoll).Should(HaveExactElements(And(
				HaveField("Type", corev1.EventTypeWarning), HaveField("Note", ContainSubstring("3 tries")))))
			Expect(s.condition(status.ReadyCondition)).To(Equal(ready), "Ready was not touched")
		})

		It("begins anew when a reconcile is requested", func() {
			const name = "pkg-fight-request"
			flags := controllerSettings{own: time.Hour, limits: opmreconcile.UndoLimits{MaxTries: 1}}
			s := undoPackageWith(flags, name, undo, nil, always(settings(name, asRendered)), configMapOf(name))
			editKey(kubectlEdit, name, "one")
			expectBack(name)
			editKey(kubectlEdit, name, "one")
			s.expectGivenUp()

			s.reconcileNow("look again")

			expectBack(name)
			s.expectInSync(undoSettles)
		})
	})

	It("with Report names what differs and writes nothing", func() {
		const name = "pkg-report"
		s := undoPackage(name, report, always(threePods(name)), deploymentOf(name))
		s.rolledOut(name)
		s.expectInSync(undoSettles)
		ready := s.condition(status.ReadyCondition)
		writes := s.storedWrites("deployments", name)

		scaleToOne(name)

		s.expectReported(undoWithin, And(ContainSubstring("Deployment "+namespace+"/"+name),
			ContainSubstring(".spec.replicas changed by kubectl")))
		Consistently(func(g Gomega) {
			g.Expect(replicasOf(name)(g)).To(Equal(int32(1)))
			g.Expect(s.storedWrites("deployments", name)).To(Equal(writes))
			g.Expect(s.undone(g)).To(BeEmpty())
		}, undoNever, undoPoll).Should(Succeed())
		Expect(s.condition(status.ReadyCondition)).To(Equal(ready), "Ready was not touched")
	})

	It("with Report names a deleted object, and creates it again with the next render", func() {
		const name = "pkg-report-deleted"
		service := &corev1.Service{ObjectMeta: named(name)}
		s := undoPackage(name, report, always(portedService(name, 80)), service)
		s.expectInSync(undoSettles)
		gone := func() bool {
			return apierrors.IsNotFound(k8sClient.Get(ctx, client.ObjectKeyFromObject(service), &corev1.Service{}))
		}

		deleteNow(service.DeepCopy())

		s.expectReported(undoWithin, MatchRegexp("Service "+namespace+"/"+name+`.*deleted`))
		Consistently(gone, undoNever, undoPoll).Should(BeTrue(), "it was created again without a render")

		s.reconcileNow("render")
		Eventually(gone, undoWithin, undoPoll).Should(BeFalse())
		s.expectInSync(undoWithin)
	})

	Describe("without the setting", func() {
		DescribeTable("compares nothing and watches nothing",
			func(name string, off releasesv1alpha1.DriftCorrection) {
				s := settingsPackage(name, off)
				dryRuns := func() int { return len(s.tap.matching(func(r wireRequest) bool { return r.dryRun })) }
				renders, before := s.renderer.count(), dryRuns()
				editKey(kubectlEdit, name, "one")

				s.reconcileNow("render")

				Expect(s.renderer.count()).To(BeNumerically(">", renders))
				expectStays(name)
				Expect(drifted(s)(Default)).To(BeNil())
				Expect(dryRuns()).To(Equal(before), "a dry run was sent")
				Expect(s.tap.watches("configmaps")).To(BeEmpty())
			},
			Entry("with no field", "pkg-off", releasesv1alpha1.DriftCorrection("")),
			Entry("with None", "pkg-off-none", none),
		)

		It("creates a deleted object again when it is reconciled", func() {
			const name = "pkg-off-deleted"
			s := settingsPackage(name, "")
			deleteNow(configMapOf(name))

			s.reconcileNow("render")

			Eventually(keyOf(name, "one"), undoWithin, undoPoll).Should(Equal(asRendered))
		})

		It("loses Drifted when the setting becomes None, and keeps a later edit", func() {
			const name = "pkg-taken-off"
			s := settingsPackage(name, undo)
			s.expectInSync(undoWithin)

			letGo(s, func() {
				s.change(func(pkg *releasesv1alpha1.ModulePackage) { pkg.Spec.Rollout.DriftCorrection = none })
			})

			Eventually(drifted(s), undoSettles, undoPoll).Should(BeNil())
			editKey(kubectlEdit, name, "one")
			s.reconcileNow("render")
			expectStays(name)
			Expect(drifted(s)(Default)).To(BeNil())
		})
	})

	Describe("a ServiceAccount", func() {
		const looks = 10 * time.Second
		mayNotWatch := []string{"get", "create", "update", "patch", "delete"}

		It("that may not watch is named, and the edit goes back at the next interval", func() {
			const name = "pkg-no-watch"
			t := newTenant(name, mayNotWatch)
			t.served()
			s := undoPackageWith(controllerSettings{own: looks}, name, undo, runAs(t.name),
				always(threePods(name), settings(name, asRendered)), deploymentOf(name), configMapOf(name))
			s.expectWatchForbidden(t.name, "10s")
			Expect(s.condition(status.ReadyCondition).Status).To(Equal(metav1.ConditionTrue))

			scaleToOne(name)
			Eventually(replicasOf(name), looks+looks/10+undoWithin, undoPoll).Should(Equal(int32(3)))

			By("an object of a kind that it may watch")
			editKey(kubectlEdit, name, "one")
			expectBack(name)
		})

		It("that may not watch is told the 5 minutes of a package without an interval", func() {
			const name = "pkg-no-watch-default"
			t := newTenant(name, mayNotWatch)
			t.served()
			s := undoPackageWith(controllerSettings{}, name, undo, runAs(t.name),
				always(threePods(name)), deploymentOf(name))

			s.expectWatchForbidden(t.name, "5m")
		})

		It("that may not write makes Drifted Unknown, and the package stays Ready", func() {
			const name = "pkg-no-write"
			t := newTenant(name, allVerbs)
			t.served()
			s := undoPackageWith(controllerSettings{own: time.Hour}, name, undo, runAs(t.name),
				always(threePods(name)), deploymentOf(name))
			renders := s.renderer.count()
			t.role.Rules[1].Verbs = []string{"get", "list", "watch", "create", "delete"}
			Expect(k8sClient.Update(ctx, t.role)).To(Succeed())
			t.expectForbidden("patch the Deployment", func(c client.Client) error {
				return c.Patch(ctx, deploymentOf(name), client.RawPatch(types.MergePatchType, []byte(`{}`)), client.DryRunAll)
			})

			s.reconcileNow("render")

			Expect(s.renderer.count()).To(BeNumerically(">", renders))
			Eventually(func(g Gomega) {
				condition := s.drift(g)
				g.Expect(condition.Status).To(Equal(metav1.ConditionUnknown), condition.Message)
				g.Expect(condition.Reason).To(Equal(status.DriftCheckForbiddenReason))
				g.Expect(s.condition(status.ReadyCondition).Status).To(Equal(metav1.ConditionTrue))
			}, undoSettles, undoPoll).Should(Succeed())
		})
	})

	It("holds an edit against the artifact that the source serves, never an earlier one", func() {
		const name, anew = "pkg-artifact", "rendered anew"
		s := undoPackage(name, undo, func(version string) ([]*kernel.Compiled, error) {
			if version == nextServed {
				return []*kernel.Compiled{settings(name, anew)}, nil
			}
			return []*kernel.Compiled{settings(name, asRendered)}, nil
		}, configMapOf(name))
		one := keyOf(name, "one")
		s.expectInSync(undoWithin)

		By("editing while the new artifact cannot be downloaded")
		s.fetcher.refuse(nextServed)
		serve(name, nextServed)
		Eventually(s.fetcher.failures, undoSettles, undoPoll).Should(BeNumerically(">", 0))
		editKey(kubectlEdit, name, "one")
		expectStays(name)

		By("downloading it")
		s.fetcher.refuse("")
		Eventually(one, time.Minute, undoPoll).Should(Or(Equal(anew), Equal(asRendered)))
		Expect(one(Default)).To(Equal(anew), "a value of the earlier artifact was written")
		s.waitReady()
		s.expectInSync(undoWithin)

		By("editing after it")
		editKey(kubectlEdit, name, "one")
		Eventually(one, undoWithin, undoPoll).Should(Equal(anew))
	})

	Describe("that does nothing", func() {
		It("keeps an edit while it is suspended, and loses it after", func() {
			const name = "pkg-suspended"
			s := settingsPackage(name, undo)
			letGo(s, func() {
				s.change(func(pkg *releasesv1alpha1.ModulePackage) { pkg.Spec.Suspend = true })
			})

			editKey(kubectlEdit, name, "one")
			expectStays(name)
			Expect(drifted(s)(Default)).To(Or(BeNil(), HaveField("Reason", Not(Equal(status.InSyncReason)))))

			s.change(func(pkg *releasesv1alpha1.ModulePackage) { pkg.Spec.Suspend = false })
			expectBack(name)
		})

		It("keeps an edit while its source is not Ready, and loses it when the source is Ready", func() {
			const name = "pkg-source-not-ready"
			s := settingsPackage(name, undo)
			s.expectInSync(undoSettles)
			unserve(name)
			Eventually(func(g Gomega) bool {
				return apimeta.IsStatusConditionTrue(s.pkg(g).Status.Conditions, status.ReadyCondition)
			}, undoSettles, undoPoll).Should(BeFalse())

			editKey(kubectlEdit, name, "one")
			expectStays(name)
			Expect(s.drift(Default).Status).To(Equal(metav1.ConditionUnknown), "nobody compares")

			serve(name, firstServed)
			expectBack(name)
		})

		It("keeps an edit while it waits for another package, and loses it when that one is Ready", func() {
			const name, other = "pkg-waits", "pkg-waits-for"
			settle := controllerSettings{own: time.Hour}
			createUndoPackage(settle, other, "", nil, configMapOf(other))
			serve(other, other)
			s := undoPackageWith(settle, name, undo, func(pkg *releasesv1alpha1.ModulePackage) {
				pkg.Spec.DependsOn = []releasesv1alpha1.DependencyReference{{Name: other}}
			}, func(version string) ([]*kernel.Compiled, error) {
				if version == other {
					return []*kernel.Compiled{settingsOf(identityB, other)}, nil
				}
				return []*kernel.Compiled{settings(name, asRendered)}, nil
			}, configMapOf(name))
			s.expectInSync(undoSettles)
			otherReady := func(g Gomega) bool {
				var pkg releasesv1alpha1.ModulePackage
				g.Expect(k8sClient.Get(ctx, types.NamespacedName{Name: other, Namespace: namespace}, &pkg)).To(Succeed())
				return apimeta.IsStatusConditionTrue(pkg.Status.Conditions, status.ReadyCondition)
			}
			otherName := types.NamespacedName{Name: other, Namespace: namespace}
			changePackage(otherName, func(pkg *releasesv1alpha1.ModulePackage) { pkg.Spec.Suspend = true })
			Eventually(otherReady, undoSettles, undoPoll).Should(BeFalse())

			editKey(kubectlEdit, name, "one")
			Eventually(func(g Gomega) string {
				return apimeta.FindStatusCondition(s.pkg(g).Status.Conditions, status.ReadyCondition).Reason
			}, undoSettles, undoPoll).Should(Equal(status.DependenciesNotReadyReason))
			expectStays(name)
			s.expectNotLookedFor(status.DependenciesNotReadyReason)

			By("the other package becoming Ready")
			changePackage(otherName, func(pkg *releasesv1alpha1.ModulePackage) { pkg.Spec.Suspend = false })
			Eventually(otherReady, undoSettles, undoPoll).Should(BeTrue())
			expectBack(name)
			s.waitReady()
		})

		It("keeps an edit of an object that outlives the package", func() {
			const name = "pkg-deleted"
			s := settingsPackage(name, undo)
			letGo(s, func() {
				Expect(k8sClient.Delete(ctx, s.pkg(Default))).To(Succeed())
				Eventually(func() bool {
					return apierrors.IsNotFound(k8sClient.Get(ctx, s.nn, &releasesv1alpha1.ModulePackage{}))
				}, undoSettles, undoPoll).Should(BeTrue())
			})

			editKey(kubectlEdit, name, "one")
			expectStays(name)
		})
	})

	It("does not meet an instance of the same name", func() {
		const name, ofInstance, ofPackage = "pkg-twin", "pkg-twin-instance", "pkg-twin-package"
		createUndoPlatform()
		flags := controllerSettings{own: time.Hour}
		mi := &releasesv1alpha1.ModuleInstance{
			ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: namespace, Finalizers: []string{opmreconcile.FinalizerName}},
			Spec: releasesv1alpha1.ModuleInstanceSpec{
				Module:  releasesv1alpha1.ModuleReference{Path: "opmodel.dev/test/module", Version: "v0.1.0"},
				Rollout: &releasesv1alpha1.RolloutSpec{DriftCorrection: undo},
			},
		}
		Expect(k8sClient.Create(ctx, mi)).To(Succeed())
		nn := client.ObjectKeyFromObject(mi)
		DeferCleanup(func() {
			removeInstance(nn)
			removeConfigMaps(ofInstance)
		})
		createUndoPackage(flags, name, undo, nil, configMapOf(ofPackage))

		tap := &wireTap{}
		instances := &controllerProcess{tap: tap,
			renderer: &versionRenderer{of: always(settingsOf(identityA, ofInstance))}}
		packages := &controllerProcess{tap: tap, fetcher: &versionFetcher{},
			renderer: &versionRenderer{of: always(settingsOf(identityB, ofPackage))}}
		runManager(tap, func(mgr ctrl.Manager, restConfig *rest.Config) error {
			if err := instances.instances(mgr, restConfig, controllerSettings{}); err != nil {
				return err
			}
			return packages.packages(mgr, restConfig, flags)
		})
		instance := &undoSubject{controllerProcess: instances, nn: nn, kind: instanceKind}
		pkg := &packageSubject{&undoSubject{controllerProcess: packages, nn: nn, kind: packageKind}}
		instance.waitReady()
		pkg.waitReady()

		editKey(kubectlEdit, ofInstance, "one")
		editKey(kubectlEdit, ofPackage, "one")

		expectBack(ofInstance)
		expectBack(ofPackage)
		only := func(mine, other string) func(Gomega, *undoSubject) {
			return func(g Gomega, s *undoSubject) {
				notes := s.undoneNotes(g)
				g.Expect(notes).To(MatchRegexp(regexp.QuoteMeta("ConfigMap "+namespace+"/"+mine) + `\b`))
				g.Expect(notes).NotTo(ContainSubstring(other))
			}
		}
		Eventually(only(ofInstance, ofPackage), undoWithin, undoPoll).WithArguments(instance).Should(Succeed())
		Eventually(only(ofPackage, ofInstance), undoWithin, undoPoll).WithArguments(pkg.undoSubject).Should(Succeed())

		By("the package going away")
		changePackage(nn, func(p *releasesv1alpha1.ModulePackage) { p.Spec.Suspend = true })
		Eventually(func() int { return tap.openWatches() }, undoSettles, undoPoll).Should(Equal(1))
		editKey(kubectlEdit, ofInstance, "one")
		Eventually(keyOf(ofInstance, "one"), firstPause+undoWithin, undoPoll).Should(Equal(asRendered))
	})
})
