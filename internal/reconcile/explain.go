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
	// note is what the Platform adds below the error's own text. It is empty
	// when msg replaces that text.
	note string
	err  error
}

func (e *explainedError) Error() string { return e.Within(releasesv1alpha1.MaxConditionMessage) }
func (e *explainedError) Unwrap() error { return e.err }

// Within words the error in at most limit bytes. The note stays whole where
// it fits: the error's findings give up lines, and keep their count.
func (e *explainedError) Within(limit int) string {
	if e.note == "" {
		return e.msg
	}
	room := limit - len(e.note)
	text := e.err.Error()
	if len(text) <= room {
		return text + e.note
	}
	if bounded, ok := errors.AsType[render.Bounded](e.err); ok && room > 0 {
		return bounded.Within(room) + e.note
	}
	if room > 0 {
		return render.CutText(text, room) + e.note
	}
	return render.CutText(e.note, limit)
}

// explainRender returns err with what the Platform has to do with it: why
// there is no platform to render against, or, for an unresolved demand, which
// catalogs are off and whether an old build is in use. An error the Platform
// does not explain, or a Platform that cannot be read, leaves err as it is.
func explainRender(ctx context.Context, reader client.Reader, err error) error {
	waiting := errors.Is(err, render.ErrPlatformNotReady)
	demands, unresolved := errors.AsType[*oerrors.UnresolvedDemandsError](err)
	if _, skewed := errors.AsType[*oerrors.SkewError](err); skewed {
		return &explainedError{err: err, note: "\nPlatform " + platformstore.SingletonName +
			" refuses this module: its spec.skewPolicy is Refuse"}
	}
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
	var claims releasesv1alpha1.TransformerRegistrationList
	if listErr := reader.List(ctx, &claims); listErr != nil {
		claims.Items = nil
	}
	note := demandNote(&plat, claims.Items, demands.Demands)
	if ready != nil && ready.Status == metav1.ConditionFalse {
		note += fmt.Sprintf("\nPlatform %s is not ready (%s), so an older build of it may be in use: %s",
			plat.Name, ready.Reason, showPlatform)
	}
	if note == "" {
		return err
	}
	return &explainedError{err: err, note: note}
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

// noteMaxNames is the most contracts or catalogs a note names.
const noteMaxNames = 5

// fewNames lists at most noteMaxNames names and counts the rest.
func fewNames(names []string) string {
	if len(names) <= noteMaxNames {
		return strings.Join(names, ", ")
	}
	return fmt.Sprintf("%s and %d more", strings.Join(names[:noteMaxNames], ", "), len(names)-noteMaxNames)
}

// demandNote says, on lines of their own, what the Platform lacks for the
// demands nothing defines. A catalog is advised to be enabled only when it is
// the one catalog the Platform knows whose path the contract name starts with,
// from spec.registry or from a provider claim: two majors of one catalog are
// never advised together. A demand that a claim provides from a catalog the
// Platform has disabled advises that one, whatever the contract's name starts
// with. Otherwise the line names what is missing.
func demandNote(
	plat *releasesv1alpha1.Platform,
	claims []releasesv1alpha1.TransformerRegistration,
	demands []oerrors.UnresolvedDemand,
) string {
	known := slices.Collect(maps.Keys(plat.Spec.Registry))
	for _, entry := range plat.Status.Registry {
		known = append(known, entry.Catalog)
	}
	known = slices.Compact(slices.Sorted(slices.Values(known)))

	var disabled, missing []string
	for _, d := range demands {
		if d.DefinedBy != "" || len(d.Alternatives) > 0 || len(d.Colliding) > 0 {
			continue
		}
		if path := disabledProvider(plat, claims, d.FQN); path != "" {
			disabled = append(disabled, path)
			continue
		}
		var matches []string
		for _, path := range known {
			base, _, _ := strings.Cut(path, "@")
			if strings.HasPrefix(d.FQN, base+"/") {
				matches = append(matches, path)
			}
		}
		if len(matches) == 1 {
			if isDisabled(plat, matches[0]) {
				disabled = append(disabled, matches[0])
				continue
			}
		}
		missing = append(missing, d.FQN)
	}
	var note strings.Builder
	disabled = slices.Compact(slices.Sorted(slices.Values(disabled)))
	for _, path := range disabled[:min(len(disabled), noteMaxNames)] {
		fmt.Fprintf(&note, "\nPlatform %s has catalog %s disabled: set spec.registry[%q].enable to true",
			plat.Name, path, path)
	}
	if missing = slices.Compact(slices.Sorted(slices.Values(missing))); len(missing) > 0 {
		fmt.Fprintf(&note, "\nNo enabled catalog or provider of Platform %s has %s: see kubectl get platform %s -o yaml",
			plat.Name, fewNames(missing), plat.Name)
	}
	return note.String()
}

// isDisabled reports whether the Platform subscribes to path and has it off.
func isDisabled(plat *releasesv1alpha1.Platform, path string) bool {
	sub, ok := plat.Spec.Registry[path]
	return ok && sub.Enable != nil && !*sub.Enable
}

// disabledProvider is the disabled catalog of the claim that provides fqn, the
// first one by path, and empty without one.
func disabledProvider(
	plat *releasesv1alpha1.Platform, claims []releasesv1alpha1.TransformerRegistration, fqn string,
) string {
	var paths []string
	for i := range claims {
		spec := &claims[i].Spec
		if slices.Contains(spec.Provides, fqn) && isDisabled(plat, spec.Catalog) {
			paths = append(paths, spec.Catalog)
		}
	}
	if len(paths) == 0 {
		return ""
	}
	return slices.Min(paths)
}
