package render

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	oerrors "github.com/open-platform-model/library/opm/errors"
	logf "sigs.k8s.io/controller-runtime/pkg/log"
)

const (
	// eventNoteLimit is the longest note events.k8s.io/v1 accepts, in bytes.
	eventNoteLimit = 1024
	// conditionMessageLimit is the longest message a metav1.Condition holds
	// (maxLength of the conditions' message in the generated CRDs).
	conditionMessageLimit = 32768
)

// Bounded is an error that can word itself within a length. Its Error text
// is the wording within the condition limit.
type Bounded interface {
	error
	Within(limit int) string
}

// EventNote returns the text of a render failure for an event note: err's
// own text when it fits the note limit of events.k8s.io/v1. A longer failure
// that lists findings names as many whole findings as fit and counts the
// rest; any other long text is cut, with a count of the characters left out.
// The API server refuses an event with a longer note, so an uncut note loses
// the event.
func EventNote(err error) string {
	text := err.Error()
	if len(text) <= eventNoteLimit {
		return text
	}
	// Only a wording that is the whole text may replace it: a bounded error
	// under a wrap would lose what the wrap wrote in front.
	if b, ok := errors.AsType[Bounded](err); ok && b.Error() == text {
		return b.Within(eventNoteLimit)
	}
	return CutText(text, eventNoteLimit)
}

// view is how a finding of one kind of object is worded.
type view struct {
	// instance says that the user's values are spec.values of a
	// ModuleInstance. Their positions count in a JSON form nobody sees.
	instance bool
	// source is the field that names the module a finding is in. It stands
	// in front of every finding with a path, which is a path in that module
	// and not in the user's object.
	source string
	// generated says that the files are ones the controller wrote, so their
	// lines tell a user nothing.
	generated bool
	// root is the CUE module root of a ModulePackage's extracted source. The
	// package is extracted to a new temporary directory on every reconcile,
	// and the message of an unchanged package must not change with it.
	root string
}

// explained is a kernel error worded as the library's findings. The text of
// the kernel error itself can quote secret values, so it is never part of
// this wording. The chain stays, so every classifier still finds its typed
// causes; nothing may print an error from that chain.
type explained struct {
	lines []string
	// more counts the findings the library left out.
	more int
	err  error
}

func (e *explained) Error() string { return e.Within(conditionMessageLimit) }
func (e *explained) Unwrap() error { return e.err }

// within words the error in at most limit bytes: one line per finding, the
// first problem first, and a count of the findings that do not fit.
func (e *explained) Within(limit int) string {
	if list, ok := listWithin(e.lines, e.more, limit); ok {
		return list
	}
	return CutText(strings.Join(e.lines, "\n"), limit)
}

func explain(err error, frame string, v view) *explained {
	x := oerrors.Explain(err)
	fetch, _ := errors.AsType[*oerrors.FetchError](err)
	lines := make([]string, 0, len(x.Findings))
	for i, f := range x.Findings {
		path := f.Path
		if v.instance && v.source == "" {
			path = specPath(path)
		}
		line := f.Message
		if v.source != "" && path != "" {
			line = v.source + ": " + path + ": " + line
		} else if path != "" {
			line = path + ": " + line
		} else if i == 0 {
			line = frame + line
		}
		if f.Kind == oerrors.FindingRegistry {
			line += loginHint(fetch)
		}
		if at := findingPosition(f, v); at != "" {
			line += " (" + at + ")"
		}
		lines = append(lines, WithoutDir(line, v.root))
	}
	return &explained{lines: lines, more: x.More, err: err}
}

// kernelFailure words the failure of a kernel call and writes the registry's
// answer, when there is one, to the debug log.
func kernelFailure(ctx context.Context, err error, frame string, v view) *explained {
	logRegistryAnswer(ctx, err)
	return explain(err, frame, v)
}

// loginValue is the value of the controller module that gives the controller
// a registry login.
const loginValue = "registryAuth.secretName"

// loginHint is the next step after a fetch that a login can repair. CUE drops
// the status of a refused tag lookup, so a module that is "not found" without
// a 404 may be one the registry refuses.
func loginHint(fetch *oerrors.FetchError) string {
	switch {
	case fetch == nil:
		return ""
	case fetch.Kind == oerrors.FetchUnauthorized:
		return " (the controller needs a login: set " + loginValue + " on its module)"
	case fetch.Kind == oerrors.FetchNotFound && fetch.Status != http.StatusNotFound:
		return " (if access is refused, set " + loginValue + " on the controller module to give it a login)"
	}
	return ""
}

