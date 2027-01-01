package reconcile

import (
	"context"
	"errors"
	"slices"
	"sync"
	"time"

	fluxssa "github.com/fluxcd/pkg/ssa"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	apimeta "k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/tools/events"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	logf "sigs.k8s.io/controller-runtime/pkg/log"

	"github.com/fluxcd/pkg/runtime/patch"

	releasesv1alpha1 "github.com/open-platform-model/opm-controller/api/v1alpha1"
	"github.com/open-platform-model/opm-controller/internal/apply"
	"github.com/open-platform-model/opm-controller/internal/livewatch"
	"github.com/open-platform-model/opm-controller/internal/status"
)

const (
	// undoRetryAfter is when an edit that could not be put back is tried again.
	undoRetryAfter = 10 * time.Second

	// undoRenderRetry is when a render that only an undo needs is tried again
	// after it failed.
	undoRenderRetry = time.Minute

	// statusSettles is how long the cache may lag behind the status that a
	// reconcile wrote, and statusRetry when it is read again.
	statusSettles = 2 * time.Second
	statusRetry   = 200 * time.Millisecond
)

// Undo is what putting edits back (spec.rollout.driftCorrection: Undo) needs
// between two reconciles: the watches, and the last render of each instance.
// The renders stay in this process, because they can hold secret values. A nil
// Undo puts nothing back.
type Undo struct {
	watcher *livewatch.Watcher
	limits  UndoLimits

	mu      sync.Mutex
	renders map[types.NamespacedName]*keptRender
}

// UndoLimits says when undoing the same again ends. Zero values mean the defaults.
type UndoLimits struct {
	// MaxTries is how often one object is put back, 20 by default.
	MaxTries int
	// MaxPause is the longest pause between two tries, one hour by default.
	MaxPause time.Duration
	// HeldFor is how long a value has to hold until its tries are forgotten,
	// one hour by default.
	HeldFor time.Duration
}

// NewUndo returns an Undo that learns of edits from watcher.
func NewUndo(watcher *livewatch.Watcher, limits UndoLimits) *Undo {
	return &Undo{watcher: watcher, limits: limits, renders: map[types.NamespacedName]*keptRender{}}
}

// keptRender is the last render that the cluster confirmed.
type keptRender struct {
	// key is the digest of the render input key.
	key        string
	generation int64
	resources  []*unstructured.Unstructured
	tasks      []releasesv1alpha1.TaskRecord

	// keptAt is when the render was kept, and comparedAt when every object of
	// it was last compared. Zero asks for it again.
	keptAt, comparedAt time.Time
}

// Forget closes the watches of an instance and drops its render.
func (u *Undo) Forget(name types.NamespacedName) {
	if u == nil {
		return
	}
	u.watcher.Forget(name)
	u.mu.Lock()
	defer u.mu.Unlock()
	delete(u.renders, name)
}

func (u *Undo) kept(name types.NamespacedName) *keptRender {
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.renders[name]
}

// keep remembers render and lets edits wake the instance. The objects of
// failed are tried again with the next reconcile.
func (u *Undo) keep(name types.NamespacedName, render *keptRender, failed []notUndone) {
	u.mu.Lock()
	u.renders[name] = render
	u.mu.Unlock()
	u.watcher.Arm(name)
	u.remind(name, failed)
}

func (u *Undo) remind(name types.NamespacedName, failed []notUndone) {
	for _, f := range failed {
		u.watcher.Remind(name, livewatch.ObjectOf(f.object))
	}
}

// drop forgets the render of an instance, so that the next reconcile renders.
func (u *Undo) drop(name types.NamespacedName) {
	u.mu.Lock()
	defer u.mu.Unlock()
	delete(u.renders, name)
}

