package apply

import (
	"context"

	"sigs.k8s.io/controller-runtime/pkg/client"
)

// DeleteOwnClaim deletes a claim of an instance whose namespace is being
// deleted, only if it is still the object that was read. The caller has read
// that the claim names that instance as its provider; the delete carries the
// UID of that read, so a claim created since under the name is left alone.
func DeleteOwnClaim(ctx context.Context, c client.Writer, claim client.Object) error {
	uid := claim.GetUID()
	return c.Delete(ctx, claim, client.Preconditions{UID: &uid})
}
