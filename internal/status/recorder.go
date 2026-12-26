package status

import (
	"fmt"

	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/tools/events"
)

// CutNotes returns a recorder that cuts every note to the length an event may
// have (EventNote). The API server rejects a longer event, so without the cut
// the longest errors write no event at all.
func CutNotes(recorder events.EventRecorder) events.EventRecorder {
	return cuttingRecorder{recorder}
}

type cuttingRecorder struct{ recorder events.EventRecorder }

func (c cuttingRecorder) Eventf(
	regarding, related runtime.Object, eventtype, reason, action, note string, args ...any,
) {
	c.recorder.Eventf(regarding, related, eventtype, reason, action, "%s", EventNote(fmt.Sprintf(note, args...)))
}
