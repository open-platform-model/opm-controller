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
	"fmt"
	"slices"
	"time"

	fluxmeta "github.com/fluxcd/pkg/apis/meta"
	fluxssa "github.com/fluxcd/pkg/ssa"
	sourcev1 "github.com/fluxcd/source-controller/api/v1"
	"github.com/open-platform-model/library/opm/kernel"
	"golang.org/x/time/rate"
	corev1 "k8s.io/api/core/v1"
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
	"sigs.k8s.io/controller-runtime/pkg/client/apiutil"
	"sigs.k8s.io/controller-runtime/pkg/controller"
	"sigs.k8s.io/controller-runtime/pkg/event"
	"sigs.k8s.io/controller-runtime/pkg/handler"
	logf "sigs.k8s.io/controller-runtime/pkg/log"
	"sigs.k8s.io/controller-runtime/pkg/predicate"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	releasesv1alpha1 "github.com/open-platform-model/opm-controller/api/v1alpha1"
	"github.com/open-platform-model/opm-controller/internal/livewatch"
	platformstore "github.com/open-platform-model/opm-controller/internal/platform"
	opmreconcile "github.com/open-platform-model/opm-controller/internal/reconcile"
	"github.com/open-platform-model/opm-controller/internal/render"
	opmsource "github.com/open-platform-model/opm-controller/internal/source"
	"github.com/open-platform-model/opm-controller/internal/status"
)

// ModulePackageReconciler reconciles a ModulePackage object.
type ModulePackageReconciler struct {
	client.Client
	// APIReader is an uncached reader (manager.GetAPIReader()) used for one-off
	// reads that must not provision a cache informer.
	APIReader       client.Reader
	Scheme          *runtime.Scheme
	RestConfig      *rest.Config
	ResourceManager *fluxssa.ResourceManager
	EventRecorder   events.EventRecorder

	// Fetcher downloads Flux source artifacts. Injected for testability.
	Fetcher opmsource.Fetcher

	// Renderer loads and renders the CUE package from the extracted
	// artifact directory. Injected for testability.
	Renderer render.PackageRenderer

	// DefaultServiceAccount is the fallback SA name used when a ModulePackage has
	// an empty spec.serviceAccountName. Resolved in the ModulePackage's own
	// namespace. Empty disables the default.
	DefaultServiceAccount string
	// DefaultPrune is the manager's --default-prune: whether the objects of a
	// ModulePackage are deleted when neither its spec.prune nor its namespace
	// says something.
	DefaultPrune bool

	// Kernel is the shared, long-lived library Kernel constructed once at
	// manager startup. It is the injection seam later enhancement-0001 slices
	// consume to drive the render path; this slice wires it but does not read
	// it on any reconcile path.
	Kernel *kernel.Kernel

	// Workers is this controller's MaxConcurrentReconciles: how many
	// ModulePackages reconcile at once. It is larger than the number of renders in
	// flight, which RenderSlots bounds, so that a slow render does not hold
	// apply, prune, deletion and suspend of other objects. Zero or negative
	// keeps controller-runtime's default of one.
	Workers int

	// RenderSlots is the process-wide render pool built from
	// --max-concurrent-renders and shared with the ModuleInstance reconciler,
	// so the flag bounds renders of both kinds together. Nil leaves renders
	// unbounded (tests that need no bound).
	RenderSlots *render.Slots

	// RenderTimeout is the manager's --render-timeout: the longest one render
	// may run once it holds a slot of RenderSlots. A render past it reports
	// RenderTimedOut and keeps its slot until it returns. Zero disables the
	// deadline.
	RenderTimeout time.Duration

	// PlatformStore is the store the Platform reconciler fills; a package
	// that waits for the platform is woken when it does. Nil wakes none.
	PlatformStore *platformstore.Store

	// ControllerVersion and LibraryVersion are the running controller's
	// version.Full() and version.Library(), parts of the render input key.
	// Empty makes every key incomplete: nothing is recorded or skipped.
	ControllerVersion string
	LibraryVersion    string

	// DriftRenderInterval is the manager's --drift-render-interval. Zero
	// disables the render skip and the record of the key on a NoOp.
	DriftRenderInterval time.Duration

	// DriftLimits are ModuleInstanceReconciler.DriftLimits.
	DriftLimits opmreconcile.UndoLimits

	// undo holds the watches of the packages that report or undo edits.
	undo *opmreconcile.Undo

	// warnings remembers each package's last render warnings so RenderWarning
	// events are emitted on transition only (enhancement 0019).
	warnings opmreconcile.WarningTracker

	// waiters are the objects that wait for the platform to be built.
	waiters platformWaiters
}

