package reconcile

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	fluxssa "github.com/fluxcd/pkg/ssa"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	apimeta "k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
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
	// undoRenderRetry is when a render that only an undo needs is tried again
	// after it failed.
	undoRenderRetry = time.Minute

	// statusSettles is how long the cache may lag behind the status that a
	// reconcile wrote, and statusRetry when it is read again.
	statusSettles = 2 * time.Second
	statusRetry   = 200 * time.Millisecond
)

// Undo is what putting edits back or reporting them
// (spec.rollout.driftCorrection: Undo, Report) needs between two reconciles of
// the apps of one kind, ModuleInstance or ModulePackage: the watches, and the
// last render of each app. The renders stay in this process, because they can
// hold secret values. A nil Undo puts nothing back.
type Undo struct {
	watcher *livewatch.Watcher
	limits  UndoLimits

	mu      sync.Mutex
	renders map[types.NamespacedName]*keptRender
	fights  map[types.NamespacedName]*fights
	// requests is when a reconcile of each app was last asked for.
	requests map[types.NamespacedName]time.Time
	// done are the Jobs of each app that were seen completed since its last
	// apply. Such a Job is not run again when it is deleted, also when the app
	// is not healthy for another reason.
	done map[types.NamespacedName]map[livewatch.Object]bool
}

// NewUndo returns an Undo that learns of edits from watcher.
func NewUndo(watcher *livewatch.Watcher, limits UndoLimits) *Undo {
	return &Undo{watcher: watcher, limits: limits,
		renders: map[types.NamespacedName]*keptRender{}, fights: map[types.NamespacedName]*fights{},
		requests: map[types.NamespacedName]time.Time{}, done: map[types.NamespacedName]map[livewatch.Object]bool{}}
}

// keptRender is the last render that the cluster confirmed.
type keptRender struct {
	// key is the digest of the render input key.
	key        string
	generation int64
	resources  []*unstructured.Unstructured
	tasks      []releasesv1alpha1.TaskRecord
	entries    []releasesv1alpha1.InventoryEntry
	// digest is the render digest, and version and path are those of the
	// rendered module.
	digest, version, path string

	// keptAt is when the render was kept, and comparedAt when every object of
	// it was last compared. Zero asks for it again.
	keptAt, comparedAt time.Time
}

// Forget drops everything about an instance that is gone.
func (u *Undo) Forget(name types.NamespacedName) {
	if u == nil {
		return
	}
	u.stop(name)
	u.mu.Lock()
	defer u.mu.Unlock()
	delete(u.requests, name)
}

// requested remembers that somebody asked for a reconcile of an instance.
func (u *Undo) requested(name types.NamespacedName, now time.Time) {
	if u == nil {
		return
	}
	u.mu.Lock()
	defer u.mu.Unlock()
	u.requests[name] = now
}

// followedSince is the latest of the last apply of an instance, the last undo
// of an edit and the last request. Health is followed closely from then on.
func (u *Undo) followedSince(name types.NamespacedName, lastApplied *metav1.Time) *metav1.Time {
	if u == nil {
		return lastApplied
	}
	u.mu.Lock()
	defer u.mu.Unlock()
	since := u.requests[name]
	if f := u.fights[name]; f != nil {
		since = later(since, f.lastUndo())
	}
	if lastApplied != nil {
		since = later(since, lastApplied.Time)
	}
	if since.IsZero() {
		return nil
	}
	return &metav1.Time{Time: since}
}

func later(a, b time.Time) time.Time {
	if a.After(b) {
		return a
	}
	return b
}

// stop closes the watches of an instance and drops its render.
func (u *Undo) stop(name types.NamespacedName) {
	if u == nil {
		return
	}
	u.watcher.Forget(name)
	u.mu.Lock()
	defer u.mu.Unlock()
	delete(u.renders, name)
	delete(u.fights, name)
	delete(u.done, name)
}

// sawCompleted remembers the Jobs that a judgement of health read as completed,
// for an app whose edits are looked for.
func (u *Undo) sawCompleted(name types.NamespacedName, jobs []livewatch.Object) {
	if u == nil || len(jobs) == 0 {
		return
	}
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.fights[name] == nil {
		return
	}
	if u.done[name] == nil {
		u.done[name] = map[livewatch.Object]bool{}
	}
	for _, job := range jobs {
		u.done[name][job] = true
	}
}

