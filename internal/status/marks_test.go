package status

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"
)

const allowedValues = `Allowed are "true" and "false".`

func TestInvalidMarkNote(t *testing.T) {
	// note returns the note and asserts what holds for every one.
	note := func(t *testing.T, marks []WrongMark) string {
		t.Helper()
		got := InvalidMarkNote(marks)
		if len(got) > eventNoteLimit {
			t.Errorf("note is %d bytes, over the event limit %d", len(got), eventNoteLimit)
		}
		if strings.ContainsAny(got, "\n\r") || !utf8.ValidString(got) {
			t.Errorf("note is not one line of text: %q", got)
		}
		if !strings.Contains(got, fmt.Sprintf("on %d object(s)", len(marks))) || !strings.Contains(got, allowedValues) {
			t.Fatalf("note = %q, want the count %d and %q", got, len(marks), allowedValues)
		}
		return got
	}
	// restOf returns the number of objects the note does not name.
	restOf := func(t *testing.T, note string) int {
		t.Helper()
		m := regexp.MustCompile(`(\d+) more`).FindStringSubmatch(note)
		if m == nil {
			t.Fatalf("note = %q, want the number of the rest", note)
		}
		n, _ := strconv.Atoi(m[1])
		return n
	}

	t.Run("one object", func(t *testing.T) {
		want := `The annotation opmodel.dev/keep has a value that is not allowed on 1 object(s): ` +
			`Cluster/shop/shop-db has "ture". Allowed are "true" and "false". Each object is kept until it is corrected.`
		if got := note(t, []WrongMark{{Object: "Cluster/shop/shop-db", Value: "ture"}}); got != want {
			t.Errorf("note =\n%s\nwant\n%s", got, want)
		}
	})

	t.Run("where the value stands decides what is said of the object", func(t *testing.T) {
		const head = `The annotation opmodel.dev/keep has a value that is not allowed on `
		module := WrongMark{Object: "Cluster/shop/shop-db", Value: "False", InModule: true}
		want := head + `1 object(s): Cluster/shop/shop-db has "False" in the module. Allowed are "true" and "false".`
		if got := note(t, []WrongMark{module}); got != want {
			t.Errorf("note =\n%s\nwant\n%s", got, want)
		}
		want = head + `2 object(s): Cluster/shop/shop-db has "False" in the module; ConfigMap/shop/a has "ture". ` +
			`Allowed are "true" and "false". Each object with such a value in the cluster is kept until it is corrected.`
		if got := note(t, []WrongMark{module, {Object: "ConfigMap/shop/a", Value: "ture"}}); got != want {
			t.Errorf("note =\n%s\nwant\n%s", got, want)
		}
	})

	t.Run("each object with its own value, also an empty one", func(t *testing.T) {
		got := note(t, []WrongMark{{Object: "ConfigMap/shop/a", Value: "True"}, {Object: "ClusterRole/b", Value: ""}})
		for _, want := range []string{`ConfigMap/shop/a has "True"`, `ClusterRole/b has ""`} {
			if !strings.Contains(got, want) {
				t.Errorf("note = %q, want %q", got, want)
			}
		}
	})

	t.Run("twelve objects", func(t *testing.T) {
		marks := make([]WrongMark, 0, 12)
		for i := range 12 {
			marks = append(marks, WrongMark{Object: fmt.Sprintf("ConfigMap/shop/object-%02d", i), Value: "ture"})
		}
		got := note(t, marks)
		if named := strings.Count(got, "ConfigMap/shop/object-"); named != 10 {
			t.Errorf("note names %d objects, want ten: %s", named, got)
		}
		if rest := restOf(t, got); rest != 2 {
			t.Errorf("note gives %d as the rest, want 2: %s", rest, got)
		}
	})

	t.Run("a very long value with line breaks", func(t *testing.T) {
		value := strings.Repeat("Z", 30) + "\n" + strings.Repeat("Q", 4969)
		got := note(t, []WrongMark{{Object: "Cluster/shop/shop-db", Value: value}})
		if z, q := strings.Count(got, "Z"), strings.Count(got, "Q"); z != 30 || q != 9 {
			t.Errorf("note shows %d and %d characters around the line break, want 30 and 9: %s", z, q, got)
		}
		if !strings.Contains(got, "...") {
			t.Errorf("note does not say that the value is cut: %s", got)
		}
	})

	t.Run("a value of exactly 40 characters is not cut", func(t *testing.T) {
		got := note(t, []WrongMark{{Object: "Cluster/shop/shop-db", Value: strings.Repeat("Z", 40)}})
		if !strings.Contains(got, `"`+strings.Repeat("Z", 40)+`"`) || strings.Contains(got, "...") {
			t.Errorf("note = %s, want the whole value", got)
		}
	})

	t.Run("characters are counted and not bytes", func(t *testing.T) {
		got := note(t, []WrongMark{{Object: "Cluster/shop/shop-db", Value: strings.Repeat("ü", 100)}})
		if n := strings.Count(got, "ü"); n != 40 {
			t.Errorf("note shows %d characters, want 40: %s", n, got)
		}
	})

	t.Run("long names and values stay inside the event note limit", func(t *testing.T) {
		marks := make([]WrongMark, 0, 12)
		for i := range 12 {
			marks = append(marks, WrongMark{
				Object: fmt.Sprintf("ConfigMap/shop/%02d-%s", i, strings.Repeat("n", 250)),
				Value:  strings.Repeat("\x01", 100),
			})
		}
		got := note(t, marks)
		named := strings.Count(got, "ConfigMap/shop/")
		if named == 0 || named+restOf(t, got) != 12 {
			t.Errorf("note names %d objects and does not account for the rest: %s", named, got)
		}
	})
}
