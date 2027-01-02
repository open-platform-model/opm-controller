package reconcile

import (
	"context"
	"time"

	"github.com/fluxcd/pkg/runtime/patch"
	fluxssa "github.com/fluxcd/pkg/ssa"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/tools/events"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	logf "sigs.k8s.io/controller-runtime/pkg/log"

	releasesv1alpha1 "github.com/open-platform-model/opm-controller/api/v1alpha1"
	"github.com/open-platform-model/opm-controller/internal/apply"
	"github.com/open-platform-model/opm-controller/internal/status"
)

// undoApp is a ModuleInstance or a ModulePackage as an undo of its edits sees
// it during one reconcile.
type undoApp interface {
	env() undoEnv
	// object is the instance or the package.
	object() waitingObject
	rollout() *releasesv1alpha1.RolloutSpec
	// active reports whether the controller may change the objects of the app
	// now. An error means that this is not known (SuspensionOf).
	active(ctx context.Context) (bool, error)
	// requested reports whether somebody asked for a reconcile that was not
	// acted on before this one.
	requested() bool
	// applied is what the status says about the last apply, as it is now.
	applied() lastApplied
	// looksEvery is how often every object is compared, zero when only
	// another reason brings that.
	looksEvery() time.Duration
	// serviceAccount is the ServiceAccount that applies, empty for the
	// controller itself.
	serviceAccount() string
	applyClient(ctx context.Context) (*fluxssa.ResourceManager, client.Client, error)
	// renderKey computes the render input key of a render now.
	renderKey(ctx context.Context) func() status.RenderInputKey
	// renderSkippable reports whether this reconcile needs no render.
	renderSkippable(ctx context.Context) bool
	// judgeSkipped ends a reconcile without a render: it judges health
	// through what applyClient returned, and writes the conditions Healthy
	// and Drifted and nothing else. It returns false, with nothing written,
	// when only a render can go on.
	judgeSkipped(ctx context.Context, patcher *patch.SerialPatcher, applyClient client.Client, buildErr error) (ctrl.Result, bool)
}

// undoEnv is what the reconcilers of both kinds have.
type undoEnv struct {
	undo          *Undo
	client        client.Client
	apiReader     client.Reader
	config        *rest.Config
	recorder      events.EventRecorder
	awaitPlatform func() bool
}

// lastApplied is the record of the last apply in a status.
type lastApplied struct {
	identity           string
	inventory          []releasesv1alpha1.InventoryEntry
	tasks              []releasesv1alpha1.TaskRecord
	observedGeneration int64
	// unfinished says that the cluster may not hold the last render.
	unfinished bool
}

// readerOf reads as the identity that applies app.
func readerOf(app undoApp, applyClient client.Client) client.Reader {
	return appliedReader(app.serviceAccount(), applyClient, app.env().apiReader, app.env().client)
}

// patchSkipped writes the two conditions of a reconcile without a render.
func patchSkipped(ctx context.Context, patcher *patch.SerialPatcher, obj client.Object) {
	if err := patcher.Patch(ctx, obj,
		patch.WithOwnedConditions{Conditions: []string{status.HealthyCondition, status.DriftedCondition}},
	); err != nil {
		logf.FromContext(ctx).Error(err, "Failed to patch the conditions of a skipped render")
	}
}

type undoInstance struct {
	params *ModuleInstanceParams
	mi     *releasesv1alpha1.ModuleInstance
}

func (i undoInstance) env() undoEnv {
	p := i.params
	return undoEnv{undo: p.Undo, client: p.Client, apiReader: p.APIReader, config: p.RestConfig,
		recorder: p.EventRecorder, awaitPlatform: p.AwaitPlatform}
}

func (i undoInstance) object() waitingObject { return i.mi }

func (i undoInstance) rollout() *releasesv1alpha1.RolloutSpec { return i.mi.Spec.Rollout }

func (i undoInstance) active(ctx context.Context) (bool, error) {
	if _, own := isOwnInstance(i.mi); own || i.mi.Spec.Owner == releasesv1alpha1.OwnerCLI || !i.mi.DeletionTimestamp.IsZero() {
		return false, nil
	}
	suspension, err := i.params.suspensionOf(ctx, i.mi)
	return err == nil && !suspension.Suspended, err
}

