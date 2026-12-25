package controller

import (
	"context"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	corev1 "k8s.io/api/core/v1"
	rbacv1 "k8s.io/api/rbac/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	apimeta "k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	releasesv1alpha1 "github.com/open-platform-model/opm-controller/api/v1alpha1"
	platformstore "github.com/open-platform-model/opm-controller/internal/platform"
	"github.com/open-platform-model/opm-controller/internal/render"
	"github.com/open-platform-model/opm-controller/internal/status"
	"github.com/open-platform-model/opm-controller/test/fixtures"
)

// heldRenderer renders only once release is closed.
type heldRenderer struct {
	stubRenderer
	started, release chan struct{}
}

func (h *heldRenderer) RenderModule(
	ctx context.Context, name, namespace, path, version string, values *releasesv1alpha1.RawValues,
) (*render.RenderResult, error) {
	h.started <- struct{}{}
	<-h.release
	return h.stubRenderer.RenderModule(ctx, name, namespace, path, version, values)
}

var _ = Describe("A slow render", func() {
	ctx := context.Background()

	It("holds no other object, and a waiting one says what it waits for", func() {
		slots := render.NewSlots(1).LimitWaiting(1, 200*time.Millisecond)
		held := &heldRenderer{started: make(chan struct{}, 1), release: make(chan struct{})}
		slow := createRenderTestInstance(ctx, "default", "honest-slow")
		waiting := createRenderTestInstance(ctx, "default", "honest-waiting")
		other := createRenderTestInstance(ctx, "default", "honest-other")
		DeferCleanup(func() {
			Expect(client.IgnoreNotFound(k8sClient.Delete(ctx, &corev1.ConfigMap{
				ObjectMeta: metav1.ObjectMeta{Name: "test-module", Namespace: "default"},
			}))).To(Succeed())
		})
		reconciler := func(r render.ModuleRenderer) *ModuleInstanceReconciler {
			mir := periodicReconciler(&callCountingRenderer{}, 0)
			mir.Renderer, mir.RenderSlots = r, slots
			return mir
		}
		once := func(r *ModuleInstanceReconciler, nn types.NamespacedName) reconcile.Result {
			res, err := r.Reconcile(ctx, reconcile.Request{NamespacedName: nn})
			Expect(err).NotTo(HaveOccurred())
			return res
		}
		slowR, fastR := reconciler(held), reconciler(&stubRenderer{})
		once(slowR, slow)
		once(fastR, waiting)
		once(fastR, other)

		done := make(chan struct{})
		go func() {
			defer GinkgoRecover()
			defer close(done)
			once(slowR, slow)
		}()
		<-held.started
		defer func() {
			close(held.release)
			<-done
		}()

		start := time.Now()
		res := once(fastR, waiting)
		Expect(time.Since(start)).To(BeNumerically("<", 3*time.Second), "the worker is given back")
		Expect(res.RequeueAfter).To(BeNumerically(">", 0))

		By("another object is deleted meanwhile")
		var mi releasesv1alpha1.ModuleInstance
		Expect(k8sClient.Get(ctx, other, &mi)).To(Succeed())
		Expect(k8sClient.Delete(ctx, &mi)).To(Succeed())
		once(fastR, other)
		Expect(apierrors.IsNotFound(k8sClient.Get(ctx, other, &mi))).To(BeTrue())

		By("the wait lasts")
		Eventually(func() string {
			once(fastR, waiting)
			Expect(k8sClient.Get(ctx, waiting, &mi)).To(Succeed())
			ready := apimeta.FindStatusCondition(mi.Status.Conditions, status.ReadyCondition)
			if ready == nil {
				return ""
			}
			return ready.Message
		}, 15*time.Second, 500*time.Millisecond).Should(Equal(
			"Waiting for a render slot: ModuleInstance default/honest-slow is being rendered"))
		Expect(mi.Status.LastAttemptedAt).To(BeNil(), "waiting is no attempt")
	})
})

