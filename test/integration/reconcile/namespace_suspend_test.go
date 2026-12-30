package reconcile_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	corev1 "k8s.io/api/core/v1"
	rbacv1 "k8s.io/api/rbac/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	apimeta "k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/kubernetes/scheme"
	"k8s.io/client-go/tools/events"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/config"
	"sigs.k8s.io/controller-runtime/pkg/envtest"
	metricsserver "sigs.k8s.io/controller-runtime/pkg/metrics/server"
	"sigs.k8s.io/yaml"

	releasesv1alpha1 "github.com/open-platform-model/opm-controller/api/v1alpha1"
	"github.com/open-platform-model/opm-controller/internal/apply"
	opmcontroller "github.com/open-platform-model/opm-controller/internal/controller"
	"github.com/open-platform-model/opm-controller/internal/render"
	"github.com/open-platform-model/opm-controller/internal/status"
)

// namespaceSuspendKey is written out, not taken from the library: it is what
// an administrator types.
const namespaceSuspendKey = "opmodel.dev/suspend"

// versionMessageRenderer renders the stub ConfigMap with the module version
// as its message, so the cluster shows which version was applied. The stub's
// one identity is replaced by one for each namespace, as instances of a real
// module have, so that instances of two namespaces do not refuse each other.
type versionMessageRenderer struct{}

func (versionMessageRenderer) RenderModule(
	_ context.Context, _, namespace, _, version string, _ *releasesv1alpha1.RawValues,
) (*render.RenderResult, error) {
	values := &releasesv1alpha1.RawValues{}
	values.Raw = fmt.Appendf(nil, `{"message": %q}`, version)
	result := stubRenderResult(namespace, values)
	sum := sha256.Sum256([]byte(namespace))
	identity := fmt.Sprintf("%x-%x-%x-%x-%x", sum[:4], sum[4:6], sum[6:8], sum[8:10], sum[10:16])
	for _, resource := range result.Resources {
		resource.JSON = bytes.ReplaceAll(resource.JSON, []byte(stubInstanceUUID), []byte(identity))
	}
	return result, nil
}

