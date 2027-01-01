package apply_test

import (
	"context"
	"errors"
	"strings"
	"sync/atomic"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	"github.com/open-platform-model/library/opm/k8s/labels"
	"github.com/open-platform-model/library/opm/k8s/ownership"

	releasesv1alpha1 "github.com/open-platform-model/opm-controller/api/v1alpha1"
	"github.com/open-platform-model/opm-controller/internal/apply"
)

func invalidMark(kind, name, value string) apply.InvalidMark {
	object := ownership.Object{Kind: kind, Namespace: "default", Name: name}
	if kind == "Job" {
		object.Group = "batch"
	}
	value, inModule := strings.CutSuffix(value, inModule)
	return apply.InvalidMark{Object: object, Value: value, InModule: inModule}
}

// inModule ends the value of a wrong mark that only the module has.
const inModule = " in the module"

var _ = Describe("The plan of an apply and a keep mark with a wrong value", func() {
	create := func(obj client.Object) {
		GinkgoHelper()
		Expect(k8sClient.Create(ctx, obj)).To(Succeed())
		DeferCleanup(func() {
			Expect(client.IgnoreNotFound(k8sClient.Delete(ctx, obj,
				client.PropagationPolicy(metav1.DeletePropagationBackground)))).To(Succeed())
		})
	}

	DescribeTable("names the value that the object has after the apply",
		func(name, live, rendered string, want ...string) {
			create(newUnstructuredConfigMap(name, nil))
			markByHand(newUnstructuredConfigMap(name, nil), live)

			plan, err := apply.Preflight(ctx, k8sClient, k8sClient, apply.PreflightInput{
				Resources: []*unstructured.Unstructured{withMark(newUnstructuredConfigMap(name, nil), rendered)},
			})

			Expect(err).NotTo(HaveOccurred())
			Expect(plan.Apply).To(HaveLen(1), "a wrong value stops nothing")
			Expect(plan.InvalidMarks).To(HaveLen(len(want)))
			for i, value := range want {
				Expect(plan.InvalidMarks[i]).To(Equal(invalidMark("ConfigMap", name, value)))
			}
		},
		Entry("in the cluster", "im-live", "ture", noMark, "ture"),
		Entry("in the render", "im-render", noMark, "True", "True"),
		Entry("in both", "im-both", "ture", "True", "ture"),
		Entry("in the render over an allowed one", "im-over", "true", "ture", "ture"+inModule),
		Entry("in the render over false by hand", "im-over-false", "false", "ture", "ture"),
		Entry("an empty one", "im-empty", "", noMark, ""),
		Entry("with a space", "im-space", "true ", noMark, "true "),
		Entry("set by hand over the true of the render", "im-true", "ture", "true", "ture"),
		Entry("set by hand over the false of the render", "im-false", "ture", "false", "ture"),
		Entry("true", "im-allowed-true", "true", noMark),
		Entry("false", "im-allowed-false", "false", noMark),
		Entry("no mark", "im-none", noMark, noMark),
	)

	// The controller wrote the wrong value, so its apply takes it off again.
	It("names nothing when the render takes its own wrong value away", func() {
		written := withMark(newUnstructuredConfigMap("im-gone", nil), "ture")
		DeferCleanup(func() {
			Expect(client.IgnoreNotFound(k8sClient.Delete(ctx, written.DeepCopy()))).To(Succeed())
		})
		Expect(k8sClient.Patch(ctx, written.DeepCopy(), client.Apply, //nolint:staticcheck // the apply Flux sends
			client.FieldOwner("opm-controller"), client.ForceOwnership)).To(Succeed())

		plan, err := apply.Preflight(ctx, k8sClient, k8sClient, apply.PreflightInput{
			Resources: []*unstructured.Unstructured{newUnstructuredConfigMap("im-gone", nil)},
		})
		Expect(err).NotTo(HaveOccurred())
		Expect(plan.InvalidMarks).To(BeEmpty())
	})

	It("names the rendered value of an object that is not there yet", func() {
		plan, err := apply.Preflight(ctx, k8sClient, k8sClient, apply.PreflightInput{
			Resources: []*unstructured.Unstructured{withMark(newUnstructuredConfigMap("im-new", nil), "ture")},
		})
		Expect(err).NotTo(HaveOccurred())
		Expect(plan.InvalidMarks).To(Equal([]apply.InvalidMark{invalidMark("ConfigMap", "im-new", "ture")}))
	})

	// The app brings a webhook whose server is down, so the apply goes on
	// without the live object.
	It("names the rendered value of an object that cannot be read", func() {
		realClient, err := client.NewWithWatch(cfg, client.Options{Scheme: k8sClient.Scheme()})
		Expect(err).NotTo(HaveOccurred())
		unreadable := interceptor.NewClient(realClient, interceptor.Funcs{
			Get: func(context.Context, client.WithWatch, client.ObjectKey, client.Object, ...client.GetOption) error {
				return apierrors.NewInternalError(errors.New("conversion webhook failed: connection refused"))
			},
		})
		plan, err := apply.Preflight(ctx, unreadable, k8sClient, apply.PreflightInput{
			Resources: []*unstructured.Unstructured{withMark(newUnstructuredConfigMap("im-unread", nil), "ture")},
			Render: []*unstructured.Unstructured{{Object: map[string]any{
				"apiVersion": "admissionregistration.k8s.io/v1", "kind": "ValidatingWebhookConfiguration",
				"metadata": map[string]any{"name": "im-unread"},
			}}},
		})
		Expect(err).NotTo(HaveOccurred())
		Expect(plan.InvalidMarks).To(Equal([]apply.InvalidMark{invalidMark("ConfigMap", "im-unread", "ture")}))
	})

	// The app brings a webhook whose server is down, so the dry run gives no
	// answer and the apply goes on.
	DescribeTable("names the value that the object will have when the dry run gives no answer",
		func(name, live, rendered string, want ...string) {
			create(newUnstructuredConfigMap(name, nil))
			markByHand(newUnstructuredConfigMap(name, nil), live)
			realClient, err := client.NewWithWatch(cfg, client.Options{Scheme: k8sClient.Scheme()})
			Expect(err).NotTo(HaveOccurred())
			silent := interceptor.NewClient(realClient, interceptor.Funcs{
				Patch: func(context.Context, client.WithWatch, client.Object, client.Patch, ...client.PatchOption) error {
					return apierrors.NewInternalError(errors.New("failed calling webhook: connection refused"))
				},
			})

			plan, err := apply.Preflight(ctx, k8sClient, silent, apply.PreflightInput{
				Resources: []*unstructured.Unstructured{withMark(newUnstructuredConfigMap(name, nil), rendered)},
				Render: []*unstructured.Unstructured{{Object: map[string]any{
					"apiVersion": "admissionregistration.k8s.io/v1", "kind": "ValidatingWebhookConfiguration",
					"metadata": map[string]any{"name": name},
				}}},
			})

			Expect(err).NotTo(HaveOccurred())
			Expect(plan.Apply).To(HaveLen(1))
			Expect(plan.InvalidMarks).To(HaveLen(len(want)))
			for i, value := range want {
				Expect(plan.InvalidMarks[i]).To(Equal(invalidMark("ConfigMap", name, value)))
			}
		},
		Entry("only in the cluster", "im-silent-live", "ture", noMark, "ture"),
		Entry("only in the render", "im-silent-render", noMark, "True", "True"),
		Entry("in the render over an allowed one", "im-silent-over", "true", "True", "True"+inModule),
		Entry("set by hand over the true of the render", "im-silent-true", "ture", "true", "ture"),
	)

	It("sends no request more for a marked object than for one without a mark", func() {
		realClient, err := client.NewWithWatch(cfg, client.Options{Scheme: k8sClient.Scheme()})
		Expect(err).NotTo(HaveOccurred())
		var requests atomic.Int32
		counting := interceptor.NewClient(realClient, interceptor.Funcs{
			Get: func(
				ctx context.Context, c client.WithWatch, key client.ObjectKey, obj client.Object, opts ...client.GetOption,
			) error {
				requests.Add(1)
				return c.Get(ctx, key, obj, opts...)
			},
			List: func(
				ctx context.Context, c client.WithWatch, list client.ObjectList, opts ...client.ListOption,
			) error {
				requests.Add(1)
				return c.List(ctx, list, opts...)
			},
			Patch: func(
				ctx context.Context, c client.WithWatch, obj client.Object, p client.Patch, opts ...client.PatchOption,
			) error {
				requests.Add(1)
				return c.Patch(ctx, obj, p, opts...)
			},
		})
		sent := func(name, mark string) int32 {
			create(newUnstructuredConfigMap(name, nil))
			markByHand(newUnstructuredConfigMap(name, nil), mark)
			requests.Store(0)
			_, err := apply.Preflight(ctx, counting, counting, apply.PreflightInput{
				Resources: []*unstructured.Unstructured{newUnstructuredConfigMap(name, nil)},
			})
			Expect(err).NotTo(HaveOccurred())
			return requests.Load()
		}
		Expect(sent("im-count-wrong", "ture")).To(Equal(sent("im-count-none", noMark)))
	})

	Describe("of a finished Job whose update is refused", func() {
		job := func(name, image string) *unstructured.Unstructured {
			return &unstructured.Unstructured{Object: map[string]any{
				"apiVersion": "batch/v1", "kind": "Job",
				"metadata": map[string]any{"name": name, "namespace": "default"},
				"spec": map[string]any{"template": map[string]any{"spec": map[string]any{
					"restartPolicy": "Never",
					"containers":    []any{map[string]any{"name": "run", "image": image}},
				}}},
			}}
		}
		finished := func(name string) {
			GinkgoHelper()
			create(job(name, "busybox:1"))
			var live batchv1.Job
			Expect(k8sClient.Get(ctx, client.ObjectKey{Namespace: "default", Name: name}, &live)).To(Succeed())
			now := metav1.Now()
			live.Status.StartTime, live.Status.CompletionTime, live.Status.Succeeded = &now, &now, 1
			live.Status.Conditions = []batchv1.JobCondition{
				{Type: batchv1.JobSuccessCriteriaMet, Status: corev1.ConditionTrue, LastTransitionTime: now},
				{Type: batchv1.JobComplete, Status: corev1.ConditionTrue, LastTransitionTime: now},
			}
			Expect(k8sClient.Status().Update(ctx, &live)).To(Succeed())
		}
		plan := func(unchanged bool, resource *unstructured.Unstructured) *apply.Plan {
			GinkgoHelper()
			plan, err := apply.Preflight(ctx, k8sClient, k8sClient, apply.PreflightInput{
				Resources:     []*unstructured.Unstructured{resource},
				Own:           func(*unstructured.Unstructured) bool { return true },
				UnchangedTask: func(*unstructured.Unstructured) (bool, bool) { return unchanged, true },
			})
			Expect(err).NotTo(HaveOccurred())
			return plan
		}

		It("names the mark of one that is left as it is", func() {
			finished("im-job-left")
			markByHand(job("im-job-left", "busybox:1"), "ture")

			got := plan(true, job("im-job-left", "busybox:2"))

			Expect(got.Apply).To(BeEmpty(), "the Job is left as it is")
			Expect(got.Replace).To(BeEmpty())
			Expect(got.InvalidMarks).To(Equal([]apply.InvalidMark{invalidMark("Job", "im-job-left", "ture")}))
		})

		It("names no mark of one that is replaced, because the new Job has none", func() {
			finished("im-job-by-hand")
			markByHand(job("im-job-by-hand", "busybox:1"), "ture")

			got := plan(false, job("im-job-by-hand", "busybox:2"))

			Expect(got.Replace).To(HaveLen(1), "the wrong mark does not hold a changed task")
			Expect(got.InvalidMarks).To(BeEmpty())
		})

		It("names no mark of one that is replaced, also when the render says false", func() {
			finished("im-job-false")
			markByHand(job("im-job-false", "busybox:1"), "ture")

			got := plan(false, withMark(job("im-job-false", "busybox:2"), "false"))

			Expect(got.Replace).To(HaveLen(1), "the wrong mark does not hold a changed task")
			Expect(got.InvalidMarks).To(BeEmpty(), "the mark goes with the old Job")
		})

		// The new Job is another object, so nothing that stands on the old one
		// holds back what the module writes.
		for _, c := range []struct{ name, byHand, rendered string }{
			{"im-job-new-true", "ture", "true"}, {"im-job-new-false", "true", "false"},
		} {
			It("gives the new Job the value of the module: "+c.name, func() {
				finished(c.name)
				markByHand(job(c.name, "busybox:1"), c.byHand)

				got := plan(false, withMark(job(c.name, "busybox:2"), c.rendered))

				Expect(got.Replace).To(HaveLen(1))
				Expect(got.Apply).To(HaveLen(1))
				Expect(got.Apply[0].GetAnnotations()).To(HaveKeyWithValue(keepMark, c.rendered))
				Expect(got.InvalidMarks).To(BeEmpty())
			})
		}

		It("names the value of the module for one that is left as it is", func() {
			finished("im-job-left-module")

			got := plan(true, withMark(job("im-job-left-module", "busybox:2"), "ture"))

			Expect(got.Apply).To(BeEmpty())
			Expect(got.InvalidMarks).To(Equal([]apply.InvalidMark{invalidMark("Job", "im-job-left-module", "ture"+inModule)}))
		})

		It("names the mark that the render brings to one that is replaced", func() {
			finished("im-job-replaced")

			got := plan(false, withMark(job("im-job-replaced", "busybox:2"), "ture"))

			Expect(got.Replace).To(HaveLen(1), "the wrong mark does not hold a changed task")
			Expect(got.InvalidMarks).To(Equal([]apply.InvalidMark{invalidMark("Job", "im-job-replaced", "ture")}))
		})
	})
})