// +kubebuilder:rbac:groups=opmodel.dev,resources=modulepackages,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=opmodel.dev,resources=modulepackages/status,verbs=get;update;patch
// +kubebuilder:rbac:groups=opmodel.dev,resources=modulepackages/finalizers,verbs=update
// +kubebuilder:rbac:groups=opmodel.dev,resources=platforms,verbs=get;list;watch
// +kubebuilder:rbac:groups=source.toolkit.fluxcd.io,resources=ocirepositories,verbs=get;list;watch
// +kubebuilder:rbac:groups=source.toolkit.fluxcd.io,resources=gitrepositories,verbs=get;list;watch
// +kubebuilder:rbac:groups=source.toolkit.fluxcd.io,resources=buckets,verbs=get;list;watch

// Reconcile runs the full ModulePackage reconcile loop: source resolution, artifact
// fetch, path navigation, CUE load, kind detection, render, apply, prune, and
// status commit.
func (r *ModulePackageReconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	log := logf.FromContext(ctx)
	log.Info("Reconciling ModulePackage", "name", req.Name, "namespace", req.Namespace)

	return opmreconcile.ReconcileModulePackage(ctx, &opmreconcile.ModulePackageParams{
		Client:                r.Client,
		APIReader:             r.APIReader,
		RestConfig:            r.RestConfig,
		ResourceManager:       r.ResourceManager,
		EventRecorder:         r.EventRecorder,
		Fetcher:               r.Fetcher,
		Renderer:              r.Renderer,
		RenderSlots:           r.RenderSlots,
		RenderTimeout:         r.RenderTimeout,
		DefaultServiceAccount: r.DefaultServiceAccount,
		DefaultPrune:          r.DefaultPrune,
		Warnings:              &r.warnings,
		ControllerVersion:     r.ControllerVersion,
		LibraryVersion:        r.LibraryVersion,
		AwaitPlatform:         awaitPlatform(r.PlatformStore, &r.waiters, req),
		DriftRenderInterval:   r.DriftRenderInterval,
		Undo:                  r.undo,
	}, req)
}

