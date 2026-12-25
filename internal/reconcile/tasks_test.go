package reconcile

import (
	"testing"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	releasesv1alpha1 "github.com/open-platform-model/opm-controller/api/v1alpha1"
)

// An older cli applies without writing status.tasks, so a record can be older
// than the last applied render.
func TestSpentTasksIgnoresAnOlderRecordOfTheAppliedRender(t *testing.T) {
	job := &unstructured.Unstructured{Object: map[string]any{
		"apiVersion": "batch/v1", "kind": "Job",
		"metadata": map[string]any{"namespace": "apps", "name": "migrate"},
		"spec":     map[string]any{"ttlSecondsAfterFinished": int64(1)},
	}}
	now := []releasesv1alpha1.TaskRecord{{Namespace: "apps", Name: "migrate", Digest: "new"}}
	old := []releasesv1alpha1.TaskRecord{{Namespace: "apps", Name: "migrate", Digest: "old"}}
	missing := []*unstructured.Unstructured{job}

	if got := spentTasks(missing, now, old, true); len(got) != 1 {
		t.Errorf("same render: spent = %d, want the Job", len(got))
	}
	if got := spentTasks(missing, now, old, false); len(got) != 0 {
		t.Errorf("changed render and changed task: spent = %d, want none", len(got))
	}
}
