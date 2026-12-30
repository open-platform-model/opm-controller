package apply_test

import (
	"context"
	"errors"
	"sync/atomic"

	fluxssa "github.com/fluxcd/pkg/ssa"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	"github.com/open-platform-model/opm-controller/internal/apply"
)

// noteKey is another annotation of the module, which an apply writes whatever
// happens to the mark.
const noteKey = "example.com/note"

// editedByHand is what a user writes over a value of the module.
const editedByHand = "by-hand"

// moduleConfigMap is a rendered ConfigMap whose module writes keep as the
// value of the mark, or no mark at all.
func moduleConfigMap(name, value, keep string) *unstructured.Unstructured {
	obj := newUnstructuredConfigMap(name, map[string]string{"key": value})
	annotations := map[string]string{noteKey: value}
	if keep != noMark {
		annotations[keepMark] = keep
	}
	obj.SetAnnotations(annotations)
	return obj
}

// markAs applies only the mark, under the given field manager.
func markAs(manager, name, value string) {
	GinkgoHelper()
	Expect(k8sClient.Patch(ctx, withMark(newUnstructuredConfigMap(name, nil), value),
		client.Apply, //nolint:staticcheck // a server-side apply
		client.FieldOwner(manager), client.ForceOwnership)).To(Succeed())
}

func keepOf(name string) string {
	GinkgoHelper()
	if value, set := liveConfigMap(name).Annotations[keepMark]; set {
		return value
	}
	return noMark
}

// failingReads is a client whose reads of the named object end with err. It
// counts every read.
func failingReads(name string, err error) (client.WithWatch, *atomic.Int32) {
	GinkgoHelper()
	reads := &atomic.Int32{}
	realClient, clientErr := client.NewWithWatch(cfg, client.Options{Scheme: k8sClient.Scheme()})
	Expect(clientErr).NotTo(HaveOccurred())
	return interceptor.NewClient(realClient, interceptor.Funcs{
		Get: func(
			ctx context.Context, c client.WithWatch, key client.ObjectKey, obj client.Object, opts ...client.GetOption,
		) error {
			reads.Add(1)
			if err != nil && key.Name == name {
				return err
			}
			return c.Get(ctx, key, obj, opts...)
		},
	}), reads
}

