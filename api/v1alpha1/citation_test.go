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

// The tests in this file keep the text that a user reads free of enhancement
// citations: the generated CRDs, the comments of this package (which
// controller-gen copies into the CRDs), the samples and the strings of the
// controller command. An enhancement id means nothing to a user, so each
// such text gives its reason in words.
package v1alpha1_test

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// The root-relative paths that the test reads.
const (
	crdBasesDir = "config/crd/bases"
	cueForm     = "modules/opm_controller/zz_generated_crds.cue"
	installForm = "dist/install.yaml"
	apiDir      = "api/v1alpha1"
	samplesDir  = "config/samples"
	cmdDir      = "cmd"
)

// citation is one enhancement citation: the word, white space (a line break
// counts) and a four-digit id, in any letter case.
var citation = regexp.MustCompile(`(?i)\benhancement\s+[0-9]{4}\b`)

// space is a run of white space inside a matched citation. A hit prints it as
// one space, so that a citation split over two lines prints on one line.
var space = regexp.MustCompile(`\s+`)

// hits returns "<file>:<line>: <matched text>" for each citation in data,
// where the line is the one on which the citation starts.
func hits(file string, data []byte) []string {
	locs := citation.FindAllIndex(data, -1)
	out := make([]string, 0, len(locs))
	for _, loc := range locs {
		line := 1 + bytes.Count(data[:loc[0]], []byte("\n"))
		out = append(out, fmt.Sprintf("%s:%d: %s", file, line, space.ReplaceAll(data[loc[0]:loc[1]], []byte(" "))))
	}
	return out
}

// stringHits parses the Go source src of file and returns the same form for
// each string that holds a citation. The literals of one + chain count as one
// string, and the line is the one on which the string starts. Comments are
// not read: the repo guide allows a citation in a Go comment of the command.
func stringHits(file string, src []byte) ([]string, error) {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, file, src, parser.SkipObjectResolution)
	if err != nil {
		return nil, fmt.Errorf("parsing %s: %w", file, err)
	}
	var out []string
	report := func(start token.Pos, s string) {
		line := fset.Position(start).Line
		for _, m := range citation.FindAllString(s, -1) {
			out = append(out, fmt.Sprintf("%s:%d: %s", file, line, space.ReplaceAllString(m, " ")))
		}
	}
	var visit func(n ast.Node) bool
	visit = func(n ast.Node) bool {
		switch e := n.(type) {
		case *ast.BinaryExpr:
			if e.Op != token.ADD {
				return true
			}
			// A NUL ends a run of literals at an operand that is not a
			// literal: it is no white space, so no citation spans it.
			var parts []string
			for _, op := range operands(e) {
				if s, ok := stringLit(op); ok {
					parts = append(parts, s)
					continue
				}
				parts = append(parts, "\x00")
				ast.Inspect(op, visit)
			}
			report(e.Pos(), strings.Join(parts, ""))
			return false
		case *ast.BasicLit:
			if s, ok := stringLit(e); ok {
				report(e.Pos(), s)
			}
		}
		return true
	}
	ast.Inspect(f, visit)
	return out, nil
}

// operands flattens a chain of + into its operands, in order.
func operands(e ast.Expr) []ast.Expr {
	if p, ok := e.(*ast.ParenExpr); ok {
		e = p.X
	}
	b, ok := e.(*ast.BinaryExpr)
	if !ok || b.Op != token.ADD {
		return []ast.Expr{e}
	}
	return append(operands(b.X), operands(b.Y)...)
}

// stringLit returns the value of a string literal.
func stringLit(e ast.Expr) (string, bool) {
	lit, ok := e.(*ast.BasicLit)
	if !ok || lit.Kind != token.STRING {
		return "", false
	}
	s, err := strconv.Unquote(lit.Value)
	if err != nil {
		return lit.Value, true
	}
	return s, true
}

// files returns the root-relative, slash-separated paths of the files in dir
// whose names keep accepts, in the subfolders too when deep is true. It
// fails, naming dir, when dir cannot be read or holds no such file, so that a
// moved folder cannot make a test pass with nothing read.
func files(root, dir string, deep bool, keep func(name string) bool) ([]string, error) {
	top := filepath.Join(root, filepath.FromSlash(dir))
	var out []string
	err := filepath.WalkDir(top, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if p != top && !deep {
				return filepath.SkipDir
			}
			return nil
		}
		if !keep(d.Name()) {
			return nil
		}
		rel, err := filepath.Rel(root, p)
		if err != nil {
			return err
		}
		out = append(out, filepath.ToSlash(rel))
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("reading %s: %w", dir, err)
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("%s holds no file to read", dir)
	}
	return out, nil
}

