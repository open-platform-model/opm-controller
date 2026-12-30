package apply

import (
	"context"
	"fmt"
	"strings"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/open-platform-model/library/opm/k8s/labels"
	"github.com/open-platform-model/library/opm/k8s/ownership"
)

// maxMarkValue bounds what a message repeats of a mark's value, in runes.
const maxMarkValue = 40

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
			kept.WrongValue = quoteMark(value)
		}
	}
	return kept
}

// quoteMark quotes the value of a mark on one line and cuts a long one.
func quoteMark(value string) string {
	if runes := []rune(value); len(runes) > maxMarkValue {
		value = string(runes[:maxMarkValue]) + "..."
	}
	return fmt.Sprintf("%q", strings.ToValidUTF8(value, "?"))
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
