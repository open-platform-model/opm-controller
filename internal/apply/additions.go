package apply

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"sigs.k8s.io/controller-runtime/pkg/client"
	logf "sigs.k8s.io/controller-runtime/pkg/log"
	"sigs.k8s.io/structured-merge-diff/v6/fieldpath"

	"github.com/open-platform-model/library/opm/k8s/fieldowner"
)

const (
	// restartMark is the annotation of the pod template by which kubectl
	// rollout restart restarts the pods.
	restartMark = "kubectl.kubernetes.io/restartedAt"

	// opmAnnotations begin the annotations that are set for OPM.
	opmAnnotations = "opmodel.dev/"
)

// additions is what kubectl added to a live object and its render does not
// have.
type additions struct {
	fields []ChangedField
	// managed are the managed fields of the object once the additions belong
	// to the controller, so that its next apply removes them.
	managed []metav1.ManagedFieldsEntry
}

// maybeAdditions reports whether additionsTo can find anything in live.
func maybeAdditions(live *unstructured.Unstructured) bool {
	if gvk := live.GroupVersionKind(); isCoreClaim(gvk.Group, gvk.Kind) {
		return false
	}
	// Kubernetes records the writers of an object only from its first apply on.
	managed := live.GetManagedFields()
	return slices.ContainsFunc(managed, addsByHand) && slices.ContainsFunc(managed, appliedByController)
}

func addsByHand(m metav1.ManagedFieldsEntry) bool {
	return fieldowner.Kubectl(m.Manager) && m.Subresource == ""
}

// additionsTo returns what kubectl holds in live and neither the render nor
// another program does. rendered are the fields that an apply of the render
// owns.
//
// These stay: the mark of a restart, annotations of OPM, finalizers and owners,
// a replica count that the render leaves open, and a claim as a whole. So does a list entry in which
// another program holds a field, because it can only go as a whole.
func additionsTo(live *unstructured.Unstructured, rendered *fieldpath.Set) (additions, error) {
	if !maybeAdditions(live) {
		return additions{}, nil
	}
	managed := live.GetManagedFields()
	sets := make([]*fieldpath.Set, len(managed))
	owner, others := 0, fieldpath.NewSet()
	for i, m := range managed {
		set, err := fieldsOf(m)
		if err != nil {
			return additions{}, err
		}
		sets[i] = set
		switch {
		case appliedByController(m):
			owner = i
		case m.Subresource != statusSubresource && !addsByHand(m):
			others = others.Union(set)
		}
	}
	shared, foreign := above(rendered.Union(others)), above(others)

	var out additions
	changed, named := map[int]bool{}, map[string]bool{}
	for i, m := range managed {
		// Another version of the API can name the same field in another way.
		if !addsByHand(m) || m.APIVersion != managed[owner].APIVersion {
			continue
		}
		candidates, kept := fieldpath.NewSet(), fieldpath.NewSet()
		sets[i].Difference(rendered).Difference(others).Iterate(func(path fieldpath.Path) {
			if staysByHand(path) || inForeignEntry(path, foreign, rendered) {
				kept.Insert(path.Copy())
			} else if !shared[path.String()] {
				candidates.Insert(path.Copy())
			}
		})
		// What holds something that stays has to stay too.
		holdsKept, added := above(kept), fieldpath.NewSet()
		candidates.Iterate(func(path fieldpath.Path) {
			if !holdsKept[path.String()] {
				added.Insert(path.Copy())
			}
		})
		if added.Empty() {
			continue
		}
		added.Leaves().Iterate(func(path fieldpath.Path) {
			if at := fieldName(entryOf(path, added).String()); !named[at] {
				named[at] = true
				out.fields = append(out.fields, ChangedField{Field: at, Manager: m.Manager, Added: true})
			}
		})
		sets[i], sets[owner] = sets[i].Difference(added), sets[owner].Union(added)
		changed[i], changed[owner] = true, true
	}
	if len(out.fields) == 0 {
		return additions{}, nil
	}
	for i, m := range managed {
		if sets[i].Empty() && changed[i] {
			continue
		}
		if changed[i] {
			raw, err := sets[i].ToJSON()
			if err != nil {
				return additions{}, fmt.Errorf("writing the fields of %s: %w", m.Manager, err)
			}
			m.FieldsV1 = &metav1.FieldsV1{}
			m.FieldsV1.SetRawBytes(raw)
		}
		out.managed = append(out.managed, m)
	}
	return out, nil
}

// staysByHand reports whether path is a field that may be set by hand.
func staysByHand(path fieldpath.Path) bool {
	names := make([]string, len(path))
	for i, element := range path {
		if element.FieldName == nil {
			break
		}
		names[i] = *element.FieldName
	}
	last := len(names) - 1
	// What says how an object is deleted, and what reports on it, is no part of
	// a render.
	if names[0] == statusSubresource ||
		(len(names) > 1 && names[0] == "metadata" && names[1] != "labels" && names[1] != "annotations") {
		return true
	}
	switch strings.Join(names[:last], ".") {
	case "metadata.annotations":
		return strings.HasPrefix(names[last], opmAnnotations)
	case "spec.template.metadata.annotations":
		return names[last] == restartMark
	case "spec":
		return names[last] == "replicas"
	}
	return false
}

// inForeignEntry reports whether path is, or is in, a list entry that the
// render does not have and in which another program holds something.
func inForeignEntry(path fieldpath.Path, foreign map[string]bool, rendered *fieldpath.Set) bool {
	for i, element := range path {
		if entry := path[:i+1]; element.FieldName == nil && foreign[entry.String()] && !rendered.Has(entry) {
			return true
		}
	}
	return false
}

