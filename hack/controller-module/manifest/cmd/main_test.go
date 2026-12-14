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

package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// testValuesFile is the values file of the install manifest, relative to this
// package. The test passes it so that only the directory can fail the render.
var testValuesFile = filepath.Join("..", "..", "defaults.cue")

func TestRun_DirectoryWithNoModuleWritesNothing(t *testing.T) {
	t.Setenv("CUE_REGISTRY", "opmodel.dev=ghcr.io/open-platform-model,registry.cue.works")
	values, err := filepath.Abs(testValuesFile)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(values); err != nil {
		t.Fatalf("the values file of the install manifest: %v", err)
	}

	dirs := map[string]func(t *testing.T) string{
		"empty directory": func(t *testing.T) string { return t.TempDir() },
		"directory with a file that is no module": func(t *testing.T) string {
			dir := t.TempDir()
			if err := os.WriteFile(filepath.Join(dir, "README.md"), []byte("no module here\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			return dir
		},
	}
	for name, makeDir := range dirs {
		t.Run(name, func(t *testing.T) {
			dir := makeDir(t)
			var stdout, stderr bytes.Buffer

			code := run(t.Context(), []string{"--dir", dir, "--values", values}, &stdout, &stderr)

			if code != 1 {
				t.Errorf("exit code = %d, want 1", code)
			}
			if stdout.Len() != 0 {
				t.Errorf("standard output = %q, want nothing", stdout.String())
			}
			msg := strings.TrimSpace(stderr.String())
			if msg == "" {
				t.Errorf("standard error is empty, want one message")
			}
			if strings.Contains(msg, "goroutine ") {
				t.Errorf("standard error holds a stack trace, want one message:\n%s", msg)
			}
		})
	}
}
