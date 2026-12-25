package reconcile_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/go-logr/logr/funcr"
	corev1 "k8s.io/api/core/v1"
	rbacv1 "k8s.io/api/rbac/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	apimeta "k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
	logf "sigs.k8s.io/controller-runtime/pkg/log"

	"github.com/open-platform-model/library/opm/k8s/labels"

	releasesv1alpha1 "github.com/open-platform-model/opm-controller/api/v1alpha1"
	"github.com/open-platform-model/opm-controller/internal/providerclaim"
	opmreconcile "github.com/open-platform-model/opm-controller/internal/reconcile"
	"github.com/open-platform-model/opm-controller/internal/status"
)

// namespaceUnavailable answers a read of a Namespace with a server error.
type namespaceUnavailable struct{ client.Reader }

func (r namespaceUnavailable) Get(
	ctx context.Context, key client.ObjectKey, obj client.Object, opts ...client.GetOption,
) error {
	if _, ok := obj.(*corev1.Namespace); ok {
		return apierrors.NewServiceUnavailable("try again")
	}
	return r.Reader.Get(ctx, key, obj, opts...)
}

// scopeUnknown cannot look up the scope of any kind.
type scopeUnknown struct{ client.Client }

func (c scopeUnknown) RESTMapper() apimeta.RESTMapper { return failingMapper{c.Client.RESTMapper()} }

type failingMapper struct{ apimeta.RESTMapper }

func (failingMapper) RESTMapping(schema.GroupKind, ...string) (*apimeta.RESTMapping, error) {
	return nil, errors.New("discovery failed")
}

// namespaceForbidden answers a read of a Namespace with Forbidden, as the API
// server does for a controller installed without that right.
type namespaceForbidden struct{ client.Reader }

func (r namespaceForbidden) Get(
	ctx context.Context, key client.ObjectKey, obj client.Object, opts ...client.GetOption,
) error {
	if _, ok := obj.(*corev1.Namespace); ok {
		return apierrors.NewForbidden(schema.GroupResource{Resource: "namespaces"}, key.Name, nil)
	}
	return r.Reader.Get(ctx, key, obj, opts...)
}

