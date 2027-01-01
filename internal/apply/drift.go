package apply

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"

	fluxssa "github.com/fluxcd/pkg/ssa"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"
	logf "sigs.k8s.io/controller-runtime/pkg/log"

	"github.com/open-platform-model/library/opm/k8s/fieldowner"
	"github.com/open-platform-model/library/opm/k8s/health"
	"github.com/open-platform-model/library/opm/k8s/labels"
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

// LeaveOutHandover takes the managed-by label of the cli out of the result. In
// an app that the controller has not taken over yet, that label says who
// applied the objects, and nobody edited it. What else differs stays.
func (r *DriftResult) LeaveOutHandover() {
	label := ".metadata.labels." + labels.ManagedBy
	r.Resources = slices.DeleteFunc(r.Resources, func(d DriftedResource) bool {
		return len(d.Fields) == 1 && d.Fields[0].isHandover(label)
	})
	for i := range r.Resources {
		r.Resources[i].Fields = slices.DeleteFunc(r.Resources[i].Fields, func(f ChangedField) bool {
			return f.isHandover(label)
		})
	}
	r.Drifted = len(r.Resources) > 0
}

func (f ChangedField) isHandover(label string) bool {
	return f.Field == label && f.Manager == labels.ManagedByCLI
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
// Each resource is compared as an apply would send it (AsApplied), so a keep
// mark that a user set by hand over another value of the render is no drift.
//
// A resource whose dry run the API server refuses because another program
// holds a list entry that the render does not have is drifted too, whichever
// program it is (heldByAnother). Nothing is taken here.
//
// The identity is the one of rm's client. DetectDrift sends a read of its own
// after such a refusal, to name the fields of a drifted object, and before the
// diff only for an object whose render sets the keep annotation or names
// fields: the caller hands it objects the apply guard (Guard) read through the
// same identity. Flux's Diff reads each object and drops the error of that
// read, so an identity that may patch but not get would be given a verdict
// against an object it never saw; the guard's read is what fails for such an
// identity, before DetectDrift is called.
//
// A PersistentVolumeClaim that was made larger is compared with its live size
// (keepGrownClaim), and every object with its live value in the fields that it
// names to be left alone (keepUnmanaged).
//
// Returns an error only when the dry-run API call itself fails for another
// reason. The result then holds what was found in the other objects.
// Drift detection results are not errors — drift is an expected operational signal.
func DetectDrift(
	ctx context.Context,
	rm *fluxssa.ResourceManager,
	resources []*unstructured.Unstructured,
) (*DriftResult, error) {
	return detect(ctx, rm, resources, false)
}

// DetectEdits is DetectDrift that also finds what kubectl added (additionsTo).
func DetectEdits(
	ctx context.Context,
	rm *fluxssa.ResourceManager,
	resources []*unstructured.Unstructured,
) (*DriftResult, error) {
	return detect(ctx, rm, resources, true)
}

func detect(
	ctx context.Context, rm *fluxssa.ResourceManager, resources []*unstructured.Unstructured, withAdditions bool,
) (*DriftResult, error) {
	result := &DriftResult{}
	var first error
	failed := 0
	for _, resource := range resources {
		err := result.compare(ctx, rm, resource, withAdditions)
		if err == nil {
			continue
		}
		failed++
		// A refusal that stays is told before a failure that can pass.
		if first == nil || (RefusedForGood(err) && !RefusedForGood(first)) {
			first = err
		}
		if ctx.Err() != nil {
			break
		}
	}
	result.Drifted = len(result.Resources) > 0
	if failed > 1 {
		first = fmt.Errorf("%w (and %d more object(s))", first, failed-1)
	}
	return result, first
}

// compare adds what it finds out about one resource.
func (r *DriftResult) compare(
	ctx context.Context, rm *fluxssa.ResourceManager, resource *unstructured.Unstructured, withAdditions bool,
) error {
	log := logf.FromContext(ctx).WithValues(
		"kind", resource.GetKind(), "namespace", resource.GetNamespace(), "name", resource.GetName())
	marked, err := AsApplied(ctx, rm.Client(), resource)
	if err != nil {
		return fmt.Errorf("reading %s/%s %s: %w", resource.GetNamespace(), resource.GetName(), resource.GetKind(), err)
	}
	asked := keepGrownClaim(ctx, rm.Client(), marked)
	if namesFields(asked) {
		asked = keepFresh(ctx, rm.Client(), asked)
	}
	entry, live, _, err := rm.Diff(ctx, asked, fluxssa.DefaultDiffOptions())
	// Only the live object may name fields, and that matters only when the
	// render as it is changes something or is refused.
	if !namesFields(resource) && (err != nil || namesFields(live)) {
		if kept := keepFresh(ctx, rm.Client(), asked); kept != asked {
			asked = kept
			entry, _, _, err = rm.Diff(ctx, asked, fluxssa.DefaultDiffOptions())
		}
	}
	// A Job whose live copy cannot take the render is left to the apply,
	// which leaves it, replaces it or refuses it (Preflight). It must
	// not end the check of every other object.
	if err != nil && isJob(resource) && strings.Contains(err.Error(), "field is immutable") {
		r.Unchangeable = append(r.Unchangeable, resource)
		return nil
	}
	if live, held := heldByAnother(ctx, rm.Client(), asked, err); len(held) > 0 {
		fields := append(changedOf(held), changedBeside(ctx, rm.Client(), live, asked, held, withAdditions)...)
		r.Resources = append(r.Resources, driftedResource(live, fields))
		log.V(1).Info("Drift detected, the dry run was refused for a list entry of another program", "refusal", err.Error())
		return nil
	}
	if err != nil {
		return &CompareError{Object: driftedResource(resource, nil).String(), Err: err}
	}

	switch entry.Action {
	case fluxssa.CreatedAction:
		r.Missing = append(r.Missing, resource)
	case fluxssa.ConfiguredAction:
		live, fields, err := changedFields(ctx, rm.Client(), asked, withAdditions)
		if err != nil {
			log.V(1).Info("Could not tell the fields that differ", "reason", err.Error())
		}
		if live == nil {
			live = resource
		}
		r.Resources = append(r.Resources, driftedResource(live, fields))
		log.V(1).Info("Drift detected")
	default:
		if !withAdditions {
			return nil
		}
		// The diff compares only what the render sets.
		live, fields, err := onlyAdditions(ctx, rm.Client(), asked)
		if err != nil {
			return fmt.Errorf("looking for additions to %s/%s %s: %w",
				resource.GetNamespace(), resource.GetName(), resource.GetKind(), err)
		}
		if len(fields) > 0 {
			r.Resources = append(r.Resources, driftedResource(live, fields))
			log.V(1).Info("Additions detected")
		}
	}
	return nil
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

// changedBeside returns the fields that differ beside the list entries held,
// for which the API server refuses the dry run of obj. It asks about obj with
// the live value of the lists they are in. What else differs in those lists is
// not told. When that is refused too it returns nothing.
func changedBeside(
	ctx context.Context, c client.Client, live, obj *unstructured.Unstructured, held []fieldowner.TakenField, withAdditions bool,
) []ChangedField {
	lists := make([]string, len(held))
	for i, f := range held {
		lists[i] = f.Field
		if at := strings.LastIndex(f.Field, "["); at > 0 {
			lists[i] = f.Field[:at]
		}
	}
	marked := obj.DeepCopy()
	annotations := map[string]string{labels.AnnotationUnmanagedFields: strings.Join(lists, "\n")}
	maps.Copy(annotations, withoutKey(obj.GetAnnotations(), labels.AnnotationUnmanagedFields))
	marked.SetAnnotations(annotations)
	kept, _ := keepUnmanaged(live, marked)
	if kept == marked {
		return nil
	}
	kept.SetAnnotations(obj.GetAnnotations())
	_, fields, err := changedFields(ctx, c, kept, withAdditions)
	if err != nil {
		logf.FromContext(ctx).V(1).Info("Could not tell the fields that differ beside the entry", "reason", err.Error())
	}
	return slices.DeleteFunc(fields, func(f ChangedField) bool {
		return slices.ContainsFunc(lists, func(list string) bool {
			return f.Field == list || strings.HasPrefix(f.Field, list+"[")
		})
	})
}

func withoutKey(m map[string]string, key string) map[string]string {
	out := maps.Clone(m)
	delete(out, key)
	return out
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
