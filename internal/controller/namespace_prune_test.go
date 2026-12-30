/*
Copyright 2026.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package controller

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"maps"
	"sync/atomic"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	corev1 "k8s.io/api/core/v1"
	rbacv1 "k8s.io/api/rbac/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	apimeta "k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	"github.com/open-platform-model/library/opm/k8s/labels"
	"github.com/open-platform-model/library/opm/kernel"

	releasesv1alpha1 "github.com/open-platform-model/opm-controller/api/v1alpha1"
	"github.com/open-platform-model/opm-controller/internal/apply"
	opmreconcile "github.com/open-platform-model/opm-controller/internal/reconcile"
	"github.com/open-platform-model/opm-controller/internal/render"
	"github.com/open-platform-model/opm-controller/internal/status"
)

// The annotation and the three sources are written out: they are what an
// administrator types and reads, so a renamed constant must fail here.
const (
	pruneAnnotation = "opmodel.dev/prune"
	fromSpec        = "Spec"
	fromNamespace   = "Namespace"
	fromDefault     = "Default"

	instanceKind = "ModuleInstance"
	packageKind  = "ModulePackage"

	// keptObject stays in every render, droppedObject leaves it.
	keptObject    = "kept"
	droppedObject = "dropped"
)

func pruneMark(value string) map[string]string {
	return map[string]string{pruneAnnotation: value}
}

// markPrune sets the prune annotation, or removes it when value is nil.
func markPrune(ctx context.Context, namespace string, value *string) {
	GinkgoHelper()
	setNamespaceAnnotation(ctx, namespace, pruneAnnotation, value)
}

// objectRenderer renders the ConfigMaps and PersistentVolumeClaims it is told
// to, for either kind. during, when set, runs while the render does.
type objectRenderer struct {
	calls      atomic.Int32
	into       string
	identity   string
	configMaps []string
	claims     []string
	during     func()
	err        error
}

func (r *objectRenderer) RenderModule(
	context.Context, string, string, string, string, *releasesv1alpha1.RawValues,
) (*render.RenderResult, error) {
	return r.result()
}

func (r *objectRenderer) Render(context.Context, string) (string, *render.RenderResult, error) {
	result, err := r.result()
	return render.KindModuleInstance, result, err
}

func (r *objectRenderer) result() (*render.RenderResult, error) {
	r.calls.Add(1)
	if r.during != nil {
		r.during()
	}
	if r.err != nil {
		return nil, r.err
	}
	result := stubRenderResult(r.into, nil)
	result.Resources = nil
	add := func(kind, name string, rest map[string]any) {
		object := map[string]any{"apiVersion": "v1", "kind": kind, "metadata": r.metadata(name)}
		maps.Copy(object, rest)
		raw, err := json.Marshal(object)
		if err != nil {
			panic(err)
		}
		result.Resources = append(result.Resources,
			&kernel.Compiled{JSON: raw, Instance: "app", Component: name, Transformer: "kubernetes#simple"})
	}
	for _, name := range r.configMaps {
		add("ConfigMap", name, map[string]any{"data": map[string]any{"name": name}})
	}
	for _, name := range r.claims {
		add("PersistentVolumeClaim", name, map[string]any{"spec": map[string]any{
			"accessModes": []string{"ReadWriteOnce"},
			"resources":   map[string]any{"requests": map[string]any{"storage": "1Gi"}},
		}})
	}
	return result, nil
}

func (r *objectRenderer) metadata(name string) map[string]any {
	return map[string]any{"name": name, "namespace": r.into, "labels": r.labels()}
}

// labels are those of an object the app applied. Without the instance's name
// a claim is never deleted.
func (r *objectRenderer) labels() map[string]string {
	return map[string]string{
		labels.ManagedBy:               labels.ManagedByController,
		labels.ModuleInstanceNamespace: r.into,
		labels.ModuleInstanceUUID:      r.identity,
		labels.ModuleInstanceName:      "app",
	}
}

// appFields are the fields of a ModuleInstance or a ModulePackage that these
// specs read and change.
type appFields struct {
	prune          **bool
	suspend        *bool
	dataPolicy     *releasesv1alpha1.DataPolicy
	serviceAccount *string
	report         **releasesv1alpha1.PruneStatus
	inventory      **releasesv1alpha1.Inventory
	conditions     []metav1.Condition
}

func fieldsOf(obj client.Object) appFields {
	if pkg, ok := obj.(*releasesv1alpha1.ModulePackage); ok {
		return appFields{&pkg.Spec.Prune, &pkg.Spec.Suspend, &pkg.Spec.DataPolicy, &pkg.Spec.ServiceAccountName,
			&pkg.Status.Prune, &pkg.Status.Inventory, pkg.Status.Conditions}
	}
	mi := obj.(*releasesv1alpha1.ModuleInstance)
	return appFields{&mi.Spec.Prune, &mi.Spec.Suspend, &mi.Spec.DataPolicy, &mi.Spec.ServiceAccountName,
		&mi.Status.Prune, &mi.Status.Inventory, mi.Status.Conditions}
}

// pruneApp is one ModuleInstance or ModulePackage with the controller that
// reconciles it, so that each spec runs for both kinds with one body.
type pruneApp struct {
	kind    string
	nn      types.NamespacedName
	objects *objectRenderer
	sent    *eventLog

	// cached and live are the two readers of the controller, defaultPrune is
	// its launch parameter and renderInterval its --drift-render-interval.
	cached         client.Client
	live           client.Reader
	defaultPrune   bool
	renderInterval time.Duration
}

// newPruneApp creates an app of the kind in namespace that installs
// keptObject and droppedObject into the namespace into. Nothing is reconciled
// yet.
func newPruneApp(ctx context.Context, kind, namespace, into string, mutate ...func(appFields)) *pruneApp {
	GinkgoHelper()
	sum := sha256.Sum256([]byte(kind + namespace))
	a := &pruneApp{
		kind: kind, sent: &eventLog{}, cached: k8sClient, live: k8sClient,
		objects: &objectRenderer{
			into:       into,
			identity:   fmt.Sprintf("%x-%x-%x-%x-%x", sum[:4], sum[4:6], sum[6:8], sum[8:10], sum[10:16]),
			configMaps: []string{keptObject, droppedObject},
		},
	}
	configure := func(obj client.Object) {
		f := fieldsOf(obj)
		*f.prune = nil
		for _, m := range mutate {
			m(f)
		}
	}
	if kind == packageKind {
		a.nn = createSourcedPackage(ctx, namespace, into, func(pkg *releasesv1alpha1.ModulePackage) { configure(pkg) })
	} else {
		a.nn = createVersionedInstance(ctx, namespace, func(mi *releasesv1alpha1.ModuleInstance) { configure(mi) })
	}
	return a
}

// installPruneApp is newPruneApp in one namespace, reconciled until it is
// Ready.
func installPruneApp(ctx context.Context, kind, namespace string, mutate ...func(appFields)) *pruneApp {
	GinkgoHelper()
	a := newPruneApp(ctx, kind, namespace, namespace, mutate...)
	a.settle(ctx)
	return a
}

func withPrune(prune *bool) func(appFields) {
	return func(f appFields) { *f.prune = prune }
}

// reconciler is a new one each time: a controller that restarts between two
// reconciles knows nothing but what the cluster holds.
func (a *pruneApp) reconciler() reconcile.Reconciler {
	if a.kind == packageKind {
		return &ModulePackageReconciler{
			Client: a.cached, APIReader: a.live, Scheme: k8sClient.Scheme(), RestConfig: cfg,
			ResourceManager: apply.NewResourceManager(k8sClient, "opm-controller"),
			EventRecorder:   a.sent, Fetcher: &revisionFetcher{}, Renderer: a.objects,
			ControllerVersion: testControllerVersion, LibraryVersion: testLibraryVersion,
			DriftRenderInterval: a.renderInterval, DefaultPrune: a.defaultPrune,
		}
	}
	return &ModuleInstanceReconciler{
		Client: a.cached, APIReader: a.live, Scheme: k8sClient.Scheme(), RestConfig: cfg,
		ResourceManager: apply.NewResourceManager(k8sClient, "opm-controller"),
		EventRecorder:   a.sent, Renderer: a.objects,
		ControllerVersion: testControllerVersion, LibraryVersion: testLibraryVersion,
		DriftRenderInterval: a.renderInterval, ReconcileInterval: time.Hour, DefaultPrune: a.defaultPrune,
	}
}

func (a *pruneApp) tryReconcile(ctx context.Context) (reconcile.Result, error) {
	return a.reconciler().Reconcile(ctx, reconcile.Request{NamespacedName: a.nn})
}

func (a *pruneApp) reconcile(ctx context.Context) {
	GinkgoHelper()
	_, err := a.tryReconcile(ctx)
	Expect(err).NotTo(HaveOccurred())
}

// expectRetry runs a reconcile that has to ask for another one soon.
func (a *pruneApp) expectRetry(ctx context.Context) {
	GinkgoHelper()
	res, err := a.tryReconcile(ctx)
	if err == nil {
		Expect(res.RequeueAfter).To(And(BeNumerically(">", 0), BeNumerically("<", time.Hour)),
			"it asks for a retry, not only for the periodic reconcile")
	}
}

// settle adds the finalizer and installs the app.
func (a *pruneApp) settle(ctx context.Context) {
	GinkgoHelper()
	a.reconcile(ctx)
	a.reconcile(ctx)
	a.expectReady(ctx)
}

// drop reconciles a new version that no longer holds droppedObject.
func (a *pruneApp) drop(ctx context.Context) {
	GinkgoHelper()
	a.objects.configMaps = []string{keptObject}
	a.reconcile(ctx)
}

// object reads the record, nil when it is gone.
func (a *pruneApp) object(ctx context.Context) client.Object {
	GinkgoHelper()
	var obj client.Object = &releasesv1alpha1.ModuleInstance{}
	if a.kind == packageKind {
		obj = &releasesv1alpha1.ModulePackage{}
	}
	if err := k8sClient.Get(ctx, a.nn, obj); err != nil {
		Expect(client.IgnoreNotFound(err)).To(Succeed())
		return nil
	}
	return obj
}

func (a *pruneApp) fields(ctx context.Context) appFields {
	GinkgoHelper()
	obj := a.object(ctx)
	Expect(obj).NotTo(BeNil(), "the record exists")
	return fieldsOf(obj)
}

func (a *pruneApp) change(ctx context.Context, mutate func(appFields)) {
	GinkgoHelper()
	obj := a.object(ctx)
	mutate(fieldsOf(obj))
	Expect(k8sClient.Update(ctx, obj)).To(Succeed())
}

func (a *pruneApp) changeStatus(ctx context.Context, mutate func(appFields)) {
	GinkgoHelper()
	obj := a.object(ctx)
	mutate(fieldsOf(obj))
	Expect(k8sClient.Status().Update(ctx, obj)).To(Succeed())
}

// track adds an entry to the inventory, as an apply would have.
func (a *pruneApp) track(ctx context.Context, entries ...releasesv1alpha1.InventoryEntry) {
	GinkgoHelper()
	a.changeStatus(ctx, func(f appFields) { (*f.inventory).Entries = append((*f.inventory).Entries, entries...) })
}

func (a *pruneApp) requestDelete(ctx context.Context) {
	GinkgoHelper()
	Expect(k8sClient.Delete(ctx, a.object(ctx))).To(Succeed())
}

func (a *pruneApp) reconcileUntilGone(ctx context.Context) {
	GinkgoHelper()
	Eventually(func(g Gomega) {
		_, err := a.tryReconcile(ctx)
		g.Expect(err).NotTo(HaveOccurred())
		g.Expect(a.object(ctx)).To(BeNil(), "the record is gone")
	}).WithTimeout(10 * time.Second).WithPolling(100 * time.Millisecond).Should(Succeed())
}

func (a *pruneApp) expectReady(ctx context.Context) {
	GinkgoHelper()
	conditions := a.fields(ctx).conditions
	Expect(apimeta.IsStatusConditionTrue(conditions, status.ReadyCondition)).To(BeTrue(), "conditions: %v", conditions)
}

// expectHeld asserts that the record waits with its finalizer.
func (a *pruneApp) expectHeld(ctx context.Context) {
	GinkgoHelper()
	obj := a.object(ctx)
	Expect(obj).NotTo(BeNil(), "the record stays")
	Expect(obj.GetFinalizers()).To(ContainElement(opmreconcile.FinalizerName))
}

func (a *pruneApp) tracked(ctx context.Context) []string {
	GinkgoHelper()
	var names []string
	if inventory := *a.fields(ctx).inventory; inventory != nil {
		for _, entry := range inventory.Entries {
			names = append(names, entry.Name)
		}
	}
	return names
}

// expectReport asserts status.prune of an app whose annotation, if any, has a
// value that is allowed.
func (a *pruneApp) expectReport(ctx context.Context, value bool, from string) {
	GinkgoHelper()
	Expect(*a.fields(ctx).report).To(HaveValue(Equal(releasesv1alpha1.PruneStatus{Value: value, From: from})))
}

// expectStays asserts that the objects exist and that no delete reached them.
func (a *pruneApp) expectStays(ctx context.Context, names ...string) {
	GinkgoHelper()
	for _, name := range names {
		var cm corev1.ConfigMap
		Expect(k8sClient.Get(ctx, client.ObjectKey{Namespace: a.objects.into, Name: name}, &cm)).To(Succeed(), "ConfigMap %s", name)
		Expect(cm.DeletionTimestamp.IsZero()).To(BeTrue(), "no delete may reach ConfigMap %s", name)
	}
}

func (a *pruneApp) expectDeleted(ctx context.Context, names ...string) {
	GinkgoHelper()
	for _, name := range names {
		Eventually(func() bool {
			err := k8sClient.Get(ctx, client.ObjectKey{Namespace: a.objects.into, Name: name}, &corev1.ConfigMap{})
			return apierrors.IsNotFound(err)
		}).WithTimeout(10*time.Second).WithPolling(20*time.Millisecond).Should(BeTrue(), "ConfigMap %s is deleted", name)
	}
}

// isNamespace says whether a read is one of a Namespace, whatever Go type it
// asks for.
func isNamespace(obj client.Object) bool {
	_, typed := obj.(*corev1.Namespace)
	return typed || obj.GetObjectKind().GroupVersionKind().Kind == "Namespace"
}

// oldNamespaces is a copy in memory that is behind: it answers the read of a
// Namespace with these annotations, not with those the cluster holds.
type oldNamespaces struct {
	client.Client
	annotations map[string]string
}

func (c oldNamespaces) Get(
	ctx context.Context, key client.ObjectKey, obj client.Object, opts ...client.GetOption,
) error {
	if err := c.Client.Get(ctx, key, obj, opts...); err != nil {
		return err
	}
	if isNamespace(obj) {
		obj.SetAnnotations(c.annotations)
	}
	return nil
}

// oneNamespaceDown answers the read of the Namespace name with a server error.
type oneNamespaceDown struct {
	client.Client
	name string
}

func (c oneNamespaceDown) Get(
	ctx context.Context, key client.ObjectKey, obj client.Object, opts ...client.GetOption,
) error {
	if isNamespace(obj) && key.Name == c.name {
		return namespaceServerError()
	}
	return c.Client.Get(ctx, key, obj, opts...)
}

// deleteRefused answers the delete of the ConfigMap name with a server error.
type deleteRefused struct {
	client.Client
	name string
}

func (c deleteRefused) Delete(ctx context.Context, obj client.Object, opts ...client.DeleteOption) error {
	if obj.GetName() == c.name {
		return apierrors.NewServiceUnavailable("try again")
	}
	return c.Client.Delete(ctx, obj, opts...)
}

func namespaceServerError() error { return apierrors.NewServiceUnavailable("try again") }

func namespaceForbidden() error {
	return apierrors.NewForbidden(schema.GroupResource{Resource: "namespaces"}, "any", nil)
}

func namespaceNotFound() error {
	return apierrors.NewNotFound(schema.GroupResource{Resource: "namespaces"}, "any")
}

// pruneRow is one row of the table that decides about a deletion.
type pruneRow struct {
	spec      *bool
	mark      *string
	byDefault bool

	deletes bool
	from    string
}

func (r pruneRow) String() string {
	spec, mark := "not set", "none"
	if r.spec != nil {
		spec = fmt.Sprint(*r.spec)
	}
	if r.mark != nil {
		mark = fmt.Sprintf("%q", *r.mark)
	}
	return fmt.Sprintf("spec.prune %s, annotation %s, --default-prune %t", spec, mark, r.byDefault)
}

func (r pruneRow) create(ctx context.Context, kind string) *pruneApp {
	GinkgoHelper()
	var annotations map[string]string
	if r.mark != nil {
		annotations = pruneMark(*r.mark)
	}
	ns := createMarkedNamespace(ctx, annotations)
	a := newPruneApp(ctx, kind, ns, ns, withPrune(r.spec))
	a.defaultPrune = r.byDefault
	a.settle(ctx)
	return a
}

var pruneRows = []pruneRow{
	{spec: new(false), from: fromSpec},
	{spec: new(false), byDefault: true, from: fromSpec},
	{spec: new(false), mark: new("true"), byDefault: true, from: fromSpec},
	{spec: new(false), mark: new("false"), from: fromSpec},
	{spec: new(true), mark: new("false"), byDefault: true, from: fromNamespace},
	{spec: new(true), mark: new("ture"), byDefault: true, from: fromNamespace},
	{spec: new(true), mark: new(""), byDefault: true, from: fromNamespace},
	{spec: new(true), mark: new("true"), deletes: true, from: fromSpec},
	{spec: new(true), deletes: true, from: fromSpec},
	{mark: new("false"), byDefault: true, from: fromNamespace},
	{mark: new("ture"), byDefault: true, from: fromNamespace},
	{mark: new("true"), deletes: true, from: fromNamespace},
	{byDefault: true, deletes: true, from: fromDefault},
	{from: fromDefault},
}

// The rows that ask for what the controller did before the annotation pass
// without it being read: they guard that nothing changes for those who set
// nothing.
var _ = Describe("Whether objects are deleted", func() {
	for _, kind := range []string{instanceKind, packageKind} {
		Context("of a "+kind, func() { describePruneDecision(kind) })
		Context("of a "+kind+", with the cluster read anew", func() { describePruneReads(kind) })
		Context("of a "+kind+", during its deletion", func() { describePruneDuringDeletion(kind) })
	}
})

func describePruneDecision(kind string) {
	for _, row := range pruneRows {
		It("is decided for a deleted record by "+row.String(), func(ctx SpecContext) {
			a := row.create(ctx, kind)
			a.requestDelete(ctx)
			a.reconcileUntilGone(ctx)
			if row.deletes {
				a.expectDeleted(ctx, keptObject, droppedObject)
			} else {
				a.expectStays(ctx, keptObject, droppedObject)
			}
		})

		It("is decided for a new version, and reported, by "+row.String(), func(ctx SpecContext) {
			a := row.create(ctx, kind)
			a.drop(ctx)
			a.expectReady(ctx)
			a.expectStays(ctx, keptObject)
			if row.deletes {
				a.expectDeleted(ctx, droppedObject)
			} else {
				a.expectStays(ctx, droppedObject)
			}
			report := *a.fields(ctx).report
			Expect(report).NotTo(BeNil(), "status.prune is written")
			Expect(report.Value).To(Equal(row.deletes))
			Expect(report.From).To(Equal(row.from))
		})
	}

	It("never means a Namespace, a CustomResourceDefinition, or a claim without dataPolicy", func(ctx SpecContext) {
		ns := createMarkedNamespace(ctx, pruneMark("true"))
		a := newPruneApp(ctx, kind, ns, ns)
		a.objects.claims = []string{"disk"}
		a.settle(ctx)
		other := &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: ns + "-other", Labels: a.objects.labels()}}
		Expect(k8sClient.Create(ctx, other)).To(Succeed())
		crd := newStubCRD(ns, a.objects.labels())
		Expect(k8sClient.Create(ctx, crd)).To(Succeed())
		DeferCleanup(func(ctx SpecContext) {
			Expect(client.IgnoreNotFound(k8sClient.Delete(ctx, crd))).To(Succeed())
		})
		a.track(ctx,
			releasesv1alpha1.InventoryEntry{Kind: "Namespace", Name: other.Name, Version: "v1"},
			releasesv1alpha1.InventoryEntry{
				Group: "apiextensions.k8s.io", Kind: "CustomResourceDefinition", Name: crd.GetName(), Version: "v1",
			})

		a.requestDelete(ctx)
		a.reconcileUntilGone(ctx)

		a.expectDeleted(ctx, keptObject)
		var disk corev1.PersistentVolumeClaim
		Expect(k8sClient.Get(ctx, client.ObjectKey{Namespace: ns, Name: "disk"}, &disk)).To(Succeed())
		for _, obj := range []client.Object{other, crd, &disk} {
			Expect(k8sClient.Get(ctx, client.ObjectKeyFromObject(obj), obj)).To(Succeed())
			Expect(obj.GetDeletionTimestamp().IsZero()).To(BeTrue(), "no delete may reach %s", obj.GetName())
		}
	})

	DescribeTable("means a claim that leaves the render only with dataPolicy Delete and a yes",
		func(ctx SpecContext, annotations map[string]string, policy releasesv1alpha1.DataPolicy, deleted bool) {
			ns := createMarkedNamespace(ctx, annotations)
			a := newPruneApp(ctx, kind, ns, ns, func(f appFields) { *f.dataPolicy = policy })
			a.objects.claims = []string{"disk"}
			a.settle(ctx)

			a.objects.claims = nil
			a.reconcile(ctx)

			// envtest clears no pvc-protection finalizer, so a deleted claim
			// stays with a deletion timestamp.
			var disk corev1.PersistentVolumeClaim
			Expect(k8sClient.Get(ctx, client.ObjectKey{Namespace: ns, Name: "disk"}, &disk)).To(Succeed())
			Expect(disk.DeletionTimestamp.IsZero()).To(Equal(!deleted))
		},
		Entry("the namespace says yes", pruneMark("true"), releasesv1alpha1.DataPolicyDelete, true),
		Entry("the namespace says yes, without dataPolicy", pruneMark("true"), releasesv1alpha1.DataPolicy(""), false),
		Entry("nothing says yes", nil, releasesv1alpha1.DataPolicyDelete, false),
	)

	DescribeTable("keeps what an earlier version left, after a no became a yes",
		func(ctx SpecContext, sayYes func(ctx context.Context, a *pruneApp)) {
			ns := createMarkedNamespace(ctx, nil)
			a := newPruneApp(ctx, kind, ns, ns)
			a.objects.configMaps = []string{keptObject, droppedObject, "later"}
			a.settle(ctx)
			a.objects.configMaps = []string{keptObject, "later"}
			a.reconcile(ctx)
			a.expectStays(ctx, droppedObject)

			sayYes(ctx, a)
			a.reconcile(ctx)
			a.expectStays(ctx, keptObject, droppedObject, "later")

			a.objects.configMaps = []string{keptObject}
			a.reconcile(ctx)
			a.expectDeleted(ctx, "later")
			a.requestDelete(ctx)
			a.reconcileUntilGone(ctx)
			a.expectDeleted(ctx, keptObject)
			a.expectStays(ctx, droppedObject)
		},
		Entry("by the annotation", func(ctx context.Context, a *pruneApp) { markPrune(ctx, a.nn.Namespace, new("true")) }),
		Entry("by --default-prune", func(_ context.Context, a *pruneApp) { a.defaultPrune = true }),
		Entry("by spec.prune", func(ctx context.Context, a *pruneApp) { a.change(ctx, withPrune(new(true))) }),
	)

	It("needs no right on namespaces for the ServiceAccount of the app", func(ctx SpecContext) {
		ns := createMarkedNamespace(ctx, pruneMark("true"))
		createConfigMapDeployer(ctx, ns)
		a := newPruneApp(ctx, kind, ns, ns, func(f appFields) { *f.serviceAccount = deployerName })
		// The API server hears of the new rights a moment after the write.
		Eventually(func(g Gomega) {
			_, err := a.tryReconcile(ctx)
			g.Expect(err).NotTo(HaveOccurred())
			g.Expect(apimeta.IsStatusConditionTrue(a.fields(ctx).conditions, status.ReadyCondition)).To(BeTrue())
		}).WithTimeout(10 * time.Second).WithPolling(100 * time.Millisecond).Should(Succeed())

		a.drop(ctx)
		a.expectDeleted(ctx, droppedObject)
		a.requestDelete(ctx)
		a.reconcileUntilGone(ctx)
		a.expectDeleted(ctx, keptObject)
	})
}

// describePruneReads holds when and from where the annotation is read.
func describePruneReads(kind string) {
	DescribeTable("follows the cluster and not the copy in memory",
		func(ctx SpecContext, inMemory, inCluster map[string]string, deleted bool) {
			ns := createMarkedNamespace(ctx, inCluster)
			a := installPruneApp(ctx, kind, ns, withPrune(new(true)))
			a.cached = oldNamespaces{k8sClient, inMemory}

			a.drop(ctx)
			if deleted {
				a.expectDeleted(ctx, droppedObject)
			} else {
				a.expectStays(ctx, droppedObject)
			}

			a.requestDelete(ctx)
			a.reconcileUntilGone(ctx)
			if deleted {
				a.expectDeleted(ctx, keptObject)
			} else {
				a.expectStays(ctx, keptObject)
			}
		},
		Entry("which does not hold the no yet", nil, pruneMark("false"), false),
		Entry("which holds a yes that became a no", pruneMark("true"), pruneMark("false"), false),
		Entry("which still holds a no", pruneMark("false"), nil, true),
	)

	It("follows an annotation that came while the new version rendered", func(ctx SpecContext) {
		ns := createMarkedNamespace(ctx, nil)
		a := installPruneApp(ctx, kind, ns, withPrune(new(true)))
		a.objects.during = func() { markPrune(ctx, ns, new("false")) }
		a.drop(ctx)
		a.expectReady(ctx)
		a.expectStays(ctx, keptObject, droppedObject)
	})

	DescribeTable("is not decided for a deleted record while the namespace cannot be read",
		func(ctx SpecContext, err func() error, prune *bool) {
			ns := createMarkedNamespace(ctx, nil)
			a := installPruneApp(ctx, kind, ns, withPrune(prune))
			a.requestDelete(ctx)

			a.live = namespaceReads{k8sClient, err}
			a.expectRetry(ctx)
			a.expectRetry(ctx)

			a.expectStays(ctx, keptObject, droppedObject)
			a.expectHeld(ctx)
			Expect(a.tracked(ctx)).To(ConsistOf(keptObject, droppedObject))

			a.live = k8sClient
			a.reconcileUntilGone(ctx)
			if prune != nil {
				a.expectDeleted(ctx, keptObject, droppedObject)
			} else {
				a.expectStays(ctx, keptObject, droppedObject)
			}
		},
		Entry("on a server error, with spec.prune true", namespaceServerError, new(true)),
		Entry("on a server error, with spec.prune not set", namespaceServerError, nil),
		Entry("without the right to read, with spec.prune true", namespaceForbidden, new(true)),
		Entry("without the right to read, with spec.prune not set", namespaceForbidden, nil),
	)

	It("is not decided for a new version while the namespace cannot be read", func(ctx SpecContext) {
		ns := createMarkedNamespace(ctx, pruneMark("true"))
		a := installPruneApp(ctx, kind, ns)
		a.objects.configMaps = []string{keptObject, "added"}

		a.live = namespaceReads{k8sClient, namespaceServerError}
		a.expectRetry(ctx)

		a.expectStays(ctx, keptObject, droppedObject, "added")
		Expect(a.tracked(ctx)).To(ConsistOf(keptObject, droppedObject, "added"))

		a.live = k8sClient
		a.reconcile(ctx)
		a.expectReady(ctx)
		a.expectDeleted(ctx, droppedObject)
		a.expectStays(ctx, keptObject, "added")
	})

	It("needs no answer of the cluster when spec.prune is false", func(ctx SpecContext) {
		ns := createMarkedNamespace(ctx, nil)
		a := installPruneApp(ctx, kind, ns, withPrune(new(false)))
		a.live = namespaceReads{k8sClient, namespaceServerError}
		a.drop(ctx)
		a.expectReady(ctx)
		a.requestDelete(ctx)
		a.reconcileUntilGone(ctx)
		a.expectStays(ctx, keptObject, droppedObject)
	})

	It("needs no answer of the cluster when nothing left the render", func(ctx SpecContext) {
		ns := createMarkedNamespace(ctx, nil)
		a := installPruneApp(ctx, kind, ns, withPrune(new(true)))
		a.live = namespaceReads{k8sClient, namespaceServerError}
		a.objects.configMaps = append(a.objects.configMaps, "added")
		a.reconcile(ctx)
		a.expectReady(ctx)
		a.expectStays(ctx, keptObject, droppedObject, "added")
	})

	DescribeTable("takes a namespace that does not exist for one without the annotation",
		func(ctx SpecContext, prune *bool, byDefault, deleted bool) {
			ns := createMarkedNamespace(ctx, nil)
			a := installPruneApp(ctx, kind, ns, withPrune(prune))
			a.defaultPrune = byDefault
			a.cached = namespaceReads{k8sClient, namespaceNotFound}
			a.live = namespaceReads{k8sClient, namespaceNotFound}
			a.requestDelete(ctx)
			a.reconcileUntilGone(ctx)
			if deleted {
				a.expectDeleted(ctx, keptObject)
			} else {
				a.expectStays(ctx, keptObject)
			}
		},
		Entry("with spec.prune true", new(true), false, true),
		Entry("with --default-prune", nil, true, true),
		Entry("with nothing", nil, false, false),
	)

	It("does not follow what status.prune says", func(ctx SpecContext) {
		ns := createMarkedNamespace(ctx, nil)
		a := installPruneApp(ctx, kind, ns)
		a.changeStatus(ctx, func(f appFields) {
			*f.report = &releasesv1alpha1.PruneStatus{Value: true, From: fromSpec}
		})
		a.requestDelete(ctx)
		a.reconcileUntilGone(ctx)
		a.expectStays(ctx, keptObject, droppedObject)
	})
}

func describePruneDuringDeletion(kind string) {
	// hang keeps an object terminating, as one with a finalizer of its own.
	hang := func(ctx context.Context, a *pruneApp, name string) {
		GinkgoHelper()
		key := client.ObjectKey{Namespace: a.objects.into, Name: name}
		setFinalizers := func(ctx context.Context, finalizers ...string) error {
			var cm corev1.ConfigMap
			if err := k8sClient.Get(ctx, key, &cm); err != nil {
				return client.IgnoreNotFound(err)
			}
			base := cm.DeepCopy()
			cm.Finalizers = finalizers
			return k8sClient.Patch(ctx, &cm, client.MergeFrom(base))
		}
		Expect(setFinalizers(ctx, "example.com/hang")).To(Succeed())
		DeferCleanup(func(ctx SpecContext) { Expect(setFinalizers(ctx)).To(Succeed()) })
	}
	expectTerminating := func(ctx context.Context, a *pruneApp, name string) {
		GinkgoHelper()
		var cm corev1.ConfigMap
		Expect(k8sClient.Get(ctx, client.ObjectKey{Namespace: a.objects.into, Name: name}, &cm)).To(Succeed())
		Expect(cm.DeletionTimestamp.IsZero()).To(BeFalse(), "ConfigMap %s is terminating", name)
	}

	It("deletes nothing more after the annotation turned to no, and lets the record go", func(ctx SpecContext) {
		ns := createMarkedNamespace(ctx, nil)
		a := installPruneApp(ctx, kind, ns, withPrune(new(true)))
		hang(ctx, a, droppedObject)
		a.requestDelete(ctx)
		a.cached = deleteRefused{k8sClient, keptObject}
		a.expectRetry(ctx)
		expectTerminating(ctx, a, droppedObject)
		a.expectStays(ctx, keptObject)
		a.expectHeld(ctx)

		markPrune(ctx, ns, new("false"))
		a.cached = k8sClient
		a.reconcile(ctx)

		Expect(a.object(ctx)).To(BeNil(), "the next reconcile lets the record go")
		a.expectStays(ctx, keptObject)
	})

	It("ends a wait for an object that hangs when the annotation turns to no", func(ctx SpecContext) {
		ns := createMarkedNamespace(ctx, pruneMark("true"))
		a := installPruneApp(ctx, kind, ns, withPrune(new(true)))
		hang(ctx, a, droppedObject)
		a.requestDelete(ctx)
		a.reconcile(ctx)
		a.reconcile(ctx)
		expectTerminating(ctx, a, droppedObject)
		a.expectHeld(ctx)

		markPrune(ctx, ns, new("false"))
		a.reconcile(ctx)

		Expect(a.object(ctx)).To(BeNil())
		expectTerminating(ctx, a, droppedObject)
	})

	It("lets a record go that waits for a ServiceAccount that is gone, when the annotation says no", func(ctx SpecContext) {
		ns := createMarkedNamespace(ctx, nil)
		a := installPruneApp(ctx, kind, ns, withPrune(new(true)))
		a.change(ctx, func(f appFields) { *f.serviceAccount = "gone" })
		a.requestDelete(ctx)
		a.reconcile(ctx)
		a.expectHeld(ctx)

		markPrune(ctx, ns, new("false"))
		a.reconcile(ctx)

		Expect(a.object(ctx)).To(BeNil())
		a.expectStays(ctx, keptObject, droppedObject)
	})
}

var _ = Describe("The prune annotation of the namespace into which a package installs", func() {
	DescribeTable("does not count, but the one of the namespace the package is in does",
		func(ctx SpecContext, home, target map[string]string, deleted bool) {
			from, into := createMarkedNamespace(ctx, home), createMarkedNamespace(ctx, target)
			a := newPruneApp(ctx, packageKind, from, into, withPrune(new(true)))
			a.settle(ctx)
			a.requestDelete(ctx)
			a.reconcileUntilGone(ctx)
			if deleted {
				a.expectDeleted(ctx, keptObject, droppedObject)
			} else {
				a.expectStays(ctx, keptObject, droppedObject)
			}
		},
		Entry("a no of the target", nil, pruneMark("false"), true),
		Entry("a no of its own namespace", pruneMark("false"), nil, false),
	)
})

// Two apps in two namespaces list one object, and both are being deleted. The
// app in lab applied it and is cleaned up first.
var _ = Describe("An object that an app of another namespace lists too", func() {
	for _, kind := range []string{instanceKind, packageKind} {
		// share returns the app in lab and the other one, of the kind.
		share := func(ctx context.Context, marks map[string]string, prune *bool, byDefault bool) (lab, other *pruneApp) {
			GinkgoHelper()
			lab = installPruneApp(ctx, instanceKind, createMarkedNamespace(ctx, nil), withPrune(new(true)))
			lab.defaultPrune = byDefault
			other = installPruneApp(ctx, kind, createMarkedNamespace(ctx, marks), withPrune(prune))
			other.defaultPrune = byDefault
			other.track(ctx, releasesv1alpha1.InventoryEntry{
				Kind: "ConfigMap", Namespace: lab.nn.Namespace, Name: keptObject, Version: "v1",
			})
			lab.requestDelete(ctx)
			return lab, other
		}

		DescribeTable("follows the namespace of the "+kind+" that also goes",
			func(ctx SpecContext, marks map[string]string, prune *bool, byDefault, deleted bool) {
				lab, other := share(ctx, marks, prune, byDefault)
				other.requestDelete(ctx)

				lab.reconcileUntilGone(ctx)

				lab.expectDeleted(ctx, droppedObject)
				if deleted {
					lab.expectDeleted(ctx, keptObject)
				} else {
					lab.expectStays(ctx, keptObject)
				}
				other.expectHeld(ctx)
			},
			Entry("which is protected", pruneMark("false"), new(true), false, false),
			Entry("which has a wrong value", pruneMark("ture"), new(true), false, false),
			Entry("which says yes", pruneMark("true"), nil, false, true),
			Entry("which leaves it to --default-prune", nil, nil, true, true),
			Entry("which says nothing, while the other says yes itself", nil, new(true), false, true),
			Entry("which says nothing, like the other", nil, nil, false, false),
		)

		It("stays while the "+kind+" is not being deleted, whatever its namespace says", func(ctx SpecContext) {
			lab, _ := share(ctx, pruneMark("true"), new(true), true)
			lab.reconcileUntilGone(ctx)
			lab.expectStays(ctx, keptObject)
			lab.expectDeleted(ctx, droppedObject)
		})

		It("holds both while the namespace of the "+kind+" cannot be read", func(ctx SpecContext) {
			lab, other := share(ctx, nil, new(true), false)
			other.requestDelete(ctx)
			lab.live = oneNamespaceDown{k8sClient, other.nn.Namespace}
			lab.cached = oneNamespaceDown{k8sClient, other.nn.Namespace}

			lab.expectRetry(ctx)

			lab.expectStays(ctx, keptObject, droppedObject)
			lab.expectHeld(ctx)
			Expect(lab.tracked(ctx)).To(ConsistOf(keptObject, droppedObject))

			lab.live, lab.cached = k8sClient, k8sClient
			lab.reconcileUntilGone(ctx)
			lab.expectDeleted(ctx, keptObject, droppedObject)
		})

		It("is judged without the namespace of a "+kind+" that lists none of the objects", func(ctx SpecContext) {
			lab := installPruneApp(ctx, instanceKind, createMarkedNamespace(ctx, nil), withPrune(new(true)))
			other := installPruneApp(ctx, kind, createMarkedNamespace(ctx, nil), withPrune(new(true)))
			other.requestDelete(ctx)
			lab.requestDelete(ctx)
			lab.live = oneNamespaceDown{k8sClient, other.nn.Namespace}
			lab.cached = oneNamespaceDown{k8sClient, other.nn.Namespace}
			lab.reconcileUntilGone(ctx)
			lab.expectDeleted(ctx, keptObject, droppedObject)
		})
	}
})

const deployerName = "deployer"

// createConfigMapDeployer creates a ServiceAccount that may do everything with
// the ConfigMaps of its namespace, and nothing else.
func createConfigMapDeployer(ctx context.Context, namespace string) {
	GinkgoHelper()
	meta := metav1.ObjectMeta{Name: deployerName, Namespace: namespace}
	for _, obj := range []client.Object{
		&corev1.ServiceAccount{ObjectMeta: meta},
		&rbacv1.Role{ObjectMeta: meta, Rules: []rbacv1.PolicyRule{{
			APIGroups: []string{""}, Resources: []string{"configmaps"},
			Verbs: []string{"get", "list", "watch", "create", "update", "patch", "delete"},
		}}},
		&rbacv1.RoleBinding{
			ObjectMeta: meta,
			RoleRef:    rbacv1.RoleRef{APIGroup: rbacv1.GroupName, Kind: "Role", Name: deployerName},
			Subjects:   []rbacv1.Subject{{Kind: rbacv1.ServiceAccountKind, Name: deployerName, Namespace: namespace}},
		},
	} {
		Expect(k8sClient.Create(ctx, obj)).To(Succeed())
	}
}

// newStubCRD is a CustomResourceDefinition of its own for a spec.
func newStubCRD(unique string, objectLabels map[string]string) *unstructured.Unstructured {
	const group = "example.com"
	plural := unique + "s"
	crd := &unstructured.Unstructured{Object: map[string]any{
		"spec": map[string]any{
			"group": group, "scope": "Namespaced",
			"names": map[string]any{"plural": plural, "singular": unique, "kind": "Stub", "listKind": "StubList"},
			"versions": []any{map[string]any{
				"name": "v1", "served": true, "storage": true,
				"schema": map[string]any{"openAPIV3Schema": map[string]any{"type": "object"}},
			}},
		},
	}}
	crd.SetAPIVersion("apiextensions.k8s.io/v1")
	crd.SetKind("CustomResourceDefinition")
	crd.SetName(plural + "." + group)
	crd.SetLabels(objectLabels)
	return crd
}
