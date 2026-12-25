package controller

import (
	"context"
	"sync"
	"sync/atomic"
	"time"

	fluxmeta "github.com/fluxcd/pkg/apis/meta"
	sourcev1 "github.com/fluxcd/source-controller/api/v1"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/open-platform-model/library/opm/kernel"
	apimeta "k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes/scheme"
	"k8s.io/client-go/tools/events"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/config"
	metricsserver "sigs.k8s.io/controller-runtime/pkg/metrics/server"

	releasesv1alpha1 "github.com/open-platform-model/opm-controller/api/v1alpha1"
	"github.com/open-platform-model/opm-controller/internal/apply"
	platformstore "github.com/open-platform-model/opm-controller/internal/platform"
	"github.com/open-platform-model/opm-controller/internal/providerclaim"
	opmreconcile "github.com/open-platform-model/opm-controller/internal/reconcile"
	"github.com/open-platform-model/opm-controller/internal/render"
	"github.com/open-platform-model/opm-controller/internal/status"
)

// fillBeforeMark fills the store when the first PlatformNotReady mark is about
// to be written, and writes it only after the list of waiting objects has been
// read: the order in which the mark alone wakes nobody.
type fillBeforeMark struct {
	client.Client
	store  *platformstore.Store
	once   sync.Once
	filled atomic.Bool
	listed chan struct{}
	listOK sync.Once
}

func (c *fillBeforeMark) List(ctx context.Context, list client.ObjectList, opts ...client.ListOption) error {
	after := c.filled.Load()
	err := c.Client.List(ctx, list, opts...)
	if after {
		c.listOK.Do(func() { close(c.listed) })
	}
	return err
}

func (c *fillBeforeMark) Status() client.SubResourceWriter {
	return &fillingStatus{SubResourceWriter: c.Client.Status(), c: c}
}

type fillingStatus struct {
	client.SubResourceWriter
	c *fillBeforeMark
}

func (s *fillingStatus) Patch(
	ctx context.Context, obj client.Object, patch client.Patch, opts ...client.SubResourcePatchOption,
) error {
	if marked, ok := obj.(interface{ GetConditions() []metav1.Condition }); ok && waitsForPlatform(marked.GetConditions()) {
		s.c.once.Do(func() {
			s.c.filled.Store(true)
			s.c.store.SetGenerated(platformstore.Generated{})
			select {
			case <-s.c.listed:
			case <-time.After(5 * time.Second):
			}
		})
	}
	return s.SubResourceWriter.Patch(ctx, obj, patch, opts...)
}

// gatedRenderer finds no platform while the store is empty.
type gatedRenderer struct{ store *platformstore.Store }

func (r gatedRenderer) RenderModule(
	_ context.Context, _, _, _, _ string, _ *releasesv1alpha1.RawValues,
) (*render.RenderResult, error) {
	if _, held := r.store.Generated(); !held {
		return nil, render.ErrPlatformNotReady
	}
	return nil, render.ErrUnsupportedKind
}

func (r gatedRenderer) Render(context.Context, string) (string, *render.RenderResult, error) {
	if _, held := r.store.Generated(); !held {
		return "", nil, render.ErrPlatformNotReady
	}
	return "", nil, render.ErrUnsupportedKind
}

// readyOCIRepository creates a Ready source with an artifact.
func readyOCIRepository(ctx context.Context, namespace, name string) *sourcev1.OCIRepository {
	GinkgoHelper()
	src := &sourcev1.OCIRepository{
		ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: namespace},
		Spec: sourcev1.OCIRepositorySpec{
			URL: "oci://example.com/repo", Interval: metav1.Duration{Duration: time.Minute},
		},
	}
	Expect(k8sClient.Create(ctx, src)).To(Succeed())
	src.Status.Conditions = []metav1.Condition{{
		Type: fluxmeta.ReadyCondition, Status: metav1.ConditionTrue, Reason: "Succeeded",
		LastTransitionTime: metav1.Now(),
	}}
	src.Status.Artifact = &fluxmeta.Artifact{
		URL: "http://source-controller/a.tar.gz", Revision: "main@sha256:a", Digest: "sha256:a",
		Path: "a.tar.gz", LastUpdateTime: metav1.Now(),
	}
	Expect(k8sClient.Status().Update(ctx, src)).To(Succeed())
	return src
}