func (i undoInstance) requested() bool {
	return i.mi.Annotations[releasesv1alpha1.AnnotationReconcileRequestedAt] != i.mi.Status.LastHandledReconcileAt
}

func (i undoInstance) applied() lastApplied {
	s := &i.mi.Status
	return lastApplied{identity: s.InstanceUUID, inventory: inventoryEntries(s.Inventory), tasks: s.Tasks,
		observedGeneration: s.ObservedGeneration, unfinished: lastApplyOfInstance(s).unfinished()}
}

func (i undoInstance) looksEvery() time.Duration {
	if interval := intervalOf(i.params, i.mi); interval > 0 {
		return interval
	}
	return max(i.params.DriftRenderInterval, 0)
}

func (i undoInstance) serviceAccount() string {
	return EffectiveServiceAccount(i.mi.Spec.ServiceAccountName, i.params.DefaultServiceAccount)
}

func (i undoInstance) applyClient(ctx context.Context) (*fluxssa.ResourceManager, client.Client, error) {
	return buildApplyClient(ctx, i.params, i.mi)
}

func (i undoInstance) renderKey(ctx context.Context) func() status.RenderInputKey {
	return instanceKey(ctx, i.params, i.mi)
}

func (i undoInstance) renderSkippable(ctx context.Context) bool {
	return !i.requested() && instanceRenderSkippable(ctx, i.params, i.mi)
}

// judgeSkipped emits no event and moves no record. It returns false when the
// judgement read an inventory Job as absent: the inventory does not say
// whether the Job sets a TTL, so the caller renders, and the render removes an
// expired Job from the inventory or restores a deleted one. After either, the
// next skip finds no absent Job, so this costs one render per Job. While the
// last drift detection failed a render cannot classify the Job (the missing
// set is unknown), so the skip stands and the Job is reported Missing; without
// that bound a failing dry-run would render on every health requeue.
func (i undoInstance) judgeSkipped(
	ctx context.Context, patcher *patch.SerialPatcher, applyClient client.Client, buildErr error,
) (ctrl.Result, bool) {
	// A ServiceAccount that is gone ends the skip: the render's reconcile
	// reports it.
	if apply.IsServiceAccountGone(buildErr, i.serviceAccount()) {
		return ctrl.Result{}, false
	}
	v := judgeHealthAs(ctx, i.params, i.mi, applyClient, buildErr, inventoryEntries(i.mi.Status.Inventory))
	// Only a render can say whether the object is still Ready when its own
	// objects may not be read any more.
	if v.forbidden {
		return ctrl.Result{}, false
	}
	if v.absentJob && driftFailureCount(i.mi.Status.FailureCounters) == 0 {
		logf.FromContext(ctx).Info("An inventory Job is absent, rendering to classify it")
		return ctrl.Result{}, false
	}
	applyHealth(i.mi, v)
	i.params.Undo.sawCompleted(client.ObjectKeyFromObject(i.mi), v.completed)
	rememberVersion(ctx, i.params, i.mi)
	patchSkipped(ctx, patcher, i.mi)
	return ctrl.Result{RequeueAfter: instanceRequeue(
		healthRequeue(v, i.params.Undo.followedSince(client.ObjectKeyFromObject(i.mi), i.mi.Status.LastAppliedAt), time.Now()), intervalOf(i.params, i.mi))}, true
}

type undoPackage struct {
	params *ModulePackageParams
	pkg    *releasesv1alpha1.ModulePackage
	// interval is spec.interval or its default.
	interval time.Duration
	// pending says that the package began the reconcile with a request.
	pending bool

	// sourceDigest is the digest that the source serves, and sourceRecorded
	// says that the status names the same artifact. Both are known once the
	// source is resolved.
	sourceDigest   string
	sourceRecorded bool

	// waited says that a version of the package waited when the reconcile
	// began. Only a render tells whether it still does.
	waited bool
}

func newUndoPackage(params *ModulePackageParams, pkg *releasesv1alpha1.ModulePackage) *undoPackage {
	interval := pkg.Spec.Interval.Duration
	if interval == 0 {
		interval = DefaultModulePackageInterval
	}
	return &undoPackage{params: params, pkg: pkg, interval: interval,
		waited:  waitsForHealthy(pkg.Status.Conditions),
		pending: pkg.Annotations[releasesv1alpha1.AnnotationReconcileRequestedAt] != pkg.Status.LastHandledReconcileAt}
}

