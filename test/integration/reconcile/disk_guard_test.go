package reconcile_test

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/open-platform-model/library/opm/k8s/labels"
	"github.com/open-platform-model/library/opm/kernel"
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	rbacv1 "k8s.io/api/rbac/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	apimeta "k8s.io/apimachinery/pkg/api/meta"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/types"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"

	releasesv1alpha1 "github.com/open-platform-model/opm-controller/api/v1alpha1"
	opmreconcile "github.com/open-platform-model/opm-controller/internal/reconcile"
	"github.com/open-platform-model/opm-controller/internal/render"
	opmsource "github.com/open-platform-model/opm-controller/internal/source"
	"github.com/open-platform-model/opm-controller/internal/status"
)

// The shapes of a stateful app as the two catalog majors render it. Catalog 4
// renders a claim of its own that the pod template mounts; catalog 5 renders a
// claim template, from which Kubernetes makes "<volume>-<statefulset>-0".
type diskApp struct{ ns, name string }

func (a diskApp) set() string                { return a.name + "-db" }
func (a diskApp) oldClaim(vol string) string { return a.name + "-db-" + vol }
func (a diskApp) newClaim(vol string) string { return vol + "-" + a.set() + "-0" }
func (a diskApp) key(n string) types.NamespacedName {
	return types.NamespacedName{Namespace: a.ns, Name: n}
}

func (a diskApp) labels(extra ...string) map[string]any {
	l := map[string]any{
		labels.ManagedBy:               labels.ManagedByController,
		labels.ModuleInstanceName:      a.name,
		labels.ModuleInstanceNamespace: a.ns,
		labels.ModuleInstanceUUID:      stubInstanceUUID,
		labels.Name:                    "db",
	}
	for i := 0; i+1 < len(extra); i += 2 {
		l[extra[i]] = extra[i+1]
	}
	return l
}

func (a diskApp) object(o map[string]any) *kernel.Compiled {
	b, err := json.Marshal(o)
	Expect(err).NotTo(HaveOccurred())
	return cueResource(string(b))
}

func claimSpec() map[string]any {
	return map[string]any{
		"accessModes": []any{"ReadWriteOnce"},
		"resources":   map[string]any{"requests": map[string]any{"storage": "1Gi"}},
	}
}

// statefulSet renders the StatefulSet; templates and mounted are volume names.
func (a diskApp) statefulSet(image string, templates, mounted []string) *kernel.Compiled {
	podLabels := map[string]any{"app": a.set()}
	pod := map[string]any{"containers": []any{map[string]any{"name": "db", "image": image}}}
	volumes := make([]any, 0, len(mounted))
	for _, v := range mounted {
		volumes = append(volumes, map[string]any{
			"name": v, "persistentVolumeClaim": map[string]any{"claimName": a.oldClaim(v)},
		})
	}
	if len(volumes) > 0 {
		pod["volumes"] = volumes
	}
	spec := map[string]any{
		"serviceName": a.set(),
		"selector":    map[string]any{"matchLabels": podLabels},
		"template":    map[string]any{"metadata": map[string]any{"labels": podLabels}, "spec": pod},
	}
	claims := make([]any, 0, len(templates))
	for _, v := range templates {
		claims = append(claims, map[string]any{
			"metadata": map[string]any{"name": v, "labels": a.labels(labels.VolumeName, v)},
			"spec":     claimSpec(),
		})
	}
	if len(claims) > 0 {
		spec["volumeClaimTemplates"] = claims
	}
	return a.object(map[string]any{
		"apiVersion": "apps/v1", "kind": "StatefulSet",
		"metadata": map[string]any{"name": a.set(), "namespace": a.ns, "labels": a.labels()},
		"spec":     spec,
	})
}

func (a diskApp) catalog4(vols ...string) *render.RenderResult {
	var out []*kernel.Compiled
	for _, v := range vols {
		out = append(out, a.object(map[string]any{
			"apiVersion": "v1", "kind": "PersistentVolumeClaim",
			"metadata": map[string]any{"name": a.oldClaim(v), "namespace": a.ns, "labels": a.labels(labels.VolumeName, v)},
			"spec":     claimSpec(),
		}))
	}
	return &render.RenderResult{Resources: append(out, a.statefulSet("db:1", nil, vols))}
}

