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

package version

import (
	"encoding/json"
	"os"
	"regexp"
	"runtime/debug"
	"strings"
	"testing"
)

// semverRe matches the constant's expected shape: MAJOR.MINOR.PATCH with an
// optional pre-release, no leading "v", no build metadata.
var semverRe = regexp.MustCompile(`^\d+\.\d+\.\d+(-[0-9A-Za-z.-]+)?$`)

func TestVersionIsSemver(t *testing.T) {
	if !semverRe.MatchString(Version) {
		t.Fatalf("Version %q is not a bare semver (expected e.g. 1.0.0-alpha.2)", Version)
	}
}

// TestReleasePleaseAnnotationOnConstLine guards the release automation
// contract: the generic updater only rewrites lines annotated with
// x-release-please-version, so the annotation must sit on the same line as
// the Version constant. A reformat that detaches it would silently freeze
// the released version.
func TestReleasePleaseAnnotationOnConstLine(t *testing.T) {
	src, err := os.ReadFile("version.go")
	if err != nil {
		t.Fatalf("reading version.go: %v", err)
	}
	for line := range strings.SplitSeq(string(src), "\n") {
		if strings.Contains(line, "x-release-please-version") {
			if strings.Contains(line, "const Version = ") && strings.Contains(line, Version) {
				return
			}
			t.Fatalf("x-release-please-version annotation found on a line without the Version constant: %q", line)
		}
	}
	t.Fatal("no line in version.go carries the x-release-please-version annotation")
}

func TestFullPrefixAndMetadata(t *testing.T) {
	full := Full()
	want := "v" + Version
	if full != want && !strings.HasPrefix(full, want+"+g") {
		t.Fatalf("Full() = %q; want %q or %q with a +g<rev>[.dirty] suffix", full, want, want)
	}
}

// releaseConfig is the config of the release tool, from this package.
const releaseConfig = "../../release-please-config.json"

// TestReleaseConfigNamesNoSitePage holds the extra files of the controller
// package (the package ".") to the version constant: the release tool
// rewrites internal/version/version.go and no page under docs/site, because a
// site page names its versions through docs-kit placeholders that the site
// fills.
func TestReleaseConfigNamesNoSitePage(t *testing.T) {
	src, err := os.ReadFile(releaseConfig)
	if err != nil {
		t.Fatalf("reading %s: %v", releaseConfig, err)
	}
	var config struct {
		Packages map[string]struct {
			ExtraFiles []json.RawMessage `json:"extra-files"`
		} `json:"packages"`
	}
	if err := json.Unmarshal(src, &config); err != nil {
		t.Fatalf("%s: %v", releaseConfig, err)
	}
	root, ok := config.Packages["."]
	if !ok {
		t.Fatalf("%s has no package \".\"", releaseConfig)
	}
	versionFile := false
	for _, raw := range root.ExtraFiles {
		path := extraFilePath(t, raw)
		if path == "internal/version/version.go" {
			versionFile = true
		}
		if strings.HasPrefix(path, "docs/site/") {
			t.Errorf("%s: the extra-files of the package \".\" hold the site page %s", releaseConfig, path)
		}
	}
	if !versionFile {
		t.Errorf("%s: the extra-files of the package \".\" do not hold internal/version/version.go", releaseConfig)
	}
}

// extraFilePath returns the path of one entry of extra-files, which is a path
// or an object with a path.
func extraFilePath(t *testing.T, raw json.RawMessage) string {
	t.Helper()
	var path string
	if err := json.Unmarshal(raw, &path); err == nil {
		return path
	}
	var entry struct {
		Path string `json:"path"`
	}
	if err := json.Unmarshal(raw, &entry); err != nil {
		t.Fatalf("%s: an extra-files entry %s is neither a path nor an object with a path: %v",
			releaseConfig, raw, err)
	}
	return entry.Path
}

func TestLibraryVersion(t *testing.T) {
	lib := func(m *debug.Module) *debug.BuildInfo {
		return &debug.BuildInfo{Deps: []*debug.Module{
			{Path: "github.com/fluxcd/pkg/ssa", Version: "v0.50.0"},
			m,
		}}
	}
	cases := []struct {
		name string
		info *debug.BuildInfo
		ok   bool
		want string
	}{
		{"plain dependency", lib(&debug.Module{Path: libraryModule, Version: "v1.0.0-beta.4"}), true, "v1.0.0-beta.4"},
		{"replaced by a version", lib(&debug.Module{Path: libraryModule, Version: "v1.0.0-beta.4",
			Replace: &debug.Module{Path: "github.com/fork/library", Version: "v1.0.0-beta.5"}}), true, "v1.0.0-beta.5"},
		{"replaced by a path", lib(&debug.Module{Path: libraryModule, Version: "v1.0.0-beta.4",
			Replace: &debug.Module{Path: "../library"}}), true, "(devel) ../library"},
		{"absent", lib(&debug.Module{Path: "github.com/other/module", Version: "v1.0.0"}), true, ""},
		{"no build info", nil, false, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := libraryVersion(tc.info, tc.ok); got != tc.want {
				t.Fatalf("libraryVersion = %q, want %q", got, tc.want)
			}
		})
	}
}
