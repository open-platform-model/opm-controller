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
	"bytes"
	"context"
	"crypto/sha256"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"

	fluxmeta "github.com/fluxcd/pkg/apis/meta"
	sourcev1 "github.com/fluxcd/source-controller/api/v1"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	apimeta "k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/kubernetes/scheme"
	"k8s.io/client-go/tools/events"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/config"
	metricsserver "sigs.k8s.io/controller-runtime/pkg/metrics/server"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	releasesv1alpha1 "github.com/open-platform-model/opm-controller/api/v1alpha1"
	"github.com/open-platform-model/opm-controller/internal/apply"
	"github.com/open-platform-model/opm-controller/internal/render"
	opmsource "github.com/open-platform-model/opm-controller/internal/source"
	"github.com/open-platform-model/opm-controller/internal/status"
)

const (
	revisionSource = "src"
	revisionPath   = "releases/app"
	// newestVersion follows nextVersion, for a source that moved twice.
	newestVersion = "v0.3.0"
)

// revisionFetcher extracts an artifact that holds nothing but its own URL.
type revisionFetcher struct{ calls atomic.Int32 }

func (f *revisionFetcher) Fetch(_ context.Context, artifactURL, _, dir string, _ opmsource.FetchOptions) error {
	f.calls.Add(1)
	target := filepath.Join(dir, revisionPath)
	if err := os.MkdirAll(target, 0o750); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(target, "instance.cue"), []byte("// "+artifactURL), 0o600)
}

// revisionRenderer renders what the fetched artifact says, so the cluster
// shows which revision was applied: the stub ConfigMap with the version as its
// message, in the namespace the package installs into. during, when set, runs
// while the render does. The stub's one identity is replaced by one for each
// namespace, so that packages of two namespaces do not refuse each other.
type revisionRenderer struct {
	calls  atomic.Int32
	during func()
}

func (r *revisionRenderer) Render(_ context.Context, dir string) (string, *render.RenderResult, error) {
	r.calls.Add(1)
	if r.during != nil {
		r.during()
	}
	raw, err := os.ReadFile(filepath.Join(dir, "instance.cue"))
	if err != nil {
		return "", nil, err
	}
	artifact, err := url.Parse(strings.TrimPrefix(string(raw), "// "))
	if err != nil {
		return "", nil, err
	}
	into, version, ok := strings.Cut(strings.TrimPrefix(artifact.Path, "/"), "/")
	if !ok {
		return "", nil, fmt.Errorf("the artifact %s is not one of these specs", artifact)
	}
	values := &releasesv1alpha1.RawValues{}
	values.Raw = fmt.Appendf(nil, `{"message": %q}`, version)
	result := stubRenderResult(into, values)
	result.ModuleVersion = version
	sum := sha256.Sum256([]byte(into))
	identity := fmt.Sprintf("%x-%x-%x-%x-%x", sum[:4], sum[4:6], sum[6:8], sum[8:10], sum[10:16])
	for _, resource := range result.Resources {
		resource.JSON = bytes.ReplaceAll(resource.JSON, []byte(stubRenderUUID), []byte(identity))
	}
	return render.KindModuleInstance, result, nil
}

// publishRevision gives the source of namespace a new artifact, as Flux does
// after a commit: version, installed into the namespace into.
func publishRevision(ctx context.Context, namespace, into, version string) {
	GinkgoHelper()
	var src sourcev1.OCIRepository
	Expect(k8sClient.Get(ctx, client.ObjectKey{Namespace: namespace, Name: revisionSource}, &src)).To(Succeed())
	digest := fmt.Sprintf("sha256:%x", sha256.Sum256([]byte(into+version)))
	src.Status.Artifact = &fluxmeta.Artifact{
		URL:      "http://source-controller/" + into + "/" + version,
		Revision: version + "@" + digest, Digest: digest,
		Path: version + ".tar.gz", LastUpdateTime: metav1.Now(),
	}
	Expect(k8sClient.Status().Update(ctx, &src)).To(Succeed())
}

