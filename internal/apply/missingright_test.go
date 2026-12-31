package apply

import (
	"errors"
	"testing"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/runtime/schema"
)

func TestMissingRight(t *testing.T) {
	for text, want := range map[string]bool{
		`User "system:serviceaccount:shop:app" cannot patch resource "services" in API group "" in the namespace "shop"`: true,
		`user "system:serviceaccount:shop:app" (groups=["system:serviceaccounts" "system:authenticated"]) is attempting to grant RBAC permissions not currently held:
{APIGroups:[""], Resources:["services"], Verbs:["*"]}`: true,
		"ValidatingAdmissionPolicy 'no-services' with binding 'all' denied request: not here":               false,
		"exceeded quota: small, requested: services=1, used: services=1, limited: services=1":               false,
		"unable to create new content in namespace shop because it is being terminated":                     false,
		`admission webhook "guard.example.com" denied the request: the team cannot use resource "services"`: false,
	} {
		err := apierrors.NewForbidden(schema.GroupResource{Resource: "services"}, "web", errors.New(text))
		if got := missingRight(err); got != want {
			t.Errorf("missingRight(%q) = %t, want %t", text, got, want)
		}
	}
}
