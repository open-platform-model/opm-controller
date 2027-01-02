package reconcile

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	fluxssa "github.com/fluxcd/pkg/ssa"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	apimeta "k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/util/wait"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/tools/events"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
	logf "sigs.k8s.io/controller-runtime/pkg/log"

	"github.com/fluxcd/pkg/runtime/conditions"
	"github.com/fluxcd/pkg/runtime/patch"

	"github.com/open-platform-model/library/opm/k8s/labels"

	releasesv1alpha1 "github.com/open-platform-model/opm-controller/api/v1alpha1"
	"github.com/open-platform-model/opm-controller/internal/apply"
	opmmetrics "github.com/open-platform-model/opm-controller/internal/metrics"
	"github.com/open-platform-model/opm-controller/internal/providerclaim"
	"github.com/open-platform-model/opm-controller/internal/render"
	"github.com/open-platform-model/opm-controller/internal/status"
)

const (
	// reconcileAction names a reconcile attempt in lastAttemptedAction and
	// in history entries.
	reconcileAction = "reconcile"

	// FinalizerName is the finalizer registered on ModuleInstance resources
	// to ensure owned resources are cleaned up before deletion completes.
	FinalizerName = "opmodel.dev/cleanup"

	// FinalizerRequeueDelay is the delay of the requeue that follows the
	// reconcile which adds the finalizer. It is a fixed delay with no
	// backoff and no shared bucket limiter; it equals the first delay of the
	// controllers' exponential limiter.
	FinalizerRequeueDelay = time.Second
)

// ModuleInstanceParams holds the dependencies injected into the reconcile loop.
type ModuleInstanceParams struct {
	Client client.Client
	// APIReader is an uncached reader used for one-off reads (e.g. ServiceAccount
	// existence checks for impersonation) that should not provision a cache informer.
	APIReader       client.Reader
	RestConfig      *rest.Config
	ResourceManager *fluxssa.ResourceManager
	EventRecorder   events.EventRecorder
	// Renderer produces the render result for a ModuleInstance. Must be non-nil;
	// production wires render.KernelModuleRenderer, tests wire a stub.
	Renderer render.ModuleRenderer
	// ClaimSources judges a rendered TransformerRegistration before anything
	// of its render is applied. Production wires the shared Kernel and the
	// platform store. Unset, a claim that needs judging gets no verdict, so
	// nothing of its render is applied: the check is never skipped.
	ClaimSources providerclaim.Sources
	// RenderSlots is the process-wide render pool shared with the
	// ModulePackage reconciler; every call to Renderer holds one slot until
	// its result is exported for apply. Nil leaves renders unbounded.
	RenderSlots *render.Slots
	// RenderTimeout is the manager's --render-timeout: the longest one render
	// may run once it holds its slot. A render past it is reported as
	// RenderTimedOut and keeps its slot until it returns. Zero disables the
	// deadline and keeps the render on the reconcile's goroutine.
	RenderTimeout time.Duration
	// DefaultServiceAccount is the fallback SA name used when a
	// ModuleInstance has an empty spec.serviceAccountName. Empty disables
	// the default and preserves the controller-client fallback.
	DefaultServiceAccount string
	// DefaultPrune is the manager's --default-prune: whether the objects are
	// deleted when neither spec.prune nor the namespace says something.
	DefaultPrune bool
	// Warnings remembers each instance's last render warnings so RenderWarning
	// events are emitted on transition only. Nil emits every non-empty set.
	Warnings *WarningTracker

	// AwaitPlatform is called only after a render that found no platform. It
	// records that the object waits for the platform to be built, and reports
	// whether the store holds one now. Nil without a store.
	AwaitPlatform func() bool

	// ControllerVersion and LibraryVersion are the running controller's
	// version.Full() and version.Library(), parts of the render input key.
	// They are injected so tests can set them; an empty one makes every key
	// incomplete, so nothing is recorded and nothing is skipped.
	ControllerVersion string
	LibraryVersion    string

	// DriftRenderInterval is the manager's --drift-render-interval: how long
	// a reconcile whose render inputs are unchanged may skip its render after
	// the render that recorded them. Zero disables the skip and the record
	// of the key on a NoOp.
	DriftRenderInterval time.Duration

	// ReconcileInterval is the manager's --instance-reconcile-interval: how
	// long after a reconcile that ended well, and whose health asks for no
	// requeue, the instance is reconciled again. Zero disables that requeue.
	ReconcileInterval time.Duration

	// DeletionWait tunes the wait of a deletion cleanup for its deleted
	// objects. The zero value is the production setting; tests set its clock.
	DeletionWait DeletionWait

	// Undo holds what putting edits back needs between reconciles. Nil puts
	// nothing back.
	Undo *Undo

	// convert exports a render result for apply. Nil, as in production,
	// means convertRender; tests in this package set it to observe the
	// conversion, for example that it runs while the render slot is held.
	convert func(*render.RenderResult) (*convertedRender, error)
}

// convertFn is the conversion this reconcile uses: convert when a test set
// it, convertRender otherwise.
func (p *ModuleInstanceParams) convertFn() func(*render.RenderResult) (*convertedRender, error) {
	if p.convert != nil {
		return p.convert
	}
	return convertRender
}

// commitNoOpStatus is the deferred status commit of a NoOp reconcile. Drift
// detection ran and may have set or cleared the Drifted condition, and phase
// counters may need an increment or reset, so they are persisted through a
// bounded patch; lastAttempted, history and inventory are not touched, except
// that the entries of expired Jobs leave the inventory (forgetExpiredJobs). A
// non-nil renderedInputs is recorded as lastAppliedInputs: the NoOp re-proves
// that the cluster holds what those inputs produce. The caller passes nil
// when the skip is disabled (noOpInputs). adopted is the number of rendered
// objects another instance adopted, which the Ready message states.
//
// NoOp implies the digests match LastApplied (a previous reconcile applied
// successfully), so Ready=True is the correct state. MarkReconciling at the
// start of this reconcile transiently set Ready=Unknown; it is reset before
// patching.
func commitNoOpStatus(
	ctx context.Context,
	params *ModuleInstanceParams,
	patcher *patch.SerialPatcher,
	mi *releasesv1alpha1.ModuleInstance,
	phases phaseOutcomes,
	renderedVersion *string,
	renderedInputs *status.RenderInputKey,
	adopted int,
	shared string,
	reconcileStart time.Time,
) {
	status.MarkReady(mi, "%s", status.ReadyMessage(readySucceeded+shared, adopted))
	updateFailureCounters(&mi.Status, NoOp, phases)
	mi.Status.NextRetryAt = nil
	recordNoOpVersion(&mi.Status.LastAppliedVersion, renderedVersion)
	// The source digest of a NoOp pins the module path as well.
	if renderedVersion != nil {
		mi.Status.LastAppliedModulePath = mi.Spec.Module.Path
	}
	recordInputs(&mi.Status.LastAppliedInputs, renderedInputs, metav1.Now())
	rememberVersion(ctx, params, mi)
	if patchErr := patcher.Patch(ctx, mi,
		patch.WithOwnedConditions{
			Conditions: []string{
				status.ReadyCondition,
				status.ReconcilingCondition,
				status.StalledCondition,
				status.ModuleResolvedCondition,
				status.DriftedCondition,
				status.HealthyCondition,
			},
		},
		patch.WithStatusObservedGeneration{},
	); patchErr != nil {
		logf.FromContext(ctx).Error(patchErr, "Failed to patch NoOp status")
	}
	recordReconcileMetrics(mi.Name, mi.Namespace, NoOp, time.Since(reconcileStart), false, 0)
	opmmetrics.RecordDuration(mi.Name, mi.Namespace, time.Since(reconcileStart))
}

// commitPanicStatus is the deferred status commit of a reconcile that
// panicked. It records the attempt as a transient failure: Ready=False with
// reason ReconcilePanic, a failure history entry and one more reconcile
// failure. The phase counters are left alone: a phase that was in flight when
// the panic hit set its Ran flag but never its Failed flag, so handing over
// the in-flight phases would reset its counter as if it had succeeded.
// nextRetryAt is cleared because the controller runtime's rate limiter, not
// the controller's backoff, schedules the retry. lastApplied* and the inventory
// keep the last success. The caller re-panics afterwards, and the controller
// runtime logs the stack.
func commitPanicStatus(
	ctx context.Context,
	patcher *patch.SerialPatcher,
	mi *releasesv1alpha1.ModuleInstance,
	recovered any,
	digests status.DigestSet,
	reconcileStart time.Time,
) {
	msg := fmt.Sprintf("reconcile panicked: %v", recovered)
	// The controller runtime's logger already carries the object's name and
	// namespace, and its panic handler logs the stack after the re-panic.
	logf.FromContext(ctx).Error(errors.New(msg), "Recording the panicking reconcile as failed")

	status.MarkReconcilePanic(mi, "%s", msg)
	now := metav1.Now()
	mi.Status.ObservedGeneration = mi.Generation
	mi.Status.LastAttemptedAction = reconcileAction
	mi.Status.LastAttemptedAt = &now
	duration := metav1.Duration{Duration: time.Since(reconcileStart)}
	mi.Status.LastAttemptedDuration = &duration
	mi.Status.LastAttemptedSourceDigest = digests.Source
	mi.Status.LastAttemptedConfigDigest = digests.Config
	mi.Status.LastAttemptedRenderDigest = digests.Render
	status.RecordHistory(&mi.Status, status.NewFailureEntry(reconcileAction, msg, digests))
	updateFailureCounters(&mi.Status, FailedTransient, phaseOutcomes{})
	mi.Status.NextRetryAt = nil

	recordReconcileMetrics(mi.Name, mi.Namespace, FailedTransient, time.Since(reconcileStart), false, 0)
	opmmetrics.RecordDuration(mi.Name, mi.Namespace, time.Since(reconcileStart))

	if patchErr := patcher.Patch(ctx, mi,
		patch.WithOwnedConditions{
			Conditions: []string{
				status.ReadyCondition,
				status.ReconcilingCondition,
				status.StalledCondition,
				status.ModuleResolvedCondition,
				status.DriftedCondition,
				status.HealthyCondition,
			},
		},
		patch.WithStatusObservedGeneration{},
	); patchErr != nil {
		logf.FromContext(ctx).Error(patchErr, "Failed to patch ModuleInstance status after a panic")
	}
}

// forgetGone drops the metrics, the watches and the render of an instance that
// a read shows is gone, and returns the error of the read unless it says just
// that.
func forgetGone(undo *Undo, req ctrl.Request, err error) error {
	if apierrors.IsNotFound(err) {
		undo.Forget(req.NamespacedName)
		opmmetrics.Forget(req.Name, req.Namespace)
		return nil
	}
	return err
}

