package render

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	oerrors "github.com/open-platform-model/library/opm/errors"
	"github.com/open-platform-model/library/opm/kernel"
)

// refusalError is a refused render in the controller's wording. It keeps the
// kernel's error chain, so every classifier still finds its typed causes.
type refusalError struct {
	msg string
	err error
}

func (e *refusalError) Error() string { return e.msg }
func (e *refusalError) Unwrap() error { return e.err }

// wordRefusal words the kernel's refusal of a render so that each problem is
// said once and no line is empty. The library's text for unmatched components
// prints a heading per component, also for one with nothing to say under it
// and one that an unresolved demand names already. Any other error is
// returned as it is.
func wordRefusal(err error) error {
	var refused *kernel.RenderError
	if !errors.As(err, &refused) {
		return err
	}
	causes := []error{refused.Err}
	if joined, ok := refused.Err.(interface{ Unwrap() []error }); ok {
		causes = joined.Unwrap()
	}
	named := map[string]bool{}
	var unmatched *oerrors.UnmatchedComponentsError
	var lines []string
	for _, cause := range causes {
		if demands, ok := cause.(*oerrors.UnresolvedDemandsError); ok {
			for _, d := range demands.Demands {
				named[d.Component] = true
			}
		}
		if u, ok := cause.(*oerrors.UnmatchedComponentsError); ok {
			unmatched = u
			continue
		}
		lines = append(lines, cause.Error())
	}
	if unmatched == nil {
		return err
	}
	lines = append(lines, unmatchedLines(unmatched.Components, named)...)
	return &refusalError{msg: "render refused: " + strings.Join(lines, "\n"), err: err}
}

// unmatchedLines is one line per unmatched component that says something new:
// the labels a transformer misses, or that nothing matches a component no
// other line names.
func unmatchedLines(components []oerrors.UnmatchedComponent, named map[string]bool) []string {
	var lines []string
	for _, c := range components {
		var needs []string
		for _, v := range c.Candidates {
			if !v.Matched && len(v.MissingLabels) > 0 {
				needs = append(needs, fmt.Sprintf("%s needs the labels %s",
					v.Transformer, strings.Join(slices.Sorted(slices.Values(v.MissingLabels)), ", ")))
			}
		}
		switch {
		case len(needs) > 0:
			lines = append(lines, fmt.Sprintf("component %q matches no transformer: %s", c.Component, strings.Join(needs, "; ")))
		case !named[c.Component]:
			lines = append(lines, fmt.Sprintf("component %q matches no transformer of the platform", c.Component))
		}
	}
	return lines
}