func (p *undoPackage) env() undoEnv {
	e := p.params
	return undoEnv{undo: e.Undo, client: e.Client, apiReader: e.APIReader, config: e.RestConfig,
		recorder: e.EventRecorder, awaitPlatform: e.AwaitPlatform}
}

func (p *undoPackage) object() waitingObject { return p.pkg }

func (p *undoPackage) rollout() *releasesv1alpha1.RolloutSpec { return p.pkg.Spec.Rollout }

func (p *undoPackage) active(ctx context.Context) (bool, error) {
	if !p.pkg.DeletionTimestamp.IsZero() {
		return false, nil
	}
	suspension, err := p.params.suspensionOf(ctx, p.pkg)
	return err == nil && !suspension.Suspended, err
}

func (p *undoPackage) requested() bool { return p.pending }

func (p *undoPackage) applied() lastApplied {
	s := &p.pkg.Status
	return lastApplied{identity: s.InstanceUUID, inventory: inventoryEntries(s.Inventory), tasks: s.Tasks,
		observedGeneration: s.ObservedGeneration, unfinished: lastApplyOfPackage(s).unfinished() || !p.sourceRecorded || p.waited}
}

func (p *undoPackage) looksEvery() time.Duration { return p.interval }

func (p *undoPackage) serviceAccount() string {
	return EffectiveServiceAccount(p.pkg.Spec.ServiceAccountName, p.params.DefaultServiceAccount)
}

func (p *undoPackage) applyClient(ctx context.Context) (*fluxssa.ResourceManager, client.Client, error) {
	return buildModulePackageApplyClient(ctx, p.params, p.pkg)
}

func (p *undoPackage) renderKey(ctx context.Context) func() status.RenderInputKey {
	return packageKey(ctx, p.params, p.sourceDigest)
}

// renderSkippable holds only for a source that the status names already: a
// revision that moved without its digest renders once, so that the status
// names it.
func (p *undoPackage) renderSkippable(ctx context.Context) bool {
	return p.sourceRecorded && !p.pending && !p.waited && packageRenderSkippable(ctx, p.params, p.pkg, p.sourceDigest)
}

// judgeSkipped returns false for a refused read and for an object of the
// inventory that is gone: only a render can say whether the package is still
// Ready, and only a render can create the object again. With Report or Undo
// undoEdits has decided about what is gone, except a Job, which only a render
// can classify.
func (p *undoPackage) judgeSkipped(
	ctx context.Context, patcher *patch.SerialPatcher, applyClient client.Client, buildErr error,
) (ctrl.Result, bool) {
	if apply.IsServiceAccountGone(buildErr, p.serviceAccount()) {
		return ctrl.Result{}, false
	}
	entries := inventoryEntries(p.pkg.Status.Inventory)
	v := unreadableVerdict(entries, buildErr)
	if buildErr == nil {
		v = judgeHealth(ctx, readerOf(p, applyClient), entries)
	}
	compared, _, err := undoes(ctx, p)
	if err != nil || v.forbidden || v.absentJob || (v.absent && !compared) {
		return ctrl.Result{}, false
	}
	applyHealth(p.pkg, v)
	p.params.Undo.sawCompleted(client.ObjectKeyFromObject(p.pkg), v.completed)
	patchSkipped(ctx, patcher, p.pkg)
	return ctrl.Result{RequeueAfter: packageRequeue(
		healthRequeue(v, p.params.Undo.followedSince(client.ObjectKeyFromObject(p.pkg), p.pkg.Status.LastAppliedAt), time.Now()), p.interval)}, true
}

// without calls do while the conditions of the package are those of start, as
// the last attempt left them, and puts back the present ones unless do ended
// the reconcile.
func (p *undoPackage) without(start []metav1.Condition, do func() (ctrl.Result, bool)) (ctrl.Result, bool) {
	marked := p.pkg.Status.Conditions
	p.pkg.Status.Conditions = start
	res, done := do()
	if !done {
		p.pkg.Status.Conditions = marked
	}
	return res, done
}