// ReconcileModuleInstance orchestrates all phases of the reconcile loop.
// Phases run sequentially; errors halt progression.
// Status is always patched at the end via deferred function.
func ReconcileModuleInstance(
	ctx context.Context,
	params *ModuleInstanceParams,
	req ctrl.Request,
) (ctrl.Result, error) {
	log := logf.FromContext(ctx)

	// Phase 0: Load ModuleInstance, check deletion, check suspend, create patch helper.
	var mi releasesv1alpha1.ModuleInstance
	if err := params.Client.Get(ctx, req.NamespacedName, &mi); err != nil {
		return ctrl.Result{}, forgetGone(params.Undo, req, err)
	}
	undo := startUndo(ctx, undoInstance{params, &mi})

	// Instances the controller does not reconcile: CLI-owned ones and the
	// controller's own. Both are decided before finalizer registration.
	if handled, err := handleNotReconciled(ctx, params, &mi); handled {
		return ctrl.Result{}, err
	}

	// Track reconcile start time for duration calculation.
	// Set after the gates above (which record no metrics) and before the
	// suspend/deletion checks so all controller-managed paths are measured.
	reconcileStart := time.Now()

	// Register finalizer if not present. Finalizer patches don't bump
	// .metadata.generation, so GenerationChangedPredicate filters the
	// subsequent UPDATE event — an explicit requeue re-enters the workqueue.
	if !controllerutil.ContainsFinalizer(&mi, FinalizerName) {
		log.Info("Adding finalizer to ModuleInstance")
		if err := addFinalizer(ctx, params.Client, &mi); err != nil {
			return ctrl.Result{}, fmt.Errorf("adding finalizer: %w", err)
		}
		return ctrl.Result{RequeueAfter: FinalizerRequeueDelay}, nil
	}

	// Deletion branch: if DeletionTimestamp is set, run cleanup and return.
	if !mi.DeletionTimestamp.IsZero() {
		params.Warnings.Forget(keyOf(&mi))
		result, err := handleDeletion(ctx, params, &mi)
		opmmetrics.RecordDuration(mi.Name, mi.Namespace, time.Since(reconcileStart))
		return result, err
	}

	// Create serial patcher for status patching.
	patcher := patch.NewSerialPatcher(&mi, params.Client)

	// Suspend check — runs before deferred status commit to preserve existing status fields.
	if ends, err := endsSuspended(ctx, params, patcher, &mi, reconcileStart); ends {
		return ctrl.Result{}, err
	}

	reportResume(ctx, params.EventRecorder, &mi)

	// Skip the render when its inputs are unchanged. It sits before the
	// deferred status commit is armed: a skip is not an attempt, emits no
	// event and records no reconcile metric. It judges health, so a requeue
	// waiting for a rollout can observe it, and patches that one condition.
	//
	// One judgement cannot be finished without a render: an inventory Job
	// that is absent. Then the reconcile renders after all.
	//
	// With Undo it also compares the edited objects with the last render.
	if res, done := undo.withoutRender(ctx, patcher); done {
		return res, nil
	}

	// This attempt acts on the request; the deferred commit records it.
	handledAtStart := mi.Status.LastHandledReconcileAt
	requested := mi.Annotations[releasesv1alpha1.AnnotationReconcileRequestedAt] != mi.Status.LastHandledReconcileAt
	mi.Status.LastHandledReconcileAt = mi.Annotations[releasesv1alpha1.AnnotationReconcileRequestedAt]

	// Track digests and outcome across phases for deferred status commit.
	var (
		outcome    Outcome
		digests    status.DigestSet
		reconciled bool // true if apply (and optional prune) succeeded
		newEntries []releasesv1alpha1.InventoryEntry
		errMsg     string
		retryAfter time.Duration // explicit backoff for failed outcomes

		// Phase outcome tracking for failure counters (updated in Phase 7).
		phases phaseOutcomes

		// skipCommit is set only when the wait for a render slot is cut
		// short: nothing was attempted, so there is nothing to record, and
		// the zero outcome (NoOp) would otherwise report a success. A panic
		// is caught before this flag and the NoOp branch are read.
		skipCommit bool

		// renderedVersion is the module version this attempt's render
		// reported, nil until a render result is in hand. A NoOp writes it
		// to lastAppliedVersion only when it is set, so a reconcile that did
		// not render never touches the field.
		renderedVersion *string

		// renderedInputs is the render input key of this attempt's render,
		// nil until a render result is in hand. A success or a NoOp records
		// it as lastAppliedInputs; a failure, a refusal or a panic does not.
		renderedInputs *status.RenderInputKey

		// adopted is the number of rendered objects the apply verdict let go
		// in this attempt (adopted by another instance). The message of
		// Ready=True states it.
		adopted int

		// tasks is status.tasks after this attempt left the cluster holding
		// its render.
		tasks []releasesv1alpha1.TaskRecord
	)

	// Deferred status commit — patches status on every reconcile attempt,
	// including NoOp. On NoOp, the patch is bounded to drift condition,
	// failure counter deltas, clearing nextRetryAt, requiredContracts and,
	// when this attempt rendered, lastAppliedVersion and (while the skip is
	// enabled) lastAppliedInputs; lastAttempted/history/inventory are not
	// touched (they describe meaningful outcomes), except that the entries
	// of expired Jobs leave the inventory (forgetExpiredJobs).
	// Storm-safe: GenerationChangedPredicate on the controller's event filter
	// prevents status-only patches from triggering watch-driven reconciles.
	//
	// A panic is recovered first: the outcome is still its zero value, NoOp,
	// so without this branch the commit would mark a panicking reconcile
	// Ready. The attempt is recorded as failed and the panic re-raised with
	// its original value, so the controller runtime still logs it, counts it
	// and requeues the object on its rate limiter.
	defer func() {
		if r := recover(); r != nil {
			commitPanicStatus(ctx, patcher, &mi, r, digests, reconcileStart)
			panic(r)
		}
		if skipCommit {
			return
		}
		if outcome == NoOp {
			commitNoOpStatus(ctx, params, patcher, &mi, phases, renderedVersion,
				noOpInputs(params.DriftRenderInterval, renderedInputs), adopted,
				sharedNote(ctx, params.Client, instanceRecord(&mi)), reconcileStart)
			return
		}

		now := metav1.Now()
		mi.Status.ObservedGeneration = mi.Generation
		mi.Status.LastAttemptedAction = reconcileAction
		mi.Status.LastAttemptedAt = &now
		duration := metav1.Duration{Duration: time.Since(reconcileStart)}
		mi.Status.LastAttemptedDuration = &duration
		mi.Status.LastAttemptedSourceDigest = digests.Source
		mi.Status.LastAttemptedConfigDigest = digests.Config
		mi.Status.LastAttemptedRenderDigest = digests.Render

		if reconciled {
			mi.Status.LastAppliedAt = &now
			mi.Status.LastAppliedSourceDigest = digests.Source
			mi.Status.LastAppliedVersion = appliedVersion(renderedVersion)
			mi.Status.LastAppliedModulePath = mi.Spec.Module.Path
			mi.Status.LastAppliedConfigDigest = digests.Config
			mi.Status.LastAppliedRenderDigest = digests.Render
			recordInputs(&mi.Status.LastAppliedInputs, renderedInputs, now)

			// The digest stays that of the rendered set: a restore leaves
			// expired Jobs out of newEntries, and the next no-op check
			// compares this digest with the next render.
			mi.Status.Inventory = nextInventory(mi.Status.Inventory, newEntries)
			mi.Status.Inventory.Digest = digests.Inventory
			// The apply and the prune succeeded: no object of the earlier
			// identity is left to judge. The only place that clears it.
			mi.Status.PreviousInstanceUUID = ""
			mi.Status.ApplyStartedAt = nil
			mi.Status.Tasks = tasks

			entry := status.NewSuccessEntry(reconcileAction, "complete", digests, int64(len(newEntries)))
			status.RecordHistory(&mi.Status, entry)
		} else if errMsg != "" {
			entry := status.NewFailureEntry(reconcileAction, errMsg, digests)
			status.RecordHistory(&mi.Status, entry)
		}
		// NoOp does not record history (per design doc).

		// Update failure counters based on phase outcomes.
		updateFailureCounters(&mi.Status, outcome, phases)

		// Set or clear NextRetryAt based on outcome.
		if retryAfter > 0 {
			retryTime := metav1.NewTime(time.Now().Add(retryAfter))
			mi.Status.NextRetryAt = &retryTime
		} else {
			mi.Status.NextRetryAt = nil
		}

		// Record reconcile metrics.
		recordReconcileMetrics(mi.Name, mi.Namespace, outcome, time.Since(reconcileStart), reconciled, len(newEntries))

		rememberVersion(ctx, params, &mi)
		if patchErr := patcher.Patch(ctx, &mi,
			patch.WithOwnedConditions{
				Conditions: []string{
					status.ReadyCondition,
					status.ReconcilingCondition,
					status.StalledCondition,
					status.ModuleResolvedCondition,
					status.DriftedCondition,
					status.HealthyCondition,
				},
			},
			patch.WithStatusObservedGeneration{},
		); patchErr != nil {
			log.Error(patchErr, "Failed to patch ModuleInstance status")
		}
	}()

	// The conditions as the last attempt left them.
	conditionsAtStart := slices.Clone(mi.Status.Conditions)
	forgetForeignModulePath(&mi.Status, conditionsAtStart)
	// Read before MarkReconciling resets Ready: a refusal that Ready already
	// carries is not reported by a second event.
	alreadyUnsettled := readyAlreadyStalledWith(mi.Status.Conditions, status.IdentityChangeUnsettledReason)
	// Read here for the same reason: the number of let-go objects the Ready
	// message stated decides whether this reconcile reports them by an event.
	adoptedAtStart := adoptedBefore(mi.Status.Conditions)

	// Mark reconciling at the start.
	status.MarkReconciling(&mi, "Progressing", "Reconciliation in progress")

	// Compute source and config digests early for no-op detection.
	// Source digest is derived from the module path + version (replaces Flux artifact digest).
	digests.Source = status.ModuleSourceDigest(mi.Spec.Module.Path, mi.Spec.Module.Version)
	digests.Config = status.ConfigDigest(mi.Spec.Values)

	// Phase 1: Synthesize, resolve, and render module from OCI registry, then
	// convert the rendered set for apply. One slot of the process-wide pool is
	// held until the conversion is done: the render result holds the JSON the
	// kernel made, and the conversion reads it and drops it from the result.
	var (
		renderResult *render.RenderResult
		converted    *convertedRender
		err          error
		convErr      *conversionError
	)
	// The render may outlive this reconcile when it times out, so it reads a
	// copy of its inputs: the deferred status patch rewrites mi.
	inputs := instanceInputsOf(&mi)
	convert := params.convertFn()
	if waitErr := params.RenderSlots.Run(ctx, renderKey("ModuleInstance", mi.Namespace, mi.Name), params.RenderTimeout, func(renderCtx context.Context) {
		renderResult, converted, err = renderAndConvertInstance(renderCtx, params.Renderer, convert, inputs)
	}); waitErr != nil {
		end := instanceWaitFailed(ctx, params, patcher, &mi, waitErr, handledAtStart, conditionsAtStart, requested)
		outcome, errMsg, retryAfter, skipCommit = end.outcome, end.errMsg, end.retryAfter, end.nothingAttempted
		return end.result, end.err
	}
	if err != nil && !errors.As(err, &convErr) {
		end := instanceRenderFailed(ctx, params, patcher, &mi, undo, conditionsAtStart, err)
		outcome, errMsg, retryAfter, skipCommit = end.outcome, end.errMsg, end.retryAfter, end.nothingAttempted
		return end.result, nil
	}

	status.MarkModuleResolved(&mi, status.ModuleRef(mi.Spec.Module.Path, mi.Spec.Module.Version))
	reportRenderDiagnostics(ctx, params.Warnings, params.EventRecorder, &mi, renderResult)

	if convErr != nil {
		status.MarkStalled(&mi, convErr.reason, "%s", convErr)
		outcome = FailedStalled
		errMsg = convErr.Error()
		retryAfter = StalledRecheckInterval
		return ctrl.Result{RequeueAfter: retryAfter}, nil
	}
	digests.Render = converted.digest
	digests.Inventory = inventoryDigestOf(converted.entries)
	renderedVersion = &renderResult.ModuleVersion
	key := renderedKey(digests.Source, digests.Config, renderResult, params.ControllerVersion, params.LibraryVersion)
	renderedInputs = &key

	// Phase 4: Plan actions — no-op detection, drift detection, compute stale set.
	//
	// The full rendered set was converted under the slot: the instance UUID
	// and the claim check below are read from it, and the apply list every
	// later phase uses is derived from it.
	resources := converted.resources

	// Decide what this render's identity means for the recorded ones. All
	// rendered resources carry the same UUID (stamped by the CUE catalog's
	// moduleLabels merge); reading the first non-empty one is sufficient.
	// Nothing is written here: the apply path stores a changed identity
	// before its first write, and a NoOp fills an empty field.
	renderedUUID := extractInstanceUUID(resources)
	identities := planIdentities(mi.Status.InstanceUUID, mi.Status.PreviousInstanceUUID, renderedUUID, false)

	// Persist the contracts this instance's components demand (enhancement
	// 0015), as the kernel's render reported them. Written here
	// rather than in the success path because the demand is a fact about
	// the render, not about the apply: a regenerated platform re-enqueues
	// every instance, and the render that follows is frequently a no-op for
	// apply while being the only evidence that the demand moved. The no-op
	// branch of the deferred patch commits it along with everything else on
	// Status.
	//
	// Every path that returns before this point leaves the previous value,
	// which over-reports demand and so blocks a claim deletion that could
	// have proceeded. That is the direction a guard should fail in.
	recordedDemand := mi.Status.RequiredContracts
	mi.Status.RequiredContracts = renderResult.RequiredContracts

	// A third identity while an earlier change is not settled is refused
	// before anything is applied or pruned: the one earlier identity the
	// status keeps could not cover the objects of both earlier ones.
	if identities.Refused {
		msg := refuseIdentityChange(params.EventRecorder, &mi, alreadyUnsettled,
			status.ModulePaths{Applied: mi.Status.LastAppliedModulePath, Rendered: mi.Spec.Module.Path},
			mi.Status.InstanceUUID, mi.Status.PreviousInstanceUUID, renderedUUID)
		outcome, errMsg, retryAfter = FailedStalled, msg, StalledRecheckInterval
		return ctrl.Result{RequeueAfter: retryAfter}, nil
	}

	// Phase 4a: judge a rendered TransformerRegistration before anything
	// reaches the cluster (enhancement 0015). A provider upgrade whose claim
	// would be refused while instances depend on the provider, or that drops a
	// contract they demand, is held back whole: the software, the stored claim
	// and the catalog stay together. So does one that cannot be judged now.
	//
	// The return sits before drift detection, restore, the stored identity,
	// apply and prune: nothing is written except status, and the inventory,
	// the digests and both identities keep their values. Nothing is restored
	// while the hold stands, because this render is not asserted and the one
	// that was applied is not at hand.
	//
	// Transient, not stalled: the hold clears when the dependents, the
	// platform or the registry change, with no action on this object, and no
	// watch reports all of those. The bounded backoff re-decides it.
	if decision := checkClaims(ctx, params, &mi, renderResult.RequiredContracts, resources); decision.Outcome != providerclaim.Proceed {
		if decision.Outcome != providerclaim.Undecided {
			phases.applyRan, phases.applyFailed = true, true
		}
		mi.Status.RequiredContracts = heldDemand(recordedDemand, renderResult.RequiredContracts)
		errMsg = holdUpgrade(ctx, params.EventRecorder, &mi, decision)
		outcome = FailedTransient
		retryAfter = ComputeBackoff(reconcileFailureCount(mi.Status.FailureCounters) + 1)
		return ctrl.Result{RequeueAfter: retryAfter}, nil
	}

	lastApplied := status.DigestSet{
		Source:    mi.Status.LastAppliedSourceDigest,
		Config:    mi.Status.LastAppliedConfigDigest,
		Render:    mi.Status.LastAppliedRenderDigest,
		Inventory: inventoryDigest(mi.Status.Inventory),
	}

	// An identity change that is not settled is never a NoOp, and neither is a
	// reconcile after an apply that did not succeed.
	isNoOp := lastApplyOfInstance(&mi.Status).keepsNoOp(identities.keepsNoOp(status.IsNoOp(digests, lastApplied)))

	// Drift detection runs on every reconcile, including no-ops.
	// Uses SSA dry-run to compare desired state against live cluster state.
	//
	// The dry-run is sent by the client that applies: the impersonated
	// ServiceAccount when one is effective, the controller's own otherwise.
	// It is built once, here, and the health reads of a NoOp, the apply and
	// the prune below reuse it. A client that cannot be built is reported by
	// drift detection and does not end the reconcile: with unchanged digests
	// there is nothing to apply. The apply phase stalls on the same error.
	applyRM, applyClient, impErr := buildApplyClient(ctx, params, &mi)
	effectiveSA, _ := resolveEffectiveSA(mi.Spec.ServiceAccountName, params.DefaultServiceAccount)

	// The watches open before the objects are read, so no edit falls between.
	undo.watch(ctx, impErr, identities.InstanceUUID, resources)

	// Phase 4b: the apply guard (enhancement 0012). Every object of the apply list
	// is read once, live and as the identity that applies, and judged by the
	// library's apply verdict with the instance's identity: the render's, or
	// the recorded one. Never the earlier identity of an unsettled change,
	// which another record can render, and never the list the prune judges
	// with. It runs before drift detection, which reuses its reads, and
	// before the first write.
	//
	// Without the client that applies there is no reader, so no guard runs:
	// drift detection reports the error and the apply phase stalls on it.
	guard := guardApply(ctx, impErr, appliedReader(effectiveSA, applyClient, params.APIReader, params.Client),
		resources, inventoryEntries(mi.Status.Inventory), identities.InstanceUUID, adoptedAtStart,
		lastApplyOfInstance(&mi.Status).unfinished(),
		recordedIdentities(mi.Status.InstanceUUID, mi.Status.PreviousInstanceUUID))
	undo.saw(guard.unmanaged)
	// A reconcile whose guard failed writes nothing. With changed digests,
	// or with no identity to ask with, it fails as a failed apply. With
	// unchanged digests the failed read is reported as a failed drift check
	// below, and nothing is restored, taken in or let go.
	if guard.failsApply(isNoOp) {
		phases.applyRan, phases.applyFailed = true, true
		outcome, errMsg = reportApplyFailure(params.EventRecorder, &mi, guard.err, effectiveSA)
		retryAfter = retryIntervalFor(outcome, reconcileFailureCount(mi.Status.FailureCounters))
		return ctrl.Result{RequeueAfter: retryAfter}, nil
	}

	// What the verdict allows is the apply list from here on. An object it
	// lets go (adopted by another instance) is in no list: not applied, not
	// compared, not restored. An object that is taken in (it exists outside
	// the inventory) is applied by this reconcile, so it is left out of the
	// dry-run diff: the difference is about to be closed and is not drift.
	applyList := guard.allowed
	adopted = guard.adopted

	phases.driftRan = true
	var missing []*unstructured.Unstructured
	var unchangeable []*unstructured.Unstructured
	// An app that is not taken over yet is compared as a whole, also with Undo:
	// what follows is an apply of the whole render, or none.
	var driftErr error
	undo.notTakenOver = guard.notTakenOver
	missing, unchangeable, driftErr = undo.detectDrift(ctx, guard.comparesEach(isNoOp), applyRM, impErr, guard.err,
		withoutObjects(applyList, guard.takenIn))
	phases.driftFailed = driftErr != nil
	// A Job that cannot take the render is left as it is, so its managed-by
	// label asks for no apply.
	guard.otherRuntime = withoutObjects(guard.otherRuntime, unchangeable)

	// The same dry-run names the rendered objects the cluster lacks. With
	// unchanged digests they, and the objects taken in, are the only thing
	// to do: restoring applies them and nothing else, so an object that
	// exists and is in the inventory is never rewritten and the drift just
	// computed stays reported, not corrected (ADR-012, ADR-019).
	//
	// A missing Job with a TTL is not restored: it counts as finished, and
	// it leaves the inventory so that no health judgement reads it as
	// Missing.
	//
	// One more case with unchanged digests writes: an object of the inventory
	// whose managed-by label still names another OPM runtime. Then the whole
	// list is applied, once, because the apply makes the label right.
	// A NoOp says the cluster holds the render. A reader that is refused
	// cannot say it: Ready turns False once the refusal is confirmed. Nor can
	// an app be Ready that the controller was given and may not change.
	if end, refused := endRefusedCheck(params.EventRecorder, &mi, isNoOp, guard, driftErr, identities, conditionsAtStart, effectiveSA); refused {
		// Health says at once what cannot be read.
		applyHealth(&mi, judgeHealthAs(ctx, params, &mi, applyClient, impErr, inventoryEntries(mi.Status.Inventory)))
		outcome, errMsg, retryAfter = end.outcome, end.errMsg, end.retryAfter
		return ctrl.Result{RequeueAfter: retryAfter}, nil
	}
	renderedInputs = guard.provenInputs(renderedInputs, driftErr)

	digestsUnchanged := isNoOp
	// With unchanged digests every missing Job with a TTL has finished. An
	// apply asks the record of each one (spentTasks).
	expired := append(finishedJobs(isNoOp, missing, guard.missing, converted, &mi), undo.finished...)
	applyList, isNoOp, restoring := planRestore(ctx, isNoOp, guard.updatesManagedBy(phases.driftFailed), missing, guard.takenIn, applyList)

	// A refusal of the verdict refuses the whole reconcile, before the
	// identity is stored and before any write (enhancement 0012): nothing is
	// applied and nothing is pruned, so the cluster never holds half of a
	// render and the retry judges the same state again. Not stalled: the
	// remedy is on another object and no watch reports it, so the bounded
	// backoff finds it. The inventory, the digests and both identities keep
	// their values.
	if refusing := refusedToWrite(guard.refused, digestsUnchanged); len(refusing) > 0 {
		phases.applyRan, phases.applyFailed = true, true
		errMsg = refuseApply(ctx, params.Client, params.EventRecorder, &mi, refusing)
		outcome = FailedTransient
		retryAfter = ComputeBackoff(reconcileFailureCount(mi.Status.FailureCounters) + 1)
		return ctrl.Result{RequeueAfter: retryAfter}, nil
	}
	letGo := guard.letGo

	// Apply and prune use the identity built for drift detection above. An
	// identity that could not be built stalls here, where it is needed. With
	// unchanged digests nothing needs it, but an instance whose
	// ServiceAccount does not exist is not Ready either way. Only that typed
	// answer counts then: a read that failed says nothing about it.
	if stallsOnIdentity(impErr, isNoOp, effectiveSA) {
		outcome, errMsg = stallOnIdentity(ctx, params, &mi, applyClient, impErr, isNoOp)
		retryAfter = StalledRecheckInterval
		return ctrl.Result{RequeueAfter: retryAfter}, nil
	}

	// The render may have waited for its slot for minutes. When the namespace
	// was suspended meanwhile, or cannot be read, no edit is put back, nothing
	// is written and nothing of this attempt is recorded.
	if ends, err := suspendedMeanwhile(ctx, params, &mi, reconcileStart); ends {
		skipCommit = true
		return ctrl.Result{}, err
	}

	// An apply of the whole render puts everything back itself.
	undo.putBack(ctx, isNoOp, restoring, applyRM, applyClient, converted)

	if isNoOp {
		log.Info("No changes detected, skipping apply")
		reportUnknownFields(params.EventRecorder, &mi, guard.unmanaged)
		params.EventRecorder.Eventf(&mi, nil, corev1.EventTypeNormal, status.NoOpReason, "Reconcile", "No changes detected")
		outcome = NoOp
		identities.fillEmpty(&mi.Status.InstanceUUID)
		mi.Status.Tasks = recordTasks(mi.Status.Tasks, converted.tasks, judgedObjects(letGo))
		forgetExpiredJobs(ctx, mi.Status.Inventory, expired)
		forgetLetGo(ctx, &mi, judgedObjects(letGo))
		reportAdoptedElsewhere(ctx, params.Client, params.EventRecorder, &mi, letGo, adoptedAtStart)
		// Judged before the deferred NoOp commit, which patches it.
		v := judgeHealthAs(ctx, params, &mi, applyClient, impErr, inventoryEntries(mi.Status.Inventory))
		applyHealth(&mi, v)
		params.Undo.sawCompleted(client.ObjectKeyFromObject(&mi), v.completed)
		undo.keep(keyDigest(renderedInputs), converted)
		return ctrl.Result{RequeueAfter: undo.requeue(
			instanceRequeue(healthRequeue(v, undo.followedSince(mi.Status.LastAppliedAt), time.Now()), intervalOf(params, &mi)))}, nil
	}

	previousEntries := inventoryEntries(mi.Status.Inventory)
	staleSet := staleEntries(previousEntries, converted.entries)

	// Read through the identity that applies, after a failed apply or prune.
	reader := appliedReader(effectiveSA, applyClient, params.APIReader, params.Client)

	// Phase 5: Apply resources.
	phases.applyRan = true
	// A restore writes only what the last successful render holds, so it
	// leaves no mix of two renders behind: it records its objects and no
	// unfinished apply.
	applyList = withoutObjects(applyList, expired)
	record := func() bool {
		written := withoutEntries(withoutEntries(converted.entries, expired), judgedObjects(letGo))
		// A taken-in object is left out: were it listed, a failed apply
		// would leave the next one free to delete and create it again.
		written = withoutEntries(written, guard.takenIn)
		return recordApply(&mi.Status.Inventory, &mi.Status.ApplyStartedAt, written, !restoring)
	}
	judged := &applyContext{
		reader: reader, client: applyClient, recorder: params.EventRecorder, obj: &mi,
		render:     converted.resources,
		identities: append([]string{identities.InstanceUUID}, identities.Prune...),
		inventory:  previousEntries, takenIn: guard.takenIn,
		rendered: converted.tasks, recorded: mi.Status.Tasks,
		sameRender: converted.digest == mi.Status.LastAppliedRenderDigest,
		ownsIdentity: func(ctx context.Context) error {
			return checkIdentity(ctx, managerReader(params.APIReader, params.Client), instanceRecord(&mi), identities.InstanceUUID)
		},
	}
	applyResult, err := applyInstance(ctx, patcher, &mi, identities, record, managerReader(params.APIReader, params.Client), judged, applyRM, applyList,
		apply.ApplyOptions{Force: forcesConflicts(mi.Spec.Rollout), DeleteData: mi.Spec.DataPolicy.DeletesClaims(), TakenIn: guard.pins})
	if err != nil {
		phases.applyFailed = true
		outcome, errMsg = endFailedApply(params.EventRecorder, &mi, err, effectiveSA, conditionsAtStart, func() {
			mi.Status.Tasks = appliedTasks(mi.Status.Tasks, converted.tasks, judged.heldTasks(ctx, applyRM, applyList))
			dropAbsent(ctx, recordedApplyReader(mi.Status.ApplyStartedAt, reader), params.Client.RESTMapper(),
				&mi.Status.Inventory, previousEntries, identities.Prune)
		})
		retryAfter = retryIntervalFor(outcome, reconcileFailureCount(mi.Status.FailureCounters))
		return ctrl.Result{RequeueAfter: retryAfter}, nil
	}

	params.EventRecorder.Eventf(&mi, nil, corev1.EventTypeNormal, status.AppliedReason, "Apply", "%s", appliedNote(applyResult))
	undo.applied(applyResult)

	log.Info("Applied resources",
		"created", applyResult.Created, "updated", applyResult.Updated, "unchanged", applyResult.Unchanged)

	// Record apply metrics.
	opmmetrics.RecordApply(mi.Name, mi.Namespace, applyResult.Created, applyResult.Updated, applyResult.Unchanged)

	// A successful apply of the rendered set resolves any drift. A restore
	// applied only what was missing, so what drift detection found stands.
	clearDriftAfterApply(&mi, restoring)
	tasks = recordTasks(mi.Status.Tasks, converted.tasks, judgedObjects(letGo))

	// Only an apply with unchanged digests has expired Jobs: it records the
	// rendered inventory without them. An object another instance adopted is
	// in no inventory this instance records (enhancement 0012); it stays in
	// the cluster.
	newEntries = withoutEntries(withoutEntries(converted.entries, expired), judgedObjects(letGo))

	// Phase 6: Prune stale resources, if pruneRule says so and the apply succeeded.
	phases.pruneRan = true
	var pruneDeleted int
	outcome, reconciled, pruneDeleted, err = pruneStaleResources(ctx, params, &mi, applyClient,
		identities.Prune, staleSet, effectiveSA)
	if retry, msg, failed := pruneFailure(err, reconciled, reconcileFailureCount(mi.Status.FailureCounters)); failed {
		phases.pruneFailed = true
		dropAbsent(ctx, recordedApplyReader(mi.Status.ApplyStartedAt, reader), params.Client.RESTMapper(),
			&mi.Status.Inventory, previousEntries, identities.Prune)
		errMsg, retryAfter = msg, retry
		return ctrl.Result{RequeueAfter: retryAfter}, nil
	}

	// Record prune metrics.
	opmmetrics.RecordPrune(mi.Name, mi.Namespace, pruneDeleted)

	// Phase 7: Commit status (handled by deferred function).
	shared := sharedNote(ctx, params.Client, instanceRecord(&mi))
	status.MarkReady(&mi, "%s", status.ReadyMessage(readySucceeded+shared, adopted))
	params.EventRecorder.Eventf(&mi, nil, corev1.EventTypeNormal, status.ReconciliationSucceededReason, "Reconcile", readySucceeded)
	reportAdoptedElsewhere(ctx, params.Client, params.EventRecorder, &mi, letGo, adoptedAtStart)
	log.Info("Reconciliation complete", "outcome", outcome.String())

	// Judge health after the apply and prune returned, through the identity
	// that applied. The deferred commit is about to write lastAppliedAt as
	// now, so the health requeue counts from now: it is the floor.
	v := judgeHealth(ctx, reader, newEntries)
	applyHealth(&mi, v)
	undo.keep(keyDigest(renderedInputs), converted)
	now := metav1.Now()
	return ctrl.Result{RequeueAfter: undo.requeue(
		instanceRequeue(healthRequeue(v, &now, now.Time), intervalOf(params, &mi)))}, nil
}

