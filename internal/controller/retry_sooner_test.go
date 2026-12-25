package controller

import (
	"context"
	"time"

	fluxmeta "github.com/fluxcd/pkg/apis/meta"
	sourcev1 "github.com/fluxcd/source-controller/api/v1"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	corev1 "k8s.io/api/core/v1"
	rbacv1 "k8s.io/api/rbac/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	apimeta "k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/kubernetes/scheme"
	"k8s.io/client-go/tools/events"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/event"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	releasesv1alpha1 "github.com/open-platform-model/opm-controller/api/v1alpha1"
	"github.com/open-platform-model/opm-controller/internal/apply"
	platformstore "github.com/open-platform-model/opm-controller/internal/platform"
	"github.com/open-platform-model/opm-controller/internal/providerclaim"
	opmreconcile "github.com/open-platform-model/opm-controller/internal/reconcile"
	"github.com/open-platform-model/opm-controller/internal/render"
	opmsource "github.com/open-platform-model/opm-controller/internal/source"
	"github.com/open-platform-model/opm-controller/internal/status"
)

// setReadyArtifact marks the source Ready with an artifact of the digest.
func setReadyArtifact(ctx context.Context, src *sourcev1.OCIRepository, digest string) {
	GinkgoHelper()
	Eventually(func() error {
		var latest sourcev1.OCIRepository
		if err := k8sClient.Get(ctx, client.ObjectKeyFromObject(src), &latest); err != nil {
			return err
		}
		latest.Status.Conditions = []metav1.Condition{{
			Type: fluxmeta.ReadyCondition, Status: metav1.ConditionTrue,
			Reason: "Succeeded", Message: "ready", LastTransitionTime: metav1.Now(),
		}}
		latest.Status.Artifact = &fluxmeta.Artifact{
			URL: "http://source-controller/artifact.tar.gz", Revision: "main@" + digest, Digest: digest,
			Path: "ocirepository/default/" + src.Name + "/a.tar.gz", LastUpdateTime: metav1.Now(),
		}
		return k8sClient.Status().Update(ctx, &latest)
	}, 5*time.Second, 100*time.Millisecond).Should(Succeed())
}

// saReadFails answers the read of a ServiceAccount with a server error, as a
// short outage of the API server does.
type saReadFails struct{ client.Reader }

func (r saReadFails) Get(
	ctx context.Context, key client.ObjectKey, obj client.Object, opts ...client.GetOption,
) error {
	if _, ok := obj.(*corev1.ServiceAccount); ok {
		return apierrors.NewServiceUnavailable("try again")
	}
	return r.Reader.Get(ctx, key, obj, opts...)
}

// retryServiceAccount creates a ServiceAccount that may manage ConfigMaps in
// default and removes it with its binding after the spec.
func retryServiceAccount(ctx context.Context, name string) {
	GinkgoHelper()
	sa := &corev1.ServiceAccount{ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: "default"}}
	role := &rbacv1.Role{
		ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: "default"},
		Rules: []rbacv1.PolicyRule{{
			APIGroups: []string{""}, Resources: []string{"configmaps"},
			Verbs: []string{"get", "list", "watch", "create", "update", "patch", "delete"},
		}},
	}
	binding := &rbacv1.RoleBinding{
		ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: "default"},
		RoleRef:    rbacv1.RoleRef{APIGroup: rbacv1.GroupName, Kind: "Role", Name: name},
		Subjects:   []rbacv1.Subject{{Kind: rbacv1.ServiceAccountKind, Name: name, Namespace: "default"}},
	}
	for _, obj := range []client.Object{sa, role, binding} {
		Expect(k8sClient.Create(ctx, obj)).To(Succeed())
		DeferCleanup(func() { Expect(client.IgnoreNotFound(k8sClient.Delete(ctx, obj))).To(Succeed()) })
	}
}

