package apply

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	fluxssa "github.com/fluxcd/pkg/ssa"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/meta"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/open-platform-model/library/opm/k8s/fieldowner"
	"github.com/open-platform-model/library/opm/k8s/labels"
	"github.com/open-platform-model/library/opm/k8s/ownership"
)

// What the annotation opmodel.dev/unmanaged-fields of an object means is the
// library's answer (fieldowner.KeepUnmanaged). The render goes through this
// package unchanged, and whoever reads a live object asks with exactly that
// one, so that no value is older than the question.

// keepAttempts is how often an object with named fields is applied when other
// programs write it in between.
const keepAttempts = 5

// Unmanaged is what the annotation of one object came to.
type Unmanaged struct {
	Object *unstructured.Unstructured
	// Differs are the fields left alone whose value is not the one of the
	// render, and NotFound the lines that name no field.
	Differs, NotFound []string
}

// Left says which fields were left alone and differ, without a value. It is
// empty when there are none.
func (u Unmanaged) Left() string {
	if len(u.Differs) == 0 {
		return ""
	}
	return fmt.Sprintf("%s: leaves %s alone (%s)", describeObject(u.Object), firstOf(shownNames(u.Differs)), labels.AnnotationUnmanagedFields)
}

// Unknown says which lines name no field. It is empty when there are none.
func (u Unmanaged) Unknown() string {
	if len(u.NotFound) == 0 {
		return ""
	}
	quoted := make([]string, len(u.NotFound))
	for i, line := range u.NotFound {
		quoted[i] = fmt.Sprintf("%q", fieldName(line))
	}
	return fmt.Sprintf("%s: %s: no field %s that can be left alone",
		describeObject(u.Object), labels.AnnotationUnmanagedFields, firstOf(quoted))
}

func shownNames(fields []string) []string {
	names := make([]string, len(fields))
	for i, f := range fields {
		names[i] = fieldName(f)
	}
	return names
}

// firstOf lists the first maxNamedFields of fields, and the number of others.
func firstOf(fields []string) string {
	shown := fields[:min(len(fields), maxNamedFields)]
	text := strings.Join(shown, ", ")
	if more := len(fields) - len(shown); more > 0 {
		text += fmt.Sprintf(" and %d more", more)
	}
	return text
}

// withoutComponentLines takes from notes the lines that one object does not
// have and another object of its component has: a module can set the
// annotation only on the component, which gives it to each of its objects.
// notes are those of all objects of the render. An object that is not there yet
// is taken to have each line.
func withoutComponentLines(notes []Unmanaged) []Unmanaged {
	type key struct{ component, line string }
	found := map[key]bool{}
	for _, n := range notes {
		for _, line := range renderedLines(n.Object) {
			if !slices.Contains(n.NotFound, line) {
				found[key{componentOf(n.Object), line}] = true
			}
		}
	}
	out := make([]Unmanaged, 0, len(notes))
	for _, n := range notes {
		rendered := renderedLines(n.Object)
		n.NotFound = slices.DeleteFunc(slices.Clone(n.NotFound), func(line string) bool {
			return slices.Contains(rendered, line) && found[key{componentOf(n.Object), line}]
		})
		if len(n.Differs)+len(n.NotFound) > 0 {
			out = append(out, n)
		}
	}
	return out
}

func componentOf(obj *unstructured.Unstructured) string { return obj.GetLabels()[labels.ComponentName] }

// renderedLines are the lines of the annotation in a render, as KeepUnmanaged
// returns them.
func renderedLines(obj *unstructured.Unstructured) []string {
	var lines []string
	for line := range strings.Lines(obj.GetAnnotations()[labels.AnnotationUnmanagedFields]) {
		if line = strings.TrimSpace(line); line != "" {
			lines = append(lines, line)
		}
	}
	return lines
}

func namesFields(obj *unstructured.Unstructured) bool {
	return obj != nil && obj.GetAnnotations()[labels.AnnotationUnmanagedFields] != ""
}

// keepUnmanaged returns what to apply over live in place of obj: obj itself
// when no field is named or live is nil.
func keepUnmanaged(live, obj *unstructured.Unstructured) (*unstructured.Unstructured, Unmanaged) {
	kept := fieldowner.KeepUnmanaged(fieldowner.Input{Live: live, Rendered: obj, Managers: fieldManagers()})
	return kept.Apply, Unmanaged{Object: obj, Differs: kept.Differs, NotFound: kept.NotFound}
}

