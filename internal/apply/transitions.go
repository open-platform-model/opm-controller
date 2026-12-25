package apply

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	ssaerrors "github.com/fluxcd/pkg/ssa/errors"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/apimachinery/pkg/util/wait"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/open-platform-model/library/opm/k8s/fieldowner"
	"github.com/open-platform-model/library/opm/k8s/labels"
)

// What a server-side apply cannot do on its own, and what has to be known
// before it writes anything. Preflight reads every object of an apply list and
// asks the API server for it as a dry run; Plan.Execute then removes the
// Secret keys, keeps the replica counts and replaces the finished Jobs that the
// apply itself could not.

const (
	// controllerFieldManager is the field manager the controller applies
	// with (NewResourceManager).
	controllerFieldManager = "opm-controller"

	// preflightParallelism bounds the reads and dry runs in flight.
	preflightParallelism = 8

	// replaceWait is how long the deletion of a replaced Job may take.
	replaceWait = 10 * time.Second
)

// fieldManagers are the names the OPM runtimes apply with.
func fieldManagers() []string { return []string{labels.ManagedByCLI, controllerFieldManager} }

// PreflightInput is what one apply is about to write.
type PreflightInput struct {
	// Resources is the apply list.
	Resources []*unstructured.Unstructured

	// Force is ApplyOptions.Force: an existing object refused only because a
	// field cannot change is recreated by the apply, except a Job.
	Force bool

	// Own reports whether an existing Job is this instance's to delete: it is
	// in the inventory, is not being taken in and carries no other owner.
	Own func(live *unstructured.Unstructured) bool

	// UnchangedTask reports whether the record says that the rendered Job is
	// the one that was applied. known is false without a record.
	UnchangedTask func(obj *unstructured.Unstructured) (unchanged, known bool)
}

// Plan is the outcome of a preflight that refused nothing.
type Plan struct {
	// Apply is the apply list without the Jobs that are left as they are.
	Apply []*unstructured.Unstructured

	// Replace are the live Jobs to delete before the apply.
	Replace []*unstructured.Unstructured

	// live are the objects that exist, by position in Apply.
	live []*unstructured.Unstructured
}

// RefusedError says that the API server refused objects of an apply list as a
// dry run, so that nothing was written.
type RefusedError struct {
	Messages []string
	errs     []error
}

// maxRefusedMessages bounds the objects a message names.
const maxRefusedMessages = 10

func (e *RefusedError) Error() string {
	shown := e.Messages
	more := ""
	if len(shown) > maxRefusedMessages {
		more = fmt.Sprintf("; and %d more", len(shown)-maxRefusedMessages)
		shown = shown[:maxRefusedMessages]
	}
	return fmt.Sprintf("%d object(s) refused, nothing was applied: %s%s", len(e.Messages), strings.Join(shown, "; "), more)
}

// Unwrap returns the API server's errors, so that a caller can ask for their
// status.
func (e *RefusedError) Unwrap() []error { return e.errs }

type preflight struct {
	live    *unstructured.Unstructured
	replace bool
	leave   bool
	message string
	err     error
}

// Preflight judges every object of in.Resources before the first write. reader
// reads live, with managed fields, and c sends the dry run; both act as the
// identity that applies.
//
// Every object is sent as the server-side apply the real one would be, as a
// dry run. What the API server refuses with a client error refuses the whole
// apply (*RefusedError), which names every refused object. An object that
// cannot be judged alone does not: a kind a CustomResourceDefinition of the
// same apply defines, an object in a namespace the same apply creates, a
// webhook without dry-run support, a refusal for missing rights when the apply
// itself holds RBAC objects, and any error that is no refusal.
//
// A batch/v1 Job that the API server refuses to update because a field cannot
// change is left alone when the task did not change, replaced when it changed,
// is finished and is the instance's own, and refuses the apply otherwise.
func Preflight(ctx context.Context, reader client.Reader, c client.Client, in PreflightInput) (*Plan, error) {
	around := surroundingsOf(in.Resources)
	results := make([]preflight, len(in.Resources))
	slots := make(chan struct{}, preflightParallelism)
	done := make(chan struct{})
	for i := range in.Resources {
		slots <- struct{}{}
		go func(i int) {
			defer func() { <-slots; done <- struct{}{} }()
			results[i] = judgeBeforeApply(ctx, reader, c, in, around, in.Resources[i])
		}(i)
	}
	for range in.Resources {
		<-done
	}

	plan := &Plan{}
	refused := &RefusedError{}
	for i, r := range results {
		switch {
		case r.message != "":
			refused.Messages = append(refused.Messages, r.message)
			refused.errs = append(refused.errs, r.err)
		case r.leave:
		default:
			plan.Apply = append(plan.Apply, in.Resources[i])
			plan.live = append(plan.live, r.live)
			if r.replace {
				plan.Replace = append(plan.Replace, r.live)
			}
		}
	}
	if len(refused.Messages) > 0 {
		return nil, refused
	}
	return plan, nil
}

