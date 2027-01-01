package status

import (
	"fmt"
	"strings"

	"github.com/fluxcd/pkg/apis/meta"
	"github.com/fluxcd/pkg/runtime/conditions"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	releasesv1alpha1 "github.com/open-platform-model/opm-controller/api/v1alpha1"
)

// Condition types.
// Ready, Reconciling, and Stalled are reexported from Flux meta for consistency.
const (
	ReadyCondition          = meta.ReadyCondition       // "Ready"
	ReconcilingCondition    = meta.ReconcilingCondition // "Reconciling"
	StalledCondition        = meta.StalledCondition     // "Stalled"
	ModuleResolvedCondition = "ModuleResolved"
	DriftedCondition        = "Drifted"

	// ActiveCondition reports whether an accepted TransformerRegistration's
	// provider is serving, the second of the three states enhancement 0015
	// defines. It is a separate condition from Ready because the two axes are
	// independent: Ready carries the acceptance verdict, and a claim can be
	// accepted and not yet active. Once Active=True it never goes False again
	// (see the latch in transformerregistration_controller.go).
	ActiveCondition = "Active"

	// ContractsFulfilledCondition reports whether every provider-fulfilled
	// contract the effective platform package defines has a provider
	// (enhancement 0015). It is a separate condition from Ready because
	// enhancement 0015 makes an unfulfilled contract a report and never a refusal: the
	// package is generated, recorded and rendered against either way, so
	// folding this into Ready would turn a report into a gate. It describes
	// the package renders consume, which is why it is written on both
	// success paths and left untouched by a failure or a refusal.
	ContractsFulfilledCondition = "ContractsFulfilled"

	// HealthyCondition reports whether the objects in a ModuleInstance's or
	// ModulePackage's status.inventory have rolled out, as the library's
	// opm/k8s/health judges them. It is independent of Ready: Ready says the
	// render was applied, Healthy says what the applied objects report now.
	// Keeping them apart leaves every reader of Ready (render skip,
	// spec.dependsOn, TransformerRegistration activation, Flux kstatus) as it
	// was. Only a reconcile that leaves Ready=True with reason
	// ReconciliationSucceeded writes it, so after a failure it keeps
	// describing the last applied render.
	HealthyCondition = "Healthy"

	// ProviderClaimAcceptedCondition is on a ModuleInstance only while a
	// TransformerRegistration it renders is refused, with the claim's reason.
	// Ready is not moved: the instance's objects are applied.
	ProviderClaimAcceptedCondition = "ProviderClaimAccepted"
)

