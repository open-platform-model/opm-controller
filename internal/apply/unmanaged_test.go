package apply

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	"github.com/open-platform-model/library/opm/k8s/labels"
)

func TestWithoutComponentLines(t *testing.T) {
	const replicas, typo = ".spec.replicas", ".spec.replica"
	rendered := func(kind, component, lines string) *unstructured.Unstructured {
		obj := &unstructured.Unstructured{Object: map[string]any{"apiVersion": "v1", "kind": kind}}
		obj.SetName("shop")
		obj.SetLabels(map[string]string{labels.ComponentName: component})
		if lines != "" {
			obj.SetAnnotations(map[string]string{labels.AnnotationUnmanagedFields: lines})
		}
		return obj
	}
	notFound := func(notes []Unmanaged) map[string][]string {
		out := map[string][]string{}
		for _, n := range withoutComponentLines(notes) {
			out[n.Object.GetKind()] = n.NotFound
		}
		return out
	}

	both := replicas + "\n  " + typo + "\n"
	assert.Equal(t, map[string][]string{"Deployment": {typo}, "Service": {typo}}, notFound([]Unmanaged{
		{Object: rendered("Service", "web", both), NotFound: []string{replicas, typo}},
		{Object: rendered("Deployment", "web", both), NotFound: []string{typo}},
	}), "a line that no object has is a typing error")

	assert.Equal(t, map[string][]string{"Service": {replicas}}, notFound([]Unmanaged{
		{Object: rendered("Service", "db", replicas), NotFound: []string{replicas}},
		{Object: rendered("Deployment", "web", replicas)},
	}), "another component does not count")

	assert.Equal(t, map[string][]string{"Service": {replicas}}, notFound([]Unmanaged{
		{Object: rendered("Service", "web", ""), NotFound: []string{replicas}},
		{Object: rendered("Deployment", "web", replicas)},
	}), "a line that was set by hand does not count")
}
