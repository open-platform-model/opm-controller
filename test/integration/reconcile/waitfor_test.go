package reconcile_test

import (
	"bytes"
	"sync"
	"sync/atomic"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	apimeta "k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/open-platform-model/library/opm/kernel"

	releasesv1alpha1 "github.com/open-platform-model/opm-controller/api/v1alpha1"
	"github.com/open-platform-model/opm-controller/internal/status"
)

// withIdentity returns objects of identity A as those of another app.
func withIdentity(identity string, objects ...*kernel.Compiled) []*kernel.Compiled {
	out := make([]*kernel.Compiled, 0, len(objects))
	for _, obj := range objects {
		out = append(out, &kernel.Compiled{
			JSON:     bytes.ReplaceAll(obj.JSON, []byte(identityA), []byte(identity)),
			Instance: obj.Instance, Component: obj.Component, Transformer: obj.Transformer,
		})
	}
	return out
}

// dependencies are the packages that a shop waits for, and the controller that
// looks after all of them. The artifact that a package serves has its name.
type dependencies struct {
	*controllerProcess

	mu      sync.Mutex
	renders map[string]func() []*kernel.Compiled // by version
	counts  map[string]int
}

// startDependencies starts the controller. Nothing but a change wakes a
// package that is healthy: each has an interval of an hour.
func startDependencies() *dependencies {
	GinkgoHelper()
	createUndoPlatform()
	d := &dependencies{renders: map[string]func() []*kernel.Compiled{}, counts: map[string]int{}}
	d.controllerProcess = d.controller()
	return d
}

func (d *dependencies) controller() *controllerProcess {
	GinkgoHelper()
	return startPackageController(controllerSettings{workers: 4}, func(version string) ([]*kernel.Compiled, error) {
		d.mu.Lock()
		d.counts[version]++
		of := d.renders[version]
		d.mu.Unlock()
		if of == nil {
			return nil, nil
		}
		return of(), nil
	})
}

// gives sets what the version renders.
func (d *dependencies) gives(version string, of func() []*kernel.Compiled) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.renders[version] = of
}

func (d *dependencies) rendersOf(version string) int {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.counts[version]
}

func (d *dependencies) subject(name string) *packageSubject {
	return &packageSubject{&undoSubject{
		controllerProcess: d.controllerProcess, kind: packageKind,
		nn: client.ObjectKey{Name: name, Namespace: namespace},
	}}
}

// database installs a package with one Deployment, which has not rolled out.
func (d *dependencies) database(name, identity string) *packageSubject {
	GinkgoHelper()
	d.gives(name, func() []*kernel.Compiled { return withIdentity(identity, threePods(name)) })
	createUndoPackage(controllerSettings{own: time.Hour}, name, "", func(*releasesv1alpha1.ModulePackage) {
		serve(name, name)
	}, deploymentOf(name))
	DeferCleanup(d.stop)
	s := d.subject(name)
	s.waitReady()
	Eventually(s.healthy, undoSettles, undoPoll).Should(BeFalse())
	return s
}

// shop creates the package that waits, and does not wait for it.
func (d *dependencies) shop(
	name string, correction releasesv1alpha1.DriftCorrection, on ...releasesv1alpha1.DependencyReference,
) *packageSubject {
	GinkgoHelper()
	d.gives(firstServed, shopVersion(name, 1))
	d.gives(nextServed, shopVersion(name, 2))
	createUndoPackage(controllerSettings{own: time.Hour}, name, correction, func(pkg *releasesv1alpha1.ModulePackage) {
		pkg.Spec.DependsOn = on
	}, deploymentOf(name), configMapOf(name), &corev1.Service{ObjectMeta: named(name)})
	DeferCleanup(d.stop)
	return d.subject(name)
}

func onHealthy(names ...string) []releasesv1alpha1.DependencyReference {
	out := make([]releasesv1alpha1.DependencyReference, 0, len(names))
	for _, name := range names {
		out = append(out, releasesv1alpha1.DependencyReference{Name: name, WaitFor: releasesv1alpha1.DependencyHealthy})
	}
	return out
}

