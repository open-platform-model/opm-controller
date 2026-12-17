// Package docs tests the docs config of the repository and the pages that the
// docs bundle ships, by reading them as text or data. It needs no cluster.
package docs

import (
	"os"
	"path/filepath"
	"testing"
)

// repoRoot returns the root of the repository: the nearest folder above the
// working directory of the test that holds go.mod.
func repoRoot(t *testing.T) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatalf("working directory: %v", err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatal("no go.mod in any folder above the working directory")
		}
		dir = parent
	}
}

// readRepoFile returns the bytes of the file at rel, a path from the root of
// the repository.
func readRepoFile(t *testing.T, rel string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(repoRoot(t), rel))
	if err != nil {
		t.Fatalf("read %s: %v", rel, err)
	}
	return b
}
