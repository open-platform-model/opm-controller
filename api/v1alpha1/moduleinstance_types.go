/*
Copyright 2026.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package v1alpha1

import (
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
)

// EDIT THIS FILE!  THIS IS SCAFFOLDING FOR YOU TO OWN!
// NOTE: json tags are required.  Any new fields you add must have json tags for the fields to be serialized.

// OwnerType identifies which actor manages a ModuleInstance.
type OwnerType string

const (
	// OwnerCLI marks an instance as managed externally by the OPM CLI. The
	// controller stays hands-off: it renders, applies, prunes nothing, adds no
	// finalizer, and only records a ManagedExternally acknowledgement.
	OwnerCLI OwnerType = "cli"
	// OwnerController marks an instance as managed by the controller (the default
	// semantics). The reconciler also treats an absent owner this way.
	OwnerController OwnerType = "controller"
)

// ModuleInstanceSpec defines the desired state of ModuleInstance
type ModuleInstanceSpec struct {
	// +optional
	Suspend bool `json:"suspend,omitempty"`

	// Owner identifies which actor manages this instance. An absent or
	// "controller" value means controller-managed: the controller reconciles
	// normally. The API server rejects any other value, including an explicit
	// empty string. Only an explicit "cli" makes the controller skip the instance
	// (no render/apply/prune, no finalizer) and record a single
	// ManagedExternally acknowledgement. There is no CRD default; the
	// reconciler carries the controller-managed default semantics.
	//
	// The controller never reconciles the instance that deploys the controller
	// itself, whatever this field says: an instance named opm-controller in
	// opm-system, an instance of the opmodel.dev/modules/opm_controller
	// module, or one whose inventory records the controller's own
	// CustomResourceDefinitions. With an absent or "controller" value such an
	// instance is refused (Ready=False, Stalled=True, reason
	// SelfManagementRefused) and never gets the cleanup finalizer, so
	// re-running the install can always repair the controller. Keep it "cli".
	// +kubebuilder:validation:Enum=cli;controller
	// +optional
	Owner OwnerType `json:"owner,omitempty"`

	// Module identifies the CUE module to evaluate from the OCI registry.
	Module ModuleReference `json:"module"`

	// Values contains arbitrary release input values.
	// +optional
	Values *RawValues `json:"values,omitempty"`

	// Prune controls whether the controller deletes what an instance no longer
	// renders. When true, the controller deletes stale resources on reconcile
	// and every applied object when the ModuleInstance is deleted. When false,
	// it leaves them in place: deleting the ModuleInstance leaves its applied
	// objects running.
	//
	// When the field is absent, the annotation opmodel.dev/prune on the
	// namespace of the ModuleInstance decides, "true" or "false". Without the
	// annotation, the launch parameter --default-prune of the controller
	// decides, which is false unless it is set. The annotation "false" also
	// keeps the objects of a ModuleInstance that sets this field to true, and
	// so does a value of the annotation that is not allowed. status.prune
	// reports what counts.
	//
	// Namespaces and CustomResourceDefinitions are never deleted, and
	// PersistentVolumeClaims are kept unless spec.dataPolicy is Delete. An object with the annotation
	// opmodel.dev/keep, set to "true", is never deleted either.
	// +optional
	Prune *bool `json:"prune,omitempty"`

	// DataPolicy says what the controller does with the PersistentVolumeClaims it
	// would otherwise delete. With Keep, or when the field is
	// absent, the controller does not delete a PersistentVolumeClaim when it
	// prunes or when the ModuleInstance is deleted: a claim that a new render
	// no longer produces stays in the cluster and is no longer tracked, and
	// deleting the ModuleInstance leaves its claims in place. With
	// Delete, claims are pruned and deleted like any other object, and the data
	// on their volumes goes with them under the reclaim policy of the volume.
	// For pruning and deletion the field has no effect while status.prune says
	// that nothing is deleted. That answer can be yes without spec.prune: the
	// annotation opmodel.dev/prune on the namespace and the launch parameter
	// --default-prune can give it, and Delete then deletes the claims. Claims
	// that a StatefulSet creates from its volumeClaimTemplates are never
	// tracked and never deleted by the controller, whatever this field says.
	// A claim with the annotation opmodel.dev/keep, set to "true", stays also
	// with Delete.
	//
	// The field also governs the forced recreate of
	// spec.rollout.forceConflicts, with or without spec.prune. With Keep, or
	// when the field is absent, the controller does not delete and recreate a
	// PersistentVolumeClaim whose update the API server refuses, such as a
	// change of storageClassName or accessModes: it leaves the claim as it
	// is, applies nothing of that render, and reports Ready=False with the
	// reason ClaimConflict until the conflict is resolved. With Delete, the
	// claim is deleted and created again, and the data on its volume goes
	// with it.
	// +kubebuilder:validation:Enum=Keep;Delete
	// +optional
	DataPolicy DataPolicy `json:"dataPolicy,omitempty"`

	// RevisionHistoryLimit is how many versions of the instance
	// status.revisions remembers, 10 when the field is absent. The newest one
	// and the last one before it that was healthy stay also above the limit.
	// With 0 none is remembered, and those that are there are removed.
	// +kubebuilder:validation:Minimum=0
	// +kubebuilder:validation:Maximum=50
	// +optional
	RevisionHistoryLimit *int32 `json:"revisionHistoryLimit,omitempty"`

	// +optional
	ServiceAccountName string `json:"serviceAccountName,omitempty"`

	// Interval is how often the controller looks at the whole app, also when
	// nothing changed. An absent value means the interval that the controller
	// has for all instances, 10 minutes unless it is set. Zero or less is
	// refused.
	// +kubebuilder:validation:XValidation:rule="duration(self) > duration('0s')",message="interval must be longer than zero"
	// +optional
	Interval *metav1.Duration `json:"interval,omitempty"`

	// +optional
	Rollout *RolloutSpec `json:"rollout,omitempty"`
}

// ModuleInstanceStatus defines the observed state of ModuleInstance.
type ModuleInstanceStatus struct {
	// +optional
	ObservedGeneration int64 `json:"observedGeneration,omitempty"`

	// InstanceUUID is the identity of the instance the controller last rendered and
	// began to apply: the value of the module-instance.opmodel.dev/uuid label on
	// its objects. The prune and the deletion cleanup use it to tell the
	// instance's own objects from another instance's.
	// +optional
	InstanceUUID string `json:"instanceUUID,omitempty"`

	// PreviousInstanceUUID is the identity the instance had before its identity
	// last changed. It is set only while that change is not settled: from the
	// apply that starts to relabel the instance's objects until a reconcile has
	// applied and pruned with success. While it is set, an object that carries
	// either identity counts as the instance's own.
	// +optional
	PreviousInstanceUUID string `json:"previousInstanceUUID,omitempty"`

	// tasks records what was applied of each batch/v1 Job. A Job that the
	// cluster removed after it finished is not created again while its digest
	// stays the same.
	// +listType=map
	// +listMapKey=namespace
	// +listMapKey=name
	// +optional
	Tasks []TaskRecord `json:"tasks,omitempty"`

	// applyStartedAt is set before the first write of an apply and cleared
	// when an apply and its prune have succeeded. While it is set the cluster
	// may hold a mix of two renders: status.inventory lists what can exist, and
	// every reconcile applies the whole render, also one that equals the last
	// successful render.
	// +optional
	ApplyStartedAt *metav1.Time `json:"applyStartedAt,omitempty"`

	// prune reports whether the controller deletes the objects of this
	// ModuleInstance, and what decided it. It is a report: before the controller
	// deletes, it reads the annotation of the namespace again.
	// +optional
	Prune *PruneStatus `json:"prune,omitempty"`

	// conditions represent the current state of the ModuleInstance resource.
	// Ready reports whether the controller applied the last render. Healthy
	// reports whether the applied objects have rolled out: True once every
	// object in the inventory reports ready, False while one is still rolling
	// out, missing, or stalled past its progress deadline, and Unknown when
	// an object cannot be read. The two are independent, and nothing that
	// waits on Ready waits on Healthy.
	// +listType=map
	// +listMapKey=type
	// +optional
	Conditions []metav1.Condition `json:"conditions,omitempty"`

	// LastHandledReconcileAt is the value of the
	// opmodel.dev/reconcile-requested-at annotation that a reconcile last
	// acted on.
	// +optional
	LastHandledReconcileAt string `json:"lastHandledReconcileAt,omitempty"`

	// +optional
	LastAttemptedAction string `json:"lastAttemptedAction,omitempty"`

	// +optional
	LastAttemptedAt *metav1.Time `json:"lastAttemptedAt,omitempty"`

	// +optional
	LastAttemptedDuration *metav1.Duration `json:"lastAttemptedDuration,omitempty"`

	// +optional
	LastAttemptedSourceDigest string `json:"lastAttemptedSourceDigest,omitempty"`

	// +optional
	LastAttemptedConfigDigest string `json:"lastAttemptedConfigDigest,omitempty"`

	// +optional
	LastAttemptedRenderDigest string `json:"lastAttemptedRenderDigest,omitempty"`

	// +optional
	LastAppliedAt *metav1.Time `json:"lastAppliedAt,omitempty"`

	// +optional
	LastAppliedSourceDigest string `json:"lastAppliedSourceDigest,omitempty"`

	// lastAppliedVersion is the version of the module the controller last
	// applied, in plain text, as the module declares it in metadata.version
	// (bare SemVer, for example 0.1.0). It is set with the other last-applied
	// fields when an apply succeeds, and rewritten by a reconcile that renders
	// and finds nothing to change. It is empty when the module's version could
	// not be read.
	//
	// Written by the controller only. While spec.owner is cli it is not updated
	// and may name the version of an earlier controller apply.
	// +optional
	LastAppliedVersion string `json:"lastAppliedVersion,omitempty"`

	// lastAppliedModulePath is spec.module.path of the last apply that
	// succeeded. The message of the reason IdentityChangeUnsettled names it as
	// the path to restore.
	//
	// Written by the controller only, which clears it when it takes over from a
	// CLI that may have applied another path.
	// +optional
	LastAppliedModulePath string `json:"lastAppliedModulePath,omitempty"`

	// lastAppliedInputs identifies the inputs of the last render that left
	// the cluster holding its output: a digest over the module source, the
	// values, the platform package identity, the catalog skew policy, and the
	// controller and library versions, and renderedAt, when that render ran. It
	// is set with the other last-applied fields when an apply succeeds, and
	// rewritten by a reconcile that renders and finds nothing to change.
	//
	// While the digest matches the current inputs and renderedAt is younger
	// than the manager's --drift-render-interval, a reconcile of a Ready
	// object that has observed its generation does not render, so drift is
	// re-evaluated at most once per interval while nothing changes, unless
	// spec.rollout.driftCorrection is Report or Undo.
	// +optional
	LastAppliedInputs *RenderInputs `json:"lastAppliedInputs,omitempty"`

	// +optional
	LastAppliedConfigDigest string `json:"lastAppliedConfigDigest,omitempty"`

	// +optional
	LastAppliedRenderDigest string `json:"lastAppliedRenderDigest,omitempty"`

	// +optional
	FailureCounters *FailureCounters `json:"failureCounters,omitempty"`

	// +optional
	Inventory *Inventory `json:"inventory,omitempty"`

	// RequiredContracts lists every contract FQN this instance's components
	// declare, sorted and deduplicated, as the last successful render
	// reported them. It is the instance side of the removal guard: a
	// TransformerRegistration counts its
	// dependents by intersecting this with its own spec.provides, so a
	// provider cannot be deleted, or shrink its provides, out from under
	// the instances still demanding what it serves.
	//
	// Derived, never authored. The contracts are read off the synthesized
	// instance's components, which is the same keyspace the render's
	// matching compares, so nothing a module author writes into spec can
	// raise or lower the count. A reconcile that does not render — a failed
	// render, a suspended instance, a CLI-owned one — leaves the previous
	// value: a stale entry over-reports demand and blocks a deletion that
	// could have proceeded, which is the safe direction for a guard.
	// +listType=atomic
	// +optional
	RequiredContracts []string `json:"requiredContracts,omitempty"`

	// revisions are the versions of the instance that were applied, the newest
	// last, so that an earlier one can be brought back with its values. A new
	// entry comes when the module, its version or the values change. They hold
	// the values of earlier versions in plain text, as spec.values holds those
	// of today: who may read the ModuleInstance can read them.
	//
	// Written by the owner of the instance only. spec.revisionHistoryLimit says
	// how many there are.
	// +listType=atomic
	// +optional
	Revisions []Revision `json:"revisions,omitempty"`

	// +optional
	History []HistoryEntry `json:"history,omitempty"`

	// NextRetryAt indicates when the controller will next attempt reconciliation
	// after a transient or stalled failure. Nil when the resource is healthy or no-op.
	// +optional
	NextRetryAt *metav1.Time `json:"nextRetryAt,omitempty"`
}

// +kubebuilder:object:root=true
// +kubebuilder:subresource:status
// +kubebuilder:validation:XValidation:rule="has(self.status) || (size(self.metadata.name) <= 63 && self.metadata.name.matches('^[a-z0-9-]+$') && !self.metadata.name.startsWith('-') && !self.metadata.name.endsWith('-'))",message="the name of a ModuleInstance must be at most 63 characters of lowercase letters, digits and hyphens, starting and ending with a letter or digit, for example my-app"
// +kubebuilder:resource:scope=Namespaced,shortName=mi
// +kubebuilder:printcolumn:name="Ready",type=string,JSONPath=".status.conditions[?(@.type=='Ready')].status"
// +kubebuilder:printcolumn:name="Healthy",type=string,JSONPath=".status.conditions[?(@.type=='Healthy')].status"
// +kubebuilder:printcolumn:name="Module",type=string,JSONPath=".spec.module.path"
// +kubebuilder:printcolumn:name="Version",type=string,JSONPath=".spec.module.version"
// +kubebuilder:printcolumn:name="Retry",type=string,JSONPath=".status.nextRetryAt",priority=1
// +kubebuilder:printcolumn:name="Reason",type=string,JSONPath=".status.conditions[?(@.type=='Ready')].reason"
// +kubebuilder:printcolumn:name="Message",type=string,JSONPath=".status.conditions[?(@.type=='Ready')].message",priority=1
// +kubebuilder:printcolumn:name="Age",type=date,JSONPath=".metadata.creationTimestamp"

// ModuleInstance asks the controller to render one CUE module at a pinned
// version with the given values and apply the result.
//
// The module is resolved from an OCI registry by spec.module.path and
// spec.module.version. When spec.owner is "cli", the OPM CLI manages the
// instance and the controller leaves it alone: it renders, applies and prunes
// nothing, adds no finalizer, and records only a ManagedExternally
// acknowledgement.
type ModuleInstance struct {
	metav1.TypeMeta `json:",inline"`

	// metadata is a standard object metadata
	// +optional
	metav1.ObjectMeta `json:"metadata,omitzero"`

	// spec defines the desired state of ModuleInstance
	// +required
	Spec ModuleInstanceSpec `json:"spec"`

	// status defines the observed state of ModuleInstance
	// +optional
	Status ModuleInstanceStatus `json:"status,omitzero"`
}

// +kubebuilder:object:root=true

// ModuleInstanceList contains a list of ModuleInstance
type ModuleInstanceList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitzero"`
	Items           []ModuleInstance `json:"items"`
}

func init() {
	SchemeBuilder.Register(func(scheme *runtime.Scheme) error {
		scheme.AddKnownTypes(GroupVersion, &ModuleInstance{}, &ModuleInstanceList{})
		return nil
	})
}
