package apply

import (
	"bytes"
	"context"
	"fmt"
	"reflect"
	"regexp"
	"slices"
	"strings"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/structured-merge-diff/v6/fieldpath"
	"sigs.k8s.io/structured-merge-diff/v6/value"

	"github.com/open-platform-model/library/opm/k8s/fieldowner"
)

// maxNamedFields is the most fields that a message names of one object.
const maxNamedFields = 5

// entryValue is the part of a path that names an entry of a list without keys by
// its value, such as [="a"]. Of a line that is not written rightly it is the rest.
var entryValue = regexp.MustCompile(`\[=(?:"(?:[^"\\]|\\.)*"\]|[^"\]][^\]]*\]|.*$)`)

// fieldName is a path as a message, an event or the log may show it. An entry of
// a list without keys is its own name there, and can be a password, so the name
// says only that it is an entry. Each path of a field goes through it.
func fieldName(path string) string {
	return entryValue.ReplaceAllLiteralString(path, "[an entry]")
}

// statusSubresource is the subresource of what writes only a status.
const statusSubresource = "status"

// String is the field and who changed it, without a value.
func (f ChangedField) String() string {
	if f.Manager == "" {
		return f.Field
	}
	if f.Added {
		return f.Field + " added by " + f.Manager
	}
	return f.Field + " changed by " + f.Manager
}

// Changes lists the fields that differ, the first maxNamedFields of them. It
// is empty when no field can be told.
func (r DriftedResource) Changes() string {
	named := make([]string, 0, maxNamedFields)
	for _, f := range r.Fields[:min(len(r.Fields), maxNamedFields)] {
		named = append(named, f.String())
	}
	text := strings.Join(named, ", ")
	if more := len(r.Fields) - len(named); more > 0 {
		text += fmt.Sprintf(" and %d more field(s)", more)
	}
	return text
}

// With returns r with the fields that it does not name yet.
func (r DriftedResource) With(fields []ChangedField) DriftedResource {
	r.Fields = slices.Clone(r.Fields)
	for _, f := range fields {
		if !slices.ContainsFunc(r.Fields, func(had ChangedField) bool { return had.Field == f.Field }) {
			r.Fields = append(r.Fields, f)
		}
	}
	return r
}

// readLive reads the object that obj renders.
func readLive(ctx context.Context, reader client.Reader, obj *unstructured.Unstructured) (*unstructured.Unstructured, error) {
	live := &unstructured.Unstructured{}
	live.SetGroupVersionKind(obj.GroupVersionKind())
	return live, reader.Get(ctx, client.ObjectKeyFromObject(obj), live)
}

// dryRun sends obj as the server-side apply the real one would be, and returns
// the object as that apply would leave it.
func dryRun(ctx context.Context, c client.Client, obj *unstructured.Unstructured) (*unstructured.Unstructured, error) {
	applied := obj.DeepCopy()
	return applied, c.Patch(ctx, applied, client.Apply, //nolint:staticcheck // the apply Flux sends
		client.FieldOwner(controllerFieldManager), client.ForceOwnership, client.DryRunAll)
}

// changedFields returns the live copy of obj and the fields in which an apply
// of obj would change it, and with additions also what kubectl added to it.
func changedFields(
	ctx context.Context, c client.Client, obj *unstructured.Unstructured, withAdditions bool,
) (*unstructured.Unstructured, []ChangedField, error) {
	live, err := readLive(ctx, c, obj)
	if err != nil {
		return nil, nil, err
	}
	kept, _ := keepUnmanaged(live, obj)
	applied, err := dryRun(ctx, c, kept)
	if err != nil {
		return live, nil, err
	}
	fields, err := differingFields(live, applied)
	if err != nil || !withAdditions {
		return live, fields, err
	}
	rendered, err := renderedIn(applied)
	if err != nil {
		return live, fields, err
	}
	added, err := additionsTo(live, rendered)
	return live, append(fields, added.fields...), err
}

// differingFields compares live with applied, the object as an apply would
// leave it, in the fields that the controller owns then. A list entry that
// live does not have at all is one field, and so is one that only live has: the
// controller holds it and the render does not set it, as after a takeover
// whose apply did not come (takeAdditions).
func differingFields(live, applied *unstructured.Unstructured) ([]ChangedField, error) {
	owned, err := renderedIn(applied)
	if err != nil {
		return nil, err
	}
	holders, err := holdersOf(live)
	if err != nil {
		return nil, err
	}
	var fields []ChangedField
	seen := map[string]bool{}
	owned.Leaves().Iterate(func(path fieldpath.Path) {
		want, full := valueAt(applied.Object, path)
		if full < len(path) {
			// The API server keeps no such field, as with stringData.
			return
		}
		is, found := valueAt(live.Object, path)
		if found == len(path) && reflect.DeepEqual(is, want) {
			return
		}
		at := path
		for i := found; i < len(path); i++ {
			if path[i].FieldName == nil {
				at = path[:i+1]
				break
			}
		}
		if text := fieldName(at.String()); !seen[text] {
			seen[text] = true
			fields = append(fields, ChangedField{Field: text, Manager: holders.of(path)})
		}
	})
	held, err := ownedByController(live)
	if err != nil {
		return nil, err
	}
	held.Difference(owned).Leaves().Iterate(func(path fieldpath.Path) {
		if _, found := valueAt(live.Object, path); found < len(path) {
			return
		}
		_, kept := valueAt(applied.Object, path)
		if kept == len(path) {
			return
		}
		at := path
		if path[kept].FieldName == nil {
			at = path[:kept+1]
		}
		if text := fieldName(at.String()); !seen[text] {
			seen[text] = true
			fields = append(fields, ChangedField{Field: text, Added: true})
		}
	})
	return fields, nil
}

