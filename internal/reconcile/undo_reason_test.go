package reconcile

import (
	"errors"
	"fmt"
	"testing"

	apierrors "k8s.io/apimachinery/pkg/api/errors"

	"github.com/open-platform-model/opm-controller/internal/apply"
)

// The condition names why an edit stays, and never the message of the error,
// which can quote a value.
func TestBecauseOfNamesTheReasonAndNoMessage(t *testing.T) {
	for want, err := range map[string]error{
		": Conflict":                            fmt.Errorf("wrapped: %w", apierrors.NewApplyConflict(nil, "secret")),
		": its data is on the disk it uses now": &apply.DiskRefusalError{},
		"":                                      errors.New("secret"),
	} {
		if got := becauseOf(err); got != want {
			t.Errorf("becauseOf(%v) = %q, want %q", err, got, want)
		}
	}
}
