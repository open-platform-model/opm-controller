package apply

import (
	"context"
	"errors"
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