// surroundings is what the apply list itself brings into being.
type surroundings struct {
	all        []*unstructured.Unstructured
	namespaces map[string]bool
	rbac       bool
}

func surroundingsOf(resources []*unstructured.Unstructured) surroundings {
	s := surroundings{all: resources, namespaces: map[string]bool{}}
	for _, r := range resources {
		gvk := r.GroupVersionKind()
		if gvk.Group == "" && gvk.Kind == "Namespace" {
			s.namespaces[r.GetName()] = true
		}
		s.rbac = s.rbac || gvk.Group == "rbac.authorization.k8s.io"
	}
	return s
}

func judgeBeforeApply(
	ctx context.Context,
	reader client.Reader,
	c client.Client,
	in PreflightInput,
	around surroundings,
	obj *unstructured.Unstructured,
) preflight {
	result := preflight{}
	live := &unstructured.Unstructured{}
	live.SetGroupVersionKind(obj.GroupVersionKind())
	if err := reader.Get(ctx, client.ObjectKeyFromObject(obj), live); err == nil {
		result.live = live
	}

	err := c.Patch(ctx, obj.DeepCopy(), client.Apply, //nolint:staticcheck // the apply Flux sends
		client.FieldOwner(controllerFieldManager), client.ForceOwnership, client.DryRunAll)
	if err == nil || !refuses(err, around, obj) {
		return result
	}
	name := describeObject(obj)
	switch {
	case result.live != nil && isJob(obj) && isImmutableField(err):
		return judgeChangedJob(in, obj, result.live, err)
	case result.live != nil && !isJob(obj) && in.Force && ssaerrors.IsImmutableError(err):
		return result
	}
	result.message = name + ": " + err.Error()
	result.err = err
	return result
}

// judgeChangedJob decides about a live Job the API server refuses to update.
func judgeChangedJob(in PreflightInput, obj, live *unstructured.Unstructured, err error) preflight {
	result := preflight{live: live}
	if unchanged, known := in.UnchangedTask(obj); known && unchanged {
		result.leave = true
		return result
	}
	name := describeObject(obj)
	switch {
	case !in.Own(live):
		result.message = name + ": the task changed, and the Job in the cluster is not this instance's to delete: " + err.Error()
		result.err = err
	case !finished(live):
		result.message = name + ": the task changed and the old one still runs: wait until it has finished, " +
			"or delete the Job yourself"
		result.err = err
	default:
		result.replace = true
	}
	return result
}

// refuses reports whether err is a refusal of obj that the real apply would
// meet too.
func refuses(err error, around surroundings, obj *unstructured.Unstructured) bool {
	gvk := obj.GroupVersionKind()
	for gk := range crdKinds(around.all) {
		if gk.Group == gvk.Group && gk.Kind == gvk.Kind {
			return false
		}
	}
	if meta.IsNoMatchError(err) {
		return true
	}
	status, ok := errors.AsType[*apierrors.StatusError](err)
	if !ok {
		return false
	}
	code := status.ErrStatus.Code
	switch {
	case code < 400 || code >= 500 || apierrors.IsConflict(err) || apierrors.IsTooManyRequests(err):
		return false
	case strings.Contains(status.ErrStatus.Message, "does not support dry run"):
		return false
	case apierrors.IsNotFound(err) && around.namespaces[obj.GetNamespace()]:
		return false
	case apierrors.IsForbidden(err) && around.rbac:
		return false
	}
	return true
}

func isJob(obj *unstructured.Unstructured) bool {
	gvk := obj.GroupVersionKind()
	return gvk.Group == "batch" && gvk.Version == "v1" && gvk.Kind == "Job"
}

