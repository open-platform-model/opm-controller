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

	// InModule says that the module writes the value and the object in the
	// cluster does not have it: somebody set another one by hand, or the
	// object is a Job that the apply leaves as it is.
	InModule bool
}

// InvalidMarkNote is the note of an InvalidMark event: how many objects have a
// value that is not allowed, each with its value, and the allowed ones. It says
// that an object is kept until the value is corrected only of those that have
// it in the cluster. It names at most ten objects, and fewer when they would
// take the note past the event note limit; the rest is a count.
func InvalidMarkNote(marks []WrongMark) string {
	allowed, inModule := ` Allowed are "true" and "false".`, 0
	named := make([]string, len(marks))
	for i, mark := range marks {
		named[i] = mark.Object + " has " + QuoteMark(mark.Value)
		if mark.InModule {
			named[i] += " in the module"
			inModule++
		}
	}
	switch inModule {
	case 0:
		allowed += " Each object is kept until it is corrected."
	case len(marks):
	default:
		allowed += " Each object with such a value in the cluster is kept until it is corrected."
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
