package reconcile

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	oerrors "github.com/open-platform-model/library/opm/errors"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	apimeta "k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"

	releasesv1alpha1 "github.com/open-platform-model/opm-controller/api/v1alpha1"
	platformstore "github.com/open-platform-model/opm-controller/internal/platform"
	"github.com/open-platform-model/opm-controller/internal/render"
	"github.com/open-platform-model/opm-controller/internal/status"
)

// A render can fail because of the Platform, which is another object. The
// message on the workload then says which state the Platform is in and the
// command that shows it.

const showPlatform = "kubectl get platform " + platformstore.SingletonName + " -o wide"

// explainedError is a render error with a message that names its cause. It
// keeps the chain, so every classifier still finds the typed cause.
type explainedError struct {
	msg string
	err error
}

func (e *explainedError) Error() string { return e.msg }
func (e *explainedError) Unwrap() error { return e.err }

// explainRender returns err with what the Platform has to do with it: why
// there is no platform to render against, or, for an unresolved demand, which
// catalogs are off and whether an old build is in use. An error the Platform
// does not explain, or a Platform that cannot be read, leaves err as it is.
func explainRender(ctx context.Context, reader client.Reader, err error) error {
	waiting := errors.Is(err, render.ErrPlatformNotReady)
	demands, unresolved := errors.AsType[*oerrors.UnresolvedDemandsError](err)
	if reader == nil || (!waiting && !unresolved) {
		return err
	}
	var plat releasesv1alpha1.Platform
	if getErr := reader.Get(ctx, types.NamespacedName{Name: platformstore.SingletonName}, &plat); getErr != nil {
		if waiting && apierrors.IsNotFound(getErr) {
			return &explainedError{err: err, msg: "Platform " + platformstore.SingletonName +
				" does not exist: create it, then check it with: " + showPlatform}
		}
		return err
	}
	ready := apimeta.FindStatusCondition(plat.Status.Conditions, status.ReadyCondition)
	if waiting {
		return &explainedError{err: err, msg: platformWait(ready)}
	}
	note := demandNote(&plat, demands.Demands)
	if ready != nil && ready.Status == metav1.ConditionFalse {
		note += fmt.Sprintf("\nPlatform %s is not ready (%s), so an older build of it may be in use: %s",
			plat.Name, ready.Reason, showPlatform)
	}
	if note == "" {
		return err
	}
	return &explainedError{err: err, msg: err.Error() + note}
}

// platformWait says why there is no platform to render against.
func platformWait(ready *metav1.Condition) string {
	name := "Platform " + platformstore.SingletonName
	switch {
	case ready == nil || ready.Status == metav1.ConditionUnknown:
		return name + " is not built yet: " + showPlatform
	case ready.Status == metav1.ConditionFalse:
		return fmt.Sprintf("%s is not ready (%s): %s", name, ready.Reason, showPlatform)
	default:
		return "the controller is still building " + name + ": " + showPlatform
	}
}

// demandNote names, on lines of their own, the catalogs of the Platform that
// are disabled, and says when no entry of the Platform can hold a demand.
func demandNote(plat *releasesv1alpha1.Platform, demands []oerrors.UnresolvedDemand) string {
	var disabled, missing []string
	paths := slices.Sorted(maps.Keys(plat.Spec.Registry))
	for _, d := range demands {
		if d.DefinedBy != "" || len(d.Alternatives) > 0 || len(d.Colliding) > 0 {
			continue
		}
		held := false
		for _, path := range paths {
			base, _, _ := strings.Cut(path, "@")
			if !strings.HasPrefix(d.FQN, base+"/") {
				continue
			}
			held = true
			if enable := plat.Spec.Registry[path].Enable; enable != nil && !*enable {
				disabled = append(disabled, path)
			}
		}
		if !held {
			missing = append(missing, d.FQN)
		}
	}
	var note strings.Builder
	for _, path := range slices.Compact(slices.Sorted(slices.Values(disabled))) {
		fmt.Fprintf(&note, "\nPlatform %s has catalog %s disabled: set spec.registry[%q].enable to true",
			plat.Name, path, path)
	}
	if missing = slices.Compact(slices.Sorted(slices.Values(missing))); len(missing) > 0 {
		fmt.Fprintf(&note, "\nPlatform %s has no catalog for %s: add it under spec.registry",
			plat.Name, strings.Join(missing, ", "))
	}
	return note.String()
}