// undoes reports whether edits of the objects of mi are put back now.
func undoes(params *ModuleInstanceParams, mi *releasesv1alpha1.ModuleInstance) bool {
	if params.Undo == nil || mi.Spec.Rollout == nil ||
		mi.Spec.Rollout.DriftCorrection != releasesv1alpha1.DriftCorrectionUndo {
		return false
	}
	_, own := isOwnInstance(mi)
	return !own && mi.Spec.Owner != releasesv1alpha1.OwnerCLI && !mi.Spec.Suspend && mi.DeletionTimestamp.IsZero()
}

// undoRun is the undo of one reconcile of an instance. Of an instance whose
// edits are not put back it does nothing beside what a reconcile does anyway.
type undoRun struct {
	on     bool
	params *ModuleInstanceParams
	mi     *releasesv1alpha1.ModuleInstance

	// onlyForUndo says that the render of this reconcile is needed for nothing
	// but an undo.
	onlyForUndo bool
	// unread says that the objects could not be compared at all.
	unread bool
	found  comparison
	// healthy says that the instance was Healthy when the reconcile began.
	healthy bool
	// finished are the missing Jobs that had completed.
	finished []*unstructured.Unstructured
	// left are the objects that still have to be compared or put back.
	left []notUndone
}

// startUndo begins the reconcile of mi. It closes the watches of an instance
// whose edits are not put back (any more).
func startUndo(params *ModuleInstanceParams, mi *releasesv1alpha1.ModuleInstance) *undoRun {
	u := &undoRun{on: undoes(params, mi), params: params, mi: mi,
		healthy: apimeta.IsStatusConditionTrue(mi.Status.Conditions, status.HealthyCondition)}
	if !u.on {
		params.Undo.Forget(client.ObjectKeyFromObject(mi))
	}
	return u
}

// withoutRender ends a reconcile that needs no render: with Undo it puts back
// what was edited (undoEdits), and else it only judges health
// (skipInstanceRender). It reports whether the reconcile is done.
func (u *undoRun) withoutRender(ctx context.Context, patcher *patch.SerialPatcher) (ctrl.Result, bool) {
	params, mi := u.params, u.mi
	if !u.on {
		return skipInstanceRender(ctx, params, patcher, mi)
	}
	name, now := client.ObjectKeyFromObject(mi), time.Now()
	kept := params.Undo.kept(name)
	if kept.holds(ctx, params, mi, now) {
		res, done := undoEdits(ctx, params, patcher, mi, kept, now)
		if !done {
			// The render compares every object. Until it did, they are due.
			kept.comparedAt = time.Time{}
		}
		return res, done
	}
	if kept != nil && kept.generation == mi.Generation && now.Sub(kept.keptAt) < statusSettles && !requestPending(mi) {
		// An edit woke the instance before the cache has the status that the
		// reconcile before this one wrote.
		return ctrl.Result{RequeueAfter: statusRetry}, true
	}
	// Nothing to compare with: an edit waits for the render.
	params.Undo.watcher.Quiet(name)
	u.onlyForUndo = instanceRenderSkippable(ctx, params, mi)
	return ctrl.Result{}, false
}

func requestPending(mi *releasesv1alpha1.ModuleInstance) bool {
	return mi.Annotations[releasesv1alpha1.AnnotationReconcileRequestedAt] != mi.Status.LastHandledReconcileAt
}

// holds reports whether k is what a render of mi would return now. It is the
// test that lets a reconcile skip its render, whatever the age of k: an undo
// never writes the objects of another version.
func (k *keptRender) holds(
	ctx context.Context, params *ModuleInstanceParams, mi *releasesv1alpha1.ModuleInstance, now time.Time,
) bool {
	if k == nil || requestPending(mi) || lastApplyOfInstance(&mi.Status).unfinished() {
		return false
	}
	recorded := &releasesv1alpha1.RenderInputs{Digest: k.key, RenderedAt: metav1.NewTime(now)}
	return renderSkip{interval: time.Hour, now: now}.maySkip(mi.Status.Conditions, mi.Generation,
		mi.Status.ObservedGeneration, recorded, instanceKey(ctx, params, mi))
}

