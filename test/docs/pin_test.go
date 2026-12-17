package docs

import (
	"strings"
	"testing"

	"golang.org/x/mod/semver"
)

// firstReleaseWithUnits is the first docs-kit release that records units in
// a bundle and knows the version placeholders of a page.
const firstReleaseWithUnits = "v0.12.0"

// TestPinnedDocsKitReleaseRecordsUnits holds the docs-kit pin in
// .opm-docs-version at a release that records the unit of the controller
// module: an older opm-docs cannot write units into the bundle.
func TestPinnedDocsKitReleaseRecordsUnits(t *testing.T) {
	const path = ".opm-docs-version"
	pin := strings.TrimSuffix(string(readRepoFile(t, path)), "\n")
	if strings.ContainsAny(pin, "\r\n") || !semver.IsValid(pin) {
		t.Fatalf("%s holds %q, want one docs-kit release tag such as %s", path, pin, firstReleaseWithUnits)
	}
	if semver.Compare(pin, firstReleaseWithUnits) < 0 {
		t.Errorf("%s pins docs-kit %s, want %s or a later release: an older release records no units",
			path, pin, firstReleaseWithUnits)
	}
}
