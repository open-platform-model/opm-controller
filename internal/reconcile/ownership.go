package reconcile

import (
	"context"
	"errors"
	"fmt"
	"time"

	corev1 "k8s.io/api/core/v1"
	apimeta "k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/tools/events"
	"sigs.k8s.io/controller-runtime/pkg/client"
	logf "sigs.k8s.io/controller-runtime/pkg/log"

	"github.com/fluxcd/pkg/runtime/conditions"

	releasesv1alpha1 "github.com/open-platform-model/opm-controller/api/v1alpha1"
	"github.com/open-platform-model/opm-controller/internal/apply"
	"github.com/open-platform-model/opm-controller/internal/status"
)

// readySucceeded is the message of Ready=True after a reconcile that ended
// well. status.ReadyMessage adds the count of let-go objects to it.
const readySucceeded = "Reconciliation succeeded"

// guardedApply is what the apply guard means for one reconcile that renders.
type guardedApply struct {
	// err is the guard's failure: a read that failed, or no identity to ask
	// with. No verdict was reached, so nothing may be written.
	err error

	// allowed is the apply list from the guard on: what the verdict allows.
	// It is the list as handed in when the guard did not run or failed.
	allowed []*unstructured.Unstructured

	// takenIn are the allowed objects that exist outside the inventory, and
	// pins names them with the UID that was read.
	takenIn []*unstructured.Unstructured
	pins    []apply.Pin

	// otherRuntime are the allowed objects of the inventory whose live
	// managed-by label names another OPM runtime and has to be updated
	// (apply.GuardResult).
	otherRuntime []*unstructured.Unstructured

	// notTakenOver says that the controller never applied the app that the
	// cli gave it (apply.GuardResult).
	notTakenOver bool

	// unmanaged are the allowed objects that name fields to leave alone.
	unmanaged []apply.Unmanaged

	// missing are the allowed objects that do not exist.
	missing []*unstructured.Unstructured

	// letGo are the objects another instance adopted; refused are the ones
	// that refuse a reconcile that would write them.
	letGo, refused []apply.Judged

	// adopted is the number the Ready message states: len(letGo), or the
	// number stated before when the guard reached no verdict.
	adopted int
}

// guardApply runs the apply guard over applyList (enhancement 0012): one live read
// per object through reader, the reader of the identity that applies, and the
// library's apply verdict with identity. identity is the instance's own (the
// render's, or the recorded one): never the earlier identity of an unsettled
// change, which another record can render, and never the list a prune judges
// with.
//
// unfinished is [apply.GuardInput.Unfinished].
//
// identityErr is the error of building the client that applies. When it is
// set there is no reader and no guard runs: the caller reports the error and
// writes nothing.
func guardApply(
	ctx context.Context,
	identityErr error,
	reader client.Reader,
	applyList []*unstructured.Unstructured,
	inventory []releasesv1alpha1.InventoryEntry,
	identity string,
	adoptedAtStart int,
	unfinished bool,
	own []string,
) guardedApply {
	unjudged := guardedApply{allowed: applyList, adopted: adoptedAtStart}
	if identityErr != nil {
		return unjudged
	}
	result, err := apply.Guard(ctx, reader, apply.GuardInput{
		Resources: applyList, Inventory: inventory, Identity: identity, Unfinished: unfinished, Own: own,
	})
	if err != nil {
		unjudged.err = err
		return unjudged
	}
	if len(result.LetGo) > 0 {
		logf.FromContext(ctx).Info("Rendered objects are adopted by another instance and are not applied",
			"objects", len(result.LetGo), "messages", judgedMessages(result.LetGo))
	}
	return guardedApply{
		allowed: result.Allowed,
		takenIn: result.TakenIn,
		missing: result.Missing,
		pins:    result.Pins,
		letGo:   result.LetGo,
		refused: result.Refused,
		adopted: len(result.LetGo),

		otherRuntime: result.OtherRuntime,
		notTakenOver: result.NotTakenOver,
		unmanaged:    result.Unmanaged,
	}
}

