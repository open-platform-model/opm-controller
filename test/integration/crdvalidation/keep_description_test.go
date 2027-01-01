package crdvalidation_test

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	apiextensionsv1 "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	"sigs.k8s.io/yaml"
)

// sentenceNaming returns the sentence of a description that holds word, and
// "" when none does.
func sentenceNaming(description, word string) string {
	for sentence := range strings.SplitSeq(strings.Join(strings.Fields(description), " "), ". ") {
		if strings.Contains(sentence, word) {
			return sentence
		}
	}
	return ""
}

// kubectl explain and the resource reference say, where somebody turns the
// deletion on, that a marked object stays.
func TestDeletionFieldsNameTheKeepMark(t *testing.T) {
	stays := regexp.MustCompile(`(?i)in place|not deleted|never deleted|kept|keeps|stays?\b`)
	for _, plural := range []string{"moduleinstances", "modulepackages"} {
		files, err := filepath.Glob(filepath.Join("..", "..", "..", "config", "crd", "bases", "*_"+plural+".yaml"))
		require.NoError(t, err)
		require.Len(t, files, 1)
		raw, err := os.ReadFile(files[0])
		require.NoError(t, err)
		var crd apiextensionsv1.CustomResourceDefinition
		require.NoError(t, yaml.Unmarshal(raw, &crd))
		spec := crd.Spec.Versions[0].Schema.OpenAPIV3Schema.Properties["spec"]

		t.Run(plural+" spec.prune", func(t *testing.T) {
			require.Contains(t, spec.Properties, "prune")
			sentence := sentenceNaming(spec.Properties["prune"].Description, "opmodel.dev/keep")
			require.NotEmpty(t, sentence, "the description does not name the annotation")
			assert.Regexp(t, stays, sentence)
		})
		t.Run(plural+" spec.dataPolicy", func(t *testing.T) {
			require.Contains(t, spec.Properties, "dataPolicy")
			sentence := sentenceNaming(spec.Properties["dataPolicy"].Description, "opmodel.dev/keep")
			require.NotEmpty(t, sentence, "the description does not name the annotation")
			assert.Regexp(t, stays, sentence)
			assert.Contains(t, sentence, "Delete", "the mark counts more than the policy Delete")
		})
		t.Run(plural+" spec.rollout.forceConflicts", func(t *testing.T) {
			require.Contains(t, spec.Properties["rollout"].Properties, "forceConflicts")
			description := spec.Properties["rollout"].Properties["forceConflicts"].Description
			sentence := sentenceNaming(description, "opmodel.dev/keep")
			require.NotEmpty(t, sentence, "the description does not name the annotation")
			assert.Regexp(t, stays, sentence)
			assert.Regexp(t, regexp.MustCompile(`(?i)\bapply\b[^.]*\bfails\b[^.]*\bApplyFailed\b`),
				strings.Join(strings.Fields(description), " "),
				"the description says that the apply fails then")
		})
	}
}
