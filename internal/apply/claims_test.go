package apply

import (
	"context"
	"errors"
	"strings"
	"testing"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/apimachinery/pkg/util/validation/field"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	"github.com/open-platform-model/library/opm/k8s/labels"
)

func unstructuredOf(group, kind, name string) *unstructured.Unstructured {
	obj := &unstructured.Unstructured{}
	obj.SetGroupVersionKind(schema.GroupVersionKind{Group: group, Version: "v1", Kind: kind})
	obj.SetNamespace("default")
	obj.SetName(name)
	return obj
}

// ownedClaim is a claim that carries the instance's name label, as every claim
// of a module instance does: without it the claim is released and kept.
func ownedClaim(name string) *unstructured.Unstructured {
	obj := unstructuredOf("", "PersistentVolumeClaim", name)
	obj.SetLabels(map[string]string{labels.ModuleInstanceName: "owner"})
	return obj
}

// The resource manager's client deletes a PersistentVolumeClaim only under a
// context that Apply marked, and every other kind always.
func TestClaimGuardDelete(t *testing.T) {
	typedClaim := &corev1.PersistentVolumeClaim{ObjectMeta: metav1.ObjectMeta{Name: "typed", Namespace: "default"}}
	tests := []struct {
		name    string
		obj     client.Object
		allowed bool
		refused bool
	}{
		{"unstructured claim", unstructuredOf("", "PersistentVolumeClaim", "data"), false, true},
		{"typed claim", typedClaim, false, true},
		{"claim under a context that allows it", ownedClaim("data"), true, false},
		{"same kind in another group", unstructuredOf("example.com", "PersistentVolumeClaim", "data"), false, false},
		{"config map", unstructuredOf("", "ConfigMap", "settings"), false, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			deletes := 0
			inner := countingDeletes{Client: fake.NewClientBuilder().Build(), deletes: &deletes}
			ctx := context.Background()
			if tt.allowed {
				ctx = allowClaimDeletion(ctx)
			}

			err := deleteGuard{inner}.Delete(ctx, tt.obj)
			conflict, isConflict := errors.AsType[*ClaimConflictError](err)
			if isConflict != tt.refused {
				t.Fatalf("Delete error = %v, refused = %v, want refused = %v", err, isConflict, tt.refused)
			}
			if tt.refused {
				if deletes != 0 {
					t.Fatalf("a refused delete reached the API %d time(s)", deletes)
				}
				if conflict.Namespace != "default" || conflict.Name != tt.obj.GetName() {
					t.Fatalf("the error names %s/%s, want default/%s", conflict.Namespace, conflict.Name, tt.obj.GetName())
				}
				return
			}
			if deletes != 1 {
				t.Fatalf("the delete reached the API %d time(s), want 1", deletes)
			}
		})
	}
}

