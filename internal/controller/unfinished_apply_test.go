package controller

import (
	"context"
	"fmt"
	"time"

	fluxmeta "github.com/fluxcd/pkg/apis/meta"
	fluxssa "github.com/fluxcd/pkg/ssa"
	sourcev1 "github.com/fluxcd/source-controller/api/v1"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	corev1 "k8s.io/api/core/v1"
	rbacv1 "k8s.io/api/rbac/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	apimeta "k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/tools/events"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	"cuelang.org/go/cue/cuecontext"

	"github.com/open-platform-model/library/opm/k8s/labels"
	"github.com/open-platform-model/library/opm/kernel"

	releasesv1alpha1 "github.com/open-platform-model/opm-controller/api/v1alpha1"
	"github.com/open-platform-model/opm-controller/internal/apply"
	"github.com/open-platform-model/opm-controller/internal/render"
	opmsource "github.com/open-platform-model/opm-controller/internal/source"
	"github.com/open-platform-model/opm-controller/internal/status"
)

// stubObject is a rendered object of the stub identity, with body as the rest
// of its CUE.
func stubObject(apiVersion, kind, name, namespace, body string) *kernel.Compiled {
	ns := ""
	if namespace != "" {
		ns = fmt.Sprintf("namespace: %q", namespace)
	}
	v := cuecontext.New().CompileString(fmt.Sprintf(`{
	apiVersion: %q
	kind:       %q
	metadata: {
		name: %q
		%s
		labels: {
			%q: %q
			%q: %q
			%q: %q
		}
	}
	%s
}`, apiVersion, kind, name, ns,
		labels.ManagedBy, labels.ManagedByController,
		labels.ModuleInstanceNamespace, periodicNamespace,
		labels.ModuleInstanceUUID, stubRenderUUID,
		body))
	Expect(v.Err()).NotTo(HaveOccurred())
	return compiledObject(v, "test-module", "hello", "kubernetes#simple")
}

func clusterRoleResource(name, resource string) *kernel.Compiled {
	return stubObject("rbac.authorization.k8s.io/v1", "ClusterRole", name, "",
		fmt.Sprintf(`rules: [{apiGroups: [""], resources: [%q], verbs: ["get"]}]`, resource))
}

// lateService is a Service whose real apply fails although its dry run
// passed (halfwayManager). It is applied in a later stage than a ClusterRole,
// so the apply fails halfway.
func lateService(name string) *kernel.Compiled {
	return stubObject("v1", "Service", name, periodicNamespace, `spec: ports: [{port: 80}]`)
}

// halfwayManager applies everything but Services, whose real apply fails.
func halfwayManager() *fluxssa.ResourceManager {
	base, err := client.NewWithWatch(cfg, client.Options{})
	Expect(err).NotTo(HaveOccurred())
	return apply.NewResourceManager(interceptor.NewClient(base, interceptor.Funcs{
		Patch: func(ctx context.Context, c client.WithWatch, obj client.Object, p client.Patch, opts ...client.PatchOption) error {
			o := &client.PatchOptions{}
			o.ApplyOptions(opts)
			if len(o.DryRun) == 0 && obj.GetObjectKind().GroupVersionKind().Kind == "Service" {
				return fmt.Errorf("injected apply failure")
			}
			return c.Patch(ctx, obj, p, opts...)
		},
	}), "opm-controller")
}

func stubResultOf(resources ...*kernel.Compiled) *render.RenderResult {
	return &render.RenderResult{
		Resources:        resources,
		ModuleVersion:    stubModuleVersion,
		PlatformIdentity: stubPlatformIdentity,
		SkewPolicy:       stubSkewPolicy,
	}
}