var _ = Describe("An object marked as waiting while the platform is built", func() {
	const (
		namespace  = "default"
		wakeWithin = 10 * time.Second
	)

	startManager := func() ctrl.Manager {
		GinkgoHelper()
		skipNameValidation := true
		mgr, err := ctrl.NewManager(cfg, ctrl.Options{
			Scheme:                 scheme.Scheme,
			Metrics:                metricsserver.Options{BindAddress: "0"},
			HealthProbeBindAddress: "0",
			Controller:             config.Controller{SkipNameValidation: &skipNameValidation},
		})
		Expect(err).NotTo(HaveOccurred())
		return mgr
	}
	run := func(mgr ctrl.Manager) {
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
	}
	readyReason := func(obj client.Object, conditions func() []metav1.Condition) func() string {
		return func() string {
			if err := k8sClient.Get(context.Background(), client.ObjectKeyFromObject(obj), obj); err != nil {
				return err.Error()
			}
			ready := apimeta.FindStatusCondition(conditions(), status.ReadyCondition)
			if ready == nil {
				return ""
			}
			return ready.Reason
		}
	}
	remove := func(obj client.Object) {
		ctx := context.Background()
		Expect(k8sClient.Get(ctx, client.ObjectKeyFromObject(obj), obj)).To(Succeed())
		obj.SetFinalizers(nil)
		Expect(k8sClient.Update(ctx, obj)).To(Succeed())
		Expect(k8sClient.Delete(ctx, obj)).To(Succeed())
	}

	It("wakes the ModuleInstance", func() {
		mi := &releasesv1alpha1.ModuleInstance{
			ObjectMeta: metav1.ObjectMeta{
				Name: "marked-late", Namespace: namespace, Finalizers: []string{opmreconcile.FinalizerName},
			},
			Spec: releasesv1alpha1.ModuleInstanceSpec{
				Module: releasesv1alpha1.ModuleReference{Path: "opmodel.dev/test/module", Version: "v0.1.0"},
			},
		}
		Expect(k8sClient.Create(context.Background(), mi)).To(Succeed())
		DeferCleanup(remove, mi)
		// A long backoff: only a wake-up passes this within wakeWithin.
		mi.Status.FailureCounters = &releasesv1alpha1.FailureCounters{Reconcile: 9}
		Expect(k8sClient.Status().Update(context.Background(), mi)).To(Succeed())

		mgr := startManager()
		sources := providerclaim.Sources{Catalogs: kernel.New(), Store: platformstore.NewStore()}
		c := &fillBeforeMark{Client: mgr.GetClient(), store: sources.Store, listed: make(chan struct{})}
		Expect((&ModuleInstanceReconciler{
			Client:          c,
			APIReader:       mgr.GetAPIReader(),
			Scheme:          mgr.GetScheme(),
			RestConfig:      cfg,
			ResourceManager: apply.NewResourceManager(mgr.GetClient(), "opm-controller"),
			EventRecorder:   events.NewFakeRecorder(100),
			Renderer:        gatedRenderer{store: sources.Store},
			ClaimSources:    sources,
		}).SetupWithManager(mgr)).To(Succeed())
		run(mgr)

		got := &releasesv1alpha1.ModuleInstance{ObjectMeta: mi.ObjectMeta}
		Eventually(readyReason(got, func() []metav1.Condition { return got.Status.Conditions }),
			wakeWithin, 100*time.Millisecond).Should(Equal(status.RenderFailedReason))
	})

	It("wakes the ModulePackage", func() {
		ctx := context.Background()
		src := readyOCIRepository(ctx, namespace, "marked-late-src")
		DeferCleanup(func() { Expect(k8sClient.Delete(ctx, src)).To(Succeed()) })
		pkg := &releasesv1alpha1.ModulePackage{
			ObjectMeta: metav1.ObjectMeta{
				Name: "marked-late", Namespace: namespace, Finalizers: []string{opmreconcile.FinalizerName},
			},
			Spec: releasesv1alpha1.ModulePackageSpec{
				SourceRef: releasesv1alpha1.SourceReference{Kind: "OCIRepository", Name: src.Name},
				Path:      "releases/app",
				Interval:  metav1.Duration{Duration: time.Hour},
			},
		}
		Expect(k8sClient.Create(ctx, pkg)).To(Succeed())
		DeferCleanup(remove, pkg)

		mgr := startManager()
		Expect(sourcev1.AddToScheme(mgr.GetScheme())).To(Succeed())
		store := platformstore.NewStore()
		c := &fillBeforeMark{Client: mgr.GetClient(), store: store, listed: make(chan struct{})}
		Expect((&ModulePackageReconciler{
			Client:          c,
			APIReader:       mgr.GetAPIReader(),
			Scheme:          mgr.GetScheme(),
			RestConfig:      cfg,
			ResourceManager: apply.NewResourceManager(mgr.GetClient(), "opm-controller"),
			EventRecorder:   events.NewFakeRecorder(100),
			Fetcher:         &stubFetcher{pathInArtifact: "releases/app"},
			Renderer:        gatedRenderer{store: store},
			PlatformStore:   store,
		}).SetupWithManager(mgr)).To(Succeed())
		run(mgr)

		got := &releasesv1alpha1.ModulePackage{ObjectMeta: pkg.ObjectMeta}
		Eventually(readyReason(got, func() []metav1.Condition { return got.Status.Conditions }),
			wakeWithin, 100*time.Millisecond).Should(Equal(status.UnsupportedKindReason))
	})
})