// completed returns those of jobs that were seen completed, by a judgement of
// health or by the watch. The watch sees it at once, and health only looks now
// and then.
func (u *Undo) completed(name types.NamespacedName, jobs []*unstructured.Unstructured) []*unstructured.Unstructured {
	u.mu.Lock()
	defer u.mu.Unlock()
	return slices.DeleteFunc(jobs, func(job *unstructured.Unstructured) bool {
		id := livewatch.ObjectOf(job)
		return !u.done[name][id] && !u.watcher.Completed(name, id)
	})
}

// forgetCompleted begins anew with an apply, which can run a Job again.
func (u *Undo) forgetCompleted(name types.NamespacedName) {
	u.mu.Lock()
	defer u.mu.Unlock()
	delete(u.done, name)
}

// fightsOf returns what the undos of an instance before this one left behind.
func (u *Undo) fightsOf(name types.NamespacedName) *fights {
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.fights[name] == nil {
		u.fights[name] = newFights(u.limits, false)
	}
	return u.fights[name]
}

// beginAnew forgets the undos and reports before.
func (u *Undo) beginAnew(name types.NamespacedName, report bool) {
	u.mu.Lock()
	defer u.mu.Unlock()
	u.fights[name] = newFights(u.limits, report)
}

func (u *Undo) kept(name types.NamespacedName) *keptRender {
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.renders[name]
}

// keep remembers render and lets edits wake the instance, except those of
// objects that wait.
func (u *Undo) keep(name types.NamespacedName, render *keptRender) {
	u.mu.Lock()
	u.renders[name] = render
	u.mu.Unlock()
	u.watcher.Hush(name, u.fightsOf(name).waiting())
	u.watcher.Arm(name)
}

// drop forgets the render of an instance, so that the next reconcile renders.
func (u *Undo) drop(name types.NamespacedName) {
	u.mu.Lock()
	defer u.mu.Unlock()
	delete(u.renders, name)
}

// undoes reports whether edits of the objects of app are looked for now, and
// whether they are only reported and not put back. An error means that it is not
// known whether the app is suspended.
func undoes(ctx context.Context, app undoApp) (on, report bool, err error) {
	setting := app.rollout()
	if app.env().undo == nil || setting == nil {
		return false, false, nil
	}
	switch setting.DriftCorrection {
	case releasesv1alpha1.DriftCorrectionUndo:
	case releasesv1alpha1.DriftCorrectionReport:
		report = true
	default:
		return false, false, nil
	}
	on, err = app.active(ctx)
	return on, report, err
}

// undoRun is the undo of one reconcile of an instance. Of an instance whose
// edits are not looked for it does nothing beside what a reconcile does anyway.
type undoRun struct {
	// on says that edits are looked for, and report that they are only named.
	on, report bool

	app  undoApp
	env  undoEnv
	name types.NamespacedName

	// onlyForUndo says that the render of this reconcile is needed for nothing
	// but an undo.
	onlyForUndo bool
	// unread says that the objects could not be compared at all.
	unread bool
	// notTakenOver says that the cli gave the app to the controller, which has
	// not applied it yet.
	notTakenOver bool

	found comparison
	// healthy says that the instance was Healthy when the reconcile began.
	healthy bool
	// finished are the missing Jobs that had completed.
	finished []*unstructured.Unstructured
	// restored are the deleted objects that this reconcile creates again.
	restored []*unstructured.Unstructured
}

// startUndo begins the reconcile of app. It closes the watches of one whose
// edits are not looked for (any more). While that is not known they stay, and
// this reconcile puts nothing back: it ends with the same error.
func startUndo(ctx context.Context, app undoApp) *undoRun {
	u := &undoRun{app: app, env: app.env(), name: client.ObjectKeyFromObject(app.object()),
		healthy: apimeta.IsStatusConditionTrue(app.object().GetConditions(), status.HealthyCondition)}
	var unknown error
	u.on, u.report, unknown = undoes(ctx, app)
	if app.requested() {
		u.env.undo.requested(u.name, time.Now())
	}
	switch {
	case unknown != nil:
	case !u.on:
		u.env.undo.stop(u.name)
	case app.requested() || u.env.undo.fightsOf(u.name).report != u.report:
		u.env.undo.beginAnew(u.name, u.report)
	}
	return u
}

