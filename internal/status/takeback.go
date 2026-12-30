package status

import (
	"fmt"
	"strings"
)

// FieldsTakenBackNote is the note of a FieldsTakenBack event. taken holds one
// text for each object. The note ends after a whole one when they do not all
// fit in an event, with the number of the others.
func FieldsTakenBackNote[T fmt.Stringer](taken []T) string {
	const separator = "; "
	var b strings.Builder
	b.WriteString("Took back for the apply: ")
	for i, t := range taken {
		text := t.String()
		if i > 0 {
			text = separator + text
		}
		left := len(taken) - i - 1
		tail := ""
		if left > 0 {
			tail = moreObjects(left)
		}
		if i > 0 && b.Len()+len(text)+len(tail) > eventNoteLimit {
			b.WriteString(moreObjects(left + 1))
			break
		}
		b.WriteString(text)
	}
	return b.String()
}

func moreObjects(n int) string { return fmt.Sprintf("; and %d more object(s)", n) }
