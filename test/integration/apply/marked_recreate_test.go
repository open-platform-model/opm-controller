package apply_test

import (
	"context"
	"errors"
	"sync"

	fluxssa "github.com/fluxcd/pkg/ssa"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	"github.com/open-platform-model/library/opm/k8s/ownership"

	"github.com/open-platform-model/opm-controller/internal/apply"
)

// keepMark is the annotation as a user writes it.
const keepMark = "opmodel.dev/keep"

// noMark says that an object does not carry the annotation at all, which an
// empty value does.
const noMark = "<none>"

// withMark sets the mark on a rendered object.
func withMark(obj *unstructured.Unstructured, value string) *unstructured.Unstructured {
	if value != noMark {
		obj.SetAnnotations(map[string]string{keepMark: value})
	}
	return obj
}

// markByHand sets the mark on the live object as kubectl does.
func markByHand(obj *unstructured.Unstructured, value string) {
	GinkgoHelper()
	if value == noMark {
		return
	}
	patch := []byte(`{"metadata":{"annotations":{"` + keepMark + `":"` + value + `"}}}`)
	Expect(k8sClient.Patch(ctx, obj.DeepCopy(), client.RawPatch(types.MergePatchType, patch),
		client.FieldOwner("kubectl-annotate"))).To(Succeed())
}

// deleteRecorder names the objects a resource manager sends a delete for.
type deleteRecorder struct {
	mu   sync.Mutex
	sent []string
}

func (r *deleteRecorder) names() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]string(nil), r.sent...)
}

// recordingManager is a resource manager whose deletes are recorded where
// they leave for the API server.
func recordingManager() (*fluxssa.ResourceManager, *deleteRecorder) {
	GinkgoHelper()
	recorder := &deleteRecorder{}
	realClient, err := client.NewWithWatch(cfg, client.Options{Scheme: k8sClient.Scheme()})
	Expect(err).NotTo(HaveOccurred())
	return apply.NewResourceManager(interceptor.NewClient(realClient, interceptor.Funcs{
		Delete: func(ctx context.Context, c client.WithWatch, obj client.Object, opts ...client.DeleteOption) error {
			recorder.mu.Lock()
			recorder.sent = append(recorder.sent, obj.GetObjectKind().GroupVersionKind().Kind+"/"+obj.GetName())
			recorder.mu.Unlock()
			return c.Delete(ctx, obj, opts...)
		},
	}), "opm-controller"), recorder
}

func expectMarkedKept(err error, kind, name string) {
	GinkgoHelper()
	kept, ok := errors.AsType[*apply.MarkedKeptError](err)
	Expect(ok).To(BeTrue(), "want a MarkedKeptError, got %v", err)
	Expect(kept.Object).To(Equal(ownership.Object{Kind: kind, Namespace: "default", Name: name}))
	Expect(err.Error()).To(ContainSubstring(name))
	Expect(err.Error()).To(ContainSubstring(keepMark))
}