func anyFile(string) bool { return true }

func isYAML(name string) bool { return strings.HasSuffix(name, ".yaml") }

func isGoSource(name string) bool {
	return strings.HasSuffix(name, ".go") && !strings.HasSuffix(name, "_test.go")
}

// textHits reads each root-relative path as text and returns its hits. It
// fails, naming the path, when a file cannot be read.
func textHits(root string, paths []string) ([]string, error) {
	var out []string
	for _, rel := range paths {
		data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
		if err != nil {
			return nil, fmt.Errorf("reading %s: %w", rel, err)
		}
		out = append(out, hits(rel, data)...)
	}
	return out, nil
}

// generatedCRDHits reads the three generated forms of the CRDs under root:
// every YAML file under config/crd/bases, the generated CUE data of the
// controller module and dist/install.yaml.
func generatedCRDHits(root string) ([]string, error) {
	bases, err := files(root, crdBasesDir, true, isYAML)
	if err != nil {
		return nil, err
	}
	return textHits(root, append(bases, cueForm, installForm))
}

// apiCommentHits reads the Go files of the API package that are not test
// files, as text. It reads the package folder only, not testdata.
func apiCommentHits(root string) ([]string, error) {
	paths, err := files(root, apiDir, false, isGoSource)
	if err != nil {
		return nil, err
	}
	return textHits(root, paths)
}

// sampleHits reads every file under config/samples as text, so that a YAML
// comment counts as much as a value.
func sampleHits(root string) ([]string, error) {
	paths, err := files(root, samplesDir, true, anyFile)
	if err != nil {
		return nil, err
	}
	return textHits(root, paths)
}

// commandStringHits reads the strings of the Go files under cmd that are not
// test files.
func commandStringHits(root string) ([]string, error) {
	paths, err := files(root, cmdDir, true, isGoSource)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, rel := range paths {
		src, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
		if err != nil {
			return nil, fmt.Errorf("reading %s: %w", rel, err)
		}
		found, err := stringHits(rel, src)
		if err != nil {
			return nil, err
		}
		out = append(out, found...)
	}
	return out, nil
}

// repoRoot returns the root of the repository, two folders above this one.
func repoRoot(t *testing.T) string {
	t.Helper()
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, "go.mod")); err != nil {
		t.Fatalf("no repository root at %s: %v", root, err)
	}
	return root
}

// failOnHits fails the test with one line for each citation found.
func failOnHits(t *testing.T, found []string) {
	t.Helper()
	if len(found) > 0 {
		t.Errorf("found %d enhancement citations in text that a user reads; give the reason in words instead:\n%s",
			len(found), strings.Join(found, "\n"))
	}
}

