package apply

import (
	"context"
	"fmt"
	"maps"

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

	// InModule says that only the render has the value: the object in the
	// cluster has an allowed one or none.
	InModule bool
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

// invalidMarksAfter returns the wrong mark of an apply of rendered that leaves
// the object with the annotations after: the value in the cluster, and only
// when that one is allowed the value of the render, which the apply left out.
func invalidMarksAfter(rendered *unstructured.Unstructured, after map[string]string) []InvalidMark {
	obj := objectOf(rendered)
	if marks := invalidMarks(obj, after); len(marks) > 0 {
		return marks
	}
	marks := invalidMarks(obj, rendered.GetAnnotations())
	for i := range marks {
		marks[i].InModule = true
	}
	return marks
}

// withoutLostMark returns rendered as an apply sends it: without its keep
// annotation when the apply would take over a mark that a user set by hand.
// The library says so, whatever value the render has. When live could not be
// read (unread), nobody knows whether there is such a mark: then only a
// "false" is left out, which means the same as no annotation, because without
// any other value the object could lose the mark of the module. rendered itself
// is never changed, so the digest of the render and the inventory stay.
func withoutLostMark(live, rendered *unstructured.Unstructured, unread bool) *unstructured.Unstructured {
	lost := unread && rendersNoMark(rendered)
	if !unread {
		lost = fieldowner.KeepSetByHand(fieldowner.Input{Live: live, Rendered: rendered, Managers: fieldManagers()})
	}
	if !lost {
		return rendered
	}
	return withoutKeep(rendered)
}

// AsApplied returns resource as an apply would send it now, to compare it with
// the cluster: withoutLostMark, and also without a "false" that the live object
// lacks, which is what an apply that could not read the object leaves. c reads
// the live object with managed fields. Nothing is read when the render does
// not have the annotation.
func AsApplied(ctx context.Context, c client.Reader, resource *unstructured.Unstructured) (*unstructured.Unstructured, error) {
	if _, set := resource.GetAnnotations()[labels.AnnotationKeep]; !set {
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
	if _, set := live.GetAnnotations()[labels.AnnotationKeep]; !set && rendersNoMark(resource) {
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
// object. It adds to the marks that ctx already has. Plan.Run calls it with the
// render, which also has the marks that the apply leaves out, and Apply with
// what it is given.
func keepRenderedMarks(ctx context.Context, resources []*unstructured.Unstructured) context.Context {
	marked := map[ownership.Object]map[string]string{}
	if before, ok := ctx.Value(renderedMarksKey{}).(map[ownership.Object]map[string]string); ok {
		maps.Copy(marked, before)
	}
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
