package status

import (
	"strings"
	"testing"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/client-go/tools/events"
)

func TestCutNotes(t *testing.T) {
	fake := events.NewFakeRecorder(1)
	CutNotes(fake).Eventf(&corev1.ConfigMap{}, nil, corev1.EventTypeWarning, "ApplyFailed", "Apply",
		"apply failed: %s", strings.Repeat("x", 4000))
	got := <-fake.Events
	note := strings.TrimPrefix(got, "Warning ApplyFailed ")
	if len(note) != eventNoteLimit || !strings.HasPrefix(note, "apply failed: x") || !strings.HasSuffix(note, "...") {
		t.Fatalf("note of %d bytes: %q", len(note), got)
	}
}
