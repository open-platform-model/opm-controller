package reconcile_test

import (
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	apiextensionsv1 "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	apimeta "k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"

	releasesv1alpha1 "github.com/open-platform-model/opm-controller/api/v1alpha1"
	"github.com/open-platform-model/opm-controller/internal/status"
)

// The opm CLI reads this to know that no apply of the controller is under way:
// the reconcile that writes it runs after every earlier one of the instance.
var _ = Describe("The acknowledgement of a hand-over to the CLI", func() {
	It("carries the generation it acknowledges, also after a later change", func() {
		mi := &releasesv1alpha1.ModuleInstance{
			ObjectMeta: metav1.ObjectMeta{Name: "handover-ack", Namespace: namespace},
			Spec: releasesv1alpha1.ModuleInstanceSpec{
				Module: releasesv1alpha1.ModuleReference{Path: "opmodel.dev/test/module", Version: "v0.1.0"},
			},
		}
		Expect(k8sClient.Create(ctx, mi)).To(Succeed())
		params := reconcileParamsWithConfig()
		nn := types.NamespacedName{Namespace: namespace, Name: mi.Name}
		DeferCleanup(func() {
			Expect(k8sClient.Get(ctx, nn, mi)).To(Succeed())
			Expect(dropFinalizers(mi)).To(Succeed())
			Expect(k8sClient.Delete(ctx, mi)).To(Succeed())
			removeConfigMaps("test-module")
		})
		ensureFinalizer(params, nn)
		Expect(reconcileInstance(params, nn)).To(Succeed())

		acknowledged := func() {
			GinkgoHelper()
			Expect(reconcileInstance(params, nn)).To(Succeed())
			Expect(k8sClient.Get(ctx, nn, mi)).To(Succeed())
			ready := apimeta.FindStatusCondition(mi.Status.Conditions, status.ReadyCondition)
			Expect(ready.Reason).To(Equal(status.ManagedExternallyReason))
			Expect(ready.ObservedGeneration).To(Equal(mi.Generation))
		}
		Expect(k8sClient.Get(ctx, nn, mi)).To(Succeed())
		mi.Spec.Owner = releasesv1alpha1.OwnerCLI
		Expect(k8sClient.Update(ctx, mi)).To(Succeed())
		acknowledged()

		mi.Spec.Module.Version = "v0.2.0"
		Expect(k8sClient.Update(ctx, mi)).To(Succeed())
		acknowledged()
	})

	It("keeps the versions that the CLI wrote", func() {
		mi := &releasesv1alpha1.ModuleInstance{
			ObjectMeta: metav1.ObjectMeta{Name: "ack-keeps-revisions", Namespace: namespace},
			Spec: releasesv1alpha1.ModuleInstanceSpec{
				Owner:  releasesv1alpha1.OwnerCLI,
				Module: releasesv1alpha1.ModuleReference{Path: "opmodel.dev/test/module", Version: "v0.1.0"},
			},
		}
		Expect(k8sClient.Create(ctx, mi)).To(Succeed())
		nn := types.NamespacedName{Namespace: namespace, Name: mi.Name}
		DeferCleanup(func() {
			Expect(k8sClient.Get(ctx, nn, mi)).To(Succeed())
			Expect(dropFinalizers(mi)).To(Succeed())
			Expect(k8sClient.Delete(ctx, mi)).To(Succeed())
		})
		written := []releasesv1alpha1.Revision{{
			Revision: 1, Module: mi.Spec.Module, AppliedAt: metav1.Unix(1767225600, 0), RenderDigest: "sha256:one",
			Values: &releasesv1alpha1.RawValues{JSON: apiextensionsv1.JSON{Raw: []byte(`{"port":80}`)}},
		}}
		mi.Status.Revisions = written
		Expect(k8sClient.Status().Update(ctx, mi)).To(Succeed())

		Expect(reconcileInstance(reconcileParamsWithConfig(), nn)).To(Succeed())

		Expect(k8sClient.Get(ctx, nn, mi)).To(Succeed())
		ready := apimeta.FindStatusCondition(mi.Status.Conditions, status.ReadyCondition)
		Expect(ready).NotTo(BeNil(), "the controller wrote the status")
		Expect(ready.Reason).To(Equal(status.ManagedExternallyReason))
		Expect(mi.Status.Revisions).To(Equal(written))
	})
})