// undoEdits compares the edited objects of mi with its kept render, or every
// object when that is due, and puts back what differs. Like a skipped render
// it is no attempt: it writes the conditions Healthy and Drifted and nothing
// else of the status.
//
// It returns false when only a render can go on: an object is missing, or the
// apply verdict changes what the instance holds.
func undoEdits(
	ctx context.Context,
	params *ModuleInstanceParams,
	patcher *patch.SerialPatcher,
	mi *releasesv1alpha1.ModuleInstance,
	kept *keptRender,
	now time.Time,
) (ctrl.Result, bool) {
	name := client.ObjectKeyFromObject(mi)
	edited := params.Undo.watcher.Edited(name)
	due := kept.due(params, now, len(edited) > 0)
	if due && !instanceRenderSkippable(ctx, params, mi) {
		return ctrl.Result{}, false
	}
	render := deepCopies(kept.resources)
	var objects []*unstructured.Unstructured
	for _, obj := range render {
		if _, ok := edited[livewatch.ObjectOf(obj)]; ok || due {
			objects = append(objects, obj)
		}
	}
	rm, applyClient, err := buildApplyClient(ctx, params, mi)
	if err != nil {
		return ctrl.Result{}, false
	}
	var failed []notUndone
	if len(objects) > 0 {
		reader := appliedReader(EffectiveServiceAccount(mi.Spec.ServiceAccountName, params.DefaultServiceAccount),
			applyClient, params.APIReader, params.Client)
		guard := guardApply(ctx, nil, reader, objects, inventoryEntries(mi.Status.Inventory), mi.Status.InstanceUUID,
			adoptedBefore(mi.Status.Conditions), false, recordedIdentities(mi.Status.InstanceUUID))
		if guard.err != nil || guard.changesInventory() || len(guard.otherRuntime) > 0 ||
			len(refusedToWrite(guard.refused, true)) > 0 {
			return ctrl.Result{}, false
		}
		found := compareEach(ctx, rm, guard.allowed)
		if restorable := apply.Restorable(found.missing); len(restorable) > len(forgottenJobs(mi, restorable)) {
			return ctrl.Result{}, false
		}
		failed = found.undo(ctx, params.EventRecorder, mi, rm, undoContext(params, mi, reader, applyClient, render, kept.tasks))
		reportNotUndone(mi, failed)
		params.Undo.remind(name, failed)
	}
	res, done := judgeSkippedAs(ctx, params, patcher, mi, applyClient, nil)
	if done && due {
		kept.comparedAt = now
	}
	res.RequeueAfter = undoRequeue(res.RequeueAfter, failed)
	return res, done
}

// due reports whether every object is to be compared, not only an edited one:
// on the reconcile interval of the instances, as far as there is one.
func (k *keptRender) due(params *ModuleInstanceParams, now time.Time, edited bool) bool {
	interval := params.ReconcileInterval
	if interval <= 0 {
		interval = params.DriftRenderInterval
	}
	if k.comparedAt.IsZero() {
		return true
	}
	if interval <= 0 {
		return !edited
	}
	return now.Sub(k.comparedAt) >= interval
}

func deepCopies(objects []*unstructured.Unstructured) []*unstructured.Unstructured {
	out := make([]*unstructured.Unstructured, len(objects))
	for i, obj := range objects {
		out[i] = obj.DeepCopy()
	}
	return out
}

// undoRequeue is after, or sooner when an undo has to be tried again.
func undoRequeue(after time.Duration, failed []notUndone) time.Duration {
	if len(failed) > 0 && (after <= 0 || after > undoRetryAfter) {
		return undoRetryAfter
	}
	return after
}

