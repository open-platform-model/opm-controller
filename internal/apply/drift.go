package apply

import (
	"context"
	"fmt"
	"strings"

	fluxssa "github.com/fluxcd/pkg/ssa"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"
	logf "sigs.k8s.io/controller-runtime/pkg/log"

	"github.com/open-platform-model/library/opm/k8s/fieldowner"
	"github.com/open-platform-model/library/opm/k8s/health"
)

// DriftedResource identifies a single resource that has drifted from desired state.
type DriftedResource struct {
	Group     string
	Kind      string
	Namespace string
	Name      string

	// Fields are the fields that differ from the render. Empty when they
	// cannot be told.
	Fields []ChangedField

	// UID and ResourceVersion are those of the object that was compared.
	UID             types.UID
	ResourceVersion string
}

// ChangedField is a field that differs from the render. It never holds a
// value, because that can be a password.
type ChangedField struct {
	// Field is the path as Kubernetes prints it in a conflict, such as
	// .spec.replicas.
	Field string
	// Manager is the program that changed it, empty when Kubernetes records
	// nobody.
	Manager string
	// Added says that the render does not set the field.
	Added bool
}

// String names the resource as `Kind namespace/name`, without the namespace
// for a cluster-scoped one.
func (r DriftedResource) String() string {
	if r.Namespace == "" {
		return r.Kind + " " + r.Name
	}
	return r.Kind + " " + r.Namespace + "/" + r.Name
}

// Names lists the drifted resources in the order they were compared, each with
// the fields that differ.
func (r *DriftResult) Names() []string {
	names := make([]string, len(r.Resources))
	for i, resource := range r.Resources {
		names[i] = resource.String()
		if changes := resource.Changes(); changes != "" {
			names[i] += " (" + changes + ")"
		}
	}
	return names
}

// DriftResult holds the outcome of drift detection across a resource set.
type DriftResult struct {
	// Unchangeable are the Jobs whose live copy cannot take the render.
	Unchangeable []*unstructured.Unstructured

	// Drifted is true if any resource has drifted from desired state.
	Drifted bool

	// Resources lists the resources that have drifted.
	Resources []DriftedResource

	// Missing lists the given resources that do not exist on the cluster:
	// the dry-run would create them. A missing resource is not drift; the
	// caller decides whether to create it again.
	Missing []*unstructured.Unstructured
}

// DetectDrift performs SSA dry-run diffs for each resource and returns which
// resources have drifted from desired state. Uses Flux's ResourceManager.Diff
// which performs a server-side apply dry-run and compares the result.
//
// A resource is considered drifted when the dry-run result differs from the
// desired state (Flux returns ConfiguredAction). Resources that don't exist
// yet (CreatedAction) are not considered drifted and are returned in Missing;
// unchanged resources are neither.
//
// A resource whose dry run the API server refuses because another program
// holds a list entry that the render does not have is drifted too, whichever
// program it is (heldByAnother). Nothing is taken here.
//
// The identity is the one of rm's client. DetectDrift sends no read of its
// own before the diff, only after such a refusal and to name the fields of a
// drifted object: the caller hands it objects the apply guard (Guard) read
// through the same identity. Flux's Diff reads each object and drops the error
// of that read, so an identity that may patch but not get would be given a
// verdict against an object it never saw; the guard's read is what fails for
// such an identity, before DetectDrift is called.
//
// Returns an error only when the dry-run API call itself fails for another
// reason.
// Drift detection results are not errors — drift is an expected operational signal.
func DetectDrift(
	ctx context.Context,
	rm *fluxssa.ResourceManager,
	resources []*unstructured.Unstructured,
) (*DriftResult, error) {
	log := logf.FromContext(ctx)
	result := &DriftResult{}
	opts := fluxssa.DefaultDiffOptions()

	for _, resource := range resources {
		entry, _, _, err := rm.Diff(ctx, resource, opts)
		// A Job whose live copy cannot take the render is left to the apply,
		// which leaves it, replaces it or refuses it (Preflight). It must
		// not end the check of every other object.
		if err != nil && isJob(resource) && strings.Contains(err.Error(), "field is immutable") {
			result.Unchangeable = append(result.Unchangeable, resource)
			continue
		}
		if live, held := heldByAnother(ctx, rm.Client(), resource, err); len(held) > 0 {
			result.Resources = append(result.Resources, driftedResource(live, changedOf(held)))
			log.V(1).Info("Drift detected, the dry run was refused for a list entry of another program", "kind",
				resource.GetKind(), "namespace", resource.GetNamespace(), "name", resource.GetName(), "refusal", err.Error())
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("dry-run diff for %s/%s %s: %w",
				resource.GetNamespace(), resource.GetName(), resource.GetKind(), err)
		}

		if entry.Action == fluxssa.CreatedAction {
			result.Missing = append(result.Missing, resource)
			continue
		}

		if entry.Action == fluxssa.ConfiguredAction {
			live, fields, err := changedFields(ctx, rm.Client(), resource)
			if err != nil {
				log.V(1).Info("Could not tell the fields that differ",
					"kind", resource.GetKind(), "namespace", resource.GetNamespace(), "name", resource.GetName(), "reason", err.Error())
			}
			if live == nil {
				live = resource
			}
			result.Resources = append(result.Resources, driftedResource(live, fields))
			log.V(1).Info("Drift detected",
				"kind", resource.GetKind(), "namespace", resource.GetNamespace(), "name", resource.GetName())
		}
	}

	result.Drifted = len(result.Resources) > 0
	return result, nil
}