// Condition reasons.
const (
	SuspendedReason = "Suspended"
	// InvalidNamespaceMarkReason is the reason of the Warning event on an
	// object whose namespace has an OPM annotation with a value that is not
	// allowed. No condition carries it.
	InvalidNamespaceMarkReason = "InvalidNamespaceMark"

	ResolutionFailedReason = "ResolutionFailed"
	RenderFailedReason     = "RenderFailed"
	// SkewRefusedReason: Ready=False, the platform's skew policy is Refuse and
	// the module requires a newer catalog build than the platform pins
	// (enhancement 0019). The fix is a platform pin bump or a module
	// downgrade, so it is distinct from RenderFailed.
	SkewRefusedReason = "SkewRefused"
	// DuplicateIdentitiesReason: Ready=False, two or more rendered objects
	// share one Kubernetes apply identity (apiVersion, kind, namespace,
	// name), so the render is refused before apply and the message names
	// each identity and every producing component and transformer
	// (enhancement 0015). Distinct from RenderFailed because nothing failed to
	// evaluate and the platform is not at fault: the module author removes
	// or renames a component.
	DuplicateIdentitiesReason = "DuplicateIdentities"

	// NotTakenOverReason: Ready=False, not stalled, on a ModuleInstance that
	// moved from the cli to the controller. The API server refuses the changes
	// of the controller for good (a right, a policy, an object that is not
	// valid), so the cli's objects stay as they are and the controller does not
	// run the app. It retries on the backoff, because nothing reports a new
	// right. Also the reason of the Warning event.
	NotTakenOverReason = "NotTakenOver"

	ApplyFailedReason = "ApplyFailed"
	// ClaimConflictReason: Ready=False, not stalled, spec.rollout.forceConflicts
	// is set and the API server refuses the update of a PersistentVolumeClaim.
	// The controller does not delete and recreate the claim, because
	// spec.dataPolicy is not Delete, and applies nothing. It retries on the
	// backoff: the conflict can be resolved on the claim alone. Also the
	// reason of the Warning event of that apply.
	ClaimConflictReason = "ClaimConflict"
	// DiskRefusedReason: Ready=False, not stalled. The new version would
	// start a StatefulSet on another disk than the one that holds its data.
	// Nothing is written and nothing is pruned until the disk is moved or the
	// old claim is deleted. No setting lifts it. It retries on the backoff.
	// Also the reason of the Warning event.
	DiskRefusedReason             = "DiskRefused"
	PruneFailedReason             = "PruneFailed"
	ImpersonationFailedReason     = "ImpersonationFailed"
	DeletionSAMissingReason       = "DeletionSAMissing"
	OrphanedOnDeletionReason      = "OrphanedOnDeletion"
	ReconciliationSucceededReason = "ReconciliationSucceeded"
	DriftDetectedReason           = "DriftDetected"
	// DriftCheckForbiddenReason: Drifted=Unknown, the API server refused the
	// dry-run of drift detection for the identity that applies the instance,
	// so whether an object drifted is not known. Ready is not moved.
	DriftCheckForbiddenReason = "DriftCheckForbidden"
	// DriftUndoneReason is the event for an object whose changed values were
	// put back.
	DriftUndoneReason = "DriftUndone"
	// DriftUndoGivenUpReason: Drifted=True, an object was changed again after
	// each undo and is not put back any more. Ready is not moved. Also the
	// reason of the Warning event.
	DriftUndoGivenUpReason = "DriftUndoGivenUp"
	// InSyncReason: Drifted=False, the last comparison found no difference.
	InSyncReason = "InSync"
	// WatchForbiddenReason: Drifted=False, the identity of the instance may
	// not list or watch its objects, so edits are found on the interval only.
	WatchForbiddenReason = "WatchForbidden"
	// UnmanagedFieldNotFoundReason is the Warning event for a line of the
	// annotation opmodel.dev/unmanaged-fields that names no field.
	UnmanagedFieldNotFoundReason = "UnmanagedFieldNotFound"
	ManagedExternallyReason      = "ManagedExternally"
	// SelfManagementRefusedReason: Ready=False, Stalled=True, the instance
	// deploys the controller itself and its owner is absent or controller. The
	// controller never applies, prunes or finalizes the instance that deploys
	// it, so that re-running install can always repair the controller without
	// the running controller's help. The fix is setting spec.owner to cli.
	SelfManagementRefusedReason = "SelfManagementRefused"
	// ReconcilePanicReason: Ready=False, Reconciling=True, the reconcile of a
	// ModuleInstance or ModulePackage panicked and the attempt was recorded as
	// a failure before the panic propagated to the controller runtime.
	ReconcilePanicReason = "ReconcilePanic"

	// WaitingForRenderReason: Ready=Unknown, Reconciling=True, the object
	// waits for a render slot that another object's render holds.
	WaitingForRenderReason = "WaitingForRender"
	// RenderTimedOutReason: Ready=False, Reconciling=True, not stalled, a
	// ModuleInstance or ModulePackage render did not finish within the
	// manager's --render-timeout, or an earlier one that did not is still
	// running. Retried on the bounded backoff.
	RenderTimedOutReason = "RenderTimedOut"

	// Platform-specific reasons (enhancement 0019: the reconciler generates
	// and builds the platform module).
	GeneratedReason      = "Generated"      // Ready=True: the platform module was generated and built.
	GenerateFailedReason = "GenerateFailed" // Ready=False: the module could not be written to disk.
	BuildFailedReason    = "BuildFailed"    // Ready=False: a dependency did not resolve, the module did not build for a reason other than a core major mismatch, or its contract inventory could not be read.
	// CoreMajorMismatchReason: Ready=False, the kernel refused the platform because a module of it is built on another core major.
	CoreMajorMismatchReason = "CoreMajorMismatch"

	// Inventory reasons (enhancement 0015: the reconciler reads the
	// built platform's contract inventory before recording the package).
	// The three refusals carry a reason each rather than one shared
	// "inventory" reason because the fix differs: a collision is resolved by
	// disabling all but one of the registry entries defining the key,
	// over-subscription by disabling a competing catalog or removing its
	// claim, a comparable pair by narrowing or withdrawing a transformer.

	// ContractCollisionsReason: Ready=False, the built platform's inventory
	// reports contract keys that more than one enabled registry entry
	// defines (two majors of one catalog sharing keys), so the platform is
	// not routable: core folds only keys with exactly one enabled definer,
	// and a colliding key is absent from the defined, required and
	// comparable reports. The message names each colliding key and the
	// registry entries defining it, read from the inventory, never counted.
	// Reported ahead of OverSubscribedContracts and ComparablePredicates,
	// with every finding in the message, because a collision distorts the
	// other reports and its fix reshapes them.
	ContractCollisionsReason = "ContractCollisions"

	// OverSubscribedContractsReason: Ready=False, the built platform's
	// inventory is not routable — a provider-fulfilled contract is provided
	// by more than one enabled registry entry (counted per entry, so two
	// majors of one catalog are two, whether or not the defining catalog is
	// enabled), so no routing exists for it; the message names each
	// contract, its defining catalog when one is enabled and the providing
	// registry entries (enhancements 0010 and 0015; it is the one
	// inventory report that refuses generation). Reported after
	// ContractCollisions and ahead of ComparablePredicates, with every
	// finding in the message, so one fix pass sees them all. Also the
	// fail-closed reason for an inventory that reads not routable while
	// naming neither an over-subscribed nor a colliding contract.
	OverSubscribedContractsReason = "OverSubscribedContracts"

	// ComparablePredicatesReason: Ready=False, the built platform's
	// inventory is not discriminated — two enabled transformers have
	// comparable match predicates over a shared catalog-fulfilled contract,
	// so every component the narrower matches is also matched by the
	// broader and both would render (enhancement 0015). Distinct from
	// OverSubscribedContracts because nothing is over-subscribed: the
	// catalogs route fine and the transformers cannot be told apart.
	// Refused rather than arbitrated: enhancement 0015 takes no most-specific-wins rule.
	ComparablePredicatesReason = "ComparablePredicates"

	// UnfulfilledContractsReason: ContractsFulfilled=False, the effective
	// package defines provider-fulfilled contracts nothing on the platform
	// implements (enhancement 0015). Never moves Ready — it names what
	// a future module demanding the contract would wait for, not a fault in
	// the package that was generated.
	UnfulfilledContractsReason = "UnfulfilledContracts"

	// ContractsFulfilledReason: ContractsFulfilled=True, the effective
	// package defines provider-fulfilled contracts and every one has a
	// provider.
	ContractsFulfilledReason = "ContractsFulfilled"

	// NoContractsDefinedReason: ContractsFulfilled=True, the enabled
	// catalogs list no contract at all, so nothing was verified. Distinct
	// from ContractsFulfilled because the two are not the same statement:
	// this one is vacuous, and 0015's operational notes warn against
	// reading it as a pass. True rather than Unknown because a
	// raw-passthrough-only platform legitimately defines nothing, and an
	// Unknown there would read as a fault forever.
	NoContractsDefinedReason = "NoContractsDefined"

	// ModulePackage-specific reasons.
	SourceNotReadyReason       = "SourceNotReady"
	FetchFailedReason          = "FetchFailed"
	PathNotFoundReason         = "PathNotFound"
	InstanceFileNotFoundReason = "InstanceFileNotFound"
	UnsupportedKindReason      = "UnsupportedKind"
	DependenciesNotReadyReason = "DependenciesNotReady"
	// DependencyNotHealthyReason: Reconciling=True, a package or a new version
	// of it waits for another package to be healthy.
	DependencyNotHealthyReason = "DependencyNotHealthy"
	PlatformNotReadyReason     = "PlatformNotReady"

	// TransformerRegistration-specific reasons (enhancement 0015: a claim
	// carries a verdict). Every refusal gets a reason of its own: a claimant
	// acts on the reason, and collapsing two causes into one sends them to
	// the wrong fix.
	// AcceptedReason: Ready=True, the claim passed every check. It is not
	// active: acceptance changes what a claim reports, not what it does.
	AcceptedReason = "Accepted"

	// CatalogUnresolvedReason: the claimed coordinate resolves to nothing. A
	// registry or coordinate problem, distinct from CatalogWrongKind, which
	// is an authoring one — collapsing the two sends the claimant to the
	// wrong fix (enhancement 0015).
	CatalogUnresolvedReason = "CatalogUnresolved"
	CatalogWrongKindReason  = "CatalogWrongKind"

	// ProvidesMismatchReason: the contract set re-derived from the catalog is
	// not exactly what the claim lists (enhancement 0015).
	ProvidesMismatchReason = "ProvidesMismatch"

	// ProviderMismatchReason: the claim did not come from the ModuleInstance
	// its providerRef names — the instance is absent, or its inventory
	// settled without this claim (enhancement 0015).
	ProviderMismatchReason = "ProviderMismatch"

	// ProviderInventoryPendingReason: Ready=Unknown, the naming instance has
	// not written an inventory yet. A race, not a verdict.
	ProviderInventoryPendingReason = "ProviderInventoryPending"

	// BuildIncompatibleReason: the claimed catalog requires a shared
	// OPM-namespace path at a version the platform did not resolve to
	// (enhancement 0015). Refused at acceptance rather than at render,
	// where the failure would name an unrelated module instance.
	BuildIncompatibleReason = "BuildIncompatible"

	// ProviderReadyReason: Active=True, the provider ModuleInstance the claim
	// names reports Ready=True, so its CRDs exist and its transformers can be
	// rendered against (enhancement 0015). Latched: the claim keeps this
	// condition through a later provider outage.
	ProviderReadyReason = "ProviderReady"

	// ProviderNotReadyReason: Active=False, the claim is accepted and its
	// provider has not reported Ready yet. An install-ordering state, not a
	// health report — a claim only ever waits here before its first
	// activation.
	ProviderNotReadyReason = "ProviderNotReady"

	// ContractSubscribedReason: the claim provides a contract an enabled
	// Platform.spec.registry subscription's catalog already provides
	// (enhancement 0015). Distinct from ContractClaimed because the fix is
	// a different object: a platform edit, not a module removal.
	ContractSubscribedReason = "ContractSubscribed"

	// ContractClaimedReason: the claim provides a contract another ACTIVE
	// claim already provides. An accepted but inactive claim holds nothing,
	// so it never produces this refusal.
	ContractClaimedReason = "ContractClaimed"

	// DuplicateClaimReason: another claim already holds this provider catalog
	// (enhancement 0015). The message names the holder, so an operator
	// can see which object to remove.
	DuplicateClaimReason = "DuplicateClaim"

	// DependentsRemainReason: the claim's deletion is blocked because
	// instances still demand contracts it provides (enhancement 0015).
	// The message names how many, so the operator's next action is to
	// remove those instances rather than to guess what is holding the
	// object. It is not an acceptance verdict: a blocked claim stays
	// accepted and active, because it is still serving the dependents the
	// block exists to protect.
	//
	// The same reason reports a refused provider upgrade on the provider's
	// ModuleInstance (enhancement 0015): a re-rendered claim dropping a
	// still-demanded contract holds back the whole render, and the instance is
	// Ready=False naming the claim, the contracts and the count. Both doors
	// refuse the same act — taking a contract away from instances that
	// depend on it — so they report it under one reason.
	DependentsRemainReason = "DependentsRemain"

	// ProviderForceDeletedReason: an event only. A provider was deleted on
	// request while other instances still used it.
	ProviderForceDeletedReason = "ProviderForceDeleted"

	// ProviderUpgradeRefusedReason: the claim the instance's new render holds
	// would be refused, and other instances would lose their provider with
	// it. Nothing of the render is applied.
	ProviderUpgradeRefusedReason = "ProviderUpgradeRefused"

	// ProviderUpgradePendingReason: the claim the instance's new render holds
	// cannot be judged now. Nothing of the render is applied.
	ProviderUpgradePendingReason = "ProviderUpgradePending"

	// Healthy reasons.

	// RolledOutReason: Healthy=True, every inventory object was read after
	// the apply it reflects and judged healthy.
	RolledOutReason = "RolledOut"
	// NotRolledOutReason: Healthy=False, an inventory object is not healthy
	// yet or does not exist.
	NotRolledOutReason = "NotRolledOut"
	// JobFailedReason: Healthy=False, a Job ended in failure.
	JobFailedReason = "JobFailed"
	// ProgressDeadlineExceededReason: Healthy=False, a Deployment reports
	// its rollout stalled past its progress deadline.
	ProgressDeadlineExceededReason = "ProgressDeadlineExceeded"
	// HealthUnknownReason: Healthy=Unknown, an object could not be read, the
	// reader could not be built, or the inventory is empty.
	HealthUnknownReason = "HealthUnknown"

	// Event-only reasons (no corresponding condition).
	AppliedReason = "Applied"
	PrunedReason  = "Pruned"
	// ClaimsKeptReason is the Normal event of a prune or a deletion cleanup
	// that left PersistentVolumeClaims in the cluster because spec.dataPolicy
	// is not Delete.
	ClaimsKeptReason = "ClaimsKept"
	ResumedReason    = "Resumed"
	NoOpReason       = "NoOp"
	// RenderWarningReason is the Warning event a successful render's advisory
	// messages (catalog skew under Warn, unhandled optional traits) are
	// emitted under, once per distinct message when the object's warning set
	// changes.
	RenderWarningReason = "RenderWarning"
)