// undoContext is what an undo is judged with before it writes: the digests are
// unchanged, and nothing is taken in.
func undoContext(
	params *ModuleInstanceParams, mi *releasesv1alpha1.ModuleInstance, reader client.Reader, applyClient client.Client,
	render []*unstructured.Unstructured, tasks []releasesv1alpha1.TaskRecord,
) *applyContext {
	return &applyContext{
		reader: reader, client: applyClient, recorder: params.EventRecorder, obj: mi,
		render:     render,
		identities: recordedIdentities(mi.Status.InstanceUUID),
		inventory:  inventoryEntries(mi.Status.Inventory),
		rendered:   tasks, recorded: mi.Status.Tasks,
		sameRender: true,
	}
}

// notUndone is an object that was not compared or not put back.
type notUndone struct {
	object *unstructured.Unstructured
	// name is the object as the Drifted message names it.
	name string
	err  error
	// compared says that the object differs, and that only the write failed.
	compared bool
}

// comparison is what compareEach found.
type comparison struct {
	drifted               []driftedObject
	failed                []notUndone
	missing, unchangeable []*unstructured.Unstructured
}

type driftedObject struct {
	object *unstructured.Unstructured
	apply.DriftedResource
}

// compareEach is drift detection for one object at a time, so that one that
// cannot be compared does not hide the others.
func compareEach(ctx context.Context, rm *fluxssa.ResourceManager, objects []*unstructured.Unstructured) comparison {
	var c comparison
	for _, obj := range objects {
		result, err := apply.DetectEdits(ctx, rm, []*unstructured.Unstructured{obj})
		if err != nil {
			logf.FromContext(ctx).Error(err, "Failed to compare an object with the render",
				"kind", obj.GetKind(), "namespace", obj.GetNamespace(), "name", obj.GetName())
			name := apply.DriftedResource{Kind: obj.GetKind(), Namespace: obj.GetNamespace(), Name: obj.GetName()}.String()
			c.failed = append(c.failed, notUndone{object: obj, name: name + " (not compared" + becauseOf(err) + ")", err: err})
			continue
		}
		for _, resource := range result.Resources {
			c.drifted = append(c.drifted, driftedObject{obj, resource})
		}
		c.missing = append(c.missing, result.Missing...)
		c.unchangeable = append(c.unchangeable, result.Unchangeable...)
	}
	return c
}

// becauseOf is the reason in err: of the API server, or that the undo would
// start a StatefulSet on another disk (apply.CheckDisks). The message of err stays
// in the log, because it can quote a value.
func becauseOf(err error) string {
	if _, ok := errors.AsType[*apply.DiskRefusalError](err); ok {
		return ": its data is on the disk it uses now"
	}
	if reason := apierrors.ReasonForError(err); reason != metav1.StatusReasonUnknown {
		return ": " + string(reason)
	}
	return ""
}

// undo puts the drifted objects back, each with one event, and returns the
// objects that still have to be compared or put back.
func (c comparison) undo(
	ctx context.Context,
	recorder events.EventRecorder,
	mi *releasesv1alpha1.ModuleInstance,
	rm *fluxssa.ResourceManager,
	judged *applyContext,
) []notUndone {
	failed := slices.Clone(c.failed)
	for _, drifted := range c.drifted {
		changes := drifted.Changes()
		if err := judged.putBack(ctx, rm, drifted.object); err != nil {
			logf.FromContext(ctx).Error(err, "Failed to put an edited object back",
				"kind", drifted.Kind, "namespace", drifted.Namespace, "name", drifted.Name)
			name := drifted.String() + " (not put back" + becauseOf(err)
			if changes != "" {
				name += ", " + changes
			}
			failed = append(failed, notUndone{object: drifted.object, name: name + ")", err: err, compared: true})
			continue
		}
		if changes == "" {
			changes = "what the module sets"
		}
		// Kubernetes merges events that say the same about the same object. The
		// version of the edited object keeps two undos apart.
		recorder.Eventf(mi, &corev1.ObjectReference{
			APIVersion: drifted.object.GetAPIVersion(), Kind: drifted.Kind,
			Namespace: drifted.Namespace, Name: drifted.Name,
			UID: drifted.UID, ResourceVersion: drifted.ResourceVersion,
		}, corev1.EventTypeNormal, status.DriftUndoneReason, "Undo", "%s: put back %s", drifted.String(), changes)
	}
	return failed
}

