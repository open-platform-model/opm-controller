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

// The first line holds the first problem, and a transformer that refused a
// component for its content stays named.
func TestWordRefusalFirstLineAndConflicts(t *testing.T) {
	demands := &oerrors.UnresolvedDemandsError{Demands: []oerrors.UnresolvedDemand{
		{Component: "conf", FQN: "c/resources/x@v1", Kind: "resource"},
		{Component: "conf", FQN: "c/resources/y@v1", Kind: "resource"},
	}}
	unmatched := &oerrors.UnmatchedComponentsError{Components: []oerrors.UnmatchedComponent{
		{Component: "conf", Candidates: []oerrors.CandidateVerdict{{Transformer: "t/clash"}}},
	}}
	text := wordRefusal(&kernel.RenderError{Err: errors.Join(demands, unmatched)}).Error()

	first, _, _ := strings.Cut(text, "\n")
	if !strings.HasPrefix(first, `render refused: component "conf": unresolved resource demand "c/resources/x@v1"`) {
		t.Errorf("first line = %q", first)
	}
	if !strings.Contains(text, `component "conf" matches no transformer: t/clash conflicts with it`) {
		t.Errorf("the conflicting transformer is not named:\n%s", text)
	}

	only := wordRefusal(&kernel.RenderError{Err: demands}).Error()
	if strings.Contains(only, "unresolved demand(s)") {
		t.Errorf("a count stands on the first line:\n%s", only)
	}
}
