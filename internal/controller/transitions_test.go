package controller

import (
	"context"
	"fmt"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	appsv1 "k8s.io/api/apps/v1"
	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	apimeta "k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/tools/events"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	"github.com/open-platform-model/library/opm/k8s/labels"
	"github.com/open-platform-model/library/opm/kernel"

	releasesv1alpha1 "github.com/open-platform-model/opm-controller/api/v1alpha1"
	"github.com/open-platform-model/opm-controller/internal/status"
)

// kindOfConfigMap is the kind the apply specs name most.
const kindOfConfigMap = "ConfigMap"

var _ = Describe("What a server-side apply cannot do on its own", func() {
	ctx := context.Background()
	const ns = periodicNamespace

	get := func(nn types.NamespacedName) *releasesv1alpha1.ModuleInstance {
		var mi releasesv1alpha1.ModuleInstance
		Expect(k8sClient.Get(ctx, nn, &mi)).To(Succeed())
		return &mi
	}
	var recorder *events.FakeRecorder
	// instance returns a ModuleInstance and apply, which gives its next
	// render and reconciles once.
	instance := func(name string) (types.NamespacedName, func(...*kernel.Compiled)) {
		nn := createPeriodicInstance(ctx, name)
		renderer := &callCountingRenderer{}
		r := periodicReconciler(renderer, 0)
		recorder = events.NewFakeRecorder(100)
		r.EventRecorder = recorder
		once := func(render ...*kernel.Compiled) {
			renderer.result = stubResultOf(render...)
			_, err := r.Reconcile(ctx, reconcile.Request{NamespacedName: nn})
			Expect(err).NotTo(HaveOccurred())
		}
		once(configMapResource("test-module", "hello")) // the finalizer
		return nn, once
	}
	emitted := func() []string {
		var out []string
		for {
			select {
			case e := <-recorder.Events:
				out = append(out, e)
			default:
				return out
			}
		}
	}
	remove := func(objects ...client.Object) {
		DeferCleanup(func() {
			for _, o := range objects {
				Expect(client.IgnoreNotFound(k8sClient.Delete(ctx, o,
					client.PropagationPolicy(metav1.DeletePropagationBackground)))).To(Succeed())
			}
		})
	}
	named := func(name string) metav1.ObjectMeta { return metav1.ObjectMeta{Name: name, Namespace: ns} }

	It("removes a key that the module no longer renders from a Secret written with stringData", func() {
		const name = "trans-secret"
		remove(&corev1.Secret{ObjectMeta: named(name)})
		_, once := instance("trans-secret-mi")
		once(stubObject("v1", "Secret", name, ns, `stringData: {user: "a", password: "old"}`))
		once(stubObject("v1", "Secret", name, ns, `data: {user: "YQ=="}`))

		var secret corev1.Secret
		Expect(k8sClient.Get(ctx, types.NamespacedName{Name: name, Namespace: ns}, &secret)).To(Succeed())
		Expect(secret.Data).To(HaveLen(1))
		Expect(secret.Data).To(HaveKey("user"))
		all := fmt.Sprint(emitted())
		Expect(all).To(ContainSubstring("Removed key(s) password from Secret default/" + name))
		Expect(all).NotTo(ContainSubstring("old"))
	})

	It("keeps the replica count of a Deployment that stops rendering it", func() {
		const name = "trans-replicas"
		remove(&appsv1.Deployment{ObjectMeta: named(name)})
		deployment := func(spec string) *kernel.Compiled {
			return stubObject("apps/v1", "Deployment", name, ns, fmt.Sprintf(
				`spec: {%s selector: matchLabels: app: "x", template: {metadata: labels: app: "x", spec: containers: [{name: "c", image: "busybox"}]}}`, spec))
		}
		_, once := instance("trans-replicas-mi")
		once(deployment("replicas: 5,"))
		once(deployment(""))

		var got appsv1.Deployment
		Expect(k8sClient.Get(ctx, types.NamespacedName{Name: name, Namespace: ns}, &got)).To(Succeed())
		Expect(*got.Spec.Replicas).To(Equal(int32(5)))
	})

	It("writes nothing when the API server refuses one object", func() {
		const name = "trans-refused"
		nn, once := instance("trans-refused-mi")
		once(configMapResource("test-module", "hello"))
		before := get(nn).Status.Inventory
		once(configMapResource("test-module", "changed"),
			stubObject("v1", "Service", name, ns, `spec: ports: [{port: 99999}]`),
			stubObject("v1", "Service", name+"-2", ns, `spec: ports: [{port: 0}]`))

		var cm corev1.ConfigMap
		Expect(k8sClient.Get(ctx, types.NamespacedName{Name: "test-module", Namespace: ns}, &cm)).To(Succeed())
		Expect(cm.Data["message"]).To(Equal("hello"))
		mi := get(nn)
		Expect(mi.Status.ApplyStartedAt).To(BeNil())
		Expect(mi.Status.Inventory).To(Equal(before))
		ready := apimeta.FindStatusCondition(mi.Status.Conditions, status.ReadyCondition)
		Expect(ready.Status).To(Equal(metav1.ConditionFalse))
		Expect(ready.Message).To(ContainSubstring("2 object(s) refused, nothing was applied"))
		Expect(ready.Message).To(ContainSubstring("Service default/" + name + "-2"))
	})

	It("applies a custom resource with its definition, and objects with their namespace", func() {
		const nsName = "trans-new-ns"
		nn, once := instance("trans-crd-mi")
		crd := stubObject("apiextensions.k8s.io/v1", "CustomResourceDefinition", "gizmos.trans.example.com", "",
			`spec: {group: "trans.example.com", scope: "Namespaced", names: {kind: "Gizmo", plural: "gizmos"},
			versions: [{name: "v1", served: true, storage: true, schema: openAPIV3Schema: type: "object"}]}`)
		once(crd, stubObject("trans.example.com/v1", "Gizmo", "g", ns, ""),
			stubObject("v1", "Namespace", nsName, "", ""),
			stubObject("v1", kindOfConfigMap, "inside", nsName, `data: a: "b"`))
		Expect(apimeta.IsStatusConditionTrue(get(nn).Status.Conditions, status.ReadyCondition)).To(BeTrue())
	})

	Describe("a one-time task", func() {
		job := func(name, image string) *kernel.Compiled {
			return stubObject("batch/v1", "Job", name, ns, fmt.Sprintf(
				`spec: template: spec: {restartPolicy: "Never", containers: [{name: "run", image: %q}]}`, image))
		}
		live := func(name string) *batchv1.Job {
			var j batchv1.Job
			Expect(k8sClient.Get(ctx, types.NamespacedName{Name: name, Namespace: ns}, &j)).To(Succeed())
			return &j
		}
		finish := func(name string) {
			j := live(name)
			now := metav1.Now()
			j.Status.StartTime, j.Status.CompletionTime, j.Status.Succeeded = &now, &now, 1
			j.Status.Conditions = []batchv1.JobCondition{
				{Type: batchv1.JobSuccessCriteriaMet, Status: corev1.ConditionTrue, LastTransitionTime: now},
				{Type: batchv1.JobComplete, Status: corev1.ConditionTrue, LastTransitionTime: now},
			}
			Expect(k8sClient.Status().Update(ctx, j)).To(Succeed())
		}

		It("is never touched while it runs, and replaced once when it has finished", func() {
			const name = "trans-job"
			remove(&batchv1.Job{ObjectMeta: named(name)})
			nn, once := instance("trans-job-mi")
			mi := get(nn)
			mi.Spec.Rollout = &releasesv1alpha1.RolloutSpec{ForceConflicts: true}
			Expect(k8sClient.Update(ctx, mi)).To(Succeed())
			once(job(name, "busybox:1"))
			first := live(name).UID

			once(job(name, "busybox:2"))
			Expect(live(name).UID).To(Equal(first))
			ready := apimeta.FindStatusCondition(get(nn).Status.Conditions, status.ReadyCondition)
			Expect(ready.Status).To(Equal(metav1.ConditionFalse))
			Expect(ready.Message).To(ContainSubstring("still runs"))

			finish(name)
			once(job(name, "busybox:2"))
			second := live(name).UID
			Expect(second).NotTo(Equal(first))
			Expect(fmt.Sprint(emitted())).To(ContainSubstring("Replaced Job default/" + name))
			finish(name)
			for range 2 {
				once(job(name, "busybox:2"))
				Expect(live(name).UID).To(Equal(second))
			}
			Expect(apimeta.IsStatusConditionTrue(get(nn).Status.Conditions, status.ReadyCondition)).To(BeTrue())
		})

		It("is replaced when it has finished, also when it is marked with opmodel.dev/keep", func() {
			const name = "trans-job-marked"
			remove(&batchv1.Job{ObjectMeta: named(name)})
			nn, once := instance("trans-job-marked-mi")
			once(job(name, "busybox:1"))
			marked := live(name)
			first := marked.UID
			Expect(k8sClient.Patch(ctx, marked, client.RawPatch(types.MergePatchType,
				[]byte(`{"metadata":{"annotations":{"opmodel.dev/keep":"true"}}}`)))).To(Succeed())
			finish(name)

			once(job(name, "busybox:2"))
			Expect(live(name).UID).NotTo(Equal(first))
			Expect(live(name).Spec.Template.Spec.Containers[0].Image).To(Equal("busybox:2"))
			Expect(apimeta.IsStatusConditionTrue(get(nn).Status.Conditions, status.ReadyCondition)).To(BeTrue())
		})

		It("is replaced when it has finished, also when the new version marks it under forceConflicts", func() {
			const name = "trans-job-force"
			remove(&batchv1.Job{ObjectMeta: named(name)})
			nn, once := instance("trans-job-force-mi")
			mi := get(nn)
			mi.Spec.Rollout = &releasesv1alpha1.RolloutSpec{ForceConflicts: true}
			Expect(k8sClient.Update(ctx, mi)).To(Succeed())
			once(job(name, "busybox:1"))
			first := live(name).UID
			finish(name)

			once(stubObject("batch/v1", "Job", name, ns, `metadata: annotations: "opmodel.dev/keep": "true"
				spec: template: spec: {restartPolicy: "Never", containers: [{name: "run", image: "busybox:2"}]}`))
			Expect(live(name).UID).NotTo(Equal(first))
			Expect(live(name).Annotations).To(HaveKeyWithValue("opmodel.dev/keep", "true"))
			Expect(apimeta.IsStatusConditionTrue(get(nn).Status.Conditions, status.ReadyCondition)).To(BeTrue())
		})

		It("is left alone when its record is unchanged and the live copy differs", func() {
			const name = "trans-job-same"
			remove(&batchv1.Job{ObjectMeta: named(name)})
			nn, once := instance("trans-job-same-mi")
			once(configMapResource("test-module", "hello"), job(name, "busybox:1"))

			// What a policy that acts on CREATE only does: the Job in the
			// cluster is not what was rendered.
			changed := live(name)
			Expect(k8sClient.Delete(ctx, changed, client.PropagationPolicy(metav1.DeletePropagationBackground))).To(Succeed())
			mirrored := &batchv1.Job{
				ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: ns, Labels: map[string]string{
					labels.ManagedBy: labels.ManagedByController, labels.ModuleInstanceUUID: stubRenderUUID}},
				Spec: batchv1.JobSpec{Template: corev1.PodTemplateSpec{Spec: corev1.PodSpec{
					RestartPolicy: corev1.RestartPolicyNever,
					Containers:    []corev1.Container{{Name: "run", Image: "mirror/busybox:1"}},
				}}},
			}
			Expect(k8sClient.Create(ctx, mirrored)).To(Succeed())
			finish(name)

			// Another change of the app moves the render digest.
			once(configMapResource("test-module", "changed"), job(name, "busybox:1"))
			Expect(live(name).UID).To(Equal(mirrored.UID))
			Expect(apimeta.IsStatusConditionTrue(get(nn).Status.Conditions, status.ReadyCondition)).To(BeTrue())
		})
	})

	It("removes a key after a hand-over from the cli", func() {
		const name = "trans-cli"
		cm := &corev1.ConfigMap{ObjectMeta: named(name)}
		remove(cm.DeepCopy())
		cm.APIVersion, cm.Kind = "v1", kindOfConfigMap
		cm.Labels = map[string]string{labels.ManagedBy: labels.ManagedByController, labels.ModuleInstanceUUID: stubRenderUUID}
		cm.Data = map[string]string{"keep": "1", "drop": "2"}
		Expect(k8sClient.Patch(ctx, cm, client.Apply, client.FieldOwner(labels.ManagedByCLI))).To(Succeed()) //nolint:staticcheck // as the cli applies
		_, once := instance("trans-cli-mi")
		once(stubObject("v1", kindOfConfigMap, name, ns, `data: {keep: "1", drop: "2"}`))
		once(stubObject("v1", kindOfConfigMap, name, ns, `data: {keep: "1"}`))

		var got corev1.ConfigMap
		Expect(k8sClient.Get(ctx, types.NamespacedName{Name: name, Namespace: ns}, &got)).To(Succeed())
		Expect(got.Data).To(Equal(map[string]string{"keep": "1"}))
	})
})