// endRefusedCheck ends a reconcile that would write nothing and was refused by
// the API server, and reports whether it was.
func endRefusedCheck(
	recorder events.EventRecorder, mi *releasesv1alpha1.ModuleInstance, isNoOp bool, guard guardedApply, driftErr error,
	identities identityPlan, conditionsAtStart []metav1.Condition, effectiveSA string,
) (phaseFail, bool) {
	if refused := refusedNoOp(isNoOp, guard.err); refused != nil {
		return endRefusedNoOp(recorder, mi, identities, conditionsAtStart, effectiveSA, refused), true
	}
	if !isNoOp || driftErr == nil {
		return phaseFail{}, false
	}
	before := apimeta.FindStatusCondition(conditionsAtStart, status.ReadyCondition)
	reported := before != nil && before.Reason == status.NotTakenOverReason
	switch {
	case guard.notTakenOver && apply.RefusedForGood(driftErr):
		msg := notTakenOverNote(driftErr)
		if !reported {
			recorder.Eventf(mi, nil, corev1.EventTypeWarning, status.NotTakenOverReason, "Reconcile", "%s", msg)
		}
		return endNotTakenOver(mi, msg, msg), true
	case reported && (guard.notTakenOver || guard.err != nil):
		// A failure that can pass took nothing over, so what was reported stays.
		return endNotTakenOver(mi, before.Message, driftErr.Error()), true
	default:
		return phaseFail{}, false
	}
}

