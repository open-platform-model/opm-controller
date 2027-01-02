package reconcile_test

import (
	"context"
	"encoding/base64"
	"fmt"
	"sync/atomic"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	appsv1 "k8s.io/api/apps/v1"
	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	storagev1 "k8s.io/api/storage/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	apimeta "k8s.io/apimachinery/pkg/api/meta"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	"github.com/open-platform-model/library/opm/kernel"

	releasesv1alpha1 "github.com/open-platform-model/opm-controller/api/v1alpha1"
	"github.com/open-platform-model/opm-controller/internal/status"
)

// The names under which the commands of kubectl write.
const (
	kubectlLabel    = "kubectl-label"
	kubectlAnnotate = "kubectl-annotate"
	kubectlSet      = "kubectl-set"
	kubectlRollout  = "kubectl-rollout"
)

const (
	restartMark = "kubectl.kubernetes.io/restartedAt"
	opmNote     = "opmodel.dev/note"
	mineField   = ".metadata.labels.mine"
)

// shopOf is a rendered Deployment with 3 replicas and the container web, which
// has the variable MODE and the port http.
func shopOf(name string) *kernel.Compiled {
	return ownedObject("apps/v1", "Deployment", name, fmt.Sprintf(`spec: {
		replicas: 3
		selector: matchLabels: app: %[1]q
		template: {
			metadata: labels: app: %[1]q
			spec: containers: [{
				name: "web", image: "nginx:1"
				env: [{name: "MODE", value: "shop"}]
				ports: [{name: "http", containerPort: 80}]
			}]
		}
	}`, name))
}

func deploymentOf(name string) *appsv1.Deployment { return &appsv1.Deployment{ObjectMeta: named(name)} }

// labelAs does what kubectl label does, or another program as manager.
func labelAs(manager string, obj client.Object, key string) {
	GinkgoHelper()
	editAs(manager, obj, fmt.Sprintf(`[{"op":"add","path":"/metadata/labels/%s","value":"x"}]`, key))
}

// annotate does what kubectl annotate does.
func annotate(obj client.Object, annotations string) {
	GinkgoHelper()
	Expect(k8sClient.Patch(ctx, obj, client.RawPatch(types.MergePatchType,
		fmt.Appendf(nil, `{"metadata":{"annotations":%s}}`, annotations)), client.FieldOwner(kubectlAnnotate))).To(Succeed())
}

// restart does what kubectl rollout restart does.
func restart(name string) {
	GinkgoHelper()
	Expect(k8sClient.Patch(ctx, deploymentOf(name), client.RawPatch(types.StrategicMergePatchType, fmt.Appendf(nil,
		`{"spec":{"template":{"metadata":{"annotations":{%q:"2027-01-01T00:00:00Z"}}}}}`, restartMark)),
		client.FieldOwner(kubectlRollout))).To(Succeed())
}

func labelsOf(name string) func(Gomega) map[string]string {
	return func(g Gomega) map[string]string {
		var live corev1.ConfigMap
		g.Expect(k8sClient.Get(ctx, types.NamespacedName{Name: name, Namespace: namespace}, &live)).To(Succeed())
		return live.Labels
	}
}

func annotationsOf(name string) func(Gomega) map[string]string {
	return func(g Gomega) map[string]string {
		var live corev1.ConfigMap
		g.Expect(k8sClient.Get(ctx, types.NamespacedName{Name: name, Namespace: namespace}, &live)).To(Succeed())
		return live.Annotations
	}
}

// storedWrites are the writes of the controller to the named object that the
// API server was asked to store.
func (s *undoSubject) storedWrites(plural, name string) int {
	return len(s.tap.matching(func(r wireRequest) bool { return writesTo(plural, name)(r) && !r.dryRun }))
}

// migration is a rendered Job without a TTL.
func migration(name string) *kernel.Compiled {
	return ownedObject("batch/v1", "Job", name,
		`spec: template: spec: {restartPolicy: "Never", containers: [{name: "migrate", image: "busybox:1"}]}`)
}

func jobOf(name string) *batchv1.Job { return &batchv1.Job{ObjectMeta: named(name)} }

func jobExists(name string) bool {
	GinkgoHelper()
	err := k8sClient.Get(ctx, types.NamespacedName{Name: name, Namespace: namespace}, &batchv1.Job{})
	if apierrors.IsNotFound(err) {
		return false
	}
	Expect(err).NotTo(HaveOccurred())
	return true
}