// specPath is a finding's path as the field of the ModuleInstance the user
// edits.
func specPath(path string) string {
	switch {
	case path == "name", path == "namespace":
		return "metadata." + path
	case path == "values", strings.HasPrefix(path, "values."), strings.HasPrefix(path, "values["):
		return "spec." + path
	}
	return path
}

// findingPosition is the one place a finding shows: the line of the user's
// own package file, else the line in a module.
func findingPosition(f oerrors.Finding, v view) string {
	if !v.instance && !v.generated && len(f.Positions) > 0 {
		return f.Positions[0].String()
	}
	if len(f.ModulePositions) > 0 {
		return f.ModulePositions[0].String()
	}
	return ""
}

// WithoutDir writes the paths under dir relative to it, and dir itself as
// ".": the directory is new on every reconcile and means nothing to a user.
func WithoutDir(text, dir string) string {
	if dir == "" {
		return text
	}
	dirs := []string{dir}
	if real, err := filepath.EvalSymlinks(dir); err == nil && real != dir {
		dirs = append(dirs, real)
	}
	for _, d := range dirs {
		text = strings.ReplaceAll(text, d+string(filepath.Separator), "")
		text = strings.ReplaceAll(text, d, ".")
	}
	return text
}

// ExplainedGenerated words the failure of a kernel call on files the
// controller wrote under dir, such as the platform module: their lines are
// left out and dir is not named. It logs a registry's answer at debug level.
func ExplainedGenerated(ctx context.Context, err error, dir string) error {
	return kernelFailure(ctx, err, "", view{root: dir, generated: true})
}

// logRegistryAnswer writes the registry's own answer to the debug log. A
// finding about a failed request does not hold it, and a request for a module
// carries none of the user's values.
func logRegistryAnswer(ctx context.Context, err error) {
	if fetch, ok := errors.AsType[*oerrors.FetchError](err); ok {
		logf.FromContext(ctx).V(1).Info("Registry request failed", "answer", fetch.Error())
	}
}

// cueModuleRoot returns the nearest directory at or above dir that holds a
// cue.mod directory, and dir itself when there is none.
func cueModuleRoot(dir string) string {
	dir = filepath.Clean(dir)
	for d := dir; ; d = filepath.Dir(d) {
		if info, err := os.Stat(filepath.Join(d, "cue.mod")); err == nil && info.IsDir() {
			return d
		}
		if filepath.Dir(d) == d {
			return dir
		}
	}
}

// listWithin joins items, one a line, in at most budget bytes. more counts
// items left out before. When they do not all fit it keeps as many whole
// items as fit, from the first, and ends with a count of the rest. It reports
// false when not even the first item fits beside that count.
func listWithin(items []string, more, budget int) (string, bool) {
	full := strings.Join(items, "\n")
	if more > 0 {
		full += moreFindings(more)
	}
	if len(full) <= budget {
		return full, true
	}
	// Room for the items: the budget less the longest possible tail.
	room := budget - len(moreFindings(len(items)+more))
	used, kept := 0, 0
	for _, item := range items {
		cost := len(item)
		if kept > 0 {
			cost += len("\n")
		}
		if used+cost > room {
			break
		}
		used += cost
		kept++
	}
	if kept == 0 {
		return "", false
	}
	return strings.Join(items[:kept], "\n") + moreFindings(len(items)-kept+more), true
}

// moreFindings is the tail of a list that leaves n findings out.
func moreFindings(n int) string { return fmt.Sprintf("\nand %d more", n) }

// CutText returns text in at most limit bytes: text itself when it fits,
// else its start, cut between two characters, and a count of the characters
// left out.
func CutText(text string, limit int) string {
	if len(text) <= limit {
		return text
	}
	const tail = " ... (%d more characters)"
	keep := max(limit-len(fmt.Sprintf(tail, len(text))), 0)
	for keep > 0 && !utf8.RuneStart(text[keep]) {
		keep--
	}
	return text[:keep] + fmt.Sprintf(tail, utf8.RuneCountInString(text[keep:]))
}