var _ = Describe("The result of a prune and a keep mark with a wrong value", func() {
	It("names the own object that the mark held, and not another instance's", func() {
		stale := make([]releasesv1alpha1.InventoryEntry, 0, 4)
		for _, o := range []struct{ name, uuid, mark string }{
			{"im-prune-own", testOwnerUUID, "ture"},
			{"im-prune-theirs", "00000000-0000-0000-0000-0000000000bb", "ture"},
			{"im-prune-allowed", testOwnerUUID, "true"},
			{"im-prune-plain", testOwnerUUID, "false"},
		} {
			lbls := ownedLabels()
			lbls[labels.ModuleInstanceUUID] = o.uuid
			cm := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{
				Name: o.name, Namespace: "default", Labels: lbls, Annotations: map[string]string{keepMark: o.mark},
			}}
			Expect(k8sClient.Create(ctx, cm)).To(Succeed())
			DeferCleanup(func() { Expect(client.IgnoreNotFound(k8sClient.Delete(ctx, cm))).To(Succeed()) })
			stale = append(stale, releasesv1alpha1.InventoryEntry{
				Kind: "ConfigMap", Version: "v1", Namespace: "default", Name: o.name})
		}

		result, err := apply.Prune(ctx, k8sClient, []string{testOwnerUUID}, stale, apply.PruneOptions{})

		Expect(err).NotTo(HaveOccurred())
		Expect(result.Deleted).To(Equal(1), "only the one with the value false goes")
		Expect(result.Left).To(HaveLen(3))
		liveConfigMap("im-prune-own")
		liveConfigMap("im-prune-theirs")
		Expect(result.InvalidMarks).To(Equal([]apply.InvalidMark{invalidMark("ConfigMap", "im-prune-own", "ture")}))
	})

	DescribeTable("names a claim whether data may be deleted or not",
		func(name string, opts apply.PruneOptions) {
			createClaim(name, ownedLabels())
			claim := &unstructured.Unstructured{}
			claim.SetAPIVersion("v1")
			claim.SetKind("PersistentVolumeClaim")
			claim.SetNamespace("default")
			claim.SetName(name)
			markByHand(claim, "ture")

			result, err := apply.Prune(ctx, k8sClient, []string{testOwnerUUID},
				[]releasesv1alpha1.InventoryEntry{claimEntry(name)}, opts)

			Expect(err).NotTo(HaveOccurred())
			Expect(claimDeleteRequested(name)).To(BeFalse())
			Expect(result.InvalidMarks).To(Equal([]apply.InvalidMark{invalidMark("PersistentVolumeClaim", name, "ture")}))
		},
		Entry("while data is kept", "im-claim-keep", apply.PruneOptions{}),
		Entry("when data may be deleted", "im-claim-delete", apply.PruneOptions{DeleteData: true}),
	)
})