var _ = Describe("Deleting an instance in a terminating namespace", func() {
	const contract = "opmodel.dev/catalogs/example/traits/backup@v1alpha1"

	var (
		rec    *actionRecorder
		params *opmreconcile.ModuleInstanceParams
		ns     string
		nn     types.NamespacedName
		n      int
	)

	BeforeEach(func() {
		n++
		ns = fmt.Sprintf("teardown-%s-%d", time.Now().Format("150405"), n)
		nn = types.NamespacedName{Namespace: ns, Name: "app"}
		Expect(k8sClient.Create(ctx, &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: ns}})).To(Succeed())
		rec = &actionRecorder{}
		params = reconcileParamsWithConfig()
		params.EventRecorder = rec
		params.ClaimSources = unusedClaimSources()
	})

	// seed creates the instance with a recorded inventory: what an apply left.
	// Its ServiceAccount does not exist, as after a namespace controller took
	// it first.
	seed := func(serviceAccount string, entries ...releasesv1alpha1.InventoryEntry) {
		GinkgoHelper()
		mi := &releasesv1alpha1.ModuleInstance{
			ObjectMeta: metav1.ObjectMeta{Name: nn.Name, Namespace: ns, Finalizers: []string{opmreconcile.FinalizerName}},
			Spec: releasesv1alpha1.ModuleInstanceSpec{
				Module:             releasesv1alpha1.ModuleReference{Path: "opmodel.dev/test/module", Version: "v0.1.0"},
				Prune:              true,
				ServiceAccountName: serviceAccount,
			},
		}
		Expect(k8sClient.Create(ctx, mi)).To(Succeed())
		mi.Status.Inventory = &releasesv1alpha1.Inventory{Entries: entries, Count: int64(len(entries))}
		Expect(k8sClient.Status().Update(ctx, mi)).To(Succeed())
	}

	configMapEntry := func() releasesv1alpha1.InventoryEntry {
		GinkgoHelper()
		conf := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Name: "conf", Namespace: ns}}
		Expect(k8sClient.Create(ctx, conf)).To(Succeed())
		return releasesv1alpha1.InventoryEntry{Kind: "ConfigMap", Namespace: ns, Name: "conf", Version: "v1"}
	}

	clusterRoleEntry := func() releasesv1alpha1.InventoryEntry {
		GinkgoHelper()
		role := &rbacv1.ClusterRole{ObjectMeta: metav1.ObjectMeta{Name: ns, Labels: managedStubLabels()}}
		Expect(k8sClient.Create(ctx, role)).To(Succeed())
		return releasesv1alpha1.InventoryEntry{Group: rbacv1.GroupName, Kind: "ClusterRole", Name: ns, Version: "v1"}
	}

	// teardown asks for the deletion of the namespace and of the instance.
	// envtest runs no namespace controller, so the namespace stays Terminating
	// and nothing but the controller under test removes anything.
	teardown := func() {
		GinkgoHelper()
		Expect(k8sClient.Delete(ctx, &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: ns}})).To(Succeed())
		Expect(k8sClient.Delete(ctx, &releasesv1alpha1.ModuleInstance{
			ObjectMeta: metav1.ObjectMeta{Name: nn.Name, Namespace: ns},
		})).To(Succeed())
	}

	reconcile := func() {
		GinkgoHelper()
		_, err := opmreconcile.ReconcileModuleInstance(ctx, params, ctrl.Request{NamespacedName: nn})
		Expect(err).NotTo(HaveOccurred())
	}

	ready := func() *metav1.Condition {
		GinkgoHelper()
		var mi releasesv1alpha1.ModuleInstance
		Expect(k8sClient.Get(ctx, nn, &mi)).To(Succeed())
		return apimeta.FindStatusCondition(mi.Status.Conditions, status.ReadyCondition)
	}

	It("releases at once and leaves the namespace's objects to Kubernetes", func() {
		seed("gone-sa", configMapEntry())
		teardown()

		reconcile()

		expectInstanceGone(nn)
		Expect(k8sClient.Get(ctx, types.NamespacedName{Namespace: ns, Name: "conf"}, &corev1.ConfigMap{})).To(Succeed(),
			"the controller sends no delete inside a terminating namespace")
	})

	It("holds for an object outside the namespace that it cannot remove, and names it", func() {
		seed("gone-sa", configMapEntry(), clusterRoleEntry())
		teardown()

		reconcile()

		c := ready()
		Expect(c.Reason).To(Equal(status.DeletionSAMissingReason))
		Expect(c.Message).To(ContainSubstring("ClusterRole/" + ns))
		Expect(c.Message).NotTo(ContainSubstring("ConfigMap"))
		Expect(c.Message).To(ContainSubstring("Ways out: (1) set spec.prune=false"))
		Expect(c.Message).To(ContainSubstring(releasesv1alpha1.AnnotationForceDeleteOrphan))
	})

	It("removes an object outside the namespace with the rights of a ServiceAccount that went first", func() {
		role := clusterRoleEntry()
		grant := &rbacv1.ClusterRole{
			ObjectMeta: metav1.ObjectMeta{Name: ns + "-grant"},
			Rules: []rbacv1.PolicyRule{{
				APIGroups: []string{rbacv1.GroupName}, Resources: []string{"clusterroles"},
				ResourceNames: []string{ns}, Verbs: []string{"get", "delete"},
			}},
		}
		binding := &rbacv1.ClusterRoleBinding{
			ObjectMeta: metav1.ObjectMeta{Name: ns + "-grant"},
			RoleRef:    rbacv1.RoleRef{APIGroup: rbacv1.GroupName, Kind: "ClusterRole", Name: ns + "-grant"},
			Subjects:   []rbacv1.Subject{{Kind: rbacv1.ServiceAccountKind, Name: "gone-sa", Namespace: ns}},
		}
		Expect(k8sClient.Create(ctx, grant)).To(Succeed())
		Expect(k8sClient.Create(ctx, binding)).To(Succeed())
		DeferCleanup(func() {
			Expect(k8sClient.Delete(ctx, binding)).To(Succeed())
			Expect(k8sClient.Delete(ctx, grant)).To(Succeed())
		})
		seed("gone-sa", configMapEntry(), role)
		teardown()

		reconcileInstanceUntilGone(params, nn)

		err := k8sClient.Get(ctx, types.NamespacedName{Name: ns}, &rbacv1.ClusterRole{})
		Expect(apierrors.IsNotFound(err)).To(BeTrue(), "the ClusterRole must be gone, got %v", err)
	})

	It("looks at a stalled deletion again after a minute", func() {
		seed("gone-sa", clusterRoleEntry())
		teardown()

		res, err := opmreconcile.ReconcileModuleInstance(ctx, params, ctrl.Request{NamespacedName: nn})

		Expect(err).NotTo(HaveOccurred())
		Expect(res.RequeueAfter).To(Equal(time.Minute))
	})

	It("removes an object outside the namespace when it can", func() {
		seed("", configMapEntry(), clusterRoleEntry())
		teardown()

		reconcileInstanceUntilGone(params, nn)

		err := k8sClient.Get(ctx, types.NamespacedName{Name: ns}, &rbacv1.ClusterRole{})
		Expect(apierrors.IsNotFound(err)).To(BeTrue(), "the ClusterRole must be gone, got %v", err)
	})

	It("removes the claim of a provider as itself, also when others use it, and names them", func() {
		claimName := ns + ".app"
		claim := storeClaim(claimName, nn.Name, contract)
		claim.Spec.ProviderRef.Namespace = ns
		Expect(controllerutil.AddFinalizer(claim, providerclaim.FinalizerName)).To(BeTrue())
		Expect(k8sClient.Update(ctx, claim)).To(Succeed())
		consumer := demandContracts(ns+"-user", contract)
		DeferCleanup(func() {
			Expect(client.IgnoreNotFound(k8sClient.Delete(ctx, &releasesv1alpha1.ModuleInstance{
				ObjectMeta: metav1.ObjectMeta{Name: consumer.Name, Namespace: consumer.Namespace},
			}))).To(Succeed())
		})
		seed("gone-sa", releasesv1alpha1.InventoryEntry{
			Group: releasesv1alpha1.GroupVersion.Group, Kind: providerclaim.Kind, Name: claimName, Version: "v1alpha1",
		})
		teardown()

		reconcile()

		expectInstanceGone(nn)
		err := k8sClient.Get(ctx, types.NamespacedName{Name: claimName}, &releasesv1alpha1.TransformerRegistration{})
		Expect(apierrors.IsNotFound(err)).To(BeTrue(), "the claim must be gone, got %v", err)
		events := rec.withReason(status.ProviderForceDeletedReason)
		Expect(events).To(HaveLen(1))
		Expect(events[0].note).To(ContainSubstring(consumer.String()))
	})

	It("removes a cluster-scoped object that the inventory records with a namespace", func() {
		entry := clusterRoleEntry()
		entry.Namespace = ns
		seed("", entry)
		teardown()

		reconcileInstanceUntilGone(params, nn)

		err := k8sClient.Get(ctx, types.NamespacedName{Name: ns}, &rbacv1.ClusterRole{})
		Expect(apierrors.IsNotFound(err)).To(BeTrue(), "the ClusterRole must be gone, got %v", err)
	})

	It("releases for a kind that no longer exists, inside and outside the namespace", func() {
		gone := releasesv1alpha1.InventoryEntry{Group: "gone.example.com", Kind: "Widget", Name: "w", Version: "v1"}
		inside := gone
		inside.Namespace = ns
		seed("gone-sa", inside, gone)
		teardown()

		reconcile()

		expectInstanceGone(nn)
	})

	It("retries when the scope of a kind cannot be looked up", func() {
		params.Client = scopeUnknown{k8sClient}
		seed("gone-sa", configMapEntry())
		teardown()

		_, err := opmreconcile.ReconcileModuleInstance(ctx, params, ctrl.Request{NamespacedName: nn})

		Expect(err).To(MatchError(ContainSubstring("discovery failed")))
		Expect(ready()).To(BeNil(), "nothing is judged without the scope")
	})

	It("names in the log what it leaves outside the namespace", func() {
		seed("gone-sa", releasesv1alpha1.InventoryEntry{Kind: "Namespace", Name: "stays-" + ns, Version: "v1"})
		teardown()
		var lines []string
		logged := logf.IntoContext(ctx, funcr.New(func(_, args string) { lines = append(lines, args) }, funcr.Options{}))

		_, err := opmreconcile.ReconcileModuleInstance(logged, params, ctrl.Request{NamespacedName: nn})

		Expect(err).NotTo(HaveOccurred())
		expectInstanceGone(nn)
		Expect(strings.Join(lines, "\n")).To(ContainSubstring("Namespace/stays-" + ns))
	})

	It("retries when it cannot read the namespace for a moment", func() {
		params.APIReader = namespaceUnavailable{k8sClient}
		seed("gone-sa", configMapEntry())
		teardown()

		_, err := opmreconcile.ReconcileModuleInstance(ctx, params, ctrl.Request{NamespacedName: nn})

		Expect(err).To(MatchError(ContainSubstring("try again")))
		Expect(ready()).To(BeNil(), "nothing is judged without the namespace")
	})

	It("behaves as before when it may not read the namespace", func() {
		params.APIReader = namespaceForbidden{k8sClient}
		seed("gone-sa", configMapEntry())
		teardown()

		reconcile()

		Expect(ready().Reason).To(Equal(status.DeletionSAMissingReason))
	})
})