func deleteNow(obj client.Object) {
	GinkgoHelper()
	Expect(k8sClient.Delete(ctx, obj, client.PropagationPolicy(metav1.DeletePropagationBackground))).To(Succeed())
}

// completed does the work of the Job controller, which envtest does not run.
func completed(name string) {
	GinkgoHelper()
	job := jobOf(name)
	Expect(k8sClient.Get(ctx, client.ObjectKeyFromObject(job), job)).To(Succeed())
	now := metav1.Now()
	job.Status.StartTime, job.Status.CompletionTime, job.Status.Succeeded = &now, &now, 1
	for _, kind := range []batchv1.JobConditionType{batchv1.JobSuccessCriteriaMet, batchv1.JobComplete} {
		job.Status.Conditions = append(job.Status.Conditions, batchv1.JobCondition{
			Type: kind, Status: corev1.ConditionTrue, LastProbeTime: now, LastTransitionTime: now,
		})
	}
	Expect(k8sClient.Status().Update(ctx, job)).To(Succeed())
}

func (s *undoSubject) healthy(g Gomega) bool {
	GinkgoHelper()
	return apimeta.IsStatusConditionTrue(s.app(g).GetConditions(), status.HealthyCondition)
}

// diskOf is a rendered PersistentVolumeClaim of 1Gi with the label tier.
func diskOf(name string) *kernel.Compiled {
	return ownedObject("v1", "PersistentVolumeClaim", name, fmt.Sprintf(`metadata: labels: tier: "front"
		spec: {accessModes: ["ReadWriteOnce"], resources: requests: storage: "1Gi", storageClassName: %q}`, name))
}

func claimNamed(name string) *corev1.PersistentVolumeClaim {
	return &corev1.PersistentVolumeClaim{ObjectMeta: named(name)}
}

// growable creates the storage class of a diskOf, whose disks may grow.
func growable(name string) {
	GinkgoHelper()
	class := &storagev1.StorageClass{
		ObjectMeta: metav1.ObjectMeta{Name: name}, Provisioner: "example.com/disks", AllowVolumeExpansion: new(true),
	}
	Expect(k8sClient.Create(ctx, class)).To(Succeed())
	DeferCleanup(func() {
		removeClaims(name)
		Expect(k8sClient.Delete(ctx, class)).To(Succeed())
	})
}

// growByHand binds the claim at 1Gi as a storage driver does, and raises it to
// 2Gi by hand.
func growByHand(name string) {
	GinkgoHelper()
	holds := func(size string) {
		GinkgoHelper()
		Eventually(func(g Gomega) {
			live := claimNamed(name)
			g.Expect(k8sClient.Get(ctx, client.ObjectKeyFromObject(live), live)).To(Succeed())
			live.Status.Phase = corev1.ClaimBound
			live.Status.Capacity = corev1.ResourceList{corev1.ResourceStorage: resource.MustParse(size)}
			g.Expect(k8sClient.Status().Update(ctx, live)).To(Succeed())
		}, undoSettles, undoPoll).Should(Succeed())
	}
	holds("1Gi")
	editAs(kubectlEdit, claimNamed(name), `[{"op":"replace","path":"/spec/resources/requests/storage","value":"2Gi"}]`)
	holds("2Gi")
}