// bounded formats a condition message and bounds it. The setter compares a
// message with the stored one before SetConditions cuts it, so a message
// bounded only there reads as a change, and is written again, on every pass.
func bounded(format string, args ...any) string {
	return releasesv1alpha1.BoundMessage(fmt.Sprintf(format, args...))
}

// MarkReconciling sets Reconciling=True, removes Stalled, and sets Ready=Unknown.
func MarkReconciling(obj conditions.Setter, reason, messageFormat string, messageArgs ...any) {
	message := bounded(messageFormat, messageArgs...)
	conditions.MarkReconciling(obj, reason, "%s", message)
	conditions.MarkUnknown(obj, ReadyCondition, reason, "%s", message)
}

// MarkStalled sets Stalled=True, removes Reconciling, and sets Ready=False.
func MarkStalled(obj conditions.Setter, reason, messageFormat string, messageArgs ...any) {
	message := bounded(messageFormat, messageArgs...)
	conditions.MarkStalled(obj, reason, "%s", message)
	conditions.MarkFalse(obj, ReadyCondition, reason, "%s", message)
	DoubtInSync(obj, reason)
}

// MarkReady sets Ready=True and removes Reconciling and Stalled conditions.
func MarkReady(obj conditions.Setter, messageFormat string, messageArgs ...any) {
	MarkReadyWithReason(obj, ReconciliationSucceededReason, messageFormat, messageArgs...)
}