var _ = Describe("An instance whose ServiceAccount does not exist", func() {
	ready := func(obj interface{ GetConditions() []metav1.Condition }) *metav1.Condition {
		return apimeta.FindStatusCondition(obj.GetConditions(), status.ReadyCondition)
	}

	instance := func(ctx context.Context, name string, drift time.Duration) (
		*ModuleInstanceReconciler, *callCountingRenderer, types.NamespacedName,
	) {
		GinkgoHelper()
		createSkipPlatform(ctx)
		retryServiceAccount(ctx, name)
		mi := &releasesv1alpha1.ModuleInstance{
			ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: "default"},
			Spec: releasesv1alpha1.ModuleInstanceSpec{
				Module:             releasesv1alpha1.ModuleReference{Path: "opmodel.dev/test/module", Version: "v0.1.0"},
				ServiceAccountName: name,
			},
		}
		Expect(k8sClient.Create(ctx, mi)).To(Succeed())
		DeferCleanup(func() {
			Expect(client.IgnoreNotFound(k8sClient.Delete(ctx, &corev1.ConfigMap{
				ObjectMeta: metav1.ObjectMeta{Name: "test-module", Namespace: "default"},
			}))).To(Succeed())
			Expect(client.IgnoreNotFound(k8sClient.Delete(ctx, mi))).To(Succeed())
		})
		renderer := &callCountingRenderer{}
		r := &ModuleInstanceReconciler{
			Client:              k8sClient,
			APIReader:           k8sClient,
			RestConfig:          cfg,
			Scheme:              k8sClient.Scheme(),
			ResourceManager:     apply.NewResourceManager(k8sClient, "opm-controller"),
			EventRecorder:       events.NewFakeRecorder(100),
			Renderer:            renderer,
			ControllerVersion:   testControllerVersion,
			LibraryVersion:      testLibraryVersion,
			DriftRenderInterval: drift,
		}
		nn := types.NamespacedName{Name: name, Namespace: "default"}
		for range 2 { // finalizer, then apply
			_, err := r.Reconcile(ctx, reconcile.Request{NamespacedName: nn})
			Expect(err).NotTo(HaveOccurred())
		}
		return r, renderer, nn
	}

	again := func(ctx context.Context, r *ModuleInstanceReconciler, nn types.NamespacedName) *releasesv1alpha1.ModuleInstance {
		GinkgoHelper()
		_, err := r.Reconcile(ctx, reconcile.Request{NamespacedName: nn})
		Expect(err).NotTo(HaveOccurred())
		var mi releasesv1alpha1.ModuleInstance
		Expect(k8sClient.Get(ctx, nn, &mi)).To(Succeed())
		return &mi
	}

	for _, row := range []struct {
		name, how string
		drift     time.Duration
	}{
		{"sa-gone-render", "when it renders and nothing changed", 0},
		{"sa-gone-skip", "when the render would be skipped", 30 * time.Minute},
	} {
		It("is not Ready, "+row.how+", and recovers when it returns", func() {
			ctx := context.Background()
			r, _, nn := instance(ctx, row.name, row.drift)
			Expect(ready(again(ctx, r, nn)).Status).To(Equal(metav1.ConditionTrue))
			sa := &corev1.ServiceAccount{ObjectMeta: metav1.ObjectMeta{Name: row.name, Namespace: "default"}}
			Expect(k8sClient.Delete(ctx, sa)).To(Succeed())

			mi := again(ctx, r, nn)

			Expect(ready(mi).Status).To(Equal(metav1.ConditionFalse))
			Expect(ready(mi).Reason).To(Equal(status.ImpersonationFailedReason))
			Expect(mi.Status.NextRetryAt).NotTo(BeNil())

			Expect(k8sClient.Create(ctx, &corev1.ServiceAccount{
				ObjectMeta: metav1.ObjectMeta{Name: row.name, Namespace: "default"},
			})).To(Succeed())
			Expect(ready(again(ctx, r, nn)).Status).To(Equal(metav1.ConditionTrue))
		})
	}

	It("stays Ready when the ServiceAccount only cannot be read for a moment", func() {
		ctx := context.Background()
		for name, drift := range map[string]time.Duration{"sa-outage-render": 0, "sa-outage-skip": 30 * time.Minute} {
			r, _, nn := instance(ctx, name, drift)
			r.APIReader = saReadFails{k8sClient}
			Expect(ready(again(ctx, r, nn)).Status).To(Equal(metav1.ConditionTrue), name)
			deletePlatform()
			// The next instance renders the same stub identity.
			removeWorkloadObjects()
		}
	})

	It("is not Ready for a package whose render would be skipped", func() {
		ctx := context.Background()
		createSkipPlatform(ctx)
		const name = "sa-gone-pkg"
		retryServiceAccount(ctx, name)
		src := &sourcev1.OCIRepository{
			ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: "default"},
			Spec:       sourcev1.OCIRepositorySpec{URL: "oci://example.com/repo", Interval: metav1.Duration{Duration: time.Minute}},
		}
		Expect(k8sClient.Create(ctx, src)).To(Succeed())
		setReadyArtifact(ctx, src, "sha256:sa")
		pkg := &releasesv1alpha1.ModulePackage{
			ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: "default"},
			Spec: releasesv1alpha1.ModulePackageSpec{
				SourceRef:          releasesv1alpha1.SourceReference{Kind: opmsource.SourceKindOCIRepository, Name: name},
				Path:               "releases/app",
				Interval:           metav1.Duration{Duration: time.Minute},
				ServiceAccountName: name,
			},
		}
		Expect(k8sClient.Create(ctx, pkg)).To(Succeed())
		DeferCleanup(func() {
			Expect(client.IgnoreNotFound(k8sClient.Delete(ctx, &corev1.ConfigMap{
				ObjectMeta: metav1.ObjectMeta{Name: "test-module", Namespace: "default"},
			}))).To(Succeed())
			Expect(client.IgnoreNotFound(k8sClient.Delete(ctx, pkg))).To(Succeed())
			Expect(client.IgnoreNotFound(k8sClient.Delete(ctx, src))).To(Succeed())
		})
		r := &ModulePackageReconciler{
			Client:              k8sClient,
			APIReader:           k8sClient,
			RestConfig:          cfg,
			Scheme:              k8sClient.Scheme(),
			ResourceManager:     apply.NewResourceManager(k8sClient, "opm-controller"),
			EventRecorder:       events.NewFakeRecorder(100),
			Fetcher:             &stubFetcher{pathInArtifact: "releases/app"},
			Renderer:            &stubPackageRenderer{result: stubRenderResult("default", nil)},
			ControllerVersion:   testControllerVersion,
			LibraryVersion:      testLibraryVersion,
			DriftRenderInterval: 30 * time.Minute,
		}
		req := reconcile.Request{NamespacedName: client.ObjectKeyFromObject(pkg)}
		for range 2 {
			_, err := r.Reconcile(ctx, req)
			Expect(err).NotTo(HaveOccurred())
		}
		var got releasesv1alpha1.ModulePackage
		Expect(k8sClient.Get(ctx, req.NamespacedName, &got)).To(Succeed())
		Expect(ready(&got).Status).To(Equal(metav1.ConditionTrue))
		Expect(k8sClient.Delete(ctx, &corev1.ServiceAccount{
			ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: "default"},
		})).To(Succeed())

		_, err := r.Reconcile(ctx, req)

		Expect(err).NotTo(HaveOccurred())
		Expect(k8sClient.Get(ctx, req.NamespacedName, &got)).To(Succeed())
		Expect(ready(&got).Status).To(Equal(metav1.ConditionFalse))
		Expect(ready(&got).Reason).To(Equal(status.ImpersonationFailedReason))
	})

	It("renders at once on a reconcile request, and only once for each value", func() {
		ctx := context.Background()
		r, renderer, nn := instance(ctx, "requested-mi", 30*time.Minute)
		calls := renderer.calls.Load()
		again(ctx, r, nn)
		Expect(renderer.calls.Load()).To(Equal(calls), "unchanged inputs skip the render")

		var mi releasesv1alpha1.ModuleInstance
		Expect(k8sClient.Get(ctx, nn, &mi)).To(Succeed())
		mi.Annotations = map[string]string{releasesv1alpha1.AnnotationReconcileRequestedAt: "one"}
		Expect(k8sClient.Update(ctx, &mi)).To(Succeed())

		Expect(again(ctx, r, nn).Status.LastHandledReconcileAt).To(Equal("one"))
		Expect(renderer.calls.Load()).To(Equal(calls + 1))
		again(ctx, r, nn)
		Expect(renderer.calls.Load()).To(Equal(calls+1), "a handled request renders nothing again")
	})
})