// The mark counts for every kind, for a claim also under a context that allows
// its deletion, and with every value but "false".
func TestDeleteGuardKeepsAMarkedObject(t *testing.T) {
	const mark = "opmodel.dev/keep"
	marked := func(obj *unstructured.Unstructured, value string) *unstructured.Unstructured {
		obj.SetAnnotations(map[string]string{mark: value})
		return obj
	}
	typed := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{
		Name: "data", Namespace: "default", Annotations: map[string]string{mark: "true"}}}
	tests := []struct {
		name string
		obj  client.Object
		ctx  context.Context
		kept bool
	}{
		{"config map", marked(unstructuredOf("", "ConfigMap", "data"), "true"), context.Background(), true},
		{"typed config map", typed, context.Background(), true},
		{"custom resource", marked(unstructuredOf("example.com", "Widget", "data"), "true"), context.Background(), true},
		{"claim", marked(ownedClaim("claim"), "true"), context.Background(), true},
		{"claim under a context that allows it", marked(ownedClaim("claim"), "true"),
			allowClaimDeletion(context.Background()), true},
		{"typing error", marked(unstructuredOf("", "ConfigMap", "data"), "ture"), context.Background(), true},
		{"empty value", marked(unstructuredOf("", "ConfigMap", "data"), ""), context.Background(), true},
		{"false", marked(unstructuredOf("", "ConfigMap", "data"), "false"), context.Background(), false},
		{"claim marked false under a context that allows it", marked(ownedClaim("claim"), "false"),
			allowClaimDeletion(context.Background()), false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			deletes := 0
			guard := deleteGuard{countingDeletes{Client: fake.NewClientBuilder().Build(), deletes: &deletes}}

			err := guard.Delete(tt.ctx, tt.obj)
			if !tt.kept {
				if err != nil || deletes != 1 {
					t.Fatalf("Delete = %v with %d delete(s) sent, want one delete", err, deletes)
				}
				return
			}
			if deletes != 0 {
				t.Fatalf("the delete of a marked object reached the API %d time(s)", deletes)
			}
			kept, ok := errors.AsType[*MarkedKeptError](err)
			if !ok {
				t.Fatalf("Delete = %v, want a *MarkedKeptError", err)
			}
			if kept.Object != objectOf(tt.obj) {
				t.Errorf("the error is about %s, want %s", kept.Object, objectOf(tt.obj))
			}
			for _, want := range []string{"default/" + tt.obj.GetName(), mark} {
				if !strings.Contains(kept.Error(), want) {
					t.Errorf("message %q does not contain %q", kept.Error(), want)
				}
			}
		})
	}
}

// A delete of a collection cannot name the objects that were read, so the
// resource manager's client refuses it for every kind, also under a context
// that allows the deletion of claims.
func TestDeleteGuardRefusesDeleteAllOf(t *testing.T) {
	deletes := 0
	guard := deleteGuard{countingDeletes{Client: fake.NewClientBuilder().Build(), deletes: &deletes}}

	for _, tt := range []struct {
		name string
		ctx  context.Context
		obj  client.Object
	}{
		{"claims", context.Background(), &corev1.PersistentVolumeClaim{}},
		{"claims under a context that allows their deletion", allowClaimDeletion(context.Background()), &corev1.PersistentVolumeClaim{}},
		{"config maps", context.Background(), &corev1.ConfigMap{}},
		{"an unstructured kind", context.Background(), unstructuredOf("example.com", "Widget", "")},
	} {
		t.Run(tt.name, func(t *testing.T) {
			err := guard.DeleteAllOf(tt.ctx, tt.obj, client.InNamespace("default"))
			if !errors.Is(err, ErrCollectionDelete) {
				t.Fatalf("DeleteAllOf = %v, want ErrCollectionDelete", err)
			}
		})
	}
	if deletes != 0 {
		t.Fatalf("a refused DeleteAllOf reached the API %d time(s)", deletes)
	}
}