// keepFresh is keepUnmanaged with a live object that it reads. An object that
// cannot be read is not judged.
func keepFresh(ctx context.Context, reader client.Reader, obj *unstructured.Unstructured) *unstructured.Unstructured {
	live, err := readLive(ctx, reader, obj)
	if err != nil {
		return obj
	}
	kept, _ := keepUnmanaged(live, obj)
	return kept
}

// keepAll returns resources as an apply now has to send them. Each one that
// holds live values carries the version it holds them from. named are the
// objects whose live copy named fields before; the others are only read when
// their render does. An object that is made anew in between is refused too, so
// that it is made from the render.
func keepAll(
	ctx context.Context, reader client.Reader, resources []*unstructured.Unstructured, named map[ownership.Object]bool,
) (kept []*unstructured.Unstructured, notes []Unmanaged, err error) {
	kept = make([]*unstructured.Unstructured, len(resources))
	for i, obj := range resources {
		kept[i] = obj
		if !namesFields(obj) && !named[objectOf(obj)] {
			continue
		}
		live, err := readLive(ctx, reader, obj)
		if apierrors.IsNotFound(err) || meta.IsNoMatchError(err) {
			notes = append(notes, Unmanaged{Object: obj})
			continue
		}
		if err != nil {
			return nil, nil, fmt.Errorf("reading %s: %w", describeObject(obj), err)
		}
		asked, note := keepUnmanaged(live, obj)
		if asked != obj {
			asked.SetResourceVersion(live.GetResourceVersion())
			// The version alone does not refuse a create. A UID that is set is
			// that of an object the apply takes in (pinTakenIn).
			if asked.GetUID() == "" {
				asked.SetUID(live.GetUID())
			}
			kept[i] = asked
		}
		notes = append(notes, note)
	}
	return kept, notes, nil
}

// ChangedMeanwhileError is the refusal of an apply that holds live values,
// because another program wrote the object since they were read. It is no
// conflict for apierrors, because Flux takes each conflict for an immutable
// field, and deletes the object for it with ApplyOptions.Force.
type ChangedMeanwhileError struct{ text string }

func (e *ChangedMeanwhileError) Error() string {
	return "another program wrote the object in between: " + e.text
}

// WrittenMeanwhile reports whether err says that another program wrote the
// object since it was read, so that the same is worth trying again.
func WrittenMeanwhile(err error) bool {
	_, changed := errors.AsType[*ChangedMeanwhileError](err)
	return changed || apierrors.IsConflict(err)
}

// Patch is Patch of the client. The refusal of an apply of one version of an
// object gets a type of its own (ChangedMeanwhileError).
func (g deleteGuard) Patch(ctx context.Context, obj client.Object, patch client.Patch, opts ...client.PatchOption) error {
	version := obj.GetResourceVersion()
	err := g.Client.Patch(ctx, obj, patch, opts...)
	if version != "" && patch.Type() == types.ApplyPatchType && apierrors.IsConflict(err) {
		return &ChangedMeanwhileError{text: err.Error()}
	}
	return err
}

// applyKept runs apply on resources with the named fields kept, and again
// with new values after a write in between. The change set counts an object by
// what the first attempt did to it.
func applyKept(
	ctx context.Context, reader client.Reader, resources []*unstructured.Unstructured, named map[ownership.Object]bool,
	apply func(context.Context, []*unstructured.Unstructured) (*fluxssa.ChangeSet, error),
) (*fluxssa.ChangeSet, []Unmanaged, error) {
	before := actionLedger{}
	for attempt := 1; ; attempt++ {
		kept, notes, err := keepAll(ctx, reader, resources, named)
		if err != nil {
			return before.restoredIn(nil), nil, err
		}
		cs, err := apply(ctx, kept)
		cs = before.restoredIn(cs)
		if _, changed := errors.AsType[*ChangedMeanwhileError](err); !changed || attempt == keepAttempts || ctx.Err() != nil {
			return cs, notes, err
		}
		before.record(cs)
	}
}