func (a diskApp) catalog5(vols ...string) *render.RenderResult {
	return &render.RenderResult{Resources: []*kernel.Compiled{a.statefulSet("db:2", vols, nil)}}
}

// makeClaim creates a claim as the StatefulSet controller or a user would.
// envtest runs neither.
func (a diskApp) makeClaim(name, vol string) {
	GinkgoHelper()
	l := map[string]string{}
	for k, v := range a.labels(labels.VolumeName, vol) {
		l[k] = v.(string)
	}
	Expect(k8sClient.Create(ctx, &corev1.PersistentVolumeClaim{
		ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: a.ns, Labels: l},
		Spec: corev1.PersistentVolumeClaimSpec{
			AccessModes: []corev1.PersistentVolumeAccessMode{corev1.ReadWriteOnce},
			Resources: corev1.VolumeResourceRequirements{
				Requests: corev1.ResourceList{corev1.ResourceStorage: resource.MustParse("1Gi")},
			},
		},
	})).To(Succeed())
}

// removeClaim deletes a claim; envtest has no controller that lifts its
// protection finalizer.
func (a diskApp) removeClaim(name string) {
	GinkgoHelper()
	claim := &corev1.PersistentVolumeClaim{ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: a.ns}}
	Expect(k8sClient.Delete(ctx, claim)).To(Succeed())
	Expect(client.IgnoreNotFound(dropFinalizers(claim))).To(Succeed())
	expectGone(a.key(name), &corev1.PersistentVolumeClaim{})
}

func (a diskApp) removeSet() {
	GinkgoHelper()
	Expect(k8sClient.Delete(ctx, &appsv1.StatefulSet{ObjectMeta: metav1.ObjectMeta{Name: a.set(), Namespace: a.ns}},
		client.PropagationPolicy(metav1.DeletePropagationBackground))).To(Succeed())
	expectGone(a.key(a.set()), &appsv1.StatefulSet{})
}

// move does what the docs page does: the disk goes to the new claim name.
func (a diskApp) move(vols ...string) {
	GinkgoHelper()
	a.removeSet()
	for _, v := range vols {
		a.removeClaim(a.oldClaim(v))
		a.makeClaim(a.newClaim(v), v)
	}
}

// cluster is what a refusal must leave as it is.
func (a diskApp) cluster() string {
	GinkgoHelper()
	var sets appsv1.StatefulSetList
	Expect(k8sClient.List(ctx, &sets, client.InNamespace(a.ns))).To(Succeed())
	var claims corev1.PersistentVolumeClaimList
	Expect(k8sClient.List(ctx, &claims, client.InNamespace(a.ns))).To(Succeed())
	out := make([]string, 0, len(sets.Items)+len(claims.Items))
	for _, s := range sets.Items {
		out = append(out, fmt.Sprintf("sts %s %s %d", s.Name, s.UID, s.Generation))
	}
	for _, c := range claims.Items {
		out = append(out, fmt.Sprintf("pvc %s %s %t", c.Name, c.UID, c.DeletionTimestamp == nil))
	}
	return strings.Join(out, "\n")
}

var diskApps int

func newDiskApp() diskApp {
	GinkgoHelper()
	diskApps++
	ns := fmt.Sprintf("disks-%s-%d", time.Now().Format("150405"), diskApps)
	Expect(k8sClient.Create(ctx, &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: ns}})).To(Succeed())
	return diskApp{ns: ns, name: "shop"}
}