// SetupWithManager wires the controller into mgr.
// Watches:
//
//   - ModulePackage CRs (primary, generation-change predicate)
//
//   - OCIRepository, GitRepository, Bucket (artifact-change predicate, mapped to
//     referencing ModulePackages) — only when those Flux source CRDs are
//     installed; see fluxSourceCRDsInstalled.
//
//   - ModulePackage CRs (second): one that turns Ready or healthy re-enqueues
//     the packages that list it in spec.dependsOn (mapToDependents).
//
//   - Namespace (metadata only) — a change of what its suspend or prune
//     annotation means re-enqueues its packages (mapNamespaceToModulePackages).
//
//   - Platform (cluster singleton) — a create or delete, or an update that moves a
//     field a package render consumes (platformConsumedFieldsChanged, shared with
//     the ModuleInstance reconciler), re-enqueues all ModulePackages via
//     mapPlatformToModulePackages, so packages blocked on PlatformNotReady recover
//     promptly when the platform is generated. A status write that changes only a
//     message or a report such as ContractsFulfilled re-enqueues none. The
//     generation predicate lives on For() (not as a global filter) so it does
//     not suppress the Platform watch, whose trigger (the reconciler's status
//     update) does not bump generation.
//
//   - The applied objects of the packages with spec.rollout.driftCorrection:
//     Report or Undo, as the identity that applies them (editedObjects).
//
// Workers becomes the controller's MaxConcurrentReconciles, so phases outside
// the render (apply, prune, deletion, suspend) do not queue behind renders. The
// renders themselves are bounded by RenderSlots, one pool shared with the
// ModuleInstance reconciler: renders share nothing (library ADR-005, ADR-007),
// so the only bound is memory, and it holds across both kinds.
func (r *ModulePackageReconciler) SetupWithManager(mgr ctrl.Manager) error {
	watcher := livewatch.New(mgr.GetRESTMapper())
	if err := mgr.Add(watcher); err != nil {
		return fmt.Errorf("adding the watches of applied objects: %w", err)
	}
	r.undo = opmreconcile.NewUndo(watcher, r.DriftLimits)
	b := ctrl.NewControllerManagedBy(mgr).
		WatchesRawSource(editedObjects(watcher)).
		For(&releasesv1alpha1.ModulePackage{}, builder.WithPredicates(
			predicate.Or(predicate.GenerationChangedPredicate{}, reconcileRequested()),
		)).
		Watches(
			&releasesv1alpha1.Platform{},
			handler.EnqueueRequestsFromMapFunc(r.mapPlatformToModulePackages),
			builder.WithPredicates(platformConsumedFieldsChanged()),
		).
		Watches(
			&releasesv1alpha1.ModulePackage{},
			handler.EnqueueRequestsFromMapFunc(r.mapToDependents),
			builder.WithPredicates(becameReadyOrHealthy()),
		).
		Watches(
			&corev1.Namespace{},
			handler.EnqueueRequestsFromMapFunc(r.mapNamespaceToModulePackages),
			builder.WithPredicates(namespaceMarksChanged()),
			builder.OnlyMetadata,
		)

	// The Flux source CRDs are an optional dependency: the ModulePackage source
	// path consumes them, but the ModuleInstance and Platform paths do not.
	// Registering a watch for a Kind whose CRD is absent makes controller-runtime
	// block on an informer cache sync that never completes, so mgr.Start fails
	// after the cache-sync timeout and exits the process — a crashloop that takes
	// the Flux-independent paths down with it. So only wire the source watches
	// when their CRDs are installed; otherwise log and continue. A ModulePackage
	// that references a Flux source will still reconcile and surface the missing
	// dependency on its own status.
	if fluxSourceCRDsInstalled(mgr) {
		b = b.
			Watches(
				&sourcev1.OCIRepository{},
				handler.EnqueueRequestsFromMapFunc(r.mapSourceToModulePackages(opmsource.SourceKindOCIRepository)),
				builder.WithPredicates(sourceArtifactChanged{}),
			).
			Watches(
				&sourcev1.GitRepository{},
				handler.EnqueueRequestsFromMapFunc(r.mapSourceToModulePackages(opmsource.SourceKindGitRepository)),
				builder.WithPredicates(sourceArtifactChanged{}),
			).
			Watches(
				&sourcev1.Bucket{},
				handler.EnqueueRequestsFromMapFunc(r.mapSourceToModulePackages(opmsource.SourceKindBucket)),
				builder.WithPredicates(sourceArtifactChanged{}),
			)
	} else {
		mgr.GetLogger().Info(
			"Flux source CRDs not installed; ModulePackage source watches disabled",
			"controller", "modulepackage",
			"kinds", "OCIRepository,GitRepository,Bucket",
		)
	}

	if r.PlatformStore != nil {
		b = b.WatchesRawSource(platformBuilt(r.PlatformStore.Subscribe(), &r.waiters, r.waitingForPlatform))
	}

	return b.
		WithOptions(controller.Options{
			MaxConcurrentReconciles: r.Workers,
			RateLimiter: workqueue.NewTypedMaxOfRateLimiter(
				workqueue.NewTypedItemExponentialFailureRateLimiter[ctrl.Request](1*time.Second, 5*time.Minute),
				&workqueue.TypedBucketRateLimiter[ctrl.Request]{Limiter: rate.NewLimiter(rate.Limit(10), 100)},
			),
		}).
		Named("modulepackage").
		Complete(r)
}

