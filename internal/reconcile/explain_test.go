package reconcile

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	oerrors "github.com/open-platform-model/library/opm/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	releasesv1alpha1 "github.com/open-platform-model/opm-controller/api/v1alpha1"
	"github.com/open-platform-model/opm-controller/internal/render"
)

func TestExplainRender(t *testing.T) {
	scheme := runtime.NewScheme()
	if err := releasesv1alpha1.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	off := false
	platform := func(ready metav1.ConditionStatus) *releasesv1alpha1.Platform {
		p := &releasesv1alpha1.Platform{
			ObjectMeta: metav1.ObjectMeta{Name: "cluster"},
			Spec: releasesv1alpha1.PlatformSpec{Registry: map[string]releasesv1alpha1.Subscription{
				"opmodel.dev/catalogs/opm@v4": {Version: "4.0.0", Enable: &off},
			}},
		}
		if ready != "" {
			p.Status.Conditions = []metav1.Condition{{Type: "Ready", Status: ready, Reason: "BuildFailed"}}
		}
		return p
	}
	demand := &oerrors.UnresolvedDemandsError{Demands: []oerrors.UnresolvedDemand{
		{Component: "a", FQN: "opmodel.dev/catalogs/opm/resources/config@v1", Kind: "resource"},
		{Component: "b", FQN: "example.com/other/resources/x@v1", Kind: "resource"},
	}}
	tests := []struct {
		name string
		plat *releasesv1alpha1.Platform
		err  error
		want []string
	}{
		{"no platform", nil, render.ErrPlatformNotReady,
			[]string{"Platform cluster does not exist", "kubectl get platform cluster"}},
		{"not ready", platform(metav1.ConditionFalse), render.ErrPlatformNotReady,
			[]string{"Platform cluster is not ready (BuildFailed)", "kubectl get platform cluster"}},
		{"not built", platform(""), render.ErrPlatformNotReady, []string{"Platform cluster is not built yet"}},
		{"disabled and missing", platform(metav1.ConditionTrue), fmt.Errorf("render refused: %w", demand),
			[]string{
				"catalog opmodel.dev/catalogs/opm@v4 disabled",
				"No enabled catalog or provider of Platform cluster has example.com/other/resources/x@v1",
				"kubectl get platform cluster -o yaml",
			}},
		{"old build", platform(metav1.ConditionFalse), fmt.Errorf("render refused: %w", demand),
			[]string{"an older build of it may be in use"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			builder := fake.NewClientBuilder().WithScheme(scheme)
			if tt.plat != nil {
				builder = builder.WithObjects(tt.plat)
			}
			got := explainRender(context.Background(), builder.Build(), tt.err)
			for _, want := range tt.want {
				if !strings.Contains(got.Error(), want) {
					t.Errorf("message lacks %q:\n%s", want, got)
				}
			}
			if !errors.Is(got, tt.err) {
				t.Error("the cause is lost")
			}
		})
	}
}

// A hint is given only when it is certain.
func TestDemandNoteAdvisesOnlyWhatIsCertain(t *testing.T) {
	off, on := false, true
	demand := []oerrors.UnresolvedDemand{{Component: "a", FQN: "example.com/opm/resources/config@v1"}}
	platform := func(spec map[string]releasesv1alpha1.Subscription, claimed ...string) *releasesv1alpha1.Platform {
		p := &releasesv1alpha1.Platform{
			ObjectMeta: metav1.ObjectMeta{Name: "cluster"},
			Spec:       releasesv1alpha1.PlatformSpec{Registry: spec},
		}
		for _, c := range claimed {
			p.Status.Registry = append(p.Status.Registry, releasesv1alpha1.ResolvedRegistryEntry{Catalog: c})
		}
		return p
	}
	tests := []struct {
		name string
		plat *releasesv1alpha1.Platform
	}{
		{"another major enabled", platform(map[string]releasesv1alpha1.Subscription{
			"example.com/opm@v3": {Enable: &off}, "example.com/opm@v4": {Enable: &on},
		})},
		{"two majors off", platform(map[string]releasesv1alpha1.Subscription{
			"example.com/opm@v3": {Enable: &off}, "example.com/opm@v4": {Enable: &off},
		})},
		{"another major from a claim", platform(map[string]releasesv1alpha1.Subscription{
			"example.com/opm@v3": {Enable: &off},
		}, "example.com/opm@v4")},
		{"catalog from a claim", platform(nil, "example.com/opm@v4")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			note := demandNote(tt.plat, nil, demand)
			if strings.Contains(note, "to true") || strings.Contains(note, "add it") {
				t.Errorf("advice that is not certain: %s", note)
			}
			if !strings.Contains(note, "has example.com/opm/resources/config@v1: see kubectl get platform cluster -o yaml") {
				t.Errorf("note lacks what is missing: %s", note)
			}
		})
	}
}

