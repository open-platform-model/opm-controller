package reconcile

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/fluxcd/pkg/runtime/conditions"
	"github.com/fluxcd/pkg/runtime/patch"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	apimeta "k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	logf "sigs.k8s.io/controller-runtime/pkg/log"

	releasesv1alpha1 "github.com/open-platform-model/opm-controller/api/v1alpha1"
	opmsource "github.com/open-platform-model/opm-controller/internal/source"
	"github.com/open-platform-model/opm-controller/internal/status"
)

// checkDependsOn returns the first package in spec.dependsOn that is not ready,
// of those that pkg waits for with waitFor: Ready, which is also the default.
// It returns "" when there is none, and an error for a package in another
// namespace, whatever its waitFor, and for a read that failed.
func checkDependsOn(ctx context.Context, c client.Client, pkg *releasesv1alpha1.ModulePackage) (string, error) {
	return firstUnmet(ctx, c, pkg, releasesv1alpha1.DependencyReady,
		func(other *releasesv1alpha1.ModulePackage) (bool, string, error) { return packageReady(other), "", nil })
}

// unhealthyDependency is checkDependsOn for waitFor: Healthy (PackageHealthy).
// There a package is unmet too while its source serves an artifact that it has
// not applied: one commit often changes both packages, and the health of the
// other one then speaks of its version before.
func unhealthyDependency(ctx context.Context, c client.Client, pkg *releasesv1alpha1.ModulePackage) (string, error) {
	return firstUnmet(ctx, c, pkg, releasesv1alpha1.DependencyHealthy,
		func(other *releasesv1alpha1.ModulePackage) (bool, string, error) {
			if !PackageHealthy(other) {
				return false, "", nil
			}
			newer, err := servesNewer(ctx, c, other)
			return !newer, " (its new version is not applied yet)", err
		})
}

// servesNewer reports whether the source of pkg serves another artifact than
// the one that pkg applied last. A source that serves none has nothing newer:
// what it means for pkg stands in the conditions of pkg.
func servesNewer(ctx context.Context, c client.Client, pkg *releasesv1alpha1.ModulePackage) (bool, error) {
	artifact, err := opmsource.Resolve(ctx, c, pkg.Spec.SourceRef, pkg.Namespace)
	switch {
	case errors.Is(err, opmsource.ErrSourceNotFound), errors.Is(err, opmsource.ErrSourceNotReady), apimeta.IsNoMatchError(err):
		return false, nil
	case err != nil:
		return false, err
	}
	return artifact.Digest != pkg.Status.LastAppliedSourceDigest, nil
}

func firstUnmet(
	ctx context.Context, c client.Client, pkg *releasesv1alpha1.ModulePackage,
	waitFor releasesv1alpha1.DependencyCondition, judge func(*releasesv1alpha1.ModulePackage) (met bool, why string, err error),
) (string, error) {
	for _, dep := range pkg.Spec.DependsOn {
		if dep.Namespace != "" && dep.Namespace != pkg.Namespace {
			return "", fmt.Errorf("dependency %s/%s: cross-namespace dependencies are not supported", dep.Namespace, dep.Name)
		}
	}
	for _, dep := range pkg.Spec.DependsOn {
		if cmp.Or(dep.WaitFor, releasesv1alpha1.DependencyReady) != waitFor {
			continue
		}
		name := pkg.Namespace + "/" + dep.Name
		var other releasesv1alpha1.ModulePackage
		switch err := c.Get(ctx, types.NamespacedName{Name: dep.Name, Namespace: pkg.Namespace}, &other); {
		case apierrors.IsNotFound(err):
			return name + " (not found)", nil
		case err != nil:
			return "", fmt.Errorf("getting dependency %s: %w", name, err)
		}
		switch met, why, err := judge(&other); {
		case err != nil:
			return "", fmt.Errorf("source of dependency %s: %w", name, err)
		case !met:
			return name + why, nil
		}
	}
	return "", nil
}

func packageReady(pkg *releasesv1alpha1.ModulePackage) bool {
	return apimeta.IsStatusConditionTrue(pkg.Status.Conditions, status.ReadyCondition)
}

// PackageHealthy reports whether pkg is what an entry of spec.dependsOn with
// waitFor: Healthy asks for: its present version is applied and works. While a
// new version of pkg waits itself, Healthy speaks of the one before.
func PackageHealthy(pkg *releasesv1alpha1.ModulePackage) bool {
	return packageReady(pkg) && pkg.Status.ObservedGeneration == pkg.Generation &&
		!waitsForHealthy(pkg.Status.Conditions) &&
		apimeta.IsStatusConditionTrue(pkg.Status.Conditions, status.HealthyCondition)
}

// versionWait is the wait of a package for another one to be healthy, during
// one reconcile.
type versionWait struct {
	undo     *undoRun
	params   *ModulePackageParams
	pkg      *releasesv1alpha1.ModulePackage
	interval time.Duration
	// unhealthy is the package that is waited for, empty for none.
	unhealthy string
	// before says that the package waited when the reconcile began.
	before bool
	// held says that a new version waits now.
	held bool
}