// refusedNoOp returns the guard's error when a reconcile that writes nothing
// was refused the read of its own objects, and nil otherwise.
func refusedNoOp(isNoOp bool, guardErr error) error {
	if isNoOp && isForbidden(guardErr) {
		return guardErr
	}
	return nil
}

// endRefusedNoOp ends a NoOp whose reads were refused. Until the refusal is
// confirmed the status stays and the reconcile asks again soon
// (forbiddenConfirmAfter); then Ready turns False.
func endRefusedNoOp(
	recorder events.EventRecorder,
	mi *releasesv1alpha1.ModuleInstance,
	identities identityPlan,
	conditionsAtStart []metav1.Condition,
	effectiveSA string,
	refused error,
) phaseFail {
	if !forbiddenConfirmed(conditionsAtStart, time.Now()) {
		identities.fillEmpty(&mi.Status.InstanceUUID)
		return phaseFail{outcome: NoOp, retryAfter: forbiddenConfirmAfter}
	}
	reason := status.ApplyFailedReason
	if effectiveSA != "" {
		reason = status.ImpersonationFailedReason
	}
	msg := unreadableNote(effectiveSA, refused)
	recorder.Eventf(mi, nil, corev1.EventTypeWarning, reason, "Reconcile", "%s", msg)
	status.MarkNotReady(mi, reason, "%s", msg)
	retry := retryIntervalFor(FailedTransient, reconcileFailureCount(mi.Status.FailureCounters))
	return phaseFail{outcome: FailedTransient, errMsg: msg, retryAfter: retry}
}

// endNotTakenOver ends the reconcile of an app that the cli gave to the
// controller and that the controller could not take over. It is not stalled:
// nothing reports a right that is given later.
func endNotTakenOver(mi *releasesv1alpha1.ModuleInstance, msg, errMsg string) phaseFail {
	status.MarkNotReady(mi, status.NotTakenOverReason, "%s", msg)
	retry := retryIntervalFor(FailedTransient, reconcileFailureCount(mi.Status.FailureCounters))
	return phaseFail{outcome: FailedTransient, errMsg: errMsg, retryAfter: retry}
}

// waitEnd is how a reconcile ends when the render slots gave it no render.
type waitEnd struct {
	phaseFail
	nothingAttempted bool
	result           ctrl.Result
	err              error
}

// instanceWaitFailed records a render that did not finish in time. For every
// other error of the render slots no render ran, so nothing is committed or
// classified (renderNotStarted). It reads nothing the render writes: a render
// that timed out may still be writing it.
func instanceWaitFailed(
	ctx context.Context,
	params *ModuleInstanceParams,
	patcher *patch.SerialPatcher,
	mi *releasesv1alpha1.ModuleInstance,
	waitErr error,
	handledAtStart string,
	conditionsAtStart []metav1.Condition,
	requested bool,
) waitEnd {
	msg, ok := renderTimeoutMessage(waitErr, params.RenderTimeout)
	if !ok {
		mi.Status.LastHandledReconcileAt = handledAtStart
		res, err := renderNotStarted(ctx, func() error { return patchDeletionStatus(ctx, patcher, mi) }, mi,
			conditionsAtStart, mi.Status.ObservedGeneration, requested, waitErr)
		return waitEnd{nothingAttempted: true, result: res, err: err}
	}
	logf.FromContext(ctx).Info("Render timed out", "timeout", params.RenderTimeout.String(), "reason", waitErr.Error())
	params.EventRecorder.Eventf(mi, nil, corev1.EventTypeWarning, status.RenderTimedOutReason, "Render", "%s", msg)
	status.MarkRenderTimedOut(mi, "%s", msg)
	status.MarkModuleUnresolved(mi, status.RenderTimedOutReason,
		status.ModuleRef(mi.Spec.Module.Path, mi.Spec.Module.Version))
	retry := retryIntervalFor(FailedTransient, reconcileFailureCount(mi.Status.FailureCounters))
	return waitEnd{phaseFail: phaseFail{outcome: FailedTransient, errMsg: msg, retryAfter: retry}, result: ctrl.Result{RequeueAfter: retry}}
}

// instanceRenderFailed records a render that returned an error. A render that
// only an undo needs leaves the status as it is (undoRun.renderFailed).
//
// PlatformNotReady is a transient blocked-on-dependency state (the platform
// store holds no generated platform module yet), so it must retry on the fast
// exponential backoff like other transient failures, not the 30-minute stalled
// recheck. The Platform watch normally re-enqueues promptly when the platform
// is generated, but that edge is missed when the controller restarts into an
// already-Ready Platform (the regeneration emits no status event), leaving the
// bounded backoff as the real recovery path. A registry fetch failure the
// library typed, in any phase of the render, joins it on the bounded backoff:
// nothing else re-triggers the instance, and the registry may answer a minute
// later. Stalled render/resolution errors, an acquisition failure the library
// did not classify among them, keep the long recheck.
func instanceRenderFailed(
	ctx context.Context,
	params *ModuleInstanceParams,
	patcher *patch.SerialPatcher,
	mi *releasesv1alpha1.ModuleInstance,
	undo *undoRun,
	conditionsAtStart []metav1.Condition,
	err error,
) waitEnd {
	failed := err
	err = explainRender(ctx, params.Client, err)
	later := &heldEvents{to: params.EventRecorder}
	outcome, errMsg := classifyRenderError(mi, later, err)
	if res, done := undo.renderFailed(ctx, patcher, slices.Clone(conditionsAtStart), failed); done {
		return waitEnd{nothingAttempted: true, result: res}
	}
	later.release()
	retry := renderRetry(outcome, mi, err, params.AwaitPlatform)
	return waitEnd{phaseFail: phaseFail{outcome: outcome, errMsg: errMsg, retryAfter: retry}, result: ctrl.Result{RequeueAfter: retry}}
}

// finishedJobs returns the missing Jobs this reconcile must not create again:
// with unchanged digests every one with a TTL (expiredJobs, of what drift
// detection found missing), and for an apply the ones whose record says so
// (spentTasks, of what the guard found missing).
func finishedJobs(
	isNoOp bool,
	drifted, unread []*unstructured.Unstructured,
	converted *convertedRender,
	mi *releasesv1alpha1.ModuleInstance,
) []*unstructured.Unstructured {
	if isNoOp {
		return expiredJobs(isNoOp, drifted)
	}
	return spentTasks(unread, converted.tasks, mi.Status.Tasks, converted.digest == mi.Status.LastAppliedRenderDigest)
}

// forcesConflicts reports whether rollout asks for a forced recreate
// (spec.rollout.forceConflicts).
func forcesConflicts(rollout *releasesv1alpha1.RolloutSpec) bool {
	return rollout != nil && rollout.ForceConflicts
}

// pruneFailure classifies how the prune phase ended. A prune error is
// transient and retried on the backoff, with its message for the history; a
// prune that was stalled (it marked the instance itself) waits for the long
// recheck. It reports false when the prune succeeded.
func pruneFailure(err error, reconciled bool, failures int64) (retryAfter time.Duration, msg string, failed bool) {
	switch {
	case err != nil:
		return ComputeBackoff(failures + 1), err.Error(), true
	case !reconciled:
		return StalledRecheckInterval, "", true
	}
	return 0, "", false
}

// judgeInstanceHealth judges entries through the reader of the identity that
// applies mi: the impersonated client when an effective ServiceAccount is
// set, the manager's uncached reader otherwise. A reader that cannot be built
// gives HealthUnknown with the error.
func judgeInstanceHealth(
	ctx context.Context,
	params *ModuleInstanceParams,
	mi *releasesv1alpha1.ModuleInstance,
	entries []releasesv1alpha1.InventoryEntry,
) healthVerdict {
	_, impClient, err := buildApplyClient(ctx, params, mi)
	return judgeHealthAs(ctx, params, mi, impClient, err, entries)
}

// judgeHealthAs judges entries through an apply client that buildApplyClient
// already returned for mi, with the error it returned. The reader is the one
// of the identity that applies: that client when a ServiceAccount is
// effective, the manager's uncached reader otherwise.
func judgeHealthAs(
	ctx context.Context,
	params *ModuleInstanceParams,
	mi *releasesv1alpha1.ModuleInstance,
	applyClient client.Client,
	buildErr error,
	entries []releasesv1alpha1.InventoryEntry,
) healthVerdict {
	if buildErr != nil {
		return unreadableVerdict(entries, buildErr)
	}
	effectiveSA, _ := resolveEffectiveSA(mi.Spec.ServiceAccountName, params.DefaultServiceAccount)
	return judgeHealth(ctx, appliedReader(effectiveSA, applyClient, params.APIReader, params.Client), entries)
}

// requeueJitter is the largest share of the instance reconcile interval that
// is added to it at random, so instances that reconciled in one burst (a
// controller start, a Platform change) do not come due together for ever.
const requeueJitter = 0.1

// instanceRequeue is a ModuleInstance's requeue after a reconcile that ended
// well: the sooner one of the health requeue, when health asks for one, and of
// interval with up to requeueJitter of it added. A zero or negative interval
// disables the periodic requeue. Nothing watches the objects an instance
// applied, unless it reports or undoes edits (ADR-023), so this requeue is what
// keeps Healthy and Drifted current and lets a deleted object be found
// (ADR-019).
func instanceRequeue(healthAfter, interval time.Duration) time.Duration {
	if interval <= 0 {
		return healthAfter
	}
	return sooner(healthAfter, wait.Jitter(interval, requeueJitter))
}

// intervalOf is how often the whole of mi is looked at: spec.interval, or else
// the interval of the controller, of which zero means never.
func intervalOf(params *ModuleInstanceParams, mi *releasesv1alpha1.ModuleInstance) time.Duration {
	if own := mi.Spec.Interval; own != nil && own.Duration > 0 {
		return own.Duration
	}
	return params.ReconcileInterval
}

// markApplyFailure records a failed apply on the instance and returns the
// outcome it should be reported as.
//
// A right that the impersonated identity lacks (isMissingRight) is an RBAC
// problem the tenant's ServiceAccount cannot retry its way out of, so it
// stalls and names impersonation; every other apply error is transient and
// retries, a refusal by a quota or an admission check included.
func markApplyFailure(mi *releasesv1alpha1.ModuleInstance, err error, effectiveSA string) Outcome {
	if effectiveSA != "" && isMissingRight(err) {
		status.MarkStalled(mi, status.ImpersonationFailedReason, "%s", err)
		return FailedStalled
	}
	status.MarkNotReady(mi, status.ApplyFailedReason, "%s", err)
	return FailedTransient
}

