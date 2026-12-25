package reconcile_test

import (
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	apimeta "k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"

	releasesv1alpha1 "github.com/open-platform-model/opm-controller/api/v1alpha1"
	opmcontroller "github.com/open-platform-model/opm-controller/internal/controller"
	"github.com/open-platform-model/opm-controller/internal/providerclaim"
	opmreconcile "github.com/open-platform-model/opm-controller/internal/reconcile"
	"github.com/open-platform-model/opm-controller/internal/status"
)

var _ = Describe("Deleting the instance of a provider", func() {
	const contract = "opmodel.dev/catalogs/example/traits/backup@v1alpha1"

	var (
		rec                              *actionRecorder
		params                           *opmreconcile.ModuleInstanceParams
		providerName, claimName, sidecar string
		provider                         types.NamespacedName
		consumers                        []types.NamespacedName
		n                                int
	)

	BeforeEach(func() {
		n++
		suffix := time.Now().Format("150405") + "-" + string(rune('a'+n))
		providerName = "pd-provider-" + suffix
		claimName = namespace + "." + providerName
		sidecar = providerName + "-cm"
		consumers = nil
		rec = &actionRecorder{}
		params = reconcileParamsWithConfig()
		params.EventRecorder = rec
		params.ClaimSources = unusedClaimSources()
	})

	AfterEach(func() {
		all := append([]types.NamespacedName{provider}, consumers...)
		for _, nn := range all {
			var mi releasesv1alpha1.ModuleInstance
			if err := k8sClient.Get(ctx, nn, &mi); err == nil {
				Expect(dropFinalizers(&mi)).To(Succeed())
				Expect(client.IgnoreNotFound(k8sClient.Delete(ctx, &mi))).To(Succeed())
			}
		}
		claim := &releasesv1alpha1.TransformerRegistration{}
		if err := k8sClient.Get(ctx, types.NamespacedName{Name: claimName}, claim); err == nil {
			Expect(dropFinalizers(claim)).To(Succeed())
			Expect(client.IgnoreNotFound(k8sClient.Delete(ctx, claim))).To(Succeed())
		}
		removeConfigMaps(sidecar)
	})

	// install applies the provider and marks its claim accepted, active and
	// held, as the claim reconciler leaves it.
	install := func(prune bool) {
		GinkgoHelper()
		provider = createClaimInstance(providerName, prune, "", params)
		params.Renderer = &stubRenderer{result: providerRenderResult(claimName, providerName, contract)}
		Expect(reconcileInstance(params, provider)).To(Succeed())
		var claim releasesv1alpha1.TransformerRegistration
		Expect(k8sClient.Get(ctx, types.NamespacedName{Name: claimName}, &claim)).To(Succeed())
		Expect(controllerutil.AddFinalizer(&claim, providerclaim.FinalizerName)).To(BeTrue())
		Expect(k8sClient.Update(ctx, &claim)).To(Succeed())
		claim.Status.Accepted = true
		claim.Status.Active = true
		claim.Status.ObservedGeneration = claim.Generation
		Expect(k8sClient.Status().Update(ctx, &claim)).To(Succeed())
	}

	consume := func(name string) types.NamespacedName {
		GinkgoHelper()
		nn := demandContracts(name, contract)
		consumers = append(consumers, nn)
		return nn
	}

	get := func(nn types.NamespacedName) *releasesv1alpha1.ModuleInstance {
		GinkgoHelper()
		var mi releasesv1alpha1.ModuleInstance
		Expect(k8sClient.Get(ctx, nn, &mi)).To(Succeed())
		return &mi
	}

	// keepDeleting gives an instance a finalizer, so that a delete leaves it
	// there, as an instance that still cleans up.
	keepDeleting := func(nn types.NamespacedName) {
		GinkgoHelper()
		mi := get(nn)
		mi.Finalizers = []string{opmreconcile.FinalizerName}
		Expect(k8sClient.Update(ctx, mi)).To(Succeed())
	}

	requestDelete := func(nn types.NamespacedName) {
		GinkgoHelper()
		Expect(k8sClient.Delete(ctx, get(nn))).To(Succeed())
		rec.events = nil
	}

	// skipped marks a consumer as one the CLI applied without a provider.
	skipped := func(nn types.NamespacedName) {
		GinkgoHelper()
		mi := get(nn)
		mi.Annotations = map[string]string{"module-instance.opmodel.dev/skipped-contracts": "data=" + contract}
		mi.Spec.Owner = releasesv1alpha1.OwnerCLI
		Expect(k8sClient.Update(ctx, mi)).To(Succeed())
	}

	reconcileProvider := func() ctrl.Result {
		GinkgoHelper()
		result, err := opmreconcile.ReconcileModuleInstance(ctx, params, ctrl.Request{NamespacedName: provider})
		Expect(err).NotTo(HaveOccurred())
		return result
	}

	reconcileClaim := func() error {
		r := &opmcontroller.TransformerRegistrationReconciler{
			Client: k8sClient, Scheme: k8sClient.Scheme(), EventRecorder: &actionRecorder{},
		}
		_, err := r.Reconcile(ctx, ctrl.Request{NamespacedName: types.NamespacedName{Name: claimName}})
		return err
	}

	expectNothingRemoved := func() {
		GinkgoHelper()
		Expect(configMapExists(sidecar)).To(BeTrue(), "the provider's software stays")
		var claim releasesv1alpha1.TransformerRegistration
		Expect(k8sClient.Get(ctx, types.NamespacedName{Name: claimName}, &claim)).To(Succeed())
		Expect(claim.DeletionTimestamp.IsZero()).To(BeTrue(), "the claim is not deleted")
	}

	// finish runs the deletion to its end, the claim reconciler beside it.
	finish := func(withClaimReconciler bool) {
		GinkgoHelper()
		Eventually(func(g Gomega) {
			g.Expect(reconcileInstance(params, provider)).To(Succeed())
			if withClaimReconciler {
				g.Expect(reconcileClaim()).To(Succeed())
			}
			err := k8sClient.Get(ctx, provider, &releasesv1alpha1.ModuleInstance{})
			g.Expect(apierrors.IsNotFound(err)).To(BeTrue(), "the provider must be gone, got %v", err)
		}, 10*time.Second, 50*time.Millisecond).Should(Succeed())
		Eventually(func() bool { return configMapExists(sidecar) }, 10*time.Second).Should(BeFalse())
		err := k8sClient.Get(ctx, types.NamespacedName{Name: claimName}, &releasesv1alpha1.TransformerRegistration{})
		Expect(apierrors.IsNotFound(err)).To(BeTrue(), "the claim must be gone, got %v", err)
	}

	It("does not count an instance that was applied without the provider", func() {
		install(true)
		skipped(consume(providerName + "-skipper"))
		requestDelete(provider)

		reconcileProvider()

		Expect(rec.withReason(status.DependentsRemainReason)).To(BeEmpty())
		finish(true)
	})

	It("removes nothing while another instance uses the provider, and names it", func() {
		install(true)
		consumer := consume(providerName + "-user")
		requestDelete(provider)

		result := reconcileProvider()

		expectNothingRemoved()
		Expect(result.RequeueAfter).To(BeNumerically("<=", time.Minute))
		mi := get(provider)
		ready := apimeta.FindStatusCondition(mi.Status.Conditions, status.ReadyCondition)
		Expect(ready.Status).To(Equal(metav1.ConditionFalse))
		Expect(ready.Reason).To(Equal(status.DependentsRemainReason))
		Expect(ready.Message).To(ContainSubstring(consumer.String()))
		Expect(ready.Message).To(ContainSubstring(`opmodel.dev/force-provider-delete: "true"`))
		Expect(rec.withReason(status.DependentsRemainReason)).To(HaveLen(1))

		reconcileProvider()
		Expect(rec.withReason(status.DependentsRemainReason)).To(HaveLen(1), "one event, not one per recheck")
	})

	It("goes on once the last user is gone", func() {
		install(true)
		consumer := consume(providerName + "-user")
		requestDelete(provider)
		reconcileProvider()
		expectNothingRemoved()

		Expect(k8sClient.Delete(ctx, get(consumer))).To(Succeed())
		finish(true)
	})

	It("is not held by a user that is being deleted itself", func() {
		install(true)
		consumer := consume(providerName + "-user")
		keepDeleting(consumer)
		requestDelete(consumer)
		requestDelete(provider)

		reconcileProvider()

		Eventually(func() bool { return configMapExists(sidecar) }, 10*time.Second).Should(BeFalse())
		// The claim keeps its own rule: it stays while the user exists.
		Expect(reconcileClaim()).To(Succeed())
		Expect(k8sClient.Get(ctx, types.NamespacedName{Name: claimName},
			&releasesv1alpha1.TransformerRegistration{})).To(Succeed())
		Expect(dropFinalizers(get(consumer))).To(Succeed())
		finish(true)
	})

	It("does not hold again once every delete was sent", func() {
		install(true)
		requestDelete(provider)
		reconcileProvider()
		Expect(get(provider).Status.Conditions).To(ContainElement(HaveField("Reason", status.DeletionInProgressReason)))
		consume(providerName + "-late-user")

		reconcileProvider()

		Expect(get(provider).Status.Conditions).NotTo(ContainElement(HaveField("Reason", status.DependentsRemainReason)))
	})

	It("removes nothing with prune off either while the provider is in use", func() {
		install(false)
		consumer := consume(providerName + "-user")
		requestDelete(provider)

		reconcileProvider()

		expectNothingRemoved()
		ready := apimeta.FindStatusCondition(get(provider).Status.Conditions, status.ReadyCondition)
		Expect(ready.Reason).To(Equal(status.DependentsRemainReason))
		Expect(ready.Message).To(ContainSubstring(consumer.String()))
	})

	for _, annotation := range []string{
		releasesv1alpha1.AnnotationForceProviderDelete, releasesv1alpha1.AnnotationForceDeleteOrphan,
	} {
		It("releases a provider with prune off on "+annotation+" and names the users", func() {
			install(false)
			consumer := consume(providerName + "-user")
			requestDelete(provider)
			reconcileProvider()
			mi := get(provider)
			mi.Annotations = map[string]string{annotation: "true"}
			Expect(k8sClient.Update(ctx, mi)).To(Succeed())

			reconcileProvider()

			err := k8sClient.Get(ctx, provider, &releasesv1alpha1.ModuleInstance{})
			Expect(apierrors.IsNotFound(err)).To(BeTrue())
			expectNothingRemoved()
			events := rec.withReason(status.ProviderForceDeletedReason)
			Expect(events).To(HaveLen(1))
			Expect(events[0].note).To(ContainSubstring(consumer.String()))
		})
	}

	It("runs to the end when forced, releases the claim and names the users", func() {
		install(true)
		consumer := consume(providerName + "-user")
		requestDelete(provider)
		reconcileProvider()

		mi := get(provider)
		mi.Annotations = map[string]string{releasesv1alpha1.AnnotationForceProviderDelete: "true"}
		Expect(k8sClient.Update(ctx, mi)).To(Succeed())

		finish(false)

		events := rec.withReason(status.ProviderForceDeletedReason)
		Expect(events).To(HaveLen(1))
		Expect(events[0].eventType).To(Equal(corev1.EventTypeWarning))
		Expect(events[0].note).To(ContainSubstring(consumer.String()))
	})

	It("does not hold a provider that only uses itself", func() {
		install(true)
		mi := get(provider)
		mi.Status.RequiredContracts = []string{contract}
		Expect(k8sClient.Status().Update(ctx, mi)).To(Succeed())
		requestDelete(provider)

		finish(true)
	})

	It("releases a provider with prune off and no users at once", func() {
		install(false)
		requestDelete(provider)

		reconcileProvider()

		err := k8sClient.Get(ctx, provider, &releasesv1alpha1.ModuleInstance{})
		Expect(apierrors.IsNotFound(err)).To(BeTrue())
		expectNothingRemoved()
	})
})