// putBack applies obj again, behind the checks of a normal apply.
func (a *applyContext) putBack(ctx context.Context, rm *fluxssa.ResourceManager, obj *unstructured.Unstructured) error {
	objects := []*unstructured.Unstructured{obj}
	if err := apply.CheckDisks(ctx, a.reader, objects, a.render, a.sameRender); err != nil {
		return err
	}
	return apply.PutBack(ctx, rm, apply.PreflightInput{
		Resources: objects, Render: a.render,
		Own: a.own, UnchangedTask: a.unchangedTask,
		From: func(string) bool { return true },
	})
}

// report sets Drifted to what was found, before anything is put back.
func (c comparison) report(mi *releasesv1alpha1.ModuleInstance) {
	left := slices.Clone(c.failed)
	for _, d := range c.drifted {
		name := d.String()
		if changes := d.Changes(); changes != "" {
			name += " (" + changes + ")"
		}
		left = append(left, notUndone{object: d.object, name: name, compared: true})
	}
	reportNotUndone(mi, left)
}

// reportNotUndone sets Drifted to what is left after an undo: nothing, the
// objects by name, or Unknown when every one of them could not be compared for
// want of a right.
func reportNotUndone(mi *releasesv1alpha1.ModuleInstance, failed []notUndone) {
	if len(failed) == 0 {
		status.ClearDrifted(mi)
		return
	}
	names, unknown := make([]string, len(failed)), true
	for i, f := range failed {
		names[i] = f.name
		unknown = unknown && !f.compared && isForbidden(f.err)
	}
	if unknown {
		status.MarkDriftUnknown(mi, status.DriftCheckForbiddenReason, "%s", failed[0].err)
		return
	}
	status.MarkDrifted(mi, names)
}

// watch opens the watches on resources before they are compared, and forgets
// the edits so far, which that comparison finds. A failed watch ends nothing:
// the periodic comparison is left.
func (u *undoRun) watch(ctx context.Context, identityErr error, identity string, resources []*unstructured.Unstructured) {
	if !u.on || identityErr != nil || identity == "" {
		return
	}
	sa := EffectiveServiceAccount(u.mi.Spec.ServiceAccountName, u.params.DefaultServiceAccount)
	config := u.params.RestConfig
	if sa != "" {
		config = apply.ImpersonatedConfig(config, u.mi.Namespace, sa)
	}
	name := client.ObjectKeyFromObject(u.mi)
	if err := u.params.Undo.watcher.Watch(ctx, name,
		livewatch.Identity{ServiceAccount: sa, Config: config, Instance: identity}, resources); err != nil {
		logf.FromContext(ctx).Error(err, "Failed to watch the objects of the instance")
	}
	u.params.Undo.watcher.Edited(name)
}

// detectDrift is the drift detection of a reconcile that rendered. With Undo
// and unchanged digests it compares each object for itself. putBack undoes
// what it found, once nothing refuses the reconcile.
func (u *undoRun) detectDrift(
	ctx context.Context,
	digestsUnchanged bool,
	rm *fluxssa.ResourceManager,
	identityErr, guardErr error,
	resources []*unstructured.Unstructured,
) (missing, unchangeable []*unstructured.Unstructured, failed bool) {
	u.unread = identityErr != nil || guardErr != nil
	if !u.on || !digestsUnchanged || u.unread {
		return detectDrift(ctx, rm, identityErr, guardErr, u.mi, resources)
	}
	u.found = compareEach(ctx, rm, resources)
	u.found.report(u.mi)
	missing = u.found.missing
	if u.healthy {
		u.finished = jobsOf(missing)
	} else {
		u.finished = forgottenJobs(u.mi, missing)
	}
	return withoutObjects(missing, u.finished), u.found.unchangeable, len(u.found.failed) > 0
}