// waitForDependencies looks at spec.dependsOn. The reconcile is done when a
// package is not ready that has to be, or when nothing of app is installed and
// one is not healthy. Else the wait that it returns decides what goes on.
func waitForDependencies(
	ctx context.Context, patcher *patch.SerialPatcher, undo *undoRun, app *undoPackage,
) (*versionWait, ctrl.Result, bool) {
	pkg := app.pkg
	w := &versionWait{undo: undo, params: app.params, pkg: pkg, interval: app.interval, before: app.waited}
	blocker, err := checkDependsOn(ctx, app.params.Client, pkg)
	if err == nil && blocker == "" {
		w.unhealthy, err = unhealthyDependency(ctx, app.params.Client, pkg)
	}
	eventType, message := corev1.EventTypeNormal, ""
	switch {
	case err != nil:
		eventType, message = corev1.EventTypeWarning, err.Error()
	case blocker != "":
		message = fmt.Sprintf("spec.dependsOn: waiting for ModulePackage %s to be Ready", blocker)
	case w.beforeInstall():
		w.report()
		status.MarkReconciling(pkg, status.DependencyNotHealthyReason, "%s", w.message())
		w.commit(ctx, patcher)
		return w, ctrl.Result{RequeueAfter: w.interval}, true
	default:
		return w, ctrl.Result{}, false
	}
	if app.waited {
		conditions.Delete(pkg, status.ReconcilingCondition)
	}
	status.MarkNotReady(pkg, status.DependenciesNotReadyReason, "%s", message)
	app.params.EventRecorder.Eventf(pkg, nil, eventType, status.DependenciesNotReadyReason, "DependsOn", "%s", message)
	w.commit(ctx, patcher)
	return w, ctrl.Result{RequeueAfter: w.interval}, true
}

// beforeInstall reports whether the package waits and nothing of it was ever
// applied.
func (w *versionWait) beforeInstall() bool {
	return w.unhealthy != "" && w.pkg.Status.LastAppliedAt == nil && w.pkg.Status.ApplyStartedAt == nil
}

// decide lets the version that source gives wait when isNew says that it is
// another one than the applied one. An apply that began goes on: half of a
// version is no state to wait in.
func (w *versionWait) decide(source string, isNew func() bool) {
	s := &w.pkg.Status
	if w.unhealthy == "" || w.held || (lastApplyOfPackage(s).unfinished() && s.LastAttemptedSourceDigest == source) || !isNew() {
		return
	}
	w.held = true
	w.report()
}

// lastRender is the last applied render, which takes the place of the version
// that waits. It is nil when nothing keeps it (without Report or Undo, and
// after a start of the controller), or when the cluster does not hold it.
func (w *versionWait) lastRender() *keptRender {
	if lastApplyOfPackage(&w.pkg.Status).unfinished() {
		return nil
	}
	return w.undo.lastRender(w.pkg.Status.LastAppliedRenderDigest)
}

// judgeOnly ends a reconcile in which there is nothing to compare with.
func (w *versionWait) judgeOnly(ctx context.Context, patcher *patch.SerialPatcher, start []metav1.Condition) ctrl.Result {
	v := judgePackageHealth(ctx, w.params, w.pkg, inventoryEntries(w.pkg.Status.Inventory))
	applyHealth(w.pkg, v)
	if w.undo.on {
		status.MarkDriftUnknown(w.pkg, status.DependencyNotHealthyReason,
			"edits are not looked for until the new version is applied, because the applied one is not at hand")
	}
	w.mark(start, true)
	w.commit(ctx, patcher)
	return ctrl.Result{RequeueAfter: packageRequeue(
		healthRequeue(v, w.undo.followedSince(w.pkg.Status.LastAppliedAt), time.Now()), w.interval)}
}

// mark says in the conditions that a new version waits. Ready stays as it was
// in start, with the generation it was about, unless it said that the package
// did nothing. Healthy speaks of the applied version, so it keeps its
// generation too, and a wait for the new one goes on. Stalled is gone, because
// the version that waits may end it. A reconcile that did not go well says so
// instead.
func (w *versionWait) mark(start []metav1.Condition, well bool) {
	if !w.held || !well {
		return
	}
	status.MarkReconciling(w.pkg, status.DependencyNotHealthyReason, "%s", w.message())
	before := apimeta.FindStatusCondition(start, status.HealthyCondition)
	if judged := apimeta.FindStatusCondition(w.pkg.Status.Conditions, status.HealthyCondition); judged != nil && before != nil {
		judged.ObservedGeneration = before.ObservedGeneration
	}
	ready := apimeta.FindStatusCondition(start, status.ReadyCondition)
	if ready == nil || slices.Contains([]string{status.DependenciesNotReadyReason, status.SuspendedReason}, ready.Reason) {
		return
	}
	for i := range w.pkg.Status.Conditions {
		if w.pkg.Status.Conditions[i].Type == status.ReadyCondition {
			w.pkg.Status.Conditions[i] = *ready
		}
	}
}

func (w *versionWait) message() string {
	return fmt.Sprintf("spec.dependsOn: waiting for ModulePackage %s to be Healthy", w.unhealthy)
}

// report emits an event when the wait begins.
func (w *versionWait) report() {
	if !w.before {
		w.params.EventRecorder.Eventf(w.pkg, nil, corev1.EventTypeNormal, status.DependencyNotHealthyReason, "DependsOn", "%s", w.message())
	}
}

func (w *versionWait) commit(ctx context.Context, patcher *patch.SerialPatcher) {
	w.pkg.Status.ObservedGeneration = w.pkg.Generation
	if err := patchModulePackageStatus(ctx, patcher, w.pkg); err != nil {
		logf.FromContext(ctx).Error(err, "Failed to patch the status of a package that waits")
	}
}

// waitsForHealthy reports whether the conditions say that a version waits for a
// package to be healthy.
func waitsForHealthy(of []metav1.Condition) bool {
	c := apimeta.FindStatusCondition(of, status.ReconcilingCondition)
	return c != nil && c.Reason == status.DependencyNotHealthyReason
}