// withoutRender ends a reconcile that needs no render: with Undo or Report it
// looks at what was edited (undoEdits), and else it only judges health
// (skipRender). It reports whether the reconcile is done.
func (u *undoRun) withoutRender(ctx context.Context, patcher *patch.SerialPatcher) (ctrl.Result, bool) {
	if !u.on {
		return skipRender(ctx, u.app, patcher)
	}
	now := time.Now()
	kept := u.env.undo.kept(u.name)
	if kept.holds(ctx, u.app, now) {
		res, done := undoEdits(ctx, u.app, patcher, kept, now)
		if !done {
			// The render compares every object. Until it did, they are due.
			kept.comparedAt = time.Time{}
			u.onlyForUndo = u.app.renderSkippable(ctx)
		}
		return res, done
	}
	if kept != nil && kept.generation == u.app.object().GetGeneration() && now.Sub(kept.keptAt) < statusSettles &&
		!u.app.requested() {
		// An edit woke the app before the cache has the status that the
		// reconcile before this one wrote.
		return ctrl.Result{RequeueAfter: statusRetry}, true
	}
	// Nothing to compare with: an edit waits for the render.
	u.env.undo.watcher.Quiet(u.name)
	u.onlyForUndo = u.app.renderSkippable(ctx)
	return ctrl.Result{}, false
}

// lastRender is the kept render when it has the digest of the last applied
// one, and nil else.
func (u *undoRun) lastRender(appliedDigest string) *keptRender {
	if !u.on {
		return nil
	}
	if kept := u.env.undo.kept(u.name); kept != nil && kept.digest == appliedDigest {
		return kept
	}
	return nil
}

// skipRender skips the render of app when its inputs are unchanged and its
// health can be judged without one, and reports whether it did.
func skipRender(ctx context.Context, app undoApp, patcher *patch.SerialPatcher) (ctrl.Result, bool) {
	if !app.renderSkippable(ctx) {
		return ctrl.Result{}, false
	}
	_, applyClient, buildErr := app.applyClient(ctx)
	return app.judgeSkipped(ctx, patcher, applyClient, buildErr)
}

// holds reports whether k is what a render of app would return now. It is the
// test that lets a reconcile skip its render, whatever the age of k: an undo
// never writes the objects of another version.
func (k *keptRender) holds(ctx context.Context, app undoApp, now time.Time) bool {
	if k == nil || app.requested() || app.applied().unfinished {
		return false
	}
	recorded := &releasesv1alpha1.RenderInputs{Digest: k.key, RenderedAt: metav1.NewTime(now)}
	return renderSkip{interval: time.Hour, now: now}.maySkip(app.object().GetConditions(), app.object().GetGeneration(),
		app.applied().observedGeneration, recorded, app.renderKey(ctx))
}