// testdata returns the content of a file of the testdata folder.
func testdata(t *testing.T, name string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// writeTree writes each root-relative path of tree under root, with its content.
func writeTree(t *testing.T, root string, tree map[string]string) {
	t.Helper()
	for rel, content := range tree {
		p := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// clean is the content of a file that holds no citation.
const clean = "description: a form of the CRDs that holds no citation\n"

const widgetCRD = crdBasesDir + "/opmodel.dev_widgets.yaml"

func assertHits(t *testing.T, got []string, err error, want []string) {
	t.Helper()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !slices.Equal(got, want) {
		t.Errorf("hits =\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func TestTrackedGeneratedCRDsHoldNoCitation(t *testing.T) {
	found, err := generatedCRDHits(repoRoot(t))
	if err != nil {
		t.Fatal(err)
	}
	failOnHits(t, found)
}

func TestAPIPackageCommentsHoldNoCitation(t *testing.T) {
	found, err := apiCommentHits(repoRoot(t))
	if err != nil {
		t.Fatal(err)
	}
	failOnHits(t, found)
}

func TestSamplesHoldNoCitation(t *testing.T) {
	found, err := sampleHits(repoRoot(t))
	if err != nil {
		t.Fatal(err)
	}
	failOnHits(t, found)
}

func TestCommandStringsHoldNoCitation(t *testing.T) {
	found, err := commandStringHits(repoRoot(t))
	if err != nil {
		t.Fatal(err)
	}
	failOnHits(t, found)
}

func TestCitationInGeneratedCRDIsReportedWithFileAndLine(t *testing.T) {
	crd := testdata(t, "crd_citation_one_line.yaml")
	for _, form := range []string{widgetCRD, cueForm, installForm} {
		t.Run(form, func(t *testing.T) {
			root := t.TempDir()
			tree := map[string]string{widgetCRD: clean, cueForm: clean, installForm: clean}
			tree[form] = crd
			writeTree(t, root, tree)

			got, err := generatedCRDHits(root)
			assertHits(t, got, err, []string{
				form + ":16: enhancement 0015",
				form + ":17: Enhancement 0006",
			})
		})
	}
}

func TestCitationSplitOverTwoLinesIsReportedAtItsFirstLine(t *testing.T) {
	root := t.TempDir()
	writeTree(t, root, map[string]string{
		widgetCRD:   testdata(t, "crd_citation_split_lines.yaml"),
		cueForm:     clean,
		installForm: clean,
	})

	got, err := generatedCRDHits(root)
	assertHits(t, got, err, []string{widgetCRD + ":16: enhancement 0015"})
}

func TestUnreadableGeneratedFormFailsNamingItsPath(t *testing.T) {
	cases := []struct {
		name  string
		tree  map[string]string
		empty string
		want  string
	}{
		{
			name: "no folder config/crd/bases",
			tree: map[string]string{cueForm: clean, installForm: clean},
			want: crdBasesDir,
		},
		{
			name:  "config/crd/bases holds no CRD file",
			tree:  map[string]string{cueForm: clean, installForm: clean},
			empty: crdBasesDir,
			want:  crdBasesDir,
		},
		{
			name: "no generated CUE data",
			tree: map[string]string{widgetCRD: clean, installForm: clean},
			want: cueForm,
		},
		{
			name: "no dist/install.yaml",
			tree: map[string]string{widgetCRD: clean, cueForm: clean},
			want: installForm,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			writeTree(t, root, tc.tree)
			if tc.empty != "" {
				if err := os.MkdirAll(filepath.Join(root, filepath.FromSlash(tc.empty)), 0o755); err != nil {
					t.Fatal(err)
				}
			}

			_, err := generatedCRDHits(root)
			if err == nil {
				t.Fatalf("generatedCRDHits returned no error, want one that names %s", tc.want)
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Errorf("error %q does not name %s", err, tc.want)
			}
		})
	}

	t.Run("all three forms present", func(t *testing.T) {
		root := t.TempDir()
		writeTree(t, root, map[string]string{widgetCRD: clean, cueForm: clean, installForm: clean})

		got, err := generatedCRDHits(root)
		assertHits(t, got, err, nil)
	})
}

func TestCitationInSampleCommentIsReported(t *testing.T) {
	root := t.TempDir()
	sample := samplesDir + "/opmodel.dev_v1alpha1_platform.yaml"
	writeTree(t, root, map[string]string{sample: testdata(t, "sample_citation_in_comment.yaml")})

	got, err := sampleHits(root)
	assertHits(t, got, err, []string{sample + ":8: enhancement 0010"})
}

func TestEmptySamplesFolderFailsNamingItsPath(t *testing.T) {
	for name, makeDir := range map[string]bool{"no folder": false, "empty folder": true} {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			if makeDir {
				if err := os.MkdirAll(filepath.Join(root, filepath.FromSlash(samplesDir)), 0o755); err != nil {
					t.Fatal(err)
				}
			}

			_, err := sampleHits(root)
			if err == nil {
				t.Fatalf("sampleHits returned no error, want one that names %s", samplesDir)
			}
			if !strings.Contains(err.Error(), samplesDir) {
				t.Errorf("error %q does not name %s", err, samplesDir)
			}
		})
	}
}

func TestCitationSplitOverJoinedLiteralsIsReportedAtTheStringStart(t *testing.T) {
	root := t.TempDir()
	writeTree(t, root, map[string]string{cmdDir + "/main.go": testdata(t, "cmd_citation_split_literals.go")})

	got, err := commandStringHits(root)
	assertHits(t, got, err, []string{cmdDir + "/main.go:8: enhancement 0019"})
}

func TestCitationInCommandCommentIsNotReported(t *testing.T) {
	src := testdata(t, "cmd_citation_in_comment_only.go")
	// The data holds a citation in a comment, so an empty result below
	// proves that comments are not read.
	if got := hits("main.go", []byte(src)); !slices.Equal(got, []string{"main.go:7: enhancement 0019"}) {
		t.Fatalf("test data changed: its text hits are %v", got)
	}
	root := t.TempDir()
	writeTree(t, root, map[string]string{cmdDir + "/main.go": src})

	got, err := commandStringHits(root)
	assertHits(t, got, err, nil)
}