// createPackage creates a package without a source.
func createPackage(
	ctx context.Context, namespace string, mutate ...func(*releasesv1alpha1.ModulePackage),
) types.NamespacedName {
	GinkgoHelper()
	pkg := &releasesv1alpha1.ModulePackage{
		ObjectMeta: metav1.ObjectMeta{Name: "app", Namespace: namespace},
		Spec: releasesv1alpha1.ModulePackageSpec{
			SourceRef: releasesv1alpha1.SourceReference{Kind: opmsource.SourceKindOCIRepository, Name: revisionSource},
			Path:      revisionPath,
			Interval:  metav1.Duration{Duration: time.Hour},
			Prune:     true,
		},
	}
	for _, m := range mutate {
		m(pkg)
	}
	Expect(k8sClient.Create(ctx, pkg)).To(Succeed())
	return client.ObjectKeyFromObject(pkg)
}

// createSourcedPackage creates a package whose source offers firstVersion,
// installed into the namespace into.
func createSourcedPackage(
	ctx context.Context, namespace, into string, mutate ...func(*releasesv1alpha1.ModulePackage),
) types.NamespacedName {
	GinkgoHelper()
	readyOCIRepository(ctx, namespace, revisionSource)
	publishRevision(ctx, namespace, into, firstVersion)
	return createPackage(ctx, namespace, mutate...)
}

func suspendPackage(pkg *releasesv1alpha1.ModulePackage) { pkg.Spec.Suspend = true }

func changePackage(ctx context.Context, nn types.NamespacedName, mutate func(*releasesv1alpha1.ModulePackage)) {
	GinkgoHelper()
	pkg := readPackage(ctx, nn)
	mutate(pkg)
	Expect(k8sClient.Update(ctx, pkg)).To(Succeed())
}

func readPackage(ctx context.Context, nn types.NamespacedName) *releasesv1alpha1.ModulePackage {
	GinkgoHelper()
	var pkg releasesv1alpha1.ModulePackage
	Expect(k8sClient.Get(ctx, nn, &pkg)).To(Succeed())
	return &pkg
}

// packageAttemptRecord is the status without what a suspended reconcile may
// write: the conditions and the observed generation.
func packageAttemptRecord(pkg *releasesv1alpha1.ModulePackage) releasesv1alpha1.ModulePackageStatus {
	st := *pkg.Status.DeepCopy()
	st.Conditions = nil
	st.ObservedGeneration = 0
	return st
}

// expectPackageSuspended asserts of a package what expectSuspended does of an
// instance, and returns the Ready message.
func expectPackageSuspended(pkg *releasesv1alpha1.ModulePackage) string {
	GinkgoHelper()
	mi := &releasesv1alpha1.ModuleInstance{}
	mi.Status.Conditions = pkg.Status.Conditions
	return expectSuspended(mi)
}

func expectPackageReady(pkg *releasesv1alpha1.ModulePackage) {
	GinkgoHelper()
	Expect(apimeta.IsStatusConditionTrue(pkg.Status.Conditions, status.ReadyCondition)).To(BeTrue(),
		"conditions: %v", pkg.Status.Conditions)
}

