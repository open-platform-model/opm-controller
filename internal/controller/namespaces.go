package controller

import (
	"context"

	"github.com/open-platform-model/library/opm/k8s/labels"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/event"
	logf "sigs.k8s.io/controller-runtime/pkg/log"
	"sigs.k8s.io/controller-runtime/pkg/predicate"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	releasesv1alpha1 "github.com/open-platform-model/opm-controller/api/v1alpha1"
	opmreconcile "github.com/open-platform-model/opm-controller/internal/reconcile"
)

// +kubebuilder:rbac:groups="",resources=namespaces,verbs=get;list;watch

// namespaceMarksChanged passes the update of a Namespace only when the meaning
// of one of its two annotations changed, or the wrong value that the objects in
// it report. A creation and a deletion pass nothing: an object cannot be older
// than its namespace, and each is reconciled when it is created and when the
// controller starts.
func namespaceMarksChanged() predicate.Predicate {
	// meaning is what an object of the namespace does and reports.
	type meaning struct{ suspend, prune labels.NamespaceMark }
	of := func(obj client.Object) meaning {
		m := meaning{
			suspend: labels.SuspendMark(obj.GetAnnotations()),
			prune:   labels.PruneMark(obj.GetAnnotations()),
		}
		// "false" and no annotation mean the same here, and not for prune.
		if !m.suspend.Value {
			m.suspend = labels.NamespaceMark{}
		}
		return m
	}
	return predicate.Funcs{
		CreateFunc:  func(event.CreateEvent) bool { return false },
		DeleteFunc:  func(event.DeleteEvent) bool { return false },
		GenericFunc: func(event.GenericEvent) bool { return false },
		UpdateFunc: func(e event.UpdateEvent) bool {
			if e.ObjectOld == nil || e.ObjectNew == nil {
				return false
			}
			return of(e.ObjectOld) != of(e.ObjectNew)
		},
	}
}

// mapNamespaceToModuleInstances enqueues the instances of a namespace that this
// controller reconciles.
func (r *ModuleInstanceReconciler) mapNamespaceToModuleInstances(ctx context.Context, obj client.Object) []reconcile.Request {
	var list releasesv1alpha1.ModuleInstanceList
	if err := r.List(ctx, &list, client.InNamespace(obj.GetName())); err != nil {
		logf.FromContext(ctx).Error(err, "Failed to list ModuleInstances for a changed namespace", "namespace", obj.GetName())
		return nil
	}
	var reqs []reconcile.Request
	for i := range list.Items {
		if list.Items[i].Spec.Owner == releasesv1alpha1.OwnerCLI {
			continue
		}
		reqs = append(reqs, reconcile.Request{NamespacedName: client.ObjectKeyFromObject(&list.Items[i])})
	}
	return reqs
}

// mapNamespaceToModulePackages enqueues the packages of a namespace.
func (r *ModulePackageReconciler) mapNamespaceToModulePackages(ctx context.Context, obj client.Object) []reconcile.Request {
	var list releasesv1alpha1.ModulePackageList
	if err := r.List(ctx, &list, client.InNamespace(obj.GetName())); err != nil {
		logf.FromContext(ctx).Error(err, "Failed to list ModulePackages for a changed namespace", "namespace", obj.GetName())
		return nil
	}
	reqs := make([]reconcile.Request, 0, len(list.Items))
	for i := range list.Items {
		reqs = append(reqs, reconcile.Request{NamespacedName: client.ObjectKeyFromObject(&list.Items[i])})
	}
	return reqs
}

// withoutSuspendedNamespaces drops the requests for objects whose namespace is
// suspended: their reconcile would render nothing, and the watch on namespaces
// wakes them when that ends. A namespace that cannot be read keeps its
// requests.
func withoutSuspendedNamespaces(ctx context.Context, cached client.Client, live client.Reader, reqs []reconcile.Request) []reconcile.Request {
	if live == nil {
		live = cached
	}
	suspended := map[string]bool{}
	kept := reqs[:0]
	for _, req := range reqs {
		held, known := suspended[req.Namespace]
		if !known {
			s, err := opmreconcile.SuspensionOf(ctx, cached, live, req.Namespace, false)
			held = err == nil && s.Suspended
			suspended[req.Namespace] = held
		}
		if !held {
			kept = append(kept, req)
		}
	}
	return kept
}