// forbiddenConfirmAfter is how long a drift check must have been refused
// before the refusal ends the Ready=True of an object. An authorizer that
// refuses for a moment changes nothing.
const forbiddenConfirmAfter = 30 * time.Second

// forbiddenConfirmed reports whether a Forbidden read of the object's own
// objects, on a reconcile that writes nothing, ends Ready: at once when Ready
// was not True, and otherwise only when the drift check was refused before and
// for forbiddenConfirmAfter. conditionsAtStart are the conditions as the last
// attempt left them.
func forbiddenConfirmed(conditionsAtStart []metav1.Condition, now time.Time) bool {
	if !apimeta.IsStatusConditionTrue(conditionsAtStart, status.ReadyCondition) {
		return true
	}
	drift := apimeta.FindStatusCondition(conditionsAtStart, status.DriftedCondition)
	return drift != nil && drift.Reason == status.DriftCheckForbiddenReason &&
		now.Sub(drift.LastTransitionTime.Time) >= forbiddenConfirmAfter
}

// unreadableNote says who may not read the objects and what to do.
func unreadableNote(serviceAccount string, err error) string {
	if serviceAccount == "" {
		return fmt.Sprintf("the controller may not read the objects of this instance: set spec.serviceAccountName "+
			"to a ServiceAccount of this namespace that may manage them (%v)", err)
	}
	return fmt.Sprintf("ServiceAccount %q may not read the objects of this instance: give it the rights to "+
		"manage them, or set spec.serviceAccountName to one that has them (%v)", serviceAccount, err)
}

// comparesEach reports whether Undo and Report compare each object for itself:
// with unchanged digests, and not for an app that is not taken over yet. What
// follows there is an apply of the whole render, or none.
func (g guardedApply) comparesEach(digestsUnchanged bool) bool {
	return digestsUnchanged && !g.notTakenOver
}

// provenInputs returns the render inputs to record. An app that is not taken
// over, and could not be compared, was not proven to hold its render. The empty
// key removes what is recorded, also from before the cli had the app, so that
// the next reconcile renders again.
func (g guardedApply) provenInputs(rendered *status.RenderInputKey, driftErr error) *status.RenderInputKey {
	if g.notTakenOver && driftErr != nil {
		return &status.RenderInputKey{}
	}
	return rendered
}

// notTakenOverNote says what the API server refused to an app that the cli
// gave to the controller. Of an object that is not valid it names the fields
// only, because the answer can quote a value.
func notTakenOverNote(refused error) string {
	what := refused.Error()
	if compared, ok := errors.AsType[*apply.CompareError](refused); ok && len(apply.RefusedFields(refused)) > 0 {
		what = compared.Object + becauseOf(refused)
	}
	return "the cli gave this instance to the controller, but the cluster refuses the changes of the controller, " +
		"so the objects are as the cli left them. Remove what refuses, or set spec.owner back to cli (" + what + ")"
}

// failsApply reports whether the guard's failure fails the reconcile as a
// failed apply: with changed digests the reconcile would write, and with no
// identity nothing can be judged at all. A failed read on unchanged digests
// does not: the reconcile writes nothing and reports a failed drift check.
func (g guardedApply) failsApply(digestsUnchanged bool) bool {
	return g.err != nil && (!digestsUnchanged || errors.Is(g.err, apply.ErrNoIdentity))
}

// changesInventory reports whether the verdict changes what the instance
// holds: an object to take in, or an inventoried object to let go.
func (g guardedApply) changesInventory() bool {
	if len(g.takenIn) > 0 {
		return true
	}
	for _, j := range g.letGo {
		if j.InInventory {
			return true
		}
	}
	return false
}

// updatesManagedBy reports whether a ModuleInstance reconcile with unchanged
// digests applies the rendered set to update the managed-by label: an object
// of the inventory still names another OPM runtime, as after a move of the
// instance from the cli to the controller. The render digest leaves the value
// of the label out, so the digests do not tell.
//
// After a failed drift detection it reports false: the missing set is
// unknown, and an apply of the rendered set could run an expired Job again.
// The next render decides.
func (g guardedApply) updatesManagedBy(driftFailed bool) bool {
	return len(g.otherRuntime) > 0 && !driftFailed
}

