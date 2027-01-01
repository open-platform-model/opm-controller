package apply

import (
	"fmt"
	"strings"
	"testing"

	"github.com/open-platform-model/library/opm/k8s/fieldowner"

	"github.com/open-platform-model/opm-controller/internal/status"
)

func TestFieldsTakenBackNoteOfOneObjectWithManyFields(t *testing.T) {
	many := TakenBack{Object: "Deployment shop/web"}
	for i := range 12 {
		many.Fields = append(many.Fields, fieldowner.TakenField{
			Field:   fmt.Sprintf(`.spec.template.spec.containers[name="web"].env[name="VARIABLE_%02d"].value`, i),
			Manager: "kubectl-set",
		})
	}
	service := TakenBack{Object: "Service shop/web", Fields: many.Fields[:1]}

	note := status.FieldsTakenBackNote([]TakenBack{many, service})

	if len(note) > status.EventNoteLimit {
		t.Fatalf("note is %d characters, limit %d", len(note), status.EventNoteLimit)
	}
	shown := strings.Count(note, " from kubectl-set")
	want := fmt.Sprintf(" from kubectl-set and %d more field(s); and 1 more object(s)", 12-shown)
	if shown == 0 || !strings.HasSuffix(note, want) {
		t.Errorf("note must end after a whole field with %q: %s", want, note)
	}
	if full := status.FieldsTakenBackNote([]TakenBack{service}); full != "Took back for the apply: "+service.String() {
		t.Errorf("a short one is not cut: %s", full)
	}
}
