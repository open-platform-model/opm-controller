package docs

import (
	"encoding/json"
	"strings"
	"testing"

	"cuelang.org/go/cue"
	"cuelang.org/go/cue/cuecontext"
	"golang.org/x/mod/semver"
)

const (
	// moduleUnit is the docs-kit unit that records the version of the
	// controller module in every build of the opm-controller bundle. The site
	// fills the placeholder of the module version on the install page from it.
	moduleUnit = "opm-controller-module"
	// moduleUnitKey is the package of the controller module in the release
	// manifest and the release config.
	moduleUnitKey = "modules/opm_controller"
	// releaseManifest is the file that docs-kit reads the unit from when the
	// unit names no file of its own.
	releaseManifest = ".release-please-manifest.json"
	releaseConfig   = "release-please-config.json"
)

// TestDocsBundleRecordsTheControllerModuleVersion holds docs-kit.cue to the
// release files: the bundle opm-controller declares the unit
// opm-controller-module, its key is the package of the controller module in
// the release manifest, the manifest holds a version without v for it, and the
// release config has that package. An edit that drops the unit fails here and
// names it, because the site cannot fill the module version of the install
// page without it.
func TestDocsBundleRecordsTheControllerModuleVersion(t *testing.T) {
	key, file := readModuleUnit(t)

	if file != "" && file != releaseManifest {
		t.Errorf("docs-kit.cue: the unit %q reads %q, want the release manifest %q", moduleUnit, file, releaseManifest)
	}
	if key != moduleUnitKey {
		t.Errorf("docs-kit.cue: the unit %q has the key %q, want %q", moduleUnit, key, moduleUnitKey)
	}

	var manifest map[string]string
	if err := json.Unmarshal(readRepoFile(t, releaseManifest), &manifest); err != nil {
		t.Fatalf("%s: %v", releaseManifest, err)
	}
	version, ok := manifest[key]
	switch {
	case !ok:
		t.Errorf("the key %q of the unit %q is no key of %s", key, moduleUnit, releaseManifest)
	case strings.HasPrefix(version, "v") || !semver.IsValid("v"+version):
		t.Errorf("%s holds %q for %q, want a version without v such as 0.2.2", releaseManifest, version, key)
	}

	var config struct {
		Packages map[string]json.RawMessage `json:"packages"`
	}
	if err := json.Unmarshal(readRepoFile(t, releaseConfig), &config); err != nil {
		t.Fatalf("%s: %v", releaseConfig, err)
	}
	if _, ok := config.Packages[key]; !ok {
		t.Errorf("the key %q of the unit %q is no package of %s", key, moduleUnit, releaseConfig)
	}
}

// readModuleUnit returns the key of the unit opm-controller-module of the
// bundle opm-controller in docs-kit.cue, and its file when it names one. It
// stops the test, naming the unit, when the bundle does not declare it.
func readModuleUnit(t *testing.T) (key, file string) {
	t.Helper()
	const path = "docs-kit.cue"
	v := cuecontext.New().CompileBytes(readRepoFile(t, path), cue.Filename(path))
	if err := v.Err(); err != nil {
		t.Fatalf("compile %s: %v", path, err)
	}
	unit := v.LookupPath(cue.MakePath(
		cue.Str("bundles"), cue.Str("opm-controller"), cue.Str("units"), cue.Str(moduleUnit)))
	if !unit.Exists() {
		t.Fatalf("%s: the bundle \"opm-controller\" declares no unit %q, so no build of the bundle records "+
			"the version of the controller module; declare units: %q: key: %q",
			path, moduleUnit, moduleUnit, moduleUnitKey)
	}
	key, err := unit.LookupPath(cue.ParsePath("key")).String()
	if err != nil {
		t.Fatalf("%s: the key of the unit %q: %v", path, moduleUnit, err)
	}
	if f := unit.LookupPath(cue.ParsePath("file")); f.Exists() {
		file, err = f.String()
		if err != nil {
			t.Fatalf("%s: the file of the unit %q: %v", path, moduleUnit, err)
		}
	}
	return key, file
}
