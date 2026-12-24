package reconcile_test

import (
	"context"
	"errors"
	"sync/atomic"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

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
	opmcontroller "github.com/open-platform-model/opm-controller/internal/controller"
	platformstore "github.com/open-platform-model/opm-controller/internal/platform"
	opmreconcile "github.com/open-platform-model/opm-controller/internal/reconcile"
	"github.com/open-platform-model/opm-controller/internal/render"
	"github.com/open-platform-model/opm-controller/internal/status"
)

// platformGatedRenderer finds no platform while the store is empty, and
// fails the render for good afterwards.
type platformGatedRenderer struct {
	store *platformstore.Store
	calls atomic.Int32
}

func (r *platformGatedRenderer) RenderModule(
	_ context.Context, _, _, _, _ string, _ *releasesv1alpha1.RawValues,
) (*render.RenderResult, error) {
	if _, held := r.store.Generated(); !held {
		return nil, render.ErrPlatformNotReady
	}
	r.calls.Add(1)
	return nil, errors.New("the module does not render")
}

// These triggers are wiring: a direct Reconcile call passes without them, so a
// real manager runs here.
var _ = Describe("What wakes a ModuleInstance (manager-driven)", func() {
	const wakeWithin = 10 * time.Second

	It("is the first platform build, and then a reconcile request", func() {
		mi := &releasesv1alpha1.ModuleInstance{
			ObjectMeta: metav1.ObjectMeta{
				Name: "wake-platform", Namespace: namespace, Finalizers: []string{opmreconcile.FinalizerName},
			},
			Spec: releasesv1alpha1.ModuleInstanceSpec{
				Module: releasesv1alpha1.ModuleReference{Path: "opmodel.dev/test/module", Version: "v0.1.0"},
			},
		}
		Expect(k8sClient.Create(ctx, mi)).To(Succeed())
		nn := client.ObjectKeyFromObject(mi)
		DeferCleanup(func() {
			var left releasesv1alpha1.ModuleInstance
			Expect(k8sClient.Get(ctx, nn, &left)).To(Succeed())
			Expect(dropFinalizers(&left)).To(Succeed())
			Expect(k8sClient.Delete(ctx, &left)).To(Succeed())
		})
		// Failures from before a restart: the backoff is 5 minutes, so only a
		// trigger passes this within wakeWithin.
		mi.Status.FailureCounters = &releasesv1alpha1.FailureCounters{Reconcile: 9}
		Expect(k8sClient.Status().Update(ctx, mi)).To(Succeed())

		mgrCtx, cancel := context.WithCancel(ctx)
		DeferCleanup(cancel)
		skipNameValidation := true
		mgr, err := ctrl.NewManager(cfg, ctrl.Options{
			Scheme:                 scheme.Scheme,
			Metrics:                metricsserver.Options{BindAddress: "0"},
			HealthProbeBindAddress: "0",
			Controller:             config.Controller{SkipNameValidation: &skipNameValidation},
		})
		Expect(err).NotTo(HaveOccurred())
		sources := unusedClaimSources()
		renderer := &platformGatedRenderer{store: sources.Store}
		Expect((&opmcontroller.ModuleInstanceReconciler{
			ClaimSources:    sources,
			Client:          mgr.GetClient(),
			APIReader:       mgr.GetAPIReader(),
			Scheme:          mgr.GetScheme(),
			RestConfig:      cfg,
			ResourceManager: apply.NewResourceManager(mgr.GetClient(), "opm-controller"),
			EventRecorder:   events.NewFakeRecorder(256),
			Renderer:        renderer,
		}).SetupWithManager(mgr)).To(Succeed())
		go func() {
			defer GinkgoRecover()
			_ = mgr.Start(mgrCtx)
		}()

		current := func(g Gomega) releasesv1alpha1.ModuleInstanceStatus {
			var got releasesv1alpha1.ModuleInstance
			g.Expect(k8sClient.Get(ctx, nn, &got)).To(Succeed())
			return got.Status
		}
		reason := func(g Gomega) string {
			ready := apimeta.FindStatusCondition(current(g).Conditions, status.ReadyCondition)
			g.Expect(ready).NotTo(BeNil())
			return ready.Reason
		}
		Eventually(reason, wakeWithin, 100*time.Millisecond).Should(Equal(status.PlatformNotReadyReason))

		sources.Store.SetGenerated(platformstore.Generated{})

		Eventually(reason, wakeWithin, 100*time.Millisecond).Should(Equal(status.RenderFailedReason))
		renders := renderer.calls.Load()

		var got releasesv1alpha1.ModuleInstance
		Expect(k8sClient.Get(ctx, nn, &got)).To(Succeed())
		base := got.DeepCopy()
		got.Annotations = map[string]string{releasesv1alpha1.AnnotationReconcileRequestedAt: "now"}
		Expect(k8sClient.Patch(ctx, &got, client.MergeFrom(base))).To(Succeed())

		Eventually(func(g Gomega) string { return current(g).LastHandledReconcileAt },
			wakeWithin, 100*time.Millisecond).Should(Equal("now"))
		Expect(renderer.calls.Load()).To(BeNumerically(">", renders))
	})
})
