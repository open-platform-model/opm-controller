package reconcile_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"fmt"
	"strconv"
	"strings"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	corev1 "k8s.io/api/core/v1"
	rbacv1 "k8s.io/api/rbac/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	apimeta "k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/kubernetes/scheme"
	"k8s.io/client-go/tools/events"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/config"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
	metricsserver "sigs.k8s.io/controller-runtime/pkg/metrics/server"

	releasesv1alpha1 "github.com/open-platform-model/opm-controller/api/v1alpha1"
	"github.com/open-platform-model/opm-controller/internal/apply"
	opmcontroller "github.com/open-platform-model/opm-controller/internal/controller"
	"github.com/open-platform-model/opm-controller/internal/providerclaim"
	opmreconcile "github.com/open-platform-model/opm-controller/internal/reconcile"
	"github.com/open-platform-model/opm-controller/internal/render"
	"github.com/open-platform-model/opm-controller/internal/status"
)

// usedProvider is an applied provider that holds its claim, and one user.
type usedProvider struct {
	provider, user     types.NamespacedName
	claimName, sidecar string
	contract           string
	params             *opmreconcile.ModuleInstanceParams
}

// newUsedProvider applies a provider with prune on, deleting as
// serviceAccount when one is named, and creates a user that keeps a finalizer,
// as an instance that still has something to clean up.
func newUsedProvider(name, serviceAccount string) *usedProvider {
	GinkgoHelper()
	return newUsedProviderOf(name, serviceAccount, "together")
}

// newUsedProviderOf is newUsedProvider with a trait of its own.
func newUsedProviderOf(name, serviceAccount, trait string) *usedProvider {
	GinkgoHelper()
	contract := "opmodel.dev/catalogs/example/traits/" + trait + "@v1alpha1"
	f := &usedProvider{claimName: namespace + "." + name, sidecar: name + "-cm", contract: contract}
	f.params = reconcileParamsWithConfig()
	f.params.EventRecorder = &actionRecorder{}
	f.params.ClaimSources = unusedClaimSources()

	mi := &releasesv1alpha1.ModuleInstance{
		ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: namespace},
		Spec: releasesv1alpha1.ModuleInstanceSpec{
			Module:             releasesv1alpha1.ModuleReference{Path: "opmodel.dev/test/module", Version: "v0.1.0"},
			Prune:              new(true),
			ServiceAccountName: serviceAccount,
		},
	}
	Expect(k8sClient.Create(ctx, mi)).To(Succeed())
	f.provider = client.ObjectKeyFromObject(mi)
	ensureFinalizer(f.params, f.provider)
	// Each provider is another instance, so it renders its own identity.
	f.params.Renderer = &stubRenderer{result: withIdentityOf(name, providerRenderResult(f.claimName, name, contract))}
	Expect(reconcileInstance(f.params, f.provider)).To(Succeed())

	var claim releasesv1alpha1.TransformerRegistration
	Expect(k8sClient.Get(ctx, types.NamespacedName{Name: f.claimName}, &claim)).To(Succeed())
	Expect(controllerutil.AddFinalizer(&claim, providerclaim.FinalizerName)).To(BeTrue())
	Expect(k8sClient.Update(ctx, &claim)).To(Succeed())
	claim.Status.Accepted, claim.Status.Active = true, true
	claim.Status.ObservedGeneration = claim.Generation
	Expect(k8sClient.Status().Update(ctx, &claim)).To(Succeed())

	f.user = demandContracts(name+"-user", contract)
	var user releasesv1alpha1.ModuleInstance
	Expect(k8sClient.Get(ctx, f.user, &user)).To(Succeed())
	user.Finalizers = []string{opmreconcile.FinalizerName}
	Expect(k8sClient.Update(ctx, &user)).To(Succeed())

	DeferCleanup(func() {
		for _, nn := range []types.NamespacedName{f.provider, f.user} {
			var left releasesv1alpha1.ModuleInstance
			if err := k8sClient.Get(ctx, nn, &left); err == nil {
				Expect(dropFinalizers(&left)).To(Succeed())
				Expect(client.IgnoreNotFound(k8sClient.Delete(ctx, &left))).To(Succeed())
			}
		}
		var left releasesv1alpha1.TransformerRegistration
		if err := k8sClient.Get(ctx, types.NamespacedName{Name: f.claimName}, &left); err == nil {
			Expect(dropFinalizers(&left)).To(Succeed())
			Expect(client.IgnoreNotFound(k8sClient.Delete(ctx, &left))).To(Succeed())
		}
		removeConfigMaps(f.sidecar)
	})
	return f
}

func deleteInstance(nn types.NamespacedName) {
	GinkgoHelper()
	Expect(k8sClient.Delete(ctx, &releasesv1alpha1.ModuleInstance{
		ObjectMeta: metav1.ObjectMeta{Name: nn.Name, Namespace: nn.Namespace},
	})).To(Succeed())
}