// MarkReadyWithReason sets Ready=True with an explicit reason and removes
// Reconciling and Stalled conditions. Used where the success reason is not the
// generic ReconciliationSucceeded (e.g. the Platform's Generated reason).
func MarkReadyWithReason(obj conditions.Setter, reason, messageFormat string, messageArgs ...any) {
	message := bounded(messageFormat, messageArgs...)
	conditions.Delete(obj, ReconcilingCondition)
	conditions.Delete(obj, StalledCondition)
	conditions.MarkTrue(obj, ReadyCondition, reason, "%s", message)
}

// MarkSuspended sets Ready=False with reason Suspended and message, which names
// what suspends, and removes Reconciling and Stalled conditions, and a Drifted
// that says that nothing differs.
func MarkSuspended(obj conditions.Setter, message string) {
	conditions.Delete(obj, ReconcilingCondition)
	conditions.Delete(obj, StalledCondition)
	forgetInSync(obj)
	conditions.MarkFalse(obj, ReadyCondition, SuspendedReason, "%s", message)
}

// MarkManagedExternally sets Ready=Unknown with reason ManagedExternally and
// removes Reconciling, Stalled, Healthy and Drifted conditions. Used by the
// owner-skip gate for CLI-owned instances the controller deliberately does not
// reconcile; it judges no health and compares nothing there, so what is left
// from a controller-owned past would describe objects it no longer follows. The static message keeps the
// write idempotent: re-acknowledging an already-marked instance produces an
// empty patch diff.
func MarkManagedExternally(obj conditions.Setter) {
	conditions.Delete(obj, ProviderClaimAcceptedCondition)
	conditions.Delete(obj, ReconcilingCondition)
	conditions.Delete(obj, StalledCondition)
	conditions.Delete(obj, HealthyCondition)
	conditions.Delete(obj, DriftedCondition)
	conditions.MarkUnknown(obj, ReadyCondition, ManagedExternallyReason, "ModuleInstance is managed externally by the CLI")
}

