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
	"bytes"
	"errors"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

// The jobs of release.yml that a module release runs, by their key.
const (
	refreshJobKey        = "module-docs-refresh"
	manifestJobKey       = "module-manifest"
	publishReleaseJobKey = "module-publish-release"
	controllerTagOutput  = "controller_tag"
	docsKitPublish       = "open-platform-model/docs-kit/.github/workflows/publish.yml"
)

// repoRoot is the root of the repo, relative to this package.
var repoRoot = filepath.Join("..", "..", "..")

// controllerCue is the controller package of the module, relative to the root
// of a tree.
var controllerCue = filepath.Join("modules", "opm_controller", "controller", "controller.cue")

// needsList is the needs of a job: one job key or a list of them.
type needsList []string

func (n *needsList) UnmarshalYAML(v *yaml.Node) error {
	switch v.Kind {
	case yaml.ScalarNode:
		*n = needsList{v.Value}
		return nil
	case yaml.SequenceNode:
		var l []string
		if err := v.Decode(&l); err != nil {
			return err
		}
		*n = l
		return nil
	default:
		return fmt.Errorf("line %d: needs is neither a job key nor a list of them", v.Line)
	}
}

type releaseWorkflow struct {
	Jobs map[string]releaseJob `yaml:"jobs"`
}

type releaseJob struct {
	Name        string            `yaml:"name"`
	Needs       needsList         `yaml:"needs"`
	If          string            `yaml:"if"`
	Permissions any               `yaml:"permissions"`
	Uses        string            `yaml:"uses"`
	With        map[string]any    `yaml:"with"`
	Outputs     map[string]string `yaml:"outputs"`
	Steps       []releaseStep     `yaml:"steps"`
}

type releaseStep struct {
	ID              string `yaml:"id"`
	Name            string `yaml:"name"`
	Run             string `yaml:"run"`
	Shell           string `yaml:"shell"`
	ContinueOnError any    `yaml:"continue-on-error"`
}

func releaseJobs(t *testing.T) map[string]releaseJob {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(workflowsDir, relWorkflow))
	if err != nil {
		t.Fatalf("reading the workflow: %v", err)
	}
	var w releaseWorkflow
	if err := yaml.Unmarshal(b, &w); err != nil {
		t.Fatalf("parsing %s: %v", relWorkflow, err)
	}
	return w.Jobs
}

func releaseJobByKey(t *testing.T, jobs map[string]releaseJob, key string) releaseJob {
	t.Helper()
	j, ok := jobs[key]
	if !ok {
		t.Fatalf("%s has no job %s", relWorkflow, key)
	}
	return j
}

// conjuncts splits the if of a job, without its ${{ }}, at each &&, with
// runs of blanks as one blank.
func conjuncts(cond string) []string {
	s := strings.TrimSpace(cond)
	if inner, ok := strings.CutPrefix(s, "${{"); ok {
		s, _ = strings.CutSuffix(inner, "}}")
	}
	var parts []string
	for p := range strings.SplitSeq(s, "&&") {
		parts = append(parts, strings.Join(strings.Fields(p), " "))
	}
	return parts
}

var outputOfStep = regexp.MustCompile(`^\$\{\{\s*steps\.([A-Za-z0-9_-]+)\.outputs\.([A-Za-z0-9_-]+)\s*\}\}$`)

// controllerTagStep is the step of the manifest job whose output the job
// gives as controller_tag, with the name of that step output.
func controllerTagStep(t *testing.T, jobs map[string]releaseJob) (releaseStep, string) {
	t.Helper()
	j := releaseJobByKey(t, jobs, manifestJobKey)
	value, ok := j.Outputs[controllerTagOutput]
	if !ok {
		t.Fatalf("job %s has no output %s; its outputs: %v", manifestJobKey, controllerTagOutput, j.Outputs)
	}
	m := outputOfStep.FindStringSubmatch(strings.TrimSpace(value))
	if m == nil {
		t.Fatalf("output %s of job %s is %q, want the output of one of its steps", controllerTagOutput, manifestJobKey, value)
	}
	toolsAt := -1
	for i, s := range j.Steps {
		if strings.Contains(s.Run, "TOOLS=") && strings.Contains(s.Run, "GITHUB_ENV") {
			toolsAt = i
		}
		if s.ID == m[1] {
			if toolsAt < 0 {
				t.Errorf("step %q runs before the step that sets TOOLS", s.Name)
			}
			return s, m[2]
		}
	}
	t.Fatalf("job %s has no step with the id %q", manifestJobKey, m[1])
	return releaseStep{}, ""
}

