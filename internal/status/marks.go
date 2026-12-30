package status

import (
	"fmt"
	"strings"

	"github.com/open-platform-model/library/opm/k8s/labels"
)

// InvalidMarkReason is the reason of the event that names the objects whose
// opmodel.dev/keep annotation has a value that is not allowed.
const InvalidMarkReason = "InvalidMark"

// maxMarkValue bounds what a message repeats of a mark's value, in characters.
const maxMarkValue = 40

// WrongMark is one object with such a value.
type WrongMark struct {
	// Object is <Kind>/<namespace>/<name>, or <Kind>/<name> when the object is
	// cluster-scoped.
	Object string

	// Value is the value as written.
	Value string
}

// InvalidMarkNote is the note of an InvalidMark event: how many objects have a
// value that is not allowed, each with its value, and the allowed ones. It
// names at most ten objects, and fewer when they would take the note past the
// event note limit; the rest is a count.
func InvalidMarkNote(marks []WrongMark) string {
	const allowed = ` Allowed are "true" and "false". Each object is kept until it is corrected.`
	named := make([]string, len(marks))
	for i, mark := range marks {
		named[i] = mark.Object + " has " + QuoteMark(mark.Value)
	}
	head := fmt.Sprintf("The annotation %s has a value that is not allowed on %d object(s): ", labels.AnnotationKeep, len(marks))
	return listMessagesWithin(eventNoteLimit-len(allowed), head, named) + allowed
}

// QuoteMark quotes the value of a mark on one line and cuts a long one.
func QuoteMark(value string) string {
	if runes := []rune(value); len(runes) > maxMarkValue {
		value = string(runes[:maxMarkValue]) + "..."
	}
	return fmt.Sprintf("%q", strings.ToValidUTF8(value, "?"))
}
