package reconcile

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"

	apiequality "k8s.io/apimachinery/pkg/api/equality"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/util/retry"
	"sigs.k8s.io/controller-runtime/pkg/client"
	logf "sigs.k8s.io/controller-runtime/pkg/log"

	"github.com/fluxcd/pkg/runtime/conditions"

	"github.com/open-platform-model/library/opm/k8s/revisions"

	releasesv1alpha1 "github.com/open-platform-model/opm-controller/api/v1alpha1"
	"github.com/open-platform-model/opm-controller/internal/status"
)

// defaultRevisionLimit is how many versions of an instance its record
// remembers without spec.revisionHistoryLimit.
const defaultRevisionLimit = 10

// rememberVersion notes in status.revisions the version that runs, and that it
// is healthy when the condition says so. It notes nothing when the last apply
// that succeeded was not of the version in spec. A list that is turned off is
// removed in any case.
//
// The list has a request of its own: the patch of the status is a merge patch,
// which drops each null of the values. For the same reason mi keeps the list as
// it was read, so that the patch of the status never holds it. Call this before
// that patch, so that a version is in the list when it is reported as applied.
//
// A list that cannot be written changes nothing for the reconcile, and the next
// one tries again. The log has only the reason: the API server can quote a value
// in its message.
func rememberVersion(ctx context.Context, params *ModuleInstanceParams, mi *releasesv1alpha1.ModuleInstance) {
	version := runningVersion(mi)
	healthy := conditions.IsTrue(mi, status.HealthyCondition)
	now := metav1.Now()
	if !changesRevisions(mi, withVersion(mi, version, healthy, now)) {
		return
	}

	log := logf.FromContext(ctx)
	reader := managerReader(params.APIReader, params.Client)
	err := retry.RetryOnConflict(retry.DefaultBackoff, func() error {
		var live releasesv1alpha1.ModuleInstance
		if err := reader.Get(ctx, client.ObjectKeyFromObject(mi), &live); err != nil {
			return client.IgnoreNotFound(err)
		}
		// Another object of that name, or one that the CLI looks after by now.
		if live.UID != mi.UID || live.Spec.Owner == releasesv1alpha1.OwnerCLI {
			return nil
		}
		list := withVersion(&live, version, healthy, now)
		if !changesRevisions(&live, list) {
			return nil
		}
		return writeRevisions(ctx, params.Client, &live, list)
	})
	if err != nil {
		log.Info("The version is not in the list of the instance yet, the next reconcile tries again",
			"reason", string(apierrors.ReasonForError(err)))
	}
}

// runningVersion is the version in spec, when the last apply that succeeded was
// of that version, and nil else.
func runningVersion(mi *releasesv1alpha1.ModuleInstance) *revisions.Revision {
	s := &mi.Status
	if s.LastAppliedAt == nil || s.LastAppliedRenderDigest == "" ||
		s.LastAppliedSourceDigest != status.ModuleSourceDigest(mi.Spec.Module.Path, mi.Spec.Module.Version) ||
		s.LastAppliedConfigDigest != status.ConfigDigest(mi.Spec.Values) {
		return nil
	}
	// What is no number names no version.
	from, _ := strconv.ParseInt(mi.Annotations[releasesv1alpha1.AnnotationRestoredFrom], 10, 64) //nolint:errcheck // see above
	return &revisions.Revision{
		ModulePath:    mi.Spec.Module.Path,
		ModuleVersion: mi.Spec.Module.Version,
		Values:        rawJSON(mi.Spec.Values),
		AppliedAt:     s.LastAppliedAt.Time,
		RenderDigest:  s.LastAppliedRenderDigest,
		RestoredFrom:  from,
		Restore:       revisions.Exact,
	}
}

