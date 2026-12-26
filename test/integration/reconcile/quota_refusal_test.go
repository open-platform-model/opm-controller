package reconcile_test

import (
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	corev1 "k8s.io/api/core/v1"
	rbacv1 "k8s.io/api/rbac/v1"
	apimeta "k8s.io/apimachinery/pkg/api/meta"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/metrics"

	releasesv1alpha1 "github.com/open-platform-model/opm-controller/api/v1alpha1"
	opmreconcile "github.com/open-platform-model/opm-controller/internal/reconcile"
	"github.com/open-platform-model/opm-controller/internal/status"
)

var _ = Describe("A refused apply under a ServiceAccount", func() {
	// deploy creates a namespace with a ServiceAccount that may do verbs with
	// ConfigMaps and an instance that applies as it, and reconciles once.
	deploy := func(name string, quota bool, verbs ...string) (ctrl.Result, *metav1.Condition) {
		GinkgoHelper()
		ns := name + "-" + time.Now().Format("150405")
		Expect(k8sClient.Create(ctx, &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: ns}})).To(Succeed())
		Expect(k8sClient.Create(ctx, &corev1.ServiceAccount{
			ObjectMeta: metav1.ObjectMeta{Name: "applier", Namespace: ns},
		})).To(Succeed())
		Expect(k8sClient.Create(ctx, &rbacv1.Role{
			ObjectMeta: metav1.ObjectMeta{Name: "applier", Namespace: ns},
			Rules:      []rbacv1.PolicyRule{{APIGroups: []string{""}, Resources: []string{"configmaps"}, Verbs: verbs}},
		})).To(Succeed())
		Expect(k8sClient.Create(ctx, &rbacv1.RoleBinding{
			ObjectMeta: metav1.ObjectMeta{Name: "applier", Namespace: ns},
			RoleRef:    rbacv1.RoleRef{APIGroup: rbacv1.GroupName, Kind: "Role", Name: "applier"},
			Subjects:   []rbacv1.Subject{{Kind: rbacv1.ServiceAccountKind, Name: "applier", Namespace: ns}},
		})).To(Succeed())
		if quota {
			// envtest runs no quota controller, so the usage is written here.
			q := &corev1.ResourceQuota{
				ObjectMeta: metav1.ObjectMeta{Name: "q", Namespace: ns},
				Spec:       corev1.ResourceQuotaSpec{Hard: corev1.ResourceList{"configmaps": resource.MustParse("0")}},
			}
			Expect(k8sClient.Create(ctx, q)).To(Succeed())
			q.Status = corev1.ResourceQuotaStatus{
				Hard: q.Spec.Hard, Used: corev1.ResourceList{"configmaps": resource.MustParse("0")},
			}
			Expect(k8sClient.Status().Update(ctx, q)).To(Succeed())
		}
		mi := &releasesv1alpha1.ModuleInstance{
			ObjectMeta: metav1.ObjectMeta{Name: "app", Namespace: ns},
			Spec: releasesv1alpha1.ModuleInstanceSpec{
				Module:             releasesv1alpha1.ModuleReference{Path: "opmodel.dev/test/module", Version: "v0.1.0"},
				ServiceAccountName: "applier",
			},
		}
		Expect(k8sClient.Create(ctx, mi)).To(Succeed())
		params := reconcileParamsWithConfig()
		nn := types.NamespacedName{Namespace: ns, Name: "app"}
		ensureFinalizer(params, nn)
		res, err := opmreconcile.ReconcileModuleInstance(ctx, params, ctrl.Request{NamespacedName: nn})
		Expect(err).NotTo(HaveOccurred())
		Expect(k8sClient.Get(ctx, nn, mi)).To(Succeed())
		return res, apimeta.FindStatusCondition(mi.Status.Conditions, status.ReadyCondition)
	}

	It("is a failed apply that is retried soon when a quota is full", func() {
		res, ready := deploy("quota", true, "get", "list", "create", "update", "patch", "delete")

		Expect(ready.Message).To(ContainSubstring("exceeded quota"))
		Expect(ready.Reason).To(Equal(status.ApplyFailedReason))
		Expect(res.RequeueAfter).To(BeNumerically("<", time.Minute))
	})

	It("is a failed impersonation when a right is missing", func() {
		res, ready := deploy("norights", false, "get", "list")

		Expect(ready.Reason).To(Equal(status.ImpersonationFailedReason))
		Expect(res.RequeueAfter).To(Equal(opmreconcile.StalledRecheckInterval))
	})
})

var _ = Describe("The metrics of an instance that is gone", func() {
	It("are dropped by the next reconcile", func() {
		const name = "metrics-gone"
		series := func() int {
			families, err := metrics.Registry.Gather()
			Expect(err).NotTo(HaveOccurred())
			count := 0
			for _, family := range families {
				for _, m := range family.GetMetric() {
					for _, label := range m.GetLabel() {
						if label.GetName() == "name" && label.GetValue() == name {
							count++
						}
					}
				}
			}
			return count
		}
		mi := &releasesv1alpha1.ModuleInstance{
			ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: namespace},
			Spec: releasesv1alpha1.ModuleInstanceSpec{
				Module:  releasesv1alpha1.ModuleReference{Path: "opmodel.dev/test/module", Version: "v0.1.0"},
				Suspend: true,
			},
		}
		Expect(k8sClient.Create(ctx, mi)).To(Succeed())
		params := reconcileParamsWithConfig()
		nn := types.NamespacedName{Namespace: namespace, Name: name}
		ensureFinalizer(params, nn)
		Expect(reconcileInstance(params, nn)).To(Succeed())
		Expect(series()).To(BeNumerically(">", 0))

		Expect(k8sClient.Get(ctx, nn, mi)).To(Succeed())
		Expect(dropFinalizers(mi)).To(Succeed())
		Expect(k8sClient.Delete(ctx, mi)).To(Succeed())
		Expect(reconcileInstance(params, nn)).To(Succeed())

		Expect(series()).To(BeZero())
	})
})
