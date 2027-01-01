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

// DependencyCondition is what a ModulePackage waits for in another one.
// +kubebuilder:validation:Enum=Ready;Healthy
type DependencyCondition string

const (
	// DependencyReady waits until the other ModulePackage is applied.
	DependencyReady DependencyCondition = "Ready"
	// DependencyHealthy waits until the other ModulePackage works.
	DependencyHealthy DependencyCondition = "Healthy"
)

// DependencyReference names a ModulePackage that another one waits for.
type DependencyReference struct {
	// Name of the ModulePackage.
	// +required
	Name string `json:"name"`

	// Namespace of the ModulePackage. Only the own namespace is allowed, which
	// is also the default.
	// +optional
	Namespace string `json:"namespace,omitempty"`

	// WaitFor is what has to be true of the other ModulePackage: Ready, its
	// objects are applied, or Healthy, they also work, as its condition Healthy
	// says. With Ready this ModulePackage is not reconciled at all while the
	// other one is not ready. With Healthy it is not installed before the other
	// one is ready and healthy. Once it is installed only a new version of it
	// waits, with the condition Reconciling and the reason DependencyNotHealthy:
	// Ready keeps its value, and edits by hand are still put back where
	// spec.rollout.driftCorrection asks for it. Defaults to Ready.
	// +optional
	WaitFor DependencyCondition `json:"waitFor,omitempty"`
}

// ModulePackageSpec defines the desired state of ModulePackage.
// A ModulePackage points to a Flux source artifact containing a CUE package.
// The controller fetches the artifact, navigates to spec.path,
// loads instance.cue, and renders it when it evaluates to #ModuleInstance;
// any other kind is rejected as unsupported.
type ModulePackageSpec struct {
	// SourceRef references a Flux source (OCIRepository, GitRepository, or Bucket)
	// that provides the artifact containing the CUE package.
	SourceRef SourceReference `json:"sourceRef"`

	// Path is the directory within the artifact containing instance.cue.
	// Example: "releases/prod/minecraft".
	// +kubebuilder:validation:MinLength=1
	Path string `json:"path"`

	// Interval at which the reconciler runs again: it re-fetches the source
	// artifact, re-renders the package and compares the source, render and
	// inventory digests with the last applied ones. When they all match it
	// creates the applied objects that no longer exist and writes nothing
	// else, so a change made directly to an applied object is not detected or
	// reverted until the rendered output changes, unless
	// spec.rollout.driftCorrection asks for it. A package is reconciled
	// sooner when its source turns ready or changes, and when a package it
	// depends on turns ready or healthy. A source that is not ready and a download that
	// failed are retried after a delay that starts at a few seconds and doubles,
	// and is never longer than this interval. Defaults to 5 minutes.
	// +optional
	Interval metav1.Duration `json:"interval,omitempty"`

	// DependsOn references other ModulePackage CRs that this ModulePackage waits
	// for, each until it is ready or until it is healthy (waitFor). References
	// are same-namespace only: an entry whose namespace is set to anything other
	// than this ModulePackage's own is refused: the ModulePackage reports
	// Ready=False with reason DependenciesNotReady and does not reconcile.
	// +optional
	DependsOn []DependencyReference `json:"dependsOn,omitempty"`

	// Prune controls deletion of stale resources on reconcile and of all owned
	// resources on ModulePackage deletion. When true, the controller deletes
	// them. When false, it leaves them in place.
	//
	// When the field is absent, the annotation opmodel.dev/prune on the
	// namespace of the ModulePackage decides, "true" or "false". Without the
	// annotation, the launch parameter --default-prune of the controller
	// decides, which is false unless it is set. The annotation "false" also
	// keeps the objects of a ModulePackage that sets this field to true, and
	// so does a value of the annotation that is not allowed. The annotation of
	// the namespace into which the ModulePackage installs does not count.
	// status.prune reports what counts.
	//
	// Namespaces and CustomResourceDefinitions are never deleted, and
	// PersistentVolumeClaims are kept unless spec.dataPolicy is Delete. An object with the annotation
	// opmodel.dev/keep, set to "true", is never deleted either.
	// +optional
	Prune *bool `json:"prune,omitempty"`

	// DataPolicy says what the controller does with the PersistentVolumeClaims it
	// would otherwise delete. With Keep, or when the field is
	// absent, the controller does not delete a PersistentVolumeClaim when it
	// prunes or when the ModulePackage is deleted: a claim that a new render
	// no longer produces stays in the cluster and is no longer tracked, and
	// deleting the ModulePackage leaves its claims in place. With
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

	// Suspend halts reconciliation when true.
	// +optional
	Suspend bool `json:"suspend,omitempty"`

	// ServiceAccountName is the name of the ServiceAccount used to impersonate
	// during apply and prune. Empty means use the controller's identity.
	// +optional
	ServiceAccountName string `json:"serviceAccountName,omitempty"`

	// Rollout configures apply behavior.
	// +optional
	Rollout *RolloutSpec `json:"rollout,omitempty"`
}

