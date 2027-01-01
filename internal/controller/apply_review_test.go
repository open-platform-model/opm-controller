package controller

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	fluxmeta "github.com/fluxcd/pkg/apis/meta"
	sourcev1 "github.com/fluxcd/source-controller/api/v1"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	admissionv1 "k8s.io/api/admissionregistration/v1"
	appsv1 "k8s.io/api/apps/v1"
	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	apimeta "k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/tools/events"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	"github.com/open-platform-model/library/opm/k8s/labels"
	"github.com/open-platform-model/library/opm/kernel"

	releasesv1alpha1 "github.com/open-platform-model/opm-controller/api/v1alpha1"
	"github.com/open-platform-model/opm-controller/internal/apply"
	opmsource "github.com/open-platform-model/opm-controller/internal/source"
	"github.com/open-platform-model/opm-controller/internal/status"
)

var _ = Describe("An apply that must not destroy or repeat", func() {
	ctx := context.Background()
	const ns = periodicNamespace

	get := func(nn types.NamespacedName) *releasesv1alpha1.ModuleInstance {
		var mi releasesv1alpha1.ModuleInstance
		Expect(k8sClient.Get(ctx, nn, &mi)).To(Succeed())
		return &mi
	}
	ready := func(nn types.NamespacedName) *metav1.Condition {
		return apimeta.FindStatusCondition(get(nn).Status.Conditions, status.ReadyCondition)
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
	job := func(name, image string) *kernel.Compiled {
		return stubObject("batch/v1", "Job", name, ns, fmt.Sprintf(
			`spec: template: spec: {restartPolicy: "Never", containers: [{name: "run", image: %q}]}`, image))
	}
	jobUID := func(name string) types.UID {
		var j batchv1.Job
		if err := k8sClient.Get(ctx, types.NamespacedName{Name: name, Namespace: ns}, &j); err != nil {
			Expect(apierrors.IsNotFound(err)).To(BeTrue())
			return ""
		}
		return j.UID
	}
	finish := func(name string) {
		var j batchv1.Job
		Expect(k8sClient.Get(ctx, types.NamespacedName{Name: name, Namespace: ns}, &j)).To(Succeed())
		if len(j.Status.Conditions) > 0 {
			return
		}
		now := metav1.Now()
		j.Status.StartTime, j.Status.CompletionTime, j.Status.Succeeded = &now, &now, 1
		j.Status.Conditions = []batchv1.JobCondition{
			{Type: batchv1.JobSuccessCriteriaMet, Status: corev1.ConditionTrue, LastTransitionTime: now},
			{Type: batchv1.JobComplete, Status: corev1.ConditionTrue, LastTransitionTime: now},
		}
		Expect(k8sClient.Status().Update(ctx, &j)).To(Succeed())
	}
	// through returns a client whose patches go through patch first.
	through := func(patch func(client.WithWatch, client.Object, client.Patch, []client.PatchOption) error) client.Client {
		base, err := client.NewWithWatch(cfg, client.Options{Scheme: k8sClient.Scheme()})
		Expect(err).NotTo(HaveOccurred())
		return interceptor.NewClient(base, interceptor.Funcs{
			Patch: func(ctx context.Context, c client.WithWatch, obj client.Object, p client.Patch, opts ...client.PatchOption) error {
				if err := patch(c, obj, p, opts); err != nil {
					return err
				}
				return c.Patch(ctx, obj, p, opts...)
			},
		})
	}
	// policy rewrites the image of a Job on CREATE only, as an image mirror
	// does, and refuses the real apply of an Ingress while fail is set.
	policy := func(fail *bool) client.Client {
		return through(func(c client.WithWatch, obj client.Object, p client.Patch, opts []client.PatchOption) error {
			o := &client.PatchOptions{}
			o.ApplyOptions(opts)
			u, ok := obj.(*unstructured.Unstructured)
			if !ok {
				return nil
			}
			if u.GetKind() == "Ingress" && len(o.DryRun) == 0 && *fail {
				return fmt.Errorf("injected apply failure")
			}
			var j batchv1.Job
			if u.GetKind() == "Job" && p == client.Apply && //nolint:staticcheck // what Flux sends
				apierrors.IsNotFound(c.Get(ctx, client.ObjectKeyFromObject(obj), &j)) {
				containers, _, _ := unstructured.NestedSlice(u.Object, "spec", "template", "spec", "containers")
				first := containers[0].(map[string]any)
				first["image"] = "mirror/" + first["image"].(string)
				Expect(unstructured.SetNestedSlice(u.Object, containers, "spec", "template", "spec", "containers")).To(Succeed())
			}
			return nil
		})
	}
	ingress := func(name string, port int) *kernel.Compiled {
		return stubObject("networking.k8s.io/v1", "Ingress", name, ns,
			fmt.Sprintf(`spec: defaultBackend: service: {name: "s", port: number: %d}`, port))
	}
	instance := func(name string, c client.Client, force bool) (types.NamespacedName, func(...*kernel.Compiled)) {
		nn := createPeriodicInstance(ctx, name)
		if force {
			mi := get(nn)
			mi.Spec.Rollout = &releasesv1alpha1.RolloutSpec{ForceConflicts: true}
			Expect(k8sClient.Update(ctx, mi)).To(Succeed())
		}
		renderer := &callCountingRenderer{}
		r := periodicReconciler(renderer, 0)
		if c != nil {
			r.Client, r.ResourceManager = c, apply.NewResourceManager(c, "opm-controller")
		}
		once := func(render ...*kernel.Compiled) {
			renderer.result = stubResultOf(render...)
			_, err := r.Reconcile(ctx, reconcile.Request{NamespacedName: nn})
			Expect(err).NotTo(HaveOccurred())
		}
		once(configMapResource("test-module", "hello")) // the finalizer
		return nn, once
	}
	secretKeys := func(name string) int {
		var s corev1.Secret
		Expect(k8sClient.Get(ctx, types.NamespacedName{Name: name, Namespace: ns}, &s)).To(Succeed())
		return len(s.Data)
	}
	secret := func(name, body string) *kernel.Compiled { return stubObject("v1", "Secret", name, ns, body) }
	const both = `stringData: {user: "a", password: "b"}`

	It("destroys nothing when a dry run gets no answer", func() {
		const sec, task = "review-outage-secret", "review-outage-job"
		remove(&corev1.Secret{ObjectMeta: named(sec)}, &batchv1.Job{ObjectMeta: named(task)})
		down := false
		c := through(func(_ client.WithWatch, obj client.Object, _ client.Patch, _ []client.PatchOption) error {
			if down && obj.GetObjectKind().GroupVersionKind().Kind == kindOfConfigMap {
				return apierrors.NewInternalError(fmt.Errorf("failed calling webhook: connection refused"))
			}
			return nil
		})
		nn, once := instance("review-outage-mi", c, false)
		once(configMapResource("test-module", "a"), secret(sec, both), job(task, "busybox:1"))
		finish(task)
		before := jobUID(task)

		down = true
		once(configMapResource("test-module", "b"), secret(sec, `stringData: {user: "a"}`), job(task, "busybox:2"))
		Expect(secretKeys(sec)).To(Equal(2))
		Expect(jobUID(task)).To(Equal(before))
		Expect(ready(nn).Reason).To(Equal(status.ApplyFailedReason))
		Expect(ready(nn).Message).To(ContainSubstring("no answer"))
		Expect(get(nn).Status.ApplyStartedAt).To(BeNil())
		Expect(get(nn).Status.NextRetryAt).NotTo(BeNil())
	})

	It("destroys nothing when a claim cannot be changed under forceConflicts", func() {
		const sec, task, pvc = "review-claim-secret", "review-claim-job", "review-claim-pvc"
		remove(&corev1.Secret{ObjectMeta: named(sec)}, &batchv1.Job{ObjectMeta: named(task)})
		DeferCleanup(func() {
			claimed := &corev1.PersistentVolumeClaim{ObjectMeta: named(pvc)}
			if err := k8sClient.Get(ctx, client.ObjectKeyFromObject(claimed), claimed); err == nil {
				claimed.Finalizers = nil
				Expect(k8sClient.Update(ctx, claimed)).To(Succeed())
				Expect(client.IgnoreNotFound(k8sClient.Delete(ctx, claimed))).To(Succeed())
			}
		})
		claim := func(mode string) *kernel.Compiled {
			return stubObject("v1", "PersistentVolumeClaim", pvc, ns,
				fmt.Sprintf(`spec: {accessModes: [%q], resources: requests: storage: "1Gi"}`, mode))
		}
		nn, once := instance("review-claim-mi", nil, true)
		once(claim("ReadWriteOnce"), secret(sec, both), job(task, "busybox:1"))
		finish(task)
		before := jobUID(task)

		once(claim("ReadWriteMany"), secret(sec, `stringData: {user: "a"}`), job(task, "busybox:2"))
		Expect(ready(nn).Reason).To(Equal(status.ClaimConflictReason))
		Expect(secretKeys(sec)).To(Equal(2))
		Expect(jobUID(task)).To(Equal(before))
	})

	It("replaces a changed task once, also while another object keeps failing", func() {
		const task, ing = "review-once-job", "review-once-ing"
		remove(&batchv1.Job{ObjectMeta: named(task)}, ingressNamed(ing))
		fail := false
		nn, once := instance("review-once-mi", policy(&fail), false)
		once(job(task, "busybox:1"), ingress(ing, 1))
		finish(task)
		first := jobUID(task)

		fail = true
		once(job(task, "busybox:2"), ingress(ing, 2))
		second := jobUID(task)
		Expect(second).NotTo(Equal(first))
		for range 3 {
			finish(task)
			once(job(task, "busybox:2"), ingress(ing, 2))
			Expect(jobUID(task)).To(Equal(second))
		}
		Expect(ready(nn).Status).To(Equal(metav1.ConditionFalse))
	})

	It("records the task a failed first install created", func() {
		const task, ing = "review-first-job", "review-first-ing"
		remove(&batchv1.Job{ObjectMeta: named(task)}, ingressNamed(ing))
		fail := true
		nn, once := instance("review-first-mi", policy(&fail), false)
		once(job(task, "busybox:1"), ingress(ing, 1))
		Expect(get(nn).Status.Tasks).To(HaveLen(1))
		first := jobUID(task)
		finish(task)
		once(job(task, "busybox:1"), ingress(ing, 1))
		Expect(jobUID(task)).To(Equal(first))
	})

	// The module writes false on the Job. A mark set by hand stays there, and
	// is no reason to take the Job for one that was not written.
	for _, byHand := range []bool{false, true} {
		It(fmt.Sprintf("records a changed task when a later object fails, marked by hand: %v", byHand), func() {
			name := fmt.Sprintf("review-keep-%v", byHand)
			remove(&batchv1.Job{ObjectMeta: named(name)}, ingressNamed(name))
			fail := false
			c := through(func(_ client.WithWatch, obj client.Object, _ client.Patch, opts []client.PatchOption) error {
				o := &client.PatchOptions{}
				o.ApplyOptions(opts)
				if fail && obj.GetName() == name && obj.GetObjectKind().GroupVersionKind().Kind == "Ingress" && len(o.DryRun) == 0 {
					return fmt.Errorf("injected apply failure")
				}
				return nil
			})
			nn, once := instance(name+"-mi", c, false)
			task := func(parallelism int) *kernel.Compiled {
				return stubObject("batch/v1", "Job", name, ns, fmt.Sprintf(`metadata: annotations: "opmodel.dev/keep": "false"
					spec: {parallelism: %d, template: spec: {restartPolicy: "Never", containers: [{name: "run", image: "busybox:1"}]}}`,
					parallelism))
			}
			once(task(1), ingress(name, 1))
			Expect(ready(nn).Status).To(Equal(metav1.ConditionTrue), ready(nn).Message)
			Expect(get(nn).Status.Tasks).To(HaveLen(1))
			before := get(nn).Status.Tasks[0].Digest
			if byHand {
				Expect(k8sClient.Patch(ctx, &batchv1.Job{ObjectMeta: named(name)}, client.RawPatch(types.MergePatchType,
					[]byte(`{"metadata":{"annotations":{"opmodel.dev/keep":"true"}}}`)),
					client.FieldOwner("kubectl-annotate"))).To(Succeed())
			}

			fail = true
			once(task(2), ingress(name, 2))

			Expect(ready(nn).Message).To(ContainSubstring("injected apply failure"))
			var live batchv1.Job
			Expect(k8sClient.Get(ctx, types.NamespacedName{Name: name, Namespace: ns}, &live)).To(Succeed())
			Expect(live.Spec.Parallelism).To(HaveValue(BeEquivalentTo(2)), "the Job was written before the failure")
			Expect(get(nn).Status.Tasks).To(HaveLen(1))
			Expect(get(nn).Status.Tasks[0].Digest).NotTo(Equal(before), "the record follows the Job")
		})
	}

	It("applies nothing again for a finished Job a policy changed before the hand-over", func() {
		const task = "review-handover-job"
		remove(&batchv1.Job{ObjectMeta: named(task)})
		fail := false
		nn, once := instance("review-handover-job-mi", policy(&fail), false)
		render := func() { once(configMapResource("test-module", "hello"), job(task, "busybox:1")) }
		render()
		finish(task)
		var live batchv1.Job
		Expect(k8sClient.Get(ctx, types.NamespacedName{Name: task, Namespace: ns}, &live)).To(Succeed())
		live.Labels[labels.ManagedBy] = labels.ManagedByCLI
		Expect(k8sClient.Update(ctx, &live)).To(Succeed())
		applied := len(get(nn).Status.History)
		for range 3 {
			render()
		}
		Expect(get(nn).Status.History).To(HaveLen(applied))
		Expect(ready(nn).Status).To(Equal(metav1.ConditionTrue))
	})

	It("deletes an adopted object that a stale record still lists", func() {
		nn := createPeriodicInstance(ctx, "review-adopter")
		mi := get(nn)
		mi.Spec.Prune = new(true)
		Expect(k8sClient.Update(ctx, mi)).To(Succeed())
		r := periodicReconciler(&callCountingRenderer{}, 0)
		once := func() {
			_, err := r.Reconcile(ctx, reconcile.Request{NamespacedName: nn})
			Expect(err).NotTo(HaveOccurred())
		}
		once()
		once()
		key := types.NamespacedName{Name: "test-module", Namespace: ns}
		var cm corev1.ConfigMap
		Expect(k8sClient.Get(ctx, key, &cm)).To(Succeed())
		cm.Annotations = map[string]string{labels.AnnotationAdopt: stubRenderUUID}
		Expect(k8sClient.Update(ctx, &cm)).To(Succeed())
		old := createPeriodicInstance(ctx, "review-old-owner")
		o := get(old)
		o.Status.InstanceUUID = "00000000-0000-0000-0000-0000000000aa"
		o.Status.Inventory = get(nn).Status.Inventory.DeepCopy()
		Expect(k8sClient.Status().Update(ctx, o)).To(Succeed())

		Expect(k8sClient.Delete(ctx, get(nn))).To(Succeed())
		Eventually(func() bool {
			once()
			return apierrors.IsNotFound(k8sClient.Get(ctx, nn, &releasesv1alpha1.ModuleInstance{}))
		}, 20*time.Second, 100*time.Millisecond).Should(BeTrue())
		expectGone(key, &corev1.ConfigMap{})
	})

	// judged is a ConfigMap the webhook of brokenWebhook is asked about.
	judged := func(name, message string) *kernel.Compiled {
		return stubObject("v1", "ConfigMap", name, ns, fmt.Sprintf(
			`metadata: labels: "review-judged": "yes"
			data: message: %q`, message))
	}
	// brokenWebhook judges the ConfigMaps of judged and has no server.
	brokenWebhook := func(name string) *kernel.Compiled {
		return stubObject("admissionregistration.k8s.io/v1", "ValidatingWebhookConfiguration", name, "", `
		webhooks: [{
			name: "judge.review.example.com", admissionReviewVersions: ["v1"], sideEffects: "None", failurePolicy: "Fail"
			clientConfig: service: {name: "nobody", namespace: "default"}
			objectSelector: matchLabels: "review-judged": "yes"
			rules: [{apiGroups: [""], apiVersions: ["v1"], operations: ["CREATE", "UPDATE"], resources: ["configmaps"]}]
		}]`)
	}
	webhookNamed := func(name string) client.Object {
		return &admissionv1.ValidatingWebhookConfiguration{ObjectMeta: metav1.ObjectMeta{Name: name}}
	}
	deployment := func(name, image string) *kernel.Compiled {
		return stubObject("apps/v1", "Deployment", name, ns, fmt.Sprintf(
			`spec: {selector: matchLabels: app: "x", template: {metadata: labels: app: "x", spec: containers: [{name: "c", image: %q}]}}`, image))
	}

	for _, brings := range []bool{true, false} {
		It(fmt.Sprintf("handles a broken webhook, brought by the render: %v", brings), func() {
			name := fmt.Sprintf("review-hook-%v", brings)
			remove(webhookNamed(name), &appsv1.Deployment{ObjectMeta: named(name)},
				&corev1.ConfigMap{ObjectMeta: named(name)}, &corev1.Secret{ObjectMeta: named(name)})
			nn, once := instance(name+"-mi", nil, false)
			render := func(image, message, body string) []*kernel.Compiled {
				out := []*kernel.Compiled{deployment(name, image), judged(name, message), secret(name, body)}
				if brings {
					out = append(out, brokenWebhook(name))
				}
				return out
			}
			once(render("busybox:1", "a", both)...)
			if !brings {
				// Another app's webhook breaks.
				broken := &admissionv1.ValidatingWebhookConfiguration{}
				Expect(json.Unmarshal(brokenWebhook(name).JSON, broken)).To(Succeed())
				broken.Labels = nil
				Expect(k8sClient.Create(ctx, broken)).To(Succeed())
			}
			// The API server learns of the webhook a moment later.
			Eventually(func() error {
				probe := &corev1.ConfigMap{ObjectMeta: named(name + "-probe")}
				probe.Labels = map[string]string{"review-judged": "yes"}
				err := k8sClient.Create(ctx, probe, client.DryRunAll)
				if err == nil {
					return fmt.Errorf("the webhook is not asked yet")
				}
				return client.IgnoreNotFound(err)
			}, 20*time.Second, 200*time.Millisecond).Should(MatchError(ContainSubstring("failed calling webhook")))

			once(render("busybox:2", "b", `stringData: {user: "a"}`)...)
			var d appsv1.Deployment
			Expect(k8sClient.Get(ctx, types.NamespacedName{Name: name, Namespace: ns}, &d)).To(Succeed())
			var cm corev1.ConfigMap
			Expect(k8sClient.Get(ctx, types.NamespacedName{Name: name, Namespace: ns}, &cm)).To(Succeed())
			Expect(cm.Data["message"]).To(Equal("a"))
			Expect(ready(nn).Status).To(Equal(metav1.ConditionFalse))
			Expect(ready(nn).Message).To(ContainSubstring(name))
			if brings {
				Expect(d.Spec.Template.Spec.Containers[0].Image).To(Equal("busybox:2"), "the server gets its repair")
				Expect(secretKeys(name)).To(Equal(1))
				Expect(get(nn).Status.ApplyStartedAt).NotTo(BeNil())
			} else {
				Expect(d.Spec.Template.Spec.Containers[0].Image).To(Equal("busybox:1"))
				Expect(secretKeys(name)).To(Equal(2))
				Expect(ready(nn).Message).To(ContainSubstring("no answer"))
			}
		})
	}

	It("keeps the old Job when the cluster would refuse the new one", func() {
		const task = "review-probe-job"
		remove(&batchv1.Job{ObjectMeta: named(task)})
		c := through(func(_ client.WithWatch, obj client.Object, _ client.Patch, _ []client.PatchOption) error {
			if obj.GetName() == task+"-opm-check" {
				return apierrors.NewForbidden(batchv1.Resource("jobs"), obj.GetName(), fmt.Errorf("no such image"))
			}
			return nil
		})
		nn, once := instance("review-probe-mi", c, false)
		once(job(task, "busybox:1"))
		finish(task)
		before := jobUID(task)
		once(job(task, "busybox:2"))
		Expect(jobUID(task)).To(Equal(before))
		Expect(ready(nn).Message).To(ContainSubstring("refuses the new Job"))
	})

	// packageOf creates a ModulePackage and publish, which gives it a new
	// source artifact.
	packageOf := func(name string) (types.NamespacedName, *stubPackageRenderer, *ModulePackageReconciler, func(string)) {
		src := &sourcev1.OCIRepository{
			ObjectMeta: named(name + "-src"),
			Spec:       sourcev1.OCIRepositorySpec{URL: "oci://example.com/repo", Interval: metav1.Duration{Duration: time.Minute}},
		}
		Expect(k8sClient.Create(ctx, src)).To(Succeed())
		remove(src)
		publish := func(digest string) {
			Expect(k8sClient.Get(ctx, client.ObjectKeyFromObject(src), src)).To(Succeed())
			src.Status.Conditions = []metav1.Condition{{Type: fluxmeta.ReadyCondition, Status: metav1.ConditionTrue,
				Reason: "Succeeded", Message: "ready", LastTransitionTime: metav1.Now()}}
			src.Status.Artifact = &fluxmeta.Artifact{URL: "http://source-controller/a.tar.gz", Revision: "main@" + digest,
				Digest: digest, Path: "a", LastUpdateTime: metav1.Now()}
			Expect(k8sClient.Status().Update(ctx, src)).To(Succeed())
		}
		publish("sha256:one")
		pkg := &releasesv1alpha1.ModulePackage{
			ObjectMeta: named(name),
			Spec: releasesv1alpha1.ModulePackageSpec{
				SourceRef: releasesv1alpha1.SourceReference{Kind: opmsource.SourceKindOCIRepository, Name: src.Name},
				Path:      "app", Interval: metav1.Duration{Duration: time.Minute}, Prune: new(true),
			},
		}
		Expect(k8sClient.Create(ctx, pkg)).To(Succeed())
		renderer := &stubPackageRenderer{}
		return client.ObjectKeyFromObject(pkg), renderer, &ModulePackageReconciler{
			Client: k8sClient, Scheme: k8sClient.Scheme(),
			ResourceManager: apply.NewResourceManager(k8sClient, "opm-controller"),
			EventRecorder:   events.NewFakeRecorder(100),
			Fetcher:         &stubFetcher{pathInArtifact: "app"}, Renderer: renderer,
		}, publish
	}
	reconcilePackage := func(r *ModulePackageReconciler, nn types.NamespacedName) {
		_, err := r.Reconcile(ctx, reconcile.Request{NamespacedName: nn})
		Expect(err).NotTo(HaveOccurred())
	}
	getPackage := func(nn types.NamespacedName) *releasesv1alpha1.ModulePackage {
		var p releasesv1alpha1.ModulePackage
		Expect(k8sClient.Get(ctx, nn, &p)).To(Succeed())
		return &p
	}

	It("starts no missing Job of a package that has no record of it", func() {
		const task = "review-unrecorded-job"
		remove(&batchv1.Job{ObjectMeta: named(task)})
		nn, renderer, r, _ := packageOf("review-unrecorded")
		once := func() {
			renderer.result = stubResultOf(configMapResource("test-module", "hello"), job(task, "busybox:1"))
			reconcilePackage(r, nn)
		}
		once()
		once()
		// What an earlier release leaves, after someone deleted the Job.
		p := getPackage(nn)
		p.Status.Tasks = nil
		Expect(k8sClient.Status().Update(ctx, p)).To(Succeed())
		Expect(k8sClient.Delete(ctx, &batchv1.Job{ObjectMeta: named(task)},
			client.PropagationPolicy(metav1.DeletePropagationBackground))).To(Succeed())
		Expect(k8sClient.Delete(ctx, &corev1.ConfigMap{ObjectMeta: named("test-module")})).To(Succeed())

		for range 3 {
			once()
			Expect(jobUID(task)).To(BeEmpty())
		}
		Expect(k8sClient.Get(ctx, types.NamespacedName{Name: "test-module", Namespace: ns}, &corev1.ConfigMap{})).
			To(Succeed(), "another missing object is restored")
		Expect(getPackage(nn).Status.Tasks).To(BeEmpty())
	})

	It("lists no taken-in object of a package before an apply of it succeeded", func() {
		const sec, ing = "review-pkg-adopted", "review-pkg-adopted-ing"
		adopted := &corev1.Secret{ObjectMeta: named(sec)}
		adopted.Annotations = map[string]string{labels.AnnotationAdopt: stubRenderUUID}
		Expect(k8sClient.Create(ctx, adopted)).To(Succeed())
		remove(adopted, ingressNamed(ing))
		nn, renderer, r, _ := packageOf("review-pkg-taken")
		fail := true
		r.ResourceManager = apply.NewResourceManager(policy(&fail), "opm-controller")
		for range 2 {
			renderer.result = stubResultOf(secret(sec, both), ingress(ing, 1))
			reconcilePackage(r, nn)
		}
		p := getPackage(nn)
		Expect(p.Status.ApplyStartedAt).NotTo(BeNil())
		if inv := p.Status.Inventory; inv != nil {
			for _, e := range inv.Entries {
				Expect(e.Name).NotTo(Equal(sec))
			}
		}
	})

	It("does not run a finished task of a package again while its apply is unfinished", func() {
		const task, ing = "review-pkg-job", "review-pkg-job-ing"
		remove(&batchv1.Job{ObjectMeta: named(task)}, ingressNamed(ing))
		nn, renderer, r, publish := packageOf("review-pkg-spent")
		fail := false
		r.ResourceManager = apply.NewResourceManager(policy(&fail), "opm-controller")
		expiring := func() *kernel.Compiled {
			return stubObject("batch/v1", "Job", task, ns,
				`spec: {ttlSecondsAfterFinished: 100, template: spec: {restartPolicy: "Never", containers: [{name: "run", image: "busybox"}]}}`)
		}
		once := func(port int) {
			renderer.result = stubResultOf(expiring(), ingress(ing, port))
			reconcilePackage(r, nn)
		}
		once(1)
		once(1)
		Expect(k8sClient.Delete(ctx, &batchv1.Job{ObjectMeta: named(task)},
			client.PropagationPolicy(metav1.DeletePropagationBackground))).To(Succeed())
		fail = true
		publish("sha256:two")
		once(2)
		Expect(getPackage(nn).Status.ApplyStartedAt).NotTo(BeNil())
		Expect(jobUID(task)).To(BeEmpty())
		fail = false
		once(2)
		Expect(getPackage(nn).Status.ApplyStartedAt).To(BeNil())
		Expect(jobUID(task)).To(BeEmpty())
	})
})

// ingressNamed names the Ingress of that name, to remove it.
func ingressNamed(name string) client.Object {
	u := &unstructured.Unstructured{}
	u.SetAPIVersion("networking.k8s.io/v1")
	u.SetKind("Ingress")
	u.SetNamespace(periodicNamespace)
	u.SetName(name)
	return u
}
