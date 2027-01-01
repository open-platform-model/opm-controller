package reconcile

import (
	"errors"
	"fmt"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	k8sinventory "github.com/open-platform-model/library/opm/k8s/inventory"
	"github.com/open-platform-model/library/opm/k8s/object"

	releasesv1alpha1 "github.com/open-platform-model/opm-controller/api/v1alpha1"
	"github.com/open-platform-model/opm-controller/internal/inventory"
	"github.com/open-platform-model/opm-controller/internal/render"
	"github.com/open-platform-model/opm-controller/internal/status"
)

// convertedRender is a render with its JSON objects read: the render
// digest, the unstructured copies every later phase applies, the inventory
// entries of the full rendered set, and the result with its Resources
// dropped (the plain data on it stays readable).
type convertedRender struct {
	result    *render.RenderResult
	digest    string
	resources []*unstructured.Unstructured
	// entries holds one inventory entry per exported object, in export
	// order, built before any resource is withheld from the apply list, so
	// a withheld resource stays in the inventory.
	entries []releasesv1alpha1.InventoryEntry
	// tasks holds the record of each rendered Job.
	tasks []releasesv1alpha1.TaskRecord
}

// converted is the render as the reconcile that made it had it.
func (k *keptRender) converted() *convertedRender {
	return &convertedRender{
		result: &render.RenderResult{ModuleVersion: k.version, ModulePath: k.path},
		digest: k.digest, resources: deepCopies(k.resources), entries: k.entries, tasks: k.tasks,
	}
}

// conversionError is a failure to convert a rendered set. reason is the
// condition reason the caller marks the object Stalled with.
type conversionError struct {
	reason string
	step   string
	err    error
}

func (e *conversionError) Error() string { return e.step + ": " + e.err.Error() }
func (e *conversionError) Unwrap() error { return e.err }

// convertRender reads each rendered object once through the library's
// object.Export and drops result.Resources as soon as the read returns (and
// on every failure exit). The result holds the JSON the kernel made when it
// rendered, and no CUE value, so this read only decodes. The caller runs it
// inside its render slot, so the slot covers the conversion, and the JSON of
// the render does not live through apply. Everything else reads that data
// only: the render digest hashes the JSON bytes, the unstructured copies for
// apply are the objects decoded from them, and the inventory entries are
// built from those objects. This is the only read of a rendered object.
//
// A failure is reported by this conversion: JSON that will not decode to an
// object is an apply failure. An output that CUE cannot export to JSON never
// gets here: the kernel's render reports it.
func convertRender(result *render.RenderResult) (*convertedRender, error) {
	defer func() { result.Resources = nil }()
	exported, err := object.Export(result.Resources)
	result.Resources = nil
	if err != nil {
		return nil, exportFailure(err)
	}
	resources := make([]*unstructured.Unstructured, len(exported))
	entries := make([]releasesv1alpha1.InventoryEntry, len(exported))
	for i := range exported {
		resources[i] = exported[i].Object
		entries[i] = entryOf(exported[i].Object)
	}
	digest, err := k8sinventory.RenderDigest(exported)
	if err != nil {
		return nil, renderDigestFailure(err)
	}
	tasks, err := tasksOf(exported)
	if err != nil {
		return nil, renderDigestFailure(err)
	}
	return &convertedRender{
		tasks:     tasks,
		result:    result,
		digest:    digest,
		resources: resources,
		entries:   entries,
	}, nil
}

// entryOf is the inventory entry of obj.
func entryOf(obj *unstructured.Unstructured) releasesv1alpha1.InventoryEntry {
	return inventory.FromEntry(k8sinventory.NewEntry(obj))
}

// renderDigestFailure maps a failure of the library's RenderDigest to its
// conversion error: a render failure at the step "computing render digest". It
// cannot fire after a successful object.Export, which returns only objects
// it decoded from that JSON, but it is handled rather than ignored.
func renderDigestFailure(err error) *conversionError {
	return &conversionError{reason: status.RenderFailedReason, step: "computing render digest", err: err}
}

// staleEntries is the library's component-blind stale set (enhancement 0012) over
// the API entries: every previous entry no current entry names the same
// object as, in previous order, never nil.
func staleEntries(previous, current []releasesv1alpha1.InventoryEntry) []releasesv1alpha1.InventoryEntry {
	return inventory.FromEntries(k8sinventory.StaleSet(inventory.ToEntries(previous), inventory.ToEntries(current)))
}

// inventoryDigestOf is the library's inventory digest (enhancement 0012) of the API
// entries: a canonical field-by-field encoding, independent of entry order
// and of the CRD type's JSON tags.
func inventoryDigestOf(entries []releasesv1alpha1.InventoryEntry) string {
	return k8sinventory.Digest(inventory.ToEntries(entries))
}

// exportFailure maps an object.Export failure to its conversion error: every
// *object.ExportError is an apply failure that names the component and the
// transformer; any other error stays a render failure.
func exportFailure(err error) *conversionError {
	exportErr, ok := errors.AsType[*object.ExportError](err)
	if !ok {
		return &conversionError{reason: status.RenderFailedReason, step: "computing render digest", err: err}
	}
	err = fmt.Errorf("converting the object of component %q, transformer %q to unstructured: %w",
		exportErr.Component, exportErr.Transformer, exportErr.Err)
	return &conversionError{reason: status.ApplyFailedReason, step: "converting resources", err: err}
}
