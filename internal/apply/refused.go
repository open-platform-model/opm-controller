package apply

import (
	"errors"
	"fmt"
	"net/http"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
)

// CompareError is a dry-run that failed, so that one object could not be
// compared with the render.
type CompareError struct {
	// Object names the object as `Kind namespace/name`.
	Object string
	Err    error
}

func (e *CompareError) Error() string {
	return fmt.Sprintf("dry-run diff for %s: %v", e.Object, e.Err)
}

func (e *CompareError) Unwrap() error { return e.Err }

// RefusedForGood reports whether err is an answer of the API server that the
// next try gets again until somebody changes something: a right that is
// missing, a policy that denies, an object that is not valid. A timeout, a
// server error, a webhook that does not answer, a conflict and an object that
// is not found can pass by themselves.
func RefusedForGood(err error) bool {
	var status apierrors.APIStatus
	if !errors.As(err, &status) {
		return false
	}
	switch status.Status().Code {
	case http.StatusBadRequest, http.StatusForbidden, http.StatusMethodNotAllowed,
		http.StatusRequestEntityTooLarge, http.StatusUnprocessableEntity:
		return true
	default:
		return false
	}
}