// MarkSelfManagementRefused records the refusal of the controller's own
// instance: Ready=False and Stalled=True with reason SelfManagementRefused,
// and Reconciling, ModuleResolved, Drifted and Healthy removed. The last
// three may be left by an earlier adoption and would read as live next to
// the refusal.
// The caller passes a message that is stable per generation, so re-refusing
// an already-refused instance produces an empty patch diff.
func MarkSelfManagementRefused(obj conditions.Setter, message string) {
	conditions.Delete(obj, ProviderClaimAcceptedCondition)
	conditions.Delete(obj, ModuleResolvedCondition)
	conditions.Delete(obj, DriftedCondition)
	conditions.Delete(obj, HealthyCondition)
	MarkStalled(obj, SelfManagementRefusedReason, "%s", message)
}

// MarkHealthy sets the Healthy condition and touches no other condition.
func MarkHealthy(obj conditions.Setter, s metav1.ConditionStatus, reason, messageFormat string, messageArgs ...any) {
	message := bounded(messageFormat, messageArgs...)
	switch s {
	case metav1.ConditionTrue:
		conditions.MarkTrue(obj, HealthyCondition, reason, "%s", message)
	case metav1.ConditionFalse:
		conditions.MarkFalse(obj, HealthyCondition, reason, "%s", message)
	default:
		conditions.MarkUnknown(obj, HealthyCondition, reason, "%s", message)
	}
}