// shopValues are the values of the shop that differ between its versions.
type shopValues struct {
	image    string
	replicas int32
	setting  string
	port     int32
}

var shopVersions = map[int]shopValues{
	1: {"nginx:1", 3, asRendered, 80},
	2: {"nginx:2", 4, "of the new version", 81},
}

func shopVersion(name string, version int) func() []*kernel.Compiled {
	v := shopVersions[version]
	return func() []*kernel.Compiled {
		return []*kernel.Compiled{
			shopAt(name, v.image, int(v.replicas)), settings(name, v.setting), portedService(name, int(v.port)),
		}
	}
}

// shopLive reads those values in the cluster.
func shopLive(name string) func(Gomega) shopValues {
	return func(g Gomega) shopValues {
		key := client.ObjectKey{Name: name, Namespace: namespace}
		var deployment appsv1.Deployment
		g.Expect(k8sClient.Get(ctx, key, &deployment)).To(Succeed())
		var service corev1.Service
		g.Expect(k8sClient.Get(ctx, key, &service)).To(Succeed())
		return shopValues{deployment.Spec.Template.Spec.Containers[0].Image, *deployment.Spec.Replicas,
			keyOf(name, "one")(g), service.Spec.Ports[0].Port}
	}
}

func expectNoShop(g Gomega, name string) {
	GinkgoHelper()
	for _, obj := range []client.Object{deploymentOf(name), configMapOf(name), &corev1.Service{ObjectMeta: named(name)}} {
		err := k8sClient.Get(ctx, client.ObjectKeyFromObject(obj), obj)
		g.Expect(apierrors.IsNotFound(err)).To(BeTrue(), "%T exists, or: %v", obj, err)
	}
}

// waitsFor asserts that the package says that it waits for the other one.
func (s *packageSubject) waitsFor(g Gomega, other string) {
	GinkgoHelper()
	condition := apimeta.FindStatusCondition(s.pkg(g).Status.Conditions, status.ReconcilingCondition)
	g.Expect(condition).NotTo(BeNil(), "there is no condition Reconciling")
	g.Expect(condition.Status).To(Equal(metav1.ConditionTrue))
	g.Expect(condition.Reason).To(Equal(status.DependencyNotHealthyReason), condition.Message)
	g.Expect(condition.Message).To(ContainSubstring(other))
}

func (s *packageSubject) reconciling(g Gomega) bool {
	GinkgoHelper()
	return apimeta.IsStatusConditionTrue(s.pkg(g).Status.Conditions, status.ReconcilingCondition)
}

func (s *packageSubject) ready(g Gomega) *metav1.Condition {
	GinkgoHelper()
	return apimeta.FindStatusCondition(s.pkg(g).Status.Conditions, status.ReadyCondition)
}

// becomesHealthy ends the rollout of a database, and waits until its package
// says so.
func (s *packageSubject) becomesHealthy() {
	GinkgoHelper()
	s.rolledOut(s.nn.Name)
}

// crashes takes the pods of a database down, and lets the controller see it.
func (s *packageSubject) crashes() {
	GinkgoHelper()
	crashed(s.nn.Name)
	s.reconcileNow("crashed")
	Eventually(s.healthy, undoSettles, undoPoll).Should(BeFalse())
	Expect(s.ready(Default).Status).To(Equal(metav1.ConditionTrue), "the database stays Ready")
}