// createProviderDeleter gives name a ServiceAccount with the rights the
// provider needs.
func createProviderDeleter(name string) {
	GinkgoHelper()
	sa := &corev1.ServiceAccount{ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: namespace}}
	role := &rbacv1.ClusterRole{
		ObjectMeta: metav1.ObjectMeta{Name: name},
		Rules: []rbacv1.PolicyRule{
			{APIGroups: []string{""}, Resources: []string{"configmaps"}, Verbs: allVerbs},
			{APIGroups: []string{"opmodel.dev"}, Resources: []string{"transformerregistrations"}, Verbs: allVerbs},
		},
	}
	binding := &rbacv1.ClusterRoleBinding{
		ObjectMeta: metav1.ObjectMeta{Name: name},
		RoleRef:    rbacv1.RoleRef{APIGroup: rbacv1.GroupName, Kind: "ClusterRole", Name: name},
		Subjects:   []rbacv1.Subject{{Kind: rbacv1.ServiceAccountKind, Name: name, Namespace: namespace}},
	}
	for _, obj := range []client.Object{sa, role, binding} {
		Expect(k8sClient.Create(ctx, obj)).To(Succeed())
		DeferCleanup(func() { Expect(client.IgnoreNotFound(k8sClient.Delete(ctx, obj))).To(Succeed()) })
	}
}

var _ = Describe("A provider, its user and its ServiceAccount deleted together", func() {
	// Each row deletes in the order written, with a reconcile of the provider
	// after each delete. finishes says whether the provider goes by itself;
	// where it does not, its ServiceAccount was gone before it could delete.
	for i, row := range []struct {
		order    string
		finishes bool
	}{
		{"provider user account", true},
		{"user provider account", true},
		{"user account provider", false},
		{"account provider user", false},
		{"account user provider", false},
		// The one order that 1.0.x finished: there the provider deleted at
		// once. Here it is still held for a live user when the account goes.
		{"provider account user", false},
	} {
		It("in the order "+row.order, func() {
			name := "pd-together-" + strconv.Itoa(i)
			createProviderDeleter(name)
			f := newUsedProvider(name, name)

			for step := range strings.FieldsSeq(row.order) {
				switch step {
				case "provider":
					deleteInstance(f.provider)
				case "user":
					deleteInstance(f.user)
				case "account":
					Expect(k8sClient.Delete(ctx, &corev1.ServiceAccount{
						ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: namespace},
					})).To(Succeed())
				}
				_, err := opmreconcile.ReconcileModuleInstance(ctx, f.params, ctrl.Request{NamespacedName: f.provider})
				Expect(err).NotTo(HaveOccurred())
			}

			var mi releasesv1alpha1.ModuleInstance
			err := k8sClient.Get(ctx, f.provider, &mi)
			if row.finishes {
				Expect(apierrors.IsNotFound(err)).To(BeTrue(), "the provider must be gone, got %v %v", err, mi.Status.Conditions)
				Eventually(func() bool { return configMapExists(f.sidecar) }, 10*time.Second).Should(BeFalse())
				return
			}
			Expect(err).NotTo(HaveOccurred())
			ready := apimeta.FindStatusCondition(mi.Status.Conditions, status.ReadyCondition)
			Expect(ready.Reason).To(Equal(status.DeletionSAMissingReason))
			Expect(configMapExists(f.sidecar)).To(BeTrue(), "nothing was removed")
		})
	}
})

// startProviderManager runs the ModuleInstance controller until the spec ends.
func startProviderManager() {
	GinkgoHelper()
	mgrCtx, cancel := context.WithCancel(ctx)
	DeferCleanup(cancel)
	skipNameValidation := true
	mgr, err := ctrl.NewManager(cfg, ctrl.Options{
		Scheme:                 scheme.Scheme,
		Metrics:                metricsserver.Options{BindAddress: "0"},
		HealthProbeBindAddress: "0",
		Controller:             config.Controller{SkipNameValidation: &skipNameValidation},
	})
	Expect(err).NotTo(HaveOccurred())
	Expect((&opmcontroller.ModuleInstanceReconciler{
		ClaimSources:    unusedClaimSources(),
		Client:          mgr.GetClient(),
		APIReader:       mgr.GetAPIReader(),
		Scheme:          mgr.GetScheme(),
		RestConfig:      cfg,
		ResourceManager: apply.NewResourceManager(mgr.GetClient(), "opm-controller"),
		EventRecorder:   events.NewFakeRecorder(256),
		Renderer:        &stubRenderer{},
	}).SetupWithManager(mgr)).To(Succeed())
	go func() {
		defer GinkgoRecover()
		_ = mgr.Start(mgrCtx)
	}()
}

