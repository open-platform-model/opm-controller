package reconcile

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/open-platform-model/library/opm/registration"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	apimeta "k8s.io/apimachinery/pkg/api/meta"
	"k8s.io/apimachinery/pkg/types"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
	logf "sigs.k8s.io/controller-runtime/pkg/log"

	releasesv1alpha1 "github.com/open-platform-model/opm-controller/api/v1alpha1"
	"github.com/open-platform-model/opm-controller/internal/providerclaim"
	"github.com/open-platform-model/opm-controller/internal/status"
)

// Deleting the ModuleInstance of a provider takes the provider's software and
// its TransformerRegistration away together, so it is held as a whole: while
// other instances use the provider, nothing is deleted.

// annotationOn reports whether an override annotation is set: only the literal
// value "true" counts.
func annotationOn(obj client.Object, key string) bool {
	return obj.GetAnnotations()[key] == "true"
}

// heldClaim is a claim of a deleting instance that the claim's own guard holds.
type heldClaim struct {
	claim *releasesv1alpha1.TransformerRegistration
	name  string
	// users are the other instances that demand a contract the claim
	// provides, as <namespace>/<name> in name order.
	users []string
}

// heldClaims returns the claims of the deleting instance that carry the guard
// finalizer: those of its inventory that name it as their provider.
func heldClaims(ctx context.Context, env deletionEnv, t deletionTarget) ([]heldClaim, error) {
	var claims []heldClaim
	var instances []registration.Instance
	self := client.ObjectKeyFromObject(t.obj)
	for _, entry := range t.entries {
		if entry.Group != releasesv1alpha1.GroupVersion.Group || entry.Kind != providerclaim.Kind {
			continue
		}
		claim, err := readClaim(ctx, env, entry.Name)
		if err != nil {
			return nil, err
		}
		if claim == nil || !controllerutil.ContainsFinalizer(claim, providerclaim.FinalizerName) {
			continue
		}
		if ref := claim.Spec.ProviderRef; ref.Namespace != self.Namespace || ref.Name != self.Name {
			continue
		}
		if instances == nil {
			if instances, err = otherInstances(ctx, env.client, self); err != nil {
				return nil, err
			}
		}
		claims = append(claims, heldClaim{claim: claim, name: claim.Name, users: registrationUsers(claim, instances)})
	}
	return claims, nil
}

// providerUsers returns the guarded claims of a deleting instance and the
// instances that use them. Neither for a kind that cannot be a provider.
func providerUsers(ctx context.Context, env deletionEnv, t deletionTarget) ([]heldClaim, []string, error) {
	if !t.provides {
		return nil, nil, nil
	}
	claims, err := heldClaims(ctx, env, t)
	if err != nil {
		return nil, nil, err
	}
	return claims, usersOf(claims), nil
}

// orphanOverrides reports whether the force-delete-orphan annotation releases
// this provider as it does without users: with prune off nothing is deleted
// anyway, and otherwise the annotation counts only when the ServiceAccount is
// gone. A ServiceAccount that only could not be read holds the deletion.
func orphanOverrides(t deletionTarget, deleting func() identityState) bool {
	if !annotationOn(t.obj, releasesv1alpha1.AnnotationForceDeleteOrphan) {
		return false
	}
	return !t.prune || deleting().gone
}

// reportProviderLost names, in a warning event, the instances that lose their
// provider with a release the operator asked for.
func reportProviderLost(env deletionEnv, t deletionTarget, users []string) {
	env.recorder.Eventf(t.obj, nil, corev1.EventTypeWarning, status.ProviderForceDeletedReason, "Delete",
		"%s", status.EventNote(status.ProviderLostNote(users)))
}

// judgeProviderDelete decides about the deletion of a provider that has users:
// it reports true when the deletion is held. It reports the users of a
// deletion that goes on although nothing else would name them.
func judgeProviderDelete(
	ctx context.Context, env deletionEnv, t deletionTarget, claims []heldClaim, users []string,
	deleting func() identityState,
) (bool, error) {
	forced := forcesProviderDelete(t.obj)
	switch {
	case orphanOverrides(t, deleting):
		reportProviderLost(env, t, users)
		return false, nil
	case forced && t.prune:
		// Reported when the claim is released.
		return false, nil
	case forced:
		reportProviderLost(env, t, users)
		return false, nil
	}
	terminating, err := namespaceTerminating(ctx, env, t.obj.GetNamespace(), "")
	if err != nil || !terminating {
		return true, err
	}
	// The software goes with the namespace. With prune on, the claim is
	// removed with it; with prune off it stays, and the users are named on
	// it, because this namespace takes no event.
	if !t.prune {
		reportOnClaims(env, claims)
	}
	return false, nil
}

// reportOnClaims names, in a warning event on each claim, the instances that
// lose their provider because its namespace is deleted with prune off.
func reportOnClaims(env deletionEnv, claims []heldClaim) {
	for _, held := range claims {
		if len(held.users) > 0 {
			env.recorder.Eventf(held.claim, nil, corev1.EventTypeWarning, status.ProviderForceDeletedReason, "Delete",
				"%s", status.EventNote(status.ProviderLostNote(held.users)))
		}
	}
}

