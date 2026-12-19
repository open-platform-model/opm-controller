package docs

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

const (
	// installPage is the site page that installs the controller.
	installPage = "docs/site/start/install-the-controller.md"
	// sitePages is the folder of the pages that the docs bundle ships.
	sitePages = "docs/site"
	// releasesLink is the list of releases of the repository, which holds the
	// notes of every controller release.
	releasesLink = "https://github.com/open-platform-model/opm-controller/releases"
	// controllerDeployment is the Deployment of the controller in opm-system.
	controllerDeployment = "deployment/opm-controller-manager"
)

// TestInstallPageNamesItsVersionsThroughPlaceholders holds the install page to
// the docs-kit placeholders of its three versions: the controller release, the
// release of the controller module and the build of the opm catalog. The site
// fills each of them when it pulls the docs bundle, so no release tool has to
// rewrite the page.
func TestInstallPageNamesItsVersionsThroughPlaceholders(t *testing.T) {
	page := string(readRepoFile(t, installPage))
	for _, placeholder := range []string{
		"{{opm:opm-controller.version}}",
		"{{opm:opm-controller-module.version}}",
		"{{opm:catalog-opm.version}}",
	} {
		if !strings.Contains(page, placeholder) {
			t.Errorf("%s does not hold the placeholder %s", installPage, placeholder)
		}
	}
}

// TestNoSitePageHoldsAReleaseToolBlock reads every file under docs/site and
// refuses the text x-release-please: a site page names a version through a
// docs-kit placeholder, and no release tool rewrites a site page.
func TestNoSitePageHoldsAReleaseToolBlock(t *testing.T) {
	root := repoRoot(t)
	pages := 0
	err := filepath.WalkDir(filepath.Join(root, sitePages), func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		pages++
		b, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		for i, line := range strings.Split(string(b), "\n") {
			if strings.Contains(line, "x-release-please") {
				t.Errorf("%s:%d holds a release tool marker: %q", rel, i+1, strings.TrimSpace(line))
			}
		}
		return nil
	})
	if err != nil {
		t.Fatalf("read the pages under %s: %v", sitePages, err)
	}
	if pages == 0 {
		t.Fatalf("no page under %s", sitePages)
	}
}

// TestInstallPageSaysWhatEachControllerLineNeeds holds the install page to
// three facts: what a build of the opm catalog on another core major shows,
// the order of a move from the core 2 line, and a wording that stays true for
// a stable release.
func TestInstallPageSaysWhatEachControllerLineNeeds(t *testing.T) {
	page := string(readRepoFile(t, installPage))
	steps := installSteps(t, page)

	t.Run("a catalog on another core major", func(t *testing.T) {
		// Scenario: A catalog on another core major
		// Fails when: the step names no CoreMajorMismatch for an older build of the catalog,
		// or a sentence still says that an older build gives Generated, RenderFailed or BuildFailed
		step := findStep(t, steps, `whose title starts with "Create the cluster Platform"`,
			titled("Create the cluster Platform"))
		for _, problem := range coreMajorProblems(step) {
			t.Errorf("step %q: %s", step.title, problem)
		}
	})

	t.Run("a restart of the controller after a core major refusal", func(t *testing.T) {
		// Scenario: A restart of the controller after a core major refusal
		// Fails when: the step that creates the Platform does not say of a restart that no platform is held
		// until the Platform builds and that an instance reports PlatformNotReady on a change of inputs and once
		// --drift-render-interval has passed, or says that an unchanged instance keeps its last render unbounded
		step := findStep(t, steps, `whose title starts with "Create the cluster Platform"`,
			titled("Create the cluster Platform"))
		for _, problem := range restartProblems(step) {
			t.Errorf("step %q: %s", step.title, problem)
		}
	})

	t.Run("a cluster from the core 2 line", func(t *testing.T) {
		step := findStep(t, steps, `whose title starts with "Install the controller"`, titled("Install the controller"))
		var best []string
		for _, p := range step.paragraphs {
			missing := missingFromCore2Paragraph(p)
			if len(missing) == 0 {
				return
			}
			if best == nil || len(missing) < len(best) {
				best = missing
			}
		}
		t.Errorf("no paragraph of step %q gives the move from the core 2 line; the closest one lacks: %s",
			step.title, strings.Join(best, "; "))
	})

	t.Run("a stable release", func(t *testing.T) {
		for i, line := range strings.Split(page, "\n") {
			lower := strings.ToLower(line)
			if strings.Contains(lower, "pre-release") || strings.Contains(lower, "prerelease") {
				t.Errorf("%s:%d speaks of a Pre-release mark: %q", installPage, i+1, strings.TrimSpace(line))
			}
			if strings.Contains(line, "`v0`") {
				t.Errorf("%s:%d names the module version form `v0`, which holds only for major 0: %q",
					installPage, i+1, strings.TrimSpace(line))
			}
		}
		for _, p := range paragraphs(page) {
			if strings.Contains(p, "`--version`") && strings.Contains(p, "`X.Y.Z`") && strings.Contains(p, "`vN`") {
				return
			}
		}
		t.Errorf("%s names the forms of `--version` nowhere as `X.Y.Z` and `vN`", installPage)
	})
}