// reportApplyFailure records a failed apply on the instance, emits its
// Warning event, and returns the outcome and the message to report.
//
// An apply that kept a PersistentVolumeClaim is reported under its own reason
// and is transient, not stalled: deleting or changing the claim by hand
// resolves it without a change to this object, and no watch reports that.
// The backoff finds it.
func reportApplyFailure(
	recorder events.EventRecorder, mi *releasesv1alpha1.ModuleInstance, err error, effectiveSA string,
) (Outcome, string) {
	if note, duplicate := isDuplicateOwner(err); duplicate {
		recorder.Eventf(mi, nil, corev1.EventTypeWarning, status.DuplicateOwnerReason, "Apply", "%s", note)
		status.MarkNotReady(mi, status.DuplicateOwnerReason, "%s", note)
		return FailedTransient, note
	}
	if note, kept := claimConflictNote(err); kept {
		recorder.Eventf(mi, nil, corev1.EventTypeWarning, status.ClaimConflictReason, "Apply", "%s", note)
		status.MarkNotReady(mi, status.ClaimConflictReason, "%s", note)
		return FailedTransient, note
	}
	recorder.Eventf(mi, nil, corev1.EventTypeWarning, status.ApplyFailedReason, "Apply", "%s", err)
	return markApplyFailure(mi, err, effectiveSA), err.Error()
}

// endFailedApply records the failed apply of mi and returns the outcome and
// the message to report. record stores what of the apply reached the cluster.
// It does not run for a disk refusal, which comes before the first write: the
// records stay as they are.
func endFailedApply(
	recorder events.EventRecorder, mi *releasesv1alpha1.ModuleInstance, err error, effectiveSA string,
	before []metav1.Condition, record func(),
) (Outcome, string) {
	if refusal, ok := errors.AsType[*apply.DiskRefusalError](err); ok {
		return FailedTransient, reportDiskRefusal(recorder, mi, refusal, before)
	}
	record()
	return reportApplyFailure(recorder, mi, err, effectiveSA)
}

// forgetForeignModulePath drops status.lastAppliedModulePath when the last
// apply was not the controller's, so that no message advises to restore a path
// that is not the one of the recorded identity. The CLI records no path. Its
// apply shows as the acknowledgement of a CLI-managed instance in conditions,
// and, when no controller ran then, as a last applied render that is not the
// one of the newest success in the controller's history.
func forgetForeignModulePath(s *releasesv1alpha1.ModuleInstanceStatus, conds []metav1.Condition) {
	ready := apimeta.FindStatusCondition(conds, status.ReadyCondition)
	foreign := ready != nil && ready.Reason == status.ManagedExternallyReason
	// The newest success: a failure carries a message.
	succeeded := func(e releasesv1alpha1.HistoryEntry) bool { return e.Message == "" }
	if i := slices.IndexFunc(s.History, succeeded); i >= 0 {
		foreign = foreign || s.History[i].RenderDigest != s.LastAppliedRenderDigest
	}
	if foreign {
		s.LastAppliedModulePath = ""
	}
}

// claimConflictNote returns the message to report when err says that an
// apply kept a PersistentVolumeClaim a forced recreate would have deleted.
func claimConflictNote(err error) (string, bool) {
	conflict, ok := errors.AsType[*apply.ClaimConflictError](err)
	if !ok {
		return "", false
	}
	refusal := ""
	if conflict.Cause != nil {
		refusal = conflict.Cause.Error()
	}
	if conflict.Disowned {
		return status.ClaimDisownedNote(conflict.Namespace, conflict.Name), true
	}
	return status.ClaimConflictNote(conflict.Namespace, conflict.Name, conflict.Fields, refusal), true
}

// retryIntervalFor maps a failed outcome to the interval it should be retried
// on: a transient failure walks the bounded exponential backoff, a stalled one
// waits for the long safety recheck that guards against misclassification.
func retryIntervalFor(outcome Outcome, failures int64) time.Duration {
	if outcome == FailedTransient {
		return ComputeBackoff(failures + 1)
	}
	return StalledRecheckInterval
}

// phaseOutcomes tracks which phases ran and whether they failed,
// for deferred failure counter updates in Phase 7.
type phaseOutcomes struct {
	driftRan    bool
	driftFailed bool
	applyRan    bool
	applyFailed bool
	pruneRan    bool
	pruneFailed bool
}

// updateFailureCounters applies failure counter increments and resets
// based on which phases ran and the overall reconcile outcome.
func updateFailureCounters(
	mrStatus *releasesv1alpha1.ModuleInstanceStatus,
	outcome Outcome,
	phases phaseOutcomes,
) {
	counters := status.EnsureCounters(mrStatus)

	if phases.driftRan {
		if phases.driftFailed {
			status.IncrementCounter(counters, status.CounterDrift)
		} else {
			status.ResetCounter(counters, status.CounterDrift)
		}
	}

	if phases.applyRan {
		if phases.applyFailed {
			status.IncrementCounter(counters, status.CounterApply)
		} else {
			status.ResetCounter(counters, status.CounterApply)
		}
	}

	if phases.pruneRan {
		if phases.pruneFailed {
			status.IncrementCounter(counters, status.CounterPrune)
		} else {
			status.ResetCounter(counters, status.CounterPrune)
		}
	}

	switch outcome {
	case FailedTransient, FailedStalled:
		status.IncrementCounter(counters, status.CounterReconcile)
	case Applied, AppliedAndPruned, NoOp:
		status.ResetCounter(counters, status.CounterReconcile)
	}
}

// detectDrift runs SSA dry-run drift detection through rm, the resource
// manager of the identity that applies mi, and updates status accordingly.
// identityErr is the error of building that identity: when it is set no
// dry-run is sent, by any identity, and Drifted is Unknown with
// ImpersonationFailed. guardErr is the failed read of the apply guard, whose
// reads drift detection relies on: no dry-run is sent either. That read or a
// dry-run the API server refuses as Forbidden sets Drifted to Unknown with
// DriftCheckForbidden. All count as a failure. resources are the objects the
// guard allowed, without the ones this reconcile takes in.
// It returns the resources that do not exist on the cluster, and why drift
// detection failed, nil when it did not; a failure leaves the missing set
// unknown, so it returns none.
// On drift: sets Drifted=True. On no drift: clears Drifted condition.
// With notTakenOver the label of the cli is no drift, and a refusal that stays
// clears what Drifted said before, when nothing else differs.
// Counter updates are deferred to Phase 7 based on the returned error.
// Drift detection failure is non-blocking.
func detectDrift(
	ctx context.Context,
	rm *fluxssa.ResourceManager,
	identityErr, guardErr error,
	obj conditions.Setter,
	resources []*unstructured.Unstructured,
	notTakenOver bool,
) (missing, unchangeable []*unstructured.Unstructured, failed error) {
	log := logf.FromContext(ctx)
	if identityErr != nil {
		log.Error(identityErr, "Drift detection did not run, the identity that applies could not be built")
		status.MarkDriftUnknown(obj, status.ImpersonationFailedReason, "drift detection did not run: %s", identityErr)
		return nil, nil, identityErr
	}
	if guardErr != nil {
		log.Error(guardErr, "Drift detection did not run, an object could not be read")
		if isForbidden(guardErr) {
			status.MarkDriftUnknown(obj, status.DriftCheckForbiddenReason, "%s", guardErr)
		}
		return nil, nil, guardErr
	}
	driftResult, err := apply.DetectDrift(ctx, rm, resources)
	if driftResult != nil && notTakenOver {
		driftResult.LeaveOutHandover()
	}
	if err != nil {
		log.Error(err, "Drift detection failed, continuing reconcile")
		if driftResult != nil && driftResult.Drifted {
			status.MarkDrifted(obj, driftResult.Names())
		} else if isForbidden(err) {
			status.MarkDriftUnknown(obj, status.DriftCheckForbiddenReason, "%s", err)
		} else if notTakenOver && apply.RefusedForGood(err) {
			status.ClearDrifted(obj)
		}
		return nil, nil, err
	}
	if driftResult.Drifted {
		log.Info("Drift detected", "driftedResources", len(driftResult.Resources))
		status.MarkDrifted(obj, driftResult.Names())
	} else {
		status.ClearDrifted(obj)
	}
	return driftResult.Missing, driftResult.Unchangeable, nil
}

// planRestore turns a reconcile with unchanged digests into a restore when
// rendered resources are missing from the cluster or are taken in (they
// exist outside the inventory and the apply verdict allows them). It returns
// the list to apply, whether the reconcile is still a no-op, and whether it
// restores: a restore applies the restorable missing resources
// (apply.Restorable) and the taken-in ones, and nothing else. A reconcile
// that was not a no-op, or that has neither, is returned as it came.
//
// With updateManagedBy (guardedApply.updatesManagedBy) it is no restore but
// an apply of the whole list, so that the managed-by label names the
// controller. Only the expired Jobs (apply.Expired) are left out: the digests
// are unchanged, so they finished and must not run again.
func planRestore(
	ctx context.Context,
	isNoOp, updateManagedBy bool,
	missing, takenIn, applyList []*unstructured.Unstructured,
) (toApply []*unstructured.Unstructured, noOp, restoring bool) {
	if !isNoOp {
		return applyList, false, false
	}
	if updateManagedBy {
		logf.FromContext(ctx).Info("Applying the rendered resources to update the managed-by label")
		return withoutObjects(applyList, apply.Expired(missing)), false, false
	}
	restorable := apply.Restorable(missing)
	if len(restorable) == 0 && len(takenIn) == 0 {
		return applyList, true, false
	}
	logf.FromContext(ctx).Info("Restoring missing resources and taking in adopted ones",
		"missing", len(restorable), "takenIn", len(takenIn))
	restore := make([]*unstructured.Unstructured, 0, len(restorable)+len(takenIn))
	restore = append(restore, restorable...)
	return append(restore, takenIn...), false, true
}

// expiredJobs returns the missing Jobs that count as finished
// (apply.Expired) on a reconcile with unchanged digests. With changed digests
// there are none: the apply creates every rendered object.
func expiredJobs(digestsUnchanged bool, missing []*unstructured.Unstructured) []*unstructured.Unstructured {
	if !digestsUnchanged {
		return nil
	}
	return apply.Expired(missing)
}

// withoutEntries returns entries without those that name one of objs, in
// order. It returns entries itself when objs is empty.
func withoutEntries(entries []releasesv1alpha1.InventoryEntry, objs []*unstructured.Unstructured) []releasesv1alpha1.InventoryEntry {
	if len(objs) == 0 {
		return entries
	}
	type key struct{ group, kind, namespace, name string }
	drop := make(map[key]struct{}, len(objs))
	for _, obj := range objs {
		e := entryOf(obj)
		drop[key{e.Group, e.Kind, e.Namespace, e.Name}] = struct{}{}
	}
	kept := make([]releasesv1alpha1.InventoryEntry, 0, len(entries))
	for _, e := range entries {
		if _, ok := drop[key{e.Group, e.Kind, e.Namespace, e.Name}]; !ok {
			kept = append(kept, e)
		}
	}
	return kept
}

// forgetExpiredJobs removes the expired Jobs from the entries of an
// inventory on a NoOp, so that no later health judgement reads them as
// Missing. The digest and the revision stay: the digest is that of the
// rendered set, which the next no-op check compares with the next render, and
// nothing was applied.
func forgetExpiredJobs(ctx context.Context, inv *releasesv1alpha1.Inventory, expired []*unstructured.Unstructured) {
	if inv == nil {
		return
	}
	kept := withoutEntries(inv.Entries, expired)
	if len(kept) == len(inv.Entries) {
		return
	}
	logf.FromContext(ctx).Info("Removing finished Jobs from the inventory", "jobs", len(inv.Entries)-len(kept))
	inv.Entries = kept
	inv.Count = int64(len(kept))
}

// forgetLetGo removes from the entries of mi's inventory, on a NoOp, the
// objects the apply verdict let go: another instance adopted them, so this
// instance no longer holds them (enhancement 0012). They stay in the cluster. The
// digest and the revision stay, as in forgetExpiredJobs.
func forgetLetGo(ctx context.Context, mi *releasesv1alpha1.ModuleInstance, letGo []*unstructured.Unstructured) {
	inv := mi.Status.Inventory
	if inv == nil {
		return
	}
	kept := withoutEntries(inv.Entries, letGo)
	if len(kept) == len(inv.Entries) {
		return
	}
	logf.FromContext(ctx).Info("Removing objects adopted by another instance from the inventory",
		"objects", len(inv.Entries)-len(kept))
	inv.Entries = kept
	inv.Count = int64(len(kept))
}

// driftFailureCount returns the current drift failure count, or 0 if counters are nil.
func driftFailureCount(counters *releasesv1alpha1.FailureCounters) int64 {
	if counters == nil {
		return 0
	}
	return counters.Drift
}

// clearDriftAfterApply clears the Drifted condition after a successful apply
// of the rendered set. A restore leaves it: the drifted resources were not
// applied.
func clearDriftAfterApply(mi *releasesv1alpha1.ModuleInstance, restoring bool) {
	if !restoring {
		status.ClearDrifted(mi)
	}
}

// reconcileFailureCount returns the current reconcile failure count, or 0 if counters are nil.
func reconcileFailureCount(counters *releasesv1alpha1.FailureCounters) int64 {
	if counters == nil {
		return 0
	}
	return counters.Reconcile
}