var _ = Describe("A held provider deletion under a manager", func() {
	const goesOnWithin = 10 * time.Second

	// The recheck of a held deletion comes after a minute, so only the watch
	// on the users can pass this within goesOnWithin.
	DescribeTable("goes on when its user goes",
		func(name string, keepsUser bool) {
			f := newUsedProvider(name, "")
			if !keepsUser {
				var user releasesv1alpha1.ModuleInstance
				Expect(k8sClient.Get(ctx, f.user, &user)).To(Succeed())
				Expect(dropFinalizers(&user)).To(Succeed())
			}

			startProviderManager()

			deleteInstance(f.provider)
			Eventually(func(g Gomega) {
				var mi releasesv1alpha1.ModuleInstance
				g.Expect(k8sClient.Get(ctx, f.provider, &mi)).To(Succeed())
				ready := apimeta.FindStatusCondition(mi.Status.Conditions, status.ReadyCondition)
				g.Expect(ready).NotTo(BeNil())
				g.Expect(ready.Reason).To(Equal(status.DependentsRemainReason))
			}, goesOnWithin, 100*time.Millisecond).Should(Succeed())

			deleteInstance(f.user)

			Eventually(func() bool { return configMapExists(f.sidecar) }, goesOnWithin, 100*time.Millisecond).
				Should(BeFalse(), "the provider's objects are deleted without waiting for the recheck")
		},
		Entry("starts to be deleted", "pd-wake-deleting", true),
		Entry("is gone", "pd-wake-gone", false),
	)

	// base is used by middle alone, middle by its user. A finalizer on
	// middle's ConfigMap keeps middle in DeletionInProgress once it is forced,
	// and no user changes: only the change of middle's Ready reason can wake
	// base.
	It("goes on when a held user starts to delete", func() {
		base := newUsedProviderOf("pd-wake-base", "", "wake-base")
		middle := newUsedProviderOf("pd-wake-middle", "", "wake-middle")
		var mi releasesv1alpha1.ModuleInstance
		Expect(k8sClient.Get(ctx, middle.provider, &mi)).To(Succeed())
		mi.Status.RequiredContracts = []string{base.contract}
		Expect(k8sClient.Status().Update(ctx, &mi)).To(Succeed())
		var user releasesv1alpha1.ModuleInstance
		Expect(k8sClient.Get(ctx, base.user, &user)).To(Succeed())
		Expect(dropFinalizers(&user)).To(Succeed())
		Expect(k8sClient.Delete(ctx, &user)).To(Succeed())
		var kept corev1.ConfigMap
		Expect(k8sClient.Get(ctx, types.NamespacedName{Namespace: namespace, Name: middle.sidecar}, &kept)).To(Succeed())
		kept.Finalizers = []string{"example.com/hold"}
		Expect(k8sClient.Update(ctx, &kept)).To(Succeed())
		DeferCleanup(func() {
			Expect(k8sClient.Get(ctx, client.ObjectKeyFromObject(&kept), &kept)).To(Succeed())
			Expect(dropFinalizers(&kept)).To(Succeed())
		})

		startProviderManager()
		held := func(nn types.NamespacedName) {
			GinkgoHelper()
			Eventually(func(g Gomega) {
				var got releasesv1alpha1.ModuleInstance
				g.Expect(k8sClient.Get(ctx, nn, &got)).To(Succeed())
				ready := apimeta.FindStatusCondition(got.Status.Conditions, status.ReadyCondition)
				g.Expect(ready).NotTo(BeNil())
				g.Expect(ready.Reason).To(Equal(status.DependentsRemainReason))
			}, goesOnWithin, 100*time.Millisecond).Should(Succeed())
		}
		deleteInstance(middle.provider)
		held(middle.provider)
		deleteInstance(base.provider)
		held(base.provider)

		Expect(k8sClient.Get(ctx, middle.provider, &mi)).To(Succeed())
		mi.Annotations = map[string]string{releasesv1alpha1.AnnotationForceProviderDelete: "true"}
		Expect(k8sClient.Update(ctx, &mi)).To(Succeed())

		Eventually(func() bool { return configMapExists(base.sidecar) }, goesOnWithin, 100*time.Millisecond).
			Should(BeFalse(), "base goes on once middle deletes")
	})
})

// withIdentityOf gives the stub render the identity of an instance named name,
// for a spec that runs several providers side by side.
func withIdentityOf(name string, result *render.RenderResult) *render.RenderResult {
	sum := sha256.Sum256([]byte(name))
	id := fmt.Appendf(nil, "00000000-0000-0000-0000-%x", sum[:6])
	for _, r := range result.Resources {
		r.JSON = bytes.ReplaceAll(r.JSON, []byte(stubInstanceUUID), id)
	}
	return result
}
