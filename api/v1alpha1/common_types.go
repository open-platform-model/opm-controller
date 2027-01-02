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
	fluxmeta "github.com/fluxcd/pkg/apis/meta"
	apiextensionsv1 "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// AnnotationForceDeleteOrphan is the release annotation that, when set to
// "true", releases a finalizer stuck in the DeletionSAMissing stall by
// skipping prune and orphaning the managed inventory. Any value other than
// the literal string "true" is treated as absent.
const AnnotationForceDeleteOrphan = "opm.dev/force-delete-orphan"

// AnnotationForceProviderDelete is the ModuleInstance annotation that, when
// set to "true", deletes a provider that other instances still use. Without
// it the deletion of such a provider removes nothing until they are gone. Any
// value other than the literal string "true" is treated as absent.
const AnnotationForceProviderDelete = "opmodel.dev/force-provider-delete"

// AnnotationReconcileRequestedAt asks for a reconcile now: each new value of
// the annotation starts one, also while the object waits for a retry. Any
// value works, such as the current time. ModuleInstance and ModulePackage
// record the value they acted on in status.lastHandledReconcileAt.
const AnnotationReconcileRequestedAt = "opmodel.dev/reconcile-requested-at"

// AnnotationRestoredFrom is the ModuleInstance annotation that a command
// writes together with the module and the values of an earlier version: the
// number of that version in status.revisions. The controller notes it in
// restoredFrom of the entry that it adds for the version. It does not count
// when the entry with that number is another version.
const AnnotationRestoredFrom = "opmodel.dev/restored-from"

// SourceReference points to a Flux source object.
// Used by Release; ModuleInstance uses CUE-native module resolution instead.
type SourceReference = fluxmeta.NamespacedObjectKindReference

// ModuleReference identifies the CUE module to evaluate from an OCI registry.
type ModuleReference struct {
	// Path is the CUE module import path.
	// Example: "opmodel.dev/modules/cert_manager@v0"
	// +kubebuilder:validation:MinLength=1
	Path string `json:"path"`

	// Version is the pinned module version to resolve from the registry.
	// Example: "v0.2.1"
	// +kubebuilder:validation:MinLength=1
	Version string `json:"version"`
}

// ProviderReference identifies the ModuleInstance that claimed a provider
// catalog, by namespace and name.
//
// Flux's meta.NamespacedObjectReference is the shape this would otherwise
// reuse, but it does not fit verbatim: its Namespace is +optional, acting as
// a LocalObjectReference when absent. A TransformerRegistration is
// cluster-scoped, so it has no namespace of its own to fall back to and an
// omitted namespace would name nothing findable. Both fields are required
// here. The controller stamps them from the rendering instance rather than
// accepting them from a module author.
type ProviderReference struct {
	// Namespace of the claiming ModuleInstance.
	// +kubebuilder:validation:MinLength=1
	// +required
	Namespace string `json:"namespace"`

	// Name of the claiming ModuleInstance.
	// +kubebuilder:validation:MinLength=1
	// +required
	Name string `json:"name"`
}

// RolloutSpec configures apply behavior for a release.
type RolloutSpec struct {
	// Strategy controls how apply operations are performed.
	// +kubebuilder:validation:Enum=Apply
	// +optional
	Strategy string `json:"strategy,omitempty"`

	// ForceConflicts lets the controller delete and create again an object
	// whose update the API server refuses, such as an object with a changed
	// immutable field. A PersistentVolumeClaim is recreated this way only
	// when spec.dataPolicy is Delete; otherwise the claim is kept and the
	// apply reports the reason ClaimConflict. An object with the annotation
	// opmodel.dev/keep, set to "true" in the cluster or in the new version, is
	// not deleted. The apply then fails with the reason ApplyFailed, in most
	// cases before it writes anything. The field does not change field
	// ownership: the controller always takes ownership of the fields it
	// applies.
	// +optional
	ForceConflicts bool `json:"forceConflicts,omitempty"`

	// DriftCorrection says what the controller does when a value that the
	// module sets was changed on an object of the app, by hand or by another
	// program. None reports the change in the Drifted condition and leaves
	// it. Report names within seconds what Undo would put back, and writes
	// nothing. Undo puts the value back within seconds and removes what was
	// added with kubectl, such as a label or a variable, with a DriftUndone
	// event that names the object, the field and the program. An absent value
	// means None. An object of a ModulePackage is compared only with Report or
	// Undo.
	// +optional
	DriftCorrection DriftCorrection `json:"driftCorrection,omitempty"`
}