// nextInventory is the inventory recorded after a successful apply of
// entries: the revision after prev's (1 when there is none) and the digest of
// entries.
func nextInventory(prev *releasesv1alpha1.Inventory, entries []releasesv1alpha1.InventoryEntry) *releasesv1alpha1.Inventory {
	rev := int64(1)
	if prev != nil {
		rev = prev.Revision + 1
	}
	return &releasesv1alpha1.Inventory{
		Revision: rev,
		Digest:   inventoryDigestOf(entries),
		Count:    int64(len(entries)),
		Entries:  entries,
	}
}

// inventoryDigest returns the digest from the inventory, or empty string if nil.
func inventoryDigest(inv *releasesv1alpha1.Inventory) string {
	if inv == nil {
		return ""
	}
	return inv.Digest
}

// handleNotReconciled runs the two gates that keep the controller away from an
// instance, in order, and reports whether one of them handled it.
func handleNotReconciled(
	ctx context.Context,
	params *ModuleInstanceParams,
	mi *releasesv1alpha1.ModuleInstance,
) (bool, error) {
	// Owner-skip gate: CLI-owned instances are managed externally. The controller
	// stays entirely hands-off — no render, apply, prune, deletion cleanup, and
	// crucially no finalizer. The check sits before finalizer registration so
	// the controller never adds opmodel.dev/cleanup to a CLI-owned CR (its
	// deletion path would prune resources the CLI owns). Only an explicit
	// owner == cli skips; absent, empty, and controller all fall through to the
	// normal controller-managed path, except on the controller's own instance,
	// which is refused below.
	if mi.Spec.Owner == releasesv1alpha1.OwnerCLI {
		return true, handleCLIOwned(ctx, params, mi)
	}

	// The controller never reconciles the instance that deploys it, whatever its
	// owner says: install must be able to repair the controller without it.
	if signal, own := isOwnInstance(mi); own {
		return true, handleOwnInstance(ctx, params, mi, signal)
	}
	return false, nil
}

// handleCLIOwned implements the owner-skip gate for CLI-owned instances. The
// controller is hands-off: no render, apply, prune or deletion cleanup, and it
// adds no finalizer. A deleting instance can still carry the cleanup
// finalizer, from a time when the controller owned it (spec.owner is mutable).
// Nothing else would ever remove it, so the gate releases it, without pruning
// and without a status write: the objects belong to the CLI. A live instance
// keeps such a finalizer. On a live instance the gate records
// a single Ready=Unknown/ManagedExternally acknowledgement and nothing else: no
// observedGeneration (no reconcile happened) and no CLI-written status
// (inventory, lastApplied*, instanceUUID). It removes status.prune, which
// says what the controller does. The patcher snapshots the object
// before MarkManagedExternally mutates only the conditions, so CLI-written
// fields are identical in snapshot and current and are never patched. The
// static message makes the write idempotent across repeated wake-ups.
func handleCLIOwned(
	ctx context.Context,
	params *ModuleInstanceParams,
	mi *releasesv1alpha1.ModuleInstance,
) error {
	log := logf.FromContext(ctx)

	if !mi.DeletionTimestamp.IsZero() {
		params.Warnings.Forget(keyOf(mi))
		if !controllerutil.ContainsFinalizer(mi, FinalizerName) {
			return nil
		}
		log.Info("Releasing the cleanup finalizer from a deleting CLI-owned instance without pruning")
		if err := removeFinalizer(ctx, params.Client, mi); err != nil && !apierrors.IsNotFound(err) {
			return fmt.Errorf("removing finalizer: %w", err)
		}
		return nil
	}

	log.Info("ModuleInstance is managed externally by the CLI, skipping reconciliation")
	patcher := patch.NewSerialPatcher(mi, params.Client)
	status.MarkManagedExternally(mi)
	mi.Status.Prune = nil
	params.EventRecorder.Eventf(mi, nil, corev1.EventTypeNormal, status.ManagedExternallyReason, "Reconcile", "ModuleInstance is managed externally by the CLI")
	return patcher.Patch(ctx, mi,
		patch.WithOwnedConditions{
			Conditions: []string{
				status.ReadyCondition,
				status.ReconcilingCondition,
				status.StalledCondition,
				status.ModuleResolvedCondition,
				status.DriftedCondition,
				status.HealthyCondition,
				status.ProviderClaimAcceptedCondition,
			},
		},
	)
}

// handleOwnInstance refuses the controller's own instance when its owner is
// absent or controller. It never renders, applies or prunes, and it releases a
// cleanup finalizer an earlier controller release may have added, without
// pruning, so neither uninstall nor a reinstall of the controller waits on a
// finalizer only a running controller could clear. On a live instance it
// records Ready=False and Stalled=True (SelfManagementRefused) with the
// observed generation, so a client waiting on that generation reads a final
// verdict; it leaves inventory, digests, instanceUUID and history alone. No
// requeue: the refusal is re-evaluated when the instance changes.
func handleOwnInstance(
	ctx context.Context,
	params *ModuleInstanceParams,
	mi *releasesv1alpha1.ModuleInstance,
	signal string,
) error {
	log := logf.FromContext(ctx)

	if controllerutil.ContainsFinalizer(mi, FinalizerName) {
		log.Info("Releasing the cleanup finalizer from the controller's own instance without pruning")
		if err := removeFinalizer(ctx, params.Client, mi); err != nil {
			if apierrors.IsNotFound(err) {
				params.Warnings.Forget(keyOf(mi))
				return nil
			}
			return fmt.Errorf("removing finalizer: %w", err)
		}
	}

	if !mi.DeletionTimestamp.IsZero() {
		params.Warnings.Forget(keyOf(mi))
		return nil
	}

	msg := fmt.Sprintf("this ModuleInstance deploys the controller (%s); "+
		"the controller never applies or prunes its own instance. Set spec.owner to cli", signal)
	ready := apimeta.FindStatusCondition(mi.Status.Conditions, status.ReadyCondition)
	already := ready != nil && ready.Reason == status.SelfManagementRefusedReason &&
		mi.Status.ObservedGeneration == mi.Generation

	log.Info("Refusing to reconcile the controller's own instance", "signal", signal)
	patcher := patch.NewSerialPatcher(mi, params.Client)
	status.MarkSelfManagementRefused(mi, msg)
	mi.Status.ObservedGeneration = mi.Generation
	if !already {
		params.EventRecorder.Eventf(mi, nil, corev1.EventTypeWarning,
			status.SelfManagementRefusedReason, "Reconcile", "%s", msg)
	}
	return patcher.Patch(ctx, mi,
		patch.WithOwnedConditions{
			Conditions: []string{
				status.ReadyCondition,
				status.ReconcilingCondition,
				status.StalledCondition,
				status.ModuleResolvedCondition,
				status.DriftedCondition,
				status.HealthyCondition,
				status.ProviderClaimAcceptedCondition,
			},
		},
		patch.WithStatusObservedGeneration{},
	)
}

// suspensionOf says whether mi is suspended, and why.
func (p *ModuleInstanceParams) suspensionOf(ctx context.Context, mi *releasesv1alpha1.ModuleInstance) (Suspension, error) {
	return SuspensionOf(ctx, p.Client, managerReader(p.APIReader, p.Client), mi.Namespace, mi.Spec.Suspend)
}

// endsSuspended reports whether the reconcile ends here: because mi is
// suspended, which it records, or because that cannot be known, with the error.
// It records status.prune first, which a suspended instance reports too.
func endsSuspended(
	ctx context.Context,
	params *ModuleInstanceParams,
	patcher *patch.SerialPatcher,
	mi *releasesv1alpha1.ModuleInstance,
	reconcileStart time.Time,
) (bool, error) {
	suspension, err := params.suspensionOf(ctx, mi)
	if err != nil {
		return true, err
	}
	if err := params.pruneRule().record(ctx, params.EventRecorder, mi, mi.Spec.Prune, &mi.Status.Prune,
		func() error { return patcher.Patch(ctx, mi) }); err != nil {
		return true, err
	}
	if !suspension.Suspended {
		return false, nil
	}
	return true, handleSuspend(ctx, params, patcher, mi, suspension, reconcileStart)
}

// suspendedMeanwhile is the second look at the annotation of the namespace,
// right before the first write. It reports true when the annotation suspends
// now, and then marks the instance as a suspended one, or when the namespace
// cannot be read, with the error. The instance is read
// anew for that: this attempt has changed mi in memory, and its reconcile
// request has to stay pending.
func suspendedMeanwhile(
	ctx context.Context,
	params *ModuleInstanceParams,
	mi *releasesv1alpha1.ModuleInstance,
	reconcileStart time.Time,
) (bool, error) {
	suspension, err := params.suspensionOf(ctx, mi)
	if err != nil || !suspension.ByNamespace {
		return err != nil, err
	}
	var stored releasesv1alpha1.ModuleInstance
	if err := params.Client.Get(ctx, client.ObjectKeyFromObject(mi), &stored); err != nil {
		return true, client.IgnoreNotFound(err)
	}
	if !stored.DeletionTimestamp.IsZero() {
		// Its deletion has its own reconcile, which suspend does not hold.
		return true, nil
	}
	// Released again since the look above, it is not marked: the watch
	// reconciles it.
	_, err = endsSuspended(ctx, params, patch.NewSerialPatcher(&stored, params.Client), &stored, reconcileStart)
	return true, err
}

// handleSuspend records the suspended state for a controller-owned instance:
// Ready=False/Suspended (clearing Reconciling/Stalled), the observed generation,
// and the events of reportSuspension. It runs before the deferred status commit so the existing
// status fields (inventory, lastApplied*, history) are preserved untouched.
func handleSuspend(
	ctx context.Context,
	params *ModuleInstanceParams,
	patcher *patch.SerialPatcher,
	mi *releasesv1alpha1.ModuleInstance,
	suspension Suspension,
	reconcileStart time.Time,
) error {
	logf.FromContext(ctx).Info("Reconciliation is suspended", "cause", suspension.Message)
	// Before the acknowledgement of a CLI-managed time is overwritten.
	forgetForeignModulePath(&mi.Status, mi.Status.Conditions)
	reportSuspension(params.EventRecorder, mi, mi.Status.Conditions, suspension)
	status.MarkSuspended(mi, suspension.Message)
	mi.Status.ObservedGeneration = mi.Generation
	if patchErr := patcher.Patch(ctx, mi,
		patch.WithOwnedConditions{
			Conditions: []string{
				status.ReadyCondition,
				status.ReconcilingCondition,
				status.StalledCondition,
				status.ModuleResolvedCondition,
				status.DriftedCondition,
				status.HealthyCondition,
			},
		},
		patch.WithStatusObservedGeneration{},
	); patchErr != nil {
		return patchErr
	}
	opmmetrics.RecordDuration(mi.Name, mi.Namespace, time.Since(reconcileStart))
	return nil
}

// handleDeletion runs the deletion cleanup of a ModuleInstance: the one
// cleanup of both kinds, runDeletionCleanup, which documents every branch.
func handleDeletion(
	ctx context.Context,
	params *ModuleInstanceParams,
	mi *releasesv1alpha1.ModuleInstance,
) (ctrl.Result, error) {
	patcher := patch.NewSerialPatcher(mi, params.Client)
	// Asked again on each recheck, so that a no ends a deletion that waits.
	prune, unknown := params.pruneRule().beforeDelete(ctx, mi.Namespace, mi.Spec.Prune)
	if unknown == nil {
		if err := recordPrune(params.EventRecorder, mi, &mi.Status.Prune, prune,
			func() error { return patchDeletionStatus(ctx, patcher, mi) }); err != nil {
			return ctrl.Result{}, err
		}
	}
	var forget func(context.Context, client.Reader) ([]releasesv1alpha1.InventoryEntry, error)
	if mi.Status.ApplyStartedAt != nil {
		forget = func(ctx context.Context, reader client.Reader) ([]releasesv1alpha1.InventoryEntry, error) {
			entries := inventoryEntries(mi.Status.Inventory)
			dropAbsent(ctx, reader, params.Client.RESTMapper(), &mi.Status.Inventory, entries, nil)
			return inventoryEntries(mi.Status.Inventory), patchDeletionStatus(ctx, patcher, mi)
		}
	}
	leave := func(ctx context.Context, live client.Reader) ([]releasesv1alpha1.InventoryEntry, error) {
		entries := inventoryEntries(mi.Status.Inventory)
		kept, err := withoutShared(ctx, params.pruneRule(), managerReader(params.APIReader, params.Client), params.EventRecorder, mi,
			"Delete", live, recordedIdentities(mi.Status.InstanceUUID, mi.Status.PreviousInstanceUUID), entries)
		if err != nil || len(kept) == len(entries) {
			return entries, err
		}
		// Stored, so that no later recheck judges an entry that was left to
		// the other object.
		setEntries(&mi.Status.Inventory, mi.Status.Inventory.Revision, kept)
		return kept, patchDeletionStatus(ctx, patcher, mi)
	}
	return runDeletionCleanup(ctx, deletionEnv{
		client:                params.Client,
		apiReader:             params.APIReader,
		restConfig:            params.RestConfig,
		recorder:              params.EventRecorder,
		defaultServiceAccount: params.DefaultServiceAccount,
		wait:                  params.DeletionWait,
	}, deletionTarget{
		obj:            mi,
		kind:           "ModuleInstance",
		prune:          prune.Value,
		pruneUnknown:   unknown,
		deleteData:     mi.Spec.DataPolicy.DeletesClaims(),
		serviceAccount: mi.Spec.ServiceAccountName,
		entries:        inventoryEntries(mi.Status.Inventory),
		// An object that carries either recorded identity is the instance's
		// own. With none recorded the verdict is asked with no identity.
		identities: recordedIdentities(mi.Status.InstanceUUID, mi.Status.PreviousInstanceUUID),
		provides:   true,

		leaveShared:        leave,
		forgetNeverCreated: forget,

		clearInventory:  func() { mi.Status.Inventory = nil },
		patchStatus:     func(ctx context.Context) error { return patchDeletionStatus(ctx, patcher, mi) },
		removeFinalizer: func(ctx context.Context) error { return removeFinalizer(ctx, params.Client, mi) },
	})
}

