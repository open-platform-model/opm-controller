package controller

import (
	"context"
	"sync/atomic"
	"time"

	fluxmeta "github.com/fluxcd/pkg/apis/meta"
	sourcev1 "github.com/fluxcd/source-controller/api/v1"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	corev1 "k8s.io/api/core/v1"
	apimeta "k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/kubernetes/scheme"
	"k8s.io/client-go/tools/events"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/config"
	metricsserver "sigs.k8s.io/controller-runtime/pkg/metrics/server"

	releasesv1alpha1 "github.com/open-platform-model/opm-controller/api/v1alpha1"
	"github.com/open-platform-model/opm-controller/internal/apply"
	"github.com/open-platform-model/opm-controller/internal/render"
	"github.com/open-platform-model/opm-controller/internal/status"
)

// countedRenderer fails every render for good and counts them.
type countedRenderer struct{ calls *atomic.Int32 }

func (r countedRenderer) Render(context.Context, string) (string, *render.RenderResult, error) {
	r.calls.Add(1)
	return "", nil, render.ErrUnsupportedKind
}

var _ = Describe("What wakes a waiting ModulePackage", func() {
	const (
		wakeWithin = 10 * time.Second
		poll       = 100 * time.Millisecond
		ready      = "Succeeded"
	)
	var calls *atomic.Int32

	BeforeEach(func() {
		calls = &atomic.Int32{}
		skipNameValidation := true
		mgr, err := ctrl.NewManager(cfg, ctrl.Options{
			Scheme:                 scheme.Scheme,
			Metrics:                metricsserver.Options{BindAddress: "0"},
			HealthProbeBindAddress: "0",
			Controller:             config.Controller{SkipNameValidation: &skipNameValidation},
		})
		Expect(err).NotTo(HaveOccurred())
		Expect((&ModulePackageReconciler{
			Client:          mgr.GetClient(),
			APIReader:       mgr.GetAPIReader(),
			Scheme:          mgr.GetScheme(),
			RestConfig:      cfg,
			ResourceManager: apply.NewResourceManager(mgr.GetClient(), "opm-controller"),
			EventRecorder:   events.NewFakeRecorder(1000),
			Fetcher:         &stubFetcher{pathInArtifact: "releases/app"},
			Renderer:        countedRenderer{calls: calls},
		}).SetupWithManager(mgr)).To(Succeed())
		mgrCtx, cancel := context.WithCancel(context.Background())
		done := make(chan struct{})
		DeferCleanup(func() {
			cancel()
			<-done
		})
		go func() {
			defer GinkgoRecover()
			defer close(done)
			Expect(mgr.Start(mgrCtx)).To(Succeed())
		}()
	})

	newNamespace := func() string {
		GinkgoHelper()
		ns := &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{GenerateName: "wake-"}}
		Expect(k8sClient.Create(context.Background(), ns)).To(Succeed())
		return ns.Name
	}
	newPackage := func(ns, name string, ref releasesv1alpha1.SourceReference, dependsOn ...string) *releasesv1alpha1.ModulePackage {
		GinkgoHelper()
		pkg := &releasesv1alpha1.ModulePackage{
			ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: ns},
			Spec: releasesv1alpha1.ModulePackageSpec{
				SourceRef: ref, Path: "releases/app", Interval: metav1.Duration{Duration: time.Hour},
			},
		}
		for _, dep := range dependsOn {
			pkg.Spec.DependsOn = append(pkg.Spec.DependsOn, releasesv1alpha1.DependencyReference{Name: dep})
		}
		Expect(k8sClient.Create(context.Background(), pkg)).To(Succeed())
		DeferCleanup(func() {
			ctx := context.Background()
			// A patch: the manager of the spec may still be writing.
			Expect(k8sClient.Patch(ctx, pkg, client.RawPatch(types.MergePatchType,
				[]byte(`{"metadata":{"finalizers":null}}`)))).To(Succeed())
			Expect(k8sClient.Delete(ctx, pkg)).To(Succeed())
		})
		return pkg
	}
	reason := func(pkg *releasesv1alpha1.ModulePackage) func() string {
		key := client.ObjectKeyFromObject(pkg)
		return func() string {
			var got releasesv1alpha1.ModulePackage
			Expect(k8sClient.Get(context.Background(), key, &got)).To(Succeed())
			c := apimeta.FindStatusCondition(got.Status.Conditions, status.ReadyCondition)
			if c == nil {
				return ""
			}
			return c.Reason
		}
	}
	setSourceReady := func(src *sourcev1.OCIRepository, ok metav1.ConditionStatus, digest string) {
		GinkgoHelper()
		ctx := context.Background()
		Expect(k8sClient.Get(ctx, client.ObjectKeyFromObject(src), src)).To(Succeed())
		apimeta.SetStatusCondition(&src.Status.Conditions, metav1.Condition{
			Type: fluxmeta.ReadyCondition, Status: ok, Reason: ready,
		})
		src.Status.Artifact = &fluxmeta.Artifact{
			URL: "http://source-controller/a.tar.gz", Revision: "main@" + digest, Digest: digest,
			Path: "a.tar.gz", LastUpdateTime: metav1.Now(),
		}
		Expect(k8sClient.Status().Update(ctx, src)).To(Succeed())
	}
	ref := func(src *sourcev1.OCIRepository) releasesv1alpha1.SourceReference {
		return releasesv1alpha1.SourceReference{Kind: "OCIRepository", Name: src.Name, Namespace: src.Namespace}
	}

	It("wakes a package whose dependency turns Ready", func() {
		ns := newNamespace()
		src := readyOCIRepository(context.Background(), ns, "src")
		// The dependency is never reconciled into Ready by itself: its
		// source does not exist.
		base := newPackage(ns, "base", releasesv1alpha1.SourceReference{Kind: "OCIRepository", Name: "none"})
		Eventually(reason(base), wakeWithin, poll).Should(Equal(status.SourceNotReadyReason))
		dependent := newPackage(ns, "dependent", ref(src), "base")
		Eventually(reason(dependent), wakeWithin, poll).Should(Equal(status.DependenciesNotReadyReason))

		ctx := context.Background()
		Expect(k8sClient.Get(ctx, client.ObjectKeyFromObject(base), base)).To(Succeed())
		status.MarkReady(base, "%s", "done")
		Expect(k8sClient.Status().Update(ctx, base)).To(Succeed())

		Eventually(reason(dependent), wakeWithin, poll).Should(Equal(status.UnsupportedKindReason))
	})

	It("wakes a package when its source turns Ready again", func() {
		ns := newNamespace()
		src := readyOCIRepository(context.Background(), ns, "src")
		setSourceReady(src, metav1.ConditionFalse, "sha256:a")
		pkg := newPackage(ns, "app", ref(src))
		Eventually(reason(pkg), wakeWithin, poll).Should(Equal(status.SourceNotReadyReason))
		// A long backoff: only the source wakes it within wakeWithin.
		Eventually(func() error {
			var got releasesv1alpha1.ModulePackage
			if err := k8sClient.Get(context.Background(), client.ObjectKeyFromObject(pkg), &got); err != nil {
				return err
			}
			got.Status.FailureCounters = &releasesv1alpha1.FailureCounters{Reconcile: 9}
			return k8sClient.Status().Update(context.Background(), &got)
		}, wakeWithin, poll).Should(Succeed())
		// Let the retries that are queued already use the long backoff.
		time.Sleep(12 * time.Second)

		setSourceReady(src, metav1.ConditionTrue, "sha256:a")
		Eventually(reason(pkg), wakeWithin, poll).Should(Equal(status.UnsupportedKindReason))
	})

	It("wakes a package for a new revision of a source in another namespace", func() {
		sources, ns := newNamespace(), newNamespace()
		src := readyOCIRepository(context.Background(), sources, "src")
		pkg := newPackage(ns, "app", ref(src))
		Eventually(reason(pkg), wakeWithin, poll).Should(Equal(status.UnsupportedKindReason))
		rendered := calls.Load()

		setSourceReady(src, metav1.ConditionTrue, "sha256:b")
		Eventually(calls.Load, wakeWithin, poll).Should(BeNumerically(">", rendered))
	})

	It("retries a source that is not ready within seconds", func() {
		ns := newNamespace()
		src := readyOCIRepository(context.Background(), ns, "src")
		setSourceReady(src, metav1.ConditionFalse, "sha256:a")
		pkg := newPackage(ns, "app", ref(src))
		Eventually(func() time.Duration {
			var got releasesv1alpha1.ModulePackage
			Expect(k8sClient.Get(context.Background(), client.ObjectKeyFromObject(pkg), &got)).To(Succeed())
			if got.Status.NextRetryAt == nil {
				return 0
			}
			return time.Until(got.Status.NextRetryAt.Time)
		}, wakeWithin, poll).Should(And(BeNumerically(">", 0), BeNumerically("<", time.Minute)))
	})
})