var _ = Describe("Objects the controller may not read", func() {
	ctx := context.Background()

	// account creates a ServiceAccount that may manage ConfigMaps in default,
	// and returns how to take its rights away.
	account := func(name string) func() {
		retryServiceAccount(ctx, name)
		return func() {
			Expect(k8sClient.Delete(ctx, &rbacv1.RoleBinding{
				ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: "default"},
			})).To(Succeed())
		}
	}
	instance := func(name string) (types.NamespacedName, func() reconcile.Result) {
		createSkipPlatform(ctx)
		nn := createPeriodicInstance(ctx, name)
		var mi releasesv1alpha1.ModuleInstance
		Expect(k8sClient.Get(ctx, nn, &mi)).To(Succeed())
		mi.Spec.ServiceAccountName = name
		Expect(k8sClient.Update(ctx, &mi)).To(Succeed())
		r := periodicReconciler(&callCountingRenderer{}, 30*time.Minute)
		r.RestConfig, r.APIReader = cfg, k8sClient
		return nn, func() reconcile.Result {
			res, err := r.Reconcile(ctx, reconcile.Request{NamespacedName: nn})
			Expect(err).NotTo(HaveOccurred())
			return res
		}
	}
	condition := func(nn types.NamespacedName, kind string) metav1.Condition {
		var mi releasesv1alpha1.ModuleInstance
		Expect(k8sClient.Get(ctx, nn, &mi)).To(Succeed())
		c := apimeta.FindStatusCondition(mi.Status.Conditions, kind)
		if c == nil {
			return metav1.Condition{}
		}
		return *c
	}

	It("ends Ready once the refusal is confirmed, and recovers", func() {
		const name = "honest-rights"
		revoke := account(name)
		nn, once := instance(name)
		once()
		once()
		Expect(condition(nn, status.ReadyCondition).Status).To(Equal(metav1.ConditionTrue))

		revoke()
		res := once()
		Expect(condition(nn, status.ReadyCondition).Status).To(Equal(metav1.ConditionTrue), "one refusal changes nothing")
		Expect(res.RequeueAfter).To(BeNumerically("<=", time.Minute))

		var mi releasesv1alpha1.ModuleInstance
		Expect(k8sClient.Get(ctx, nn, &mi)).To(Succeed())
		drift := apimeta.FindStatusCondition(mi.Status.Conditions, status.DriftedCondition)
		Expect(drift.Reason).To(Equal(status.DriftCheckForbiddenReason))
		drift.LastTransitionTime = metav1.NewTime(time.Now().Add(-time.Minute))
		Expect(k8sClient.Status().Update(ctx, &mi)).To(Succeed())

		once()
		ready := condition(nn, status.ReadyCondition)
		Expect(ready.Status).To(Equal(metav1.ConditionFalse))
		Expect(ready.Reason).To(Equal(status.ImpersonationFailedReason))
		Expect(ready.Message).To(ContainSubstring(name))
		Expect(ready.Message).To(ContainSubstring("spec.serviceAccountName"))
	})

	It("is not Ready at once when it never was judged", func() {
		const name = "honest-handover"
		revoke := account(name)
		nn, once := instance(name)
		once()
		once()
		revoke()
		// What a hand-over from the cli leaves: the digests and no verdict.
		var mi releasesv1alpha1.ModuleInstance
		Expect(k8sClient.Get(ctx, nn, &mi)).To(Succeed())
		mi.Status.Conditions = nil
		Expect(k8sClient.Status().Update(ctx, &mi)).To(Succeed())

		once()
		Expect(condition(nn, status.ReadyCondition).Status).To(Equal(metav1.ConditionFalse))
	})
})

var _ = Describe("A Platform that is deleted and created again", func() {
	BeforeEach(deleteAllClaims)
	AfterEach(deletePlatform)

	It("builds what the new object asks for", func() {
		k, reg := buildKernelOrSkip()
		r := newPlatformReconciler(platformstore.NewStore(), k, reg)
		platformWith := func(version string) *releasesv1alpha1.Platform {
			return &releasesv1alpha1.Platform{
				ObjectMeta: metav1.ObjectMeta{Name: platformSingletonName},
				Spec: releasesv1alpha1.PlatformSpec{
					Type:     "kubernetes",
					Registry: map[string]releasesv1alpha1.Subscription{testCatalogPath(): {Version: version}},
				},
			}
		}
		Expect(k8sClient.Create(ctx, platformWith(fixtures.CatalogVersion()))).To(Succeed())
		_, err := r.Reconcile(ctx, clusterRequest)
		Expect(err).NotTo(HaveOccurred())
		var first releasesv1alpha1.Platform
		Expect(k8sClient.Get(ctx, clusterRequest.NamespacedName, &first)).To(Succeed())
		Expect(readyCondition(&first).Status).To(Equal(metav1.ConditionTrue), readyCondition(&first).Message)

		// The reconciler sees only the new object.
		deletePlatform()
		Expect(k8sClient.Create(ctx, platformWith("4.99.0"))).To(Succeed())
		_, err = r.Reconcile(ctx, clusterRequest)
		Expect(err).NotTo(HaveOccurred())

		var second releasesv1alpha1.Platform
		Expect(k8sClient.Get(ctx, clusterRequest.NamespacedName, &second)).To(Succeed())
		ready := readyCondition(&second)
		Expect(ready.Reason).To(Equal(status.BuildFailedReason), ready.Message)
		Expect(second.Status.PackageIdentity).NotTo(Equal(first.Status.PackageIdentity))
	})
})