var _ = Describe("A module that writes opmodel.dev/keep false", func() {
	var rm *fluxssa.ResourceManager

	BeforeEach(func() {
		rm = apply.NewResourceManager(k8sClient, "opm-controller")
	})

	applied := func(obj *unstructured.Unstructured) {
		GinkgoHelper()
		_, err := apply.Apply(ctx, rm, []*unstructured.Unstructured{obj}, apply.ApplyOptions{})
		Expect(err).NotTo(HaveOccurred())
	}
	cleanup := func(obj client.Object) {
		DeferCleanup(func() { Expect(client.IgnoreNotFound(k8sClient.Delete(ctx, obj))).To(Succeed()) })
	}

	DescribeTable("takes off only a mark that nobody set by hand",
		func(name, first string, change func(name string), want string, invalid ...string) {
			cleanup(newUnstructuredConfigMap(name, nil))
			applied(moduleConfigMap(name, "old", first))
			change(name)
			before := liveConfigMap(name).UID
			next := moduleConfigMap(name, "new", "false")
			rendered := next.DeepCopy()

			plan, err := apply.Preflight(ctx, k8sClient, k8sClient, apply.PreflightInput{
				Resources: []*unstructured.Unstructured{next},
			})
			Expect(err).NotTo(HaveOccurred())
			Expect(next).To(Equal(rendered), "the render is not changed")
			_, _, err = plan.Run(ctx, k8sClient, k8sClient, rm, apply.ApplyOptions{})
			Expect(err).NotTo(HaveOccurred())

			live := liveConfigMap(name)
			Expect(live.UID).To(Equal(before))
			Expect(keepOf(name)).To(Equal(want))
			Expect(live.Data).To(HaveKeyWithValue("key", "new"), "the other changes are applied")
			Expect(live.Annotations).To(HaveKeyWithValue(noteKey, "new"), "the other annotations are applied")
			Expect(plan.InvalidMarks).To(HaveLen(len(invalid)))
			for i, value := range invalid {
				Expect(plan.InvalidMarks[i]).To(Equal(invalidMark("ConfigMap", name, value)))
			}
		},
		Entry("set by hand over a false", "mf-hand", "false",
			func(name string) { markByHand(newUnstructuredConfigMap(name, nil), "true") }, "true"),
		Entry("set by hand where the module wrote no mark before", "mf-hand-new", noMark,
			func(name string) { markByHand(newUnstructuredConfigMap(name, nil), "true") }, "true"),
		Entry("set by hand with a server-side apply", "mf-hand-ssa", "false",
			func(name string) { markAs("kubectl", name, "true") }, "true"),
		Entry("set by an earlier version and by hand", "mf-both", "true",
			func(name string) { markAs("kubectl", name, "true") }, "true"),
		Entry("a typing error by hand", "mf-typo", "false",
			func(name string) { markByHand(newUnstructuredConfigMap(name, nil), "ture") }, "ture", "ture"),
		Entry("an empty value by hand", "mf-empty", "false",
			func(name string) { markByHand(newUnstructuredConfigMap(name, nil), "") }, "", ""),
		Entry("with no record of who set it", "mf-unknown", "true",
			func(name string) {
				Expect(k8sClient.Patch(ctx, newUnstructuredConfigMap(name, nil),
					client.RawPatch(types.MergePatchType, []byte(`{"metadata":{"managedFields":[{}]}}`)))).To(Succeed())
			}, "true"),
		Entry("set by an earlier version only", "mf-module", "true", func(string) {}, "false"),
		Entry("a typing error of an earlier version", "mf-module-typo", "ture", func(string) {}, "false"),
		Entry("set by an earlier version under the CLI", "mf-cli", noMark,
			func(name string) { markAs("opm-cli", name, "true") }, "false"),
		Entry("false by hand", "mf-hand-false", noMark,
			func(name string) { markByHand(newUnstructuredConfigMap(name, nil), "false") }, "false"),
		Entry("no mark", "mf-none", noMark, func(string) {}, "false"),
	)

	It("is written to an object that does not exist", func() {
		cleanup(newUnstructuredConfigMap("mf-created", nil))
		plan, err := apply.Preflight(ctx, k8sClient, k8sClient, apply.PreflightInput{
			Resources: []*unstructured.Unstructured{moduleConfigMap("mf-created", "new", "false")},
		})
		Expect(err).NotTo(HaveOccurred())
		_, _, err = plan.Run(ctx, k8sClient, k8sClient, rm, apply.ApplyOptions{})
		Expect(err).NotTo(HaveOccurred())
		Expect(keepOf("mf-created")).To(Equal("false"))
	})

	It("is written to an object of a kind that the same apply defines", func() {
		plan, err := apply.Preflight(ctx, k8sClient, k8sClient, apply.PreflightInput{
			Resources: []*unstructured.Unstructured{
				newTestCRD("keepfalse.example.com", "Widget", "widgets"),
				withMark(newTestCustomResource("keepfalse.example.com", "Widget", "mf-widget"), "false"),
			},
		})
		Expect(err).NotTo(HaveOccurred())
		Expect(plan.Apply).To(HaveLen(2))
		Expect(plan.Apply[1].GetAnnotations()).To(HaveKeyWithValue(keepMark, "false"), "it cannot exist yet")
	})

	// Two applies go on without the live object: one that brings a webhook,
	// whose server may be what is broken, and one that brings RBAC objects,
	// which may give the account the right to read.
	Describe("over an object that cannot be read", func() {
		serverError := apierrors.NewInternalError(errors.New("conversion webhook failed: connection refused"))
		forbidden := apierrors.NewForbidden(corev1.Resource("configmaps"), "x", errors.New("no right to get it"))
		withWebhook := func(name string) apply.PreflightInput {
			return apply.PreflightInput{Render: []*unstructured.Unstructured{{Object: map[string]any{
				"apiVersion": "admissionregistration.k8s.io/v1", "kind": "ValidatingWebhookConfiguration",
				"metadata": map[string]any{"name": name},
			}}}}
		}
		withRole := func(name string) apply.PreflightInput {
			role := &unstructured.Unstructured{Object: map[string]any{
				"apiVersion": "rbac.authorization.k8s.io/v1", "kind": "Role",
				"metadata": map[string]any{"name": name, "namespace": "default"},
			}}
			cleanup(role.DeepCopy())
			return apply.PreflightInput{Resources: []*unstructured.Unstructured{role}}
		}

		DescribeTable("is left out, and any other value is applied",
			func(
				name string, in func(string) apply.PreflightInput, readErr error, live, rendered, want string, invalid ...string,
			) {
				cleanup(newUnstructuredConfigMap(name, nil))
				applied(newUnstructuredConfigMap(name, map[string]string{"key": "old"}))
				markByHand(newUnstructuredConfigMap(name, nil), live)
				unreadable, reads := failingReads(name, readErr)
				next := moduleConfigMap(name, "new", rendered)
				before := next.DeepCopy()
				input := in(name)
				input.Resources = append(input.Resources, next)

				plan, err := apply.Preflight(ctx, unreadable, k8sClient, input)
				Expect(err).NotTo(HaveOccurred(), "the apply goes on")
				Expect(reads.Load()).To(BeNumerically(">", 0), "the read was tried")
				Expect(next).To(Equal(before), "the render is not changed")
				_, _, err = plan.Run(ctx, k8sClient, k8sClient, rm, apply.ApplyOptions{})
				Expect(err).NotTo(HaveOccurred())

				Expect(keepOf(name)).To(Equal(want))
				Expect(liveConfigMap(name).Data).To(HaveKeyWithValue("key", "new"))
				Expect(liveConfigMap(name).Annotations).To(HaveKeyWithValue(noteKey, "new"))
				Expect(plan.InvalidMarks).To(HaveLen(len(invalid)))
				for i, value := range invalid {
					Expect(plan.InvalidMarks[i]).To(Equal(invalidMark("ConfigMap", name, value)))
				}
			},
			Entry("a server error, marked by hand", "mf-hook-hand", withWebhook, serverError, "true", "false", "true"),
			Entry("a server error, a typing error by hand", "mf-hook-typo",
				withWebhook, serverError, "ture", "false", "ture", "ture"),
			Entry("a server error, no mark", "mf-hook-none", withWebhook, serverError, noMark, "false", noMark),
			Entry("a server error, the module writes true", "mf-hook-true", withWebhook, serverError, noMark, "true", "true"),
			Entry("no right, marked by hand", "mf-role-hand", withRole, forbidden, "true", "false", "true"),
			Entry("no right, the module writes true", "mf-role-true", withRole, forbidden, noMark, "true", "true"),
		)
	})

	Describe("in the drift check", func() {
		DescribeTable("goes by what an apply would send",
			func(name, first string, change func(name string), drifted bool) {
				cleanup(newUnstructuredConfigMap(name, nil))
				applied(moduleConfigMap(name, "same", first))
				change(name)
				resource := moduleConfigMap(name, "same", "false")
				rendered := resource.DeepCopy()

				result, err := apply.DetectDrift(ctx, rm, []*unstructured.Unstructured{resource})

				Expect(err).NotTo(HaveOccurred())
				Expect(resource).To(Equal(rendered), "the render is not changed")
				Expect(result.Missing).To(BeEmpty())
				Expect(result.Drifted).To(Equal(drifted))
				if drifted {
					Expect(result.Names()).To(Equal([]string{"ConfigMap default/" + name}))
				} else {
					Expect(result.Names()).To(BeEmpty())
				}
			},
			Entry("as applied", "md-same", "false", func(string) {}, false),
			Entry("marked by hand", "md-hand", "false",
				func(name string) { markByHand(newUnstructuredConfigMap(name, nil), "true") }, false),
			Entry("a typing error by hand", "md-typo", "false",
				func(name string) { markByHand(newUnstructuredConfigMap(name, nil), "ture") }, false),
			Entry("no annotation in the cluster", "md-lacks", noMark, func(string) {}, false),
			Entry("no annotation in the cluster, and a changed key", "md-lacks-data", noMark, func(name string) {
				cm := liveConfigMap(name)
				cm.Data["key"] = editedByHand
				Expect(k8sClient.Update(ctx, cm)).To(Succeed())
			}, true),
			Entry("marked by hand, and a changed key", "md-hand-data", "false", func(name string) {
				cm := liveConfigMap(name)
				cm.Annotations[keepMark] = "true"
				cm.Data["key"] = editedByHand
				Expect(k8sClient.Update(ctx, cm, client.FieldOwner("kubectl-edit"))).To(Succeed())
			}, true),
			Entry("marked by hand, and another changed annotation", "md-hand-note", "false", func(name string) {
				cm := liveConfigMap(name)
				cm.Annotations[keepMark] = "true"
				cm.Annotations[noteKey] = editedByHand
				Expect(k8sClient.Update(ctx, cm, client.FieldOwner("kubectl-edit"))).To(Succeed())
			}, true),
			Entry("marked by an earlier version only", "md-module", "true", func(string) {}, true),
		)

		It("still names an object that is missing, with the value to create it with", func() {
			resource := moduleConfigMap("md-missing", "new", "false")
			result, err := apply.DetectDrift(ctx, rm, []*unstructured.Unstructured{resource})
			Expect(err).NotTo(HaveOccurred())
			Expect(result.Drifted).To(BeFalse())
			Expect(result.Missing).To(HaveLen(1))
			Expect(result.Missing[0].GetAnnotations()).To(HaveKeyWithValue(keepMark, "false"))
		})

		It("fails when the object cannot be read", func() {
			const name = "md-unread"
			cleanup(newUnstructuredConfigMap(name, nil))
			applied(moduleConfigMap(name, "same", "false"))
			markByHand(newUnstructuredConfigMap(name, nil), "true")
			unreadable, _ := failingReads(name,
				apierrors.NewForbidden(corev1.Resource("configmaps"), name, errors.New("no right to get it")))

			result, err := apply.DetectDrift(ctx, apply.NewResourceManager(unreadable, "opm-controller"),
				[]*unstructured.Unstructured{moduleConfigMap(name, "same", "false")})

			Expect(err).To(HaveOccurred(), "want no verdict, got %+v", result)
			Expect(apierrors.IsForbidden(err)).To(BeTrue(), "the reason stays readable: %v", err)
			Expect(err.Error()).To(ContainSubstring(name))
		})

		It("reads an object once more only when its render says false", func() {
			counting, reads := failingReads("", nil)
			countingManager := apply.NewResourceManager(counting, "opm-controller")
			sent := func(name, keep string) int32 {
				GinkgoHelper()
				cleanup(newUnstructuredConfigMap(name, nil))
				applied(moduleConfigMap(name, "same", keep))
				reads.Store(0)
				_, err := apply.DetectDrift(ctx, countingManager,
					[]*unstructured.Unstructured{moduleConfigMap(name, "same", keep)})
				Expect(err).NotTo(HaveOccurred())
				return reads.Load()
			}
			plain := sent("md-reads-none", noMark)
			Expect(plain).To(BeEquivalentTo(1), "the read that the diff sends itself")
			Expect(sent("md-reads-true", "true")).To(Equal(plain))
			Expect(sent("md-reads-typo", "ture")).To(Equal(plain))
			Expect(sent("md-reads-false", "false")).To(BeNumerically("<=", plain+1))
		})
	})
})
