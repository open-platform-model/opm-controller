package reconcile

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/fluxcd/pkg/runtime/conditions"
	fluxssa "github.com/fluxcd/pkg/ssa"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/tools/events"
	"sigs.k8s.io/controller-runtime/pkg/client"

	releasesv1alpha1 "github.com/open-platform-model/opm-controller/api/v1alpha1"
	"github.com/open-platform-model/opm-controller/internal/apply"
	"github.com/open-platform-model/opm-controller/internal/status"
)

// applyContext is what one apply of a ModuleInstance or ModulePackage is
// judged with before it writes (apply.Preflight), and what it reports.
type applyContext struct {
	// reader reads live and client writes, both as the identity that applies.
	reader client.Reader
	client client.Client

	recorder events.EventRecorder
	obj      runtime.Object

	// render is the whole render.
	render []*unstructured.Unstructured

	// identities are the instance's own.
	identities []string
	// ownsIdentity returns the error of an identity that another object owns
	// (checkIdentity).
	ownsIdentity func(ctx context.Context) error
	// inventory is what the status listed before this apply, and takenIn what
	// this apply brings under the instance.
	inventory []releasesv1alpha1.InventoryEntry
	takenIn   []*unstructured.Unstructured
	// rendered and recorded are the task records of the render and of the
	// status; sameRender says the whole render is the one last applied.
	rendered, recorded []releasesv1alpha1.TaskRecord
	sameRender         bool

	// plan is what preflight judged, for heldTasks after a failed apply.
	plan *apply.Plan
}

// preflight asks, before the first write of the apply, whether a StatefulSet
// of resources would start on another disk than the one that holds its data
// (apply.CheckDisks), then about every object of resources: the API server as
// a dry run, and what the apply itself refuses before it writes (apply.Check).
// Then it takes over the list entries that make the API server refuse an
// object (apply.Plan.TakeBack), which changes who owns them and no value.
//
// The disks come first. The API server's refusal of a changed claim template
// would hide them, and deleting the StatefulSet, which that refusal suggests,
// is what starts an app on an empty disk.
func (a *applyContext) preflight(
	ctx context.Context,
	rm *fluxssa.ResourceManager,
	resources []*unstructured.Unstructured,
	opts apply.ApplyOptions,
) (*apply.Plan, error) {
	if err := apply.CheckDisks(ctx, a.reader, resources, a.render, a.sameRender); err != nil {
		return nil, err
	}
	plan, err := apply.Preflight(ctx, a.reader, a.client, apply.PreflightInput{
		Resources:     resources,
		Render:        a.render,
		Force:         opts.Force,
		Own:           a.own,
		UnchangedTask: a.unchangedTask,
	})
	if err != nil {
		return nil, err
	}
	if err := apply.Check(ctx, rm, plan.Settled(), opts); err != nil {
		return nil, err
	}
	if len(plan.Settled()) < len(plan.Apply) {
		// The claim that follows the preflight may still refuse the apply.
		if err := a.ownsIdentity(ctx); err != nil {
			return nil, err
		}
	}
	// Last, because it writes. The objects it is about are accepted by the API
	// server afterwards, so Check has nothing to refuse there.
	taken, err := plan.TakeBack(ctx, a.reader, a.client)
	if len(taken) > 0 {
		// One event also when the apply stops here: the next one has nothing
		// left to take, so nothing would name it.
		a.recorder.Eventf(a.obj, nil, corev1.EventTypeNormal, status.FieldsTakenBackReason, "Apply",
			"%s", status.FieldsTakenBackNote(taken))
	}
	if err != nil {
		return nil, err
	}
	a.plan = plan
	return plan, nil
}

// heldTasks reports, after an apply that failed, which Jobs of applyList the
// cluster holds as rendered: those this attempt created, whatever a policy did
// to them on the way in, and those a dry-run reads unchanged.
func (a *applyContext) heldTasks(
	ctx context.Context, rm *fluxssa.ResourceManager, applyList []*unstructured.Unstructured,
) func(releasesv1alpha1.TaskRecord) bool {
	unchanged := heldTasks(ctx, rm, applyList)
	return func(task releasesv1alpha1.TaskRecord) bool {
		return unchanged(task) || (a.plan != nil && a.plan.Created(ctx, a.reader, task.Namespace, task.Name))
	}
}

