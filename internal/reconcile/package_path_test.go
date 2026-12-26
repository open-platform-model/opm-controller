package reconcile

import (
	"os"
	"path/filepath"
	"testing"
)

// A folder whose name holds two dots is a folder, and ".." elements never
// leave the artifact.
func TestResolvePackagePath_Dots(t *testing.T) {
	root := t.TempDir()
	for _, dir := range []string{"v1..2", "a"} {
		if err := os.MkdirAll(filepath.Join(root, dir), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, dir, "instance.cue"), []byte("package a\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for path, want := range map[string]string{"v1..2": "v1..2", "./v1..2/": "v1..2", "../../a": "a", "/a": "a"} {
		got, err := resolvePackagePath(root, path)
		if err != nil || got != filepath.Join(root, want) {
			t.Errorf("resolvePackagePath(%q) = %q, %v; want the folder %q", path, got, err, want)
		}
	}
}