// DriftCorrection says whether changed values are put back.
// +kubebuilder:validation:Enum=None;Report;Undo
type DriftCorrection string

const (
	// DriftCorrectionNone leaves changed values as they are.
	DriftCorrectionNone DriftCorrection = "None"
	// DriftCorrectionReport names what Undo would put back, and writes nothing.
	DriftCorrectionReport DriftCorrection = "Report"
	// DriftCorrectionUndo puts changed values back.
	DriftCorrectionUndo DriftCorrection = "Undo"
)

// SourceStatus describes the resolved source artifact used by a reconcile.
type SourceStatus struct {
	// Ref is the resolved source reference.
	// +optional
	Ref *SourceReference `json:"ref,omitempty"`

	// ArtifactRevision is the revision reported by the source artifact.
	// +optional
	ArtifactRevision string `json:"artifactRevision,omitempty"`

	// ArtifactDigest is the digest reported by the source artifact.
	// +optional
	ArtifactDigest string `json:"artifactDigest,omitempty"`

	// ArtifactURL is the fetch URL reported by the source artifact.
	// +optional
	ArtifactURL string `json:"artifactURL,omitempty"`
}

// RenderInputs records the inputs of the last render that left the cluster
// holding its output.
type RenderInputs struct {
	// digest is a SHA-256 over the render's inputs: the module source, the
	// values, the platform package identity, the catalog skew policy, and the
	// controller and library versions.
	// +required
	Digest string `json:"digest"`

	// renderedAt is when that render ran.
	// +required
	RenderedAt metav1.Time `json:"renderedAt"`
}

// FailureCounters tracks bounded reconcile failure counts by action.
type FailureCounters struct {
	// +optional
	Reconcile int64 `json:"reconcile,omitempty"`

	// +optional
	Apply int64 `json:"apply,omitempty"`

	// +optional
	Prune int64 `json:"prune,omitempty"`

	// +optional
	Drift int64 `json:"drift,omitempty"`
}

// DataPolicy says what the controller does with PersistentVolumeClaims.
type DataPolicy string

const (
	// DataPolicyKeep keeps PersistentVolumeClaims. An absent value means the
	// same.
	DataPolicyKeep DataPolicy = "Keep"
	// DataPolicyDelete lets the controller delete PersistentVolumeClaims under
	// spec.prune, and delete and recreate one under
	// spec.rollout.forceConflicts.
	DataPolicyDelete DataPolicy = "Delete"
)

// DeletesClaims reports whether the policy lets the controller delete
// PersistentVolumeClaims. Only Delete does: an absent value, Keep, and any
// value this controller does not know all keep them.
func (p DataPolicy) DeletesClaims() bool {
	return p == DataPolicyDelete
}

// PruneStatus reports whether the controller deletes the objects of a
// ModuleInstance or a ModulePackage, and what decided it.
type PruneStatus struct {
	// value says whether the controller deletes what a new version no longer
	// holds, and the objects when the record is deleted.
	// +required
	Value bool `json:"value"`

	// from says what decided: Spec for spec.prune, Namespace for the
	// annotation opmodel.dev/prune on the namespace, or Default for the launch
	// parameter --default-prune of the controller.
	// +required
	From string `json:"from"`

	// message is set only when the annotation has a value that is not allowed.
	// It names the annotation, the value and the namespace.
	// +optional
	Message string `json:"message,omitempty"`
}

// InventoryEntry identifies one owned Kubernetes resource.
type InventoryEntry struct {
	// +optional
	Group string `json:"group,omitempty"`

	Kind string `json:"kind"`

	// +optional
	Namespace string `json:"namespace,omitempty"`

	Name string `json:"name"`

	// +optional
	Version string `json:"v,omitempty"`

	// +optional
	Component string `json:"component,omitempty"`
}

// Inventory stores the current set of owned resources.
type Inventory struct {
	// +optional
	Revision int64 `json:"revision,omitempty"`

	// +optional
	Digest string `json:"digest,omitempty"`

	// +optional
	Count int64 `json:"count,omitempty"`

	// +optional
	Entries []InventoryEntry `json:"entries,omitempty"`
}