var _ = Describe("ModulePackage in a namespace with the suspend annotation", func() {
	var (
		sent     *eventLog
		fetcher  *revisionFetcher
		renderer *revisionRenderer
	)

	BeforeEach(func() {
		sent, fetcher, renderer = &eventLog{}, &revisionFetcher{}, &revisionRenderer{}
	})

	newReconciler := func() *ModulePackageReconciler {
		return &ModulePackageReconciler{
			Client:            k8sClient,
			APIReader:         k8sClient,
			Scheme:            k8sClient.Scheme(),
			ResourceManager:   apply.NewResourceManager(k8sClient, "opm-controller"),
			EventRecorder:     sent,
			Fetcher:           fetcher,
			Renderer:          renderer,
			ControllerVersion: testControllerVersion,
			LibraryVersion:    testLibraryVersion,
		}
	}
	reconcileOnce := func(ctx context.Context, r reconcile.Reconciler, nn types.NamespacedName) reconcile.Result {
		GinkgoHelper()
		res, err := r.Reconcile(ctx, reconcile.Request{NamespacedName: nn})
		Expect(err).NotTo(HaveOccurred())
		return res
	}
	// settle runs the reconcile that adds the finalizer and the one after it.
	settle := func(ctx context.Context, r reconcile.Reconciler, nn types.NamespacedName) reconcile.Result {
		GinkgoHelper()
		reconcileOnce(ctx, r, nn)
		return reconcileOnce(ctx, r, nn)
	}

	Context("what is held", func() {
		It("does not fetch, render or apply a new revision and keeps the status fields", func(ctx SpecContext) {
			ns := createMarkedNamespace(ctx, nil)
			nn := createSourcedPackage(ctx, ns, ns)
			r := newReconciler()
			settle(ctx, r, nn)
			before := readPackage(ctx, nn)
			expectPackageReady(before)
			Expect(before.Status.Inventory).NotTo(BeNil())
			Expect(before.Status.LastAppliedVersion).To(Equal(firstVersion))

			annotateNamespace(ctx, ns, new("true"))
			publishRevision(ctx, ns, ns, nextVersion)
			res := reconcileOnce(ctx, r, nn)

			Expect(fetcher.calls.Load()).To(Equal(int32(1)), "only the first revision was fetched")
			Expect(renderer.calls.Load()).To(Equal(int32(1)), "only the first revision was rendered")
			Expect(deployedVersion(ctx, ns)).To(Equal(firstVersion))
			Expect(res).To(Equal(reconcile.Result{}), "a suspended package is not requeued")
			after := readPackage(ctx, nn)
			expectPackageSuspended(after)
			Expect(packageAttemptRecord(after)).To(Equal(packageAttemptRecord(before)))
		})

		It("installs nothing of a package that arrives while the namespace is suspended", func(ctx SpecContext) {
			ns := createMarkedNamespace(ctx, suspendMark("true"))
			nn := createSourcedPackage(ctx, ns, ns)

			res := settle(ctx, newReconciler(), nn)

			Expect(fetcher.calls.Load()).To(BeZero())
			Expect(renderer.calls.Load()).To(BeZero())
			Expect(deployedVersion(ctx, ns)).To(BeEmpty())
			Expect(res).To(Equal(reconcile.Result{}))
			pkg := readPackage(ctx, nn)
			Expect(expectPackageSuspended(pkg)).To(Equal(namespaceSuspendMessage(ns)))
			Expect(pkg.Status.History).To(BeEmpty())
		})

		It("reports the suspension before it asks for a source or a dependency that is missing", func(ctx SpecContext) {
			ns := createMarkedNamespace(ctx, suspendMark("true"))
			nn := createPackage(ctx, ns, func(pkg *releasesv1alpha1.ModulePackage) {
				pkg.Spec.DependsOn = []fluxmeta.NamespacedObjectReference{{Name: "missing"}}
			})
			settle(ctx, newReconciler(), nn)
			Expect(expectPackageSuspended(readPackage(ctx, nn))).To(Equal(namespaceSuspendMessage(ns)))
		})

		It("holds a package of the namespace that installs into another one", func(ctx SpecContext) {
			home, target := createMarkedNamespace(ctx, suspendMark("true")), createMarkedNamespace(ctx, nil)
			nn := createSourcedPackage(ctx, home, target)
			settle(ctx, newReconciler(), nn)
			Expect(deployedVersion(ctx, target)).To(BeEmpty())
			expectPackageSuspended(readPackage(ctx, nn))
		})

		It("applies the newest revision when the annotation is gone", func(ctx SpecContext) {
			ns := createMarkedNamespace(ctx, suspendMark("true"))
			nn := createSourcedPackage(ctx, ns, ns)
			r := newReconciler()
			settle(ctx, r, nn)
			expectPackageSuspended(readPackage(ctx, nn))
			publishRevision(ctx, ns, ns, nextVersion)
			publishRevision(ctx, ns, ns, newestVersion)

			annotateNamespace(ctx, ns, nil)
			reconcileOnce(ctx, r, nn)

			Expect(deployedVersion(ctx, ns)).To(Equal(newestVersion))
			expectPackageReady(readPackage(ctx, nn))
			Expect(sent.withReason(status.ResumedReason)).To(HaveLen(1))
		})
	})

	// These hold without the annotation being read at all. They guard what the
	// annotation must not reach.
	Context("what goes on", func() {
		It("reconciles when the value is false", func(ctx SpecContext) {
			ns := createMarkedNamespace(ctx, suspendMark("false"))
			nn := createSourcedPackage(ctx, ns, ns)
			settle(ctx, newReconciler(), nn)
			Expect(deployedVersion(ctx, ns)).To(Equal(firstVersion))
			expectPackageReady(readPackage(ctx, nn))
			Expect(sent.withReason(invalidMarkEventReason)).To(BeEmpty())
		})

		It("reconciles a package of another namespace that installs into the suspended one", func(ctx SpecContext) {
			home, target := createMarkedNamespace(ctx, nil), createMarkedNamespace(ctx, suspendMark("true"))
			nn := createSourcedPackage(ctx, home, target)
			r := newReconciler()
			settle(ctx, r, nn)
			publishRevision(ctx, home, target, nextVersion)
			reconcileOnce(ctx, r, nn)
			Expect(deployedVersion(ctx, target)).To(Equal(nextVersion))
			expectPackageReady(readPackage(ctx, nn))
		})

		It("runs the deletion cleanup", func(ctx SpecContext) {
			ns := createMarkedNamespace(ctx, nil)
			nn := createSourcedPackage(ctx, ns, ns)
			r := newReconciler()
			settle(ctx, r, nn)
			Expect(deployedVersion(ctx, ns)).To(Equal(firstVersion))
			annotateNamespace(ctx, ns, new("true"))
			Expect(k8sClient.Delete(ctx, readPackage(ctx, nn))).To(Succeed())

			Eventually(func(g Gomega) {
				_, err := r.Reconcile(ctx, reconcile.Request{NamespacedName: nn})
				g.Expect(err).NotTo(HaveOccurred())
				g.Expect(apierrors.IsNotFound(k8sClient.Get(ctx, nn, &releasesv1alpha1.ModulePackage{}))).To(BeTrue())
			}).WithTimeout(10 * time.Second).WithPolling(100 * time.Millisecond).Should(Succeed())
			Expect(deployedVersion(ctx, ns)).To(BeEmpty())
		})
	})

	Context("the Ready message", func() {
		DescribeTable("is the one of an instance with the same cause",
			func(ctx SpecContext, annotations map[string]string, specSuspend bool) {
				ns := createMarkedNamespace(ctx, annotations)
				instance := createVersionedInstance(ctx, ns, func(mi *releasesv1alpha1.ModuleInstance) {
					mi.Spec.Suspend = specSuspend
				})
				settle(ctx, &ModuleInstanceReconciler{
					Client: k8sClient, APIReader: k8sClient, Scheme: k8sClient.Scheme(), EventRecorder: &eventLog{},
				}, instance)
				want := expectSuspended(readInstance(ctx, instance))

				nn := createSourcedPackage(ctx, ns, ns, func(pkg *releasesv1alpha1.ModulePackage) {
					pkg.Spec.Suspend = specSuspend
				})
				settle(ctx, newReconciler(), nn)

				Expect(expectPackageSuspended(readPackage(ctx, nn))).To(Equal(want))
				Expect(deployedVersion(ctx, ns)).To(BeEmpty())
			},
			Entry("the annotation", suspendMark("true"), false),
			Entry("both", suspendMark("true"), true),
			Entry("a value that is not allowed", suspendMark("ture"), false),
			Entry("a value that is not allowed, and spec.suspend", suspendMark("ture"), true),
			Entry("spec.suspend, as before", nil, true),
		)

		It("no longer names the namespace when only spec.suspend is left", func(ctx SpecContext) {
			ns := createMarkedNamespace(ctx, suspendMark("true"))
			nn := createSourcedPackage(ctx, ns, ns, suspendPackage)
			r := newReconciler()
			settle(ctx, r, nn)
			Expect(expectPackageSuspended(readPackage(ctx, nn))).To(And(
				ContainSubstring("spec.suspend"), ContainSubstring(ns)))

			annotateNamespace(ctx, ns, nil)
			reconcileOnce(ctx, r, nn)

			Expect(expectPackageSuspended(readPackage(ctx, nn))).To(Equal(specSuspendMessage))
			Expect(deployedVersion(ctx, ns)).To(BeEmpty())
		})
	})

	Context("the events", func() {
		DescribeTable("sends Suspended once while the cause stays the same",
			func(ctx SpecContext, annotations map[string]string, specSuspend bool) {
				ns := createMarkedNamespace(ctx, annotations)
				nn := createSourcedPackage(ctx, ns, ns, func(pkg *releasesv1alpha1.ModulePackage) {
					pkg.Spec.Suspend = specSuspend
				})
				settle(ctx, newReconciler(), nn)
				message := expectPackageSuspended(readPackage(ctx, nn))
				// A restarted controller remembers nothing but the status.
				reconcileOnce(ctx, newReconciler(), nn)

				Expect(sent.withReason(status.SuspendedReason)).To(Equal([]sentEvent{
					{corev1.EventTypeNormal, status.SuspendedReason, "Suspend", message},
				}))
			},
			Entry("by the annotation", suspendMark("true"), false),
			Entry("by spec.suspend", nil, true),
			Entry("by both", suspendMark("true"), true),
		)

		It("sends Suspended again when the cause changes", func(ctx SpecContext) {
			ns := createMarkedNamespace(ctx, suspendMark("true"))
			nn := createSourcedPackage(ctx, ns, ns)
			r := newReconciler()
			settle(ctx, r, nn)
			changePackage(ctx, nn, suspendPackage)
			reconcileOnce(ctx, r, nn)
			both := expectPackageSuspended(readPackage(ctx, nn))
			annotateNamespace(ctx, ns, nil)
			reconcileOnce(ctx, r, nn)

			notes := make([]string, 0, 3)
			for _, e := range sent.withReason(status.SuspendedReason) {
				notes = append(notes, e.note)
			}
			Expect(notes).To(Equal([]string{namespaceSuspendMessage(ns), both, specSuspendMessage}))
			Expect(sent.withReason(status.ResumedReason)).To(BeEmpty(), "it was suspended all the time")
		})

		It("warns once for each wrong value", func(ctx SpecContext) {
			ns := createMarkedNamespace(ctx, suspendMark("ture"))
			nn := createSourcedPackage(ctx, ns, ns)
			r := newReconciler()
			settle(ctx, r, nn)
			reconcileOnce(ctx, newReconciler(), nn)

			warnings := sent.withReason(invalidMarkEventReason)
			Expect(warnings).To(HaveLen(1))
			Expect(warnings[0].eventType).To(Equal(corev1.EventTypeWarning))
			Expect(warnings[0].note).To(And(
				ContainSubstring(suspendAnnotation), ContainSubstring("ture"), ContainSubstring(ns)))

			annotateNamespace(ctx, ns, new("yes"))
			reconcileOnce(ctx, r, nn)
			reconcileOnce(ctx, r, nn)
			warnings = sent.withReason(invalidMarkEventReason)
			Expect(warnings).To(HaveLen(2))
			Expect(warnings[1].note).To(ContainSubstring("yes"))
		})
	})

	Context("when the namespace is suspended after the reconcile began", func() {
		It("applies nothing of a first install and records no attempt", func(ctx SpecContext) {
			ns := createMarkedNamespace(ctx, nil)
			nn := createSourcedPackage(ctx, ns, ns)
			r := newReconciler()
			reconcileOnce(ctx, r, nn) // finalizer
			before := readPackage(ctx, nn)
			renderer.during = func() { annotateNamespace(ctx, ns, new("true")) }

			res := reconcileOnce(ctx, r, nn)

			Expect(renderer.calls.Load()).To(Equal(int32(1)))
			Expect(deployedVersion(ctx, ns)).To(BeEmpty())
			Expect(res).To(Equal(reconcile.Result{}))
			after := readPackage(ctx, nn)
			Expect(expectPackageSuspended(after)).To(Equal(namespaceSuspendMessage(ns)))
			Expect(packageAttemptRecord(after)).To(Equal(packageAttemptRecord(before)))
			Expect(sent.withReason(status.SuspendedReason)).To(HaveLen(1))
		})

		It("keeps the applied revision and its record, and the reconcile request pending", func(ctx SpecContext) {
			ns := createMarkedNamespace(ctx, nil)
			nn := createSourcedPackage(ctx, ns, ns)
			r := newReconciler()
			settle(ctx, r, nn)
			before := readPackage(ctx, nn)
			publishRevision(ctx, ns, ns, nextVersion)
			changePackage(ctx, nn, func(pkg *releasesv1alpha1.ModulePackage) {
				pkg.Annotations = map[string]string{releasesv1alpha1.AnnotationReconcileRequestedAt: "one"}
			})
			renderer.during = func() { annotateNamespace(ctx, ns, new("true")) }

			reconcileOnce(ctx, r, nn)

			Expect(renderer.calls.Load()).To(Equal(int32(2)))
			Expect(deployedVersion(ctx, ns)).To(Equal(firstVersion))
			after := readPackage(ctx, nn)
			expectPackageSuspended(after)
			Expect(after.Status.LastHandledReconcileAt).To(BeEmpty(), "the request is still pending")
			Expect(packageAttemptRecord(after)).To(Equal(packageAttemptRecord(before)))

			renderer.during = nil
			annotateNamespace(ctx, ns, nil)
			reconcileOnce(ctx, r, nn)
			Expect(readPackage(ctx, nn).Status.LastHandledReconcileAt).To(Equal("one"))
			Expect(deployedVersion(ctx, ns)).To(Equal(nextVersion))
		})
	})

	Context("when the namespace cannot be read", func() {
		serverError := func() error { return apierrors.NewServiceUnavailable("try again") }

		// expectRetry reconciles while each read of a Namespace is answered
		// with the error that down returns.
		expectRetry := func(ctx context.Context, nn types.NamespacedName, down func() error) {
			GinkgoHelper()
			r := newReconciler()
			r.Client = namespaceReads{k8sClient, down}
			r.APIReader = namespaceReads{k8sClient, down}
			res, err := r.Reconcile(ctx, reconcile.Request{NamespacedName: nn})
			if err == nil {
				Expect(res.RequeueAfter).To(And(BeNumerically(">", 0), BeNumerically("<", time.Hour)),
					"it asks for a retry, not only for the periodic reconcile")
			}
		}

		It("applies nothing and tries again", func(ctx SpecContext) {
			ns := createMarkedNamespace(ctx, nil)
			nn := createSourcedPackage(ctx, ns, ns)
			settle(ctx, newReconciler(), nn)
			publishRevision(ctx, ns, ns, nextVersion)

			expectRetry(ctx, nn, serverError)
			Expect(deployedVersion(ctx, ns)).To(Equal(firstVersion))

			reconcileOnce(ctx, newReconciler(), nn)
			Expect(deployedVersion(ctx, ns)).To(Equal(nextVersion), "it goes on when the read works again")
		})

		It("applies nothing and records no attempt when only the read before the first write fails", func(ctx SpecContext) {
			ns := createMarkedNamespace(ctx, nil)
			nn := createSourcedPackage(ctx, ns, ns)
			reconcileOnce(ctx, newReconciler(), nn) // finalizer
			before := readPackage(ctx, nn)
			var down atomic.Bool
			renderer.during = func() { down.Store(true) }

			expectRetry(ctx, nn, func() error {
				if down.Load() {
					return serverError()
				}
				return nil
			})

			Expect(renderer.calls.Load()).To(Equal(int32(1)), "the first read worked")
			Expect(deployedVersion(ctx, ns)).To(BeEmpty())
			Expect(packageAttemptRecord(readPackage(ctx, nn))).To(Equal(packageAttemptRecord(before)))
		})

		It("asks the API server when the copy in memory does not know the namespace", func(ctx SpecContext) {
			ns := createMarkedNamespace(ctx, suspendMark("true"))
			nn := createSourcedPackage(ctx, ns, ns)
			r := newReconciler()
			r.Client = namespaceReads{k8sClient, func() error {
				return apierrors.NewNotFound(schema.GroupResource{Resource: "namespaces"}, ns)
			}}

			settle(ctx, r, nn)

			Expect(deployedVersion(ctx, ns)).To(BeEmpty())
			Expect(expectPackageSuspended(readPackage(ctx, nn))).To(Equal(namespaceSuspendMessage(ns)))
		})
	})
})

