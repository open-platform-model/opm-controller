package status

import (
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/fluxcd/pkg/runtime/conditions"
	"github.com/stretchr/testify/assert"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	releasesv1alpha1 "github.com/open-platform-model/opm-controller/api/v1alpha1"
)

// A second pass with the same long message changes nothing.
func TestMarkingALongMessageTwiceChangesNothing(t *testing.T) {
	long := strings.Repeat(strings.Repeat("x", 99)+"\n", 500)
	for name, mark := range map[string]func(conditions.Setter){
		"stalled":     func(o conditions.Setter) { MarkStalled(o, RenderFailedReason, "%s", long) },
		"reconciling": func(o conditions.Setter) { MarkReconciling(o, "Progressing", "%s", long) },
		"not ready":   func(o conditions.Setter) { MarkNotReady(o, RenderFailedReason, "%s", long) },
		"ready":       func(o conditions.Setter) { MarkReady(o, "%s", long) },
		"healthy": func(o conditions.Setter) {
			MarkHealthy(o, metav1.ConditionFalse, NotRolledOutReason, "%s", long)
		},
	} {
		obj := &releasesv1alpha1.ModuleInstance{}
		mark(obj)
		then := metav1.NewTime(time.Now().Add(-time.Hour))
		for i := range obj.Status.Conditions {
			obj.Status.Conditions[i].LastTransitionTime = then
		}
		mark(obj)
		for _, c := range obj.Status.Conditions {
			assert.True(t, c.LastTransitionTime.Equal(&then), "%s: %s moved", name, c.Type)
		}
	}
}

func TestEventNoteKeepsWholeCharacters(t *testing.T) {
	note := EventNote(strings.Repeat("é", 2000))
	assert.LessOrEqual(t, len(note), eventNoteLimit)
	assert.True(t, utf8.ValidString(note))
}