// refusedToWrite returns the refusals of the apply verdict that refuse this
// reconcile. A reconcile that applies the rendered set would write every
// rendered object, so each refusal counts. One that writes nothing over an
// object of the inventory (a no-op, or the restore of a ModuleInstance with
// unchanged digests) is refused only for an object that exists outside the
// inventory: one the instance renders and does not hold.
func refusedToWrite(refused []apply.Judged, keepsInventoried bool) []apply.Judged {
	if !keepsInventoried {
		return refused
	}
	var out []apply.Judged
	for _, j := range refused {
		if !j.InInventory {
			out = append(out, j)
		}
	}
	return out
}

// judgedMessages returns the library's message of each judged object.
func judgedMessages(judged []apply.Judged) []string {
	out := make([]string, 0, len(judged))
	for _, j := range judged {
		out = append(out, j.Message)
	}
	return out
}

// judgedObjects returns the rendered object of each judged one.
func judgedObjects(judged []apply.Judged) []*unstructured.Unstructured {
	out := make([]*unstructured.Unstructured, 0, len(judged))
	for _, j := range judged {
		out = append(out, j.Object)
	}
	return out
}

// withoutObjects returns list without the objects of drop, in order. Both
// hold objects of one render, so the pointers are compared.
func withoutObjects(list, drop []*unstructured.Unstructured) []*unstructured.Unstructured {
	if len(drop) == 0 {
		return list
	}
	dropped := make(map[*unstructured.Unstructured]struct{}, len(drop))
	for _, obj := range drop {
		dropped[obj] = struct{}{}
	}
	out := make([]*unstructured.Unstructured, 0, len(list))
	for _, obj := range list {
		if _, ok := dropped[obj]; !ok {
			out = append(out, obj)
		}
	}
	return out
}

// ownedObject is a ModuleInstance or a ModulePackage: what the ownership
// reports of a reconcile are written to.
type ownedObject interface {
	conditions.Setter
	runtime.Object
}

// refuseApply records a reconcile the apply verdict refused: Ready=False with
// reason ApplyRefused, not Stalled, and one Warning event. It returns the
// message, which carries the library's message of each refused object.
func refuseApply(
	ctx context.Context, reader client.Reader, recorder events.EventRecorder, obj ownedObject, refusing []apply.Judged,
) string {
	msg := status.ApplyRefusedNote(nameOwners(ctx, reader, ownerOf(obj), judgedMessages(refusing)))
	logf.FromContext(ctx).Info("The apply verdict refused the reconcile", "objects", len(refusing))
	recorder.Eventf(obj, nil, corev1.EventTypeWarning, status.ApplyRefusedReason, "Apply", "%s", msg)
	status.MarkNotReady(obj, status.ApplyRefusedReason, "%s", msg)
	return msg
}

// adoptedBefore returns the number of let-go objects the Ready condition
// stated when the reconcile started. It is zero unless Ready was True: a
// refused or failed reconcile replaced the message, so the success after it
// reports the let-go objects once more.
func adoptedBefore(conds []metav1.Condition) int {
	ready := apimeta.FindStatusCondition(conds, status.ReadyCondition)
	if ready == nil || ready.Status != metav1.ConditionTrue {
		return 0
	}
	return status.AdoptedElsewhereCount(ready.Message)
}

// reportAdoptedElsewhere emits the one AdoptedElsewhere event of a reconcile
// that ends Ready=True, when it let objects go and their number differs from
// the one the Ready message stated before. The Ready message carries the
// state between two events.
func reportAdoptedElsewhere(
	ctx context.Context, reader client.Reader, recorder events.EventRecorder, obj runtime.Object,
	letGo []apply.Judged, before int,
) {
	if len(letGo) == 0 || len(letGo) == before {
		return
	}
	recorder.Eventf(obj, nil, corev1.EventTypeWarning, status.AdoptedElsewhereReason, "Apply",
		"%s", status.AdoptedElsewhereNote(nameOwners(ctx, reader, ownerOf(obj), judgedMessages(letGo))))
}