// withVersion is the list of mi after version was applied. Without a version it
// is the list as it is, or none when it is turned off.
func withVersion(
	mi *releasesv1alpha1.ModuleInstance, version *revisions.Revision, healthy bool, now metav1.Time,
) []releasesv1alpha1.Revision {
	limit := defaultRevisionLimit
	if mi.Spec.RevisionHistoryLimit != nil {
		limit = int(*mi.Spec.RevisionHistoryLimit)
	}
	switch {
	case limit <= 0:
		return nil
	case version == nil:
		return mi.Status.Revisions
	}
	next := *version
	list := make([]revisions.Revision, 0, len(mi.Status.Revisions)+1)
	known := false
	for i := range mi.Status.Revisions {
		list = append(list, revisionFromRecord(&mi.Status.Revisions[i]))
		known = known || list[i].Number == next.RestoredFrom && revisions.SameVersion(list[i], next)
	}
	// An annotation that is left over from an earlier way back.
	if !known {
		next.RestoredFrom = 0
	}
	list = revisions.Add(list, next, limit)
	if healthy {
		list = revisions.MarkHealthy(list, now.Time)
	}
	out := make([]releasesv1alpha1.Revision, 0, len(list))
	for i := range list {
		out = append(out, revisionToRecord(&list[i]))
	}
	return out
}

// changesRevisions reports that list is not the one that mi has.
func changesRevisions(mi *releasesv1alpha1.ModuleInstance, list []releasesv1alpha1.Revision) bool {
	return !apiequality.Semantic.DeepEqual(mi.Status.Revisions, list)
}

// writeRevisions replaces the list of live, unless that changed since it was
// read: then the API server answers with a conflict. A definition without the
// field drops the list without an error.
func writeRevisions(
	ctx context.Context, c client.Client, live *releasesv1alpha1.ModuleInstance, list []releasesv1alpha1.Revision,
) error {
	change := map[string]any{"op": "add", "path": "/status/revisions", "value": list}
	switch {
	case len(list) == 0:
		change = map[string]any{"op": "remove", "path": "/status/revisions"}
	case apiequality.Semantic.DeepEqual(live.Status, releasesv1alpha1.ModuleInstanceStatus{}):
		// Without a status there is nothing that the list could be added to.
		change = map[string]any{"op": "add", "path": "/status", "value": map[string]any{"revisions": list}}
	}
	data, err := json.Marshal([]map[string]any{
		{"op": "replace", "path": "/metadata/resourceVersion", "value": live.ResourceVersion}, change,
	})
	if err != nil {
		return fmt.Errorf("marshaling the list: %w", err)
	}
	return c.Status().Patch(ctx, live, client.RawPatch(types.JSONPatchType, data))
}

// rawJSON is the JSON of values, nil when there are none.
func rawJSON(values *releasesv1alpha1.RawValues) json.RawMessage {
	if values == nil || len(values.Raw) == 0 || string(values.Raw) == "null" {
		return nil
	}
	return json.RawMessage(values.Raw)
}

func revisionFromRecord(r *releasesv1alpha1.Revision) revisions.Revision {
	out := revisions.Revision{
		Number:        r.Revision,
		ModulePath:    r.Module.Path,
		ModuleVersion: r.Module.Version,
		Values:        rawJSON(r.Values),
		AppliedAt:     r.AppliedAt.Time,
		RenderDigest:  r.RenderDigest,
		RestoredFrom:  r.RestoredFrom,
		Restore:       revisions.Restore(r.Restore),
		PackageFields: r.PackageFields,
	}
	if r.HealthyAt != nil {
		out.HealthyAt = r.HealthyAt.Time
	}
	for _, c := range r.Catalogs {
		out.Catalogs = append(out.Catalogs, revisions.Catalog{Path: c.Path, Version: c.Version})
	}
	return out
}

func revisionToRecord(r *revisions.Revision) releasesv1alpha1.Revision {
	out := releasesv1alpha1.Revision{
		Revision:      r.Number,
		Module:        releasesv1alpha1.ModuleReference{Path: r.ModulePath, Version: r.ModuleVersion},
		AppliedAt:     metav1.NewTime(r.AppliedAt),
		RenderDigest:  r.RenderDigest,
		RestoredFrom:  r.RestoredFrom,
		Restore:       releasesv1alpha1.RestoreCheck(r.Restore),
		PackageFields: r.PackageFields,
	}
	if len(r.Values) > 0 {
		out.Values = &releasesv1alpha1.RawValues{}
		out.Values.Raw = r.Values
	}
	if !r.HealthyAt.IsZero() {
		at := metav1.NewTime(r.HealthyAt)
		out.HealthyAt = &at
	}
	for _, c := range r.Catalogs {
		out.Catalogs = append(out.Catalogs, releasesv1alpha1.CatalogReference{Path: c.Path, Version: c.Version})
	}
	return out
}