var _ = Describe("A reconcile request annotation", func() {
	const key = releasesv1alpha1.AnnotationReconcileRequestedAt
	annotated := func(value string) client.Object {
		return wakeInstance(false, withAnnotation(key, value))
	}

	It("passes a new value and nothing else", func() {
		p := reconcileRequested()
		Expect(p.Update(event.UpdateEvent{ObjectOld: wakeInstance(false), ObjectNew: annotated("a")})).To(BeTrue())
		Expect(p.Update(event.UpdateEvent{ObjectOld: annotated("a"), ObjectNew: annotated("b")})).To(BeTrue())
		Expect(p.Update(event.UpdateEvent{ObjectOld: annotated("a"), ObjectNew: annotated("a")})).To(BeFalse())
		Expect(p.Update(event.UpdateEvent{ObjectOld: annotated("a"), ObjectNew: wakeInstance(false)})).To(BeFalse())
		Expect(p.Create(event.CreateEvent{Object: annotated("a")})).To(BeFalse())
		Expect(p.Delete(event.DeleteEvent{Object: annotated("a")})).To(BeFalse())
		Expect(p.Generic(event.GenericEvent{Object: annotated("a")})).To(BeFalse())
	})
})

var _ = Describe("Waiting for the platform", func() {
	waiting := func(reason string) []metav1.Condition {
		return []metav1.Condition{{Type: status.ReadyCondition, Status: metav1.ConditionFalse, Reason: reason}}
	}

	It("enqueues only the instances and packages that wait for it", func() {
		instances := []*releasesv1alpha1.ModuleInstance{
			wakeInstance(false), wakeInstance(false), wakeInstance(false),
		}
		for i, name := range []string{"waits", "failed", "ready"} {
			instances[i].Name = name
		}
		instances[0].Status.Conditions = waiting(status.PlatformNotReadyReason)
		instances[1].Status.Conditions = waiting(status.RenderFailedReason)
		pkg := &releasesv1alpha1.ModulePackage{
			ObjectMeta: metav1.ObjectMeta{Name: "pkg", Namespace: wakeNamespace},
			Status:     releasesv1alpha1.ModulePackageStatus{Conditions: waiting(status.PlatformNotReadyReason)},
		}
		c := fake.NewClientBuilder().WithScheme(scheme.Scheme).
			WithObjects(instances[0], instances[1], instances[2], pkg).Build()

		Expect((&ModuleInstanceReconciler{Client: c}).waitingForPlatform(context.Background())).To(ConsistOf(
			reconcile.Request{NamespacedName: types.NamespacedName{Namespace: wakeNamespace, Name: "waits"}}))
		Expect((&ModulePackageReconciler{Client: c}).waitingForPlatform(context.Background())).To(ConsistOf(
			reconcile.Request{NamespacedName: types.NamespacedName{Namespace: wakeNamespace, Name: "pkg"}}))
	})

	It("retries soon when the platform was built while the render found none", func() {
		ctx := context.Background()
		const name = "raced-platform"
		mi := &releasesv1alpha1.ModuleInstance{
			ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: "default"},
			Spec: releasesv1alpha1.ModuleInstanceSpec{
				Module: releasesv1alpha1.ModuleReference{Path: "opmodel.dev/test/module", Version: "v0.1.0"},
			},
		}
		Expect(k8sClient.Create(ctx, mi)).To(Succeed())
		DeferCleanup(func() {
			Expect(k8sClient.Get(ctx, client.ObjectKeyFromObject(mi), mi)).To(Succeed())
			mi.Finalizers = nil
			Expect(k8sClient.Update(ctx, mi)).To(Succeed())
			Expect(k8sClient.Delete(ctx, mi)).To(Succeed())
		})
		store := platformstore.NewStore()
		store.SetGenerated(platformstore.Generated{})
		r := &ModuleInstanceReconciler{
			Client:          k8sClient,
			Scheme:          k8sClient.Scheme(),
			ResourceManager: apply.NewResourceManager(k8sClient, "opm-controller"),
			EventRecorder:   events.NewFakeRecorder(100),
			Renderer:        &stubRenderer{err: render.ErrPlatformNotReady},
			ClaimSources:    providerclaim.Sources{Store: store},
		}
		req := reconcile.Request{NamespacedName: client.ObjectKeyFromObject(mi)}
		_, err := r.Reconcile(ctx, req)
		Expect(err).NotTo(HaveOccurred())
		Expect(k8sClient.Get(ctx, req.NamespacedName, mi)).To(Succeed())
		mi.Status.FailureCounters = &releasesv1alpha1.FailureCounters{Reconcile: 9}
		Expect(k8sClient.Status().Update(ctx, mi)).To(Succeed())

		res, err := r.Reconcile(ctx, req)

		Expect(err).NotTo(HaveOccurred())
		Expect(res.RequeueAfter).To(Equal(opmreconcile.BackoffBaseDelay))
	})
})