// The guard sends a delete with a precondition on the UID of the object it
// is handed, after the claim rule, and without one for an object that has no
// UID. A Conflict answer is the refusal on that precondition.
func TestDeleteGuardUIDPrecondition(t *testing.T) {
	withUID := func(obj *unstructured.Unstructured, uid string) *unstructured.Unstructured {
		obj.SetUID(types.UID(uid))
		return obj
	}
	tests := []struct {
		name    string
		obj     client.Object
		ctx     context.Context
		wantUID string
	}{
		{"config map", withUID(unstructuredOf("", "ConfigMap", "settings"), "u-1"), context.Background(), "u-1"},
		{"claim under a context that allows it", withUID(ownedClaim("data"), "u-2"),
			allowClaimDeletion(context.Background()), "u-2"},
		{"object without a UID", unstructuredOf("", "ConfigMap", "settings"), context.Background(), ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got *client.DeleteOptions
			inner := interceptor.NewClient(fake.NewClientBuilder().Build(), interceptor.Funcs{
				Delete: func(_ context.Context, _ client.WithWatch, _ client.Object, opts ...client.DeleteOption) error {
					got = (&client.DeleteOptions{}).ApplyOptions(opts)
					return nil
				},
			})
			// A caller's own precondition never replaces the guard's.
			other := types.UID("someone-else")
			if err := (deleteGuard{inner}).Delete(tt.ctx, tt.obj, client.Preconditions{UID: &other},
				client.PropagationPolicy(metav1.DeletePropagationBackground)); err != nil {
				t.Fatalf("Delete: %v", err)
			}
			if got == nil {
				t.Fatal("the delete did not reach the API")
			}
			if got.PropagationPolicy == nil || *got.PropagationPolicy != metav1.DeletePropagationBackground {
				t.Fatalf("the caller's propagation policy was lost: %+v", got)
			}
			if tt.wantUID == "" {
				if got.Preconditions == nil || got.Preconditions.UID == nil || *got.Preconditions.UID != other {
					t.Fatalf("preconditions = %+v, want the caller's options unchanged", got.Preconditions)
				}
				return
			}
			if got.Preconditions == nil || got.Preconditions.UID == nil || string(*got.Preconditions.UID) != tt.wantUID {
				t.Fatalf("preconditions = %+v, want UID %s", got.Preconditions, tt.wantUID)
			}
		})
	}

	t.Run("a Conflict answer is ErrReplaced", func(t *testing.T) {
		inner := interceptor.NewClient(fake.NewClientBuilder().Build(), interceptor.Funcs{
			Delete: func(context.Context, client.WithWatch, client.Object, ...client.DeleteOption) error {
				return apierrors.NewConflict(schema.GroupResource{Resource: "configmaps"}, "settings", errors.New("precondition failed"))
			},
		})
		err := deleteGuard{inner}.Delete(context.Background(), withUID(unstructuredOf("", "ConfigMap", "settings"), "u-1"))
		if !errors.Is(err, ErrReplaced) || !apierrors.IsConflict(err) {
			t.Fatalf("Delete = %v, want ErrReplaced with the API status", err)
		}
	})
}

// countingDeletes counts the delete calls that reach it and deletes nothing.
type countingDeletes struct {
	client.Client
	deletes *int
}

func (c countingDeletes) Delete(context.Context, client.Object, ...client.DeleteOption) error {
	*c.deletes++
	return nil
}

func (c countingDeletes) DeleteAllOf(context.Context, client.Object, ...client.DeleteAllOfOption) error {
	*c.deletes++
	return nil
}

func TestRefusedFields(t *testing.T) {
	invalid := apierrors.NewInvalid(schema.GroupKind{Kind: "PersistentVolumeClaim"}, "data", field.ErrorList{
		field.Forbidden(field.NewPath("spec"), "spec is immutable after creation"),
		field.Forbidden(field.NewPath("spec"), "again"),
		field.Invalid(field.NewPath("metadata", "name"), "x", "bad"),
	})
	tests := []struct {
		name string
		err  error
		want []string
	}{
		{"an invalid error names its fields once, in order", invalid, []string{"spec", "metadata.name"}},
		{"a wrapped invalid error", errors.Join(errors.New("context"), invalid), []string{"spec", "metadata.name"}},
		{"a conflict names no field", apierrors.NewConflict(schema.GroupResource{Resource: "persistentvolumeclaims"}, "data", errors.New("changed")), nil},
		{"a plain error", errors.New("field is immutable"), nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := RefusedFields(tt.err)
			if len(got) != len(tt.want) {
				t.Fatalf("refusedFields = %v, want %v", got, tt.want)
			}
			for i := range got {
				if got[i] != tt.want[i] {
					t.Fatalf("refusedFields = %v, want %v", got, tt.want)
				}
			}
		})
	}
}

func TestClaimConflictErrorUnwrapsTheRefusal(t *testing.T) {
	cause := apierrors.NewInvalid(schema.GroupKind{Kind: "PersistentVolumeClaim"}, "data", nil)
	err := error(&ClaimConflictError{Namespace: "media", Name: "data", Cause: cause})
	if !apierrors.IsInvalid(err) {
		t.Fatalf("the conflict does not unwrap to the API server's refusal: %v", err)
	}
	if guard := (&ClaimConflictError{Namespace: "media", Name: "data"}); guard.Unwrap() != nil || guard.Error() == "" {
		t.Fatalf("a conflict without a cause must still describe itself: %q", guard.Error())
	}
}
