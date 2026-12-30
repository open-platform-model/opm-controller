package apply

import (
	"context"
	"fmt"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/meta"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/open-platform-model/library/opm/k8s/fieldowner"
	"github.com/open-platform-model/library/opm/k8s/labels"
	"github.com/open-platform-model/library/opm/k8s/ownership"

	"github.com/open-platform-model/opm-controller/internal/status"
)

// MarkedKeptError says that an apply left an object as it is where a forced
// recreate would have deleted it: the object is marked with opmodel.dev/keep.
type MarkedKeptError struct {
	Object ownership.Object

	// WrongValue is the value of the mark when it is not an allowed one,
	// quoted for a message; empty otherwise.
	WrongValue string

	// Cause is the API server's refusal. Nil when the object was kept by the
	// resource manager's delete guard, which sees no refusal.
	Cause error
}

func (e *MarkedKeptError) Error() string {
	name := e.Object.Kind + " " + e.Object.Name
	if e.Object.Namespace != "" {
		name = e.Object.Kind + " " + e.Object.Namespace + "/" + e.Object.Name
	}
	value := ""
	if e.WrongValue != "" {
		value = fmt.Sprintf(" with the value %s (allowed are \"true\" and \"false\")", e.WrongValue)
	}
	cause := ""
	if e.Cause != nil {
		cause = ": " + e.Cause.Error()
	}
	return fmt.Sprintf("%s: it is marked with %s%s, so it is not deleted and created again%s",
		name, labels.AnnotationKeep, value, cause)
}

func (e *MarkedKeptError) Unwrap() error { return e.Cause }

// InvalidMark is an object whose opmodel.dev/keep annotation has a value that
// is not allowed.
type InvalidMark struct {
	Object ownership.Object

	// Value is the value as written in the cluster or in the render.
	Value string
}

// markedKept returns the error for obj when the annotations of one of the
// given versions of it, live or rendered, mark it to stay, and nil otherwise.
// The library reads the mark. A value that is not allowed is named.
func markedKept(obj ownership.Object, cause error, versions ...map[string]string) *MarkedKeptError {
	var kept *MarkedKeptError
	for _, annotations := range versions {
		if !ownership.MarkedKeep(annotations) {
			continue
		}
		if kept == nil {
			kept = &MarkedKeptError{Object: obj, Cause: cause}
		}
		if value, invalid := ownership.InvalidKeep(annotations); invalid && kept.WrongValue == "" {
			kept.WrongValue = status.QuoteMark(value)
		}
	}
	return kept
}

// invalidMarks returns the mark of obj when annotations give it a value that
// is not allowed, and nothing otherwise. The library reads the mark.
func invalidMarks(obj ownership.Object, annotations map[string]string) []InvalidMark {
	value, invalid := ownership.InvalidKeep(annotations)
	if !invalid {
		return nil
	}
	return []InvalidMark{{Object: obj, Value: value}}
}

// withoutLostMark returns rendered as an apply sends it: without its keep
// annotation when that says "false" and the apply would take off a mark that a
// user set by hand, or when live could not be read (unread), so that nobody
// knows whether there is one. No annotation means the same as "false". The
// library says who set a mark. rendered itself is never changed, so the digest
// of the render and the inventory stay.
func withoutLostMark(live, rendered *unstructured.Unstructured, unread bool) *unstructured.Unstructured {
	if !rendersNoMark(rendered) {
		return rendered
	}
	input := fieldowner.Input{Live: live, Rendered: rendered, Managers: fieldManagers()}
	if !unread && !fieldowner.KeepSetByHand(input) {
		return rendered
	}
	return withoutKeep(rendered)
}

// AsApplied returns resource as an apply would send it now, to compare it with
// the cluster: withoutLostMark, and also without a "false" that the live object
// lacks, which is what an apply that could not read the object leaves. c reads
// the live object with managed fields. Nothing is read when the render does
// not say "false".
func AsApplied(ctx context.Context, c client.Reader, resource *unstructured.Unstructured) (*unstructured.Unstructured, error) {
	if !rendersNoMark(resource) {
		return resource, nil
	}
	live := &unstructured.Unstructured{}
	live.SetGroupVersionKind(resource.GroupVersionKind())
	switch err := c.Get(ctx, client.ObjectKeyFromObject(resource), live); {
	case apierrors.IsNotFound(err), meta.IsNoMatchError(err):
		return resource, nil
	case err != nil:
		return nil, err
	}
	if _, set := live.GetAnnotations()[labels.AnnotationKeep]; !set {
		return withoutKeep(resource), nil
	}
	return withoutLostMark(live, resource, false), nil
}

// rendersNoMark reports whether obj carries the keep annotation with the value
// that marks nothing.
func rendersNoMark(obj *unstructured.Unstructured) bool {
	annotations := obj.GetAnnotations()
	_, set := annotations[labels.AnnotationKeep]
	return set && !ownership.MarkedKeep(annotations)
}

func withoutKeep(obj *unstructured.Unstructured) *unstructured.Unstructured {
	out := obj.DeepCopy()
	annotations := out.GetAnnotations()
	delete(annotations, labels.AnnotationKeep)
	out.SetAnnotations(annotations)
	return out
}

// renderedMarksKey marks a context with the annotations of the rendered
// objects that are marked to stay.
type renderedMarksKey struct{}

// keepRenderedMarks returns a context under which the resource manager's
// client knows which of resources are marked to stay: it is handed the live
// object only, and the version that brings the mark must not delete the
// object. Only Apply calls it.
func keepRenderedMarks(ctx context.Context, resources []*unstructured.Unstructured) context.Context {
	marked := map[ownership.Object]map[string]string{}
	for _, resource := range resources {
		if annotations := resource.GetAnnotations(); ownership.MarkedKeep(annotations) {
			marked[objectOf(resource)] = annotations
		}
	}
	if len(marked) == 0 {
		return ctx
	}
	return context.WithValue(ctx, renderedMarksKey{}, marked)
}

// markedForDelete returns the error of a delete of the live object obj under
// ctx when obj or the rendered object of the same name is marked to stay.
func markedForDelete(ctx context.Context, obj client.Object) *MarkedKeptError {
	rendered, _ := ctx.Value(renderedMarksKey{}).(map[ownership.Object]map[string]string)
	target := objectOf(obj)
	return markedKept(target, nil, obj.GetAnnotations(), rendered[target])
}
