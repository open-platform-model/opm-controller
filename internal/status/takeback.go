package status

import (
	"fmt"
	"strings"
)

// takenObject is what an apply took back on one object. Short is its text in
// at most limit characters, cut after a whole field.
type takenObject interface {
	fmt.Stringer
	Short(limit int) string
}

// FieldsTakenBackNote is the note of a FieldsTakenBack event. The note ends
// after a whole object when they do not all fit in an event, with the number
// of the others. Only the first object is cut itself when it is too long.
func FieldsTakenBackNote[T takenObject](taken []T) string {
	const (
		head      = "Took back for the apply: "
		separator = "; "
	)
	if len(taken) == 0 {
		return head
	}
	var b strings.Builder
	b.WriteString(head)
	b.WriteString(taken[0].Short(eventNoteLimit - len(head) - len(moreObjects(len(taken)-1))))
	for i, t := range taken[1:] {
		text, left := separator+t.String(), len(taken)-i-2
		if b.Len()+len(text)+len(moreObjects(left)) > eventNoteLimit {
			b.WriteString(moreObjects(left + 1))
			break
		}
		b.WriteString(text)
	}
	return b.String()
}

func moreObjects(n int) string {
	if n == 0 {
		return ""
	}
	return fmt.Sprintf("; and %d more object(s)", n)
}
