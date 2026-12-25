package reconcile

import (
	"context"
	"slices"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	apimeta "k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"sigs.k8s.io/controller-runtime/pkg/client"
	logf "sigs.k8s.io/controller-runtime/pkg/log"

	"github.com/open-platform-model/library/opm/k8s/labels"

	releasesv1alpha1 "github.com/open-platform-model/opm-controller/api/v1alpha1"
)

// lastApply is what the status says about the last apply, for
// [lastApply.unfinished].
type lastApply struct {
	startedAt                       *metav1.Time
	counters                        *releasesv1alpha1.FailureCounters
	attemptedRender, lastGoodRender string
}

func lastApplyOfInstance(s *releasesv1alpha1.ModuleInstanceStatus) lastApply {
	return lastApply{s.ApplyStartedAt, s.FailureCounters, s.LastAttemptedRenderDigest, s.LastAppliedRenderDigest}
}

func lastApplyOfPackage(s *releasesv1alpha1.ModulePackageStatus) lastApply {
	return lastApply{s.ApplyStartedAt, s.FailureCounters, s.LastAttemptedRenderDigest, s.LastAppliedRenderDigest}
}

// unfinished reports whether the cluster may not hold the last successful
// render, so that no reconcile may be a NoOp: an apply started and did not
// succeed. A status written by a controller without status.applyStartedAt says
// so by a failed apply or prune of another render that no later success reset.
func (l lastApply) unfinished() bool {
	if l.startedAt != nil {
		return true
	}
	return l.counters != nil && (l.counters.Apply > 0 || l.counters.Prune > 0) &&
		l.attemptedRender != l.lastGoodRender
}

// keepsNoOp reports whether a reconcile that is otherwise a NoOp stays one.
func (l lastApply) keepsNoOp(isNoOp bool) bool {
	return isNoOp && !l.unfinished()
}

// recordApply prepares the status for an apply of render, before its first
// write: the inventory becomes the union of what it lists and what is about to
// be written, so that a delete or a prune finds every object also when the
// apply ends halfway. With full, the apply writes the whole render and the
// status is marked as having an unfinished apply until it succeeds. It reports
// whether the status changed and has to be stored.
func recordApply(
	inv **releasesv1alpha1.Inventory,
	startedAt **metav1.Time,
	render []releasesv1alpha1.InventoryEntry,
	full bool,
) bool {
	changed := false
	if full && *startedAt == nil {
		now := metav1.Now()
		*startedAt = &now
		changed = true
	}
	var previous []releasesv1alpha1.InventoryEntry
	revision := int64(0)
	if *inv != nil {
		previous, revision = (*inv).Entries, (*inv).Revision
	}
	added := staleEntries(render, previous)
	if len(added) == 0 {
		return changed
	}
	setEntries(inv, revision, append(slices.Clone(previous), added...))
	return true
}

func setEntries(inv **releasesv1alpha1.Inventory, revision int64, entries []releasesv1alpha1.InventoryEntry) {
	*inv = &releasesv1alpha1.Inventory{
		Revision: revision,
		Digest:   inventoryDigestOf(entries),
		Count:    int64(len(entries)),
		Entries:  entries,
	}
}

// dropAbsent removes from the inventory, after a failed apply or prune, the
// entries of objects that a read shows do not exist. Only a clear answer
// removes one: NotFound, or a kind the API server does not serve. An entry
// that cannot be read stays. Of the entries the attempt added to before, one
// whose object no OPM runtime manages is removed too: the attempt did not
// create it.
func dropAbsent(
	ctx context.Context,
	reader client.Reader,
	inv **releasesv1alpha1.Inventory,
	before []releasesv1alpha1.InventoryEntry,
) {
	if reader == nil || *inv == nil {
		return
	}
	kept := make([]releasesv1alpha1.InventoryEntry, 0, len((*inv).Entries))
	added := staleEntries((*inv).Entries, before)
	for _, e := range (*inv).Entries {
		live := &unstructured.Unstructured{}
		live.SetGroupVersionKind(schema.GroupVersionKind{Group: e.Group, Version: e.Version, Kind: e.Kind})
		err := reader.Get(ctx, client.ObjectKey{Namespace: e.Namespace, Name: e.Name}, live)
		if apierrors.IsNotFound(err) || apimeta.IsNoMatchError(err) {
			continue
		}
		if err == nil && slices.Contains(added, e) && !labels.IsOPMManagedBy(live.GetLabels()[labels.ManagedBy]) {
			continue
		}
		kept = append(kept, e)
	}
	if len(kept) == len((*inv).Entries) {
		return
	}
	logf.FromContext(ctx).Info("Removing objects that the unfinished apply did not create from the inventory",
		"objects", len((*inv).Entries)-len(kept))
	if len(kept) == 0 && (*inv).Revision == 0 {
		*inv = nil
		return
	}
	setEntries(inv, (*inv).Revision, kept)
}
