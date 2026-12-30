package controller

import (
	"context"
	"fmt"
	"sync"
	"time"

	fluxmeta "github.com/fluxcd/pkg/apis/meta"
	sourcev1 "github.com/fluxcd/source-controller/api/v1"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	apimeta "k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/tools/events"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	releasesv1alpha1 "github.com/open-platform-model/opm-controller/api/v1alpha1"
	"github.com/open-platform-model/opm-controller/internal/apply"
	opmsource "github.com/open-platform-model/opm-controller/internal/source"
	"github.com/open-platform-model/opm-controller/internal/status"
)

var _ = Describe("One owner for one instance", func() {
	ctx := context.Background()
	var cmKey = types.NamespacedName{Name: "test-module", Namespace: periodicNamespace}

	// packageOf creates a ModulePackage with a ready source whose render is
	// the stub ConfigMap, the same identity every stub instance has.
	packageOf := func(name string, prune bool) (types.NamespacedName, func()) {
		src := &sourcev1.OCIRepository{
			ObjectMeta: metav1.ObjectMeta{Name: name + "-src", Namespace: periodicNamespace},
			Spec:       sourcev1.OCIRepositorySpec{URL: "oci://example.com/repo", Interval: metav1.Duration{Duration: time.Minute}},
		}
		Expect(k8sClient.Create(ctx, src)).To(Succeed())
		src.Status.Conditions = []metav1.Condition{{Type: fluxmeta.ReadyCondition, Status: metav1.ConditionTrue,
			Reason: "Succeeded", Message: "ready", LastTransitionTime: metav1.Now()}}
		src.Status.Artifact = &fluxmeta.Artifact{URL: "http://source-controller/a.tar.gz", Revision: "main@sha256:one",
			Digest: "sha256:one", Path: "a", LastUpdateTime: metav1.Now()}
		Expect(k8sClient.Status().Update(ctx, src)).To(Succeed())
		DeferCleanup(func() { Expect(client.IgnoreNotFound(k8sClient.Delete(ctx, src))).To(Succeed()) })
		pkg := &releasesv1alpha1.ModulePackage{
			ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: periodicNamespace},
			Spec: releasesv1alpha1.ModulePackageSpec{
				SourceRef: releasesv1alpha1.SourceReference{Kind: opmsource.SourceKindOCIRepository, Name: src.Name},
				Path:      "app", Interval: metav1.Duration{Duration: time.Minute}, Prune: new(prune),
			},
		}
		Expect(k8sClient.Create(ctx, pkg)).To(Succeed())
		r := &ModulePackageReconciler{
			Client: k8sClient, Scheme: k8sClient.Scheme(),
			ResourceManager:   apply.NewResourceManager(k8sClient, "opm-controller"),
			EventRecorder:     events.NewFakeRecorder(100),
			Fetcher:           &stubFetcher{pathInArtifact: "app"},
			Renderer:          &stubPackageRenderer{result: stubRenderResult(periodicNamespace, nil)},
			ControllerVersion: testControllerVersion, LibraryVersion: testLibraryVersion,
			DriftRenderInterval: 30 * time.Minute,
		}
		nn := client.ObjectKeyFromObject(pkg)
		return nn, func() {
			_, err := r.Reconcile(ctx, reconcile.Request{NamespacedName: nn})
			Expect(err).NotTo(HaveOccurred())
		}
	}
	instanceOf := func(name string, prune bool) (types.NamespacedName, func()) {
		nn := createPeriodicInstance(ctx, name)
		var mi releasesv1alpha1.ModuleInstance
		Expect(k8sClient.Get(ctx, nn, &mi)).To(Succeed())
		mi.Spec.Prune = new(prune)
		Expect(k8sClient.Update(ctx, &mi)).To(Succeed())
		r := periodicReconciler(&callCountingRenderer{}, 0)
		return nn, func() {
			_, err := r.Reconcile(ctx, reconcile.Request{NamespacedName: nn})
			Expect(err).NotTo(HaveOccurred())
		}
	}
	getMI := func(nn types.NamespacedName) *releasesv1alpha1.ModuleInstance {
		var mi releasesv1alpha1.ModuleInstance
		Expect(k8sClient.Get(ctx, nn, &mi)).To(Succeed())
		return &mi
	}
	getPkg := func(nn types.NamespacedName) *releasesv1alpha1.ModulePackage {
		var pkg releasesv1alpha1.ModulePackage
		Expect(k8sClient.Get(ctx, nn, &pkg)).To(Succeed())
		return &pkg
	}
	ready := func(conds []metav1.Condition) *metav1.Condition {
		return apimeta.FindStatusCondition(conds, status.ReadyCondition)
	}
	deleteUntilGone := func(obj client.Object, once func()) {
		Expect(k8sClient.Delete(ctx, obj)).To(Succeed())
		Eventually(func() bool {
			once()
			return apierrors.IsNotFound(k8sClient.Get(ctx, client.ObjectKeyFromObject(obj), obj))
		}, 20*time.Second, 100*time.Millisecond).Should(BeTrue())
	}
	uid := func() types.UID {
		var cm corev1.ConfigMap
		Expect(k8sClient.Get(ctx, cmKey, &cm)).To(Succeed())
		return cm.UID
	}

	It("refuses the second owner and lets it take over without downtime", func() {
		miKey, mi := instanceOf("owner-first", false)
		pkgKey, pkg := packageOf("owner-second", true)
		mi()
		mi()
		first := uid()

		pkg()
		pkg()
		refused := getPkg(pkgKey)
		Expect(ready(refused.Status.Conditions).Reason).To(Equal(status.DuplicateOwnerReason))
		Expect(ready(refused.Status.Conditions).Message).To(ContainSubstring("ModuleInstance default/owner-first"))
		Expect(refused.Status.Inventory).To(BeNil())
		Expect(refused.Status.InstanceUUID).To(BeEmpty())
		Expect(refused.Status.ApplyStartedAt).To(BeNil())

		deleteUntilGone(getMI(miKey), mi)
		pkg()
		Expect(ready(getPkg(pkgKey).Status.Conditions).Status).To(Equal(metav1.ConditionTrue))
		Expect(uid()).To(Equal(first), "the object was never deleted")
	})

	It("lets exactly one of two that start at once apply", func() {
		miKey, mi := instanceOf("owner-race-a", false)
		pkgKey, pkg := packageOf("owner-race-b", false)
		mi()
		pkg()
		var wg sync.WaitGroup
		for _, once := range []func(){mi, pkg} {
			wg.Add(1)
			go func() {
				defer GinkgoRecover()
				defer wg.Done()
				once()
			}()
		}
		wg.Wait()
		verdicts := func() []string {
			return []string{ready(getMI(miKey).Status.Conditions).Reason, ready(getPkg(pkgKey).Status.Conditions).Reason}
		}
		won := verdicts()
		Expect(won).To(ContainElement(status.DuplicateOwnerReason))
		Expect(won).To(ContainElement(status.ReconciliationSucceededReason))
		for range 2 {
			mi()
			pkg()
			Expect(verdicts()).To(Equal(won), "the owner does not change")
		}
	})

	It("keeps the objects of two owners that exist already", func() {
		miKey, mi := instanceOf("owner-old-a", true)
		pkgKey, pkg := packageOf("owner-old-b", true)
		mi()
		mi()
		// What an earlier release left: the package records the same instance.
		pkg()
		p := getPkg(pkgKey)
		p.Status.InstanceUUID = stubRenderUUID
		p.Status.Inventory = getMI(miKey).Status.Inventory.DeepCopy()
		Expect(k8sClient.Status().Update(ctx, p)).To(Succeed())

		pkg()
		mi()
		Expect(ready(getPkg(pkgKey).Status.Conditions).Status).To(Equal(metav1.ConditionTrue))
		Expect(ready(getPkg(pkgKey).Status.Conditions).Message).To(ContainSubstring("Also applied by ModuleInstance default/owner-old-a"))
		Expect(ready(getMI(miKey).Status.Conditions).Status).To(Equal(metav1.ConditionTrue))
		Expect(ready(getMI(miKey).Status.Conditions).Message).To(ContainSubstring("Also applied by ModulePackage default/owner-old-b"))
		first := uid()

		deleteUntilGone(getMI(miKey), mi)
		Consistently(uid, time.Second, 100*time.Millisecond).Should(Equal(first))

		// The last owner removes them.
		deleteUntilGone(getPkg(pkgKey), pkg)
		expectGone(cmKey, &corev1.ConfigMap{})
	})

	It("creates a deleted object of a ModulePackage again, and writes no other", func() {
		pkgKey, pkg := packageOf("owner-restore", true)
		pkg()
		pkg()
		for i := range 2 {
			var cm corev1.ConfigMap
			Expect(k8sClient.Get(ctx, cmKey, &cm)).To(Succeed())
			Expect(k8sClient.Delete(ctx, &cm)).To(Succeed())
			if i == 1 {
				p := getPkg(pkgKey)
				p.Annotations = map[string]string{releasesv1alpha1.AnnotationReconcileRequestedAt: fmt.Sprint(i)}
				Expect(k8sClient.Update(ctx, p)).To(Succeed())
			}
			pkg() // inside the drift render interval
			Expect(k8sClient.Get(ctx, cmKey, &cm)).To(Succeed())
			Expect(getPkg(pkgKey).Status.ApplyStartedAt).To(BeNil())
		}
		var cm corev1.ConfigMap
		Expect(k8sClient.Get(ctx, cmKey, &cm)).To(Succeed())
		cm.Data["message"] = "edited"
		Expect(k8sClient.Update(ctx, &cm)).To(Succeed())
		p := getPkg(pkgKey)
		p.Annotations = map[string]string{releasesv1alpha1.AnnotationReconcileRequestedAt: "again"}
		Expect(k8sClient.Update(ctx, p)).To(Succeed())
		pkg()
		Expect(k8sClient.Get(ctx, cmKey, &cm)).To(Succeed())
		Expect(cm.Data["message"]).To(Equal("edited"))
		deleteUntilGone(getPkg(pkgKey), pkg)
	})
	It("names the command that removes only the record of the cli", func() {
		miKey, _ := instanceOf("owner-cli-record", true)
		mi := getMI(miKey)
		mi.Spec.Owner = releasesv1alpha1.OwnerCLI
		Expect(k8sClient.Update(ctx, mi)).To(Succeed())
		mi = getMI(miKey)
		mi.Status.InstanceUUID = stubRenderUUID
		mi.Status.Inventory = &releasesv1alpha1.Inventory{Entries: []releasesv1alpha1.InventoryEntry{
			{Kind: "ConfigMap", Namespace: periodicNamespace, Name: "test-module", Version: "v1"}}}
		Expect(k8sClient.Status().Update(ctx, mi)).To(Succeed())

		pkgKey, pkg := packageOf("owner-after-cli", true)
		pkg()
		pkg()
		message := ready(getPkg(pkgKey).Status.Conditions).Message
		Expect(message).To(ContainSubstring("kubectl delete moduleinstance owner-cli-record -n default"))
		Expect(message).To(ContainSubstring("do not run opm instance delete"))
		Expect(message).NotTo(ContainSubstring("spec.prune"))
	})

	It("keeps what another object lists after one of two changed its identity", func() {
		miKey, mi := instanceOf("owner-moved-a", true)
		pkgKey, pkg := packageOf("owner-moved-b", true)
		mi()
		mi()
		pkg()
		p := getPkg(pkgKey)
		// The package holds the same ConfigMap under another identity.
		p.Status.InstanceUUID = "00000000-0000-0000-0000-00000000aaaa"
		p.Status.Inventory = getMI(miKey).Status.Inventory.DeepCopy()
		Expect(k8sClient.Status().Update(ctx, p)).To(Succeed())
		first := uid()

		deleteUntilGone(getMI(miKey), mi)
		Consistently(uid, time.Second, 100*time.Millisecond).Should(Equal(first))
	})

})