var _ = Describe("Undoing an addition (manager-driven)", func() {
	const undo = releasesv1alpha1.DriftCorrectionUndo

	undoSettings := func(name string) *undoSubject {
		GinkgoHelper()
		return undoInstance(name, undo, "", always(settings(name, asRendered)), configMapOf(name))
	}
	undoShop := func(name string) *undoSubject {
		GinkgoHelper()
		return undoInstance(name, undo, "", always(shopOf(name)), deploymentOf(name))
	}

	It("removes a label and a variable within seconds and names both with their programs", func() {
		const name = "undo-add-two"
		s := undoShop(name)

		labelAs(kubectlLabel, deploymentOf(name), "mine")
		editAs(kubectlSet, deploymentOf(name),
			`[{"op":"add","path":"/spec/template/spec/containers/0/env/-","value":{"name":"DEBUG","value":"1"}}]`)

		Eventually(func(g Gomega) {
			live := deploymentOf(name)
			g.Expect(k8sClient.Get(ctx, client.ObjectKeyFromObject(live), live)).To(Succeed())
			g.Expect(live.Labels).NotTo(HaveKey("mine"))
			g.Expect(live.Spec.Template.Spec.Containers[0].Env).To(ConsistOf(corev1.EnvVar{Name: "MODE", Value: "shop"}))
		}, undoWithin, undoPoll).Should(Succeed())
		Eventually(s.undoneNotes, undoWithin, undoPoll).Should(And(
			ContainSubstring(mineField+" added by "+kubectlLabel),
			ContainSubstring(`.spec.template.spec.containers[name="web"].env[name="DEBUG"] added by `+kubectlSet)))
	})

	It("names also what was edited after it had compared the object", func() {
		const name, variable = "undo-add-meanwhile", `.spec.template.spec.containers[name="web"].env[name="DEBUG"]`
		s := undoShop(name)
		stores := writesTo("deployments", name)
		s.tap.beforeFirst(func(r wireRequest) bool { return stores(r) && !r.dryRun }, func() {
			editAs(kubectlSet, deploymentOf(name),
				`[{"op":"add","path":"/spec/template/spec/containers/0/env/-","value":{"name":"DEBUG","value":"1"}},
				  {"op":"replace","path":"/spec/template/spec/containers/0/image","value":"nginx:2"}]`)
		})

		labelAs(kubectlLabel, deploymentOf(name), "mine")

		Eventually(s.undoneNotes, undoSettles, undoPoll).Should(And(
			ContainSubstring(mineField+" added by "+kubectlLabel),
			ContainSubstring(variable+" added by "+kubectlSet),
			ContainSubstring(`.spec.template.spec.containers[name="web"].image changed by `+kubectlSet)))
		Expect(s.undone(Default)).To(HaveLen(1))
		live := deploymentNamed(name)
		Expect(live.Labels).NotTo(HaveKey("mine"))
		Expect(live.Spec.Template.Spec.Containers[0].Image).To(Equal("nginx:1"))
		Expect(live.Spec.Template.Spec.Containers[0].Env).To(HaveLen(1))
	})

	It("removes a container and names it once", func() {
		const name, entry = "undo-add-container", `.spec.template.spec.containers[name="debug"]`
		s := undoShop(name)

		editAs(kubectlEdit, deploymentOf(name),
			`[{"op":"add","path":"/spec/template/spec/containers/-","value":{"name":"debug","image":"busybox:1"}}]`)

		Eventually(func() []corev1.Container { return deploymentNamed(name).Spec.Template.Spec.Containers },
			undoWithin, undoPoll).Should(HaveExactElements(HaveField("Name", "web")))
		Eventually(s.undoneNotes, undoWithin, undoPoll).Should(ContainSubstring(entry + " added by " + kubectlEdit))
		Expect(s.undoneNotes(Default)).NotTo(ContainSubstring(entry + "."))
	})

	It("removes a key of a Secret and says no value", func() {
		const name, typed = "undo-add-key", "typed-by-hand"
		encoded := base64.StdEncoding.EncodeToString([]byte(typed))
		secret := &corev1.Secret{ObjectMeta: named(name)}
		s := undoInstance(name, undo, "", always(ownedObject("v1", "Secret", name, `data: user: "c2hvcA=="`)), secret)

		editAs(kubectlEdit, secret.DeepCopy(), fmt.Sprintf(`[{"op":"add","path":"/data/extra","value":%q}]`, encoded))

		Eventually(func(g Gomega) map[string][]byte {
			var live corev1.Secret
			g.Expect(k8sClient.Get(ctx, client.ObjectKeyFromObject(secret), &live)).To(Succeed())
			return live.Data
		}, undoWithin, undoPoll).Should(Equal(map[string][]byte{"user": []byte("shop")}))
		Eventually(s.undoneNotes, undoWithin, undoPoll).Should(ContainSubstring(".data.extra"))
		Expect(s.undoneNotes(Default)).NotTo(Or(ContainSubstring(typed), ContainSubstring(encoded)))
	})

	It("leaves the label of another program and removes the one of kubectl", func() {
		const name = "undo-add-other"
		s := undoSettings(name)
		labelAs(someUI, configMapOf(name), "team")

		labelAs(kubectlLabel, configMapOf(name), "mine")

		Eventually(labelsOf(name), undoWithin, undoPoll).ShouldNot(HaveKey("mine"))
		Consistently(labelsOf(name), undoNever, undoPoll).Should(HaveKeyWithValue("team", "x"))
		Expect(s.undoneNotes(Default)).NotTo(ContainSubstring("team"))
	})

	It("leaves an addition and does not report it without the field", func() {
		const name = "undo-add-none"
		s := undoInstance(name, "", "", always(settings(name, asRendered)), configMapOf(name))
		labelAs(kubectlLabel, configMapOf(name), "mine")

		s.reconcileNow("compare")

		Expect(labelsOf(name)(Default)).To(HaveKey("mine"))
		Expect(apimeta.IsStatusConditionTrue(s.instance(Default).Status.Conditions, status.DriftedCondition)).To(BeFalse())

		By("reporting a changed value beside it")
		editKey(kubectlEdit, name, "one")
		s.reconcileNow("compare again")
		Expect(s.condition(status.DriftedCondition).Message).To(And(
			ContainSubstring(".data.one"), Not(ContainSubstring(mineField))))
	})

	It("does nothing after a restart alone", func() {
		const name = "undo-restart-alone"
		s := undoShop(name)
		s.rolledOut(name)
		before := s.storedWrites("deployments", name)

		restart(name)

		Consistently(func(g Gomega) {
			g.Expect(s.storedWrites("deployments", name)).To(Equal(before))
			g.Expect(s.undone(g)).To(BeEmpty())
		}, undoNever, undoPoll).Should(Succeed())
		Expect(deploymentNamed(name).Spec.Template.Annotations).To(HaveKey(restartMark))
	})

	It("keeps the mark of a restart while it puts other edits of the object back", func() {
		const name = "undo-restart-scale"
		s := undoShop(name)
		restart(name)
		scaleToOne(name)
		labelAs(kubectlLabel, deploymentOf(name), "mine")

		Eventually(func(g Gomega) {
			g.Expect(replicasOf(name)(g)).To(Equal(int32(3)))
			g.Expect(deploymentNamed(name).Labels).NotTo(HaveKey("mine"))
		}, undoWithin, undoPoll).Should(Succeed())
		Consistently(func() map[string]string { return deploymentNamed(name).Spec.Template.Annotations },
			undoNever, undoPoll).Should(HaveKey(restartMark))
		Expect(s.undoneNotes(Default)).NotTo(ContainSubstring("restartedAt"))
	})

	It("leaves an annotation of OPM set by hand and removes the one beside it", func() {
		const name = "undo-note"
		s := undoSettings(name)

		annotate(configMapOf(name), fmt.Sprintf(`{%q:"x","mine":"x"}`, opmNote))

		Eventually(annotationsOf(name), undoWithin, undoPoll).ShouldNot(HaveKey("mine"))
		Consistently(annotationsOf(name), undoNever, undoPoll).Should(HaveKeyWithValue(opmNote, "x"))
		Expect(s.undoneNotes(Default)).NotTo(ContainSubstring(opmNote))
	})

	It("puts an annotation of OPM back that the module sets", func() {
		const name = "undo-note-rendered"
		undoInstance(name, undo, "", always(ownedObject("v1", "ConfigMap", name,
			fmt.Sprintf(`metadata: annotations: %q: "of the module"`, opmNote))), configMapOf(name))

		annotate(configMapOf(name), fmt.Sprintf(`{%q:"by hand"}`, opmNote))

		Eventually(annotationsOf(name), undoWithin, undoPoll).Should(HaveKeyWithValue(opmNote, "of the module"))
	})

	It("leaves a replica count that the module does not set", func() {
		const name = "undo-open-count"
		s := undoInstance(name, undo, "", always(portedDeployment(name, 80)), deploymentOf(name))

		Expect(k8sClient.SubResource("scale").Patch(ctx, deploymentNamed(name),
			client.RawPatch(types.MergePatchType, []byte(`{"spec":{"replicas":4}}`)),
			client.FieldOwner("kubectl"))).To(Succeed())

		Consistently(func(g Gomega) {
			g.Expect(replicasOf(name)(g)).To(Equal(int32(4)))
			g.Expect(s.undone(g)).To(BeEmpty())
		}, undoNever, undoPoll).Should(Succeed())
	})

	It("puts the port of a Service back and names the entry and kubectl edit", func() {
		const name = "undo-service-port"
		s := undoInstance(name, undo, "", always(portedService(name, 80)), &corev1.Service{ObjectMeta: named(name)})

		editPort(serviceNamed(name))

		Eventually(func() []corev1.ServicePort { return serviceNamed(name).Spec.Ports },
			undoWithin, undoPoll).Should(HaveExactElements(HaveField("Port", int32(80))))
		Eventually(s.undoneNotes, undoWithin, undoPoll).Should(And(
			ContainSubstring(`.spec.ports[port=8080,protocol="TCP"]`), ContainSubstring(kubectlEdit)))
	})

	It("puts the port of a container back that another program changed, and names the program", func() {
		const name = "undo-other-port"
		s := undoShop(name)

		editAs(someUI, deploymentOf(name),
			`[{"op":"replace","path":"/spec/template/spec/containers/0/ports/0/containerPort","value":8080}]`)

		Eventually(func() int32 { return portOfDeployment(name) }, undoWithin, undoPoll).Should(Equal(int32(80)))
		Eventually(s.undoneNotes, undoWithin, undoPoll).Should(ContainSubstring(someUI))
	})

	It("takes nothing over while a policy refuses the object, and names it", func() {
		const name = "undo-add-refused"
		s := undoSettings(name)
		s.tap.refuseWhen(writesTo("configmaps", name))
		labelAs(kubectlLabel, configMapOf(name), "mine")
		before := liveConfigMapNamed(name)

		Eventually(func(g Gomega) {
			drifted := apimeta.FindStatusCondition(s.instance(g).Status.Conditions, status.DriftedCondition)
			g.Expect(drifted).NotTo(BeNil())
			g.Expect(drifted.Status).To(Equal(metav1.ConditionTrue))
			g.Expect(drifted.Message).To(ContainSubstring("ConfigMap " + namespace + "/" + name))
		}, undoSettles, undoPoll).Should(Succeed())
		Expect(liveConfigMapNamed(name).ManagedFields).To(Equal(before.ManagedFields))

		By("accepting it again, without a new edit")
		s.tap.refuseWhen(nil)
		Eventually(labelsOf(name), time.Minute, undoPoll).ShouldNot(HaveKey("mine"))
	})

	It("puts the label of a claim back whose disk was made larger, and keeps the size", func() {
		const name = "undo-disk"
		growable(name)
		s := undoInstance(name, undo, "", always(diskOf(name)))
		growByHand(name)

		editAs(kubectlEdit, claimNamed(name), `[{"op":"replace","path":"/metadata/labels/tier","value":"back"}]`)

		Eventually(func(g Gomega) {
			live := claimNamed(name)
			g.Expect(k8sClient.Get(ctx, client.ObjectKeyFromObject(live), live)).To(Succeed())
			g.Expect(live.Labels).To(HaveKeyWithValue("tier", "front"))
			size := live.Spec.Resources.Requests[corev1.ResourceStorage]
			g.Expect(size.String()).To(Equal("2Gi"))
		}, undoWithin, undoPoll).Should(Succeed())
		Eventually(func(g Gomega) bool {
			return apimeta.IsStatusConditionTrue(s.instance(g).Status.Conditions, status.DriftedCondition)
		}, undoWithin, undoPoll).Should(BeFalse())
		Expect(s.undoneNotes(Default)).NotTo(ContainSubstring("storage"))
	})

	Describe("of an object that is deleted", func() {
		It("creates a Service again within seconds", func() {
			const name = "undo-deleted-service"
			service := &corev1.Service{ObjectMeta: named(name)}
			undoInstance(name, undo, "", always(portedService(name, 80)), service)
			before := serviceNamed(name).UID

			deleteNow(service.DeepCopy())

			Eventually(func(g Gomega) types.UID {
				var live corev1.Service
				g.Expect(k8sClient.Get(ctx, client.ObjectKeyFromObject(service), &live)).To(Succeed())
				return live.UID
			}, undoWithin, undoPoll).ShouldNot(Equal(before))
		})

		It("does not run a finished Job again, and the instance stays Healthy", func() {
			const name = "undo-job-finished"
			s := undoInstance(name, undo, "", always(migration(name), threePods(name)), jobOf(name), deploymentOf(name))
			completed(name)
			s.rolledOut(name)

			deleteNow(jobOf(name))

			Eventually(func(g Gomega) []string {
				Expect(s.healthy(g)).To(BeTrue(), "Healthy moved")
				return inventoryNames(s.instance(g).Status.Inventory)
			}, undoSettles, undoPoll).Should(ConsistOf("Deployment/" + name))
			Consistently(func(g Gomega) {
				g.Expect(jobExists(name)).To(BeFalse())
				g.Expect(s.healthy(g)).To(BeTrue())
			}, undoNever, undoPoll).Should(Succeed())

			By("another object becoming unhealthy later")
			live := deploymentNamed(name)
			live.Status.AvailableReplicas, live.Status.ReadyReplicas = 0, 0
			Expect(k8sClient.Status().Update(ctx, live)).To(Succeed())
			s.reconcileNow("judge health")
			Eventually(s.healthy, undoSettles, undoPoll).Should(BeFalse())
			s.reconcileNow("compare")
			Consistently(func() bool { return jobExists(name) }, undoNever, undoPoll).Should(BeFalse())
		})

		It("does not run a Job again that is deleted as soon as it finished, in an app that does not work", func() {
			const name = "undo-job-at-once"
			s := undoInstance(name, undo, "", always(migration(name), threePods(name)), jobOf(name), deploymentOf(name))

			completed(name)
			deleteNow(jobOf(name))

			Consistently(func() bool { return jobExists(name) }, undoNever, undoPoll).Should(BeFalse())
			s.reconcileNow("compare")
			Consistently(func() bool { return jobExists(name) }, undoNever, undoPoll).Should(BeFalse())
		})

		It("creates a Job again that had not finished", func() {
			const name = "undo-job-running"
			s := undoInstance(name, undo, "", always(migration(name)), jobOf(name))
			Expect(s.healthy(Default)).To(BeFalse())
			job := jobOf(name)
			Expect(k8sClient.Get(ctx, client.ObjectKeyFromObject(job), job)).To(Succeed())

			deleteNow(jobOf(name))

			Eventually(func(g Gomega) types.UID {
				live := jobOf(name)
				g.Expect(k8sClient.Get(ctx, client.ObjectKeyFromObject(live), live)).To(Succeed())
				return live.UID
			}, undoSettles, undoPoll).ShouldNot(Equal(job.UID))
		})
	})
})

