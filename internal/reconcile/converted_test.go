package reconcile

import (
	"errors"
	"testing"

	"cuelang.org/go/cue/cuecontext"

	k8sinventory "github.com/open-platform-model/library/opm/k8s/inventory"
	"github.com/open-platform-model/library/opm/k8s/object"
	"github.com/open-platform-model/library/opm/kernel"

	releasesv1alpha1 "github.com/open-platform-model/opm-controller/api/v1alpha1"
	"github.com/open-platform-model/opm-controller/internal/inventory"
	"github.com/open-platform-model/opm-controller/internal/render"
	"github.com/open-platform-model/opm-controller/internal/status"
)

// convertTestTransformer is the transformer every test object of this file
// names as the one that rendered it.
const convertTestTransformer = "opmodel.dev/catalogs/opm/transformers/config-map@v4"

// convertTestResource builds one rendered object as the kernel returns it:
// the JSON that CUE exports for src, rendered by the component "web" of the
// instance "app" with convertTestTransformer.
func convertTestResource(t *testing.T, src string) *kernel.Compiled {
	t.Helper()
	v := cuecontext.New().CompileString(src)
	if err := v.Err(); err != nil {
		t.Fatalf("compiling %q: %v", src, err)
	}
	b, err := v.MarshalJSON()
	if err != nil {
		t.Fatalf("exporting %q to JSON: %v", src, err)
	}
	return &kernel.Compiled{JSON: b, Instance: "app", Component: "web", Transformer: convertTestTransformer}
}

// convertTestResources builds one rendered object per source, in order.
func convertTestResources(t *testing.T, srcs ...string) []*kernel.Compiled {
	t.Helper()
	out := make([]*kernel.Compiled, 0, len(srcs))
	for _, src := range srcs {
		out = append(out, convertTestResource(t, src))
	}
	return out
}

// TestConvertRender_DropsResources checks that convertRender drops the
// rendered resources on every exit, so a caller that releases its render
// slot after convertRender holds no JSON of the render without a slot.
func TestConvertRender_DropsResources(t *testing.T) {
	t.Run("success", func(t *testing.T) {
		result := &render.RenderResult{Resources: convertTestResources(t,
			`{apiVersion: "v1", kind: "ConfigMap", metadata: name: "a"}`,
		)}
		converted, err := convertRender(result)
		if err != nil {
			t.Fatalf("convertRender: %v", err)
		}
		if result.Resources != nil {
			t.Fatal("the rendered resources must be dropped on success")
		}
		if len(converted.resources) != 1 || converted.digest == "" {
			t.Fatalf("want one converted resource and a digest, got %d and %q", len(converted.resources), converted.digest)
		}
	})

	t.Run("export failure", func(t *testing.T) {
		result := &render.RenderResult{Resources: convertTestResources(t, `[{kind: "ConfigMap"}]`)}
		_, err := convertRender(result)
		if _, ok := errors.AsType[*conversionError](err); !ok {
			t.Fatalf("want a conversionError for JSON that is not an object, got %v", err)
		}
		if result.Resources != nil {
			t.Fatal("the rendered resources must be dropped on a conversion failure too")
		}
	})
}

// TestConvertRender_OneExport checks that the digest and the apply objects
// come from one export: the digest is the library's RenderDigest over
// object.Export of the same compiled objects, and the apply objects are that
// export's objects in input order.
func TestConvertRender_OneExport(t *testing.T) {
	compiled := convertTestResources(t,
		`{apiVersion: "v1", kind: "Service", metadata: {name: "b", namespace: "x"}}`,
		`{apiVersion: "v1", kind: "ConfigMap", metadata: {name: "a", namespace: "x"}, data: k: "v"}`,
	)
	want, err := object.Export(compiled)
	if err != nil {
		t.Fatalf("object.Export: %v", err)
	}

	converted, err := convertRender(&render.RenderResult{Resources: compiled})
	if err != nil {
		t.Fatalf("convertRender: %v", err)
	}
	wantDigest, err := k8sinventory.RenderDigest(want)
	if err != nil {
		t.Fatalf("RenderDigest: %v", err)
	}
	if got := converted.digest; got != wantDigest {
		t.Fatalf("digest: got %q, want %q", got, wantDigest)
	}
	if len(converted.resources) != 2 {
		t.Fatalf("want 2 apply objects, got %d", len(converted.resources))
	}
	for i, name := range []string{"b", "a"} {
		if got := converted.resources[i].GetName(); got != name {
			t.Fatalf("apply object %d: got %q, want %q (input order)", i, got, name)
		}
	}
}