// above returns every path that has a field of set below it.
func above(set *fieldpath.Set) map[string]bool {
	out := map[string]bool{}
	set.Iterate(func(path fieldpath.Path) {
		for i := len(path) - 1; i > 0; i-- {
			out[path[:i].String()] = true
		}
	})
	return out
}

// entryOf is the list entry of added that path is in, the outermost one, or
// path itself.
func entryOf(path fieldpath.Path, added *fieldpath.Set) fieldpath.Path {
	for i, element := range path {
		if element.FieldName == nil && added.Has(path[:i+1]) {
			return path[:i+1]
		}
	}
	return path
}

// onlyAdditions returns the live copy of obj, which has every value of the
// render, and what kubectl added to it. An object that is gone has none.
func onlyAdditions(ctx context.Context, c client.Client, obj *unstructured.Unstructured) (*unstructured.Unstructured, []ChangedField, error) {
	live, err := readLive(ctx, c, obj)
	if err != nil {
		return nil, nil, client.IgnoreNotFound(err)
	}
	if !maybeAdditions(live) {
		return live, nil, nil
	}
	kept, _ := keepUnmanaged(live, obj)
	rendered, err := renderedFields(ctx, c, kept)
	if err != nil {
		return live, nil, err
	}
	found, err := additionsTo(live, rendered)
	return live, found.fields, err
}

// takeover is the change of ownership after which an apply removes a.
func (a additions) takeover(live *unstructured.Unstructured) (*fieldowner.Takeover, error) {
	patch, err := json.Marshal(map[string]any{"metadata": map[string]any{
		"resourceVersion": live.GetResourceVersion(),
		"uid":             live.GetUID(),
		"managedFields":   a.managed,
	}})
	if err != nil {
		return nil, err
	}
	move := &fieldowner.Takeover{Patch: patch}
	for _, f := range a.fields {
		move.Fields = append(move.Fields, fieldowner.TakenField{Field: f.Field, Manager: f.Manager})
	}
	return move, nil
}

// takeAdditions takes over what kubectl added to the live copy of obj, which
// the API server accepts as a dry run. It changes no value. It returns what it
// took also with an error.
func takeAdditions(ctx context.Context, c client.Client, obj *unstructured.Unstructured) ([]fieldowner.TakenField, error) {
	for attempt := 1; ; attempt++ {
		live, err := readLive(ctx, c, obj)
		if apierrors.IsNotFound(err) {
			return nil, nil
		}
		if err != nil {
			return nil, err
		}
		if !maybeAdditions(live) {
			return nil, nil
		}
		kept, _ := keepUnmanaged(live, obj)
		rendered, err := renderedFields(ctx, c, kept)
		if err != nil {
			return nil, err
		}
		found, err := additionsTo(live, rendered)
		if err != nil || len(found.fields) == 0 {
			return nil, err
		}
		move, err := found.takeover(live)
		if err != nil {
			return nil, err
		}
		err = sendTakeover(ctx, c, live, move)
		if err != nil && !refuses(err) && takeoverStored(ctx, c, live, move) {
			err = nil
		}
		switch {
		case err == nil:
			for _, f := range move.Fields {
				logf.FromContext(ctx).Info("Took over what was added by hand", "kind", obj.GetKind(),
					"namespace", obj.GetNamespace(), "name", obj.GetName(), "field", f.Field, "manager", f.Manager)
			}
			return move.Fields, nil
		case !apierrors.IsConflict(err) && !apierrors.IsNotFound(err):
			// It may still be stored later, so the error names the fields.
			return nil, fmt.Errorf("taking over %s: %w", fieldList(move.Fields), err)
		case attempt == takeBackAttempts:
			return nil, fmt.Errorf("another program kept changing it: %w", err)
		}
	}
}

// renderedFields asks the API server which fields an apply of obj owns.
func renderedFields(ctx context.Context, c client.Client, obj *unstructured.Unstructured) (*fieldpath.Set, error) {
	applied, err := dryRun(ctx, c, obj)
	if err != nil {
		return nil, err
	}
	return renderedIn(applied)
}

// keepGrownClaim returns obj, or a copy that asks for the size of the live
// claim when somebody made that one larger: Kubernetes makes no claim smaller.
// A claim that cannot be read is left to the dry run.
func keepGrownClaim(ctx context.Context, reader client.Reader, obj *unstructured.Unstructured) *unstructured.Unstructured {
	gvk := obj.GroupVersionKind()
	if !isCoreClaim(gvk.Group, gvk.Kind) {
		return obj
	}
	size := []string{"spec", "resources", "requests", "storage"}
	rendered, ok := quantityAt(obj, size...)
	if !ok {
		return obj
	}
	live, err := readLive(ctx, reader, obj)
	if err != nil {
		return obj
	}
	now, ok := quantityAt(live, size...)
	if !ok || now.Cmp(rendered) <= 0 {
		return obj
	}
	grown := obj.DeepCopy()
	if unstructured.SetNestedField(grown.Object, now.String(), size...) != nil {
		return obj
	}
	return grown
}

func quantityAt(obj *unstructured.Unstructured, path ...string) (resource.Quantity, bool) {
	value, found, err := unstructured.NestedFieldNoCopy(obj.Object, path...)
	if !found || err != nil {
		return resource.Quantity{}, false
	}
	quantity, err := resource.ParseQuantity(fmt.Sprint(value))
	return quantity, err == nil
}