// readClaim reads a claim uncached; nil when the cluster does not hold it.
func readClaim(ctx context.Context, env deletionEnv, name string) (*releasesv1alpha1.TransformerRegistration, error) {
	reader := env.apiReader
	if reader == nil {
		reader = env.client
	}
	var claim releasesv1alpha1.TransformerRegistration
	if err := reader.Get(ctx, types.NamespacedName{Name: name}, &claim); err != nil {
		if apierrors.IsNotFound(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("reading claim %s: %w", name, err)
	}
	return &claim, nil
}

// otherInstances reads the demand of every ModuleInstance but self and those
// whose deletion is under way: an instance on its way out holds no provider,
// so that a provider, its users and their ServiceAccount can be deleted
// together. One whose own deletion is held for its users still runs and
// counts. The claim's own guard counts every instance until it is gone.
func otherInstances(ctx context.Context, reader client.Reader, self client.ObjectKey) ([]registration.Instance, error) {
	var list releasesv1alpha1.ModuleInstanceList
	if err := reader.List(ctx, &list); err != nil {
		return nil, fmt.Errorf("listing module instances: %w", err)
	}
	instances := make([]registration.Instance, 0, len(list.Items))
	for i := range list.Items {
		mi := &list.Items[i]
		if client.ObjectKeyFromObject(mi) == self || onItsWayOut(mi) {
			continue
		}
		instances = append(instances, registration.Instance{
			Name:     mi.Namespace + "/" + mi.Name,
			Requires: mi.Status.RequiredContracts,
		})
	}
	return instances, nil
}

// onItsWayOut reports whether mi is being deleted and that deletion is not
// held because instances use mi as their provider.
func onItsWayOut(mi *releasesv1alpha1.ModuleInstance) bool {
	if mi.DeletionTimestamp.IsZero() {
		return false
	}
	ready := apimeta.FindStatusCondition(mi.Status.Conditions, status.ReadyCondition)
	return ready == nil || ready.Reason != status.DependentsRemainReason
}

// usersOf joins the users of every claim, each once, in name order.
func usersOf(claims []heldClaim) []string {
	var users []string
	for _, claim := range claims {
		users = append(users, claim.users...)
	}
	slices.Sort(users)
	return slices.Compact(users)
}

// forcesProviderDelete reports whether the operator asked to delete the
// provider although other instances use it.
func forcesProviderDelete(obj client.Object) bool {
	return annotationOn(obj, releasesv1alpha1.AnnotationForceProviderDelete)
}

// holdProviderDeletion marks the deleting instance as held because other
// instances use its provider. Nothing has been deleted. The controller watches
// those instances, so the requeue is only the backstop.
func holdProviderDeletion(ctx context.Context, env deletionEnv, t deletionTarget, users []string) (ctrl.Result, error) {
	msg := status.ProviderDeleteHeldNote(users)
	logf.FromContext(ctx).Info("Held back the deletion of a provider that is in use", "users", strings.Join(users, ", "))
	if !readyAlreadyStalledWith(t.obj.GetConditions(), status.DependentsRemainReason) {
		env.recorder.Eventf(t.obj, nil, corev1.EventTypeWarning, status.DependentsRemainReason, "Delete",
			"%s", status.EventNote(msg))
	}
	status.MarkStalled(t.obj, status.DependentsRemainReason, "%s", msg)
	if err := t.patchStatus(ctx); err != nil {
		return ctrl.Result{}, fmt.Errorf("recording the held provider deletion: %w", err)
	}
	return ctrl.Result{RequeueAfter: env.wait.MaxRecheck}, nil
}

// registrationUsers names the instances that use the claim. Only a claim that
// gives the platform a catalog has users: a refused one, such as a claim
// another provider replaced, gives nothing they could lose.
func registrationUsers(claim *releasesv1alpha1.TransformerRegistration, instances []registration.Instance) []string {
	if _, contributes := providerclaim.Contribution(claim); !contributes {
		return nil
	}
	return registration.Stranded(claim.Spec.Provides, instances).Instances
}

// releaseClaim removes the guard finalizer from a claim that is being deleted
// and returns the claim it released; nil when there was nothing to release. A
// claim that is not being deleted keeps its finalizer: the API server refuses
// a new finalizer on an object that is being deleted, so none returns.
func releaseClaim(ctx context.Context, env deletionEnv, name string) (*releasesv1alpha1.TransformerRegistration, error) {
	claim, err := readClaim(ctx, env, name)
	if err != nil || claim == nil || claim.DeletionTimestamp.IsZero() {
		return nil, err
	}
	released := claim.DeepCopy()
	if !controllerutil.RemoveFinalizer(released, providerclaim.FinalizerName) {
		return nil, nil
	}
	patch := client.MergeFromWithOptions(claim, client.MergeFromWithOptimisticLock{})
	if err := env.client.Patch(ctx, released, patch); client.IgnoreNotFound(err) != nil {
		return nil, fmt.Errorf("releasing claim %s: %w", name, err)
	}
	return released, nil
}

// releaseForcedClaims releases the claims whose delete was sent, on a forced
// provider deletion, and reports who loses the provider.
func releaseForcedClaims(ctx context.Context, env deletionEnv, t deletionTarget, claims []heldClaim) error {
	for _, held := range claims {
		released, err := releaseClaim(ctx, env, held.name)
		if err != nil {
			return err
		}
		if released != nil && len(held.users) > 0 {
			env.recorder.Eventf(t.obj, nil, corev1.EventTypeWarning, status.ProviderForceDeletedReason, "Delete",
				"%s", status.EventNote(status.ProviderForceDeletedNote(held.name, held.users)))
		}
	}
	return nil
}