// tagTree writes a scratch tree whose controller package holds version as
// its Version, the way the module release tag holds it.
func tagTree(t *testing.T, version string) string {
	t.Helper()
	dir := t.TempDir()
	f := filepath.Join(dir, controllerCue)
	if err := os.MkdirAll(filepath.Dir(f), 0o755); err != nil {
		t.Fatal(err)
	}
	body := `// Package controller names the one controller release this module version
// deploys.
package controller

// The controller release this module version deploys, bare SemVer.
Version: "` + version + `"

Image: {
	repository: "ghcr.io/open-platform-model/opm-controller"
	tag:        "v\(Version)"
	digest: "sha256:b1925945c58a65f6cedf6ececa442f9b4c13b0e84e87da8460f7631e7769198e"
}
`
	if err := os.WriteFile(f, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

// githubOutputs reads a GITHUB_OUTPUT file: name=value lines and the
// name<<DELIMITER form.
func githubOutputs(t *testing.T, file string) map[string]string {
	t.Helper()
	b, err := os.ReadFile(file)
	if err != nil {
		t.Fatalf("reading GITHUB_OUTPUT: %v", err)
	}
	out := map[string]string{}
	lines := strings.Split(string(b), "\n")
	for i := 0; i < len(lines); i++ {
		if name, delim, ok := strings.Cut(lines[i], "<<"); ok && !strings.Contains(name, "=") {
			var value []string
			for i++; i < len(lines) && lines[i] != delim; i++ {
				value = append(value, lines[i])
			}
			out[name] = strings.Join(value, "\n")
			continue
		}
		if name, value, ok := strings.Cut(lines[i], "="); ok {
			out[name] = value
		}
	}
	return out
}

// runStep runs the run text of a step the way the runner does, in tree as
// the checkout of the module release tag, with TOOLS at this repo's root. It
// returns the outputs that the step wrote and its exit status.
func runStep(t *testing.T, s releaseStep, tree string) (map[string]string, int) {
	t.Helper()
	if strings.Contains(s.Run, "${{") {
		t.Fatalf("step %q holds an expression in its run text:\n%s", s.Name, s.Run)
	}
	var shell []string
	switch s.Shell {
	case "":
		shell = []string{"bash", "-e"}
	case "bash":
		shell = []string{"bash", "--noprofile", "--norc", "-eo", "pipefail"}
	default:
		t.Fatalf("step %q runs in the shell %q, which this test does not run", s.Name, s.Shell)
	}
	tools, err := filepath.Abs(repoRoot)
	if err != nil {
		t.Fatal(err)
	}
	tmp := t.TempDir()
	script := filepath.Join(tmp, "step.sh")
	output := filepath.Join(tmp, "github_output")
	for _, f := range []string{script, output, filepath.Join(tmp, "github_env")} {
		if err := os.WriteFile(f, nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(script, []byte(s.Run), 0o644); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(shell[0], append(shell[1:], script)...)
	cmd.Dir = tree
	cmd.Env = []string{
		"PATH=" + os.Getenv("PATH"),
		"HOME=" + tmp,
		"TOOLS=" + tools,
		"GITHUB_OUTPUT=" + output,
		"GITHUB_ENV=" + filepath.Join(tmp, "github_env"),
		"GITHUB_WORKSPACE=" + tree,
		"RUNNER_TEMP=" + tmp,
		"MODULE_TAG=opm_controller-v0.2.3",
		"MODULE_VERSION=0.2.3",
		"SCRIPTS_REF=opm_controller-v0.2.3",
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	code := 0
	if err := cmd.Run(); err != nil {
		var exit *exec.ExitError
		if !errors.As(err, &exit) {
			t.Fatalf("running step %q: %v", s.Name, err)
		}
		code = exit.ExitCode()
		t.Logf("step %q exits %d; standard error:\n%s", s.Name, code, stderr.String())
	}
	return githubOutputs(t, output), code
}

func TestReleaseWorkflow_ModuleReleaseRefreshesTheDocsBundleOfItsController(t *testing.T) {
	jobs := releaseJobs(t)
	j := releaseJobByKey(t, jobs, refreshJobKey)

	pin, err := os.ReadFile(filepath.Join(repoRoot, ".opm-docs-version"))
	if err != nil {
		t.Fatalf("reading the docs-kit pin: %v", err)
	}
	if want := docsKitPublish + "@" + strings.TrimSpace(string(pin)); j.Uses != want {
		t.Errorf("job %s calls %q, want %q", refreshJobKey, j.Uses, want)
	}

	for input, want := range map[string]any{"project": "opm-controller", "mode": "revision", "refresh-units": true} {
		if got, ok := j.With[input]; !ok || got != want {
			t.Errorf("job %s passes %s: %v (%T), want %v (%T)", refreshJobKey, input, got, got, want, want)
		}
	}
	tag, _ := j.With["tag"].(string)
	wantTag := regexp.MustCompile(`^\$\{\{\s*needs\.` + manifestJobKey + `\.outputs\.` + controllerTagOutput + `\s*\}\}$`)
	if !wantTag.MatchString(strings.TrimSpace(tag)) {
		t.Errorf("job %s passes the tag %q, want the output %s of job %s",
			refreshJobKey, tag, controllerTagOutput, manifestJobKey)
	}
	if !slices.Contains(j.Needs, manifestJobKey) {
		t.Errorf("job %s needs %v, which does not hold %s, whose output it reads", refreshJobKey, j.Needs, manifestJobKey)
	}

	// The tag comes from the step that runs the script on the tree of the
	// module release tag.
	s, name := controllerTagStep(t, jobs)
	out, code := runStep(t, s, tagTree(t, "1.0.0-beta.13"))
	if code != 0 || out[name] != "v1.0.0-beta.13" {
		t.Errorf("for a module that deploys 1.0.0-beta.13, step %q exits %d and writes %s=%q, want 0 and %q",
			s.Name, code, name, out[name], "v1.0.0-beta.13")
	}
}

func TestReleaseWorkflow_ControllerReleaseAloneStartsNoRefresh(t *testing.T) {
	j := releaseJobByKey(t, releaseJobs(t), refreshJobKey)
	if !slices.Contains(j.Needs, publishReleaseJobKey) {
		t.Errorf("job %s needs %v, want it to need %s", refreshJobKey, j.Needs, publishReleaseJobKey)
	}
	if strings.Contains(j.If, "||") {
		t.Errorf("job %s runs when %q, which holds ||", refreshJobKey, j.If)
	}
	want := "needs." + publishReleaseJobKey + ".result == 'success'"
	if !slices.Contains(conjuncts(j.If), want) {
		t.Errorf("job %s runs when %q, want a condition that holds %q", refreshJobKey, j.If, want)
	}
}

func TestReleaseWorkflow_RecoveryDispatchRefreshesToo(t *testing.T) {
	j := releaseJobByKey(t, releaseJobs(t), refreshJobKey)
	parts := conjuncts(j.If)
	if parts[0] != "!cancelled()" {
		t.Errorf("job %s runs when %q, want a condition that starts with !cancelled(), as the module jobs before it",
			refreshJobKey, j.If)
	}
	for _, word := range []string{"release-please", "github.event_name"} {
		if strings.Contains(j.If, word) {
			t.Errorf("job %s runs when %q, which names %s: the recovery dispatch skips release-please",
				refreshJobKey, j.If, word)
		}
	}
}

func TestReleaseWorkflow_RefreshHoldsNoOtherGrant(t *testing.T) {
	j := releaseJobByKey(t, releaseJobs(t), refreshJobKey)
	got := map[string]string{}
	m, ok := j.Permissions.(map[string]any)
	if !ok {
		t.Fatalf("job %s holds the permissions %v, want a map of grants", refreshJobKey, j.Permissions)
	}
	for k, v := range m {
		got[k] = fmt.Sprint(v)
	}
	want := map[string]string{"contents": "read", "packages": "write", "id-token": "write"}
	if !maps.Equal(got, want) {
		t.Errorf("job %s holds the permissions %v, want %v and nothing else", refreshJobKey, got, want)
	}
}

func TestReleaseWorkflow_FailedRefreshHoldsNoRelease(t *testing.T) {
	jobs := releaseJobs(t)
	releaseJobByKey(t, jobs, refreshJobKey)
	for key, j := range jobs {
		if slices.Contains(j.Needs, refreshJobKey) {
			t.Errorf("job %s needs %s, so a failed refresh would skip it", key, refreshJobKey)
		}
	}
}

func TestReleaseWorkflow_ManifestJobNamesTheControllerRelease(t *testing.T) {
	s, name := controllerTagStep(t, releaseJobs(t))
	out, code := runStep(t, s, tagTree(t, "1.0.0-beta.13"))
	if code != 0 {
		t.Errorf("step %q exits %d on a tree whose module deploys 1.0.0-beta.13, want 0", s.Name, code)
	}
	if got := out[name]; got != "v1.0.0-beta.13" {
		t.Errorf("step %q writes %s=%q, want %q", s.Name, name, got, "v1.0.0-beta.13")
	}
}

func TestReleaseWorkflow_FailedReadHoldsNoRelease(t *testing.T) {
	s, name := controllerTagStep(t, releaseJobs(t))
	out, code := runStep(t, s, tagTree(t, "next"))
	if got := out[name]; got != "" {
		t.Errorf("step %q writes %s=%q for a module with no release version, want it empty", s.Name, name, got)
	}
	if code != 0 && s.ContinueOnError != true {
		t.Errorf("step %q fails (exit %d) and has continue-on-error %v, so a failed read fails the job",
			s.Name, code, s.ContinueOnError)
	}
}

// runControllerTag runs the controller tag script in dir with args, and
// returns its standard output, its standard error and its exit status.
func runControllerTag(t *testing.T, dir string, args ...string) (string, string, int) {
	t.Helper()
	script, err := filepath.Abs(filepath.Join(repoRoot, "hack", "controller-module", "controller-tag.sh"))
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(script, args...)
	cmd.Dir = dir
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	code := 0
	if err := cmd.Run(); err != nil {
		var exit *exec.ExitError
		if !errors.As(err, &exit) {
			t.Fatalf("running %s: %v", script, err)
		}
		code = exit.ExitCode()
	}
	return stdout.String(), stderr.String(), code
}

func TestControllerTag_ModuleNamesARelease(t *testing.T) {
	stdout, stderr, code := runControllerTag(t, tagTree(t, "1.0.0-beta.13"))
	if code != 0 || stdout != "v1.0.0-beta.13\n" {
		t.Errorf("the script prints %q and exits %d, want %q and 0; standard error:\n%s",
			stdout, code, "v1.0.0-beta.13\n", stderr)
	}
}

func TestControllerTag_ModuleNamesNoReleaseVersion(t *testing.T) {
	stdout, stderr, code := runControllerTag(t, tagTree(t, "next"))
	if code != 1 {
		t.Errorf("the script exits %d, want 1; standard error:\n%s", code, stderr)
	}
	if stdout != "" {
		t.Errorf("the script prints %q, want no tag", stdout)
	}
	for _, want := range []string{controllerCue, "next"} {
		if !strings.Contains(stderr, want) {
			t.Errorf("standard error does not name %q:\n%s", want, stderr)
		}
	}
}

func TestControllerTag_FileIsMissing(t *testing.T) {
	dir := t.TempDir()
	stdout, stderr, code := runControllerTag(t, dir, filepath.Join(dir, "no-such", "controller.cue"))
	if code != 2 {
		t.Errorf("the script exits %d, want 2; standard error:\n%s", code, stderr)
	}
	if stdout != "" {
		t.Errorf("the script prints %q, want no tag", stdout)
	}
}