// The manager-driven proof of the watch on namespaces. The manager runs as a
// user with the ClusterRole the controller ships, so a right the watch needs
// and the role lacks fails here. The only addition is the right to manage
// ConfigMaps, which an apply without a ServiceAccount needs. Instances are
// reconciled again only after an hour, so a change that shows within seconds
// came from the watch.
var _ = Describe("the suspend annotation of a namespace (manager-driven)", func() {
	const (
		soon  = 10 * time.Second
		poll  = 50 * time.Millisecond
		quiet = 1500 * time.Millisecond
	)

	var gets *getCountingClient

	// shippedRules are the rules of the controller's ClusterRole.
	shippedRules := func() []rbacv1.PolicyRule {
		GinkgoHelper()
		raw, err := os.ReadFile(filepath.Join("..", "..", "..", "config", "rbac", "role.yaml"))
		Expect(err).NotTo(HaveOccurred())
		var role rbacv1.ClusterRole
		Expect(yaml.UnmarshalStrict(raw, &role)).To(Succeed())
		Expect(role.Rules).NotTo(BeEmpty())
		return role.Rules
	}

	// startManager runs a manager with the ModuleInstance controller as a new
	// user who holds rules, and returns what ends when the manager does.
	startManager := func(rules []rbacv1.PolicyRule, options config.Controller) <-chan error {
		GinkgoHelper()
		role := &rbacv1.ClusterRole{
			ObjectMeta: metav1.ObjectMeta{GenerateName: "namespace-suspend-"},
			Rules: append(slices.Clone(rules), rbacv1.PolicyRule{
				APIGroups: []string{""}, Resources: []string{"configmaps"}, Verbs: []string{"*"},
			}),
		}
		Expect(k8sClient.Create(ctx, role)).To(Succeed())
		binding := &rbacv1.ClusterRoleBinding{
			ObjectMeta: metav1.ObjectMeta{Name: role.Name},
			RoleRef:    rbacv1.RoleRef{APIGroup: rbacv1.GroupName, Kind: "ClusterRole", Name: role.Name},
			Subjects:   []rbacv1.Subject{{APIGroup: rbacv1.GroupName, Kind: rbacv1.UserKind, Name: role.Name}},
		}
		Expect(k8sClient.Create(ctx, binding)).To(Succeed())
		DeferCleanup(func() {
			Expect(k8sClient.Delete(ctx, binding)).To(Succeed())
			Expect(k8sClient.Delete(ctx, role)).To(Succeed())
		})
		user, err := testEnv.AddUser(envtest.User{Name: role.Name}, cfg)
		Expect(err).NotTo(HaveOccurred())

		options.SkipNameValidation = new(true)
		mgr, err := ctrl.NewManager(user.Config(), ctrl.Options{
			Scheme:                 scheme.Scheme,
			LeaderElection:         false,
			Metrics:                metricsserver.Options{BindAddress: "0"},
			HealthProbeBindAddress: "0",
			Controller:             options,
		})
		Expect(err).NotTo(HaveOccurred())
		gets = &getCountingClient{Client: mgr.GetClient(), gets: map[client.ObjectKey]int{}}
		reconciler := &opmcontroller.ModuleInstanceReconciler{
			ClaimSources:      unusedClaimSources(),
			Client:            gets,
			APIReader:         mgr.GetAPIReader(),
			Scheme:            mgr.GetScheme(),
			RestConfig:        user.Config(),
			ResourceManager:   apply.NewResourceManager(mgr.GetClient(), "opm-controller"),
			EventRecorder:     events.NewFakeRecorder(1024),
			Renderer:          versionMessageRenderer{},
			ReconcileInterval: time.Hour,
		}
		Expect(reconciler.SetupWithManager(mgr)).To(Succeed())

		mgrCtx, cancelMgr := context.WithCancel(ctx)
		ended := make(chan error, 1)
		stopped := make(chan struct{})
		go func() {
			defer close(stopped)
			ended <- mgr.Start(mgrCtx)
		}()
		DeferCleanup(func() {
			cancelMgr()
			Eventually(stopped).WithTimeout(time.Minute).Should(BeClosed())
		})
		return ended
	}

	newNamespace := func(annotations map[string]string) string {
		GinkgoHelper()
		ns := &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{GenerateName: "ns-suspend-", Annotations: annotations}}
		Expect(k8sClient.Create(ctx, ns)).To(Succeed())
		return ns.Name
	}
	changeNamespace := func(name string, mutate func(*corev1.Namespace)) {
		GinkgoHelper()
		var ns corev1.Namespace
		Expect(k8sClient.Get(ctx, client.ObjectKey{Name: name}, &ns)).To(Succeed())
		base := ns.DeepCopy()
		if ns.Annotations == nil {
			ns.Annotations = map[string]string{}
		}
		mutate(&ns)
		Expect(k8sClient.Patch(ctx, &ns, client.MergeFrom(base))).To(Succeed())
	}
	mark := func(name, value string) {
		GinkgoHelper()
		changeNamespace(name, func(ns *corev1.Namespace) { ns.Annotations[namespaceSuspendKey] = value })
	}
	unmark := func(name string) {
		GinkgoHelper()
		changeNamespace(name, func(ns *corev1.Namespace) { delete(ns.Annotations, namespaceSuspendKey) })
	}

	// install creates an instance and removes it while the manager still runs.
	install := func(namespace, name string, mutate ...func(*releasesv1alpha1.ModuleInstance)) client.ObjectKey {
		GinkgoHelper()
		mi := &releasesv1alpha1.ModuleInstance{
			ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: namespace},
			Spec: releasesv1alpha1.ModuleInstanceSpec{
				Module: releasesv1alpha1.ModuleReference{Path: "opmodel.dev/test/module", Version: "v0.1.0"},
			},
		}
		for _, m := range mutate {
			m(mi)
		}
		Expect(k8sClient.Create(ctx, mi)).To(Succeed())
		key := client.ObjectKeyFromObject(mi)
		DeferCleanup(func() {
			Expect(client.IgnoreNotFound(k8sClient.Delete(ctx, mi))).To(Succeed())
			Eventually(func() bool {
				return apierrors.IsNotFound(k8sClient.Get(ctx, key, &releasesv1alpha1.ModuleInstance{}))
			}).WithTimeout(soon).WithPolling(poll).Should(BeTrue())
		})
		return key
	}
	setVersion := func(key client.ObjectKey, version string) {
		GinkgoHelper()
		var mi releasesv1alpha1.ModuleInstance
		Expect(k8sClient.Get(ctx, key, &mi)).To(Succeed())
		base := mi.DeepCopy()
		mi.Spec.Module.Version = version
		Expect(k8sClient.Patch(ctx, &mi, client.MergeFrom(base))).To(Succeed())
	}

	ready := func(key client.ObjectKey) func() metav1.Condition {
		return func() metav1.Condition {
			var mi releasesv1alpha1.ModuleInstance
			if err := k8sClient.Get(ctx, key, &mi); err != nil {
				return metav1.Condition{Message: err.Error()}
			}
			if c := apimeta.FindStatusCondition(mi.Status.Conditions, status.ReadyCondition); c != nil {
				return *c
			}
			return metav1.Condition{}
		}
	}
	version := func(namespace string) func() string {
		return func() string {
			var cm corev1.ConfigMap
			if err := k8sClient.Get(ctx, client.ObjectKey{Namespace: namespace, Name: "test-module"}, &cm); err != nil {
				return ""
			}
			return cm.Data["message"]
		}
	}
	eventuallyReady := func(key client.ObjectKey) {
		GinkgoHelper()
		Eventually(ready(key)).WithTimeout(soon).WithPolling(poll).Should(HaveField("Status", metav1.ConditionTrue))
	}
	eventuallySuspended := func(key client.ObjectKey, message string) {
		GinkgoHelper()
		Eventually(ready(key)).WithTimeout(soon).WithPolling(poll).Should(And(
			HaveField("Reason", "Suspended"), HaveField("Message", ContainSubstring(message))))
	}
	// settled returns how often the controller read the instance, once no read
	// follows any more.
	settled := func(key client.ObjectKey) int {
		GinkgoHelper()
		var n int
		Eventually(func(g Gomega) {
			n = gets.getsOf(key)
			g.Consistently(func() int { return gets.getsOf(key) }).
				WithTimeout(quiet).WithPolling(poll).Should(Equal(n))
		}).WithTimeout(30 * time.Second).Should(Succeed())
		return n
	}
	expectNotReconciled := func(key client.ObjectKey, before int, why string) {
		GinkgoHelper()
		Consistently(func() int { return gets.getsOf(key) }).
			WithTimeout(quiet).WithPolling(poll).Should(Equal(before), why)
	}

	It("suspends the instances of the namespace, and no others, as soon as it is set", func() {
		startManager(shippedRules(), config.Controller{})
		shop, other := newNamespace(nil), newNamespace(nil)
		app, elsewhere := install(shop, "app"), install(other, "app")
		cli := install(shop, "by-cli", func(mi *releasesv1alpha1.ModuleInstance) {
			mi.Spec.Owner = releasesv1alpha1.OwnerCLI
		})
		eventuallyReady(app)
		eventuallyReady(elsewhere)
		Eventually(ready(cli)).WithTimeout(soon).WithPolling(poll).
			Should(HaveField("Reason", status.ManagedExternallyReason))
		elsewhereReads, cliReads := settled(elsewhere), settled(cli)

		mark(shop, "true")

		eventuallySuspended(app, "Reconciliation is suspended by the annotation opmodel.dev/suspend on the namespace "+shop)
		expectNotReconciled(elsewhere, elsewhereReads, "an instance of another namespace")
		expectNotReconciled(cli, cliReads, "a CLI-owned instance")
	})

	DescribeTable("lets the instances go on with the version that waited",
		func(lift func(namespace string)) {
			startManager(shippedRules(), config.Controller{})
			shop := newNamespace(nil)
			app := install(shop, "app")
			eventuallyReady(app)
			Expect(version(shop)()).To(Equal("v0.1.0"))
			mark(shop, "true")
			eventuallySuspended(app, shop)
			setVersion(app, "v0.2.0")
			Consistently(version(shop)).WithTimeout(quiet).WithPolling(poll).Should(Equal("v0.1.0"))

			lift(shop)

			Eventually(version(shop)).WithTimeout(soon).WithPolling(poll).Should(Equal("v0.2.0"))
			eventuallyReady(app)
		},
		Entry("when the annotation is removed", func(ns string) { unmark(ns) }),
		Entry("when it is set to false", func(ns string) { mark(ns, "false") }),
	)

	It("leaves an instance with spec.suspend suspended when the annotation is removed", func() {
		startManager(shippedRules(), config.Controller{})
		shop := newNamespace(map[string]string{namespaceSuspendKey: "true"})
		app := install(shop, "app", func(mi *releasesv1alpha1.ModuleInstance) { mi.Spec.Suspend = true })
		eventuallySuspended(app, shop)

		unmark(shop)

		Eventually(ready(app)).WithTimeout(soon).WithPolling(poll).Should(And(
			HaveField("Reason", "Suspended"), HaveField("Message", "Reconciliation is suspended")))
		Expect(version(shop)()).To(BeEmpty())
	})

	It("reports another wrong value as soon as it is written", func() {
		startManager(shippedRules(), config.Controller{})
		shop := newNamespace(map[string]string{namespaceSuspendKey: "ture"})
		app := install(shop, "app")
		eventuallySuspended(app, "ture")
		mark(shop, "yes")
		eventuallySuspended(app, "yes")
		mark(shop, "true")
		eventuallySuspended(app, "Reconciliation is suspended by the annotation opmodel.dev/suspend on the namespace "+shop)
		Expect(version(shop)()).To(BeEmpty())
	})

	// The last step of both specs sets the annotation, so they pass only when
	// a watch is there that leaves the other events out.
	It("does not reconcile an instance when anything else of the namespace changes", func() {
		startManager(shippedRules(), config.Controller{})
		shop := newNamespace(nil)
		app := install(shop, "app")
		eventuallyReady(app)
		reads := settled(app)

		changeNamespace(shop, func(ns *corev1.Namespace) { ns.Labels["team"] = "shop" })
		changeNamespace(shop, func(ns *corev1.Namespace) { ns.Annotations["example.com/note"] = "x" })
		changeNamespace(shop, func(ns *corev1.Namespace) { ns.Annotations["opmodel.dev/prune"] = "false" })
		mark(shop, "false")
		expectNotReconciled(app, reads, "false means the same as no annotation")

		mark(shop, "true")
		eventuallySuspended(app, shop)
	})

	It("does not reconcile an instance when the namespace is deleted or created", func() {
		startManager(shippedRules(), config.Controller{})
		shop := newNamespace(nil)
		app := install(shop, "app")
		eventuallyReady(app)
		reads := settled(app)

		// Envtest runs no namespace controller: the spec finalizes the
		// namespace itself, and the instance stays.
		clientset, err := kubernetes.NewForConfig(cfg)
		Expect(err).NotTo(HaveOccurred())
		Expect(k8sClient.Delete(ctx, &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: shop}})).To(Succeed())
		var going corev1.Namespace
		Expect(k8sClient.Get(ctx, client.ObjectKey{Name: shop}, &going)).To(Succeed())
		going.Spec.Finalizers = nil
		_, err = clientset.CoreV1().Namespaces().Finalize(ctx, &going, metav1.UpdateOptions{})
		Expect(err).NotTo(HaveOccurred())
		Eventually(func() bool {
			return apierrors.IsNotFound(k8sClient.Get(ctx, client.ObjectKey{Name: shop}, &corev1.Namespace{}))
		}).WithTimeout(soon).WithPolling(poll).Should(BeTrue())
		expectNotReconciled(app, reads, "the namespace was deleted")

		Expect(k8sClient.Create(ctx, &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: shop}})).To(Succeed())
		expectNotReconciled(app, reads, "the namespace was created")

		mark(shop, "true")
		eventuallySuspended(app, shop)
	})

	It("does not run with a role that may only get namespaces", func() {
		rules := shippedRules()
		for i := range rules {
			if slices.Contains(rules[i].Resources, "namespaces") {
				Expect(rules[i].Resources).To(HaveLen(1))
				rules[i].Verbs = []string{"get"}
			}
		}
		shop := newNamespace(map[string]string{namespaceSuspendKey: "true"})
		plain := newNamespace(nil)
		ended := startManager(rules, config.Controller{CacheSyncTimeout: 3 * time.Second})
		// No controller runs that could release a finalizer, and none adds one.
		install(shop, "app")
		install(plain, "app")

		Eventually(ended).WithTimeout(20 * time.Second).Should(Receive(HaveOccurred()))
		Expect(version(shop)()).To(BeEmpty())
		Expect(version(plain)()).To(BeEmpty())
	})
})