// fluxSourceCRDsInstalled reports whether the Flux source CRDs this controller
// watches (OCIRepository, GitRepository, Bucket) are registered in the cluster.
// Flux source-controller installs them together, so any one missing is treated
// as all absent. It probes the manager's RESTMapper, which performs discovery
// and returns a no-match error for an unregistered Kind. The check runs once at
// startup: installing Flux later requires a manager restart to pick up the
// watches, an acceptable trade for not crashlooping when Flux is absent.
func fluxSourceCRDsInstalled(mgr ctrl.Manager) bool {
	mapper := mgr.GetRESTMapper()
	scheme := mgr.GetScheme()
	for _, obj := range []client.Object{
		&sourcev1.OCIRepository{},
		&sourcev1.GitRepository{},
		&sourcev1.Bucket{},
	} {
		gvk, err := apiutil.GVKForObject(obj, scheme)
		if err != nil {
			return false
		}
		if _, err := mapper.RESTMapping(gvk.GroupKind(), gvk.Version); err != nil {
			return false
		}
	}
	return true
}

// becameReadyOrHealthy passes the update by which a package turns Ready, or
// healthy as spec.dependsOn asks it. It also passes the one by which a healthy
// package records another artifact: one that changes no object leaves Healthy
// as it was, and a dependent waits for that artifact.
func becameReadyOrHealthy() predicate.Predicate {
	state := func(obj client.Object) (ready, healthy bool, artifact string) {
		pkg, ok := obj.(*releasesv1alpha1.ModulePackage)
		if !ok {
			return false, false, ""
		}
		return apimeta.IsStatusConditionTrue(pkg.Status.Conditions, status.ReadyCondition), opmreconcile.PackageHealthy(pkg),
			pkg.Status.LastAppliedSourceDigest
	}
	return predicate.Funcs{
		CreateFunc:  func(event.CreateEvent) bool { return false },
		DeleteFunc:  func(event.DeleteEvent) bool { return false },
		GenericFunc: func(event.GenericEvent) bool { return false },
		UpdateFunc: func(e event.UpdateEvent) bool {
			wasReady, wasHealthy, had := state(e.ObjectOld)
			ready, healthy, has := state(e.ObjectNew)
			return (ready && !wasReady) || (healthy && (!wasHealthy || has != had))
		},
	}
}

// mapToDependents enqueues the packages that list obj in spec.dependsOn. A
// dependency is always in the namespace of its dependent. Whether the
// dependent waits is not asked: its mark may not be written yet.
func (r *ModulePackageReconciler) mapToDependents(ctx context.Context, obj client.Object) []reconcile.Request {
	var list releasesv1alpha1.ModulePackageList
	if err := r.List(ctx, &list, client.InNamespace(obj.GetNamespace())); err != nil {
		logf.FromContext(ctx).Error(err, "Failed to list ModulePackages that depend on a ready one")
		return nil
	}
	var reqs []reconcile.Request
	for i := range list.Items {
		pkg := &list.Items[i]
		if slices.ContainsFunc(pkg.Spec.DependsOn, func(dep releasesv1alpha1.DependencyReference) bool {
			return dep.Name == obj.GetName() && (dep.Namespace == "" || dep.Namespace == pkg.Namespace)
		}) {
			reqs = append(reqs, requestFor(pkg))
		}
	}
	return reqs
}