// ModulePackageStatus defines the observed state of ModulePackage.
type ModulePackageStatus struct {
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
	// ModulePackage, and what decided it. It is a report: before the controller
	// deletes, it reads the annotation of the namespace again.
	// +optional
	Prune *PruneStatus `json:"prune,omitempty"`

	// conditions represent the current state of the ModulePackage resource.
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

	// Source is the resolved Flux source artifact metadata.
	// +optional
	Source *SourceStatus `json:"source,omitempty"`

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
	// +optional
	LastAppliedVersion string `json:"lastAppliedVersion,omitempty"`

	// lastAppliedModulePath is the path of the module of the last apply that
	// succeeded, as the module declares it in metadata.modulePath. The message
	// of the reason IdentityChangeUnsettled names it as the path to restore.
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

	// +optional
	History []HistoryEntry `json:"history,omitempty"`

	// NextRetryAt indicates when the controller will next attempt reconciliation
	// after a transient or stalled failure.
	// +optional
	NextRetryAt *metav1.Time `json:"nextRetryAt,omitempty"`
}

// +kubebuilder:object:root=true
// +kubebuilder:subresource:status
// +kubebuilder:resource:scope=Namespaced,shortName=mpkg
// +kubebuilder:printcolumn:name="Ready",type=string,JSONPath=".status.conditions[?(@.type=='Ready')].status"
// +kubebuilder:printcolumn:name="Healthy",type=string,JSONPath=".status.conditions[?(@.type=='Healthy')].status"
// +kubebuilder:printcolumn:name="Source",type=string,JSONPath=".spec.sourceRef.name"
// +kubebuilder:printcolumn:name="Path",type=string,JSONPath=".spec.path"
// +kubebuilder:printcolumn:name="Revision",type=string,JSONPath=".status.source.artifactRevision",priority=1
// +kubebuilder:printcolumn:name="Retry",type=string,JSONPath=".status.nextRetryAt",priority=1
// +kubebuilder:printcolumn:name="Reason",type=string,JSONPath=".status.conditions[?(@.type=='Ready')].reason"
// +kubebuilder:printcolumn:name="Message",type=string,JSONPath=".status.conditions[?(@.type=='Ready')].message",priority=1
// +kubebuilder:printcolumn:name="Age",type=date,JSONPath=".metadata.creationTimestamp"

// ModulePackage renders the ModuleInstance package that a Flux source
// artifact carries.
//
// The controller fetches the artifact spec.sourceRef names, loads instance.cue
// from the directory at spec.path, and renders and applies it when it
// evaluates to #ModuleInstance; any other kind is rejected as unsupported.
type ModulePackage struct {
	metav1.TypeMeta `json:",inline"`

	// metadata is a standard object metadata
	// +optional
	metav1.ObjectMeta `json:"metadata,omitzero"`

	// spec defines the desired state of ModulePackage
	// +required
	Spec ModulePackageSpec `json:"spec"`

	// status defines the observed state of ModulePackage
	// +optional
	Status ModulePackageStatus `json:"status,omitzero"`
}

// +kubebuilder:object:root=true

// ModulePackageList contains a list of ModulePackage.
type ModulePackageList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitzero"`
	Items           []ModulePackage `json:"items"`
}

// GetConditions returns the status conditions of the ModulePackage.
func (in *ModulePackage) GetConditions() []metav1.Condition {
	return in.Status.Conditions
}

// SetConditions sets the status conditions on the ModulePackage.
func (in *ModulePackage) SetConditions(conditions []metav1.Condition) {
	in.Status.Conditions = boundConditions(conditions)
}

func init() {
	SchemeBuilder.Register(func(scheme *runtime.Scheme) error {
		scheme.AddKnownTypes(GroupVersion, &ModulePackage{}, &ModulePackageList{})
		return nil
	})
}
