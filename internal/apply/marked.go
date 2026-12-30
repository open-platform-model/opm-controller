package apply

import "github.com/open-platform-model/library/opm/k8s/ownership"

// MarkedKeptError says that an apply left an object as it is where a forced
// recreate would have deleted it: the object is marked with opmodel.dev/keep.
type MarkedKeptError struct {
	Object ownership.Object
}

func (e *MarkedKeptError) Error() string { return "" }
