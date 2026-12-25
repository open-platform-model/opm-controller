package controller

import (
	"context"
	"fmt"
	"slices"

	"github.com/fluxcd/pkg/runtime/conditions"
	"github.com/fluxcd/pkg/runtime/patch"
	apimeta "k8s.io/apimachinery/pkg/api/meta"
	"k8s.io/apimachinery/pkg/types"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/handler"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	releasesv1alpha1 "github.com/open-platform-model/opm-controller/api/v1alpha1"
	"github.com/open-platform-model/opm-controller/internal/providerclaim"
	"github.com/open-platform-model/opm-controller/internal/status"
)

// ProviderClaimReportReconciler says on a ModuleInstance that the claim it
// renders is refused. The instance's own reconcile ends before the claim is
// judged, so its Ready condition says nothing about it, and Ready stays as it
// is: the objects of the instance are applied. The condition
// ProviderClaimAccepted exists only while a claim of the instance is refused.
type ProviderClaimReportReconciler struct {
	client.Client
}

// Reconcile sets or removes the ProviderClaimAccepted condition of one
// controller-owned ModuleInstance from the claims that name it.
func (r *ProviderClaimReportReconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	var mi releasesv1alpha1.ModuleInstance
	if err := r.Get(ctx, req.NamespacedName, &mi); err != nil {
		return ctrl.Result{}, client.IgnoreNotFound(err)
	}
	// An instance the controller keeps its hands off has no report: the
	// reconcile that says so removes it.
	ready := apimeta.FindStatusCondition(mi.Status.Conditions, status.ReadyCondition)
	if mi.Spec.Owner == releasesv1alpha1.OwnerCLI || !mi.DeletionTimestamp.IsZero() ||
		(ready != nil && ready.Reason == status.SelfManagementRefusedReason) {
		return ctrl.Result{}, nil
	}
	refused, err := r.refusedClaims(ctx, &mi)
	if err != nil {
		return ctrl.Result{}, err
	}
	if len(refused) == 0 && apimeta.FindStatusCondition(mi.Status.Conditions, status.ProviderClaimAcceptedCondition) == nil {
		return ctrl.Result{}, nil
	}
	patcher := patch.NewSerialPatcher(&mi, r.Client)
	if len(refused) == 0 {
		conditions.Delete(&mi, status.ProviderClaimAcceptedCondition)
	} else {
		claim := refused[0]
		ready = apimeta.FindStatusCondition(claim.Status.Conditions, status.ReadyCondition)
		conditions.MarkFalse(&mi, status.ProviderClaimAcceptedCondition, ready.Reason,
			"The provider claim %s is refused, see: kubectl get transformerregistration %s -o wide", claim.Name, claim.Name)
	}
	return ctrl.Result{}, patcher.Patch(ctx, &mi, patch.WithOwnedConditions{
		Conditions: []string{status.ProviderClaimAcceptedCondition},
	})
}

// refusedClaims returns the refused claims that mi holds in its inventory and
// that name it as their provider, in name order.
func (r *ProviderClaimReportReconciler) refusedClaims(
	ctx context.Context, mi *releasesv1alpha1.ModuleInstance,
) ([]releasesv1alpha1.TransformerRegistration, error) {
	if mi.Status.Inventory == nil {
		return nil, nil
	}
	var names []string
	for _, entry := range mi.Status.Inventory.Entries {
		if entry.Group == releasesv1alpha1.GroupVersion.Group && entry.Kind == providerclaim.Kind {
			names = append(names, entry.Name)
		}
	}
	slices.Sort(names)
	var refused []releasesv1alpha1.TransformerRegistration
	for _, name := range names {
		var claim releasesv1alpha1.TransformerRegistration
		if err := r.Get(ctx, types.NamespacedName{Name: name}, &claim); err != nil {
			if client.IgnoreNotFound(err) == nil {
				continue
			}
			return nil, fmt.Errorf("reading claim %s: %w", name, err)
		}
		ref := claim.Spec.ProviderRef
		ready := apimeta.FindStatusCondition(claim.Status.Conditions, status.ReadyCondition)
		if ref.Namespace == mi.Namespace && ref.Name == mi.Name && !claim.Status.Accepted &&
			ready != nil && ready.Status == "False" {
			refused = append(refused, claim)
		}
	}
	return refused, nil
}

// SetupWithManager watches the instances and the claims that name them.
func (r *ProviderClaimReportReconciler) SetupWithManager(mgr ctrl.Manager) error {
	// No For: the ModuleInstance controller is the one that reconciles the
	// kind, and this one only reports beside it.
	return ctrl.NewControllerManagedBy(mgr).
		Watches(&releasesv1alpha1.ModuleInstance{}, &handler.EnqueueRequestForObject{}).
		Watches(&releasesv1alpha1.TransformerRegistration{}, handler.EnqueueRequestsFromMapFunc(mapClaimToProvider)).
		Named("providerclaim-report").
		Complete(r)
}

// mapClaimToProvider enqueues the instance a claim names as its provider.
func mapClaimToProvider(_ context.Context, obj client.Object) []reconcile.Request {
	claim, ok := obj.(*releasesv1alpha1.TransformerRegistration)
	if !ok {
		return nil
	}
	ref := claim.Spec.ProviderRef
	return []reconcile.Request{{NamespacedName: types.NamespacedName{Namespace: ref.Namespace, Name: ref.Name}}}
}
