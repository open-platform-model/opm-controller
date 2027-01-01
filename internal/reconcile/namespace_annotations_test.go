package reconcile

import (
	"context"
	"errors"
	"strings"
	"testing"

	"sigs.k8s.io/controller-runtime/pkg/client"

	releasesv1alpha1 "github.com/open-platform-model/opm-controller/api/v1alpha1"
)

// failingReader is a cluster whose namespaces cannot be read.
type failingReader struct{ client.Reader }

func (failingReader) Get(context.Context, client.ObjectKey, client.Object, ...client.GetOption) error {
	return errors.New("the server is not there")
}

// spec.suspend alone suspends, so that an object the user stopped is not
// reported as failed while its namespace cannot be read.
func TestSuspensionOfUnreadNamespace(t *testing.T) {
	s, err := SuspensionOf(context.Background(), failingReader{}, failingReader{}, "shop", true)
	if err != nil || !s.Suspended || s.ByNamespace || s.Message != "Reconciliation is suspended" {
		t.Errorf("with spec.suspend: %+v, %v", s, err)
	}
	if s, err := SuspensionOf(context.Background(), failingReader{}, failingReader{}, "shop", false); err == nil {
		t.Errorf("without spec.suspend: %+v and no error, want the error", s)
	}
}

// The event about objects that stay names what kept them. A value that is not
// allowed keeps them too, and is not called "false".
func TestKeptBecause(t *testing.T) {
	for name, tt := range map[string]struct {
		decision releasesv1alpha1.PruneStatus
		want     string
		not      string
	}{
		"spec":        {releasesv1alpha1.PruneStatus{From: pruneFromSpec}, "spec.prune is false", "annotation"},
		"annotation":  {releasesv1alpha1.PruneStatus{From: pruneFromNamespace}, `namespace shop is "false"`, "not allowed"},
		"wrong value": {releasesv1alpha1.PruneStatus{From: pruneFromNamespace, Message: "wrong"}, "namespace shop has a value that is not allowed", `"false"`},
		"default":     {releasesv1alpha1.PruneStatus{From: pruneFromDefault}, "neither spec.prune nor", `"false"`},
	} {
		t.Run(name, func(t *testing.T) {
			got := keptBecause(tt.decision, "shop")
			if !strings.Contains(got, tt.want) || strings.Contains(got, tt.not) {
				t.Errorf("got %q, want %q and not %q", got, tt.want, tt.not)
			}
		})
	}
}