// deletionSAMissingMessage formats the stall-condition message shown to
// operators when the impersonation ServiceAccount is missing on delete.
// Verbose by status-message standards — the goal is to replace "read the
// controller logs" with "read the status message".
func deletionSAMissingMessage(namespace, saName string) string {
	return fmt.Sprintf(
		"ServiceAccount %q not found; cannot prune owned resources during deletion. "+
			"Recovery options: "+
			"(1) Restore the ServiceAccount and its RBAC; "+
			"(2) Set spec.prune=false on this object to remove the finalizer and leave the resources; "+
			"(3) Add annotation %q=%q to this object to remove the finalizer and leave the resources "+
			"(operator is responsible for cleanup).",
		namespace+"/"+saName,
		releasesv1alpha1.AnnotationForceDeleteOrphan,
		"true",
	)
}

// readyAlreadyStalledWith reports whether Ready is already False with the
// given reason. Used to suppress duplicate events across requeues of the
// same stall condition.
func readyAlreadyStalledWith(conds []metav1.Condition, reason string) bool {
	ready := apimeta.FindStatusCondition(conds, status.ReadyCondition)
	return ready != nil && ready.Status == metav1.ConditionFalse && ready.Reason == reason
}

// patchDeletionStatus commits the deletion-path status transitions (owned
// conditions + non-condition status fields like cleared inventory) without
// bumping observed-generation semantics meant for the apply path.
func patchDeletionStatus(ctx context.Context, patcher *patch.SerialPatcher, mi *releasesv1alpha1.ModuleInstance) error {
	return patcher.Patch(ctx, mi,
		patch.WithOwnedConditions{
			Conditions: []string{
				status.ReadyCondition,
				status.ReconcilingCondition,
				status.StalledCondition,
				status.ModuleResolvedCondition,
				status.DriftedCondition,
				status.HealthyCondition,
			},
		},
	)
}

// addFinalizer adds the cleanup finalizer to the ModuleInstance and patches it.
func addFinalizer(ctx context.Context, c client.Client, mi *releasesv1alpha1.ModuleInstance) error {
	mergePatch := client.MergeFrom(mi.DeepCopy())
	controllerutil.AddFinalizer(mi, FinalizerName)
	return c.Patch(ctx, mi, mergePatch)
}

// removeFinalizer removes the cleanup finalizer from the ModuleInstance and patches it.
func removeFinalizer(ctx context.Context, c client.Client, mi *releasesv1alpha1.ModuleInstance) error {
	mergePatch := client.MergeFrom(mi.DeepCopy())
	controllerutil.RemoveFinalizer(mi, FinalizerName)
	return c.Patch(ctx, mi, mergePatch)
}

// pruneStaleResources runs Phase 6: prune stale resources if there are any and
// pruneRule, which reads the namespace live, says that they are deleted. While
// that cannot be known nothing is deleted, and the error is a failed prune.
// identities are the ones the status held when the apply started, most recent
// first (identityPlan.Prune). Emits prune events. Returns the outcome, whether reconcile succeeded,
// the number of resources deleted, and any error.
func pruneStaleResources(
	ctx context.Context,
	params *ModuleInstanceParams,
	mi *releasesv1alpha1.ModuleInstance,
	c client.Client,
	identities []string,
	staleSet []releasesv1alpha1.InventoryEntry,
	effectiveSA string,
) (Outcome, bool, int, error) {
	if len(staleSet) == 0 {
		return Applied, true, 0, nil
	}
	recorder := params.EventRecorder
	prune, err := params.pruneRule().beforeDelete(ctx, mi.Namespace, mi.Spec.Prune)
	if err != nil {
		recorder.Eventf(mi, nil, corev1.EventTypeWarning, status.PruneFailedReason, "Prune", "%s", err)
		status.MarkNotReady(mi, status.PruneFailedReason, "%s", err)
		return FailedTransient, false, 0, err
	}
	if !prune.Value {
		reportUnpruned(recorder, mi, staleSet, keptBecause(prune, mi.Namespace))
		return Applied, true, 0, nil
	}
	// owners lists the instances an ownership message names, as the
	// controller itself: c may be impersonated.
	owners := managerReader(params.APIReader, params.Client)
	log := logf.FromContext(ctx)
	staleSet, err = withoutShared(ctx, params.pruneRule(), owners, recorder, mi, "Prune", c, identities, staleSet)
	if err != nil {
		status.MarkNotReady(mi, status.PruneFailedReason, "%s", err)
		return FailedTransient, false, 0, err
	}
	pruneResult, err := apply.Prune(ctx, c, identities, staleSet,
		apply.PruneOptions{DeleteData: mi.Spec.DataPolicy.DeletesClaims()})
	if err != nil {
		recorder.Eventf(mi, nil, corev1.EventTypeWarning, status.PruneFailedReason, "Prune", "%s", err)
		if effectiveSA != "" && isMissingRight(err) {
			status.MarkStalled(mi, status.ImpersonationFailedReason, "%s", err)
			return FailedStalled, false, 0, nil
		}
		status.MarkNotReady(mi, status.PruneFailedReason, "%s", err)
		return FailedTransient, false, 0, err
	}
	if pruneResult.Deleted > 0 {
		recorder.Eventf(mi, nil, corev1.EventTypeNormal, status.PrunedReason, "Prune",
			"Pruned %d stale resources", pruneResult.Deleted)
	}
	reportKeptClaims(recorder, mi, "Prune", pruneResult.Kept)
	reportLeftBehind(ctx, owners, recorder, mi, "Prune", pruneResult.Left)
	reportInvalidMarks(recorder, mi, "Prune", pruneResult.InvalidMarks)
	log.Info("Pruned stale resources",
		"deleted", pruneResult.Deleted, "skipped", pruneResult.Skipped, "keptClaims", len(pruneResult.Kept))
	return pruneOutcome(pruneResult), true, pruneResult.Deleted, nil
}

// pruneOutcome is the outcome of a reconcile whose prune succeeded. A prune
// that only kept PersistentVolumeClaims deleted nothing, so the reconcile
// applied and did not prune.
func pruneOutcome(result *apply.PruneResult) Outcome {
	if result.Deleted == 0 && len(result.Kept) > 0 {
		return Applied
	}
	return AppliedAndPruned
}

// reportKeptClaims emits the one ClaimsKept event of a prune (action Prune)
// or a deletion cleanup (action Delete) that kept PersistentVolumeClaims. It
// emits nothing when none was kept.
func reportKeptClaims(recorder events.EventRecorder, obj runtime.Object, action string, kept []releasesv1alpha1.InventoryEntry) {
	if len(kept) == 0 {
		return
	}
	recorder.Eventf(obj, nil, corev1.EventTypeNormal, status.ClaimsKeptReason, action, "%s", status.ClaimsKeptNote(kept))
}

// patchIdentityStatus commits the two identity fields before an apply. It
// sends what the deletion path sends: the status as it stands, without
// marking the generation as observed, which only the end of the attempt does.
func patchIdentityStatus(ctx context.Context, patcher *patch.SerialPatcher, mi *releasesv1alpha1.ModuleInstance) error {
	return patchDeletionStatus(ctx, patcher, mi)
}

// applyInstance is the apply phase of a ModuleInstance: it stores a changed
// identity and the record of the apply in the status, and applies only when
// that write succeeded. An identity another object owns is not applied
// (claimIdentity).
func applyInstance(
	ctx context.Context,
	patcher *patch.SerialPatcher,
	mi *releasesv1alpha1.ModuleInstance,
	identities identityPlan,
	record func() bool,
	reader client.Reader,
	judged *applyContext,
	rm *fluxssa.ResourceManager,
	resources []*unstructured.Unstructured,
	opts apply.ApplyOptions,
) (*apply.ApplyResult, error) {
	// Before the record: an apply the API server would refuse writes nothing.
	plan, err := judged.preflight(ctx, rm, resources, opts)
	if err != nil {
		return nil, err
	}
	if err := claimIdentity(ctx, reader, instanceRecord(mi), identities.InstanceUUID, func() error {
		return identities.store(&mi.Status.InstanceUUID, &mi.Status.PreviousInstanceUUID, record(),
			func() error { return patchIdentityStatus(ctx, patcher, mi) })
	}); err != nil {
		return nil, err
	}
	return judged.run(ctx, rm, plan, opts)
}

// reportLeftBehind emits the one LeftBehind event of a prune (action Prune) or
// a deletion cleanup (action Delete) that left objects in the cluster because
// the delete verdict skipped them: Normal when every one is of a kind OPM
// never deletes or is marked to stay, Warning otherwise. It emits nothing when none was left. The
// caller calls it only for a run that returned no error: a failed run judges
// the same entries again on its retry.
func reportLeftBehind(
	ctx context.Context, reader client.Reader, recorder events.EventRecorder, obj runtime.Object,
	action string, left []apply.LeftBehind,
) {
	if len(left) == 0 {
		return
	}
	messages := make([]string, len(left))
	for i, l := range left {
		messages[i] = l.Message
	}
	// One call for all of them: it lists the owners once.
	messages = nameOwners(ctx, reader, ownerOf(obj), messages)
	objects := make([]status.LeftObject, 0, len(left))
	for i, l := range left {
		objects = append(objects, status.LeftObject{Reason: l.Reason, Message: messages[i]})
	}
	recorder.Eventf(obj, nil, status.LeftBehindEventType(objects), status.LeftBehindReason, action,
		"%s", status.LeftBehindNote(objects))
}

// reportInvalidMarks emits the one InvalidMark event of an apply, a prune or a
// deletion cleanup (action Apply, Prune or Delete) that met keep marks with a
// value that is not allowed. It emits nothing without one. The value stops
// nothing, so no condition moves.
func reportInvalidMarks(recorder events.EventRecorder, obj runtime.Object, action string, marks []apply.InvalidMark) {
	if len(marks) == 0 {
		return
	}
	named := make([]status.WrongMark, len(marks))
	for i, mark := range marks {
		name := mark.Object.Kind + "/" + mark.Object.Name
		if mark.Object.Namespace != "" {
			name = mark.Object.Kind + "/" + mark.Object.Namespace + "/" + mark.Object.Name
		}
		named[i] = status.WrongMark{Object: name, Value: mark.Value, InModule: mark.InModule}
	}
	recorder.Eventf(obj, nil, corev1.EventTypeWarning, status.InvalidMarkReason, action,
		"%s", status.InvalidMarkNote(named))
}

// reportUnpruned emits one LeftBehind event that names the objects that left
// the render while nothing is deleted, and why. The new inventory does not hold them, so
// this is the only place that says which they were.
func reportUnpruned(recorder events.EventRecorder, obj runtime.Object, stale []releasesv1alpha1.InventoryEntry, because string) {
	recorder.Eventf(obj, nil, corev1.EventTypeNormal, status.LeftBehindReason, "Prune",
		"%s", status.EventNote(status.UnprunedNote(stale, because)))
}

// stallsOnIdentity reports whether an identity that could not be built ends
// the reconcile. With unchanged digests only a ServiceAccount that does not
// exist does.
func stallsOnIdentity(impErr error, isNoOp bool, sa string) bool {
	return impErr != nil && (!isNoOp || apply.IsServiceAccountGone(impErr, sa))
}

// stallOnIdentity marks the instance stalled on its ServiceAccount.
func stallOnIdentity(
	ctx context.Context,
	params *ModuleInstanceParams,
	mi *releasesv1alpha1.ModuleInstance,
	applyClient client.Client,
	impErr error,
	isNoOp bool,
) (Outcome, string) {
	if isNoOp {
		// Health cannot be read either, and a Healthy left True would be
		// as wrong as the Ready.
		applyHealth(mi, judgeHealthAs(ctx, params, mi, applyClient, impErr, inventoryEntries(mi.Status.Inventory)))
	}
	status.MarkStalled(mi, status.ImpersonationFailedReason, "%s", impErr)
	return FailedStalled, impErr.Error()
}

// renderRetry is the retry interval of a failed render: the backoff of the
// outcome, or the shortest delay when the platform was built meanwhile.
func renderRetry(
	outcome Outcome, mi *releasesv1alpha1.ModuleInstance, err error, held func() bool,
) time.Duration {
	if builtMeanwhile(err, held) {
		return BackoffBaseDelay
	}
	return retryIntervalFor(outcome, reconcileFailureCount(mi.Status.FailureCounters))
}

// builtMeanwhile reports whether a render found no platform although the store
// holds one now.
func builtMeanwhile(err error, held func() bool) bool {
	return held != nil && errors.Is(err, render.ErrPlatformNotReady) && held()
}