var _ = Describe("A ModulePackage that waits for a healthy one (manager-driven)", func() {
	const (
		undo   = releasesv1alpha1.DriftCorrectionUndo
		report = releasesv1alpha1.DriftCorrectionReport
		off    = releasesv1alpha1.DriftCorrection("")
	)

	// notInstalled asserts that a shop that was never applied waits.
	notInstalled := func(d *dependencies, shop *packageSubject, other string) {
		GinkgoHelper()
		waits := func(g Gomega) {
			shop.waitsFor(g, other)
			ready := shop.ready(g)
			g.Expect(ready).NotTo(BeNil())
			g.Expect(ready.Status).To(Equal(metav1.ConditionUnknown))
			g.Expect(ready.Reason).To(Equal(status.DependencyNotHealthyReason))
			g.Expect(ready.Message).To(ContainSubstring(other))
			expectNoShop(g, shop.nn.Name)
		}
		Eventually(waits, undoSettles, undoPoll).Should(Succeed())
		Consistently(waits, undoNever, undoPoll).Should(Succeed())
		Expect(d.rendersOf(firstServed)).To(BeZero(), "it rendered")
	}
	// installs asserts that the version of the shop is applied now.
	installs := func(shop *packageSubject, version int) {
		GinkgoHelper()
		Eventually(shopLive(shop.nn.Name), undoWithin, undoPoll).Should(Equal(shopVersions[version]))
		shop.waitReady()
		Eventually(shop.reconciling, undoWithin, undoPoll).Should(BeFalse())
	}
	// installed is a shop beside a database, both healthy.
	installed := func(
		name string, correction releasesv1alpha1.DriftCorrection,
	) (d *dependencies, shop, database *packageSubject) {
		GinkgoHelper()
		d = startDependencies()
		database = d.database(name+"-db", identityB)
		database.becomesHealthy()
		shop = d.shop(name, correction, onHealthy(name+"-db")...)
		shop.waitReady()
		shop.rolledOut(name)
		return d, shop, database
	}
	// holds asserts that the shop keeps its version and says that it waits.
	holds := func(shop *packageSubject, other string, ready *metav1.Condition) {
		GinkgoHelper()
		held := func(g Gomega) {
			shop.waitsFor(g, other)
			g.Expect(shop.ready(g)).To(Equal(ready), "Ready was touched")
			g.Expect(shopLive(shop.nn.Name)(g)).To(Equal(shopVersions[1]))
		}
		Eventually(held, undoSettles, undoPoll).Should(Succeed())
		Consistently(held, undoNever, undoPoll).Should(Succeed())
	}

	It("refuses another value of waitFor", func() {
		pkg := &releasesv1alpha1.ModulePackage{ObjectMeta: named("waitfor-value"), Spec: releasesv1alpha1.ModulePackageSpec{
			SourceRef: releasesv1alpha1.SourceReference{Kind: "OCIRepository", Name: "none"}, Path: packagePath,
			DependsOn: []releasesv1alpha1.DependencyReference{{Name: "database", WaitFor: "Running"}},
		}}

		err := k8sClient.Create(ctx, pkg, client.DryRunAll)

		Expect(apierrors.IsInvalid(err)).To(BeTrue(), "%v", err)
		Expect(err).To(MatchError(ContainSubstring("waitFor")))
		for _, value := range []releasesv1alpha1.DependencyCondition{
			"", releasesv1alpha1.DependencyReady, releasesv1alpha1.DependencyHealthy,
		} {
			pkg.Spec.DependsOn[0].WaitFor = value
			Expect(k8sClient.Create(ctx, pkg.DeepCopy(), client.DryRunAll)).To(Succeed(), "waitFor %q", value)
		}
	})

	Describe("before the first install", func() {
		It("does nothing and names the database, and is installed when that one is healthy", func() {
			const name = "waitfor-first"
			d := startDependencies()
			database := d.database(name+"-db", identityB)
			shop := d.shop(name, off, onHealthy(name+"-db")...)
			notInstalled(d, shop, name+"-db")

			database.becomesHealthy()

			installs(shop, 1)
		})

		It("waits for a database that does not exist yet", func() {
			const name = "waitfor-missing"
			d := startDependencies()
			shop := d.shop(name, off, onHealthy(name+"-db")...)
			notInstalled(d, shop, name+"-db")

			d.database(name+"-db", identityB).becomesHealthy()

			installs(shop, 1)
		})

		It("waits for a database that is healthy and not Ready", func() {
			const name = "waitfor-not-ready"
			d := startDependencies()
			database := d.database(name+"-db", identityB)
			database.becomesHealthy()
			unserve(name + "-db")
			Eventually(func(g Gomega) metav1.ConditionStatus { return database.ready(g).Status },
				undoSettles, undoPoll).Should(Equal(metav1.ConditionFalse))
			Expect(database.healthy(Default)).To(BeTrue())

			shop := d.shop(name, off, onHealthy(name+"-db")...)
			notInstalled(d, shop, name+"-db")

			serve(name+"-db", name+"-db")
			installs(shop, 1)
		})

		It("waits for a database whose present generation the controller has not seen through", func() {
			const name = "waitfor-generation"
			d := startDependencies()
			database := d.database(name+"-db", identityB)
			database.becomesHealthy()
			rendering, goOn := make(chan struct{}), make(chan struct{})
			var once, release sync.Once
			DeferCleanup(func() { release.Do(func() { close(goOn) }) })
			d.gives(name+"-db", func() []*kernel.Compiled {
				once.Do(func() { close(rendering) })
				<-goOn
				return withIdentity(identityB, threePods(name+"-db"))
			})
			database.change(func(pkg *releasesv1alpha1.ModulePackage) { pkg.Spec.Prune = new(true) })
			Eventually(rendering, undoSettles, undoPoll).Should(BeClosed())
			Expect(database.ready(Default).Status).To(Equal(metav1.ConditionTrue))
			Expect(database.healthy(Default)).To(BeTrue())

			shop := d.shop(name, off, onHealthy(name+"-db")...)
			notInstalled(d, shop, name+"-db")

			release.Do(func() { close(goOn) })
			Eventually(shopLive(name), undoSettles, undoPoll).Should(Equal(shopVersions[1]))
			installs(shop, 1)
		})
	})

	DescribeTable("is installed beside a database that is Ready and not healthy",
		func(name string, waitFor releasesv1alpha1.DependencyCondition) {
			d := startDependencies()
			database := d.database(name+"-db", identityB)
			shop := d.shop(name, off, releasesv1alpha1.DependencyReference{Name: name + "-db", WaitFor: waitFor})

			installs(shop, 1)

			Expect(database.healthy(Default)).To(BeFalse())
		},
		Entry("without waitFor", "waitfor-none", releasesv1alpha1.DependencyCondition("")),
		Entry("with Ready", "waitfor-ready", releasesv1alpha1.DependencyReady),
	)

	It("waits for two packages in different ways", func() {
		const name = "waitfor-both"
		d := startDependencies()
		cache := d.database(name+"-cache", identityC)
		database := d.database(name+"-db", identityB)
		shop := d.shop(name, off, append(onHealthy(name+"-db"),
			releasesv1alpha1.DependencyReference{Name: name + "-cache"})...)
		notInstalled(d, shop, name+"-db")
		Expect(shop.ready(Default).Message).NotTo(ContainSubstring(name + "-cache"))

		database.becomesHealthy()

		installs(shop, 1)
		Expect(cache.healthy(Default)).To(BeFalse())
	})

	DescribeTable("stays Ready, and goes on, when nothing of it changed and the database",
		func(name string, goesDown func(database *packageSubject)) {
			_, shop, database := installed(name, undo)
			ready := shop.ready(Default)

			goesDown(database)

			settled := func(g Gomega) {
				g.Expect(shop.reconciling(g)).To(BeFalse())
				g.Expect(shop.ready(g)).To(Equal(ready), "Ready was touched")
			}
			Consistently(settled, undoNever, undoPoll).Should(Succeed())
			editKey(kubectlEdit, name, "one")
			expectBack(name)
			shop.reconcileNow("render")
			Consistently(settled, undoNever, undoPoll).Should(Succeed())
		},
		Entry("crashes", "waitfor-crash", (*packageSubject).crashes),
		Entry("is suspended", "waitfor-suspended", func(database *packageSubject) {
			database.change(func(pkg *releasesv1alpha1.ModulePackage) { pkg.Spec.Suspend = true })
			Eventually(func(g Gomega) metav1.ConditionStatus { return database.ready(g).Status },
				undoSettles, undoPoll).ShouldNot(Equal(metav1.ConditionTrue))
		}),
	)

	It("goes on after a restart of the controller while the database is down", func() {
		const name = "waitfor-restart"
		d, shop, database := installed(name, undo)
		database.crashes()
		d.stop()
		editKey(kubectlEdit, name, "one")

		again := d.controller()
		DeferCleanup(again.stop)

		Eventually(keyOf(name, "one"), undoSettles, undoPoll).Should(Equal(asRendered))
		Consistently(shop.reconciling, undoNever, undoPoll).Should(BeFalse())
		Expect(shop.ready(Default).Status).To(Equal(metav1.ConditionTrue))
	})

	DescribeTable("holds a new version while the database is down, and applies it after",
		func(name string, correction releasesv1alpha1.DriftCorrection) {
			d, shop, database := installed(name, correction)
			database.crashes()
			ready, before := shop.ready(Default), shop.pkg(Default).Status

			serve(name, nextServed)

			holds(shop, name+"-db", ready)
			Expect(d.fetcher.of(nextServed)).To(BeZero(), "the new artifact was downloaded")
			after := shop.pkg(Default).Status
			Expect(after.LastAppliedSourceDigest).To(Equal(before.LastAppliedSourceDigest))
			Expect(after.LastAppliedRenderDigest).To(Equal(before.LastAppliedRenderDigest))
			Expect(after.LastAppliedAt).To(Equal(before.LastAppliedAt))
			Expect(after.Inventory).To(Equal(before.Inventory))

			database.becomesHealthy()

			installs(shop, 2)
		},
		Entry("with no setting for edits", "waitfor-held", off),
		Entry("with Undo", "waitfor-held-undo", undo),
		Entry("with Report", "waitfor-held-report", report),
	)

	It("holds a new version until the other package applied the artifact that its source serves now", func() {
		const name = "waitfor-one-commit"
		d, shop, database := installed(name, off)
		ready := shop.ready(Default)
		release := make(chan struct{})
		d.gives(name+"-db:2", func() []*kernel.Compiled {
			<-release
			return withIdentity(identityB, shopAt(name+"-db", "nginx:2", 3))
		})

		serve(name+"-db", name+"-db:2")
		serve(name, nextServed)

		holds(shop, name+"-db (its new version is not applied yet)", ready)
		Expect(database.healthy(Default)).To(BeTrue(), "the version before still works")

		By("waiting for the new version to work")
		close(release)
		Eventually(database.healthy, undoSettles, undoPoll).Should(BeFalse())
		holds(shop, name+"-db", ready)
		database.becomesHealthy()
		installs(shop, 2)
	})

	It("goes on at once when the new artifact of the other package changes no object", func() {
		const name = "waitfor-same-objects"
		d, shop, _ := installed(name, off)
		release := make(chan struct{})
		d.gives(name+"-db:2", func() []*kernel.Compiled {
			<-release
			return withIdentity(identityB, threePods(name+"-db"))
		})
		serve(name+"-db", name+"-db:2")
		serve(name, nextServed)
		Eventually(func(g Gomega) { shop.waitsFor(g, name+"-db") }, undoSettles, undoPoll).Should(Succeed())

		close(release)

		installs(shop, 2)
	})

	It("does not count as healthy for a third package while its own new version waits", func() {
		const name, last = "waitfor-middle", "waitfor-last"
		const identity = "00000000-0000-0000-0000-000000000009"
		d, middle, database := installed(name, off)
		for i, version := range []string{"last:1", "last:2"} {
			d.gives(version, func() []*kernel.Compiled { return withIdentity(identity, shopVersion(last, i+1)()...) })
		}
		createUndoPackage(controllerSettings{own: time.Hour}, last, off, func(pkg *releasesv1alpha1.ModulePackage) {
			pkg.Spec.DependsOn = onHealthy(name)
			serve(last, "last:1")
		}, deploymentOf(last), configMapOf(last), &corev1.Service{ObjectMeta: named(last)})
		DeferCleanup(d.stop)
		end := d.subject(last)
		end.waitReady()
		database.crashes()

		serve(name, nextServed)
		Eventually(func(g Gomega) { middle.waitsFor(g, name+"-db") }, undoSettles, undoPoll).Should(Succeed())
		serve(last, "last:2")

		Eventually(func(g Gomega) { end.waitsFor(g, name) }, undoSettles, undoPoll).Should(Succeed())
		Consistently(shopLive(last), undoNever, undoPoll).Should(Equal(shopVersions[1]))

		database.becomesHealthy()
		installs(middle, 2)
		middle.rolledOut(name)
		installs(end, 2)
	})

	It("keeps the generation of Healthy while a version waits that a changed spec asks for", func() {
		const name = "waitfor-generation"
		d, shop, database := installed(name, off)
		database.crashes()
		judged := func(g Gomega) *metav1.Condition {
			return apimeta.FindStatusCondition(shop.pkg(g).Status.Conditions, status.HealthyCondition)
		}
		applied := judged(Default).ObservedGeneration

		d.gives(firstServed, shopVersion(name, 2))
		shop.change(func(pkg *releasesv1alpha1.ModulePackage) { pkg.Spec.Prune = new(true) })

		Eventually(func(g Gomega) { shop.waitsFor(g, name+"-db") }, undoSettles, undoPoll).Should(Succeed())
		Consistently(func(g Gomega) int64 { return judged(g).ObservedGeneration }, undoNever, undoPoll).Should(Equal(applied))
		Expect(shop.pkg(Default).Generation).To(BeNumerically(">", applied))

		database.becomesHealthy()
		installs(shop, 2)
		Eventually(func(g Gomega) int64 { return judged(g).ObservedGeneration }, undoSettles, undoPoll).
			Should(Equal(shop.pkg(Default).Generation))
	})

	It("finishes a version whose apply failed halfway before the database went down", func() {
		const name = "waitfor-halfway"
		_, shop, database := installed(name, off)
		ofService := writesTo("services", name)
		halfway := func(r wireRequest) bool { return ofService(r) && !r.dryRun }
		shop.tap.refuseWhen(halfway)
		serve(name, nextServed)
		Eventually(func() []wireRequest { return shop.tap.matching(halfway) },
			undoSettles, undoPoll).ShouldNot(BeEmpty())
		Eventually(func(g Gomega) string { return shop.ready(g).Reason },
			undoSettles, undoPoll).Should(Equal(status.ApplyFailedReason))
		database.crashes()

		shop.tap.refuseWhen(nil)

		Eventually(shopLive(name), time.Minute, undoPoll).Should(Equal(shopVersions[2]))
		shop.waitReady()
		Expect(database.healthy(Default)).To(BeFalse())
	})

	It("does not know what was edited when the controller starts while a new version waits", func() {
		const name = "waitfor-start"
		d, shop, database := installed(name, undo)
		database.crashes()
		ready := shop.ready(Default)
		serve(name, nextServed)
		holds(shop, name+"-db", ready)
		d.stop()

		again := d.controller()
		DeferCleanup(again.stop)
		Eventually(func(g Gomega) {
			g.Expect(shop.drift(g).Status).To(Equal(metav1.ConditionUnknown))
			g.Expect(shop.drift(g).Reason).To(Equal(status.DependencyNotHealthyReason))
		}, undoSettles, undoPoll).Should(Succeed())
		scaleToOne(name)
		Consistently(replicasOf(name), undoNever, undoPoll).Should(Equal(int32(1)))
		Expect(shop.drift(Default).Status).To(Equal(metav1.ConditionUnknown))
		shop.waitsFor(Default, name+"-db")

		database.becomesHealthy()

		installs(shop, 2)
	})

	It("still judges its own health while a new version waits", func() {
		const name = "waitfor-health"
		_, shop, database := installed(name, off)
		database.crashes()
		shop.crashes()
		serve(name, nextServed)
		Eventually(func(g Gomega) { shop.waitsFor(g, name+"-db") }, undoSettles, undoPoll).Should(Succeed())

		available(name)

		Eventually(shop.healthy, healthLate, undoPoll).Should(BeTrue())
		shop.waitsFor(Default, name+"-db")
	})

	It("stops waiting when the new version is taken back", func() {
		const name = "waitfor-back"
		_, shop, database := installed(name, undo)
		database.crashes()
		ready := shop.ready(Default)
		serve(name, nextServed)
		holds(shop, name+"-db", ready)

		serve(name, firstServed)

		Eventually(shop.reconciling, undoWithin, undoPoll).Should(BeFalse())
		Expect(shop.ready(Default).Status).To(Equal(metav1.ConditionTrue))
		Consistently(shopLive(name), undoNever, undoPoll).Should(Equal(shopVersions[1]))
		Expect(database.healthy(Default)).To(BeFalse())
	})

	DescribeTable("holds a render that differs without a new artifact",
		func(name string, correction releasesv1alpha1.DriftCorrection) {
			d, shop, database := installed(name, correction)
			database.crashes()
			ready := shop.ready(Default)
			var version atomic.Int32
			version.Store(2)
			d.gives(firstServed, func() []*kernel.Compiled { return shopVersion(name, int(version.Load()))() })

			By("changing the spec, so that the controller renders")
			shop.change(func(pkg *releasesv1alpha1.ModulePackage) { pkg.Spec.Prune = new(true) })

			holds(shop, name+"-db", ready)
			if correction == undo {
				editKey(kubectlEdit, name, "one")
				expectBack(name)
			}

			By("the database becoming healthy")
			database.becomesHealthy()
			installs(shop, 2)
			Expect(shop.ready(Default).ObservedGeneration).To(Equal(shop.pkg(Default).Generation))
		},
		Entry("with no setting for edits", "waitfor-render", off),
		Entry("with Undo", "waitfor-render-undo", undo),
	)

	Describe("with a new version that waits", func() {
		held := func(name string, correction releasesv1alpha1.DriftCorrection) *packageSubject {
			GinkgoHelper()
			_, shop, database := installed(name, correction)
			database.crashes()
			ready := shop.ready(Default)
			serve(name, nextServed)
			holds(shop, name+"-db", ready)
			return shop
		}

		It("puts a scaled Deployment back to the applied version", func() {
			const name = "waitfor-edit"
			shop := held(name, undo)

			scaleToOne(name)

			Eventually(replicasOf(name), undoWithin, undoPoll).Should(Equal(int32(3)))
			Consistently(shopLive(name), undoNever, undoPoll).Should(Equal(shopVersions[1]))
			shop.waitsFor(Default, name+"-db")
		})

		It("creates a deleted Service again as in the applied version", func() {
			const name = "waitfor-deleted"
			shop := held(name, undo)

			deleteNow(&corev1.Service{ObjectMeta: named(name)})

			Eventually(shopLive(name), undoWithin, undoPoll).Should(Equal(shopVersions[1]))
			Consistently(shopLive(name), undoNever, undoPoll).Should(Equal(shopVersions[1]))
			shop.waitsFor(Default, name+"-db")
		})

		It("with Report names an edit and leaves it", func() {
			const name = "waitfor-reported"
			shop := held(name, report)

			scaleToOne(name)

			shop.expectReported(undoWithin, ContainSubstring(".spec.replicas changed by kubectl"))
			Consistently(replicasOf(name), undoNever, undoPoll).Should(Equal(int32(1)))
			shop.waitsFor(Default, name+"-db")
		})
	})
})
