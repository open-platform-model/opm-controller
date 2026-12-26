package apply

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	"github.com/open-platform-model/library/opm/k8s/disks"
)

// A render without a StatefulSet costs nothing: there is no reader to ask.
func TestCheckDisks_ReadsNothingWithoutAStatefulSet(t *testing.T) {
	deployment := &unstructured.Unstructured{Object: map[string]any{"apiVersion": "apps/v1", "kind": "Deployment"}}
	objs := []*unstructured.Unstructured{deployment}
	if err := CheckDisks(context.Background(), nil, objs, objs, false); err != nil {
		t.Fatal(err)
	}
}

// A refusal that does not fit keeps the docs page and whole claim names,
// counts what it leaves out, and cuts no delete command in half.
func TestDiskRefusalError_Within(t *testing.T) {
	refusal := &DiskRefusalError{}
	for i := range 60 {
		name := fmt.Sprintf("shop-db-volume%02d", i)
		refusal.Moves = append(refusal.Moves, disks.Move{
			Namespace: "shop", StatefulSet: "shop-db", Instance: "shop", Volume: fmt.Sprintf("volume%02d", i),
			Today: name, New: fmt.Sprintf("volume%02d-shop-db-0", i), Source: disks.FromStatefulSet,
		})
	}
	for _, limit := range []int{1024, 4000} {
		got := refusal.Within(limit)
		if len(got) > limit {
			t.Errorf("limit %d: %d bytes", limit, len(got))
		}
		for _, want := range []string{
			"Move to catalog 5", "shop-db-volume00", "volume00-shop-db-0", "more volume(s)",
		} {
			if !strings.Contains(got, want) {
				t.Errorf("limit %d: %q lacks %q", limit, got, want)
			}
		}
		if strings.Contains(got, "kubectl delete") {
			t.Errorf("limit %d: %q holds a delete command of a cut message", limit, got)
		}
	}
	one := &DiskRefusalError{Moves: refusal.Moves[:1]}
	if one.Within(16384) != disks.Message(one.Moves) {
		t.Error("a message that fits is the library's")
	}
}