// refuseIdentityChange records the refusal of a render that carries a third
// identity while an earlier identity change is not settled: Ready=False and
// Stalled=True with reason IdentityChangeUnsettled, and one Warning event
// unless Ready already carried the reason when the reconcile started. It
// returns the message.
func refuseIdentityChange(
	recorder events.EventRecorder, obj conditions.Setter, already bool, paths status.ModulePaths,
	current, previous, rendered string,
) string {
	msg := status.IdentityChangeUnsettledNote(paths, current, previous, rendered)
	status.MarkStalled(obj, status.IdentityChangeUnsettledReason, "%s", msg)
	if !already {
		recorder.Eventf(obj, nil, corev1.EventTypeWarning, status.IdentityChangeUnsettledReason, "Reconcile", "%s", msg)
	}
	return msg
}

// classifyRenderError maps a render error to its status condition and event,
// returning the reconcile outcome and error message for the deferred status
// commit. The stalled classifications requeue on StalledRecheckInterval (set
// by the caller).
//
// render.ErrPlatformNotReady is a blocked-on-dependency state: the platform
// store holds no generated platform module yet. The instance is healthy but
// waiting for the cluster Platform, so it is marked Ready=False/PlatformNotReady
// (not Stalled), applies and prunes nothing, and requeues. The Platform watch
// (mapPlatformToModuleInstances) re-enqueues it promptly when the platform is
// generated; the bounded backoff is the safety net.
//
// A registry fetch failure the library typed (IsTransientFailure), in any
// phase (module acquisition, values compile, synthesis, the render build),
// with no typed terminal cause is transient too: Ready=False/ResolutionFailed,
// not Stalled, retried on the bounded backoff. All other errors are terminal
// render/resolution stalls, classified by their typed cause
// (renderFailureReason): ResolutionFailed (which includes an acquisition
// failure the library did not classify, such as an unparsable version),
// SkewRefused, DuplicateIdentities or RenderFailed. No error is classified by
// its message text.
//
// Every branch also sets ModuleResolved=Unknown with the reason of Ready and
// the spec version, so a failed render never leaves a stale True.
func classifyRenderError(
	mi *releasesv1alpha1.ModuleInstance,
	recorder events.EventRecorder,
	err error,
) (Outcome, string) {
	ref := status.ModuleRef(mi.Spec.Module.Path, mi.Spec.Module.Version)
	if errors.Is(err, render.ErrPlatformNotReady) {
		recorder.Eventf(mi, nil, corev1.EventTypeWarning, status.PlatformNotReadyReason, "Render", "%s", err)
		status.MarkNotReady(mi, status.PlatformNotReadyReason, "%s", err)
		status.MarkModuleUnresolved(mi, status.PlatformNotReadyReason, ref)
		return FailedTransient, err.Error()
	}
	if IsTransientFailure(err) {
		recorder.Eventf(mi, nil, corev1.EventTypeWarning, status.ResolutionFailedReason, "Render", "%s", err)
		status.MarkNotReady(mi, status.ResolutionFailedReason, "%s", err)
		status.MarkModuleUnresolved(mi, status.ResolutionFailedReason, ref)
		return FailedTransient, err.Error()
	}
	reason := renderFailureReason(err)
	recorder.Eventf(mi, nil, corev1.EventTypeWarning, reason, "Render", "%s", render.EventNote(err))
	status.MarkStalled(mi, reason, "%s", err)
	status.MarkModuleUnresolved(mi, reason, ref)
	return FailedStalled, err.Error()
}

// isForbidden returns true if the error chain contains a Kubernetes Forbidden (403) status error.
// Flux SSA wraps API errors, so this unwraps through the chain.
func isForbidden(err error) bool {
	var statusErr *apierrors.StatusError
	if errors.As(err, &statusErr) {
		return apierrors.IsForbidden(statusErr)
	}
	return false
}

// isMissingRight reports whether err is a Forbidden that says the caller
// lacks a right. A full quota, a LimitRange, a PodSecurity level and an
// admission webhook answer Forbidden too, and no right is missing there. The
// status carries no field that tells them apart, so the message is read: an
// admission check words its refusal as `... is forbidden: <cause>`, where the
// authorizer's cause names the user. Every other Forbidden counts as a missing
// right.
func isMissingRight(err error) bool {
	var statusErr *apierrors.StatusError
	if !errors.As(err, &statusErr) || !apierrors.IsForbidden(statusErr) {
		return false
	}
	msg := statusErr.ErrStatus.Message
	if strings.HasPrefix(msg, "admission webhook ") {
		return false
	}
	_, cause, admission := strings.Cut(msg, " is forbidden: ")
	return !admission || strings.HasPrefix(cause, `User "`) || strings.HasPrefix(cause, `user "`)
}

// buildApplyClient returns the ResourceManager and client to use for apply and prune.
// Resolution order for the impersonation target:
//  1. spec.serviceAccountName (explicit, wins)
//  2. params.DefaultServiceAccount (the manager's --default-service-account flag)
//  3. empty → fall back to the controller's own client
//
// The effective SA is always resolved in the instance's own namespace; the flag
// never introduces a cross-namespace reference.
func buildApplyClient(
	ctx context.Context,
	params *ModuleInstanceParams,
	mi *releasesv1alpha1.ModuleInstance,
) (*fluxssa.ResourceManager, client.Client, error) {
	effectiveSA, source := resolveEffectiveSA(mi.Spec.ServiceAccountName, params.DefaultServiceAccount)
	if effectiveSA == "" {
		return params.ResourceManager, params.Client, nil
	}
	log := logf.FromContext(ctx)
	log.V(1).Info("Building impersonated client",
		"serviceAccount", effectiveSA,
		"serviceAccountSource", source)
	impClient, err := apply.NewImpersonatedClient(ctx, params.RestConfig, params.APIReader, params.Client.Scheme(), mi.Namespace, effectiveSA)
	if err != nil {
		return nil, nil, err
	}
	return apply.NewResourceManager(impClient, "opm-controller"), impClient, nil
}

// resolveEffectiveSA applies the spec > flag > empty precedence and returns
// the effective SA name plus a source tag ("spec", "default", or "") for
// logging.
func resolveEffectiveSA(specSA, defaultSA string) (string, string) {
	if specSA != "" {
		return specSA, "spec"
	}
	if defaultSA != "" {
		return defaultSA, "default"
	}
	return "", ""
}

// EffectiveServiceAccount is the name of the ServiceAccount an instance
// impersonates: spec.serviceAccountName, else the manager's
// --default-service-account, else none. The controller's ServiceAccount watch
// maps through it, so the watch and the reconcile cannot disagree.
func EffectiveServiceAccount(specSA, defaultSA string) string {
	name, _ := resolveEffectiveSA(specSA, defaultSA)
	return name
}

// recordReconcileMetrics records outcome, duration, and inventory size metrics.
func recordReconcileMetrics(name, namespace string, outcome Outcome, duration time.Duration, reconciled bool, inventoryCount int) {
	opmmetrics.RecordReconcile(name, namespace, outcome.MetricLabel(), duration)
	if reconciled {
		opmmetrics.SetInventorySize(name, namespace, inventoryCount)
	}
}

// extractInstanceUUID returns the instance UUID carried by the rendered
// resources via the `module-instance.opmodel.dev/uuid` label. All rendered
// resources carry the same UUID (stamped by the catalog's moduleLabels
// merge), so the first non-empty value wins. Returns "" if no resource
// carries the label.
func extractInstanceUUID(resources []*unstructured.Unstructured) string {
	for _, r := range resources {
		if uuid := r.GetLabels()[labels.ModuleInstanceUUID]; uuid != "" {
			return uuid
		}
	}
	return ""
}

// instanceInputs is what a ModuleInstance render reads, copied from the
// object before the render starts, so a render that outlives its reconcile
// never reads an object the status patch is rewriting.
type instanceInputs struct {
	name, namespace string
	path, version   string
	values          *releasesv1alpha1.RawValues
}

func instanceInputsOf(mi *releasesv1alpha1.ModuleInstance) instanceInputs {
	return instanceInputs{
		name:      mi.Name,
		namespace: mi.Namespace,
		path:      mi.Spec.Module.Path,
		version:   mi.Spec.Module.Version,
		values:    mi.Spec.Values.DeepCopy(),
	}
}

// renderAndConvertInstance renders the instance described by in and exports
// the result for apply with convert. It runs inside the reconcile's render
// slot. On a conversion failure it still returns the render result, whose
// plain data the caller reports, and a *conversionError.
func renderAndConvertInstance(
	ctx context.Context,
	renderer render.ModuleRenderer,
	convert func(*render.RenderResult) (*convertedRender, error),
	in instanceInputs,
) (*render.RenderResult, *convertedRender, error) {
	result, err := renderer.RenderModule(
		ctx,
		in.name, in.namespace,
		in.path, in.version,
		in.values,
	)
	if err != nil {
		return nil, nil, err
	}
	converted, err := convert(result)
	return result, converted, err
}

// reportResume logs and emits the Resumed event when mi was suspended until
// this reconcile.
func reportResume(ctx context.Context, recorder events.EventRecorder, mi *releasesv1alpha1.ModuleInstance) {
	if ready := apimeta.FindStatusCondition(mi.Status.Conditions, status.ReadyCondition); ready != nil && ready.Reason == status.SuspendedReason {
		logf.FromContext(ctx).Info("Reconciliation resumed")
		recorder.Eventf(mi, nil, corev1.EventTypeNormal, status.ResumedReason, "Resume", "Reconciliation resumed")
	}
}

// instanceRenderSkippable reports whether this reconcile of mi may skip its
// render because the render input key computed from the spec, the cluster
// Platform and the running versions matches status.lastAppliedInputs, under
// the conditions of renderSkip.maySkip. It logs the skip.
func instanceRenderSkippable(ctx context.Context, params *ModuleInstanceParams, mi *releasesv1alpha1.ModuleInstance) bool {
	if params.DriftRenderInterval <= 0 || mi.Status.LastAppliedInputs == nil ||
		lastApplyOfInstance(&mi.Status).unfinished() {
		return false
	}
	skip := renderSkip{interval: params.DriftRenderInterval, now: time.Now()}
	if !skip.maySkip(mi.Status.Conditions, mi.Generation, mi.Status.ObservedGeneration, mi.Status.LastAppliedInputs,
		instanceKey(ctx, params, mi)) {
		return false
	}
	logRenderSkip(ctx, mi.Status.LastAppliedInputs, params.DriftRenderInterval)
	return true
}

// instanceKey returns what computes the render input key of mi before a
// render, from the spec, the cluster Platform and the running versions.
func instanceKey(ctx context.Context, params *ModuleInstanceParams, mi *releasesv1alpha1.ModuleInstance) func() status.RenderInputKey {
	return func() status.RenderInputKey {
		identity, skew := platformKeyParts(ctx, params.Client)
		return status.RenderInputKey{
			Source:            status.ModuleSourceDigest(mi.Spec.Module.Path, mi.Spec.Module.Version),
			Config:            status.ConfigDigest(mi.Spec.Values),
			PackageIdentity:   identity,
			SkewPolicy:        skew,
			ControllerVersion: params.ControllerVersion,
			LibraryVersion:    params.LibraryVersion,
		}
	}
}

// waitingObject is a ModuleInstance or ModulePackage that waits for a render.
type waitingObject interface {
	conditions.Setter
	client.Object
}

// renderNotStarted ends a reconcile that got no render slot: with no slot
// free the worker is given back and the object asks again soon; a context that
// ended while waiting (manager shutdown) returns its error. commit writes obj's
// status.
func renderNotStarted(
	ctx context.Context,
	commit func() error,
	obj waitingObject,
	conditionsAtStart []metav1.Condition,
	observedGeneration int64,
	requested bool,
	waitErr error,
) (ctrl.Result, error) {
	busy, ok := errors.AsType[*render.BusyError](waitErr)
	if !ok {
		return ctrl.Result{}, fmt.Errorf("waiting for a render slot: %w", waitErr)
	}
	reportWaiting(ctx, commit, obj, conditionsAtStart,
		requested || obj.GetGeneration() != observedGeneration, busy)
	return ctrl.Result{RequeueAfter: slotRetryDelay()}, nil
}

// reportWaiting says in Ready of obj, once it has waited reportWaitAfter, what
// it waits for. Only an object with something to show for its wait is told:
// one whose spec was not observed, that has a request pending, or that is not
// judged yet. A Ready or failed object keeps what it says. conditionsAtStart
// are the conditions before this attempt marked itself Reconciling.
func reportWaiting(
	ctx context.Context,
	commit func() error,
	obj waitingObject,
	conditionsAtStart []metav1.Condition,
	pending bool,
	busy *render.BusyError,
) {
	obj.SetConditions(conditionsAtStart)
	ready := apimeta.FindStatusCondition(conditionsAtStart, status.ReadyCondition)
	undecided := ready == nil || ready.Status == metav1.ConditionUnknown
	if busy.Waited < reportWaitAfter || (!pending && !undecided) {
		return
	}
	holders := make([]string, len(busy.Holders))
	for i, key := range busy.Holders {
		kind, name, _ := strings.Cut(key, "/")
		holders[i] = kind + " " + name
	}
	// The holder changes with every render, and each change would write the
	// status of every object that waits.
	said := ready != nil && ready.Reason == status.WaitingForRenderReason
	if !busy.MayReport(reportWaitEvery) && said {
		return
	}
	status.MarkReconciling(obj, status.WaitingForRenderReason,
		"Waiting for a render slot: %s is being rendered", strings.Join(holders, " and "))
	if err := commit(); err != nil {
		logf.FromContext(ctx).Error(err, "Failed to report the wait for a render slot")
	}
}