// ownedByController returns the fields that the controller applied on obj.
func ownedByController(obj *unstructured.Unstructured) (*fieldpath.Set, error) {
	for _, m := range obj.GetManagedFields() {
		if appliedByController(m) {
			return fieldsOf(m)
		}
	}
	return fieldpath.NewSet(), nil
}

// renderedIn returns the fields that the render sets in applied, the object as
// an apply of it would leave it. The API server writes each key of stringData
// into data and records no owner there.
func renderedIn(applied *unstructured.Unstructured) (*fieldpath.Set, error) {
	set, err := ownedByController(applied)
	if err != nil {
		return nil, err
	}
	text, _ := set.Children.Get(fieldpath.FieldNameElement("stringData"))
	if gvk := applied.GroupVersionKind(); text == nil || gvk.Group != "" || gvk.Kind != "Secret" {
		return set, nil
	}
	set = set.Copy()
	text.Iterate(func(key fieldpath.Path) {
		set.Insert(append(fieldpath.MakePathOrDie("data"), key...))
	})
	return set, nil
}

func appliedByController(m metav1.ManagedFieldsEntry) bool {
	return m.Manager == controllerFieldManager && m.Operation == metav1.ManagedFieldsOperationApply && m.Subresource == ""
}

func fieldsOf(m metav1.ManagedFieldsEntry) (*fieldpath.Set, error) {
	set := fieldpath.NewSet()
	if m.FieldsV1 == nil {
		return set, nil
	}
	if err := set.FromJSON(bytes.NewReader(m.FieldsV1.GetRawBytes())); err != nil {
		return nil, fmt.Errorf("reading the fields of %s: %w", m.Manager, err)
	}
	return set, nil
}

// holder is a program other than the controller, with the fields it holds.
type holder struct {
	manager string
	fields  *fieldpath.Set
	since   metav1.Time
}

type holders []holder

func holdersOf(live *unstructured.Unstructured) (holders, error) {
	var out holders
	for _, m := range live.GetManagedFields() {
		if m.Subresource == statusSubresource ||
			(m.Manager == controllerFieldManager && m.Operation == metav1.ManagedFieldsOperationApply) {
			continue
		}
		fields, err := fieldsOf(m)
		if err != nil {
			return nil, err
		}
		h := holder{manager: m.Manager, fields: fields}
		if m.Time != nil {
			h.since = *m.Time
		}
		out = append(out, h)
	}
	return out, nil
}

// of returns the program that holds path, the one that wrote last of several.
func (hs holders) of(path fieldpath.Path) string {
	var last holder
	for _, h := range hs {
		if h.fields.Has(path) && (last.manager == "" || last.since.Before(&h.since)) {
			last = h
		}
	}
	return last.manager
}

// valueAt walks path in obj and returns what is there, and how many elements of
// path exist.
func valueAt(obj any, path fieldpath.Path) (any, int) {
	at := obj
	for i, element := range path {
		next, ok := step(at, element)
		if !ok {
			return nil, i
		}
		at = next
	}
	return at, len(path)
}

func step(at any, element fieldpath.PathElement) (any, bool) {
	if element.FieldName != nil {
		m, ok := at.(map[string]any)
		if !ok {
			return nil, false
		}
		next, ok := m[*element.FieldName]
		return next, ok
	}
	list, ok := at.([]any)
	if !ok {
		return nil, false
	}
	if element.Index != nil {
		if *element.Index < 0 || *element.Index >= len(list) {
			return nil, false
		}
		return list[*element.Index], true
	}
	for _, item := range list {
		if isEntry(item, element) {
			return item, true
		}
	}
	return nil, false
}

// isEntry reports whether item is the list entry that element names.
func isEntry(item any, element fieldpath.PathElement) bool {
	if element.Value != nil {
		return value.Equals(value.NewValueInterface(item), *element.Value)
	}
	m, ok := item.(map[string]any)
	if !ok || element.Key == nil {
		return false
	}
	for _, key := range *element.Key {
		if !value.Equals(value.NewValueInterface(m[key.Name]), key.Value) {
			return false
		}
	}
	return true
}

// changedOf are taken fields as changed ones.
func changedOf(taken []fieldowner.TakenField) []ChangedField {
	fields := make([]ChangedField, len(taken))
	for i, f := range taken {
		fields[i] = ChangedField{Field: fieldName(f.Field), Manager: f.Manager}
	}
	return fields
}