// MarkNotReady sets Ready=False with the given reason and message. Like every
// failure it ends a Drifted that says that nothing differs (DoubtInSync).
func MarkNotReady(obj conditions.Setter, reason, messageFormat string, messageArgs ...any) {
	message := bounded(messageFormat, messageArgs...)
	conditions.MarkFalse(obj, ReadyCondition, reason, "%s", message)
	DoubtInSync(obj, reason)
}

// MarkReconcilePanic records a reconcile that panicked: Reconciling=True,
// Stalled removed and Ready=False, all with reason ReconcilePanic. Not
// stalled, because the controller runtime retries a recovered panic on its
// rate limiter, and the next attempt may succeed (after a controller upgrade).
func MarkReconcilePanic(obj conditions.Setter, messageFormat string, messageArgs ...any) {
	message := bounded(messageFormat, messageArgs...)
	conditions.MarkReconciling(obj, ReconcilePanicReason, "%s", message)
	conditions.MarkFalse(obj, ReadyCondition, ReconcilePanicReason, "%s", message)
	DoubtInSync(obj, ReconcilePanicReason)
}

// MarkRenderTimedOut records a render that did not finish within its
// timeout: Reconciling=True, Stalled removed and Ready=False, all with reason
// RenderTimedOut. Not stalled, because the attempt retries on the backoff
// and a slow registry may answer on the next one.
func MarkRenderTimedOut(obj conditions.Setter, messageFormat string, messageArgs ...any) {
	message := bounded(messageFormat, messageArgs...)
	conditions.MarkReconciling(obj, RenderTimedOutReason, "%s", message)
	conditions.MarkFalse(obj, ReadyCondition, RenderTimedOutReason, "%s", message)
	DoubtInSync(obj, RenderTimedOutReason)
}

// driftMaxNames is the most drifted objects a message names.
const driftMaxNames = 5

// MarkDrifted sets Drifted=True with a message that names the drifted objects,
// the first driftMaxNames of them, and counts the rest.
// Drift is informational only — does not affect Ready condition.
//
// notes are further sentences about the instance, for the end of the message,
// as in the functions below.
func MarkDrifted(obj conditions.Setter, names []string, notes ...string) {
	conditions.MarkTrue(obj, DriftedCondition, DriftDetectedReason, "%s", bounded("%s",
		withNotes(fmt.Sprintf("%d resource(s) drifted from desired state: %s", len(names), listedNames(names)), notes)))
}

