package controller

import (
	"context"
	"fmt"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	rbacv1 "k8s.io/api/rbac/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	apimeta "k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	"github.com/open-platform-model/library/opm/k8s/labels"
	"github.com/open-platform-model/library/opm/kernel"

	releasesv1alpha1 "github.com/open-platform-model/opm-controller/api/v1alpha1"
	"github.com/open-platform-model/opm-controller/internal/apply"
	"github.com/open-platform-model/opm-controller/internal/status"
)

var _ = Describe("What an unfinished apply must not touch", func() {
	ctx := context.Background()
	const ns = periodicNamespace

	get := func(nn types.NamespacedName) *releasesv1alpha1.ModuleInstance {
		var mi releasesv1alpha1.ModuleInstance
		Expect(k8sClient.Get(ctx, nn, &mi)).To(Succeed())
		return &mi
	}
	var applyThrough *ModuleInstanceReconciler
	use := func(c client.Client) { applyThrough.ResourceManager = apply.NewResourceManager(c, "opm-controller") }
	instance := func(name string, render ...*kernel.Compiled) (types.NamespacedName, func(...*kernel.Compiled), func()) {
		nn := createPeriodicInstance(ctx, name)
		mi := get(nn)
		mi.Spec.Prune = new(true)
		Expect(k8sClient.Update(ctx, mi)).To(Succeed())
		renderer := &callCountingRenderer{}
		renderer.result = stubResultOf(render...)
		r := periodicReconciler(renderer, 0)
		applyThrough = r
		return nn, func(next ...*kernel.Compiled) { renderer.result = stubResultOf(next...) }, func() {
			_, err := r.Reconcile(ctx, reconcile.Request{NamespacedName: nn})
			Expect(err).NotTo(HaveOccurred())
		}
	}
	cm := func(message string) *kernel.Compiled { return configMapResource("test-module", message) }

	It("never deletes an object that was handed over, also after a refused first attempt", func() {
		const svc = "review-adopted"
		live := &corev1.Service{
			ObjectMeta: metav1.ObjectMeta{Name: svc, Namespace: ns,
				Annotations: map[string]string{labels.AnnotationAdopt: stubRenderUUID},
				Labels:      map[string]string{labels.ManagedBy: labels.ManagedByController}},
			Spec: corev1.ServiceSpec{ClusterIP: "10.0.0.221", Ports: []corev1.ServicePort{{Port: 80}}},
		}
		Expect(k8sClient.Create(ctx, live)).To(Succeed())
		DeferCleanup(func() { Expect(client.IgnoreNotFound(k8sClient.Delete(ctx, live))).To(Succeed()) })
		rendered := stubObject("v1", "Service", svc, ns, `spec: {clusterIP: "10.0.0.222", ports: [{port: 80}]}`)
		nn, set, once := instance("review-adopted-mi", rendered)
		mi := get(nn)
		mi.Spec.Rollout = &releasesv1alpha1.RolloutSpec{ForceConflicts: true}
		Expect(k8sClient.Update(ctx, mi)).To(Succeed())

		once()
		for range 3 {
			set(stubObject("v1", "Service", svc, ns, `spec: {clusterIP: "10.0.0.222", ports: [{port: 80}]}`))
			once()
		}
		var after corev1.Service
		Expect(k8sClient.Get(ctx, client.ObjectKeyFromObject(live), &after)).To(Succeed())
		Expect(after.UID).To(Equal(live.UID))
	})

	jobGone := func(name string) bool {
		err := k8sClient.Get(ctx, types.NamespacedName{Name: name, Namespace: ns}, &batchv1.Job{})
		if err != nil {
			Expect(apierrors.IsNotFound(err)).To(BeTrue())
		}
		return err != nil
	}
	removeJob := func(name string) {
		Expect(k8sClient.Delete(ctx, &batchv1.Job{ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: ns}},
			client.PropagationPolicy(metav1.DeletePropagationBackground))).To(Succeed())
		Eventually(func() bool { return jobGone(name) }, 5*time.Second, 50*time.Millisecond).Should(BeTrue())
	}
	cleanJob := func(name string) {
		DeferCleanup(func() {
			Expect(client.IgnoreNotFound(k8sClient.Delete(ctx, &batchv1.Job{ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: ns}},
				client.PropagationPolicy(metav1.DeletePropagationBackground)))).To(Succeed())
		})
	}

	It("does not run a finished task again on a rollback, and runs a changed one", func() {
		const job = "review-task"
		cleanJob(job)
		good := func() []*kernel.Compiled { return []*kernel.Compiled{cm("hello"), jobResource(job, true)} }
		nn, set, once := instance("review-task-mi", good()...)
		applyThrough.ResourceManager = halfwayManager()
		once()
		once()
		Expect(get(nn).Status.Tasks).To(HaveLen(1))
		recorded := get(nn).Status.Tasks[0]
		removeJob(job)

		set(cm("bad"), jobResource(job, true), lateService("review-task-svc"))
		once()
		Expect(get(nn).Status.ApplyStartedAt).NotTo(BeNil())
		Expect(jobGone(job)).To(BeTrue(), "the unchanged task is not run by the failed version")

		set(good()...)
		once()
		Expect(get(nn).Status.ApplyStartedAt).To(BeNil())
		Expect(jobGone(job)).To(BeTrue(), "nor by the rollback")
		Expect(get(nn).Status.Tasks).To(ConsistOf(recorded))

		// A changed task runs.
		set(cm("hello"), stubObject("batch/v1", "Job", job, ns,
			`spec: {ttlSecondsAfterFinished: 100, template: spec: {restartPolicy: "Never", containers: [{name: "run", image: "busybox:2"}]}}`))
		once()
		Expect(jobGone(job)).To(BeFalse())
		Expect(get(nn).Status.Tasks[0].Digest).NotTo(Equal(recorded.Digest))
	})

	DescribeTable("does not run a finished task again",
		func(name string, leave func(*releasesv1alpha1.ModuleInstanceStatus)) {
			job := name + "-job"
			cleanJob(job)
			render := func() []*kernel.Compiled { return []*kernel.Compiled{cm("hello"), jobResource(job, true)} }
			nn, set, once := instance(name, render()...)
			once()
			once()
			removeJob(job)
			mi := get(nn)
			leave(&mi.Status)
			Expect(k8sClient.Status().Update(ctx, mi)).To(Succeed())
			for range 2 {
				set(render()...)
				once()
				Expect(jobGone(job)).To(BeTrue())
			}
		},
		Entry("after an upgrade with a failure counter that still stands", "review-counters",
			func(s *releasesv1alpha1.ModuleInstanceStatus) {
				s.Tasks = nil
				s.FailureCounters = &releasesv1alpha1.FailureCounters{Apply: 1}
				s.LastAttemptedRenderDigest = "sha256:another"
			}),
		Entry("after a hand-over that leaves no record and no source digests", "review-handover",
			func(s *releasesv1alpha1.ModuleInstanceStatus) {
				s.Tasks = nil
				s.LastAppliedSourceDigest, s.LastAppliedConfigDigest = "", ""
			}),
	)

	It("does not run a finished task again after a refused restore", func() {
		const job = "review-restore-job"
		cleanJob(job)
		render := func() []*kernel.Compiled { return []*kernel.Compiled{cm("hello"), jobResource(job, true)} }
		var refusing client.WithWatch
		nn, set, once := instance("review-restore-mi", render()...)
		once()
		once()
		removeJob(job)
		var live corev1.ConfigMap
		Expect(k8sClient.Get(ctx, types.NamespacedName{Name: "test-module", Namespace: ns}, &live)).To(Succeed())
		Expect(k8sClient.Delete(ctx, &live)).To(Succeed())
		// The dry-run passes and the real apply is refused.
		base, err := client.NewWithWatch(cfg, client.Options{})
		Expect(err).NotTo(HaveOccurred())
		refusing = interceptor.NewClient(base, interceptor.Funcs{
			Patch: func(ctx context.Context, c client.WithWatch, obj client.Object, p client.Patch, opts ...client.PatchOption) error {
				o := &client.PatchOptions{}
				o.ApplyOptions(opts)
				if len(o.DryRun) == 0 && obj.GetObjectKind().GroupVersionKind().Kind == kindOfConfigMap {
					return fmt.Errorf("injected apply failure")
				}
				return c.Patch(ctx, obj, p, opts...)
			},
		})
		use(refusing)
		set(render()...)
		once()
		Expect(apimeta.IsStatusConditionFalse(get(nn).Status.Conditions, status.ReadyCondition)).To(BeTrue())
		use(k8sClient)
		for range 2 {
			set(render()...)
			once()
		}
		Expect(k8sClient.Get(ctx, types.NamespacedName{Name: "test-module", Namespace: ns}, &live)).To(Succeed())
		Expect(jobGone(job)).To(BeTrue())
	})

	It("leaves an object of another instance alone, although the unfinished apply lists it", func() {
		nn, set, once := instance("review-other-mi", cm("hello"))
		once()
		once()
		var live corev1.ConfigMap
		Expect(k8sClient.Get(ctx, types.NamespacedName{Name: "test-module", Namespace: ns}, &live)).To(Succeed())
		live.Labels[labels.ModuleInstanceUUID] = "00000000-0000-0000-0000-0000000000ff"
		live.Data["message"] = "the other's"
		Expect(k8sClient.Update(ctx, &live)).To(Succeed())
		mi := get(nn)
		now := metav1.Now()
		mi.Status.ApplyStartedAt = &now
		Expect(k8sClient.Status().Update(ctx, mi)).To(Succeed())
		set(cm("hello"))
		once()
		Expect(k8sClient.Get(ctx, client.ObjectKeyFromObject(&live), &live)).To(Succeed())
		Expect(live.Data["message"]).To(Equal("the other's"))
	})

	It("deletes an instance whose unfinished apply lists a kind that was never installed", func() {
		nn, _, once := instance("review-kind-mi", cm("hello"))
		once()
		once()
		mi := get(nn)
		now := metav1.Now()
		mi.Status.ApplyStartedAt = &now
		mi.Status.Inventory.Entries = append(mi.Status.Inventory.Entries, releasesv1alpha1.InventoryEntry{
			Group: "never.example.com", Kind: "Widget", Namespace: ns, Name: "w", Version: "v1"})
		Expect(k8sClient.Status().Update(ctx, mi)).To(Succeed())
		Expect(k8sClient.Delete(ctx, get(nn))).To(Succeed())
		Eventually(func() bool {
			once()
			return apierrors.IsNotFound(k8sClient.Get(ctx, nn, &releasesv1alpha1.ModuleInstance{}))
		}, 20*time.Second, 100*time.Millisecond).Should(BeTrue())
		expectGone(types.NamespacedName{Name: "test-module", Namespace: ns}, &corev1.ConfigMap{})
	})

	It("keeps an entry whose recorded API version the cluster does not serve", func() {
		const role = "review-retired"
		Expect(k8sClient.Create(ctx, &rbacv1.ClusterRole{ObjectMeta: metav1.ObjectMeta{Name: role,
			Labels: map[string]string{labels.ManagedBy: labels.ManagedByController}}})).To(Succeed())
		DeferCleanup(func() {
			Expect(k8sClient.Delete(ctx, &rbacv1.ClusterRole{ObjectMeta: metav1.ObjectMeta{Name: role}})).To(Succeed())
		})
		nn, set, once := instance("review-retired-mi", cm("hello"))
		applyThrough.ResourceManager = halfwayManager()
		once()
		once()
		mi := get(nn)
		mi.Status.Inventory.Entries = append(mi.Status.Inventory.Entries, releasesv1alpha1.InventoryEntry{
			Group: rbacv1.GroupName, Kind: "ClusterRole", Name: role, Version: "v1beta1"})
		Expect(k8sClient.Status().Update(ctx, mi)).To(Succeed())
		set(cm("bad"), lateService("review-retired-svc"))
		mi = get(nn)
		mi.Spec.Values.Raw = []byte(fmt.Sprintf(`{"message": %q}`, "bad"))
		Expect(k8sClient.Update(ctx, mi)).To(Succeed())
		once()
		names := make([]string, 0, 2)
		for _, e := range get(nn).Status.Inventory.Entries {
			names = append(names, e.Name)
		}
		Expect(names).To(ContainElement(role))
	})
})
