package reconcile

import (
	"context"
	"fmt"
	"strings"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	apimeta "k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/tools/events"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/open-platform-model/library/opm/k8s/labels"

	"github.com/open-platform-model/opm-controller/internal/status"
)

// markValueLimit is how many characters of a wrong annotation value a message
// shows. An annotation can be longer than a condition message may be.
const markValueLimit = 64

// Suspension says whether an object is suspended, and why.
type Suspension struct {
	// Suspended is true when spec.suspend or the annotation of the namespace
	// suspends the object.
	Suspended bool
	// ByNamespace is true when the annotation does, whatever spec.suspend is.
	ByNamespace bool
	// Message names what suspends. Empty when nothing does.
	Message string
	// Invalid names a value of the annotation that is not allowed. It is part
	// of Message. Empty when the value is allowed.
	Invalid string
}

// SuspensionOf is the one answer to whether an object in namespace is
// suspended: by its spec.suspend, or by the annotation
// [labels.AnnotationSuspend] on the namespace. cached may be a copy in memory,
// and live, asked when that copy does not know the namespace, is the API
// server. A namespace that does not exist has no annotation.
//
// An error means that the annotation is not known, and the caller applies and
// deletes nothing. With spec.suspend set the object is suspended either way,
// so no error is returned.
func SuspensionOf(ctx context.Context, cached, live client.Reader, namespace string, specSuspend bool) (Suspension, error) {
	annotations, err := namespaceAnnotations(ctx, cached, live, namespace)
	if err != nil && !specSuspend {
		return Suspension{}, err
	}
	mark := labels.SuspendMark(annotations)
	s := Suspension{ByNamespace: mark.Set && mark.Value}
	s.Suspended = specSuspend || s.ByNamespace

	annotation := fmt.Sprintf("the annotation %s on the namespace %s", labels.AnnotationSuspend, namespace)
	switch {
	case specSuspend && s.ByNamespace:
		s.Message = "Reconciliation is suspended by spec.suspend and by " + annotation
	case s.ByNamespace:
		s.Message = "Reconciliation is suspended by " + annotation
	case specSuspend:
		s.Message = "Reconciliation is suspended"
	}
	if mark.Invalid {
		s.Invalid = fmt.Sprintf(`The value %s of %s is not allowed: set "true" or "false". Until then it suspends`,
			shownValue(mark.Written), annotation)
		s.Message += ". " + s.Invalid
	}
	return s, nil
}

// namespaceAnnotations returns the annotations of the namespace. The read
// takes the metadata only, so that it uses the copy the watch on namespaces
// keeps. cached is nil for a caller that must not act on a copy.
func namespaceAnnotations(ctx context.Context, cached, live client.Reader, name string) (map[string]string, error) {
	namespace := &metav1.PartialObjectMetadata{}
	namespace.SetGroupVersionKind(corev1.SchemeGroupVersion.WithKind("Namespace"))
	var err error
	if cached != nil {
		err = cached.Get(ctx, types.NamespacedName{Name: name}, namespace)
	}
	if cached == nil || apierrors.IsNotFound(err) {
		err = live.Get(ctx, types.NamespacedName{Name: name}, namespace)
	}
	if err != nil {
		if apierrors.IsNotFound(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("reading the annotations of namespace %s: %w", name, err)
	}
	return namespace.Annotations, nil
}

// shownValue is value in quotes, cut to markValueLimit characters.
func shownValue(value string) string {
	if characters := []rune(value); len(characters) > markValueLimit {
		return fmt.Sprintf("%q (cut)", string(characters[:markValueLimit]))
	}
	return fmt.Sprintf("%q", value)
}

// reportSuspension emits the events of an object that is suspended now.
// before are its conditions as the last reconcile left them: their Ready
// message is the record of what was reported, so that the Suspended event is
// sent once for each cause and InvalidNamespaceMark once for each wrong value,
// also across a restart.
func reportSuspension(recorder events.EventRecorder, obj runtime.Object, before []metav1.Condition, s Suspension) {
	reported := ""
	if ready := apimeta.FindStatusCondition(before, status.ReadyCondition); ready != nil && ready.Reason == status.SuspendedReason {
		reported = ready.Message
	}
	if reported != s.Message {
		recorder.Eventf(obj, nil, corev1.EventTypeNormal, status.SuspendedReason, "Suspend", "%s", s.Message)
	}
	if s.Invalid != "" && !strings.Contains(reported, s.Invalid) {
		recorder.Eventf(obj, nil, corev1.EventTypeWarning, status.InvalidNamespaceMarkReason, "Suspend", "%s", s.Invalid)
	}
}
