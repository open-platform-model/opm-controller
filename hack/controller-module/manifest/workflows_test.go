/*
Copyright 2026.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package manifest_test

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

// workflowsDir is the folder of the repo's GitHub workflows, relative to this
// package.
var workflowsDir = filepath.Join("..", "..", "..", ".github", "workflows")

// The two steps that render the install manifest, by their workflow file, the
// name of their job and their own name.
const (
	prWorkflow    = "controller-module.yml"
	prJob         = "Install manifest on a fresh cluster"
	prRenderStep  = "Render the module at its defaults"
	relWorkflow   = "release.yml"
	relJob        = "Attach the controller module's install manifest"
	relRenderStep = "Render the install manifest from the published module"
	relPublishJob = "Publish the controller module"
)

type workflow struct {
	On struct {
		PullRequest *struct {
			Paths       []string `yaml:"paths"`
			PathsIgnore []string `yaml:"paths-ignore"`
		} `yaml:"pull_request"`
	} `yaml:"on"`
	Jobs map[string]job `yaml:"jobs"`
}

type job struct {
	Name     string `yaml:"name"`
	If       string `yaml:"if"`
	Strategy struct {
		Matrix struct {
			Include []struct {
				Check string `yaml:"check"`
			} `yaml:"include"`
		} `yaml:"matrix"`
	} `yaml:"strategy"`
	Steps []step `yaml:"steps"`
}

// reports tells whether the job reports a check of this name: its own name, or,
// for a job named by its matrix, the check of one matrix entry.
func (j job) reports(name string) bool {
	if j.Name != "${{ matrix.check }}" {
		return j.Name == name
	}
	for _, e := range j.Strategy.Matrix.Include {
		if e.Check == name {
			return true
		}
	}
	return false
}

type step struct {
	Name             string         `yaml:"name"`
	Uses             string         `yaml:"uses"`
	With             map[string]any `yaml:"with"`
	Run              string         `yaml:"run"`
	WorkingDirectory string         `yaml:"working-directory"`
}

func readWorkflow(t *testing.T, file string) workflow {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(workflowsDir, file))
	if err != nil {
		t.Fatalf("reading the workflow: %v", err)
	}
	var w workflow
	if err := yaml.Unmarshal(b, &w); err != nil {
		t.Fatalf("parsing %s: %v", file, err)
	}
	return w
}

func findJob(t *testing.T, w workflow, file, name string) job {
	t.Helper()
	for _, j := range w.Jobs {
		if j.reports(name) {
			return j
		}
	}
	t.Fatalf("%s has no job named %q", file, name)
	return job{}
}

func findStep(t *testing.T, j job, name string) step {
	t.Helper()
	for _, s := range j.Steps {
		if s.Name == name {
			return s
		}
	}
	t.Fatalf("job %q has no step named %q", j.Name, name)
	return step{}
}

// commandLines splits the run text of a step into its shell command lines: a
// line that ends in a backslash goes on with the next one, and runs of blanks
// are one blank.
func commandLines(run string) []string {
	joined := strings.ReplaceAll(run, "\\\n", " ")
	var lines []string
	for l := range strings.SplitSeq(joined, "\n") {
		l = strings.Join(strings.Fields(l), " ")
		if l != "" && !strings.HasPrefix(l, "#") {
			lines = append(lines, l)
		}
	}
	return lines
}

var (
	rendererCall = regexp.MustCompile(`(^|[\s;&|(])go run (\./)?hack/controller-module/manifest/cmd/?(\s|$)`)
	opmCall      = regexp.MustCompile(`(^|[\s;&|(])opm\s`)
	mainsTools   = regexp.MustCompile(`\$\{?TOOLS\}?`)
	versionFlag  = regexp.MustCompile(`--version(\s+|=)"?\$\{?MODULE_VERSION\}?"?(\s|$)`)
)

// rendererLine is the one command line of a render step that runs the
// renderer.
func rendererLine(t *testing.T, s step) string {
	t.Helper()
	var found []string
	for _, l := range commandLines(s.Run) {
		if rendererCall.MatchString(l) {
			found = append(found, l)
		}
	}
	if len(found) != 1 {
		t.Fatalf("step %q runs `go run ./hack/controller-module/manifest/cmd` on %d lines, want 1; its run text:\n%s",
			s.Name, len(found), s.Run)
	}
	return found[0]
}

func renderSteps(t *testing.T) map[string]step {
	t.Helper()
	return map[string]step{
		"pull request job": findStep(t, findJob(t, readWorkflow(t, prWorkflow), prWorkflow, prJob), prRenderStep),
		"release job":      findStep(t, findJob(t, readWorkflow(t, relWorkflow), relWorkflow, relJob), relRenderStep),
	}
}

func TestWorkflows_NoWorkflowHoldsOpmModuleBuild(t *testing.T) {
	entries, err := os.ReadDir(workflowsDir)
	if err != nil {
		t.Fatalf("reading the workflows: %v", err)
	}
	if len(entries) == 0 {
		t.Fatalf("%s holds no file", workflowsDir)
	}
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		b, err := os.ReadFile(filepath.Join(workflowsDir, e.Name()))
		if err != nil {
			t.Fatal(err)
		}
		for i, l := range strings.Split(string(b), "\n") {
			if strings.Contains(l, "opm module build") {
				t.Errorf("%s:%d holds `opm module build`: %s", e.Name(), i+1, strings.TrimSpace(l))
			}
		}
	}
}

func TestWorkflows_RenderStepsRunTheRendererOfTheCheckedOutTree(t *testing.T) {
	for name, s := range renderSteps(t) {
		t.Run(name, func(t *testing.T) {
			for _, l := range commandLines(s.Run) {
				if opmCall.MatchString(l) {
					t.Errorf("step %q runs the opm CLI: %s", s.Name, l)
				}
			}
			line := rendererLine(t, s)
			if mainsTools.MatchString(line) {
				t.Errorf("step %q runs the renderer from main's copy of the scripts (TOOLS): %s", s.Name, line)
			}
			if mainsTools.MatchString(s.WorkingDirectory) {
				t.Errorf("step %q runs in main's copy of the scripts: working-directory %q", s.Name, s.WorkingDirectory)
			}
		})
	}
}

func TestReleaseWorkflow_RenderStepPassesTheModuleVersion(t *testing.T) {
	s := renderSteps(t)["release job"]
	line := rendererLine(t, s)
	if !versionFlag.MatchString(line) {
		t.Errorf("step %q does not pass --version with MODULE_VERSION to the renderer: %s", s.Name, line)
	}
}

// githubPathPattern turns a pattern of a GitHub paths filter into a regular
// expression: ** matches any characters, a leading **/ also the repo root, *
// any characters but /, and ?, + and [] keep their meaning of the filter.
func githubPathPattern(p string) *regexp.Regexp {
	var b strings.Builder
	b.WriteString("^")
	for i := 0; i < len(p); i++ {
		switch {
		case strings.HasPrefix(p[i:], "**/"):
			b.WriteString("(.*/)?")
			i += 2
		case strings.HasPrefix(p[i:], "**"):
			b.WriteString(".*")
			i++
		case p[i] == '*':
			b.WriteString("[^/]*")
		case strings.ContainsRune("?+[]", rune(p[i])):
			b.WriteByte(p[i])
		default:
			b.WriteString(regexp.QuoteMeta(p[i : i+1]))
		}
	}
	b.WriteString("$")
	return regexp.MustCompile(b.String())
}