// DetectEdits is DetectDrift that also finds what kubectl added.
func DetectEdits(
	ctx context.Context,
	rm *fluxssa.ResourceManager,
	resources []*unstructured.Unstructured,
) (*DriftResult, error) {
	return DetectDrift(ctx, rm, resources)
}

func driftedResource(obj *unstructured.Unstructured, fields []ChangedField) DriftedResource {
	gvk := obj.GroupVersionKind()
	return DriftedResource{
		Group:     gvk.Group,
		Kind:      gvk.Kind,
		Namespace: obj.GetNamespace(),
		Name:      obj.GetName(),
		Fields:    fields,

		UID:             obj.GetUID(),
		ResourceVersion: obj.GetResourceVersion(),
	}
}

// heldByAnother returns the list entries of other programs for which the API
// server refused the dry run of obj, and the live object that holds them. It
// reads that one, because the diff returns none with an error. When the read
// fails it returns nothing, and the refusal stays a failure.
func heldByAnother(
	ctx context.Context, reader client.Reader, obj *unstructured.Unstructured, refusal error,
) (*unstructured.Unstructured, []fieldowner.TakenField) {
	if refusal == nil {
		return nil, nil
	}
	live, err := readLive(ctx, reader, obj)
	if err != nil {
		return nil, nil
	}
	move, _ := takeoverFrom(live, obj, refusal, func(string) bool { return true })
	return live, move.Fields
}

// Restorable returns the missing resources that a reconcile with unchanged
// digests creates again. A Job whose spec sets ttlSecondsAfterFinished is
// left out: the cluster deletes it after it finished, so its absence is the
// expected state, and creating it again would run it again. Expired returns
// the ones left out.
func Restorable(missing []*unstructured.Unstructured) []*unstructured.Unstructured {
	var out []*unstructured.Unstructured
	for _, obj := range missing {
		if health.ExpiresAfterFinish(obj) {
			continue
		}
		out = append(out, obj)
	}
	return out
}

// Expired returns the missing resources that Restorable leaves out: the Jobs
// that set ttlSecondsAfterFinished. With unchanged digests such a Job counts
// as finished and removed by the cluster. Nothing records that it completed,
// so a Job deleted by hand before it ran is returned too.
func Expired(missing []*unstructured.Unstructured) []*unstructured.Unstructured {
	var out []*unstructured.Unstructured
	for _, obj := range missing {
		if health.ExpiresAfterFinish(obj) {
			out = append(out, obj)
		}
	}
	return out
}