// packageReads counts the reads of ModulePackages, so a spec can see whether
// one was reconciled.
type packageReads struct {
	client.Client
	reads *atomic.Int32
	// of is the namespace whose packages count.
	of string
}

func (c packageReads) Get(
	ctx context.Context, key client.ObjectKey, obj client.Object, opts ...client.GetOption,
) error {
	if _, ok := obj.(*releasesv1alpha1.ModulePackage); ok && key.Namespace == c.of {
		c.reads.Add(1)
	}
	return c.Client.Get(ctx, key, obj, opts...)
}

// The manager-driven proof of the watch on namespaces. Packages are reconciled
// again only after an hour, so a change that shows within seconds came from
// the watch.
var _ = Describe("the suspend annotation of a namespace wakes its packages (manager-driven)", func() {
	const (
		soon  = 10 * time.Second
		poll  = 50 * time.Millisecond
		quiet = 1500 * time.Millisecond
	)

	// startManager runs a manager with the ModulePackage controller, and
	// returns how often it read a package of the namespace counted.
	startManager := func(counted string) *atomic.Int32 {
		GinkgoHelper()
		mgr, err := ctrl.NewManager(cfg, ctrl.Options{
			Scheme:                 scheme.Scheme,
			Metrics:                metricsserver.Options{BindAddress: "0"},
			HealthProbeBindAddress: "0",
			Controller:             config.Controller{SkipNameValidation: new(true)},
		})
		Expect(err).NotTo(HaveOccurred())
		reads := &atomic.Int32{}
		Expect((&ModulePackageReconciler{
			Client:          packageReads{mgr.GetClient(), reads, counted},
			APIReader:       mgr.GetAPIReader(),
			Scheme:          mgr.GetScheme(),
			RestConfig:      cfg,
			ResourceManager: apply.NewResourceManager(mgr.GetClient(), "opm-controller"),
			EventRecorder:   events.NewFakeRecorder(1024),
			Fetcher:         &revisionFetcher{},
			Renderer:        &revisionRenderer{},
		}).SetupWithManager(mgr)).To(Succeed())

		mgrCtx, cancelMgr := context.WithCancel(context.Background())
		stopped := make(chan struct{})
		go func() {
			defer GinkgoRecover()
			defer close(stopped)
			Expect(mgr.Start(mgrCtx)).To(Succeed())
		}()
		DeferCleanup(func() {
			cancelMgr()
			Eventually(stopped).WithTimeout(time.Minute).Should(BeClosed())
		})
		return reads
	}

	ready := func(ctx context.Context, nn types.NamespacedName) func() metav1.Condition {
		return func() metav1.Condition {
			var pkg releasesv1alpha1.ModulePackage
			if err := k8sClient.Get(ctx, nn, &pkg); err != nil {
				return metav1.Condition{Message: err.Error()}
			}
			if c := apimeta.FindStatusCondition(pkg.Status.Conditions, status.ReadyCondition); c != nil {
				return *c
			}
			return metav1.Condition{}
		}
	}
	version := func(ctx context.Context, namespace string) func() string {
		return func() string { return deployedVersion(ctx, namespace) }
	}
	eventuallyReady := func(ctx context.Context, nn types.NamespacedName) {
		GinkgoHelper()
		Eventually(ready(ctx, nn)).WithTimeout(soon).WithPolling(poll).Should(HaveField("Status", metav1.ConditionTrue))
	}
	eventuallySuspended := func(ctx context.Context, nn types.NamespacedName, message string) {
		GinkgoHelper()
		Eventually(ready(ctx, nn)).WithTimeout(soon).WithPolling(poll).Should(And(
			HaveField("Reason", "Suspended"), HaveField("Message", message)))
	}
	// settled returns the number of reads once no read follows any more.
	settled := func(reads *atomic.Int32) int32 {
		GinkgoHelper()
		var n int32
		Eventually(func(g Gomega) {
			n = reads.Load()
			g.Consistently(reads.Load).WithTimeout(quiet).WithPolling(poll).Should(Equal(n))
		}).WithTimeout(30 * time.Second).Should(Succeed())
		return n
	}

	It("suspends the packages of the namespace, and no others, as soon as it is set", func(ctx SpecContext) {
		shop, other := createMarkedNamespace(ctx, nil), createMarkedNamespace(ctx, nil)
		reads := startManager(other)
		app, elsewhere := createSourcedPackage(ctx, shop, shop), createSourcedPackage(ctx, other, other)
		eventuallyReady(ctx, app)
		eventuallyReady(ctx, elsewhere)
		before := settled(reads)

		annotateNamespace(ctx, shop, new("true"))

		eventuallySuspended(ctx, app, namespaceSuspendMessage(shop))
		Consistently(reads.Load).WithTimeout(quiet).WithPolling(poll).Should(Equal(before), "a package of another namespace")
	})

	DescribeTable("lets a package go on with the newest revision",
		func(ctx SpecContext, value *string) {
			shop := createMarkedNamespace(ctx, nil)
			startManager(shop)
			app := createSourcedPackage(ctx, shop, shop)
			eventuallyReady(ctx, app)
			annotateNamespace(ctx, shop, new("true"))
			eventuallySuspended(ctx, app, namespaceSuspendMessage(shop))
			publishRevision(ctx, shop, shop, nextVersion)
			publishRevision(ctx, shop, shop, newestVersion)
			Consistently(version(ctx, shop)).WithTimeout(quiet).WithPolling(poll).Should(Equal(firstVersion))

			annotateNamespace(ctx, shop, value)

			Eventually(version(ctx, shop)).WithTimeout(soon).WithPolling(poll).Should(Equal(newestVersion))
			eventuallyReady(ctx, app)
		},
		Entry("when the annotation is removed", nil),
		Entry("when it is set to false", new("false")),
	)

	It("leaves a package with spec.suspend suspended when the annotation is removed", func(ctx SpecContext) {
		shop := createMarkedNamespace(ctx, suspendMark("true"))
		startManager(shop)
		app := createSourcedPackage(ctx, shop, shop, suspendPackage)
		Eventually(ready(ctx, app)).WithTimeout(soon).WithPolling(poll).
			Should(HaveField("Message", ContainSubstring(shop)))

		annotateNamespace(ctx, shop, nil)

		eventuallySuspended(ctx, app, specSuspendMessage)
		Expect(version(ctx, shop)()).To(BeEmpty())
	})

	// The last step sets the annotation, so this passes only when a watch is
	// there that leaves the other changes out.
	It("does not reconcile a package when anything else of the namespace changes", func(ctx SpecContext) {
		shop := createMarkedNamespace(ctx, nil)
		reads := startManager(shop)
		app := createSourcedPackage(ctx, shop, shop)
		eventuallyReady(ctx, app)
		before := settled(reads)

		for _, change := range []string{
			`{"metadata":{"labels":{"team":"shop"}}}`,
			`{"metadata":{"annotations":{"example.com/note":"x"}}}`,
			`{"metadata":{"annotations":{"opmodel.dev/prune":"false"}}}`,
			`{"metadata":{"annotations":{"opmodel.dev/suspend":"false"}}}`,
		} {
			ns := &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: shop}}
			Expect(k8sClient.Patch(ctx, ns, client.RawPatch(types.MergePatchType, []byte(change)))).To(Succeed())
		}
		Consistently(reads.Load).WithTimeout(quiet).WithPolling(poll).Should(Equal(before))

		annotateNamespace(ctx, shop, new("true"))
		eventuallySuspended(ctx, app, namespaceSuspendMessage(shop))
	})
})
