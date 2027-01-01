package apply

import (
	"context"
	"errors"
	"strings"
	"testing"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/util/validation/field"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	"github.com/open-platform-model/library/opm/k8s/labels"
	"github.com/open-platform-model/library/opm/k8s/ownership"

	releasesv1alpha1 "github.com/open-platform-model/opm-controller/api/v1alpha1"
)

// The resource manager's delete guard keeps a claim whose instance name label
// was taken, also where claims may be deleted.
func TestDisownedClaimIsNotDeletedByTheGuard(t *testing.T) {
	claim := &unstructured.Unstructured{}
	claim.SetAPIVersion("v1")
	claim.SetKind("PersistentVolumeClaim")
	claim.SetName("data")
	for _, l := range []map[string]string{{labels.ModuleInstanceUUID: "u"}, nil} {
		claim.SetLabels(l)

		err := deleteGuard{}.Delete(allowClaimDeletion(context.Background()), claim)

		conflict, ok := errors.AsType[*ClaimConflictError](err)
		if !ok || !conflict.Disowned {
			t.Fatalf("Delete with labels %v = %v, want a released claim refused", l, err)
		}
	}
}

// Where claims may be deleted, the check before a forced apply still refuses
// a released one, before anything of the apply is deleted.
func TestCheckClaims_ReleasedClaim(t *testing.T) {
	claim := func(l map[string]string) *unstructured.Unstructured {
		obj := &unstructured.Unstructured{}
		obj.SetAPIVersion("v1")
		obj.SetKind("PersistentVolumeClaim")
		obj.SetNamespace("default")
		obj.SetName("data")
		obj.SetLabels(l)
		return obj
	}
	released := map[string]string{labels.ModuleInstanceUUID: "u"}
	owned := map[string]string{labels.ModuleInstanceUUID: "u", labels.ModuleInstanceName: "shop"}
	for name, tc := range map[string]struct {
		live    map[string]string
		refused bool
	}{"released": {released, true}, "without any label": {nil, true}, "owned": {owned, false}} {
		c := interceptor.NewClient(fake.NewClientBuilder().WithObjects(claim(tc.live)).Build(), interceptor.Funcs{
			Apply: func(context.Context, client.WithWatch, runtime.ApplyConfiguration, ...client.ApplyOption) error {
				return apierrors.NewInvalid(schema.GroupKind{Kind: "PersistentVolumeClaim"}, "data", field.ErrorList{
					field.Forbidden(field.NewPath("spec"), "field is immutable"),
				})
			},
		})
		err := checkClaims(context.Background(), c, []*unstructured.Unstructured{claim(owned)}, true)
		conflict, ok := errors.AsType[*ClaimConflictError](err)
		if ok != tc.refused || (ok && !conflict.Disowned) {
			t.Errorf("%s: checkClaims = %v, want refused = %t", name, err, tc.refused)
		}
	}
}

// The check before a forced apply refuses a marked claim as marked, whichever
// version of it brings the mark.
func TestCheckClaims_MarkedClaim(t *testing.T) {
	claim := func(mark string) *unstructured.Unstructured {
		obj := liveSpec{kind: claimKind, name: "data", managedBy: labels.ManagedByController, uuid: idA}.object()
		if mark != "" {
			obj.SetAnnotations(map[string]string{labels.AnnotationKeep: mark})
		}
		return obj
	}
	for name, tc := range map[string]struct{ live, rendered, wrong string }{
		"in the cluster":            {live: "true"},
		"only in the render":        {rendered: "true"},
		"wrong value in the render": {rendered: "ture", wrong: `"ture"`},
	} {
		c := interceptor.NewClient(fake.NewClientBuilder().WithObjects(claim(tc.live)).Build(), interceptor.Funcs{
			Apply: func(context.Context, client.WithWatch, runtime.ApplyConfiguration, ...client.ApplyOption) error {
				return apierrors.NewInvalid(schema.GroupKind{Kind: claimKind}, "data", field.ErrorList{
					field.Forbidden(field.NewPath("spec"), "field is immutable"),
				})
			},
		})
		err := checkClaims(context.Background(), c, []*unstructured.Unstructured{claim(tc.rendered)}, false)
		kept, ok := errors.AsType[*MarkedKeptError](err)
		if !ok {
			t.Errorf("%s: checkClaims = %v, want a *MarkedKeptError", name, err)
			continue
		}
		if kept.Object.Name != "data" || kept.WrongValue != tc.wrong || kept.Cause == nil {
			t.Errorf("%s: error = %+v, want data, the wrong value %q and the refusal", name, kept, tc.wrong)
		}
	}
}

// A claim that is marked to stay and lost its instance name label is reported
// as marked, whether claims may be deleted or not.
func TestPruneReportsAReleasedMarkedClaimAsMarked(t *testing.T) {
	spec := liveSpec{kind: claimKind, name: "data", managedBy: labels.ManagedByController, uuid: idA}
	for _, deleteData := range []bool{true, false} {
		claim := spec.object()
		claim.SetAnnotations(map[string]string{labels.AnnotationKeep: "ture"})
		if !disowned("", claimKind, claim) {
			t.Fatal("the claim of the test is not a released one")
		}
		c := newRecorder(claim)

		result, err := Prune(context.Background(), c, []string{idA},
			[]releasesv1alpha1.InventoryEntry{spec.entry()}, PruneOptions{DeleteData: deleteData})

		if err != nil || c.deleted("data") {
			t.Fatalf("DeleteData %v: err = %v, deleted = %v", deleteData, err, c.deleted("data"))
		}
		if len(result.Left) != 1 || result.Left[0].Reason != ownership.SkipMarkedKeep ||
			!strings.Contains(result.Left[0].Message, labels.AnnotationKeep) {
			t.Errorf("DeleteData %v: left = %+v, want the claim as marked", deleteData, result.Left)
		}
		if len(result.InvalidMarks) != 1 || result.InvalidMarks[0].Value != "ture" {
			t.Errorf("DeleteData %v: invalid marks = %+v, want ture", deleteData, result.InvalidMarks)
		}
	}
}