// TestConvertRender_DecodeFailure pins the reason and the exact message of a
// failed export: JSON of one compiled object that does not decode to an
// object, and a nil entry, are apply failures named "converting resources"
// that name the component and the transformer of that object. The rendered
// resources are dropped.
func TestConvertRender_DecodeFailure(t *testing.T) {
	const prefix = `converting resources: converting the object of component "web", transformer "` +
		convertTestTransformer + `" to unstructured: `
	tests := []struct {
		name     string
		compiled func(t *testing.T) []*kernel.Compiled
		want     string
	}{
		{
			name:     "a list",
			compiled: func(t *testing.T) []*kernel.Compiled { return convertTestResources(t, `[{kind: "ConfigMap"}]`) },
			want:     prefix + "json: cannot unmarshal array into Go value of type map[string]interface {}",
		},
		{
			name:     "a string",
			compiled: func(t *testing.T) []*kernel.Compiled { return convertTestResources(t, `"ConfigMap"`) },
			want:     prefix + "json: cannot unmarshal string into Go value of type map[string]interface {}",
		},
		{
			name:     "null",
			compiled: func(t *testing.T) []*kernel.Compiled { return convertTestResources(t, `null`) },
			want:     prefix + "the JSON is not an object",
		},
		{
			name: "a nil entry after a good object",
			compiled: func(t *testing.T) []*kernel.Compiled {
				return []*kernel.Compiled{
					convertTestResource(t, `{apiVersion: "v1", kind: "ConfigMap", metadata: name: "a"}`),
					nil,
				}
			},
			want: `converting resources: converting the object of component "", transformer "" to unstructured: nil entry`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := &render.RenderResult{Resources: tt.compiled(t)}
			_, err := convertRender(result)
			convErr, ok := errors.AsType[*conversionError](err)
			if !ok {
				t.Fatalf("want a conversionError, got %v", err)
			}
			if convErr.reason != status.ApplyFailedReason {
				t.Fatalf("want reason %q, got %q", status.ApplyFailedReason, convErr.reason)
			}
			if err.Error() != tt.want {
				t.Fatalf("message:\n got %q\nwant %q", err.Error(), tt.want)
			}
			if result.Resources != nil {
				t.Fatal("the rendered resources must be dropped on a decode failure")
			}
		})
	}
}

// TestConvertRender_EntriesFromTheOneExport checks that the inventory entries
// come from the same export as the apply objects: one entry per object, in
// input order, equal to the entry of each object of object.Export over the
// same compiled objects, and built after the rendered resources are dropped.
func TestConvertRender_EntriesFromTheOneExport(t *testing.T) {
	compiled := convertTestResources(t,
		`{apiVersion: "apps/v1", kind: "Deployment", metadata: {name: "nginx", namespace: "default", labels: "component.opmodel.dev/name": "web"}}`,
		`{apiVersion: "v1", kind: "Namespace", metadata: name: "team"}`,
		`{apiVersion: "v1", kind: "ConfigMap", metadata: {name: "a", namespace: "x"}, data: k: "v"}`,
	)

	result := &render.RenderResult{Resources: compiled}
	converted, err := convertRender(result)
	if err != nil {
		t.Fatalf("convertRender: %v", err)
	}
	if result.Resources != nil {
		t.Fatal("the rendered resources must be dropped once converted")
	}
	if len(converted.entries) != 3 {
		t.Fatalf("want 3 entries, got %d", len(converted.entries))
	}

	exported, err := object.Export(compiled)
	if err != nil {
		t.Fatalf("object.Export: %v", err)
	}
	for i, e := range exported {
		if want := inventory.FromEntry(k8sinventory.NewEntry(e.Object)); converted.entries[i] != want {
			t.Fatalf("entry %d: got %+v, want %+v", i, converted.entries[i], want)
		}
	}

	if want := (releasesv1alpha1.InventoryEntry{
		Group: "apps", Kind: "Deployment", Version: "v1", Namespace: "default", Name: "nginx", Component: "web",
	}); converted.entries[0] != want {
		t.Fatalf("deployment entry: got %+v, want %+v", converted.entries[0], want)
	}
	if want := (releasesv1alpha1.InventoryEntry{Kind: "Namespace", Version: "v1", Name: "team"}); converted.entries[1] != want {
		t.Fatalf("namespace entry: got %+v, want %+v", converted.entries[1], want)
	}
}