// mapSourceToModulePackages returns a handler that enqueues the ModulePackages,
// of any namespace, whose spec.sourceRef names the source of the given kind.
func (r *ModulePackageReconciler) mapSourceToModulePackages(kind string) handler.MapFunc {
	return func(ctx context.Context, obj client.Object) []reconcile.Request {
		var list releasesv1alpha1.ModulePackageList
		if err := r.List(ctx, &list); err != nil {
			logf.FromContext(ctx).Error(err, "Failed to list ModulePackages of a changed source", "kind", kind)
			return nil
		}
		var reqs []reconcile.Request
		for i := range list.Items {
			pkg := &list.Items[i]
			if pkg.Spec.SourceRef.Kind != kind {
				continue
			}
			if pkg.Spec.SourceRef.Name != obj.GetName() {
				continue
			}
			// SourceRef.Namespace defaults to the ModulePackage's namespace when empty.
			srcNs := pkg.Spec.SourceRef.Namespace
			if srcNs == "" {
				srcNs = pkg.Namespace
			}
			if srcNs != obj.GetNamespace() {
				continue
			}
			reqs = append(reqs, reconcile.Request{
				NamespacedName: types.NamespacedName{Name: pkg.Name, Namespace: pkg.Namespace},
			})
		}
		return reqs
	}
}

// mapPlatformToModulePackages enqueues every ModulePackage in the cluster for each
// (singleton) Platform event that platformConsumedFieldsChanged passes: a create,
// a delete, or an update that moves a field a package render consumes. This
// unblocks packages sitting in PlatformNotReady the moment the platform is
// generated, rather than waiting for the interval requeue. List-all is cheap: the
// Platform is a cluster singleton, the events that pass the predicate are rare,
// and the ModulePackage count is bounded.
func (r *ModulePackageReconciler) mapPlatformToModulePackages(ctx context.Context, _ client.Object) []reconcile.Request {
	var list releasesv1alpha1.ModulePackageList
	if err := r.List(ctx, &list); err != nil {
		logf.FromContext(ctx).Error(err, "Failed to list ModulePackages for Platform-triggered re-enqueue")
		return nil
	}
	reqs := make([]reconcile.Request, 0, len(list.Items))
	for i := range list.Items {
		pkg := &list.Items[i]
		reqs = append(reqs, reconcile.Request{
			NamespacedName: types.NamespacedName{Name: pkg.Name, Namespace: pkg.Namespace},
		})
	}
	return reqs
}

// sourceArtifactChanged triggers reconciliation when a source object's
// artifact revision or digest changes, and when the source turns Ready. Drops
// updates that only touch spec or unrelated status fields.
type sourceArtifactChanged struct {
	predicate.Funcs
}

func (sourceArtifactChanged) Update(e event.UpdateEvent) bool {
	if !sourceReady(e.ObjectOld) && sourceReady(e.ObjectNew) {
		return true
	}
	oldArt := artifactOf(e.ObjectOld)
	newArt := artifactOf(e.ObjectNew)
	if oldArt == nil && newArt == nil {
		return false
	}
	if oldArt == nil || newArt == nil {
		return true
	}
	return oldArt.Revision != newArt.Revision || oldArt.Digest != newArt.Digest
}

func (sourceArtifactChanged) Create(_ event.CreateEvent) bool { return true }
func (sourceArtifactChanged) Delete(_ event.DeleteEvent) bool { return false }

// sourceReady reports whether a source object has Ready=True.
func sourceReady(obj client.Object) bool {
	source, ok := obj.(interface{ GetConditions() []metav1.Condition })
	return ok && apimeta.IsStatusConditionTrue(source.GetConditions(), fluxmeta.ReadyCondition)
}

// artifactOf returns the revision/digest for a supported Flux source object,
// or nil if the object type is unknown or has no artifact.
func artifactOf(obj client.Object) *artifactRef {
	switch s := obj.(type) {
	case *sourcev1.OCIRepository:
		if a := s.GetArtifact(); a != nil {
			return &artifactRef{Revision: a.Revision, Digest: a.Digest}
		}
	case *sourcev1.GitRepository:
		if a := s.GetArtifact(); a != nil {
			return &artifactRef{Revision: a.Revision, Digest: a.Digest}
		}
	case *sourcev1.Bucket:
		if a := s.GetArtifact(); a != nil {
			return &artifactRef{Revision: a.Revision, Digest: a.Digest}
		}
	}
	return nil
}

// artifactRef is a local snapshot of the artifact fields the predicate compares.
type artifactRef struct {
	Revision string
	Digest   string
}