// startsOn tells whether a pull request that changes only file starts a
// workflow with these paths filters: the last pattern that matches decides,
// and a pattern that starts with ! excludes.
func startsOn(paths, pathsIgnore []string, file string) bool {
	if len(paths) == 0 {
		for _, p := range pathsIgnore {
			if githubPathPattern(p).MatchString(file) {
				return false
			}
		}
		return true
	}
	in := false
	for _, p := range paths {
		if neg, ok := strings.CutPrefix(p, "!"); ok {
			if githubPathPattern(neg).MatchString(file) {
				in = false
			}
		} else if githubPathPattern(p).MatchString(file) {
			in = true
		}
	}
	return in
}

func TestControllerModuleWorkflow_KernelPinStartsTheProof(t *testing.T) {
	w := readWorkflow(t, prWorkflow)
	if w.On.PullRequest == nil {
		t.Fatalf("%s has no pull_request trigger", prWorkflow)
	}
	if j := findJob(t, w, prWorkflow, prJob); j.If != "" {
		t.Errorf("job %q runs only when %q", prJob, j.If)
	}
	cases := []struct {
		file string
		want bool
	}{
		{"go.mod", true},
		{"go.sum", true},
		{".opm-cli-version", false},
	}
	for _, c := range cases {
		t.Run(c.file, func(t *testing.T) {
			got := startsOn(w.On.PullRequest.Paths, w.On.PullRequest.PathsIgnore, c.file)
			if got != c.want {
				t.Errorf("a pull request that changes only %s starts %q: %v, want %v (paths %q, paths-ignore %q)",
					c.file, prJob, got, c.want, w.On.PullRequest.Paths, w.On.PullRequest.PathsIgnore)
			}
		})
	}
}