// TestRenderDigestFailure maps a failure of the library's RenderDigest to a
// render failure at the step an export failure uses.
func TestRenderDigestFailure(t *testing.T) {
	cause := errors.New("object 0: not a single JSON object")
	err := renderDigestFailure(cause)
	if err.reason != status.RenderFailedReason {
		t.Fatalf("want reason %q, got %q", status.RenderFailedReason, err.reason)
	}
	if want := "computing render digest: " + cause.Error(); err.Error() != want {
		t.Fatalf("message:\n got %q\nwant %q", err.Error(), want)
	}
	if !errors.Is(err, cause) {
		t.Fatal("the cause must stay reachable")
	}
}

// TestConvertRender_RenderDigestIsOrderIndependent pins that the same
// rendered objects in another order record the same render digest.
func TestConvertRender_RenderDigestIsOrderIndependent(t *testing.T) {
	const (
		service   = `{apiVersion: "v1", kind: "Service", metadata: {name: "b", namespace: "x"}, spec: ports: [{port: 80}]}`
		configMap = `{apiVersion: "v1", kind: "ConfigMap", metadata: {name: "a", namespace: "x"}, data: k: "v"}`
	)
	digestOf := func(srcs ...string) string {
		t.Helper()
		converted, err := convertRender(&render.RenderResult{Resources: convertTestResources(t, srcs...)})
		if err != nil {
			t.Fatalf("convertRender: %v", err)
		}
		return converted.digest
	}
	forward := digestOf(service, configMap)
	if forward == "" {
		t.Fatal("want a render digest")
	}
	if reversed := digestOf(configMap, service); reversed != forward {
		t.Fatalf("object order moved the render digest: %q vs %q", reversed, forward)
	}
}

// TestConvertRender_RenderDigestFollowsContent pins that a change of an
// object's name, spec or a label other than managed-by moves the render
// digest.
func TestConvertRender_RenderDigestFollowsContent(t *testing.T) {
	digestOf := func(src string) string {
		t.Helper()
		converted, err := convertRender(&render.RenderResult{Resources: convertTestResources(t, src)})
		if err != nil {
			t.Fatalf("convertRender: %v", err)
		}
		return converted.digest
	}
	base := digestOf(`{apiVersion: "v1", kind: "Service", metadata: {name: "a", namespace: "x", labels: app: "web"}, spec: ports: [{port: 80}]}`)
	for name, src := range map[string]string{
		"name":  `{apiVersion: "v1", kind: "Service", metadata: {name: "b", namespace: "x", labels: app: "web"}, spec: ports: [{port: 80}]}`,
		"spec":  `{apiVersion: "v1", kind: "Service", metadata: {name: "a", namespace: "x", labels: app: "web"}, spec: ports: [{port: 81}]}`,
		"label": `{apiVersion: "v1", kind: "Service", metadata: {name: "a", namespace: "x", labels: app: "api"}, spec: ports: [{port: 80}]}`,
	} {
		t.Run(name, func(t *testing.T) {
			if digestOf(src) == base {
				t.Fatalf("a changed %s must move the render digest", name)
			}
		})
	}
}

