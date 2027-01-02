package apply

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	"github.com/open-platform-model/library/opm/k8s/fieldowner"
)

func TestFieldNameHidesTheValueOfAnEntry(t *testing.T) {
	for path, want := range map[string]string{
		`.spec.tokens[="s3cret"]`:             `.spec.tokens[an entry]`,
		`.spec.tokens[="s3\"]cret"]`:          `.spec.tokens[an entry]`,
		`.spec.numbers[=4711]`:                `.spec.numbers[an entry]`,
		`.spec.users[name="a"].keys[="s3[="]`: `.spec.users[name="a"].keys[an entry]`,
		`.spec.tokens[="s3cret`:               `.spec.tokens[an entry]`,
		`.spec.tokens[="s3cret" ]`:            `.spec.tokens[an entry]`,
		`.spec.ports[port=80,protocol="TCP"]`: `.spec.ports[port=80,protocol="TCP"]`,
		`.spec.replicas`:                      `.spec.replicas`,
	} {
		assert.Equal(t, want, fieldName(path))
	}
}

// What the library names reaches the messages through these.
func TestTextsOfTheLibraryHideTheValueOfAnEntry(t *testing.T) {
	const field, shown = `.spec.tokens[="s3cret"]`, `.spec.tokens[an entry]`
	taken := []fieldowner.TakenField{{Field: field, Manager: "kubectl-edit"}}
	note := Unmanaged{Object: &unstructured.Unstructured{}, Differs: []string{field}, NotFound: []string{field}}
	for _, text := range []string{
		TakenBack{Object: "Vault shop/a", Fields: taken}.String(), heldByNote(taken), changedOf(taken)[0].String(),
		note.Left(), note.Unknown(),
	} {
		assert.Contains(t, text, shown)
		assert.NotContains(t, text, "s3cret")
	}
}

// The undo counts its tries by what With adds behind the fields that were there.
func TestWithAddsOnlyWhatIsNotNamedYet(t *testing.T) {
	replicas := ChangedField{Field: ".spec.replicas", Manager: "kubectl"}
	mine := ChangedField{Field: ".metadata.labels.mine", Manager: "kubectl-label", Added: true}
	before := DriftedResource{Fields: []ChangedField{replicas}}

	after := before.With([]ChangedField{mine, {Field: ".spec.replicas", Manager: "kubectl-edit"}, mine})

	assert.Equal(t, []ChangedField{replicas, mine}, after.Fields)
	assert.Equal(t, []ChangedField{replicas}, before.Fields)
	assert.Equal(t, []ChangedField{mine}, DriftedResource{}.With([]ChangedField{mine}).Fields)
}
