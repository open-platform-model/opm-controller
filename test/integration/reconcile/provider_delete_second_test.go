package reconcile_test

import (
	"context"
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

	releasesv1alpha1 "github.com/open-platform-model/opm-controller/api/v1alpha1"
	opmreconcile "github.com/open-platform-model/opm-controller/internal/reconcile"
	"github.com/open-platform-model/opm-controller/internal/status"
)

// firstServiceAccountReadFails answers the first read of a ServiceAccount
// with a server error and every later one truthfully.
type firstServiceAccountReadFails struct {
	client.Reader
	failed *bool
}

func (r firstServiceAccountReadFails) Get(
	ctx context.Context, key client.ObjectKey, obj client.Object, opts ...client.GetOption,
) error {
	if _, ok := obj.(*corev1.ServiceAccount); ok && !*r.failed {
		*r.failed = true
		return apierrors.NewServiceUnavailable("try again")
	}
	return r.Reader.Get(ctx, key, obj, opts...)
}

var _ = Describe("Overrides and users of a held provider", func() {
	reconcileAs := func(f *usedProvider) {
		GinkgoHelper()
		_, err := opmreconcile.ReconcileModuleInstance(ctx, f.params, ctrl.Request{NamespacedName: f.provider})
		Expect(err).NotTo(HaveOccurred())
	}

	annotate := func(nn types.NamespacedName, keys ...string) {
		GinkgoHelper()
		var mi releasesv1alpha1.ModuleInstance
		Expect(k8sClient.Get(ctx, nn, &mi)).To(Succeed())
		mi.Annotations = map[string]string{}
		for _, key := range keys {
			mi.Annotations[key] = "true"
		}
		Expect(k8sClient.Update(ctx, &mi)).To(Succeed())
	}

	ready := func(nn types.NamespacedName) *metav1.Condition {
		GinkgoHelper()
		var mi releasesv1alpha1.ModuleInstance
		Expect(k8sClient.Get(ctx, nn, &mi)).To(Succeed())
		return apimeta.FindStatusCondition(mi.Status.Conditions, status.ReadyCondition)
	}

	// serviceAccount creates a ServiceAccount with the rights a provider needs.
	serviceAccount := func(name string) {
		GinkgoHelper()
		createProviderDeleter(name)
	}

	It("is not overridden by the orphan annotation after one failed read of the ServiceAccount", func() {
		const name = "pd-flaky-sa"
		serviceAccount(name)
		f := newUsedProvider(name, name)
		annotate(f.provider, releasesv1alpha1.AnnotationForceDeleteOrphan)
		deleteInstance(f.provider)
		f.params.APIReader = firstServiceAccountReadFails{Reader: k8sClient, failed: new(bool)}

		reconcileAs(f)

		Expect(configMapExists(f.sidecar)).To(BeTrue(), "nothing is deleted")
		Expect(ready(f.provider).Reason).To(Equal(status.DependentsRemainReason))
		reconcileAs(f)
		Expect(configMapExists(f.sidecar)).To(BeTrue())
		Expect(ready(f.provider).Message).To(ContainSubstring("nothing more is removed"))
	})

	It("names the users when force and the orphan annotation meet a gone ServiceAccount", func() {
		const name = "pd-force-orphan"
		serviceAccount(name)
		f := newUsedProvider(name, name)
		annotate(f.provider, releasesv1alpha1.AnnotationForceDeleteOrphan, releasesv1alpha1.AnnotationForceProviderDelete)
		Expect(k8sClient.Delete(ctx, &corev1.ServiceAccount{
			ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: namespace},
		})).To(Succeed())
		deleteInstance(f.provider)
		rec := &actionRecorder{}
		f.params.EventRecorder = rec

		reconcileAs(f)

		expectInstanceGone(f.provider)
		Expect(configMapExists(f.sidecar)).To(BeTrue(), "orphaned")
		events := rec.withReason(status.ProviderForceDeletedReason)
		Expect(events).To(HaveLen(1))
		Expect(events[0].note).To(ContainSubstring(f.user.String()))
	})

	It("does not hold for the users of a claim that contributes nothing", func() {
		f := newUsedProvider("pd-refused", "")
		var claim releasesv1alpha1.TransformerRegistration
		Expect(k8sClient.Get(ctx, types.NamespacedName{Name: f.claimName}, &claim)).To(Succeed())
		claim.Status.Accepted = false
		Expect(k8sClient.Status().Update(ctx, &claim)).To(Succeed())
		var mi releasesv1alpha1.ModuleInstance
		Expect(k8sClient.Get(ctx, f.provider, &mi)).To(Succeed())
		mi.Spec.Prune = new(false)
		Expect(k8sClient.Update(ctx, &mi)).To(Succeed())
		deleteInstance(f.provider)

		reconcileAs(f)

		expectInstanceGone(f.provider)
	})

	It("counts a user whose own delete is held, until that delete starts", func() {
		// app uses middle, middle uses base.
		base := newUsedProviderOf("pd-base", "", "base")
		middle := newUsedProviderOf("pd-middle", "", "middle")
		var mi releasesv1alpha1.ModuleInstance
		Expect(k8sClient.Get(ctx, middle.provider, &mi)).To(Succeed())
		mi.Status.RequiredContracts = []string{base.contract}
		Expect(k8sClient.Status().Update(ctx, &mi)).To(Succeed())
		var user releasesv1alpha1.ModuleInstance
		Expect(k8sClient.Get(ctx, base.user, &user)).To(Succeed())
		Expect(dropFinalizers(&user)).To(Succeed())
		Expect(k8sClient.Delete(ctx, &user)).To(Succeed())

		deleteInstance(middle.provider)
		reconcileAs(middle)
		deleteInstance(base.provider)
		reconcileAs(base)

		Expect(configMapExists(base.sidecar)).To(BeTrue(), "middle still runs, so base stays")
		Expect(ready(base.provider).Reason).To(Equal(status.DependentsRemainReason))
		Expect(ready(base.provider).Message).To(ContainSubstring(middle.provider.String()))

		Expect(k8sClient.Get(ctx, middle.user, &user)).To(Succeed())
		Expect(dropFinalizers(&user)).To(Succeed())
		Expect(k8sClient.Delete(ctx, &user)).To(Succeed())
		reconcileAs(middle)
		reconcileAs(base)

		Eventually(func() bool { return configMapExists(base.sidecar) }, 10*time.Second).Should(BeFalse())
	})
	It("is held for its users also when another object lists its claim", func() {
		base := newUsedProviderOf("pd-shared", "", "shared")
		var provider releasesv1alpha1.ModuleInstance
		Expect(k8sClient.Get(ctx, base.provider, &provider)).To(Succeed())
		other := &releasesv1alpha1.ModuleInstance{
			ObjectMeta: metav1.ObjectMeta{Name: "pd-shared-record", Namespace: namespace},
			Spec:       releasesv1alpha1.ModuleInstanceSpec{Owner: releasesv1alpha1.OwnerCLI, Module: provider.Spec.Module},
		}
		Expect(k8sClient.Create(ctx, other)).To(Succeed())
		DeferCleanup(func() { Expect(client.IgnoreNotFound(k8sClient.Delete(ctx, other))).To(Succeed()) })
		other.Status.Inventory = provider.Status.Inventory.DeepCopy()
		Expect(k8sClient.Status().Update(ctx, other)).To(Succeed())

		deleteInstance(base.provider)
		reconcileAs(base)
		Expect(ready(base.provider).Reason).To(Equal(status.DependentsRemainReason))
		Expect(configMapExists(base.sidecar)).To(BeTrue())
	})

})
