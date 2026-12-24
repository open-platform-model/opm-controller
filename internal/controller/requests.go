package controller

import (
	"context"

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

// platformBuilt is the source of the requests for the objects that waited
// for the platform, fired each time the empty store is filled. The Platform
// watch does not announce that after a restart: the Platform's generation,
// identity and controller version are what they were.
func platformBuilt(filled <-chan struct{}, waiting func(context.Context) []reconcile.Request) source.Source {
	return source.Func(func(ctx context.Context, queue workqueue.TypedRateLimitingInterface[reconcile.Request]) error {
		go func() {
			for {
				select {
				case <-ctx.Done():
					return
				case <-filled:
					for _, request := range waiting(ctx) {
						queue.Add(request)
					}
				}
			}
		}()
		return nil
	})
}

// platformHeld reports, for a reconcile, whether the store holds a platform
// now. Nil without a store.
func platformHeld(store *platformstore.Store) func() bool {
	if store == nil {
		return nil
	}
	return func() bool {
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