// TaskRecord says what was applied of one batch/v1 Job.
type TaskRecord struct {
	Namespace string `json:"namespace"`

	Name string `json:"name"`

	// digest is the digest of the Job's apiVersion, kind, name, namespace and
	// whole spec, as the module rendered them.
	Digest string `json:"digest"`
}

// RestoreCheck says whether the ModuleInstance alone can build a version again.
// +kubebuilder:validation:Enum=Exact;PackageFields;LocalModule;TooLarge
type RestoreCheck string

const (
	// RestoreExact: the ModuleInstance alone builds the same objects.
	RestoreExact RestoreCheck = "Exact"
	// RestorePackageFields: the files of the instance set something beside the
	// values.
	RestorePackageFields RestoreCheck = "PackageFields"
	// RestoreLocalModule: the module came from files and not from a registry.
	RestoreLocalModule RestoreCheck = "LocalModule"
	// RestoreTooLarge: the values are too large to keep.
	RestoreTooLarge RestoreCheck = "TooLarge"
)

// Revision is one version of an instance that was applied.
type Revision struct {
	// revision counts the versions of the instance, from 1.
	// +kubebuilder:validation:Minimum=1
	// +required
	Revision int64 `json:"revision"`

	// module is the module and its version, as in spec.module.
	// +required
	Module ModuleReference `json:"module"`

	// values are the values, as in spec.values.
	// +optional
	Values *RawValues `json:"values,omitempty"`

	// appliedAt is when this version was applied.
	// +required
	AppliedAt metav1.Time `json:"appliedAt"`

	// healthyAt is when this version was first seen healthy. It is absent when
	// it never was.
	// +optional
	HealthyAt *metav1.Time `json:"healthyAt,omitempty"`

	// renderDigest is the digest of the objects of this version.
	// +required
	RenderDigest string `json:"renderDigest"`

	// restoredFrom is the number of the earlier version that this one brought
	// back. It is absent when it is no way back.
	// +optional
	RestoredFrom int64 `json:"restoredFrom,omitempty"`

	// catalogs are the catalogs that this version was built with. They are
	// noted only when the CLI built it in a cluster without a Platform.
	// +listType=atomic
	// +optional
	Catalogs []CatalogReference `json:"catalogs,omitempty"`

	// restore says whether the ModuleInstance alone can build this version
	// again. Exact: it builds the same objects. PackageFields: the files of the
	// instance set something beside the values, which packageFields names.
	// LocalModule: the module came from files and not from a registry.
	// TooLarge: the values are too large to keep. Absent: nobody checked it.
	// +optional
	Restore RestoreCheck `json:"restore,omitempty"`

	// packageFields names the fields that only the files of the instance set:
	// the object and the path of the field, such as
	// Deployment/shop-web .spec.replicas. It never holds a value of a field.
	// +kubebuilder:validation:MaxItems=20
	// +listType=atomic
	// +optional
	PackageFields []string `json:"packageFields,omitempty"`
}

// CatalogReference is a catalog and its version.
type CatalogReference struct {
	// path is the module path of the catalog with its major version, such as
	// opmodel.dev/catalogs/opm@v5.
	// +required
	Path string `json:"path"`

	// version is the release of the catalog, such as v5.0.0.
	// +required
	Version string `json:"version"`
}

// HistoryEntry captures a compact reconcile history record.
type HistoryEntry struct {
	// +optional
	Sequence int64 `json:"sequence,omitempty"`

	// +optional
	Action string `json:"action,omitempty"`

	// +optional
	Phase string `json:"phase,omitempty"`

	// +optional
	StartedAt *metav1.Time `json:"startedAt,omitempty"`

	// +optional
	FinishedAt *metav1.Time `json:"finishedAt,omitempty"`

	// +optional
	SourceDigest string `json:"sourceDigest,omitempty"`

	// +optional
	ConfigDigest string `json:"configDigest,omitempty"`

	// +optional
	RenderDigest string `json:"renderDigest,omitempty"`

	// +optional
	InventoryDigest string `json:"inventoryDigest,omitempty"`

	// +optional
	InventoryCount int64 `json:"inventoryCount,omitempty"`

	// +optional
	Message string `json:"message,omitempty"`
}

// RawValues stores arbitrary CUE/JSON-compatible values.
type RawValues struct {
	apiextensionsv1.JSON `json:",inline"`
}
