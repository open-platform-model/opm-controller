package reconcile

import (
	"context"
	"fmt"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/meta"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
	logf "sigs.k8s.io/controller-runtime/pkg/log"

	releasesv1alpha1 "github.com/open-platform-model/opm-controller/api/v1alpha1"
	"github.com/open-platform-model/opm-controller/internal/apply"
	"github.com/open-platform-model/opm-controller/internal/providerclaim"
	"github.com/open-platform-model/opm-controller/internal/status"
)

// A namespace that is being deleted takes everything in it along, and the
// ServiceAccount and RoleBinding an instance is pruned with often go first.
// Holding the finalizer for those objects would keep the namespace
// Terminating for ever, so the cleanup leaves them to Kubernetes and prunes
// only what lies outside the namespace.

// +kubebuilder:rbac:groups="",resources=namespaces,verbs=get
// +kubebuilder:rbac:groups=opmodel.dev,resources=transformerregistrations,verbs=delete

// namespaceTerminating reports whether the namespace is being deleted. The
// read is uncached, so it needs the get right and no watch. A controller
// installed without that right is told Forbidden, and the namespace counts as
// live. Any other failed read is returned, so that nothing is judged without
// the answer: the namespace of an instance that could not be read may be on
// its way out. With the record of a wait the namespace counts as live instead,
// so that the recheck reports what it cannot do.
func namespaceTerminating(ctx context.Context, env deletionEnv, name, recorded string) (bool, error) {
	reader := env.apiReader
	if reader == nil {
		reader = env.client
	}
	var namespace corev1.Namespace
	if err := reader.Get(ctx, types.NamespacedName{Name: name}, &namespace); err != nil {
		if apierrors.IsNotFound(err) || apierrors.IsForbidden(err) || recorded != "" {
			logf.FromContext(ctx).V(1).Info("Could not read the namespace; deleting as in a live one",
				"namespace", name, "error", err.Error())
			return false, nil
		}
		return false, fmt.Errorf("reading namespace %s: %w", name, err)
	}
	return !namespace.DeletionTimestamp.IsZero(), nil
}

// outsideNamespace returns the entries that do not go with the namespace:
// those of another namespace and the cluster-scoped ones. The scope is the API
// server's, not the inventory's: a namespace written on a cluster-scoped
// object is ignored by Kubernetes. A kind the API server does not serve has no
// objects, so its entry is dropped. A scope that cannot be looked up for
// another cause is returned as an error.
func outsideNamespace(
	c client.Client, entries []releasesv1alpha1.InventoryEntry, namespace string,
) ([]releasesv1alpha1.InventoryEntry, error) {
	var outside []releasesv1alpha1.InventoryEntry
	for _, entry := range entries {
		mapping, err := c.RESTMapper().RESTMapping(schema.GroupKind{Group: entry.Group, Kind: entry.Kind})
		if meta.IsNoMatchError(err) {
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("looking up the scope of %s %s: %w", entry.Kind, entry.Name, err)
		}
		if entry.Namespace == namespace && mapping.Scope.Name() == meta.RESTScopeNameNamespace {
			continue
		}
		outside = append(outside, entry)
	}
	return outside, nil
}

// removeClaimsAsSelf deletes the claims that name the deleting instance as
// their provider with the controller's own client, releases their guard
// finalizer, and returns the entries that are left. The provider's software
// goes with the namespace whatever the claim says, so holding it would help
// nobody; instances that used it are named in a warning event on the claim,
// because a terminating namespace takes no new events. A claim the controller
// may not delete stays in the list, for the cleanup to judge.
func removeClaimsAsSelf(
	ctx context.Context, env deletionEnv, t deletionTarget, entries []releasesv1alpha1.InventoryEntry,
) ([]releasesv1alpha1.InventoryEntry, error) {
	self := client.ObjectKeyFromObject(t.obj)
	var left []releasesv1alpha1.InventoryEntry
	for _, entry := range entries {
		if entry.Group != releasesv1alpha1.GroupVersion.Group || entry.Kind != providerclaim.Kind {
			left = append(left, entry)
			continue
		}
		claim, err := readClaim(ctx, env, entry.Name)
		if err != nil {
			return nil, err
		}
		if claim == nil {
			continue
		}
		if ref := claim.Spec.ProviderRef; ref.Namespace != self.Namespace || ref.Name != self.Name {
			left = append(left, entry)
			continue
		}
		var users []string
		if controllerutil.ContainsFinalizer(claim, providerclaim.FinalizerName) {
			instances, err := otherInstances(ctx, env.client, self)
			if err != nil {
				return nil, err
			}
			users = registrationUsers(claim, instances)
		}
		if claim.DeletionTimestamp.IsZero() {
			err := apply.DeleteOwnClaim(ctx, env.client, claim)
			if apierrors.IsForbidden(err) {
				left = append(left, entry)
				continue
			}
			if client.IgnoreNotFound(err) != nil {
				return nil, fmt.Errorf("deleting claim %s: %w", claim.Name, err)
			}
		}
		released, err := releaseClaim(ctx, env, claim.Name)
		if err != nil {
			return nil, err
		}
		if released != nil && len(users) > 0 {
			env.recorder.Eventf(released, nil, corev1.EventTypeWarning, status.ProviderForceDeletedReason, "Delete",
				"%s", status.EventNote(status.ProviderNamespaceDeletedNote(claim.Name, self.Namespace, users)))
		}
	}
	return left, nil
}