func TestNameOwners(t *testing.T) {
	scheme := runtime.NewScheme()
	if err := releasesv1alpha1.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	const known = "11111111-1111-1111-1111-111111111111"
	const unknown = "22222222-2222-2222-2222-222222222222"
	const packaged = "33333333-3333-3333-3333-333333333333"
	mi := &releasesv1alpha1.ModuleInstance{
		ObjectMeta: metav1.ObjectMeta{Namespace: "ma", Name: "m1"},
		Status:     releasesv1alpha1.ModuleInstanceStatus{InstanceUUID: known},
	}
	pkg := &releasesv1alpha1.ModulePackage{
		ObjectMeta: metav1.ObjectMeta{Namespace: "ma", Name: "p1"},
		Status:     releasesv1alpha1.ModulePackageStatus{InstanceUUID: packaged},
	}
	reader := fake.NewClientBuilder().WithScheme(scheme).WithObjects(mi, pkg).Build()
	other := identityOwner{namespace: "ma", name: "m2"}
	self := ownerOf(mi)
	const move = "ConfigMap/ma/x belongs to module instance " + known +
		"; to move it to this instance, remove it from module instance " + known +
		", then annotate it opmodel.dev/adopt=" + unknown
	tests := []struct {
		name string
		self identityOwner
		in   string
		want string
	}{
		{"another instance", other, move, "ConfigMap/ma/x belongs to module instance ma/m1; " +
			"to move it to this instance, remove it from module instance ma/m1, then annotate it opmodel.dev/adopt=" + unknown},
		{"own earlier identity", self, move, "ConfigMap/ma/x belongs to an earlier identity of this instance; " +
			"to take it over, annotate it opmodel.dev/adopt=" + unknown},
		{"own, left in place", self, "ConfigMap/ma/x belongs to module instance " + known + ", not this one; left in place",
			"ConfigMap/ma/x belongs to an earlier identity of this instance, not this one; left in place: " +
				"delete it yourself if nothing needs it"},
		{"in brackets", other, "y names another instance (" + known + ")", "y names another instance (ma/m1)"},
		{"own, in brackets", self, "y names another instance (" + known + ")", "y names " + earlierIdentity},
		{"a package", other, "z belongs to module instance " + packaged, "z belongs to ModulePackage ma/p1"},
		{"nobody", other, "z belongs to module instance " + unknown, "z belongs to module instance " + unknown},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := nameOwners(context.Background(), reader, tt.self, []string{tt.in})[0]; got != tt.want {
				t.Errorf("got  %q\nwant %q", got, tt.want)
			}
		})
	}
}

// Many unresolved demands: the note names few, the event note keeps whole
// lines, the count and the note.
func TestExplainRenderStaysSmall(t *testing.T) {
	scheme := runtime.NewScheme()
	if err := releasesv1alpha1.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	demands := &oerrors.UnresolvedDemandsError{}
	for i := range 600 {
		demands.Demands = append(demands.Demands, oerrors.UnresolvedDemand{
			Component: fmt.Sprintf("c%03d", i), FQN: fmt.Sprintf("example.com/x/resources/r%03d@v1", i), Kind: "resource",
		})
	}
	plat := &releasesv1alpha1.Platform{ObjectMeta: metav1.ObjectMeta{Name: "cluster"}}
	reader := fake.NewClientBuilder().WithScheme(scheme).WithObjects(plat).Build()

	got := explainRender(context.Background(), reader, render.ExplainedGenerated(context.Background(), demands, ""))

	text := got.Error()
	if len(text) > releasesv1alpha1.MaxConditionMessage || !strings.Contains(text, "r004@v1 and 595 more") {
		t.Errorf("message of %d bytes:\n%.3000s", len(text), text)
	}
	note := render.EventNote(got)
	if len(note) > 1024 || !strings.Contains(note, "and 595 more: see kubectl get platform cluster -o yaml") {
		t.Errorf("event note of %d bytes:\n%s", len(note), note)
	}
}

func TestExplainRenderNamesTheSkewPolicy(t *testing.T) {
	got := explainRender(context.Background(), nil, &oerrors.SkewError{Path: "p@v1", ModuleVersion: "v2", PlatformVersion: "v1"})
	if !strings.Contains(got.Error(), "spec.skewPolicy is Refuse") {
		t.Errorf("message = %q", got)
	}
}

// A contract that a claim provides from a catalog the Platform switched off
// names that catalog, also when the contract belongs to another one.
func TestDemandNoteNamesTheDisabledProvider(t *testing.T) {
	off := false
	plat := &releasesv1alpha1.Platform{
		ObjectMeta: metav1.ObjectMeta{Name: "cluster"},
		Spec: releasesv1alpha1.PlatformSpec{Registry: map[string]releasesv1alpha1.Subscription{
			"example.com/backup@v0": {Enable: &off},
		}},
	}
	claims := []releasesv1alpha1.TransformerRegistration{{Spec: releasesv1alpha1.TransformerRegistrationSpec{
		Catalog: "example.com/backup@v0", Provides: []string{"example.com/opm/traits/backup@v1"},
	}}}
	note := demandNote(plat, claims, []oerrors.UnresolvedDemand{{FQN: "example.com/opm/traits/backup@v1"}})
	if want := `set spec.registry["example.com/backup@v0"].enable to true`; !strings.Contains(note, want) {
		t.Fatalf("note = %q, want %q in it", note, want)
	}
}
