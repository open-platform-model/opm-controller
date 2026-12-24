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
				"no catalog for example.com/other/resources/x@v1",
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

func TestNameOwners(t *testing.T) {
	scheme := runtime.NewScheme()
	if err := releasesv1alpha1.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	const known = "11111111-1111-1111-1111-111111111111"
	const unknown = "22222222-2222-2222-2222-222222222222"
	mi := &releasesv1alpha1.ModuleInstance{
		ObjectMeta: metav1.ObjectMeta{Namespace: "ma", Name: "m1"},
		Status:     releasesv1alpha1.ModuleInstanceStatus{InstanceUUID: known},
	}
	reader := fake.NewClientBuilder().WithScheme(scheme).WithObjects(mi).Build()
	got := nameOwners(context.Background(), reader, []string{
		"ConfigMap/ma/x belongs to module instance " + known + "; annotate it opmodel.dev/adopt=" + known,
		"ConfigMap/ma/y names another instance (" + known + ")",
		"ConfigMap/ma/z belongs to module instance " + unknown,
	})
	want := []string{
		"ConfigMap/ma/x belongs to module instance ma/m1; annotate it opmodel.dev/adopt=" + known,
		"ConfigMap/ma/y names another instance (ma/m1)",
		"ConfigMap/ma/z belongs to module instance " + unknown,
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("got %q, want %q", got[i], want[i])
		}
	}
}