// own reports whether a live Job is this instance's to delete: the status
// listed it, the apply does not take it in, and an OPM runtime manages it with
// no other instance's label. An object another instance adopted is not in the
// apply list at all.
func (a applyContext) own(live *unstructured.Unstructured) bool {
	entry := entryOf(live)
	return slices.ContainsFunc(a.inventory, sameObjectAs(entry)) &&
		!slices.ContainsFunc(a.takenIn, func(o *unstructured.Unstructured) bool { return sameObjectAs(entry)(entryOf(o)) }) &&
		apply.ProvesOwn(live, a.identities)
}

// unchangedTask reports what the record says about a rendered Job, and
// without a record what the whole render says.
func (a applyContext) unchangedTask(obj *unstructured.Unstructured) (unchanged, known bool) {
	now, rendered := taskIn(a.rendered, obj.GetNamespace(), obj.GetName())
	was, recorded := taskIn(a.recorded, obj.GetNamespace(), obj.GetName())
	if recorded && rendered {
		return was.Digest == now.Digest, true
	}
	return a.sameRender, a.sameRender
}

// run applies the plan of preflight, between the record of the apply and its
// end, and reports each thing done beside the apply. It names the keep marks
// with a wrong value first, so also when a write fails.
func (a *applyContext) run(
	ctx context.Context, rm *fluxssa.ResourceManager, plan *apply.Plan, opts apply.ApplyOptions,
) (*apply.ApplyResult, error) {
	reportInvalidMarks(a.recorder, a.obj, "Apply", plan.InvalidMarks)
	done, result, err := plan.Run(ctx, a.reader, a.client, rm, opts)
	for _, removed := range done.Removed {
		a.recorder.Eventf(a.obj, nil, corev1.EventTypeNormal, status.SecretKeysRemovedReason, "Apply",
			"Removed key(s) %s from %s: the module no longer renders them", strings.Join(removed.Keys, ", "), removed.Secret)
	}
	for _, job := range done.Replaced {
		a.recorder.Eventf(a.obj, nil, corev1.EventTypeNormal, status.TaskReplacedReason, "Apply",
			"Replaced %s: the finished task changed", job)
	}
	if result != nil {
		reportUnknownFields(a.recorder, a.obj, result.Unmanaged)
	}
	return result, err
}

// reportUnknownFields emits one Warning event for each object that names
// fields to leave alone which do not exist.
func reportUnknownFields(recorder events.EventRecorder, obj runtime.Object, objects []apply.Unmanaged) {
	var notes []string
	for _, o := range objects {
		if text := o.Unknown(); text != "" {
			notes = append(notes, text)
		}
	}
	// One event, because the recorder joins two of the same reason and keeps
	// the text of the first only.
	if len(notes) > 0 {
		recorder.Eventf(obj, nil, corev1.EventTypeWarning, status.UnmanagedFieldNotFoundReason, "Apply",
			"%s", status.EventNote(strings.Join(notes, "; ")))
	}
}

// appliedNote is the note of an Applied event: the counts, and the fields that
// were left alone and differ from the render.
func appliedNote(result *apply.ApplyResult) string {
	notes := []string{fmt.Sprintf("Applied %d resources (%d created, %d updated, %d unchanged)",
		result.Created+result.Updated+result.Unchanged, result.Created, result.Updated, result.Unchanged)}
	for _, o := range result.Unmanaged {
		if left := o.Left(); left != "" {
			notes = append(notes, left)
		}
	}
	return status.EventNote(strings.Join(notes, "; "))
}

// recordedApplyReader is reader while an apply is recorded as under way, and
// nil otherwise: a refusal before the record leaves the inventory as it is
// (dropAbsent does nothing without a reader).
func recordedApplyReader(startedAt *metav1.Time, reader client.Reader) client.Reader {
	if startedAt == nil {
		return nil
	}
	return reader
}

// reportDiskRefusal marks obj as refused because a new version would leave its
// data behind, and returns the message. The Warning event is written when
// Ready did not carry the reason when the reconcile started.
func reportDiskRefusal(
	recorder events.EventRecorder, obj conditions.Setter, refusal *apply.DiskRefusalError, before []metav1.Condition,
) string {
	msg := refusal.Within(releasesv1alpha1.MaxConditionMessage)
	if !readyAlreadyStalledWith(before, status.DiskRefusedReason) {
		recorder.Eventf(obj, nil, corev1.EventTypeWarning, status.DiskRefusedReason, "Apply",
			"%s", refusal.Within(status.EventNoteLimit))
	}
	status.MarkNotReady(obj, status.DiskRefusedReason, "%s", msg)
	return msg
}

// applyFailure is the reason and message of a failed apply.
func applyFailure(err error) (reason, message string) {
	if note, kept := claimConflictNote(err); kept {
		return status.ClaimConflictReason, note
	}
	return status.ApplyFailedReason, err.Error()
}