var _ = Describe("An apply that would start a stateful app on an empty disk", func() {
	var (
		app    diskApp
		rec    *actionRecorder
		params *opmreconcile.ModuleInstanceParams
		nn     types.NamespacedName
	)

	instance := func() *releasesv1alpha1.ModuleInstance {
		GinkgoHelper()
		var mi releasesv1alpha1.ModuleInstance
		Expect(k8sClient.Get(ctx, nn, &mi)).To(Succeed())
		return &mi
	}
	edit := func(change func(*releasesv1alpha1.ModuleInstance)) {
		GinkgoHelper()
		mi := instance()
		change(mi)
		Expect(k8sClient.Update(ctx, mi)).To(Succeed())
	}
	apply := func(r *render.RenderResult) {
		GinkgoHelper()
		params.Renderer = &stubRenderer{result: r}
		Expect(reconcileInstance(params, nn)).To(Succeed())
	}
	ready := func() *metav1.Condition {
		GinkgoHelper()
		return apimeta.FindStatusCondition(instance().Status.Conditions, status.ReadyCondition)
	}
	expectReady := func() {
		GinkgoHelper()
		c := ready()
		Expect(c.Status).To(Equal(metav1.ConditionTrue), "%s: %s", c.Reason, c.Message)
	}
	expectRefused := func(claims ...string) {
		GinkgoHelper()
		c := ready()
		Expect(c.Reason).To(Equal(status.DiskRefusedReason), c.Message)
		Expect(c.Status).To(Equal(metav1.ConditionFalse))
		for _, claim := range claims {
			Expect(c.Message).To(ContainSubstring(claim))
		}
		Expect(c.Message).To(ContainSubstring("Move to catalog 5"))
	}
	// refuses applies r twice and requires that neither the cluster nor the
	// record of the last apply moves.
	refuses := func(r *render.RenderResult, claims ...string) {
		GinkgoHelper()
		before := app.cluster()
		was := instance().Status
		rec.events = nil
		apply(r)
		apply(r)
		expectRefused(claims...)
		Expect(app.cluster()).To(Equal(before), "nothing is written or deleted")
		now := instance().Status
		Expect(now.Inventory).To(Equal(was.Inventory))
		Expect(now.LastAppliedRenderDigest).To(Equal(was.LastAppliedRenderDigest))
		Expect(now.ApplyStartedAt).To(Equal(was.ApplyStartedAt))
		Expect(rec.withReason(status.DiskRefusedReason)).To(HaveLen(1), "one event on the transition")
		Expect(rec.withReason(status.PrunedReason)).To(BeEmpty())
	}
	install := func(r *render.RenderResult) {
		GinkgoHelper()
		mi := &releasesv1alpha1.ModuleInstance{
			ObjectMeta: metav1.ObjectMeta{Name: app.name, Namespace: app.ns},
			Spec: releasesv1alpha1.ModuleInstanceSpec{
				Module: releasesv1alpha1.ModuleReference{Path: "opmodel.dev/test/module", Version: "v0.1.0"},
				Prune:  new(true),
			},
		}
		Expect(k8sClient.Create(ctx, mi)).To(Succeed())
		ensureFinalizer(params, nn)
		apply(r)
		expectReady()
	}

	BeforeEach(func() {
		app = newDiskApp()
		nn = app.key(app.name)
		rec = &actionRecorder{}
		params = reconcileParams()
		params.EventRecorder = rec
	})

	DescribeTable("refuses the move from a named claim to a claim template",
		func(change func(*releasesv1alpha1.ModuleInstance)) {
			install(app.catalog4("data"))
			edit(change)
			refuses(app.catalog5("data"), app.oldClaim("data"), app.newClaim("data"))
		},
		Entry("as it is", func(*releasesv1alpha1.ModuleInstance) {}),
		Entry("with forceConflicts", func(mi *releasesv1alpha1.ModuleInstance) {
			mi.Spec.Rollout = &releasesv1alpha1.RolloutSpec{ForceConflicts: true}
		}),
		Entry("with forceConflicts and dataPolicy Delete", func(mi *releasesv1alpha1.ModuleInstance) {
			mi.Spec.Rollout = &releasesv1alpha1.RolloutSpec{ForceConflicts: true}
			mi.Spec.DataPolicy = releasesv1alpha1.DataPolicyDelete
		}),
	)

	DescribeTable("refuses the move from a claim template to a named claim",
		func(force bool) {
			install(app.catalog5("data"))
			app.makeClaim(app.newClaim("data"), "data")
			edit(func(mi *releasesv1alpha1.ModuleInstance) {
				mi.Spec.Rollout = &releasesv1alpha1.RolloutSpec{ForceConflicts: force}
				mi.Spec.DataPolicy = releasesv1alpha1.DataPolicyDelete
			})
			refuses(app.catalog4("data"), app.newClaim("data"), app.oldClaim("data"))
		},
		Entry("as it is", false),
		Entry("with forceConflicts and dataPolicy Delete", true),
	)

	It("refuses when the StatefulSet was deleted and the disk was not moved", func() {
		install(app.catalog4("data"))
		app.removeSet()
		refuses(app.catalog5("data"), app.oldClaim("data"), app.newClaim("data"))
	})

	// An empty claim left by an earlier try must not pass for the moved disk.
	It("refuses without a StatefulSet also when the new claim exists, until the old one lets go", func() {
		install(app.catalog4("data"))
		app.removeSet()
		app.makeClaim(app.newClaim("data"), "data")
		refuses(app.catalog5("data"), app.oldClaim("data"), app.newClaim("data"))

		// The data was copied: the old claim is no longer the app's.
		var old corev1.PersistentVolumeClaim
		Expect(k8sClient.Get(ctx, app.key(app.oldClaim("data")), &old)).To(Succeed())
		delete(old.Labels, labels.ModuleInstanceName)
		Expect(k8sClient.Update(ctx, &old)).To(Succeed())
		apply(app.catalog5("data"))

		expectReady()
		Expect(k8sClient.Get(ctx, app.key(app.oldClaim("data")), &old)).To(Succeed(), "the old claim is kept")
	})

	// A forced recreate deletes too.
	DescribeTable("does not recreate a released claim", func(taken []string) {
		classed := func(class string) *render.RenderResult {
			return &render.RenderResult{Resources: []*kernel.Compiled{app.object(map[string]any{
				"apiVersion": "v1", "kind": "PersistentVolumeClaim",
				"metadata": map[string]any{"name": "data", "namespace": app.ns, "labels": app.labels()},
				"spec": map[string]any{
					"accessModes": []any{"ReadWriteOnce"}, "storageClassName": class,
					"resources": map[string]any{"requests": map[string]any{"storage": "1Gi"}},
				},
			})}}
		}
		install(classed("slow"))
		edit(func(mi *releasesv1alpha1.ModuleInstance) {
			mi.Spec.DataPolicy = releasesv1alpha1.DataPolicyDelete
			mi.Spec.Rollout = &releasesv1alpha1.RolloutSpec{ForceConflicts: true}
		})
		var claim corev1.PersistentVolumeClaim
		Expect(k8sClient.Get(ctx, app.key("data"), &claim)).To(Succeed())
		for _, l := range taken {
			delete(claim.Labels, l)
		}
		// No controller of envtest lifts the protection, so a recreate that
		// is not refused would wait for ever.
		claim.Finalizers = nil
		Expect(k8sClient.Update(ctx, &claim)).To(Succeed())
		before := app.cluster()

		apply(classed("fast"))

		Expect(ready().Reason).To(Equal(status.ClaimConflictReason), ready().Message)
		Expect(ready().Message).To(ContainSubstring("no longer carries the label"))
		Expect(app.cluster()).To(Equal(before))
	},
		Entry("with the instance name label taken", []string{labels.ModuleInstanceName}),
		Entry("with both instance labels taken", []string{labels.ModuleInstanceName, labels.ModuleInstanceUUID}),
	)

	// The old claim is still in the inventory, and dataPolicy Delete prunes
	// claims: without its label it is not the instance's to delete.
	DescribeTable("never deletes a claim whose instance label was taken",
		func(deleteInstance bool, taken ...string) {
			install(app.catalog4("data"))
			edit(func(mi *releasesv1alpha1.ModuleInstance) { mi.Spec.DataPolicy = releasesv1alpha1.DataPolicyDelete })
			app.removeSet()
			app.makeClaim(app.newClaim("data"), "data")
			var old corev1.PersistentVolumeClaim
			Expect(k8sClient.Get(ctx, app.key(app.oldClaim("data")), &old)).To(Succeed())
			for _, l := range taken {
				delete(old.Labels, l)
			}
			Expect(k8sClient.Update(ctx, &old)).To(Succeed())
			rec.events = nil

			if deleteInstance {
				Expect(k8sClient.Delete(ctx, instance())).To(Succeed())
				reconcileInstanceUntilGone(params, nn)
			} else {
				apply(app.catalog5("data"))
				expectReady()
			}

			Expect(k8sClient.Get(ctx, app.key(app.oldClaim("data")), &old)).To(Succeed())
			Expect(old.DeletionTimestamp).To(BeNil(), "the claim is not deleted")
			left := rec.withReason(status.LeftBehindReason)
			Expect(left).To(HaveLen(1))
			Expect(left[0].note).To(ContainSubstring("no longer carries the label"))
		},
		Entry("by the prune of the next version", false, labels.ModuleInstanceName),
		Entry("by the delete of the instance", true, labels.ModuleInstanceName),
		Entry("by the prune, with both labels taken", false, labels.ModuleInstanceName, labels.ModuleInstanceUUID),
		Entry("by the delete, with both labels taken", true, labels.ModuleInstanceName, labels.ModuleInstanceUUID),
	)

	It("refuses to go back from a claim that somebody set by hand on the StatefulSet", func() {
		install(app.catalog4("data"))
		app.makeClaim("by-hand", "data")
		set := &appsv1.StatefulSet{ObjectMeta: metav1.ObjectMeta{Name: app.set(), Namespace: app.ns}}
		Expect(k8sClient.Patch(ctx, set, client.RawPatch(types.JSONPatchType, []byte(
			`[{"op":"replace","path":"/spec/template/spec/volumes/0/persistentVolumeClaim/claimName","value":"by-hand"}]`)),
			client.FieldOwner(kubectlEdit))).To(Succeed())
		next := app.catalog4("data")
		next.Resources[len(next.Resources)-1] = app.statefulSet("db:2", nil, []string{"data"})

		refuses(next, "by-hand", app.oldClaim("data"))
	})

	It("names only the volumes that were not moved", func() {
		install(app.catalog4("data", "wal"))
		app.move("data")
		refuses(app.catalog5("data", "wal"), app.oldClaim("wal"))
		Expect(ready().Message).NotTo(ContainSubstring(app.oldClaim("data")))
	})

	It("goes on once the disk is moved, on the next try and after a resume", func() {
		install(app.catalog4("data"))
		edit(func(mi *releasesv1alpha1.ModuleInstance) { mi.Spec.DataPolicy = releasesv1alpha1.DataPolicyDelete })
		refuses(app.catalog5("data"))

		app.move("data")
		apply(app.catalog5("data"))
		expectReady()
		var set appsv1.StatefulSet
		Expect(k8sClient.Get(ctx, app.key(app.set()), &set)).To(Succeed())
		Expect(set.Spec.VolumeClaimTemplates).To(HaveLen(1))
		Expect(k8sClient.Get(ctx, app.key(app.newClaim("data")), &corev1.PersistentVolumeClaim{})).To(Succeed())
	})

	It("goes on after a suspend, a move and a resume", func() {
		install(app.catalog4("data"))
		refuses(app.catalog5("data"))
		edit(func(mi *releasesv1alpha1.ModuleInstance) { mi.Spec.Suspend = true })
		apply(app.catalog5("data"))
		app.move("data")
		edit(func(mi *releasesv1alpha1.ModuleInstance) { mi.Spec.Suspend = false })

		apply(app.catalog5("data"))

		expectReady()
	})

	It("lets the way back to the version that uses the disk through", func() {
		install(app.catalog4("data"))
		refuses(app.catalog5("data"))

		apply(app.catalog4("data"))

		expectReady()
	})

	It("lets the way back through after an apply that ended halfway", func() {
		install(app.catalog4("data"))
		mi := instance()
		now := metav1.Now()
		mi.Status.ApplyStartedAt = &now
		Expect(k8sClient.Status().Update(ctx, mi)).To(Succeed())
		refuses(app.catalog5("data"))

		apply(app.catalog4("data"))

		expectReady()
		Expect(instance().Status.ApplyStartedAt).To(BeNil())
	})

	// A resume before the version changed: the reconcile would restore the
	// StatefulSet and an empty claim of the old name.
	It("does not restore the old version over a moved disk", func() {
		install(app.catalog4("data"))
		app.move("data")

		apply(app.catalog4("data"))

		expectRefused(app.newClaim("data"), app.oldClaim("data"))
		var set appsv1.StatefulSet
		Expect(apierrors.IsNotFound(k8sClient.Get(ctx, app.key(app.set()), &set))).To(BeTrue())
		Expect(apierrors.IsNotFound(k8sClient.Get(ctx, app.key(app.oldClaim("data")),
			&corev1.PersistentVolumeClaim{}))).To(BeTrue(), "no empty claim is created")
	})

	// A restore of the render applied last: the app was running on the claim
	// it mounts, whatever else is left beside it.
	DescribeTable("restores a deleted StatefulSet beside a leftover claim",
		func(render func(diskApp) *render.RenderResult, mine, leftover func(diskApp) string) {
			install(render(app))
			// envtest makes no claim from a claim template.
			if err := k8sClient.Get(ctx, app.key(mine(app)), &corev1.PersistentVolumeClaim{}); err != nil {
				app.makeClaim(mine(app), "data")
			}
			app.makeClaim(leftover(app), "data")
			apply(render(app))
			app.removeSet()

			apply(render(app))

			expectReady()
			Expect(k8sClient.Get(ctx, app.key(app.set()), &appsv1.StatefulSet{})).To(Succeed())
		},
		Entry("catalog 4 beside an empty claim of catalog 5",
			func(a diskApp) *render.RenderResult { return a.catalog4("data") },
			func(a diskApp) string { return a.oldClaim("data") }, func(a diskApp) string { return a.newClaim("data") }),
		Entry("catalog 5 beside the kept claim of catalog 4",
			func(a diskApp) *render.RenderResult { return a.catalog5("data") },
			func(a diskApp) string { return a.newClaim("data") }, func(a diskApp) string { return a.oldClaim("data") }),
	)

	It("lets a volume that is new in the app through", func() {
		install(app.catalog4("data"))
		apply(app.catalog4("data", "cache"))
		expectReady()
	})

	It("never blocks a delete", func() {
		install(app.catalog4("data"))
		refuses(app.catalog5("data"))
		Expect(k8sClient.Delete(ctx, instance())).To(Succeed())

		reconcileInstanceUntilGone(params, nn)
	})

	It("stops before any write when the claims cannot be read", func() {
		install(app.catalog4("data"))
		before := app.cluster()
		params.APIReader = claimsUnavailable{k8sClient}
		edit(func(mi *releasesv1alpha1.ModuleInstance) {
			mi.Spec.Rollout = &releasesv1alpha1.RolloutSpec{ForceConflicts: true}
		})

		apply(app.catalog5("data"))

		Expect(ready().Reason).To(Equal(status.ApplyFailedReason))
		Expect(ready().Message).To(ContainSubstring("try again"))
		Expect(app.cluster()).To(Equal(before))
	})

	It("refuses as a ServiceAccount that may not read claims, and names the right", func() {
		install(app.catalog4("data"))
		sa := &corev1.ServiceAccount{ObjectMeta: metav1.ObjectMeta{Name: "applier", Namespace: app.ns}}
		role := &rbacv1.Role{
			ObjectMeta: metav1.ObjectMeta{Name: "applier", Namespace: app.ns},
			Rules: []rbacv1.PolicyRule{{
				APIGroups: []string{"apps"}, Resources: []string{"statefulsets"},
				Verbs: []string{"get", "list", "create", "update", "patch", "delete"},
			}},
		}
		binding := &rbacv1.RoleBinding{
			ObjectMeta: metav1.ObjectMeta{Name: "applier", Namespace: app.ns},
			RoleRef:    rbacv1.RoleRef{APIGroup: rbacv1.GroupName, Kind: "Role", Name: "applier"},
			Subjects:   []rbacv1.Subject{{Kind: rbacv1.ServiceAccountKind, Name: "applier", Namespace: app.ns}},
		}
		for _, o := range []client.Object{sa, role, binding} {
			Expect(k8sClient.Create(ctx, o)).To(Succeed())
		}
		params = reconcileParamsWithConfig()
		params.EventRecorder = rec
		edit(func(mi *releasesv1alpha1.ModuleInstance) { mi.Spec.ServiceAccountName = "applier" })
		before := app.cluster()

		apply(app.catalog5("data"))

		expectRefused("get persistentvolumeclaims in namespace " + app.ns)
		Expect(app.cluster()).To(Equal(before))
	})

	It("refuses without a StatefulSet when the new claim may not be read", func() {
		install(app.catalog4("data"))
		app.removeSet()
		sa := &corev1.ServiceAccount{ObjectMeta: metav1.ObjectMeta{Name: "applier", Namespace: app.ns}}
		role := &rbacv1.Role{
			ObjectMeta: metav1.ObjectMeta{Name: "applier", Namespace: app.ns},
			Rules: []rbacv1.PolicyRule{
				{
					APIGroups: []string{"apps"}, Resources: []string{"statefulsets"},
					Verbs: []string{"get", "list", "create", "update", "patch", "delete"},
				},
				{
					APIGroups: []string{""}, Resources: []string{"persistentvolumeclaims"},
					ResourceNames: []string{app.oldClaim("data")}, Verbs: []string{"get"},
				},
			},
		}
		binding := &rbacv1.RoleBinding{
			ObjectMeta: metav1.ObjectMeta{Name: "applier", Namespace: app.ns},
			RoleRef:    rbacv1.RoleRef{APIGroup: rbacv1.GroupName, Kind: "Role", Name: "applier"},
			Subjects:   []rbacv1.Subject{{Kind: rbacv1.ServiceAccountKind, Name: "applier", Namespace: app.ns}},
		}
		for _, o := range []client.Object{sa, role, binding} {
			Expect(k8sClient.Create(ctx, o)).To(Succeed())
		}
		params = reconcileParamsWithConfig()
		params.EventRecorder = rec
		edit(func(mi *releasesv1alpha1.ModuleInstance) { mi.Spec.ServiceAccountName = "applier" })
		before := app.cluster()

		apply(app.catalog5("data"))

		expectRefused(app.oldClaim("data"), "get persistentvolumeclaims in namespace "+app.ns)
		Expect(app.cluster()).To(Equal(before))
	})

	It("guards a ModulePackage the same way, and lets the finished move through", func() {
		const sourceName = "disk-src"
		c := readySource((&faults{}).client(), sourceName)
		pkgParams := &opmreconcile.ModulePackageParams{
			Client:          c,
			ResourceManager: reconcileParams().ResourceManager,
			EventRecorder:   rec,
			Fetcher:         packageDirFetcher{path: "releases/app"},
		}
		pkg := &releasesv1alpha1.ModulePackage{
			ObjectMeta: metav1.ObjectMeta{Name: "pkg", Namespace: app.ns},
			Spec: releasesv1alpha1.ModulePackageSpec{
				SourceRef: releasesv1alpha1.SourceReference{Kind: opmsource.SourceKindOCIRepository, Name: sourceName},
				Path:      "releases/app",
				Prune:     new(true),
				Rollout:   &releasesv1alpha1.RolloutSpec{ForceConflicts: true},
			},
		}
		Expect(k8sClient.Create(ctx, pkg)).To(Succeed())
		key := app.key("pkg")
		run := func(r *render.RenderResult) *metav1.Condition {
			GinkgoHelper()
			pkgParams.Renderer = &stubPackageRenderer{result: r}
			for range 2 {
				_, err := opmreconcile.ReconcileModulePackage(ctx, pkgParams, ctrl.Request{NamespacedName: key})
				Expect(err).NotTo(HaveOccurred())
			}
			var got releasesv1alpha1.ModulePackage
			Expect(k8sClient.Get(ctx, key, &got)).To(Succeed())
			return apimeta.FindStatusCondition(got.Status.Conditions, status.ReadyCondition)
		}
		Expect(run(app.catalog4("data")).Status).To(Equal(metav1.ConditionTrue))
		before := app.cluster()
		rec.events = nil

		refused := run(app.catalog5("data"))

		Expect(refused.Reason).To(Equal(status.DiskRefusedReason), refused.Message)
		Expect(refused.Message).To(ContainSubstring(app.oldClaim("data")))
		Expect(app.cluster()).To(Equal(before))
		Expect(rec.withReason(status.DiskRefusedReason)).To(HaveLen(1))

		app.move("data")
		Expect(run(app.catalog5("data")).Status).To(Equal(metav1.ConditionTrue))

		// A restore beside a leftover claim goes on here too.
		app.makeClaim(app.oldClaim("data"), "data")
		app.removeSet()
		Expect(run(app.catalog5("data")).Status).To(Equal(metav1.ConditionTrue))
		Expect(k8sClient.Get(ctx, app.key(app.set()), &appsv1.StatefulSet{})).To(Succeed())
	})
})

// claimsUnavailable answers a read of claims with a server error.
type claimsUnavailable struct{ client.Reader }

func (r claimsUnavailable) Get(
	ctx context.Context, key client.ObjectKey, obj client.Object, opts ...client.GetOption,
) error {
	if u, ok := obj.(*unstructured.Unstructured); ok && u.GetKind() == "PersistentVolumeClaim" {
		return apierrors.NewServiceUnavailable("try again")
	}
	return r.Reader.Get(ctx, key, obj, opts...)
}

func (r claimsUnavailable) List(ctx context.Context, list client.ObjectList, opts ...client.ListOption) error {
	if u, ok := list.(*unstructured.UnstructuredList); ok && strings.HasPrefix(u.GetKind(), "PersistentVolumeClaim") {
		return apierrors.NewServiceUnavailable("try again")
	}
	return r.Reader.List(ctx, list, opts...)
}
