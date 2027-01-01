package controller

import (
	"context"
	"maps"
	"slices"
	"sync"

	apimeta "k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/util/workqueue"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/event"
	logf "sigs.k8s.io/controller-runtime/pkg/log"
	"sigs.k8s.io/controller-runtime/pkg/predicate"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"
	"sigs.k8s.io/controller-runtime/pkg/source"

	releasesv1alpha1 "github.com/open-platform-model/opm-controller/api/v1alpha1"
	"github.com/open-platform-model/opm-controller/internal/livewatch"
	platformstore "github.com/open-platform-model/opm-controller/internal/platform"
	"github.com/open-platform-model/opm-controller/internal/status"
)

// reconcileRequested passes an update that gives the reconcile-request
// annotation a new value. A mapped event skips the rate limiter and a pending
// retry, so the reconcile starts at once.
func reconcileRequested() predicate.Predicate {
	return predicate.Funcs{
		CreateFunc:  func(event.CreateEvent) bool { return false },
		DeleteFunc:  func(event.DeleteEvent) bool { return false },
		GenericFunc: func(event.GenericEvent) bool { return false },
		UpdateFunc: func(e event.UpdateEvent) bool {
			if e.ObjectOld == nil || e.ObjectNew == nil {
				return false
			}
			const key = releasesv1alpha1.AnnotationReconcileRequestedAt
			value := e.ObjectNew.GetAnnotations()[key]
			return value != "" && value != e.ObjectOld.GetAnnotations()[key]
		},
	}
}

// platformWaiters holds the objects whose render found no platform since the
// store was last filled. It is kept in the process: the PlatformNotReady mark
// on an object can be written, or reach the cache, after the list of marked
// objects was read, so the mark alone does not wake every waiting object.
type platformWaiters struct {
	mu      sync.Mutex
	waiting map[reconcile.Request]struct{}
}

func (w *platformWaiters) add(request reconcile.Request) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.waiting == nil {
		w.waiting = map[reconcile.Request]struct{}{}
	}
	w.waiting[request] = struct{}{}
}

// take returns the waiting objects and forgets them.
func (w *platformWaiters) take() []reconcile.Request {
	w.mu.Lock()
	defer w.mu.Unlock()
	requests := slices.Collect(maps.Keys(w.waiting))
	w.waiting = nil
	return requests
}

// platformBuilt is the source of the requests for the objects that waited
// for the platform, fired each time the empty store is filled. The Platform
// watch does not announce that after a restart: the Platform's generation,
// identity and controller version are what they were.
//
// It wakes the objects in waiters and those marked PlatformNotReady.
func platformBuilt(
	filled <-chan struct{}, waiters *platformWaiters, marked func(context.Context) []reconcile.Request,
) source.Source {
	return source.Func(func(ctx context.Context, queue workqueue.TypedRateLimitingInterface[reconcile.Request]) error {
		go func() {
			for {
				select {
				case <-ctx.Done():
					return
				case <-filled:
					for _, request := range append(waiters.take(), marked(ctx)...) {
						queue.Add(request)
					}
				}
			}
		}()
		return nil
	})
}

// editedObjects is the source of the requests for the instances of which
// watcher saw an object edited.
func editedObjects(watcher *livewatch.Watcher) source.Source {
	return source.Func(func(_ context.Context, queue workqueue.TypedRateLimitingInterface[reconcile.Request]) error {
		watcher.OnEdit(func(app livewatch.App) { queue.Add(reconcile.Request{NamespacedName: app}) })
		return nil
	})
}

// awaitPlatform returns what the reconcile of request calls after a render
// that found no platform: it records that the object waits, and reports
// whether the store holds a platform now. Nil without a store.
//
// The object is recorded before the store is asked. A store filled after the
// answer therefore finds it among the waiters, and one filled before is
// reported to the reconcile, which retries soon.
func awaitPlatform(store *platformstore.Store, waiters *platformWaiters, request reconcile.Request) func() bool {
	if store == nil {
		return nil
	}
	return func() bool {
		waiters.add(request)
		_, held := store.Generated()
		return held
	}
}

// waitsForPlatform reports whether Ready says that the platform was missing.
func waitsForPlatform(conditions []metav1.Condition) bool {
	ready := apimeta.FindStatusCondition(conditions, status.ReadyCondition)
	return ready != nil && ready.Reason == status.PlatformNotReadyReason
}

// waitingForPlatform returns the ModuleInstances that wait for the platform.
func (r *ModuleInstanceReconciler) waitingForPlatform(ctx context.Context) []reconcile.Request {
	var list releasesv1alpha1.ModuleInstanceList
	if err := r.List(ctx, &list); err != nil {
		logf.FromContext(ctx).Error(err, "Failed to list ModuleInstances waiting for the platform")
		return nil
	}
	var reqs []reconcile.Request
	for i := range list.Items {
		if waitsForPlatform(list.Items[i].Status.Conditions) {
			reqs = append(reqs, requestFor(&list.Items[i]))
		}
	}
	return reqs
}

// waitingForPlatform returns the ModulePackages that wait for the platform.
func (r *ModulePackageReconciler) waitingForPlatform(ctx context.Context) []reconcile.Request {
	var list releasesv1alpha1.ModulePackageList
	if err := r.List(ctx, &list); err != nil {
		logf.FromContext(ctx).Error(err, "Failed to list ModulePackages waiting for the platform")
		return nil
	}
	var reqs []reconcile.Request
	for i := range list.Items {
		if waitsForPlatform(list.Items[i].Status.Conditions) {
			reqs = append(reqs, requestFor(&list.Items[i]))
		}
	}
	return reqs
}

func requestFor(obj client.Object) reconcile.Request {
	return reconcile.Request{NamespacedName: types.NamespacedName{Namespace: obj.GetNamespace(), Name: obj.GetName()}}
}