func withNotes(message string, notes []string) string {
	return strings.Join(append([]string{message}, notes...), "; ")
}

// MarkDriftGivenUp sets Drifted=True with the reason DriftUndoGivenUp: the
// objects of over are not put back any more. others differ too.
func MarkDriftGivenUp(obj conditions.Setter, over, others []string, notes ...string) {
	message := fmt.Sprintf("gave up putting %d object(s) back: %s", len(over), listedNames(over))
	if len(others) > 0 {
		message += fmt.Sprintf("; %d more differ(s): %s", len(others), listedNames(others))
	}
	conditions.MarkTrue(obj, DriftedCondition, DriftUndoGivenUpReason, "%s", bounded("%s", withNotes(message, notes)))
}

// MarkInSync sets Drifted=False: the last comparison found no difference.
func MarkInSync(obj conditions.Setter, notes ...string) {
	conditions.MarkFalse(obj, DriftedCondition, InSyncReason, "%s",
		bounded("%s", withNotes("every object is as the module describes it", notes)))
}

// MarkWatchForbidden is MarkInSync for an instance whose edits are not
// watched. message says what it may not watch.
func MarkWatchForbidden(obj conditions.Setter, message string, notes ...string) {
	conditions.MarkFalse(obj, DriftedCondition, WatchForbiddenReason, "%s", bounded("%s", withNotes(message, notes)))
}

// forgetInSync removes a Drifted=False, because nobody compares any more.
func forgetInSync(obj conditions.Setter) {
	if conditions.IsFalse(obj, DriftedCondition) {
		conditions.Delete(obj, DriftedCondition)
	}
}

// DoubtInSync turns a Drifted=False into Unknown with the reason of Ready: an
// app that is not Ready is not compared, so an edit would not be seen. What was
// found to differ stays named.
func DoubtInSync(obj conditions.Setter, reason string) {
	if conditions.IsFalse(obj, DriftedCondition) {
		MarkDriftUnknown(obj, reason, "edits are not looked for while the app cannot be reconciled")
	}
}

// listedNames joins the first driftMaxNames of names and counts the rest.
func listedNames(names []string) string {
	listed := strings.Join(names[:min(len(names), driftMaxNames)], ", ")
	if more := len(names) - driftMaxNames; more > 0 {
		listed += fmt.Sprintf(" and %d more", more)
	}
	return listed
}

// MarkDriftUnknown sets Drifted=Unknown: drift detection could not give a
// verdict. The reason is DriftCheckForbiddenReason when the dry-run was
// refused, ImpersonationFailedReason when the identity that applies could not
// be impersonated and no dry-run was sent, and the reason of a failure while
// nothing is compared because of it. Informational, like MarkDrifted:
// no other condition is touched.
func MarkDriftUnknown(obj conditions.Setter, reason, messageFormat string, messageArgs ...any) {
	message := bounded(messageFormat, messageArgs...)
	conditions.MarkUnknown(obj, DriftedCondition, reason, "%s", message)
}

// ClearDrifted removes the Drifted condition: drift detection found none, or
// a successful apply resolved it.
func ClearDrifted(obj conditions.Setter) {
	conditions.Delete(obj, DriftedCondition)
}

// MarkModuleResolved sets ModuleResolved=True indicating the CUE module was
// successfully resolved from the OCI registry.
func MarkModuleResolved(obj conditions.Setter, moduleRef string) {
	conditions.MarkTrue(obj, ModuleResolvedCondition, "ModuleResolved", "module resolved: %s", moduleRef)
}

// ModuleRef forms the module reference of the ModuleResolved message in the
// CUE form: the full version in place of the trailing major of the path.
func ModuleRef(path, version string) string {
	if i := strings.LastIndex(path, "@v"); i >= 0 && i+2 < len(path) && strings.Trim(path[i+2:], "0123456789") == "" {
		path = path[:i]
	}
	return path + "@" + version
}

// MarkModuleUnresolved sets ModuleResolved=Unknown after a render that did
// not succeed, with the caller's reason and the module reference.
func MarkModuleUnresolved(obj conditions.Setter, reason, moduleRef string) {
	conditions.MarkUnknown(obj, ModuleResolvedCondition, reason, "module not confirmed: %s: the render did not succeed", moduleRef)
}
