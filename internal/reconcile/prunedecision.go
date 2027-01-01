package reconcile

import (
	"context"
	"fmt"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/tools/events"
	"sigs.k8s.io/controller-runtime/pkg/client"
	logf "sigs.k8s.io/controller-runtime/pkg/log"

	"github.com/open-platform-model/library/opm/k8s/labels"

	releasesv1alpha1 "github.com/open-platform-model/opm-controller/api/v1alpha1"
	"github.com/open-platform-model/opm-controller/internal/status"
)

// What status.prune.from says.
const (
	pruneFromSpec      = "Spec"
	pruneFromNamespace = "Namespace"
	pruneFromDefault   = "Default"
)

// pruneRule answers whether the controller deletes the objects of a record.
type pruneRule struct {
	// cached may be a copy in memory. live is the API server, and what is
	// asked before anything is deleted.
	cached, live client.Reader
	// byDefault is --default-prune.
	byDefault bool
}

func (p *ModuleInstanceParams) pruneRule() pruneRule {
	return pruneRule{cached: p.Client, live: managerReader(p.APIReader, p.Client), byDefault: p.DefaultPrune}
}

func (p *ModulePackageParams) pruneRule() pruneRule {
	return pruneRule{cached: p.Client, live: managerReader(p.APIReader, p.Client), byDefault: p.DefaultPrune}
}

// record writes the answer into recorded, the status.prune of obj, by the copy
// in memory: nothing may be deleted by it. When the annotation cannot be read
// the last report stays. The error is that of write.
func (r pruneRule) record(
	ctx context.Context, recorder events.EventRecorder, obj client.Object, spec *bool,
	recorded **releasesv1alpha1.PruneStatus, write func() error,
) error {
	decision, err := r.decide(ctx, r.cached, obj.GetNamespace(), spec)
	if err != nil {
		logf.FromContext(ctx).Info("Could not read the namespace; status.prune stays as it is", "error", err.Error())
		return nil
	}
	return recordPrune(recorder, obj, recorded, decision, write)
}

// beforeDelete is the answer a deletion goes by.
func (r pruneRule) beforeDelete(ctx context.Context, namespace string, spec *bool) (releasesv1alpha1.PruneStatus, error) {
	return r.decide(ctx, nil, namespace, spec)
}

// decide combines spec.prune, the annotation [labels.AnnotationPrune] on the
// namespace of the record, and the default. A no wins, wherever it is set, and
// a value of the annotation that is not allowed is a no.
//
// An error means that the annotation is not known, and the caller deletes
// nothing. With spec.prune false the answer is no either way, so no error is
// returned.
func (r pruneRule) decide(
	ctx context.Context, cached client.Reader, namespace string, spec *bool,
) (releasesv1alpha1.PruneStatus, error) {
	specSaysNo := spec != nil && !*spec
	annotations, err := namespaceAnnotations(ctx, cached, r.live, namespace)
	if err != nil && !specSaysNo {
		return releasesv1alpha1.PruneStatus{}, err
	}
	mark := labels.PruneMark(annotations)

	var decision releasesv1alpha1.PruneStatus
	switch {
	case specSaysNo:
		decision = releasesv1alpha1.PruneStatus{From: pruneFromSpec}
	case mark.Set && !mark.Value:
		decision = releasesv1alpha1.PruneStatus{From: pruneFromNamespace}
	case spec != nil:
		decision = releasesv1alpha1.PruneStatus{Value: true, From: pruneFromSpec}
	case mark.Set:
		decision = releasesv1alpha1.PruneStatus{Value: true, From: pruneFromNamespace}
	default:
		decision = releasesv1alpha1.PruneStatus{Value: r.byDefault, From: pruneFromDefault}
	}
	if mark.Invalid {
		decision.Message = fmt.Sprintf(`The value %s of %s is not allowed: set "true" or "false". Until then nothing is deleted`,
			shownValue(mark.Written), pruneAnnotationOn(namespace))
	}
	return decision, nil
}

func pruneAnnotationOn(namespace string) string {
	return fmt.Sprintf("the annotation %s on the namespace %s", labels.AnnotationPrune, namespace)
}

// keptBecause names the setting behind an answer that is no.
func keptBecause(decision releasesv1alpha1.PruneStatus, namespace string) string {
	switch {
	case decision.From == pruneFromSpec:
		return "spec.prune is false"
	case decision.From == pruneFromNamespace && decision.Message != "":
		return pruneAnnotationOn(namespace) + " has a value that is not allowed"
	case decision.From == pruneFromNamespace:
		return pruneAnnotationOn(namespace) + ` is "false"`
	default:
		return "neither spec.prune nor " + pruneAnnotationOn(namespace) + " says that they are deleted"
	}
}

// recordPrune stores decision in recorded, the status.prune of obj, and
// writes the status when it changed. It is a write of its own, because some
// ways a reconcile ends write nothing. A value of the annotation that is not
// allowed is reported by one event: the stored message is the record of that,
// also across a restart.
func recordPrune(
	recorder events.EventRecorder,
	obj runtime.Object,
	recorded **releasesv1alpha1.PruneStatus,
	decision releasesv1alpha1.PruneStatus,
	write func() error,
) error {
	reported := ""
	if *recorded != nil {
		if **recorded == decision {
			return nil
		}
		reported = (*recorded).Message
	}
	*recorded = &decision
	if err := write(); err != nil {
		return fmt.Errorf("writing status.prune: %w", err)
	}
	if decision.Message != "" && decision.Message != reported {
		recorder.Eventf(obj, nil, corev1.EventTypeWarning, status.InvalidNamespaceMarkReason, "Prune", "%s", decision.Message)
	}
	return nil
}