// TestCoreMajorCheckJudgesBothWordings runs the check of the subtest "a
// catalog on another core major" on four fixed steps, so that the check itself
// is held on both sides: the three old or empty wordings fail, the new wording
// passes.
func TestCoreMajorCheckJudgesBothWordings(t *testing.T) {
	// Scenario: A catalog on another core major
	// Fails when: the install page check accepts a step that gives Generated, RenderFailed, BuildFailed or no reason
	// for an older build, or refuses a step that gives CoreMajorMismatch
	for _, tc := range []struct {
		name  string
		text  string
		fails bool
	}{
		{
			name: "an older build that gives Generated and RenderFailed",
			text: "The controller builds on core 1, and an older build of the catalog is on core 2. " +
				"With an older build the Platform still reports `READY` `True` with reason `Generated`, " +
				"and each instance that the controller renders stops with reason `RenderFailed`.",
			fails: true,
		},
		{
			name: "an older build that gives BuildFailed",
			text: "An older build of the catalog is on core 2. With an older build the Platform reports " +
				"`READY` `False` with reason `CoreMajorMismatch`. An older build gives `BuildFailed` after a restart.",
			fails: true,
		},
		{
			name:  "an older build with no reason",
			text:  "An older build of the catalog is on core 2, and the controller does not use it.",
			fails: true,
		},
		{
			name: "an older build that gives CoreMajorMismatch",
			text: "The controller builds on core 1, and an older build of the catalog is on core 2. " +
				"With an older build the Platform reports `READY` `False` with reason `CoreMajorMismatch`; " +
				"its message names the catalog and both core majors, " +
				"and a running controller keeps the last good platform in use. " +
				"After a restart of the controller no platform is held until the Platform builds again, " +
				"and an instance reports `PlatformNotReady` when its inputs change " +
				"or once `--drift-render-interval` has passed.",
			fails: false,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			step := pageStep{title: "Create the cluster Platform.", paragraphs: paragraphs(tc.text)}
			problems := coreMajorProblems(step)
			if tc.fails && len(problems) == 0 {
				t.Errorf("the check accepts a step that it must refuse: %q", tc.text)
			}
			if !tc.fails && len(problems) > 0 {
				t.Errorf("the check refuses a step that it must accept: %s", strings.Join(problems, "; "))
			}
		})
	}
}

