package status

// InvalidMarkReason is the reason of the event that names the objects whose
// opmodel.dev/keep annotation has a value that is not allowed.
const InvalidMarkReason = "InvalidMark"

// WrongMark is one object with such a value.
type WrongMark struct {
	// Object is <Kind>/<namespace>/<name>, or <Kind>/<name> when the object is
	// cluster-scoped.
	Object string

	// Value is the value as written.
	Value string
}

// InvalidMarkNote is the note of an InvalidMark event.
func InvalidMarkNote(_ []WrongMark) string {
	return ""
}