// TestConvertRender_RenderDigestIgnoresTheRuntimeName pins that the render
// digest the controller records leaves out the managed-by value, so the cli
// (opm-cli) and the controller (opm-controller) digest one render alike, while
// any other label still counts.
func TestConvertRender_RenderDigestIgnoresTheRuntimeName(t *testing.T) {
	digestWith := func(labels string) string {
		t.Helper()
		src := `{apiVersion: "v1", kind: "ConfigMap", metadata: {name: "a", namespace: "x", labels: {` + labels + `}}}`
		converted, err := convertRender(&render.RenderResult{Resources: convertTestResources(t, src)})
		if err != nil {
			t.Fatalf("convertRender: %v", err)
		}
		return converted.digest
	}
	controller := digestWith(`"app.kubernetes.io/managed-by": "opm-controller"`)
	cli := digestWith(`"app.kubernetes.io/managed-by": "opm-cli"`)
	if controller != cli {
		t.Fatalf("renders that differ only in managed-by digest differently: %q vs %q", controller, cli)
	}
	other := digestWith(`"app.kubernetes.io/managed-by": "opm-controller", app: "web"`)
	if other == controller {
		t.Fatal("a label other than managed-by must move the render digest")
	}
}

// TestInventoryDigestOf pins the inventory digest the reconcilers record:
// the library's canonical digest of the entries, independent of their order
// and sensitive to their content.
func TestInventoryDigestOf(t *testing.T) {
	a := releasesv1alpha1.InventoryEntry{Group: "apps", Kind: "Deployment", Namespace: "ns", Name: "app", Version: "v1", Component: "web"}
	b := releasesv1alpha1.InventoryEntry{Kind: "Service", Namespace: "ns", Name: "svc", Version: "v1", Component: "web"}

	got := inventoryDigestOf([]releasesv1alpha1.InventoryEntry{a, b})
	if want := k8sinventory.Digest(inventory.ToEntries([]releasesv1alpha1.InventoryEntry{a, b})); got != want {
		t.Fatalf("got %q, want the library's %q", got, want)
	}
	if reversed := inventoryDigestOf([]releasesv1alpha1.InventoryEntry{b, a}); reversed != got {
		t.Fatalf("entry order moved the digest: %q vs %q", reversed, got)
	}
	renamed := b
	renamed.Name = "svc-2"
	if inventoryDigestOf([]releasesv1alpha1.InventoryEntry{a, renamed}) == got {
		t.Fatal("a changed name must move the digest")
	}
}

// TestStaleEntries pins the stale set the reconcilers prune: the library's
// component- and version-blind stale set, in previous order, never nil.
func TestStaleEntries(t *testing.T) {
	deploy := releasesv1alpha1.InventoryEntry{Group: "apps", Kind: "Deployment", Namespace: "ns", Name: "app", Version: "v1", Component: "web"}
	svc := releasesv1alpha1.InventoryEntry{Kind: "Service", Namespace: "ns", Name: "svc", Version: "v1", Component: "web"}
	cm := releasesv1alpha1.InventoryEntry{Kind: "ConfigMap", Namespace: "ns", Name: "cfg", Version: "v1", Component: "web"}

	t.Run("detects stale entries", func(t *testing.T) {
		got := staleEntries([]releasesv1alpha1.InventoryEntry{deploy, svc, cm}, []releasesv1alpha1.InventoryEntry{deploy, cm})
		if len(got) != 1 || got[0] != svc {
			t.Fatalf("got %v, want only %v", got, svc)
		}
	})
	t.Run("no stale entries", func(t *testing.T) {
		got := staleEntries([]releasesv1alpha1.InventoryEntry{deploy}, []releasesv1alpha1.InventoryEntry{deploy})
		if got == nil || len(got) != 0 {
			t.Fatalf("want a non-nil empty stale set, got %#v", got)
		}
	})
	t.Run("a version change leaves nothing stale", func(t *testing.T) {
		moved := deploy
		moved.Version = "v2"
		if got := staleEntries([]releasesv1alpha1.InventoryEntry{deploy}, []releasesv1alpha1.InventoryEntry{moved}); len(got) != 0 {
			t.Fatalf("got %v, want nothing stale", got)
		}
	})
	t.Run("a component rename leaves nothing stale", func(t *testing.T) {
		renamed := deploy
		renamed.Component = "frontend"
		if got := staleEntries([]releasesv1alpha1.InventoryEntry{deploy}, []releasesv1alpha1.InventoryEntry{renamed}); len(got) != 0 {
			t.Fatalf("got %v, want nothing stale", got)
		}
	})
}