// TestRestartCheckJudgesBothWordings runs the check of the subtest "a restart
// of the controller after a core major refusal" on fixed steps, so that the
// check itself is held on both sides of each edge: each fact that the restart
// paragraph must hold, and the bound in time of a skipped render.
func TestRestartCheckJudgesBothWordings(t *testing.T) {
	// Scenario: A restart of the controller after a core major refusal
	// Fails when: the restart check accepts a step that leaves out the hold, PlatformNotReady, a change of inputs
	// or --drift-render-interval, or keeps a render unbounded, or refuses a step that bounds it with the interval
	const (
		refusal = "With an older build the Platform reports `READY` `False` with reason `CoreMajorMismatch`. "
		held    = "After a restart of the controller no platform is held until the Platform builds again, "
		both    = "and an instance reports `PlatformNotReady` when its inputs change " +
			"or once `--drift-render-interval` has passed."
	)
	for _, tc := range []struct {
		name  string
		text  string
		fails bool
	}{
		{
			name: "the current page wording, with no bound in time",
			text: refusal + held + "and only an instance whose inputs change reports `PlatformNotReady`; " +
				"an unchanged instance keeps its last render.",
			fails: true,
		},
		{
			name:  "nothing of a restart",
			text:  refusal + "A running controller keeps the last good platform in use.",
			fails: true,
		},
		{
			name:  "every fact, but in a paragraph that speaks of no restart",
			text:  refusal + "While the build is refused no platform is held until the Platform builds again, " + both,
			fails: true,
		},
		{
			name:  "a restart with no word of how long no platform is held",
			text:  refusal + "After a restart of the controller no platform is held, " + both,
			fails: true,
		},
		{
			name: "a restart with no PlatformNotReady",
			text: refusal + held + "and an instance renders when its inputs change " +
				"or once `--drift-render-interval` has passed.",
			fails: true,
		},
		{
			name:  "a restart with no word of a change of inputs",
			text:  refusal + held + "and an instance reports `PlatformNotReady` once `--drift-render-interval` has passed.",
			fails: true,
		},
		{
			name:  "a restart with no word of the drift-render interval",
			text:  refusal + held + "and an instance reports `PlatformNotReady` when its inputs change.",
			fails: true,
		},
		{
			name: "the drift-render interval only in another paragraph",
			text: refusal + held + "and an instance reports `PlatformNotReady` when its inputs change.\n\n" +
				"The flag `--drift-render-interval` sets how often an unchanged instance renders.",
			fails: true,
		},
		{
			name:  "a restart with every fact",
			text:  refusal + held + both,
			fails: false,
		},
		{
			name:  "every fact, and an unchanged instance keeps its last render with no bound",
			text:  refusal + held + both + " An unchanged instance keeps its last render.",
			fails: true,
		},
		{
			name: "every fact, and an unchanged instance keeps its last render until the interval",
			text: refusal + held + both +
				" An unchanged instance keeps its last render until `--drift-render-interval` has passed.",
			fails: false,
		},
		{
			name:  "every fact, and an unchanged instance skips its render with no bound",
			text:  refusal + held + both + " An unchanged instance skips its render.",
			fails: true,
		},
		{
			name: "every fact, and an unchanged instance skips its render until the interval",
			text: refusal + held + both +
				" An unchanged instance skips its render until `--drift-render-interval` has passed.",
			fails: false,
		},
		{
			name: "every instance reports PlatformNotReady once the interval has passed",
			text: refusal + held + both +
				" Once `--drift-render-interval` has passed, every instance reports `PlatformNotReady`.",
			fails: false,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			step := pageStep{title: "Create the cluster Platform.", paragraphs: paragraphs(tc.text)}
			problems := restartProblems(step)
			if tc.fails && len(problems) == 0 {
				t.Errorf("the check accepts a step that it must refuse: %q", tc.text)
			}
			if !tc.fails && len(problems) > 0 {
				t.Errorf("the check refuses a step that it must accept: %s", strings.Join(problems, "; "))
			}
		})
	}
}