// isImmutableField reports whether the API server refused an update because a
// field cannot change.
func isImmutableField(err error) bool {
	return apierrors.IsInvalid(err) && strings.Contains(err.Error(), "field is immutable")
}

// finished reports whether the Job says that it is over: a condition Complete
// or Failed that is True.
func finished(job *unstructured.Unstructured) bool {
	conditions, _, _ := unstructured.NestedSlice(job.Object, "status", "conditions")
	return slices.ContainsFunc(conditions, func(c any) bool {
		condition, ok := c.(map[string]any)
		return ok && condition["status"] == string(metav1.ConditionTrue) &&
			(condition["type"] == "Complete" || condition["type"] == "Failed")
	})
}

func describeObject(obj *unstructured.Unstructured) string {
	if ns := obj.GetNamespace(); ns != "" {
		return obj.GetKind() + " " + ns + "/" + obj.GetName()
	}
	return obj.GetKind() + " " + obj.GetName()
}

// RemovedKeys names the data keys that Execute removed from one Secret.
type RemovedKeys struct {
	Secret string
	Keys   []string
}

// Executed says what Execute did.
type Executed struct {
	Removed  []RemovedKeys
	Replaced []string
}

// Execute does what the apply of the plan cannot, before it, for every object,
// also one that the apply will report as unchanged: it removes the Secret keys
// the render no longer has (the first apply of data drops the record they are
// found by), keeps the replica count of a workload that stops rendering it, and
// deletes the Jobs to replace.
func (p *Plan) Execute(ctx context.Context, reader client.Reader, c client.Client) (Executed, error) {
	var done Executed
	for i, obj := range p.Apply {
		input := fieldowner.Input{Live: p.live[i], Rendered: obj, Managers: fieldManagers()}
		if keys := fieldowner.RemovedSecretKeys(input); len(keys) > 0 {
			if err := removeKeys(ctx, c, p.live[i], keys); err != nil {
				return done, fmt.Errorf("removing key(s) %s of %s: %w", strings.Join(keys, ", "), describeObject(obj), err)
			}
			done.Removed = append(done.Removed, RemovedKeys{describeObject(obj), keys})
		}
		if handover, ok := fieldowner.HandOverReplicas(input); ok {
			if err := c.Patch(ctx, handover.Apply, client.Apply, //nolint:staticcheck // a server-side apply
				client.FieldOwner(handover.Manager)); err != nil {
				return done, fmt.Errorf("keeping the replica count of %s: %w", describeObject(obj), err)
			}
		}
	}
	for _, job := range p.Replace {
		if err := deleteJob(ctx, reader, c, job); err != nil {
			return done, fmt.Errorf("replacing %s: %w", describeObject(job), err)
		}
		done.Replaced = append(done.Replaced, describeObject(job))
	}
	return done, nil
}

// removeKeys removes keys from the data of the Secret that was read, and from
// no other version of it.
func removeKeys(ctx context.Context, c client.Client, live *unstructured.Unstructured, keys []string) error {
	data := make([]string, len(keys))
	for i, k := range keys {
		data[i] = fmt.Sprintf("%q:null", k)
	}
	patch := fmt.Sprintf(`{"metadata":{"resourceVersion":%q},"data":{%s}}`,
		live.GetResourceVersion(), strings.Join(data, ","))
	return c.Patch(ctx, live.DeepCopy(), client.RawPatch(types.MergePatchType, []byte(patch)),
		client.FieldOwner(controllerFieldManager))
}

// deleteJob deletes the Job that was judged, with its pods, and waits until it
// is gone.
func deleteJob(ctx context.Context, reader client.Reader, c client.Client, job *unstructured.Unstructured) error {
	uid, version := job.GetUID(), job.GetResourceVersion()
	err := c.Delete(ctx, job.DeepCopy(),
		client.Preconditions{UID: &uid, ResourceVersion: &version},
		client.PropagationPolicy(metav1.DeletePropagationBackground))
	if err != nil && !apierrors.IsNotFound(err) {
		return err
	}
	current := job.DeepCopy()
	return wait.PollUntilContextTimeout(ctx, 100*time.Millisecond, replaceWait, true, func(ctx context.Context) (bool, error) {
		err := reader.Get(ctx, client.ObjectKeyFromObject(job), current)
		if apierrors.IsNotFound(err) {
			return true, nil
		}
		return false, err
	})
}