var _ = Describe("An apply that did not succeed", func() {
	ctx := context.Background()

	reconcileOnce := func(r *ModuleInstanceReconciler, nn types.NamespacedName) {
		_, err := r.Reconcile(ctx, reconcile.Request{NamespacedName: nn})
		Expect(err).NotTo(HaveOccurred())
	}
	get := func(nn types.NamespacedName) *releasesv1alpha1.ModuleInstance {
		var mi releasesv1alpha1.ModuleInstance
		Expect(k8sClient.Get(ctx, nn, &mi)).To(Succeed())
		return &mi
	}
	instance := func(name string) types.NamespacedName {
		nn := createPeriodicInstance(ctx, name)
		mi := get(nn)
		mi.Spec.Prune = new(true)
		Expect(k8sClient.Update(ctx, mi)).To(Succeed())
		return nn
	}
	setMessage := func(nn types.NamespacedName, message string) {
		mi := get(nn)
		mi.Spec.Values.Raw = []byte(fmt.Sprintf(`{"message": %q}`, message))
		Expect(k8sClient.Update(ctx, mi)).To(Succeed())
	}
	roleResources := func(name string) []string {
		var role rbacv1.ClusterRole
		Expect(k8sClient.Get(ctx, client.ObjectKey{Name: name}, &role)).To(Succeed())
		return role.Rules[0].Resources
	}
	removeRole := func(name string) {
		DeferCleanup(func() {
			Expect(client.IgnoreNotFound(k8sClient.Delete(ctx, &rbacv1.ClusterRole{
				ObjectMeta: metav1.ObjectMeta{Name: name},
			}))).To(Succeed())
		})
	}
	names := func(inv *releasesv1alpha1.Inventory) []string {
		var out []string
		if inv != nil {
			for _, e := range inv.Entries {
				out = append(out, e.Kind+"/"+e.Name)
			}
		}
		return out
	}

	It("applies the whole render again after a rollback and prunes what the failed version added", func() {
		const role, extra = "unfinished-rollback", "unfinished-rollback-extra"
		removeRole(role)
		removeRole(extra)
		nn := instance("unfinished-rollback-mi")
		good := func() *render.RenderResult {
			return stubResultOf(clusterRoleResource(role, "pods"), configMapResource("test-module", "hello"))
		}
		renderer := &callCountingRenderer{}
		renderer.result = good()
		r := periodicReconciler(renderer, 30*time.Minute)
		r.ResourceManager = halfwayManager()
		createSkipPlatform(ctx)

		reconcileOnce(r, nn) // finalizer
		reconcileOnce(r, nn) // apply
		Expect(get(nn).Status.ApplyStartedAt).To(BeNil())

		setMessage(nn, "bad")
		renderer.result = stubResultOf(clusterRoleResource(role, "secrets"), clusterRoleResource(extra, "secrets"),
			configMapResource("test-module", "bad"), lateService("unfinished-rollback-svc"))
		reconcileOnce(r, nn)
		failed := get(nn)
		Expect(apimeta.IsStatusConditionFalse(failed.Status.Conditions, status.ReadyCondition)).To(BeTrue())
		Expect(failed.Status.ApplyStartedAt).NotTo(BeNil())
		Expect(roleResources(role)).To(Equal([]string{"secrets"}), "the apply ended halfway")
		Expect(names(failed.Status.Inventory)).To(ConsistOf(
			"ClusterRole/"+role, "ClusterRole/"+extra, "ConfigMap/test-module"),
			"what exists is listed, the refused Service is not")

		setMessage(nn, "hello")
		renderer.result = good()
		reconcileOnce(r, nn)

		Expect(roleResources(role)).To(Equal([]string{"pods"}))
		expectGone(client.ObjectKey{Name: extra}, &rbacv1.ClusterRole{})
		after := get(nn)
		Expect(after.Status.ApplyStartedAt).To(BeNil())
		Expect(names(after.Status.Inventory)).To(ConsistOf("ClusterRole/"+role, "ConfigMap/test-module"))
		Expect(apimeta.IsStatusConditionTrue(after.Status.Conditions, status.ReadyCondition)).To(BeTrue())
	})

	It("deletes what a failed first install created", func() {
		const role = "unfinished-first"
		removeRole(role)
		nn := instance("unfinished-first-mi")
		renderer := &callCountingRenderer{}
		renderer.result = stubResultOf(clusterRoleResource(role, "pods"), lateService("unfinished-first-svc"))
		r := periodicReconciler(renderer, 0)
		r.ResourceManager = halfwayManager()

		reconcileOnce(r, nn) // finalizer
		reconcileOnce(r, nn) // fails halfway
		Expect(names(get(nn).Status.Inventory)).To(ConsistOf("ClusterRole/" + role))

		Expect(k8sClient.Delete(ctx, get(nn))).To(Succeed())
		Eventually(func() bool {
			reconcileOnce(r, nn)
			return apierrors.IsNotFound(k8sClient.Get(ctx, nn, &releasesv1alpha1.ModuleInstance{}))
		}, 20*time.Second, 100*time.Millisecond).Should(BeTrue())
		expectGone(client.ObjectKey{Name: role}, &rbacv1.ClusterRole{})
	})

	It("stores the record before the first write", func() {
		nn := instance("unfinished-record-mi")
		var atFirstWrite *releasesv1alpha1.ModuleInstanceStatus
		base, err := client.NewWithWatch(cfg, client.Options{})
		Expect(err).NotTo(HaveOccurred())
		watched := interceptor.NewClient(base, interceptor.Funcs{
			Patch: func(ctx context.Context, c client.WithWatch, obj client.Object, patch client.Patch, opts ...client.PatchOption) error {
				o := &client.PatchOptions{}
				o.ApplyOptions(opts)
				if u, ok := obj.(*unstructured.Unstructured); ok && u.GetKind() == kindOfConfigMap && atFirstWrite == nil &&
					len(o.DryRun) == 0 {
					atFirstWrite = &get(nn).Status
				}
				return c.Patch(ctx, obj, patch, opts...)
			},
		})
		renderer := &callCountingRenderer{}
		r := periodicReconciler(renderer, 0)
		r.ResourceManager = apply.NewResourceManager(watched, "opm-controller")

		reconcileOnce(r, nn) // finalizer
		reconcileOnce(r, nn) // apply
		Expect(atFirstWrite).NotTo(BeNil())
		Expect(atFirstWrite.ApplyStartedAt).NotTo(BeNil())
		Expect(names(atFirstWrite.Inventory)).To(ConsistOf("ConfigMap/test-module"))
	})

	// editConfigMap changes the applied ConfigMap by hand, and returns its
	// message.
	editConfigMap := func() {
		var cm corev1.ConfigMap
		Expect(k8sClient.Get(ctx, types.NamespacedName{Name: "test-module", Namespace: periodicNamespace}, &cm)).To(Succeed())
		cm.Data["message"] = "half-written"
		Expect(k8sClient.Update(ctx, &cm)).To(Succeed())
	}
	message := func() string {
		var cm corev1.ConfigMap
		Expect(k8sClient.Get(ctx, types.NamespacedName{Name: "test-module", Namespace: periodicNamespace}, &cm)).To(Succeed())
		return cm.Data["message"]
	}

	// A controller killed during an apply leaves the record and a Ready that
	// was never updated.
	DescribeTable("never ends in a NoOp while the status says so",
		func(name string, leave func(*releasesv1alpha1.ModuleInstanceStatus)) {
			createSkipPlatform(ctx)
			nn := instance(name)
			r := periodicReconciler(&callCountingRenderer{}, 30*time.Minute)
			reconcileOnce(r, nn)
			reconcileOnce(r, nn)
			editConfigMap()
			mi := get(nn)
			leave(&mi.Status)
			Expect(k8sClient.Status().Update(ctx, mi)).To(Succeed())

			reconcileOnce(r, nn)
			Expect(message()).To(Equal("hello"))
			Expect(get(nn).Status.ApplyStartedAt).To(BeNil())
			Expect(get(nn).Status.History).To(HaveLen(2))

			reconcileOnce(r, nn)
			Expect(get(nn).Status.History).To(HaveLen(2), "it applies once")
		},
		Entry("an apply started", "unfinished-killed-mi", func(s *releasesv1alpha1.ModuleInstanceStatus) {
			now := metav1.Now()
			s.ApplyStartedAt = &now
		}),
		Entry("an older controller recorded a failed apply", "unfinished-older-mi", func(s *releasesv1alpha1.ModuleInstanceStatus) {
			s.FailureCounters = &releasesv1alpha1.FailureCounters{Apply: 1}
			s.LastAttemptedRenderDigest = "sha256:another"
		}),
	)

	It("does not take an entry of an unfinished apply as proof over an object nobody of OPM made", func() {
		nn := instance("unfinished-foreign-mi")
		renderer := &callCountingRenderer{}
		r := periodicReconciler(renderer, 0)
		reconcileOnce(r, nn)
		reconcileOnce(r, nn)

		var cm corev1.ConfigMap
		Expect(k8sClient.Get(ctx, types.NamespacedName{Name: "test-module", Namespace: periodicNamespace}, &cm)).To(Succeed())
		Expect(k8sClient.Delete(ctx, &cm)).To(Succeed())
		Expect(k8sClient.Create(ctx, &corev1.ConfigMap{
			ObjectMeta: metav1.ObjectMeta{Name: "test-module", Namespace: periodicNamespace},
			Data:       map[string]string{"message": "someone else's"},
		})).To(Succeed())
		mi := get(nn)
		now := metav1.Now()
		mi.Status.ApplyStartedAt = &now
		Expect(k8sClient.Status().Update(ctx, mi)).To(Succeed())

		reconcileOnce(r, nn)
		Expect(message()).To(Equal("someone else's"))
		ready := apimeta.FindStatusCondition(get(nn).Status.Conditions, status.ReadyCondition)
		Expect(ready.Reason).To(Equal(status.ApplyRefusedReason))
	})

	It("applies a ModulePackage again after its source went back", func() {
		const name, role, extra = "unfinished-pkg", "unfinished-pkg", "unfinished-pkg-extra"
		removeRole(role)
		removeRole(extra)
		src := &sourcev1.OCIRepository{
			ObjectMeta: metav1.ObjectMeta{Name: name + "-src", Namespace: periodicNamespace},
			Spec:       sourcev1.OCIRepositorySpec{URL: "oci://example.com/repo", Interval: metav1.Duration{Duration: time.Minute}},
		}
		Expect(k8sClient.Create(ctx, src)).To(Succeed())
		publish := func(digest string) {
			Expect(k8sClient.Get(ctx, client.ObjectKeyFromObject(src), src)).To(Succeed())
			src.Status.Conditions = []metav1.Condition{{Type: fluxmeta.ReadyCondition, Status: metav1.ConditionTrue,
				Reason: "Succeeded", Message: "ready", LastTransitionTime: metav1.Now()}}
			src.Status.Artifact = &fluxmeta.Artifact{URL: "http://source-controller/a.tar.gz", Revision: "main@" + digest,
				Digest: digest, Path: "a", LastUpdateTime: metav1.Now()}
			Expect(k8sClient.Status().Update(ctx, src)).To(Succeed())
		}
		pkg := &releasesv1alpha1.ModulePackage{
			ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: periodicNamespace},
			Spec: releasesv1alpha1.ModulePackageSpec{
				SourceRef: releasesv1alpha1.SourceReference{Kind: opmsource.SourceKindOCIRepository, Name: src.Name},
				Path:      "app", Interval: metav1.Duration{Duration: time.Minute}, Prune: new(true),
			},
		}
		Expect(k8sClient.Create(ctx, pkg)).To(Succeed())
		renderer := &stubPackageRenderer{}
		r := &ModulePackageReconciler{
			Client: k8sClient, Scheme: k8sClient.Scheme(),
			ResourceManager: halfwayManager(),
			EventRecorder:   events.NewFakeRecorder(100),
			Fetcher:         &stubFetcher{pathInArtifact: "app"}, Renderer: renderer,
		}
		nn := client.ObjectKeyFromObject(pkg)
		once := func() {
			_, err := r.Reconcile(ctx, reconcile.Request{NamespacedName: nn})
			Expect(err).NotTo(HaveOccurred())
		}

		publish("sha256:good")
		renderer.result = stubResultOf(clusterRoleResource(role, "pods"))
		once()
		once()

		publish("sha256:bad")
		renderer.result = stubResultOf(clusterRoleResource(role, "secrets"), clusterRoleResource(extra, "secrets"),
			lateService("unfinished-pkg-svc"))
		once()
		var got releasesv1alpha1.ModulePackage
		Expect(k8sClient.Get(ctx, nn, &got)).To(Succeed())
		Expect(got.Status.ApplyStartedAt).NotTo(BeNil())
		Expect(names(got.Status.Inventory)).To(ConsistOf("ClusterRole/"+role, "ClusterRole/"+extra))

		publish("sha256:good")
		renderer.result = stubResultOf(clusterRoleResource(role, "pods"))
		once()
		Expect(roleResources(role)).To(Equal([]string{"pods"}))
		expectGone(client.ObjectKey{Name: extra}, &rbacv1.ClusterRole{})
		got = releasesv1alpha1.ModulePackage{}
		Expect(k8sClient.Get(ctx, nn, &got)).To(Succeed())
		Expect(got.Status.ApplyStartedAt).To(BeNil())

		Expect(k8sClient.Delete(ctx, &got)).To(Succeed())
		Eventually(func() bool {
			once()
			return apierrors.IsNotFound(k8sClient.Get(ctx, nn, &releasesv1alpha1.ModulePackage{}))
		}, 20*time.Second, 100*time.Millisecond).Should(BeTrue())
		Expect(k8sClient.Delete(ctx, src)).To(Succeed())
	})
})
