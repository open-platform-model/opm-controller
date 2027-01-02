package reconcile

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"slices"

	fluxssa "github.com/fluxcd/pkg/ssa"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	k8sinventory "github.com/open-platform-model/library/opm/k8s/inventory"
	"github.com/open-platform-model/library/opm/k8s/object"

	releasesv1alpha1 "github.com/open-platform-model/opm-controller/api/v1alpha1"
	"github.com/open-platform-model/opm-controller/internal/apply"
)

// A batch/v1 Job is a task that runs once. status.tasks records, for each one,
// what was applied of it: the digest of its identity and its whole spec, which
// the cli computes in the same way. Labels and annotations of the Job stay
// out, so a new module version alone changes nothing.

const jobKind = "Job"

func isTask(obj *unstructured.Unstructured) bool {
	gvk := obj.GroupVersionKind()
	return gvk.Group == "batch" && gvk.Version == "v1" && gvk.Kind == jobKind
}

// taskRecordOf returns the record of one rendered Job from its JSON, keeping
// every number as it is written there.
func taskRecordOf(rendered []byte) (releasesv1alpha1.TaskRecord, error) {
	var job map[string]any
	dec := json.NewDecoder(bytes.NewReader(rendered))
	dec.UseNumber()
	if err := dec.Decode(&job); err != nil {
		return releasesv1alpha1.TaskRecord{}, err
	}
	meta, _ := job["metadata"].(map[string]any)
	name, _ := meta["name"].(string)
	namespace, _ := meta["namespace"].(string)
	identity := map[string]any{"name": name}
	if namespace != "" {
		identity["namespace"] = namespace
	}
	task := map[string]any{"apiVersion": job["apiVersion"], "kind": job["kind"], "metadata": identity}
	if spec, ok := job["spec"]; ok {
		task["spec"] = spec
	}
	b, err := json.Marshal(task)
	if err != nil {
		return releasesv1alpha1.TaskRecord{}, err
	}
	digest, err := k8sinventory.RenderDigest([]object.Exported{{JSON: b}})
	if err != nil {
		return releasesv1alpha1.TaskRecord{}, err
	}
	return releasesv1alpha1.TaskRecord{Namespace: namespace, Name: name, Digest: digest}, nil
}

// tasksOf returns the records of the Jobs of an exported render.
func tasksOf(exported []object.Exported) ([]releasesv1alpha1.TaskRecord, error) {
	var out []releasesv1alpha1.TaskRecord
	for i := range exported {
		if !isTask(exported[i].Object) {
			continue
		}
		record, err := taskRecordOf(exported[i].JSON)
		if err != nil {
			return nil, fmt.Errorf("recording a Job: %w", err)
		}
		out = append(out, record)
	}
	return out, nil
}

func taskIn(records []releasesv1alpha1.TaskRecord, namespace, name string) (releasesv1alpha1.TaskRecord, bool) {
	i := slices.IndexFunc(records, func(r releasesv1alpha1.TaskRecord) bool {
		return r.Namespace == namespace && r.Name == name
	})
	if i < 0 {
		return releasesv1alpha1.TaskRecord{}, false
	}
	return records[i], true
}

// spentTasks returns the missing Jobs that must not be created again: the
// cluster removes them after they finish (ttlSecondsAfterFinished), and the
// render asks for nothing new. That is so when the whole render is the one
// last applied, whatever a record says (an older cli applies without writing
// one), and for a changed render when the Job's record is the rendered one.
func spentTasks(
	missing []*unstructured.Unstructured,
	rendered, recorded []releasesv1alpha1.TaskRecord,
	sameRender bool,
) []*unstructured.Unstructured {
	var spent []*unstructured.Unstructured
	for _, obj := range apply.Expired(missing) {
		now, known := taskIn(rendered, obj.GetNamespace(), obj.GetName())
		was, recordedBefore := taskIn(recorded, obj.GetNamespace(), obj.GetName())
		if sameRender || (recordedBefore && known && was.Digest == now.Digest) {
			spent = append(spent, obj)
		}
	}
	return spent
}

// recordTasks is status.tasks after a reconcile left the cluster holding
// rendered: the record of every rendered Job. A Job that was not written
// because another instance adopted it (skipped) keeps what was recorded.
func recordTasks(
	recorded, rendered []releasesv1alpha1.TaskRecord, skipped []*unstructured.Unstructured,
) []releasesv1alpha1.TaskRecord {
	var out []releasesv1alpha1.TaskRecord
	for _, task := range rendered {
		if slices.ContainsFunc(skipped, func(o *unstructured.Unstructured) bool {
			return isTask(o) && o.GetNamespace() == task.Namespace && o.GetName() == task.Name
		}) {
			was, ok := taskIn(recorded, task.Namespace, task.Name)
			if !ok {
				continue
			}
			task = was
		}
		out = append(out, task)
	}
	return sortedTasks(out)
}

// appliedTasks adds to recorded the Jobs of rendered that held reports the
// cluster to hold as rendered, after an apply that did not finish.
func appliedTasks(
	recorded, rendered []releasesv1alpha1.TaskRecord, held func(releasesv1alpha1.TaskRecord) bool,
) []releasesv1alpha1.TaskRecord {
	out := slices.Clone(recorded)
	for _, task := range rendered {
		if !held(task) {
			continue
		}
		out = slices.DeleteFunc(out, func(r releasesv1alpha1.TaskRecord) bool {
			return r.Namespace == task.Namespace && r.Name == task.Name
		})
		out = append(out, task)
	}
	return sortedTasks(out)
}

func sortedTasks(records []releasesv1alpha1.TaskRecord) []releasesv1alpha1.TaskRecord {
	slices.SortFunc(records, func(a, b releasesv1alpha1.TaskRecord) int {
		return cmp.Or(cmp.Compare(a.Namespace, b.Namespace), cmp.Compare(a.Name, b.Name))
	})
	return records
}

// heldTasks reports which of the Jobs that an apply was about to write the
// cluster holds as rendered: a dry-run that reads them unchanged. A failed
// dry-run says nothing.
func heldTasks(
	ctx context.Context, rm *fluxssa.ResourceManager, applyList []*unstructured.Unstructured,
) func(releasesv1alpha1.TaskRecord) bool {
	held := map[[2]string]bool{}
	for _, obj := range applyList {
		if !isTask(obj) {
			continue
		}
		applied, err := apply.AsApplied(ctx, rm.Client(), obj)
		if err != nil {
			continue
		}
		entry, _, _, err := rm.Diff(ctx, applied.DeepCopy(), fluxssa.DefaultDiffOptions())
		if err == nil && entry != nil && entry.Action == fluxssa.UnchangedAction {
			held[[2]string{obj.GetNamespace(), obj.GetName()}] = true
		}
	}
	return func(task releasesv1alpha1.TaskRecord) bool { return held[[2]string{task.Namespace, task.Name}] }
}
