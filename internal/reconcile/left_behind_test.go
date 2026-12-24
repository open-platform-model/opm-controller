package reconcile

import (
	"context"
	"strings"
	"testing"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	"k8s.io/client-go/tools/events"

	"github.com/open-platform-model/library/opm/k8s/ownership"

	releasesv1alpha1 "github.com/open-platform-model/opm-controller/api/v1alpha1"
	"github.com/open-platform-model/opm-controller/internal/apply"
)

// One LeftBehind event per run: Normal when only kinds OPM never deletes were
// left, Warning with the ownership skips first otherwise, none when nothing
// was left.
func TestReportLeftBehind(t *testing.T) {
	ns := apply.LeftBehind{
		Entry:   releasesv1alpha1.InventoryEntry{Kind: "Namespace", Name: "team-a"},
		Reason:  ownership.SkipSafetyExcluded,
		Message: "Namespace/team-a is a Namespace, which OPM never deletes; left in place",
	}
	adopted := apply.LeftBehind{
		Entry:   releasesv1alpha1.InventoryEntry{Kind: "ConfigMap", Namespace: "team-a", Name: "shared"},
		Reason:  ownership.SkipAdoptedElsewhere,
		Message: "ConfigMap/team-a/shared is being adopted by module instance u-2, not this one; left in place",
	}
	tests := []struct {
		name string
		left []apply.LeftBehind
		want string // prefix of the one event; empty for none
	}{
		{"nothing left", nil, ""},
		{"only a Namespace", []apply.LeftBehind{ns}, "Normal LeftBehind Left 1 object(s) in the cluster: Namespace/team-a"},
		{
			"a Namespace and an adopted object", []apply.LeftBehind{ns, adopted},
			"Warning LeftBehind Left 2 object(s) in the cluster: ConfigMap/team-a/shared is being adopted",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := events.NewFakeRecorder(4)
			reportLeftBehind(context.Background(), nil, rec, deletingMR("", ""), "Delete", tt.left)
			got := drainEvents(rec)
			if tt.want == "" {
				if len(got) != 0 {
					t.Fatalf("events = %v, want none", got)
				}
				return
			}
			if len(got) != 1 || !strings.HasPrefix(got[0], tt.want) {
				t.Fatalf("events = %v, want one with prefix %q", got, tt.want)
			}
			if !strings.Contains(got[0], ns.Message) {
				t.Fatalf("event %q lacks the Namespace's message", got[0])
			}
		})
	}
}

// The event names the other owner of a left object, not its identity.
func TestReportLeftBehindNamesTheOwner(t *testing.T) {
	const id = "11111111-1111-1111-1111-111111111111"
	scheme := runtime.NewScheme()
	if err := releasesv1alpha1.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	owner := &releasesv1alpha1.ModuleInstance{
		ObjectMeta: metav1.ObjectMeta{Namespace: "ma", Name: "m1"},
		Status:     releasesv1alpha1.ModuleInstanceStatus{InstanceUUID: id},
	}
	reader := fake.NewClientBuilder().WithScheme(scheme).WithObjects(owner).Build()
	rec := events.NewFakeRecorder(4)

	reportLeftBehind(context.Background(), reader, rec, deletingMR("", ""), "Delete", []apply.LeftBehind{{
		Reason:  ownership.SkipOwnerMismatch,
		Message: "ConfigMap/ma/x belongs to module instance " + id + ", not this one; left in place",
	}})

	got := drainEvents(rec)
	if len(got) != 1 || !strings.Contains(got[0], "belongs to module instance ma/m1, not this one") {
		t.Fatalf("events = %v", got)
	}
}