// undoEdits compares the edited objects of app with its kept render, or every
// object when that is due, and puts back what differs, or only names it. Like a skipped render
// it is no attempt: it writes the conditions Healthy and Drifted and nothing
// else of the status.
//
// It returns false when only a render can go on: an object is missing, or the
// apply verdict changes what the app holds.
func undoEdits(
	ctx context.Context,
	app undoApp,
	patcher *patch.SerialPatcher,
	kept *keptRender,
	now time.Time,
) (ctrl.Result, bool) {
	env, obj := app.env(), app.object()
	name := client.ObjectKeyFromObject(obj)
	edited, before := env.undo.watcher.Edited(name), env.undo.fightsOf(name)
	before.saw(edited, now)
	// What a watch that was refused did not see has to be looked for.
	due := env.undo.watcher.Reopened(name) || kept.due(app, now, len(edited) > 0 || before.anyDue(now))
	if due && !app.renderSkippable(ctx) {
		return ctrl.Result{}, false
	}
	render := deepCopies(kept.resources)
	var objects []*unstructured.Unstructured
	for _, one := range render {
		id := livewatch.ObjectOf(one)
		if _, ok := edited[id]; (ok || due || before.due(id, now)) && !before.waits(id, now, due) {
			objects = append(objects, one)
		}
	}
	rm, applyClient, err := app.applyClient(ctx)
	if err != nil {
		return ctrl.Result{}, false
	}
	if len(objects) > 0 {
		reader, applied := readerOf(app, applyClient), app.applied()
		guard := guardApply(ctx, nil, reader, objects, applied.inventory, applied.identity,
			adoptedBefore(obj.GetConditions()), false, recordedIdentities(applied.identity))
		if guard.err != nil || guard.changesInventory() || len(guard.otherRuntime) > 0 ||
			len(refusedToWrite(guard.refused, true)) > 0 {
			return ctrl.Result{}, false
		}
		reportUnknownFields(env.recorder, obj, before.sawUnmanaged(objects, guard.unmanaged, edited))
		found := compareEach(ctx, rm, guard.allowed)
		missing := apply.Restorable(found.missing)
		missing = withoutObjects(missing, forgottenJobs(applied.inventory, missing))
		if before.report {
			// Only a render says whether a Job that is gone had finished.
			if len(jobsOf(missing)) > 0 {
				return ctrl.Result{}, false
			}
			found.remember(before, missing)
		} else {
			// The render creates what is missing. The edits beside it do not
			// wait for it, because it can fail.
			restore := dueToRestore(env.recorder, obj, before, missing, now)
			found.undo(ctx, env.recorder, obj, rm,
				undoContext(app, reader, applyClient, render, kept.tasks), before)
			if len(restore) > 0 {
				return ctrl.Result{}, false
			}
		}
	}
	reportNotUndone(app, before, render)
	env.undo.watcher.Hush(name, before.waiting())
	res, done := app.judgeSkipped(ctx, patcher, applyClient, nil)
	if done && due {
		kept.comparedAt = now
	}
	res.RequeueAfter = sooner(res.RequeueAfter, before.next(time.Now()))
	return res, done
}