// TestInstallPageDocumentsTheSharedRegistryLogin holds the install page to the
// step for a private registry: how to create the Secret and set the value
// registryAuth.secretName, how to rotate the login, what a missing Secret
// looks like, that every instance shares the logins, and that the image pull
// of the controller uses imagePullSecrets instead.
func TestInstallPageDocumentsTheSharedRegistryLogin(t *testing.T) {
	steps := installSteps(t, string(readRepoFile(t, installPage)))
	step := findStep(t, steps, "that names the value `registryAuth.secretName`", func(s pageStep) bool {
		return strings.Contains(s.text(), "`registryAuth.secretName`")
	})
	text := step.text()

	t.Run("set the value", func(t *testing.T) {
		secretNameValue(t, text)
		if !strings.Contains(text, "opm controller install -f ") {
			t.Errorf("step %q installs with no values file: no `opm controller install -f`", step.title)
		}
	})

	t.Run("create the Secret", func(t *testing.T) {
		name := secretNameValue(t, text)
		for line := range strings.SplitSeq(text, "\n") {
			if strings.Contains(line, "-n opm-system create secret ") && strings.Contains(line, " "+name) {
				return
			}
		}
		t.Errorf("step %q has no command that creates the Secret %q in opm-system", step.title, name)
	})

	t.Run("rotate", func(t *testing.T) {
		name := secretNameValue(t, text)
		at := strings.Index(strings.ToLower(text), "rotate")
		if at < 0 {
			t.Fatalf("step %q does not say how to rotate the login", step.title)
		}
		rotation := text[at:]
		update := -1
		for line := range strings.SplitSeq(rotation, "\n") {
			if strings.Contains(line, "kubectl") && strings.Contains(line, " "+name) {
				update = strings.Index(rotation, line)
				break
			}
		}
		restart := strings.Index(rotation, "rollout restart "+controllerDeployment)
		switch {
		case update < 0:
			t.Errorf("step %q: the rotation updates no Secret %q with kubectl", step.title, name)
		case restart < update:
			t.Errorf("step %q: the rotation does not restart %s after it updates the Secret",
				step.title, controllerDeployment)
		}
	})

	t.Run("a missing Secret", func(t *testing.T) {
		if !strings.Contains(text, "FailedMount") {
			t.Errorf("step %q does not name FailedMount, the event of a missing Secret", step.title)
		}
	})

	t.Run("the logins are shared", func(t *testing.T) {
		for _, p := range step.paragraphs {
			if strings.Contains(strings.ToLower(p), "shared") && strings.Contains(p, "ModuleInstance") {
				return
			}
		}
		t.Errorf("no paragraph of step %q says that the logins are shared by whoever can create a ModuleInstance",
			step.title)
	})

	t.Run("the image pull uses imagePullSecrets", func(t *testing.T) {
		if !strings.Contains(text, "`imagePullSecrets`") {
			t.Errorf("step %q does not say that the image pull of the controller uses `imagePullSecrets`", step.title)
		}
	})
}

// pageStep is one numbered step of the section "Steps" of a page: its title
// and the paragraphs of its body, each with its lines unindented.
type pageStep struct {
	title      string
	paragraphs []string
}

func (s pageStep) text() string { return strings.Join(s.paragraphs, "\n\n") }

var stepRe = regexp.MustCompile(`^\d+\.\s+(.+)$`)

// installSteps returns the numbered steps of the section "Steps" of page.
func installSteps(t *testing.T, page string) []pageStep {
	t.Helper()
	var steps []pageStep
	in := false
	var lines []string
	flush := func() {
		if len(steps) > 0 {
			steps[len(steps)-1].paragraphs = paragraphs(strings.Join(lines, "\n"))
		}
		lines = nil
	}
	for line := range strings.SplitSeq(page, "\n") {
		if strings.HasPrefix(line, "## ") {
			if in {
				break
			}
			in = strings.TrimSpace(line) == "## Steps"
			continue
		}
		if !in {
			continue
		}
		if m := stepRe.FindStringSubmatch(line); m != nil {
			flush()
			steps = append(steps, pageStep{title: m[1]})
			continue
		}
		lines = append(lines, strings.TrimSpace(line))
	}
	flush()
	if len(steps) == 0 {
		t.Fatalf("%s has no numbered step under the heading Steps", installPage)
	}
	return steps
}

// findStep returns the step that match accepts, and stops the test with what
// when no step does.
func findStep(t *testing.T, steps []pageStep, what string, match func(pageStep) bool) pageStep {
	t.Helper()
	for _, s := range steps {
		if match(s) {
			return s
		}
	}
	t.Fatalf("%s has no step %s", installPage, what)
	return pageStep{}
}

func titled(prefix string) func(pageStep) bool {
	return func(s pageStep) bool { return strings.HasPrefix(s.title, prefix) }
}