var _ = Describe("Apply with force and an object marked with opmodel.dev/keep", func() {
	var (
		rm      *fluxssa.ResourceManager
		deletes *deleteRecorder
	)
	force := apply.ApplyOptions{Force: true}

	BeforeEach(func() {
		rm, deletes = recordingManager()
	})

	create := func(objects ...*unstructured.Unstructured) {
		GinkgoHelper()
		_, err := apply.Apply(ctx, rm, objects, apply.ApplyOptions{})
		Expect(err).NotTo(HaveOccurred())
		for _, obj := range objects {
			DeferCleanup(func() { Expect(client.IgnoreNotFound(k8sClient.Delete(ctx, obj.DeepCopy()))).To(Succeed()) })
		}
	}
	preflight := func(
		c client.Client, render []*unstructured.Unstructured, resources ...*unstructured.Unstructured,
	) (*apply.Plan, error) {
		return apply.Preflight(ctx, k8sClient, c, apply.PreflightInput{Resources: resources, Render: render, Force: true})
	}

	DescribeTable("the check before the first write goes by the mark in the cluster and in the render",
		func(name, live, rendered string, kept bool) {
			create(desiredImmutableConfigMap(name, "old"))
			markByHand(newUnstructuredConfigMap(name, nil), live)
			before := liveConfigMap(name)
			next := withMark(desiredImmutableConfigMap(name, "new"), rendered)

			plan, err := preflight(k8sClient, nil, next)

			if kept {
				refused, ok := errors.AsType[*apply.RefusedError](err)
				Expect(ok).To(BeTrue(), "want a RefusedError, got %v", err)
				Expect(refused.Messages).To(HaveLen(1))
				Expect(refused.Messages[0]).To(ContainSubstring("ConfigMap default/" + name))
				Expect(refused.Messages[0]).To(ContainSubstring(keepMark))
				Expect(refused.Messages[0]).To(ContainSubstring("field is immutable"), "the answer of the API server")
				Expect(apierrors.IsInvalid(err)).To(BeTrue(), "the API server's status stays readable")
				return
			}
			Expect(err).NotTo(HaveOccurred())
			_, _, err = plan.Run(ctx, k8sClient, k8sClient, rm, force)
			Expect(err).NotTo(HaveOccurred())
			after := liveConfigMap(name)
			Expect(after.UID).NotTo(Equal(before.UID), "without a mark it is created again as before")
			Expect(after.Data).To(HaveKeyWithValue("key", "new"))
		},
		Entry("true in the cluster", "mr-live", "true", noMark, true),
		Entry("true in the render", "mr-render", noMark, "true", true),
		Entry("true in both", "mr-both", "true", "true", true),
		Entry("true in the cluster, false in the render", "mr-live-only", "true", "false", true),
		Entry("false in the cluster, true in the render", "mr-render-only", "false", "true", true),
		Entry("a typing error in the cluster", "mr-typo-live", "ture", noMark, true),
		Entry("a typing error in the render", "mr-typo-render", noMark, "ture", true),
		Entry("False with a capital letter", "mr-capital", "False", noMark, true),
		Entry("an empty value", "mr-empty", "", noMark, true),
		Entry("no mark", "mr-none", noMark, noMark, false),
		Entry("false in the cluster", "mr-false-live", "false", noMark, false),
		Entry("false in the render", "mr-false-render", noMark, "false", false),
	)

	It("is refused for another kind too, together with every other marked object", func() {
		deployment := func(app string) *unstructured.Unstructured {
			labels := map[string]any{"app": app}
			return &unstructured.Unstructured{Object: map[string]any{
				"apiVersion": "apps/v1", "kind": "Deployment",
				"metadata": map[string]any{"name": "mr-deployment", "namespace": "default"},
				"spec": map[string]any{
					"selector": map[string]any{"matchLabels": labels},
					"template": map[string]any{
						"metadata": map[string]any{"labels": labels},
						"spec":     map[string]any{"containers": []any{map[string]any{"name": "c", "image": "busybox"}}},
					},
				},
			}}
		}
		create(deployment("old"), desiredImmutableConfigMap("mr-every", "old"))
		markByHand(deployment("old"), "true")
		markByHand(newUnstructuredConfigMap("mr-every", nil), "true")
		var before appsv1.Deployment
		key := types.NamespacedName{Namespace: "default", Name: "mr-deployment"}
		Expect(k8sClient.Get(ctx, key, &before)).To(Succeed())

		_, err := preflight(k8sClient, nil, deployment("new"), desiredImmutableConfigMap("mr-every", "new"))

		refused, ok := errors.AsType[*apply.RefusedError](err)
		Expect(ok).To(BeTrue(), "want a RefusedError, got %v", err)
		const sentence = ": it is marked with opmodel.dev/keep, so it is not deleted and created again: "
		Expect(refused.Messages).To(ConsistOf(
			HavePrefix("Deployment default/mr-deployment"+sentence),
			HavePrefix("ConfigMap default/mr-every"+sentence),
		))
		var after appsv1.Deployment
		Expect(k8sClient.Get(ctx, key, &after)).To(Succeed())
		Expect(after.UID).To(Equal(before.UID))
	})

	It("is not deleted when the module marks it and a wrong mark is taken off between the check and the write", func() {
		create(desiredImmutableConfigMap("mr-off", "old"))
		markByHand(newUnstructuredConfigMap("mr-off", nil), "ture")
		before := liveConfigMap("mr-off")
		// The data is the same, so the check passes. Then the object is another one.
		plan, err := preflight(k8sClient, nil, withMark(desiredImmutableConfigMap("mr-off", "old"), "true"))
		Expect(err).NotTo(HaveOccurred())
		Expect(plan.Apply[0].GetAnnotations()).NotTo(HaveKey(keepMark), "the mark by hand stays")
		Expect(k8sClient.Delete(ctx, before)).To(Succeed())
		Expect(k8sClient.Create(ctx, desiredImmutableConfigMap("mr-off", "other"))).To(Succeed())
		before = liveConfigMap("mr-off")

		_, _, err = plan.Run(ctx, k8sClient, k8sClient, rm, force)

		Expect(deletes.names()).To(BeEmpty())
		expectMarkedKept(err, "ConfigMap", "mr-off")
		Expect(liveConfigMap("mr-off").UID).To(Equal(before.UID))
	})

	It("is not deleted when it is marked between the check and the write", func() {
		create(desiredImmutableConfigMap("mr-late", "old"))
		before := liveConfigMap("mr-late")
		plan, err := preflight(k8sClient, nil, desiredImmutableConfigMap("mr-late", "new"))
		Expect(err).NotTo(HaveOccurred(), "it has no mark yet")
		markByHand(newUnstructuredConfigMap("mr-late", nil), "true")

		_, _, err = plan.Run(ctx, k8sClient, k8sClient, rm, force)

		Expect(deletes.names()).To(BeEmpty())
		expectMarkedKept(err, "ConfigMap", "mr-late")
		after := liveConfigMap("mr-late")
		Expect(after.UID).To(Equal(before.UID))
		Expect(after.Data).To(HaveKeyWithValue("key", "old"))
	})

	It("is not deleted when only the render marks it and nothing checked it", func() {
		create(desiredImmutableConfigMap("mr-unchecked", "old"))
		before := liveConfigMap("mr-unchecked")

		_, err := apply.Apply(ctx, rm, []*unstructured.Unstructured{
			withMark(desiredImmutableConfigMap("mr-unchecked", "new"), "true"),
		}, force)

		Expect(deletes.names()).To(BeEmpty())
		expectMarkedKept(err, "ConfigMap", "mr-unchecked")
		Expect(liveConfigMap("mr-unchecked").UID).To(Equal(before.UID))
	})

	It("is not deleted as a claim although data may be deleted", func() {
		before := applyClaim(rm, "mr-claim")
		markByHand(desiredClaim("mr-claim", "fast", nil), "true")

		_, err := apply.Apply(ctx, rm, []*unstructured.Unstructured{desiredClaim("mr-claim", "slow", nil)},
			apply.ApplyOptions{Force: true, DeleteData: true})

		Expect(deletes.names()).To(BeEmpty())
		expectMarkedKept(err, "PersistentVolumeClaim", "mr-claim")
		expectClaimKept(before)
	})

	// The dry run of the check meets a webhook of the app that does not
	// answer, so each object is applied on its own.
	DescribeTable("is not deleted when a webhook of the app hid it from the check",
		func(name, live, rendered string) {
			create(desiredImmutableConfigMap(name, "old"),
				newUnstructuredConfigMap(name+"-other", map[string]string{"key": "old"}))
			markByHand(newUnstructuredConfigMap(name, nil), live)
			before := liveConfigMap(name)
			realClient, err := client.NewWithWatch(cfg, client.Options{Scheme: k8sClient.Scheme()})
			Expect(err).NotTo(HaveOccurred())
			down := interceptor.NewClient(realClient, interceptor.Funcs{
				Patch: func(
					ctx context.Context, c client.WithWatch, obj client.Object, p client.Patch, opts ...client.PatchOption,
				) error {
					if obj.GetName() == name {
						return apierrors.NewInternalError(errors.New("failed calling webhook: connection refused"))
					}
					return c.Patch(ctx, obj, p, opts...)
				},
			})
			webhook := &unstructured.Unstructured{Object: map[string]any{
				"apiVersion": "admissionregistration.k8s.io/v1", "kind": "ValidatingWebhookConfiguration",
				"metadata": map[string]any{"name": name},
			}}
			plan, err := preflight(down, []*unstructured.Unstructured{webhook},
				withMark(desiredImmutableConfigMap(name, "new"), rendered),
				newUnstructuredConfigMap(name+"-other", map[string]string{"key": "new"}))
			Expect(err).NotTo(HaveOccurred(), "the check gives no verdict on the object")

			_, _, err = plan.Run(ctx, k8sClient, k8sClient, rm, force)

			Expect(deletes.names()).To(BeEmpty())
			expectMarkedKept(err, "ConfigMap", name)
			Expect(liveConfigMap(name).UID).To(Equal(before.UID))
			Expect(liveConfigMap(name+"-other").Data).To(HaveKeyWithValue("key", "new"), "the rest is applied in turns")
		},
		Entry("marked in the cluster", "mr-hook-live", "true", noMark),
		Entry("marked in the cluster, false in the render", "mr-hook-false", "true", "false"),
		Entry("marked in the render", "mr-hook-render", noMark, "true"),
	)

	It("protects no other object of the same name", func() {
		secret := func(value string) *unstructured.Unstructured {
			return &unstructured.Unstructured{Object: map[string]any{
				"apiVersion": "v1", "kind": "Secret", "immutable": true,
				"metadata": map[string]any{"name": "mr-same", "namespace": "default"},
				"data":     map[string]any{"key": value},
			}}
		}
		create(secret("b2xk"), desiredImmutableConfigMap("mr-same", "same"))

		_, err := apply.Apply(ctx, rm, []*unstructured.Unstructured{
			secret("bmV3"), withMark(desiredImmutableConfigMap("mr-same", "same"), "true"),
		}, force)

		Expect(err).NotTo(HaveOccurred())
		Expect(deletes.names()).To(Equal([]string{"Secret/mr-same"}))
		got := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: "mr-same", Namespace: "default"}}
		Expect(k8sClient.Get(ctx, client.ObjectKeyFromObject(got), got)).To(Succeed())
		Expect(got.Data).To(HaveKeyWithValue("key", []byte("new")))
	})
})