var _ = Describe("Drift detection without Undo", func() {
	// subject is an instance whose client refuses the dry runs of an object
	// once refuse is set.
	subject := func(name string) (s takeBackSubject, refuse *atomic.Bool) {
		GinkgoHelper()
		refuse = &atomic.Bool{}
		inner, err := client.NewWithWatch(cfg, client.Options{Scheme: k8sClient.Scheme()})
		Expect(err).NotTo(HaveOccurred())
		return takeBackInstance(name, interceptor.NewClient(inner, interceptor.Funcs{Patch: func(
			ctx context.Context, c client.WithWatch, obj client.Object, p client.Patch, opts ...client.PatchOption,
		) error {
			if refuse.Load() && obj.GetName() == name && len((&client.PatchOptions{}).ApplyOptions(opts).DryRun) > 0 {
				return apierrors.NewInvalid(schema.GroupKind{Kind: "ConfigMap"}, name, nil)
			}
			return c.Patch(ctx, obj, p, opts...)
		}}), &actionRecorder{}), refuse
	}
	driftFailures := func(name string) int64 {
		GinkgoHelper()
		counters := instanceStatus(types.NamespacedName{Name: name, Namespace: namespace}).FailureCounters
		if counters == nil {
			return 0
		}
		return counters.Drift
	}

	It("does not fail for a claim that was made larger, and does not name it", func() {
		const name = "drift-disk"
		growable(name)
		s, _ := subject(name)
		s.reconcile(rendered(diskOf(name)))
		s.expectReady()
		growByHand(name)

		s.reconcile(rendered(diskOf(name)))

		s.expectReady()
		Expect(driftFailures(name)).To(BeZero())
		conditions, _ := s.state()
		Expect(apimeta.IsStatusConditionTrue(conditions, status.DriftedCondition)).To(BeFalse())
	})

	It("names an edited object beside one that the API server refuses, and counts the failure", func() {
		const name, other = "drift-refused", "drift-refused-other"
		s, refuse := subject(name)
		DeferCleanup(func() { removeConfigMaps(name, other) })
		both := rendered(settings(name, asRendered), settings(other, asRendered))
		s.reconcile(both)
		s.expectReady()
		refuse.Store(true)

		s.reconcile(both)
		Expect(driftFailures(name)).To(Equal(int64(1)))
		Expect(driftCondition(types.NamespacedName{Name: name, Namespace: namespace})).To(
			Or(BeNil(), HaveField("Status", metav1.ConditionFalse)), "nothing else differs")

		editKey(kubectlEdit, other, "one")
		s.reconcile(both)

		s.expectReady()
		Expect(driftFailures(name)).To(Equal(int64(2)))
		drifted := driftCondition(types.NamespacedName{Name: name, Namespace: namespace})
		Expect(drifted).NotTo(BeNil())
		Expect(drifted.Status).To(Equal(metav1.ConditionTrue))
		Expect(drifted.Message).To(ContainSubstring("ConfigMap " + namespace + "/" + other))
		Expect(keyOf(other, "one")(Default)).To(Equal(byHand), "nothing is put back")
	})
})
