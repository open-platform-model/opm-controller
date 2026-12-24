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

// wordRefusal words the kernel's refusal of a render so that the first line
// holds the first problem, each problem is said once and no line is empty.
// kubectl get cuts a message at its first line break, so a count on the first
// line would hide the cause. The library's text for unmatched components also
// prints a heading for one with nothing to say under it and one that an
// unresolved demand names already. Any other error is returned as it is.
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
	var unmatched []oerrors.UnmatchedComponent
	var lines []string
	for _, cause := range causes {
		if demands, ok := cause.(*oerrors.UnresolvedDemandsError); ok {
			for _, d := range demands.Demands {
				named[d.Component] = true
			}
		}
		if u, ok := cause.(*oerrors.UnmatchedComponentsError); ok {
			unmatched = append(unmatched, u.Components...)
			continue
		}
		lines = append(lines, problemLines(cause.Error())...)
	}
	lines = append(lines, unmatchedLines(unmatched, named)...)
	if len(lines) == 0 {
		return err
	}
	return &refusalError{msg: "render refused: " + strings.Join(lines, "\n"), err: err}
}

// problemLines is the text of one gate cause without its count line: the
// library heads a list with "<n> ...:" and indents one problem per line.
func problemLines(text string) []string {
	lines := strings.Split(text, "\n")
	if len(lines) > 1 && strings.HasSuffix(lines[0], ":") {
		lines = lines[1:]
	}
	out := make([]string, 0, len(lines))
	for _, line := range lines {
		if line = strings.TrimSpace(line); line != "" {
			out = append(out, line)
		}
	}
	return out
}

// unmatchedLines is one line per unmatched component that says something new:
// the transformers it was tried against and why each refused it, or that
// nothing matches a component no other line names.
func unmatchedLines(components []oerrors.UnmatchedComponent, named map[string]bool) []string {
	var lines []string
	for _, c := range components {
		var why []string
		for _, v := range c.Candidates {
			switch {
			case v.Matched:
			case len(v.MissingLabels) > 0:
				why = append(why, fmt.Sprintf("%s needs the labels %s",
					v.Transformer, strings.Join(slices.Sorted(slices.Values(v.MissingLabels)), ", ")))
			default:
				// Refused with no label to add: its content conflicts.
				why = append(why, v.Transformer+" conflicts with it")
			}
		}
		switch {
		case len(why) > 0:
			lines = append(lines, fmt.Sprintf("component %q matches no transformer: %s", c.Component, strings.Join(why, "; ")))
		case !named[c.Component]:
			lines = append(lines, fmt.Sprintf("component %q matches no transformer of the platform", c.Component))
		}
	}
	return lines
}