// paragraphs splits text at its blank lines.
func paragraphs(text string) []string {
	var out []string
	for p := range strings.SplitSeq(text, "\n\n") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

var sentenceEnd = regexp.MustCompile(`[.!?](\s+|$)`)

// sentences splits a paragraph at the end of each sentence.
func sentences(p string) []string { return sentenceEnd.Split(p, -1) }

// coreMajorProblems returns what step gets wrong about a build of the opm
// catalog on another core major: no paragraph that names `CoreMajorMismatch`
// for an older build, or a sentence that says an older build gives
// `Generated`, `RenderFailed` or `BuildFailed`.
func coreMajorProblems(step pageStep) []string {
	var problems []string
	named := false
	for _, p := range step.paragraphs {
		if strings.Contains(p, "`CoreMajorMismatch`") && speaksOfAnOlderBuild(p) {
			named = true
		}
		for _, s := range sentences(p) {
			if !speaksOfAnOlderBuild(s) {
				continue
			}
			for _, reason := range []string{"Generated", "RenderFailed", "BuildFailed"} {
				if strings.Contains(s, reason) {
					problems = append(problems, fmt.Sprintf("says that an older build of the catalog gives %s: %q", reason, s))
				}
			}
		}
	}
	if !named {
		problems = append(problems, "no paragraph names `CoreMajorMismatch` for an older build of the catalog")
	}
	return problems
}

// unboundedRenderRe matches words that say an instance keeps its last render
// or skips its render.
var unboundedRenderRe = regexp.MustCompile(`(?i)\b(keeps?|skips?)\s+its\s+(last\s+)?render\b`)

// driftRenderInterval is the flag that bounds how long an unchanged instance
// skips its render.
const driftRenderInterval = "`--drift-render-interval`"

// restartProblems returns what step gets wrong about a restart of the
// controller after a core major refusal: no paragraph that speaks of a restart
// and says that no platform is held until the Platform builds and that an
// instance reports `PlatformNotReady` on a change of its inputs and once
// `--drift-render-interval` has passed, or a sentence that says an instance
// keeps its last render or skips its render and names no
// `--drift-render-interval`.
func restartProblems(step pageStep) []string {
	var problems []string
	told := false
	for _, p := range step.paragraphs {
		if strings.Contains(strings.ToLower(p), "restart") && namesTheHoldAndBothRenderTriggers(p) {
			told = true
		}
		for _, s := range sentences(p) {
			if m := unboundedRenderRe.FindString(s); m != "" && !strings.Contains(s, driftRenderInterval) {
				problems = append(problems,
					fmt.Sprintf("says that an instance %q with no bound in time (no %s): %q", m, driftRenderInterval, s))
			}
		}
	}
	if !told {
		problems = append(problems, "no paragraph says of a restart of the controller that no platform is held "+
			"until the Platform builds and that an instance reports `PlatformNotReady` when its inputs change "+
			"or once "+driftRenderInterval+" has passed")
	}
	return problems
}

// namesTheHoldAndBothRenderTriggers reports whether p says that no platform
// is held until the Platform builds, and names `PlatformNotReady`, a change of
// inputs and `--drift-render-interval`.
func namesTheHoldAndBothRenderTriggers(p string) bool {
	return strings.Contains(p, "no platform is held until the Platform builds") &&
		strings.Contains(p, "`PlatformNotReady`") &&
		strings.Contains(p, "inputs change") &&
		strings.Contains(p, driftRenderInterval)
}

// speaksOfAnOlderBuild reports whether s speaks of a build of the catalog on
// another core major, in the words older or another core major.
func speaksOfAnOlderBuild(s string) bool {
	lower := strings.ToLower(s)
	return strings.Contains(lower, "older") || strings.Contains(lower, "another core major")
}

var secretNameRe = regexp.MustCompile(`registryAuth:\s*secretName:\s*"([^"]+)"`)

// secretNameValue returns the Secret that the values sample of the step sets
// in registryAuth.secretName, and stops the test when the step sets none.
func secretNameValue(t *testing.T, text string) string {
	t.Helper()
	m := secretNameRe.FindStringSubmatch(text)
	if m == nil {
		t.Fatalf("the step sets no value registryAuth: secretName: \"<name>\" in a values sample")
	}
	return m[1]
}

// missingFromCore2Paragraph returns what p lacks of the move from the core 2
// line: the order controller, Platform, instances after the words core 2, that
// a failed render applies nothing and deletes nothing, and the link to the
// releases of the repository.
func missingFromCore2Paragraph(p string) []string {
	var missing []string
	if !inOrder(p, "core 2", "controller", "Platform", "instance") {
		missing = append(missing, "the words core 2, then the order controller, Platform, instances")
	}
	for _, words := range []string{"applies nothing", "deletes nothing"} {
		if !strings.Contains(p, words) {
			missing = append(missing, "that a failed render "+words)
		}
	}
	if !strings.Contains(p, "]("+releasesLink+")") {
		missing = append(missing, "a link to "+releasesLink)
	}
	return missing
}

// inOrder reports whether s holds each of words, each after the one before.
func inOrder(s string, words ...string) bool {
	at := 0
	for _, w := range words {
		i := strings.Index(s[at:], w)
		if i < 0 {
			return false
		}
		at += i + len(w)
	}
	return true
}
