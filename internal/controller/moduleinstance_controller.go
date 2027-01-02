/*
Copyright 2026.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package controller

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	fluxssa "github.com/fluxcd/pkg/ssa"
	"github.com/open-platform-model/library/opm/kernel"
	"golang.org/x/time/rate"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/equality"
	apimeta "k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/tools/events"
	"k8s.io/client-go/util/workqueue"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/builder"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller"
	"sigs.k8s.io/controller-runtime/pkg/event"
	"sigs.k8s.io/controller-runtime/pkg/handler"
	logf "sigs.k8s.io/controller-runtime/pkg/log"
	"sigs.k8s.io/controller-runtime/pkg/predicate"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	releasesv1alpha1 "github.com/open-platform-model/opm-controller/api/v1alpha1"
	"github.com/open-platform-model/opm-controller/internal/livewatch"
	platformstore "github.com/open-platform-model/opm-controller/internal/platform"
	"github.com/open-platform-model/opm-controller/internal/providerclaim"
	opmreconcile "github.com/open-platform-model/opm-controller/internal/reconcile"
	"github.com/open-platform-model/opm-controller/internal/render"
	"github.com/open-platform-model/opm-controller/internal/status"
)

// ModuleInstanceReconciler reconciles a ModuleInstance object.
// Dependencies are injected via struct fields at manager setup time.
type ModuleInstanceReconciler struct {
	client.Client
	// APIReader is an uncached reader (manager.GetAPIReader()) used for one-off
	// reads that must not provision a cache informer.
	APIReader       client.Reader
	Scheme          *runtime.Scheme
	RestConfig      *rest.Config
	ResourceManager *fluxssa.ResourceManager
	EventRecorder   events.EventRecorder
	Renderer        render.ModuleRenderer
	// ClaimSources is what the check of a provider upgrade reads beside the
	// cluster. SetupWithManager refuses a reconciler without it.
	ClaimSources providerclaim.Sources
	// DefaultServiceAccount is the fallback SA name used when a
	// ModuleInstance has an empty spec.serviceAccountName. Resolved in the
	// instance's own namespace. Empty disables the default.
	DefaultServiceAccount string
	// DefaultPrune is the manager's --default-prune: whether the objects of a
	// ModuleInstance are deleted when neither its spec.prune nor its namespace
	// says something.
	DefaultPrune bool

	// Kernel is the shared, long-lived library Kernel constructed once at
	// manager startup. It is the injection seam later enhancement-0001 slices
	// consume to drive the render path; this slice wires it but does not read
	// it on any reconcile path.
	Kernel *kernel.Kernel

	// Workers is this controller's MaxConcurrentReconciles: how many
	// ModuleInstances reconcile at once. It is larger than the number of renders in
	// flight, which RenderSlots bounds, so that a slow render does not hold
	// apply, prune, deletion and suspend of other objects. Zero or negative
	// keeps controller-runtime's default of one.
	Workers int

	// RenderSlots is the process-wide render pool built from
	// --max-concurrent-renders and shared with the ModulePackage reconciler,
	// so the flag bounds renders of both kinds together. Nil leaves renders
	// unbounded (tests that need no bound).
	RenderSlots *render.Slots

	// RenderTimeout is the manager's --render-timeout: the longest one render
	// may run once it holds a slot of RenderSlots. A render past it reports
	// RenderTimedOut and keeps its slot until it returns. Zero disables the
	// deadline.
	RenderTimeout time.Duration

	// ControllerVersion and LibraryVersion are the running controller's
	// version.Full() and version.Library(), parts of the render input key.
	// Empty makes every key incomplete: nothing is recorded or skipped.
	ControllerVersion string
	LibraryVersion    string

	// DriftRenderInterval is the manager's --drift-render-interval. Zero
	// disables the render skip and the record of the key on a NoOp.
	DriftRenderInterval time.Duration

	// ReconcileInterval is the manager's --instance-reconcile-interval: a
	// healthy instance is reconciled again after it. Zero disables the
	// periodic requeue.
	ReconcileInterval time.Duration

	// DriftLimits are the manager's --drift-max-tries and --drift-max-pause:
	// when putting the same edit back again ends. Zero values mean the defaults.
	DriftLimits opmreconcile.UndoLimits

	// warnings remembers each instance's last render warnings so RenderWarning
	// events are emitted on transition only (enhancement 0019).
	warnings opmreconcile.WarningTracker

	// undo puts edited objects back. SetupWithManager builds it.
	undo *opmreconcile.Undo

	// waiters are the objects that wait for the platform to be built.
	waiters platformWaiters
}

// +kubebuilder:rbac:groups=opmodel.dev,resources=moduleinstances,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=opmodel.dev,resources=moduleinstances/status,verbs=get;update;patch
// +kubebuilder:rbac:groups=opmodel.dev,resources=moduleinstances/finalizers,verbs=update
// +kubebuilder:rbac:groups=opmodel.dev,resources=platforms,verbs=get;list;watch
// +kubebuilder:rbac:groups="",resources=serviceaccounts,verbs=get;impersonate;list;watch
// +kubebuilder:rbac:groups="",resources=events,verbs=create;patch
// +kubebuilder:rbac:groups=events.k8s.io,resources=events,verbs=create;patch;update

// Reconcile runs the full ModuleInstance reconcile loop: CUE module synthesis
// and resolution from OCI registry, rendering, SSA apply, optional prune,
// and status commit.
func (r *ModuleInstanceReconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	log := logf.FromContext(ctx)
	log.Info("Reconciling ModuleInstance", "name", req.Name, "namespace", req.Namespace)

	return opmreconcile.ReconcileModuleInstance(ctx, &opmreconcile.ModuleInstanceParams{
		Client:                r.Client,
		APIReader:             r.APIReader,
		RestConfig:            r.RestConfig,
		ResourceManager:       r.ResourceManager,
		EventRecorder:         r.EventRecorder,
		Renderer:              r.Renderer,
		ClaimSources:          r.ClaimSources,
		RenderSlots:           r.RenderSlots,
		RenderTimeout:         r.RenderTimeout,
		DefaultServiceAccount: r.DefaultServiceAccount,
		DefaultPrune:          r.DefaultPrune,
		Warnings:              &r.warnings,
		AwaitPlatform:         awaitPlatform(r.ClaimSources.Store, &r.waiters, req),
		ControllerVersion:     r.ControllerVersion,
		LibraryVersion:        r.LibraryVersion,
		DriftRenderInterval:   r.DriftRenderInterval,
		ReconcileInterval:     r.ReconcileInterval,
		Undo:                  r.undo,
	}, req)
}

// SetupWithManager sets up the controller with the Manager.
//
// The objects an instance applied are watched only where edits are undone
// (spec.rollout.driftCorrection, ADR-023). The reconcile opens those watches,
// and an edit enqueues the instance (editedObjects). Every healthy instance is
// reconciled again on ReconcileInterval, which the reconcile returns as its
// requeue (ADR-019).
//
// Watches:
//   - ModuleInstance CRs (primary): a generation change, or one of the
//     deletion annotations set on an instance that is being deleted
//     (deletionAnnotationSet), which no generation change announces.
//   - ModuleInstance CRs (second): the deletion of an instance, or a change
//     of its demanded contracts, re-enqueues the provider deletions that are
//     held because instances use the provider (mapToHeldProviders).
//   - Platform (cluster singleton) — an update re-enqueues the controller-managed,
//     unsuspended ModuleInstances (moduleInstancePlatformIndex) via
//     mapPlatformToModuleInstances only when a field they consume moves
//     (platformConsumedFieldsChanged), so releases blocked on PlatformNotReady
//     recover promptly when the platform is generated, and instances rendered
//     under a superseded pin set or skew policy re-render, while a Platform
//     status write that only reports something renders nothing. The
//     generation predicate lives on For() (not as a global event filter) so
//     it does not suppress the Platform watch, whose trigger (the
//     reconciler's status update) does not bump generation.
//   - ServiceAccount (metadata only, create events only) — a created
//     ServiceAccount re-enqueues the instances of its namespace that
//     impersonate it and are stalled on it
//     (mapServiceAccountToModuleInstances), so a deletion or
//     an apply stalled on the missing ServiceAccount recovers when it
//     returns, not at the stalled recheck. The informer needs list and watch
//     on serviceaccounts.
//   - Namespace (metadata only) — a change of what its suspend or
//     prune annotation means re-enqueues its controller-managed instances
//     (mapNamespaceToModuleInstances). The reconcile reads the same copy. The
//     informer needs list and watch on namespaces.
//
// Workers becomes the controller's MaxConcurrentReconciles, so phases outside
// the render (apply, prune, deletion, suspend) do not queue behind renders. The
// renders themselves are bounded by RenderSlots, one pool shared with the
// ModulePackage reconciler: renders share nothing (library ADR-005, ADR-007),
// so the only bound is memory, and it holds across both kinds.
func (r *ModuleInstanceReconciler) SetupWithManager(mgr ctrl.Manager) error {
	if !r.ClaimSources.Wired() {
		return errors.New("the ModuleInstance controller needs ClaimSources: " +
			"without them no provider upgrade can be checked before it is applied")
	}
	if err := mgr.GetFieldIndexer().IndexField(context.Background(),
		&releasesv1alpha1.ModuleInstance{}, moduleInstancePlatformIndex, moduleInstancePlatform); err != nil {
		return fmt.Errorf("indexing ModuleInstances by the Platform they render against: %w", err)
	}
	watcher := livewatch.New(mgr.GetRESTMapper())
	if err := mgr.Add(watcher); err != nil {
		return fmt.Errorf("adding the watches of applied objects: %w", err)
	}
	r.undo = opmreconcile.NewUndo(watcher, r.DriftLimits)
	b := ctrl.NewControllerManagedBy(mgr).
		WatchesRawSource(editedObjects(watcher)).
		WatchesRawSource(platformBuilt(r.ClaimSources.Store.Subscribe(), &r.waiters, r.waitingForPlatform))
	return b.
		For(&releasesv1alpha1.ModuleInstance{}, builder.WithPredicates(
			predicate.Or(predicate.GenerationChangedPredicate{}, deletionAnnotationSet(), reconcileRequested()),
		)).
		Watches(
			&releasesv1alpha1.Platform{},
			handler.EnqueueRequestsFromMapFunc(r.mapPlatformToModuleInstances),
			builder.WithPredicates(platformConsumedFieldsChanged()),
		).
		Watches(
			&releasesv1alpha1.ModuleInstance{},
			handler.EnqueueRequestsFromMapFunc(r.mapToHeldProviders),
			builder.WithPredicates(demandEnded()),
		).
		Watches(
			&corev1.ServiceAccount{},
			handler.EnqueueRequestsFromMapFunc(r.mapServiceAccountToModuleInstances),
			builder.WithPredicates(serviceAccountCreated()),
			builder.OnlyMetadata,
		).
		Watches(
			&corev1.Namespace{},
			handler.EnqueueRequestsFromMapFunc(r.mapNamespaceToModuleInstances),
			builder.WithPredicates(namespaceMarksChanged()),
			builder.OnlyMetadata,
		).
		WithOptions(controller.Options{
			MaxConcurrentReconciles: r.Workers,
			RateLimiter: workqueue.NewTypedMaxOfRateLimiter(
				workqueue.NewTypedItemExponentialFailureRateLimiter[ctrl.Request](1*time.Second, 5*time.Minute),
				&workqueue.TypedBucketRateLimiter[ctrl.Request]{Limiter: rate.NewLimiter(rate.Limit(10), 100)},
			),
		}).
		Named("moduleinstance").
		Complete(r)
}

// deletionAnnotationSet passes a ModuleInstance update only when the instance
// is being deleted and one of the annotations a held deletion reads became
// "true": AnnotationForceDeleteOrphan (a deletion stalled on a missing
// ServiceAccount) or AnnotationForceProviderDelete (a deletion held because
// other instances use the provider). An annotation write does not move
// metadata.generation, so without this predicate the release waits for the
// recheck. Every other annotation write stays filtered: reconciling on any of
// them would render a healthy instance on each kubectl apply. Create, delete
// and generic events pass, as they do under the generation predicate it is
// ORed with.
func deletionAnnotationSet() predicate.Predicate {
	set := func(old, cur client.Object, key string) bool {
		return cur.GetAnnotations()[key] == "true" && old.GetAnnotations()[key] != "true"
	}
	return predicate.Funcs{
		UpdateFunc: func(e event.UpdateEvent) bool {
			if e.ObjectOld == nil || e.ObjectNew == nil || e.ObjectNew.GetDeletionTimestamp().IsZero() {
				return false
			}
			return set(e.ObjectOld, e.ObjectNew, releasesv1alpha1.AnnotationForceDeleteOrphan) ||
				set(e.ObjectOld, e.ObjectNew, releasesv1alpha1.AnnotationForceProviderDelete)
		},
	}
}

// demandEnded passes the events by which an instance can stop using a
// provider: the start and the end of its deletion, and a change of the
// contracts it demands.
func demandEnded() predicate.Predicate {
	return predicate.Funcs{
		CreateFunc:  func(event.CreateEvent) bool { return false },
		GenericFunc: func(event.GenericEvent) bool { return false },
		DeleteFunc:  func(event.DeleteEvent) bool { return true },
		UpdateFunc: func(e event.UpdateEvent) bool {
			old, okOld := e.ObjectOld.(*releasesv1alpha1.ModuleInstance)
			cur, okNew := e.ObjectNew.(*releasesv1alpha1.ModuleInstance)
			if !okOld || !okNew {
				return true
			}
			// A held deletion that goes on, or stalls on something else,
			// stops counting as a user.
			return heldForUsers(old) != heldForUsers(cur) ||
				old.DeletionTimestamp.IsZero() != cur.DeletionTimestamp.IsZero() ||
				!slices.Equal(old.Status.RequiredContracts, cur.Status.RequiredContracts)
		},
	}
}

// heldForUsers reports whether mi is being deleted and Ready says that the
// deletion is held because instances use mi as their provider.
func heldForUsers(mi *releasesv1alpha1.ModuleInstance) bool {
	ready := apimeta.FindStatusCondition(mi.Status.Conditions, status.ReadyCondition)
	return !mi.DeletionTimestamp.IsZero() && ready != nil && ready.Reason == status.DependentsRemainReason
}

// mapToHeldProviders enqueues the deletions held because other instances use
// the provider (Ready=False with DependentsRemain on a deleting instance).
// Which instance the event is about does not matter: the list is short, and
// each recheck counts the users again without a render.
func (r *ModuleInstanceReconciler) mapToHeldProviders(ctx context.Context, _ client.Object) []reconcile.Request {
	var list releasesv1alpha1.ModuleInstanceList
	if err := r.List(ctx, &list); err != nil {
		logf.FromContext(ctx).Error(err, "Failed to list ModuleInstances for held provider deletions")
		return nil
	}
	var reqs []reconcile.Request
	for i := range list.Items {
		mi := &list.Items[i]
		if !heldForUsers(mi) {
			continue
		}
		reqs = append(reqs, reconcile.Request{
			NamespacedName: types.NamespacedName{Name: mi.Name, Namespace: mi.Namespace},
		})
	}
	return reqs
}

// serviceAccountCreated passes only the creation of a ServiceAccount: that is
// its return. An update or a deletion changes nothing an instance waits for.
// The initial list arrives as creations too; the instances they map to are
// queued already from their own list.
func serviceAccountCreated() predicate.Predicate {
	return predicate.Funcs{
		CreateFunc:  func(event.CreateEvent) bool { return true },
		UpdateFunc:  func(event.UpdateEvent) bool { return false },
		DeleteFunc:  func(event.DeleteEvent) bool { return false },
		GenericFunc: func(event.GenericEvent) bool { return false },
	}
}

// mapServiceAccountToModuleInstances enqueues the ModuleInstances a created
// ServiceAccount can unblock: those in its namespace whose effective
// ServiceAccount (spec, else the manager's default) has its name and that are
// waiting for it (waitsForServiceAccount). A missing ServiceAccount stalls
// both the deletion cleanup and the apply for 30 minutes, and its return
// moves nothing else the controller watches.
//
// An instance that is not waiting is not enqueued. A mapped request skips the
// controller's rate limiter and a live instance renders before it reads its
// ServiceAccount, so without this bound a namespace user who may create and
// delete ServiceAccounts, but no ModuleInstance, could keep the render slots
// busy by repeating the create.
//
// Also not enqueued: a CLI-owned instance, which impersonates nothing, and a
// suspended instance that is not being deleted, whose reconcile would only
// repeat its Suspended event. A suspended instance being deleted is enqueued:
// suspend does not hold back the cleanup.
func (r *ModuleInstanceReconciler) mapServiceAccountToModuleInstances(ctx context.Context, obj client.Object) []reconcile.Request {
	var list releasesv1alpha1.ModuleInstanceList
	if err := r.List(ctx, &list, client.InNamespace(obj.GetNamespace())); err != nil {
		logf.FromContext(ctx).Error(err, "Failed to list ModuleInstances for ServiceAccount-triggered re-enqueue",
			"namespace", obj.GetNamespace(), "serviceAccount", obj.GetName())
		return nil
	}
	var reqs []reconcile.Request
	for i := range list.Items {
		mi := &list.Items[i]
		if mi.Spec.Owner == releasesv1alpha1.OwnerCLI {
			continue
		}
		if mi.Spec.Suspend && mi.DeletionTimestamp.IsZero() {
			continue
		}
		if opmreconcile.EffectiveServiceAccount(mi.Spec.ServiceAccountName, r.DefaultServiceAccount) != obj.GetName() {
			continue
		}
		if !waitsForServiceAccount(mi) {
			continue
		}
		reqs = append(reqs, reconcile.Request{
			NamespacedName: types.NamespacedName{Name: mi.Name, Namespace: mi.Namespace},
		})
	}
	return reqs
}

// waitsForServiceAccount reports whether the instance's last reconcile
// stalled on its impersonated ServiceAccount: Ready is False with
// DeletionSAMissing (the deletion cleanup found none) or ImpersonationFailed
// (the apply or the cleanup could not act as it). The status is the only
// record of that stall. An instance whose stall was not written, or has not
// been written yet, is not woken and keeps its stalled recheck.
func waitsForServiceAccount(mi *releasesv1alpha1.ModuleInstance) bool {
	ready := apimeta.FindStatusCondition(mi.Status.Conditions, status.ReadyCondition)
	if ready == nil || ready.Status != metav1.ConditionFalse {
		return false
	}
	return ready.Reason == status.DeletionSAMissingReason || ready.Reason == status.ImpersonationFailedReason
}

// platformConsumedFieldsChanged passes a Platform update only when a field a
// ModuleInstance or ModulePackage render consumes differs between the old and
// the new object. Both renderers read the same platform store record (the
// generated package, its pin set and its skew policy), and both reconcilers'
// Platform watches use this predicate. The fields are:
//   - the Ready condition's status (the only True reason is Generated, so the
//     status alone carries the recovery edge),
//   - the pin set: status.packageIdentity, the field that identifies the pin
//     set a workload renders against, and status.registry beside it, so a
//     regression in how the identity is computed cannot silently stop a
//     re-render under a new pin,
//   - spec.skewPolicy. An edit bumps metadata.generation before the platform
//     is regenerated, and the store records the policy only when it is, so
//     this edge can render once under the old policy and the observedGeneration
//     write that follows renders under the new one. The extra render on a
//     rare edit is accepted.
//   - status.observedGeneration: the platform reconciler writes it with the
//     package it generated for that generation, so the event finds the new
//     package already in the store.
//
// metadata.generation is excluded: a spec edit bumps it before the platform
// is regenerated, so a render on that edge would run against the old
// package and the observedGeneration write that follows renders again.
//
// It also passes a status.controllerVersion change. The platform store is in
// memory, so after a controller upgrade every workload renders into
// PlatformNotReady before the platform is regenerated, and the status write
// that follows the regeneration differs only in controllerVersion: that event
// is what recovers them promptly.
//
// The Ready reason and message are excluded: a build failure rewrites the
// message per error and can move between False reasons, while a refusal
// keeps the last good package in the store, so neither changes what a
// workload renders against. ContractsFulfilled is a report too. Create,
// delete and generic events pass, and so does an update whose objects are
// not Platforms: failing open costs a render per workload, failing closed
// could leave one blocked.
func platformConsumedFieldsChanged() predicate.Predicate {
	return predicate.Funcs{
		UpdateFunc: func(e event.UpdateEvent) bool {
			old, okOld := e.ObjectOld.(*releasesv1alpha1.Platform)
			cur, okNew := e.ObjectNew.(*releasesv1alpha1.Platform)
			if !okOld || !okNew {
				return true
			}
			return old.Status.ObservedGeneration != cur.Status.ObservedGeneration ||
				platformstore.PinSet(old) != platformstore.PinSet(cur) ||
				!equality.Semantic.DeepEqual(old.Status.Registry, cur.Status.Registry) ||
				skewPolicyOf(old) != skewPolicyOf(cur) ||
				readyStatus(old) != readyStatus(cur) ||
				old.Status.ControllerVersion != cur.Status.ControllerVersion
		},
	}
}

// readyStatus is the Platform's Ready condition status; absent reads as "".
func readyStatus(p *releasesv1alpha1.Platform) metav1.ConditionStatus {
	if c := apimeta.FindStatusCondition(p.Status.Conditions, status.ReadyCondition); c != nil {
		return c.Status
	}
	return ""
}

// skewPolicyOf is spec.skewPolicy as written; unset reads as "".
func skewPolicyOf(p *releasesv1alpha1.Platform) string {
	if p.Spec.SkewPolicy == nil {
		return ""
	}
	return *p.Spec.SkewPolicy
}

// moduleInstancePlatformIndex is the field index naming the Platform a
// ModuleInstance renders against.
const moduleInstancePlatformIndex = ".platform"

// moduleInstancePlatform is the Platform an instance renders against: the
// cluster singleton for a controller-managed, unsuspended instance, and none
// for a CLI-owned or suspended one, which the reconcile returns from before
// rendering. It mirrors those two early returns exactly.
func moduleInstancePlatform(obj client.Object) []string {
	mi, ok := obj.(*releasesv1alpha1.ModuleInstance)
	if !ok || mi.Spec.Owner == releasesv1alpha1.OwnerCLI || mi.Spec.Suspend {
		return nil
	}
	return []string{platformSingletonName}
}

// mapPlatformToModuleInstances enqueues the ModuleInstances that render
// against the changed Platform, through moduleInstancePlatformIndex. This
// unblocks releases sitting in PlatformNotReady the moment the platform is
// generated, rather than waiting for the transient backoff. CLI-owned and
// suspended instances are not enqueued: neither renders, and resuming one or
// handing it to the controller is a spec change that reconciles it through its
// own watch. Those of a suspended namespace are left out too, and the watch on
// namespaces wakes them. A Platform not named for the singleton maps to nothing.
func (r *ModuleInstanceReconciler) mapPlatformToModuleInstances(ctx context.Context, obj client.Object) []reconcile.Request {
	var list releasesv1alpha1.ModuleInstanceList
	if err := r.List(ctx, &list, client.MatchingFields{moduleInstancePlatformIndex: obj.GetName()}); err != nil {
		logf.FromContext(ctx).Error(err, "Failed to list ModuleInstances for Platform-triggered re-enqueue")
		return nil
	}
	reqs := make([]reconcile.Request, 0, len(list.Items))
	for i := range list.Items {
		mi := &list.Items[i]
		reqs = append(reqs, reconcile.Request{
			NamespacedName: types.NamespacedName{Name: mi.Name, Namespace: mi.Namespace},
		})
	}
	return withoutSuspendedNamespaces(ctx, r.Client, r.APIReader, reqs)
}