// due reports whether every object is to be compared, not only an edited one:
// on the interval of app, as far as there is one.
func (k *keptRender) due(app undoApp, now time.Time, edited bool) bool {
	interval := app.looksEvery()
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

// sooner is the shorter one of two times to a next reconcile, of which zero
// means none.
func sooner(a, b time.Duration) time.Duration {
	if a <= 0 || b <= 0 {
		return max(a, b)
	}
	return min(a, b)
}

// undoContext is what an undo is judged with before it writes: the digests are
// unchanged, and nothing is taken in.
func undoContext(
	app undoApp, reader client.Reader, applyClient client.Client,
	render []*unstructured.Unstructured, tasks []releasesv1alpha1.TaskRecord,
) *applyContext {
	applied := app.applied()
	return &applyContext{
		reader: reader, client: applyClient, recorder: app.env().recorder, obj: app.object(),
		render:     render,
		identities: recordedIdentities(applied.identity),
		inventory:  applied.inventory,
		rendered:   tasks, recorded: applied.tasks,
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
	right                 []*unstructured.Unstructured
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
			c.failed = append(c.failed, notUndone{object: obj, name: nameOf(obj) + " (not compared" + becauseOf(err) + ")", err: err})
			continue
		}
		for _, resource := range result.Resources {
			c.drifted = append(c.drifted, driftedObject{obj, resource})
		}
		if len(result.Resources)+len(result.Missing)+len(result.Unchangeable) == 0 {
			c.right = append(c.right, obj)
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
	reason := apierrors.ReasonForError(err)
	if reason == metav1.StatusReasonInvalid {
		if fields := apply.RefusedFields(err); len(fields) > 0 {
			shown := strings.Join(fields[:min(len(fields), maxNotes)], ", ")
			if more := len(fields) - maxNotes; more > 0 {
				shown += fmt.Sprintf(" and %d more", more)
			}
			return ": " + string(reason) + " " + shown
		}
	}
	if reason != metav1.StatusReasonUnknown {
		return ": " + string(reason)
	}
	if apply.WrittenMeanwhile(err) {
		return ": another program wrote it at the same time"
	}
	return ""
}

// undo puts the drifted objects back that are due, each with one event. What
// is left over stands in before, the fights of the instance.
func (c comparison) undo(
	ctx context.Context,
	recorder events.EventRecorder,
	app runtime.Object,
	rm *fluxssa.ResourceManager,
	judged *applyContext,
	before *fights,
) {
	failed := func(left notUndone, name, why string) {
		if before.setFailed(left, time.Now()) {
			warnGivenUp(recorder, app, left.object, name, before.limits.MaxTries, why)
		}
	}
	for _, obj := range c.right {
		before.setRight(livewatch.ObjectOf(obj), time.Now())
	}
	for _, f := range c.failed {
		failed(f, nameOf(f.object), "it could not be compared"+becauseOf(f.err))
	}
	for _, drifted := range c.drifted {
		changes, fields := drifted.Changes(), fieldsIn(drifted.DriftedResource)
		named := cmp.Or(changes, "what the module sets")
		switch before.differs(drifted.object, drifted.String(), named, fields, time.Now()) {
		case giveUp:
			warnGivenUp(recorder, app, drifted.object, drifted.String(), before.limits.MaxTries, named)
			continue
		case gaveUp, undoLater:
			continue
		case undoNow:
		}
		putBack, err := judged.putBack(ctx, rm, drifted.object)
		if err != nil {
			logf.FromContext(ctx).Error(err, "Failed to put an edited object back",
				"kind", drifted.Kind, "namespace", drifted.Namespace, "name", drifted.Name)
			name := drifted.String() + " (not put back" + becauseOf(err)
			if changes != "" {
				name += ", " + changes
			}
			left := notUndone{object: drifted.object, name: name + ")", err: err, compared: true}
			if apply.WrittenMeanwhile(err) {
				before.setBusy(left, time.Now())
				continue
			}
			failed(left, drifted.String(), named+" (not put back"+becauseOf(err)+")")
			continue
		}
		// The object can have been edited again after it was compared.
		all := drifted.With(putBack)
		named = cmp.Or(all.Changes(), named)
		// The names that differs asked about count in any case, also the empty one
		// of an object whose fields the comparison could not tell.
		for _, f := range all.Fields[len(drifted.Fields):] {
			fields = append(fields, f.Field)
		}
		before.setUndone(livewatch.ObjectOf(drifted.object), fields, time.Now())
		// Kubernetes merges events that say the same about the same object. The
		// version of the edited object keeps two undos apart.
		recorder.Eventf(app, &corev1.ObjectReference{
			APIVersion: drifted.object.GetAPIVersion(), Kind: drifted.Kind,
			Namespace: drifted.Namespace, Name: drifted.Name,
			UID: drifted.UID, ResourceVersion: drifted.ResourceVersion,
		}, corev1.EventTypeNormal, status.DriftUndoneReason, "Undo", "%s: put back %s", drifted.String(), named)
	}
}

// remember keeps what differs for Drifted to name it, and writes nothing.
// missing are the deleted objects, which the next render creates again.
func (c comparison) remember(before *fights, missing []*unstructured.Unstructured) {
	now := time.Now()
	for _, obj := range c.right {
		before.setRight(livewatch.ObjectOf(obj), now)
	}
	for _, f := range c.failed {
		before.setFailed(f, now)
	}
	for _, d := range c.drifted {
		before.setReported(notUndone{object: d.object, name: d.named(), compared: true}, now)
	}
	for _, obj := range missing {
		before.setReported(notUndone{object: obj, name: nameOf(obj) + " (" + deletedField + ")", compared: true}, now)
	}
}

// named is the object with what differs.
func (d driftedObject) named() string {
	if changes := d.Changes(); changes != "" {
		return d.String() + " (" + changes + ")"
	}
	return d.String()
}

// dueToRestore returns the deleted objects that are created again now. Those
// that were deleted again and again wait, or are left as they are.
func dueToRestore(
	recorder events.EventRecorder, app runtime.Object, before *fights,
	missing []*unstructured.Unstructured, now time.Time,
) []*unstructured.Unstructured {
	var due []*unstructured.Unstructured
	for _, obj := range missing {
		name := nameOf(obj)
		switch before.differs(obj, name, deletedField, []string{deletedField}, now) {
		case undoNow:
			due = append(due, obj)
		case giveUp:
			warnGivenUp(recorder, app, obj, name, before.limits.MaxTries, deletedField)
		case gaveUp, undoLater:
		}
	}
	return due
}

func warnGivenUp(
	recorder events.EventRecorder, app runtime.Object, obj *unstructured.Unstructured,
	name string, tries int, why string,
) {
	recorder.Eventf(app, &corev1.ObjectReference{
		APIVersion: obj.GetAPIVersion(), Kind: obj.GetKind(), Namespace: obj.GetNamespace(), Name: obj.GetName(),
	}, corev1.EventTypeWarning, status.DriftUndoGivenUpReason, "Undo", "%s: gave up after %d tries, %s", name, tries, why)
}

// nameOf names obj as the conditions and events do.
func nameOf(obj *unstructured.Unstructured) string {
	return apply.DriftedResource{Kind: obj.GetKind(), Namespace: obj.GetNamespace(), Name: obj.GetName()}.String()
}

// putBack applies obj again, behind the checks of a normal apply, and returns
// the fields that it put back.
func (a *applyContext) putBack(
	ctx context.Context, rm *fluxssa.ResourceManager, obj *unstructured.Unstructured,
) ([]apply.ChangedField, error) {
	objects := []*unstructured.Unstructured{obj}
	if err := apply.CheckDisks(ctx, a.reader, objects, a.render, a.sameRender); err != nil {
		return nil, err
	}
	return apply.PutBack(ctx, rm, apply.PreflightInput{
		Resources: objects, Render: a.render,
		Own: a.own, UnchangedTask: a.unchangedTask,
		From: func(string) bool { return true },
	})
}

// report sets Drifted to what was found, before anything is put back.
func (c comparison) report(app undoApp, before *fights, render []*unstructured.Unstructured) {
	left := slices.Clone(c.failed)
	for _, d := range c.drifted {
		left = append(left, notUndone{object: d.object, name: d.named(), compared: true})
	}
	// What is compared anew is named once, by what was found now.
	now := map[livewatch.Object]bool{}
	for _, one := range left {
		now[livewatch.ObjectOf(one.object)] = true
	}
	waiting, over := before.left(render)
	known := func(one notUndone) bool { return now[livewatch.ObjectOf(one.object)] }
	reportLeft(app, append(left, slices.DeleteFunc(waiting, known)...), slices.DeleteFunc(over, known), before.notes(render))
}

// reportNotUndone sets Drifted to what is left after an undo or a report:
// nothing, the objects by name, or Unknown when every one of them could not be
// compared for want of a right.
func reportNotUndone(app undoApp, before *fights, render []*unstructured.Unstructured) {
	waiting, over := before.left(render)
	reportLeft(app, waiting, over, before.notes(render))
}

func reportLeft(app undoApp, failed, over []notUndone, notes []string) {
	obj, unwatched := app.object(), unwatchedNote(app)
	if len(failed)+len(over) == 0 {
		if unwatched != "" {
			status.MarkWatchForbidden(obj, unwatched, notes...)
		} else {
			status.MarkInSync(obj, notes...)
		}
		return
	}
	if unwatched != "" {
		notes = append(notes, unwatched)
	}
	if len(over) > 0 {
		status.MarkDriftGivenUp(obj, namesOf(over), namesOf(failed), notes...)
		return
	}
	unknown := true
	for _, f := range failed {
		unknown = unknown && !f.compared && isForbidden(f.err)
	}
	if unknown {
		status.MarkDriftUnknown(obj, status.DriftCheckForbiddenReason, "%s", failed[0].err)
		return
	}
	status.MarkDrifted(obj, namesOf(failed), notes...)
}

// unwatchedNote says which rights are missing to see edits at once. It is
// empty when none is.
func unwatchedNote(app undoApp) string {
	refused := app.env().undo.watcher.Unwatched(client.ObjectKeyFromObject(app.object()))
	if len(refused) == 0 {
		return ""
	}
	who, found := "the controller", "edits are found only when the app renders"
	if sa := app.serviceAccount(); sa != "" {
		who = fmt.Sprintf("ServiceAccount %q", sa)
	}
	if interval := app.looksEvery(); interval > 0 {
		found = fmt.Sprintf("edits are found every %s only", interval)
	}
	places := make([]string, 0, maxNotes)
	for _, p := range refused[:min(len(refused), maxNotes)] {
		where := " in namespace " + p.Namespace
		if p.Namespace == "" {
			where = " in the cluster"
		}
		places = append(places, p.Resource.String()+where)
	}
	on := strings.Join(places, ", ")
	if more := len(refused) - maxNotes; more > 0 {
		on += fmt.Sprintf(" and %d more", more)
	}
	return fmt.Sprintf("%s: %s needs the rights list and watch on %s", found, who, on)
}

func namesOf(left []notUndone) []string {
	names := make([]string, len(left))
	for i, f := range left {
		names[i] = f.name
	}
	return names
}

// watch opens the watches on resources before they are compared, and forgets
// the edits so far, which that comparison finds. A failed watch ends nothing:
// the periodic comparison is left.
func (u *undoRun) watch(ctx context.Context, identityErr error, identity string, resources []*unstructured.Unstructured) {
	if !u.on || identityErr != nil || identity == "" {
		return
	}
	sa, config := u.app.serviceAccount(), u.env.config
	if sa != "" {
		config = apply.ImpersonatedConfig(config, u.name.Namespace, sa)
	}
	if err := u.env.undo.watcher.Watch(ctx, u.name,
		livewatch.Identity{ServiceAccount: sa, Config: config, Instance: identity}, resources); err != nil {
		logf.FromContext(ctx).Error(err, "Failed to watch the objects of the app")
	}
	u.fights().saw(u.env.undo.watcher.Edited(u.name), time.Now())
}

func (u *undoRun) fights() *fights { return u.env.undo.fightsOf(u.name) }

// saw remembers the objects that name fields to leave alone, as the guard of
// this reconcile read them.
func (u *undoRun) saw(objects []apply.Unmanaged) {
	if !u.on {
		return
	}
	before := u.fights()
	clear(before.unmanaged)
	before.setUnmanaged(objects)
}

// applied remembers what an apply left alone.
func (u *undoRun) applied(result *apply.ApplyResult) {
	if u.on {
		u.fights().setUnmanaged(result.Unmanaged)
	}
}

// detectDrift is the drift detection of a reconcile that rendered. With Undo or
// Report and unchanged digests it compares each object for itself. putBack
// undoes what it found, once nothing refuses the reconcile.
func (u *undoRun) detectDrift(
	ctx context.Context,
	digestsUnchanged bool,
	rm *fluxssa.ResourceManager,
	identityErr, guardErr error,
	resources []*unstructured.Unstructured,
) (missing, unchangeable []*unstructured.Unstructured, failed error) {
	u.unread = identityErr != nil || guardErr != nil
	if !u.on || !digestsUnchanged || u.unread {
		return detectDrift(ctx, rm, identityErr, guardErr, u.app.object(), resources, u.notTakenOver)
	}
	now := time.Now()
	before := u.fights()
	u.found = compareEach(ctx, rm, slices.DeleteFunc(slices.Clone(resources), func(obj *unstructured.Unstructured) bool {
		return !u.report && before.waits(livewatch.ObjectOf(obj), now, true)
	}))
	missing = u.found.missing
	if u.healthy {
		u.finished = jobsOf(missing)
	} else {
		u.finished = append(forgottenJobs(u.app.applied().inventory, missing),
			u.env.undo.completed(u.name, jobsOf(missing))...)
	}
	missing = withoutObjects(missing, u.finished)
	expired := apply.Expired(missing)
	if u.report {
		// This reconcile creates the missing objects again.
		u.restored = apply.Restorable(missing)
		for _, obj := range slices.Concat(u.restored, u.finished) {
			before.setRight(livewatch.ObjectOf(obj), now)
		}
		u.found.remember(before, nil)
	} else {
		u.restored = dueToRestore(u.env.recorder, u.app.object(), before, apply.Restorable(missing), now)
	}
	u.found.report(u.app, before, resources)
	if len(u.found.failed) > 0 {
		failed = u.found.failed[0].err
	}
	return append(expired, u.restored...), u.found.unchangeable, failed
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
func forgottenJobs(inventory []releasesv1alpha1.InventoryEntry, missing []*unstructured.Unstructured) []*unstructured.Unstructured {
	recorded := map[livewatch.Object]bool{}
	for _, e := range inventory {
		recorded[livewatch.Object{Kind: schema.GroupKind{Group: e.Group, Kind: e.Kind}, Namespace: e.Namespace, Name: e.Name}] = true
	}
	return slices.DeleteFunc(jobsOf(missing), func(obj *unstructured.Unstructured) bool {
		return recorded[livewatch.ObjectOf(obj)]
	})
}

// putBack undoes what detectDrift found, unless it is only reported. Where the whole render is applied
// instead, that puts everything back itself, and the count begins anew.
func (u *undoRun) putBack(
	ctx context.Context,
	isNoOp, restoring bool,
	rm *fluxssa.ResourceManager,
	applyClient client.Client,
	render *convertedRender,
) {
	if !u.on {
		return
	}
	if !isNoOp && !restoring {
		u.restored = nil
		u.env.undo.beginAnew(u.name, u.report)
		// The apply can run a Job again.
		u.env.undo.forgetCompleted(u.name)
	}
	if u.unread || u.report || (!isNoOp && !restoring) {
		return
	}
	u.found.undo(ctx, u.env.recorder, u.app.object(), rm,
		undoContext(u.app, readerOf(u.app, applyClient), applyClient, render.resources, render.tasks), u.fights())
}

// keep keeps the render that the cluster holds now, for the edits to come, and
// says in Drifted what is left.
// When its objects could not be read, the next reconcile renders again.
func (u *undoRun) keep(key string, render *convertedRender) {
	if !u.on {
		return
	}
	if u.unread || key == "" {
		u.env.undo.drop(u.name)
		return
	}
	now, before := time.Now(), u.fights()
	for _, obj := range u.restored {
		if !u.report {
			before.setUndone(livewatch.ObjectOf(obj), []string{deletedField}, now)
		}
	}
	reportNotUndone(u.app, before, render.resources)
	u.env.undo.keep(u.name, &keptRender{
		key: key, generation: u.app.object().GetGeneration(), resources: render.resources, tasks: render.tasks,
		entries: render.entries, digest: render.digest, version: render.result.ModuleVersion, path: render.result.ModulePath,
		keptAt: now, comparedAt: now,
	})
}

// followedSince is [Undo.followedSince] of the app.
func (u *undoRun) followedSince(lastApplied *metav1.Time) *metav1.Time {
	return u.env.undo.followedSince(u.name, lastApplied)
}

// requeue is after, or sooner when an undo has to be tried again.
func (u *undoRun) requeue(after time.Duration) time.Duration {
	if !u.on {
		return after
	}
	return sooner(after, u.fights().next(time.Now()))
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
	obj := u.app.object()
	marked := obj.GetConditions()
	obj.SetConditions(conditionsAtStart)
	building := builtMeanwhile(renderErr, u.env.awaitPlatform)
	if failed := apimeta.FindStatusCondition(marked, status.ReadyCondition); failed != nil && !building {
		status.DoubtInSync(obj, failed.Reason)
	}
	_, applyClient, buildErr := u.app.applyClient(ctx)
	res, done := u.app.judgeSkipped(ctx, patcher, applyClient, buildErr)
	if !done {
		obj.SetConditions(marked)
		return res, false
	}
	logf.FromContext(ctx).Info("The render that an undo needs failed, trying again", "reason", renderErr.Error())
	retry := undoRenderRetry
	if building {
		retry = BackoffBaseDelay
	}
	if res.RequeueAfter <= 0 || res.RequeueAfter > retry {
		res.RequeueAfter = retry
	}
	return res, true
}
