package reconcile

import (
	"testing"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	releasesv1alpha1 "github.com/open-platform-model/opm-controller/api/v1alpha1"
	"github.com/open-platform-model/opm-controller/internal/status"
)

// The recorded module path goes when the CLI applied since, and stays after
// failed applies of the controller.
func TestForgetForeignModulePath(t *testing.T) {
	ready := func(reason string) []metav1.Condition {
		return []metav1.Condition{{Type: status.ReadyCondition, Reason: reason}}
	}
	success := releasesv1alpha1.HistoryEntry{RenderDigest: "mine"}
	failure := releasesv1alpha1.HistoryEntry{RenderDigest: "new", Message: "refused"}
	for name, tc := range map[string]struct {
		history     []releasesv1alpha1.HistoryEntry
		lastApplied string
		conditions  []metav1.Condition
		kept        bool
	}{
		"failures after my success":    {[]releasesv1alpha1.HistoryEntry{failure, success}, "mine", nil, true},
		"no success left in history":   {[]releasesv1alpha1.HistoryEntry{failure}, "mine", nil, true},
		"handed back by the CLI":       {[]releasesv1alpha1.HistoryEntry{success}, "mine", ready(status.ManagedExternallyReason), false},
		"applied by the CLI unwatched": {[]releasesv1alpha1.HistoryEntry{success}, "cli", nil, false},
	} {
		s := releasesv1alpha1.ModuleInstanceStatus{
			History: tc.history, LastAppliedRenderDigest: tc.lastApplied, LastAppliedModulePath: "a@v0",
		}
		forgetForeignModulePath(&s, tc.conditions)
		if (s.LastAppliedModulePath != "") != tc.kept {
			t.Errorf("%s: path %q, want kept = %t", name, s.LastAppliedModulePath, tc.kept)
		}
	}
}
