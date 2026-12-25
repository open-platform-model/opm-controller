package controller

import (
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	apimeta "k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/tools/events"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	releasesv1alpha1 "github.com/open-platform-model/opm-controller/api/v1alpha1"
	"github.com/open-platform-model/opm-controller/internal/providerclaim"
	"github.com/open-platform-model/opm-controller/internal/status"
)

var _ = Describe("Provider claim report", func() {
	It("says on the instance that its claim is refused, and takes it back", func() {
		key := types.NamespacedName{Namespace: "default", Name: "second-provider"}
		claimName := "default.second-provider"
		mi := &releasesv1alpha1.ModuleInstance{
			ObjectMeta: metav1.ObjectMeta{Namespace: key.Namespace, Name: key.Name},
			Spec: releasesv1alpha1.ModuleInstanceSpec{
				Module: releasesv1alpha1.ModuleReference{Path: "example.com/m@v0", Version: "v0.1.0"},
			},
		}
		Expect(k8sClient.Create(ctx, mi)).To(Succeed())
		DeferCleanup(func() { Expect(k8sClient.Delete(ctx, mi)).To(Succeed()) })
		mi.Status.Inventory = &releasesv1alpha1.Inventory{Entries: []releasesv1alpha1.InventoryEntry{{
			Group: releasesv1alpha1.GroupVersion.Group, Kind: "TransformerRegistration", Name: claimName,
		}}}
		status.MarkReady(mi, "%s", "Reconciliation succeeded")
		Expect(k8sClient.Status().Update(ctx, mi)).To(Succeed())

		claim := &releasesv1alpha1.TransformerRegistration{
			ObjectMeta: metav1.ObjectMeta{Name: claimName},
			Spec: releasesv1alpha1.TransformerRegistrationSpec{
				Catalog:     "example.com/c@v0",
				Version:     "v0.1.0",
				Provides:    []string{"example.com/c/resources/x@v1"},
				ProviderRef: releasesv1alpha1.ProviderReference{Namespace: key.Namespace, Name: key.Name},
			},
		}
		Expect(k8sClient.Create(ctx, claim)).To(Succeed())
		DeferCleanup(func() { Expect(k8sClient.Delete(ctx, claim)).To(Succeed()) })
		status.MarkStalled(claim, status.DuplicateClaimReason, "%s", "another claim holds the catalog")
		Expect(k8sClient.Status().Update(ctx, claim)).To(Succeed())

		r := &ProviderClaimReportReconciler{Client: k8sClient}
		_, err := r.Reconcile(ctx, ctrl.Request{NamespacedName: key})
		Expect(err).NotTo(HaveOccurred())

		var got releasesv1alpha1.ModuleInstance
		Expect(k8sClient.Get(ctx, key, &got)).To(Succeed())
		cond := apimeta.FindStatusCondition(got.Status.Conditions, status.ProviderClaimAcceptedCondition)
		Expect(cond).NotTo(BeNil())
		Expect(cond.Reason).To(Equal(status.DuplicateClaimReason))
		Expect(cond.Message).To(ContainSubstring("kubectl get transformerregistration " + claimName))
		Expect(apimeta.IsStatusConditionTrue(got.Status.Conditions, status.ReadyCondition)).To(BeTrue())

		Expect(mapClaimToProvider(ctx, claim)).To(ConsistOf(reconcile.Request{NamespacedName: key}))

		// A refused claim the instance holds but that names another instance
		// as its provider is not this instance's.
		foreignName := "default.elsewhere"
		foreign := &releasesv1alpha1.TransformerRegistration{
			ObjectMeta: metav1.ObjectMeta{Name: foreignName},
			Spec: releasesv1alpha1.TransformerRegistrationSpec{
				Catalog:     "example.com/d@v0",
				Version:     "v0.1.0",
				Provides:    []string{"example.com/d/resources/x@v1"},
				ProviderRef: releasesv1alpha1.ProviderReference{Namespace: key.Namespace, Name: "elsewhere"},
			},
		}
		Expect(k8sClient.Create(ctx, foreign)).To(Succeed())
		DeferCleanup(func() { Expect(k8sClient.Delete(ctx, foreign)).To(Succeed()) })
		status.MarkStalled(foreign, status.ProviderMismatchReason, "%s", "not rendered by its provider")
		Expect(k8sClient.Status().Update(ctx, foreign)).To(Succeed())

		// Handed over to the CLI, the instance loses the report.
		Expect(k8sClient.Get(ctx, key, &got)).To(Succeed())
		got.Spec.Owner = releasesv1alpha1.OwnerCLI
		Expect(k8sClient.Update(ctx, &got)).To(Succeed())
		_, err = (&ModuleInstanceReconciler{
			Client:        k8sClient,
			APIReader:     k8sClient,
			EventRecorder: events.NewFakeRecorder(8),
			ClaimSources:  providerclaim.Sources{},
		}).Reconcile(ctx, ctrl.Request{NamespacedName: key})
		Expect(err).NotTo(HaveOccurred())
		Expect(k8sClient.Get(ctx, key, &got)).To(Succeed())
		Expect(apimeta.FindStatusCondition(got.Status.Conditions, status.ProviderClaimAcceptedCondition)).To(BeNil())

		got.Spec.Owner = ""
		Expect(k8sClient.Update(ctx, &got)).To(Succeed())
		got.Status.Inventory.Entries[0].Name = foreignName
		Expect(k8sClient.Status().Update(ctx, &got)).To(Succeed())
		_, err = r.Reconcile(ctx, ctrl.Request{NamespacedName: key})
		Expect(err).NotTo(HaveOccurred())
		Expect(k8sClient.Get(ctx, key, &got)).To(Succeed())
		Expect(apimeta.FindStatusCondition(got.Status.Conditions, status.ProviderClaimAcceptedCondition)).To(BeNil())

		got.Status.Inventory.Entries[0].Name = claimName
		Expect(k8sClient.Status().Update(ctx, &got)).To(Succeed())
		claim.Status.Accepted = true
		status.MarkReadyWithReason(claim, status.AcceptedReason, "%s", "accepted")
		Expect(k8sClient.Status().Update(ctx, claim)).To(Succeed())
		_, err = r.Reconcile(ctx, ctrl.Request{NamespacedName: key})
		Expect(err).NotTo(HaveOccurred())
		Expect(k8sClient.Get(ctx, key, &got)).To(Succeed())
		Expect(apimeta.FindStatusCondition(got.Status.Conditions, status.ProviderClaimAcceptedCondition)).To(BeNil())
	})
})
