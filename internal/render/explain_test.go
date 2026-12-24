package render

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	cueerrors "cuelang.org/go/cue/errors"
	"cuelang.org/go/cue/token"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	oerrors "github.com/open-platform-model/library/opm/errors"
	"github.com/open-platform-model/library/opm/kernel"
)

// The message is the findings, one a line, and never the error's own text.
func TestExplainWordsFindingsAndKeepsTheChain(t *testing.T) {
	demands := &oerrors.UnresolvedDemandsError{Demands: []oerrors.UnresolvedDemand{
		{Component: "conf", FQN: "c/resources/x@v1", Kind: "resource"},
		{Component: "web", FQN: "c/resources/y@v1", Kind: "resource"},
	}}
	err := explain(fmt.Errorf("kernel text: %w", demands), "rendering module instance: ", view{})

	lines := strings.Split(err.Error(), "\n")
	require.Len(t, lines, 2)
	assert.True(t, strings.HasPrefix(lines[0], `components.conf: needs the resource "c/resources/x@v1"`), lines[0])
	assert.NotContains(t, err.Error(), "kernel text")
	assert.NotContains(t, err.Error(), "rendering module instance", "a finding with a path needs no frame")
	var typed *oerrors.UnresolvedDemandsError
	assert.ErrorAs(t, err, &typed)
}

func TestSpecPath(t *testing.T) {
	for in, want := range map[string]string{
		"values":           "spec.values",
		"values.a.b":       "spec.values.a.b",
		"values[0]":        "spec.values[0]",
		"name":             "metadata.name",
		"namespace":        "metadata.namespace",
		"components.web":   "components.web",
		"valuesAreNotThis": "valuesAreNotThis",
		"":                 "",
	} {
		assert.Equal(t, want, specPath(in), in)
	}
}

func TestFindingPosition(t *testing.T) {
	f := oerrors.Finding{
		Positions:       []oerrors.Position{{File: "/tmp/x/instance.cue", Line: 3, Column: 4}},
		ModulePositions: []oerrors.Position{{Module: "m@v0.1.0", File: "a.cue", Line: 1, Column: 2}, {File: "b.cue"}},
	}
	assert.Equal(t, "instance.cue:3:4", WithoutDir(findingPosition(f, view{root: "/tmp/x"}), "/tmp/x"))
	assert.Equal(t, "m@v0.1.0 a.cue:1:2", findingPosition(f, view{generated: true}), "a generated file has no line to show")
	assert.Equal(t, "m@v0.1.0 a.cue:1:2", findingPosition(f, view{instance: true}),
		"a position in spec.values counts in a form nobody sees")
}

// A long list keeps whole findings and counts the rest, at both limits.
func TestExplainedFitsTheLimits(t *testing.T) {
	items := make([]string, 30)
	for i := range items {
		items[i] = fmt.Sprintf("spec.values.field%02d: %s", i, strings.Repeat("x", 80))
	}
	err := &explained{lines: items, more: 5, err: errors.New("cause")}

	note := EventNote(acquireFailed(err))
	assert.LessOrEqual(t, len(note), eventNoteLimit)
	lines := strings.Split(note, "\n")
	var left int
	_, scanErr := fmt.Sscanf(lines[len(lines)-1], "and %d more", &left)
	require.NoError(t, scanErr, note)
	assert.Equal(t, 35, len(lines)-1+left, "every finding is shown or counted")
	assert.True(t, strings.HasPrefix(err.Error(), strings.Join(lines[:len(lines)-1], "\n")))
	assert.True(t, strings.HasSuffix(err.Error(), "\nand 5 more"))

	huge := &explained{lines: []string{strings.Repeat("y", 3000), "second"}, err: errors.New("cause")}
	assert.LessOrEqual(t, len(EventNote(huge)), eventNoteLimit)
	assert.ErrorIs(t, acquireFailed(err), ErrAcquire)
}

// A CUE error stays reachable under the wording.
func TestExplainKeepsCUEErrors(t *testing.T) {
	cause := cueerrors.Promote(errors.New("boom"), "x")
	err := explain(cause, "loading package: ", view{})
	var ce cueerrors.Error
	assert.ErrorAs(t, err, &ce)
}

// spec.values that do not parse are reported as that field, without the
// kernel's own text.
func TestSynthesizeFromWordsUnreadableValues(t *testing.T) {
	r := &KernelModuleRenderer{Kernel: kernel.New()}
	_, err := r.synthesizeFrom(context.Background(), nil, "a", "default", rawValues(`{"a": `))
	require.Error(t, err)
	var worded *explained
	require.ErrorAs(t, err, &worded)
	assert.Contains(t, err.Error(), "spec.values")
}

// A finding in a module that cannot be acquired is not a path in the user's
// object, so the field that names the module stands in front.
func TestExplainNamesTheSourceOfAModuleFinding(t *testing.T) {
	cause := cueerrors.Newf(token.NoPos, "conflicting values %q and %d", "a", 1)
	err := explain(cueerrors.Promote(cause, ""), "spec.module: ", view{instance: true, source: "spec.module"})
	assert.True(t, strings.HasPrefix(err.Error(), "spec.module: "), err.Error())

	err = explain(&oerrors.UnresolvedDemandsError{Demands: []oerrors.UnresolvedDemand{{Component: "name", FQN: "x"}}},
		"", view{instance: true, source: "spec.module"})
	assert.True(t, strings.HasPrefix(err.Error(), "spec.module: components.name: "), err.Error())
}

// A directory that is new on every reconcile is named nowhere.
func TestWithoutDirNamesNoDirectory(t *testing.T) {
	assert.Equal(t, "no files in releases/app under .", WithoutDir("no files in /tmp/x1/releases/app under /tmp/x1", "/tmp/x1"))
}