// A guard: the manifest job of the release checks out the module release tag,
// so the renderer and the module it renders are the tag's.
func TestReleaseWorkflow_ManifestJobChecksOutTheTag(t *testing.T) {
	j := findJob(t, readWorkflow(t, relWorkflow), relWorkflow, relJob)
	for _, s := range j.Steps {
		if strings.HasPrefix(s.Uses, "actions/checkout@") {
			ref, _ := s.With["ref"].(string)
			if !strings.Contains(ref, "MODULE_TAG") {
				t.Errorf("step %q checks out %q, want the module release tag (MODULE_TAG)", s.Name, ref)
			}
			return
		}
	}
	t.Errorf("job %q checks out no tree", relJob)
}

// A guard: in the render step of the release, the order check and the image
// check run from TOOLS, so a recovery run uses main's fixed scripts.
func TestReleaseWorkflow_ChecksOfTheManifestAreMainsScripts(t *testing.T) {
	s := renderSteps(t)["release job"]
	for _, script := range []string{"manifest-order.sh", "manifest-image.sh"} {
		t.Run(script, func(t *testing.T) {
			call := regexp.MustCompile(
				`(^|[\s;&|(])"?\$\{?TOOLS\}?/hack/controller-module/` + regexp.QuoteMeta(script) + `"?(\s|$)`)
			n := 0
			for _, l := range commandLines(s.Run) {
				if strings.Contains(l, script) {
					n++
					if !call.MatchString(l) {
						t.Errorf("step %q runs %s from the tag's tree, not from TOOLS: %s", s.Name, script, l)
					}
				}
			}
			if n == 0 {
				t.Errorf("step %q runs no %s", s.Name, script)
			}
		})
	}
}

// A guard: in a recovery run the release gate and the opm CLI of the module
// publish stay the tag's: neither reads main's copy of the scripts.
func TestReleaseWorkflow_ReleaseGateAndCLIAreTheTags(t *testing.T) {
	j := findJob(t, readWorkflow(t, relWorkflow), relWorkflow, relPublishJob)
	gate := findStep(t, j, "Controller module release check")
	if !strings.Contains(gate.Run, "controller-module:release-check") || mainsTools.MatchString(gate.Run) {
		t.Errorf("step %q does not run the tag's release gate: %s", gate.Name, gate.Run)
	}
	n := 0
	for _, s := range j.Steps {
		if strings.Contains(s.Run, ".opm-cli-version") {
			n++
			if mainsTools.MatchString(s.Run) {
				t.Errorf("step %q reads main's .opm-cli-version, not the tag's: %s", s.Name, s.Run)
			}
		}
	}
	if n == 0 {
		t.Errorf("job %q installs no opm CLI from .opm-cli-version", relPublishJob)
	}
}
