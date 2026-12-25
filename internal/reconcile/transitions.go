package reconcile

import (
	"context"
	"slices"
	"strings"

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

	// identities are the instance's own.
	identities []string
	// inventory is what the status listed before this apply, and takenIn what
	// this apply brings under the instance.
	inventory []releasesv1alpha1.InventoryEntry
	takenIn   []*unstructured.Unstructured
	// rendered and recorded are the task records of the render and of the
	// status; sameRender says the whole render is the one last applied.
	rendered, recorded []releasesv1alpha1.TaskRecord
	sameRender         bool
}

// preflight asks the API server about every object of resources before the
// first write of the apply.
func (a applyContext) preflight(
	ctx context.Context, resources []*unstructured.Unstructured, force bool,
) (*apply.Plan, error) {
	return apply.Preflight(ctx, a.reader, a.client, apply.PreflightInput{
		Resources:     resources,
		Force:         force,
		Own:           a.own,
		UnchangedTask: a.unchangedTask,
	})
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

// unchangedTask reports what the record says about a rendered Job
// (spentTasks reads it the same way).
func (a applyContext) unchangedTask(obj *unstructured.Unstructured) (unchanged, known bool) {
	now, rendered := taskIn(a.rendered, obj.GetNamespace(), obj.GetName())
	was, recorded := taskIn(a.recorded, obj.GetNamespace(), obj.GetName())
	if recorded && rendered {
		return was.Digest == now.Digest, true
	}
	return a.sameRender, a.sameRender
}

// execute runs what has to happen between the record of an apply and the
// apply itself, and reports each thing done.
func (a applyContext) execute(ctx context.Context, plan *apply.Plan) error {
	done, err := plan.Execute(ctx, a.reader, a.client)
	for _, removed := range done.Removed {
		a.recorder.Eventf(a.obj, nil, corev1.EventTypeNormal, status.SecretKeysRemovedReason, "Apply",
			"Removed key(s) %s from %s: the module no longer renders them", strings.Join(removed.Keys, ", "), removed.Secret)
	}
	for _, job := range done.Replaced {
		a.recorder.Eventf(a.obj, nil, corev1.EventTypeNormal, status.TaskReplacedReason, "Apply",
			"Replaced %s: the finished task changed", job)
	}
	return err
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