// jobsOf returns the Jobs of objects. Where an instance is Healthy they have
// all completed, because health counts a Job only then.
func jobsOf(objects []*unstructured.Unstructured) []*unstructured.Unstructured {
	var jobs []*unstructured.Unstructured
	for _, obj := range objects {
		if isTask(obj) {
			jobs = append(jobs, obj)
		}
	}
	return jobs
}

// forgottenJobs returns the Jobs of missing that an earlier reconcile found
// finished: the render of the last apply has them and the inventory does not.
func forgottenJobs(mi *releasesv1alpha1.ModuleInstance, missing []*unstructured.Unstructured) []*unstructured.Unstructured {
	recorded := map[livewatch.Object]bool{}
	for _, e := range inventoryEntries(mi.Status.Inventory) {
		recorded[livewatch.Object{Kind: schema.GroupKind{Group: e.Group, Kind: e.Kind}, Namespace: e.Namespace, Name: e.Name}] = true
	}
	return slices.DeleteFunc(jobsOf(missing), func(obj *unstructured.Unstructured) bool {
		return recorded[livewatch.ObjectOf(obj)]
	})
}

// putBack undoes what detectDrift found. Not where the whole render is
// applied, because that puts everything back itself.
func (u *undoRun) putBack(
	ctx context.Context,
	isNoOp, restoring bool,
	rm *fluxssa.ResourceManager,
	applyClient client.Client,
	render *convertedRender,
) {
	if !u.on || u.unread || (!isNoOp && !restoring) {
		return
	}
	reader := appliedReader(EffectiveServiceAccount(u.mi.Spec.ServiceAccountName, u.params.DefaultServiceAccount),
		applyClient, u.params.APIReader, u.params.Client)
	u.left = u.found.undo(ctx, u.params.EventRecorder, u.mi, rm,
		undoContext(u.params, u.mi, reader, applyClient, render.resources, render.tasks))
	reportNotUndone(u.mi, u.left)
}

// keep keeps the render that the cluster holds now, for the edits to come.
// When its objects could not be read, the next reconcile renders again.
func (u *undoRun) keep(key *status.RenderInputKey, render *convertedRender) {
	if !u.on {
		return
	}
	name := client.ObjectKeyFromObject(u.mi)
	if u.unread || !key.Complete() {
		u.params.Undo.drop(name)
		return
	}
	now := time.Now()
	u.params.Undo.keep(name, &keptRender{
		key: key.Digest(), generation: u.mi.Generation, resources: render.resources, tasks: render.tasks,
		keptAt: now, comparedAt: now,
	}, u.left)
}

// requeue is after, or sooner when an undo has to be tried again.
func (u *undoRun) requeue(after time.Duration) time.Duration {
	return undoRequeue(after, u.left)
}

// renderFailed ends a reconcile whose render failed and was needed for nothing
// but an undo, as after a start of the controller. It is not recorded as a
// failure: without Undo the instance would not have rendered. It returns false
// for every other render, and when health cannot be judged without one.
func (u *undoRun) renderFailed(
	ctx context.Context, patcher *patch.SerialPatcher, conditionsAtStart []metav1.Condition, renderErr error,
) (ctrl.Result, bool) {
	if !u.onlyForUndo {
		return ctrl.Result{}, false
	}
	marked := u.mi.Status.Conditions
	u.mi.Status.Conditions = conditionsAtStart
	res, done := judgeSkippedInstance(ctx, u.params, patcher, u.mi)
	if !done {
		u.mi.Status.Conditions = marked
		return res, false
	}
	logf.FromContext(ctx).Info("The render that an undo needs failed, trying again", "reason", renderErr.Error())
	retry := undoRenderRetry
	if builtMeanwhile(renderErr, u.params.AwaitPlatform) {
		retry = BackoffBaseDelay
	}
	if res.RequeueAfter <= 0 || res.RequeueAfter > retry {
		res.RequeueAfter = retry
	}
	return res, true
}
