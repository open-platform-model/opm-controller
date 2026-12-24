package render

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	oerrors "github.com/open-platform-model/library/opm/errors"
	"github.com/open-platform-model/library/opm/kernel"
)

func TestWordRefusalHasNoEmptyLines(t *testing.T) {
	demands := &oerrors.UnresolvedDemandsError{Demands: []oerrors.UnresolvedDemand{
		{Component: "conf", FQN: "opmodel.dev/catalogs/opm/resources/config@v1", Kind: "resource"},
	}}
	unmatched := &oerrors.UnmatchedComponentsError{Components: []oerrors.UnmatchedComponent{
		{Component: "conf"},
		{Component: "web", Candidates: []oerrors.CandidateVerdict{{Transformer: "t/deploy", MissingLabels: []string{"b", "a"}}}},
		{Component: "lone"},
	}}
	err := fmt.Errorf("rendering module instance: %w",
		&kernel.RenderError{Err: errors.Join(demands, unmatched)})

	got := wordRefusal(err)
	text := got.Error()
	for _, want := range []string{
		`component "conf": unresolved resource demand`,
		`component "web" matches no transformer: t/deploy needs the labels a, b`,
		`component "lone" matches no transformer of the platform`,
	} {
		if !strings.Contains(text, want) {
			t.Errorf("text lacks %q:\n%s", want, text)
		}
	}
	if strings.Contains(text, `component "conf":`+"\n") || strings.Contains(text, "have no matching transformer") {
		t.Errorf("text keeps the empty listing:\n%s", text)
	}
	var typed *oerrors.UnmatchedComponentsError
	if !errors.As(got, &typed) {
		t.Error("the typed cause is lost")
	}
}