// managedStubLabels are the labels of an object the stub instance applied.
func managedStubLabels() map[string]string {
	return map[string]string{
		labels.ManagedBy:          labels.ManagedByController,
		labels.ModuleInstanceUUID: stubInstanceUUID,
	}
}

var _ = Describe("Deleting the namespace of a provider with prune off", func() {
	It("does not hold, and names the users on the claim", func() {
		const contract = "opmodel.dev/catalogs/example/traits/backup@v1alpha1"
		ns := "teardown-keep-" + time.Now().Format("150405")
		Expect(k8sClient.Create(ctx, &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: ns}})).To(Succeed())
		claim := storeClaim(ns+".app", "app", contract)
		claim.Spec.ProviderRef.Namespace = ns
		Expect(controllerutil.AddFinalizer(claim, providerclaim.FinalizerName)).To(BeTrue())
		Expect(k8sClient.Update(ctx, claim)).To(Succeed())
		consumer := demandContracts(ns+"-user", contract)
		DeferCleanup(func() {
			Expect(client.IgnoreNotFound(k8sClient.Delete(ctx, &releasesv1alpha1.ModuleInstance{
				ObjectMeta: metav1.ObjectMeta{Name: consumer.Name, Namespace: consumer.Namespace},
			}))).To(Succeed())
			Expect(dropFinalizers(claim)).To(Succeed())
			Expect(client.IgnoreNotFound(k8sClient.Delete(ctx, claim))).To(Succeed())
		})

		mi := &releasesv1alpha1.ModuleInstance{
			ObjectMeta: metav1.ObjectMeta{Name: "app", Namespace: ns, Finalizers: []string{opmreconcile.FinalizerName}},
			Spec: releasesv1alpha1.ModuleInstanceSpec{
				Module: releasesv1alpha1.ModuleReference{Path: "opmodel.dev/test/module", Version: "v0.1.0"},
			},
		}
		Expect(k8sClient.Create(ctx, mi)).To(Succeed())
		mi.Status.Inventory = &releasesv1alpha1.Inventory{Count: 1, Entries: []releasesv1alpha1.InventoryEntry{{
			Group: releasesv1alpha1.GroupVersion.Group, Kind: providerclaim.Kind, Name: claim.Name, Version: "v1alpha1",
		}}}
		Expect(k8sClient.Status().Update(ctx, mi)).To(Succeed())
		Expect(k8sClient.Delete(ctx, &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: ns}})).To(Succeed())
		Expect(k8sClient.Delete(ctx, mi)).To(Succeed())

		rec := &actionRecorder{}
		params := reconcileParamsWithConfig()
		params.EventRecorder = rec
		nn := client.ObjectKeyFromObject(mi)
		Expect(reconcileInstance(params, nn)).To(Succeed())

		expectInstanceGone(nn)
		Expect(k8sClient.Get(ctx, client.ObjectKeyFromObject(claim), claim)).To(Succeed())
		Expect(claim.DeletionTimestamp.IsZero()).To(BeTrue(), "prune off deletes nothing")
		events := rec.withReason(status.ProviderForceDeletedReason)
		Expect(events).To(HaveLen(1))
		Expect(events[0].note).To(ContainSubstring(consumer.String()))
	})
})

var _ = Describe("Ways out of a held teardown", func() {
	It("names prune off first, also when the ServiceAccount only lacks a right", func() {
		note := status.NamespaceTeardownHeldNote("gone", nil, "forbidden", false)
		Expect(note).To(ContainSubstring("Ways out: (1) set spec.prune=false"))
	})
})
