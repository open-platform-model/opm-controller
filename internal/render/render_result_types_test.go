package render_test

import (
	"reflect"
	"strings"
	"testing"

	"github.com/open-platform-model/library/opm/kernel"

	"github.com/open-platform-model/opm-controller/internal/render"
)

// reachableTypes returns t and every type that a value of t can reach
// through its fields, pointers, slices, arrays, maps and channels, each once.
func reachableTypes(t reflect.Type) []reflect.Type {
	seen := map[reflect.Type]bool{}
	var out []reflect.Type
	var walk func(reflect.Type)
	walk = func(t reflect.Type) {
		if seen[t] {
			return
		}
		seen[t] = true
		out = append(out, t)
		switch t.Kind() {
		case reflect.Pointer, reflect.Slice, reflect.Array, reflect.Chan:
			walk(t.Elem())
		case reflect.Map:
			walk(t.Key())
			walk(t.Elem())
		case reflect.Struct:
			for i := range t.NumField() {
				walk(t.Field(i).Type)
			}
		}
	}
	walk(t)
	return out
}

// The rendered objects on the controller's render result have the type the
// kernel package declares, so the controller declares no type of its own for
// a rendered object and keeps no copy of one.
func TestRenderResult_HoldsTheKernelsCompiledObjects(t *testing.T) {
	field, ok := reflect.TypeFor[render.RenderResult]().FieldByName("Resources")
	if !ok {
		t.Fatal("RenderResult has no field Resources")
	}
	if want := reflect.TypeFor[[]*kernel.Compiled](); field.Type != want {
		t.Fatalf("RenderResult.Resources has the type %v, want %v", field.Type, want)
	}
}

// No type that a render result can reach is a type of the CUE SDK, so a
// reconcile holds a rendered CUE value only inside the renderer call, where
// it holds a render slot. An interface could hold any value, a CUE value
// too, so the walk refuses an interface as well.
func TestRenderResult_ReachesNoCUEType(t *testing.T) {
	for _, typ := range reachableTypes(reflect.TypeFor[render.RenderResult]()) {
		if strings.HasPrefix(typ.PkgPath(), "cuelang.org/go/") {
			t.Errorf("a render result reaches the CUE type %v", typ)
		}
		if typ.Kind() == reflect.Interface {
			t.Errorf("a render result reaches the interface %v, which can hold a CUE value", typ)
		}
	}
}

// The renderer does not decode a rendered object: no type that a render
// result can reach is a decoded object or an inventory entry. The
// reconciler's one export is the only read of the JSON.
func TestRenderResult_CarriesNoDecodedObject(t *testing.T) {
	decoded := map[string]bool{
		"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured.Unstructured":            true,
		"github.com/open-platform-model/library/opm/k8s/inventory.Entry":            true,
		"github.com/open-platform-model/library/opm/k8s/object.Exported":            true,
		"github.com/open-platform-model/opm-controller/api/v1alpha1.InventoryEntry": true,
	}
	for _, typ := range reachableTypes(reflect.TypeFor[render.RenderResult]()) {
		if decoded[typ.PkgPath()+"."+typ.Name()] {
			t.Errorf("a render result reaches the decoded type %v", typ)
		}
	}
}
