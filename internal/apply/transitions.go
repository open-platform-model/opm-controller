package apply

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"

	fluxssa "github.com/fluxcd/pkg/ssa"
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
	"github.com/open-platform-model/library/opm/k8s/ownership"
)

// What a server-side apply cannot do on its own, and what has to be known
// before it writes anything. Preflight reads every object of an apply list and
// asks the API server for it as a dry run; Plan.TakeBack takes over the list
// entries that make the API server refuse one; Plan.Run then removes the
// Secret keys, keeps the replica counts and replaces the finished Jobs that the
// apply itself could not, and applies.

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

	// Render is the whole render, which Resources is a part of or all of.
	Render []*unstructured.Unstructured

	// Force is ApplyOptions.Force: an existing object refused only because a
	// field cannot change is recreated by the apply, except a Job and an
	// object that is marked to stay.
	Force bool

	// Own reports whether an existing Job is this instance's to delete: it is
	// in the inventory, is not being taken in and carries no other owner.
	Own func(live *unstructured.Unstructured) bool

	// UnchangedTask reports whether the record says that the rendered Job is
	// the one that was applied. known is false without a record.
	UnchangedTask func(obj *unstructured.Unstructured) (unchanged, known bool)

	// From reports whether entries of a program may be taken over. Nil means
	// kubectl.
	From func(manager string) bool
}

// Plan is the outcome of a preflight that refused nothing.
type Plan struct {
	// Apply is the apply list without the Jobs that are left as they are. An
	// object whose render would take over a keep mark that a user set by hand
	// is in it as a copy without that annotation.
	Apply []*unstructured.Unstructured

	// Replace are the live Jobs to delete before the apply.
	Replace []*unstructured.Unstructured

	// InvalidMarks names the judged objects whose keep mark has a value that
	// is not allowed after the apply, a Job that is left as it is included.
	// TakeBack adds the objects that it takes something over on.
	InvalidMarks []InvalidMark

	// rendered are the objects as the render has them, by position in Apply.
	rendered []*unstructured.Unstructured

	// live are the objects that exist, by position in Apply.
	live []*unstructured.Unstructured

	// open are the takeovers that have to happen before the apply, by
	// position in Apply. TakeBack makes them.
	open []*fieldowner.Takeover

	// heldBy ends the error of an object whose apply another program's entry
	// can still refuse, by position in Apply.
	heldBy []string

	// judge asks the API server about one object again. It counts every
	// refusal, also one that Force would answer.
	judge func(ctx context.Context, reader client.Reader, c client.Client, obj *unstructured.Unstructured) preflight

	// inTurns says that some object got a server error that was accepted
	// because the render brings a webhook: Run then handles one object after
	// the other.
	inTurns bool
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
	return listed("%d object(s) refused, nothing was applied: %s", e.Messages)
}

// listed fills format with the number of messages and the first of them.
func listed(format string, messages []string) string {
	shown, more := messages, ""
	if len(shown) > maxRefusedMessages {
		more = fmt.Sprintf("; and %d more", len(shown)-maxRefusedMessages)
		shown = shown[:maxRefusedMessages]
	}
	return fmt.Sprintf(format, len(messages), strings.Join(shown, "; ")+more)
}

// Unwrap returns the API server's errors, so that a caller can ask for their
// status.
func (e *RefusedError) Unwrap() []error { return e.errs }

// UnansweredError says that the API server gave no verdict on objects of an
// apply list (a server error, a throttle, a timeout, a broken connection), so
// that nothing was written. The same apply is worth trying again.
type UnansweredError struct {
	Messages []string
	errs     []error
}

func (e *UnansweredError) Error() string {
	return listed("%d object(s) got no answer from the API server, nothing was applied: %s", e.Messages)
}

// Unwrap returns the errors of the requests.
func (e *UnansweredError) Unwrap() []error { return e.errs }

type preflight struct {
	// accepted marks a server error that does not stop the apply.
	accepted bool
	// unanswered is set in place of message when there is no verdict.
	unanswered string
	live       *unstructured.Unstructured
	// send is the object as the apply sends it (withoutLostMark).
	send    *unstructured.Unstructured
	replace bool
	leave   bool
	message string
	err     error
	// annotations are those the object has after the apply.
	annotations map[string]string

	// open is the takeover after which the API server accepts the object; err
	// is its refusal until then.
	open *fieldowner.Takeover
	// denied says that a 403 was let pass, with the answer in err.
	denied bool
	// heldBy names what another program holds in the way of an object that was
	// let pass, to end the error of its apply.
	heldBy string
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
// A refusal for a list entry that kubectl or the CLI holds, and that the render
// does not have, refuses nothing by itself: the object is left open in the
// plan, for Plan.TakeBack. That comes before Force is considered. When another
// object is refused, the open objects count as refused, so that nothing is
// taken over for an apply that stops. Beside an open object, only a missing
// right is let pass of what the API server said no to. A refusal for an entry
// of another program names that program.
//
// A dry run without an answer refuses the apply too (*UnansweredError), with
// one exception: a render that holds a webhook configuration, an APIService
// or a CustomResourceDefinition with a conversion webhook must be able to
// repair the server behind it, so a server error there counts as no verdict.
//
// A batch/v1 Job that the API server refuses to update because a field cannot
// change is left alone when the task did not change, replaced when it changed,
// is finished and is the instance's own, and refuses the apply otherwise.
//
// Under in.Force, an object of another kind that the apply would delete and
// create again refuses the apply when it is marked with opmodel.dev/keep, in
// the cluster or in the render (*MarkedKeptError within the *RefusedError).
func Preflight(ctx context.Context, reader client.Reader, c client.Client, in PreflightInput) (*Plan, error) {
	around := surroundingsOf(in.Resources)
	around.webhook = bringsWebhook(in.Render)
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

	opens := slices.ContainsFunc(results, func(r preflight) bool { return r.open != nil })
	if opens {
		for i := range results {
			results[i].refuseWhatPassed(in.Resources[i])
		}
	}
	stops := slices.ContainsFunc(results, func(r preflight) bool { return r.message != "" })

	plan := &Plan{judge: func(ctx context.Context, reader client.Reader, c client.Client, obj *unstructured.Unstructured) preflight {
		again := in
		again.Force = false
		return judgeBeforeApply(ctx, reader, c, again, around, obj)
	}}
	refused := &RefusedError{}
	unanswered := &UnansweredError{}
	for i, r := range results {
		switch {
		case r.open != nil && stops:
			refused.Messages = append(refused.Messages, describeObject(in.Resources[i])+": "+r.err.Error())
			refused.errs = append(refused.errs, r.err)
		case r.unanswered != "":
			unanswered.Messages = append(unanswered.Messages, r.unanswered)
			unanswered.errs = append(unanswered.errs, r.err)
		case r.message != "":
			refused.Messages = append(refused.Messages, r.message)
			refused.errs = append(refused.errs, r.err)
		case r.leave:
			plan.InvalidMarks = append(plan.InvalidMarks, invalidMarksAfter(in.Resources[i], r.annotations)...)
		default:
			if r.open == nil {
				// TakeBack names the mark of an open object, from the dry run
				// that the API server then answers.
				plan.InvalidMarks = append(plan.InvalidMarks, invalidMarksAfter(in.Resources[i], r.annotations)...)
			}
			plan.inTurns = plan.inTurns || r.accepted
			plan.Apply = append(plan.Apply, r.send)
			plan.rendered = append(plan.rendered, in.Resources[i])
			plan.live = append(plan.live, r.live)
			plan.open = append(plan.open, r.open)
			plan.heldBy = append(plan.heldBy, r.heldBy)
			if r.replace {
				plan.Replace = append(plan.Replace, r.live)
			}
		}
	}
	if len(refused.Messages) > 0 {
		return nil, refused
	}
	if len(unanswered.Messages) > 0 {
		return nil, unanswered
	}
	return plan, nil
}

// surroundings is what the apply list itself brings into being.
type surroundings struct {
	all        []*unstructured.Unstructured
	namespaces map[string]bool
	rbac       bool
	// webhook says that the render serves a webhook of the API server.
	webhook bool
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

// refuseWhatPassed turns an object that was let pass, although the API server
// said no to it, into a refused one. It is for an apply that would take
// something over: that one must not begin with a refusal known to come. Only a
// missing right stays let pass, because the apply itself may grant it.
func (r *preflight) refuseWhatPassed(obj *unstructured.Unstructured) {
	if r.heldBy == "" && (!r.denied || missingRight(r.err)) {
		return
	}
	r.message = describeObject(obj) + ": " + r.err.Error() + r.heldBy
}

// missingRight reports whether err, a 403, says that the identity lacks a
// right. A policy, a webhook and a quota answer with the same status, and only
// the text tells them apart.
func missingRight(err error) bool {
	return missingRightText.MatchString(err.Error())
}

// missingRightText matches the refusal of the authorizer and that of a role
// which grants more than the identity holds.
var missingRightText = regexp.MustCompile(
	`(?i)user "[^"]*" (cannot \S+ resource "|\(groups=.*\) is attempting to grant RBAC permissions not currently held)`)

func judgeBeforeApply(
	ctx context.Context,
	reader client.Reader,
	c client.Client,
	in PreflightInput,
	around surroundings,
	obj *unstructured.Unstructured,
) preflight {
	result, unread := preflight{}, false
	live := &unstructured.Unstructured{}
	live.SetGroupVersionKind(obj.GroupVersionKind())
	switch err := reader.Get(ctx, client.ObjectKeyFromObject(obj), live); {
	case err == nil:
		result.live = live
	case apierrors.IsNotFound(err), meta.IsNoMatchError(err):
	case exempt(err, around, obj):
		unread = true
	case around.webhook && serverError(err) && !hasTransition(obj):
		unread, result.accepted = true, true
	default:
		// Without the live object no removed key is found, and the apply
		// would drop the record they are found by.
		return noVerdict(obj, err)
	}

	rendered := obj
	obj = withoutLostMark(result.live, obj, unread)
	result.send = obj
	asked, _ := keepUnmanaged(result.live, obj)
	result.annotations = expectedAnnotations(result.live, asked)
	applied, err := dryRun(ctx, c, asked)
	if err == nil {
		result.annotations = applied.GetAnnotations()
		return result
	}
	move, heldBy := answerRefusal(result.live, asked, err, in.From)
	if move != nil {
		result.open, result.err = move, err
		return result
	}
	switch {
	case exempt(err, around, obj):
		if apierrors.IsForbidden(err) {
			result.denied, result.err = true, err
		}
		return result
	case around.webhook && serverError(err):
		result.accepted, result.heldBy, result.err = true, heldByNote(heldBy), err
		return result
	case len(heldBy) > 0 && !apierrors.IsInvalid(err):
		// A verdict, whatever the class of the status says.
	case !refuses(err):
		return noVerdict(obj, err)
	case result.live != nil && isJob(obj) && isImmutableField(err):
		return judgeChangedJob(ctx, c, in, around, rendered, result.live, err)
	case result.live != nil && !isJob(obj) && in.Force && ssaerrors.IsImmutableError(err):
		if kept := markedKept(objectOf(obj), err, result.live.GetAnnotations(), obj.GetAnnotations()); kept != nil {
			result.message, result.err = kept.Error()+heldByNote(heldBy), kept
		}
		return result
	}
	result.message = describeObject(obj) + ": " + err.Error() + heldByNote(heldBy)
	if asked != obj && apierrors.IsInvalid(err) {
		result.message += " (the object keeps fields that it names in " + labels.AnnotationUnmanagedFields +
			": look there first)"
	}
	result.err = err
	return result
}

// expectedAnnotations returns the annotations obj has after the apply, as far
// as they are known without the answer of a dry run: those of the cluster and
// over them the rendered ones.
func expectedAnnotations(live, obj *unstructured.Unstructured) map[string]string {
	annotations := map[string]string{}
	if live != nil {
		maps.Copy(annotations, live.GetAnnotations())
	}
	maps.Copy(annotations, obj.GetAnnotations())
	return annotations
}

// judgeNewJob asks, before the old Job is deleted, whether the cluster would
// accept the new one, under another name: what acts on creation only does not
// judge an update.
func judgeNewJob(
	ctx context.Context,
	c client.Client,
	around surroundings,
	obj, live *unstructured.Unstructured,
) preflight {
	const suffix, longest = "-opm-check", 63
	probe := obj.DeepCopy()
	name := obj.GetName()
	probe.SetName(strings.TrimRight(name[:min(len(name), longest-len(suffix))], "-.") + suffix)
	// The new Job is another object: a mark set by hand on the old one is
	// gone with it.
	result := preflight{live: live, send: obj, replace: true, annotations: obj.GetAnnotations()}
	_, err := dryRun(ctx, c, probe)
	switch {
	case err == nil:
		return result
	case exempt(err, around, obj):
		if apierrors.IsForbidden(err) {
			result.denied, result.err = true, err
		}
		return result
	case around.webhook && serverError(err):
		result.accepted = true
		return result
	case !refuses(err):
		return noVerdict(obj, err)
	}
	return preflight{
		message: describeObject(obj) + ": the task changed and the API server refuses the new Job, " +
			"so the old one is kept: " + err.Error(),
		err: err,
	}
}

// serverError reports whether the API server answered with a status of the
// 500 class. A request that got no answer at all is none.
func serverError(err error) bool {
	status, ok := errors.AsType[*apierrors.StatusError](err)
	return ok && status.ErrStatus.Code >= 500 && status.ErrStatus.Code < 600
}

// hasTransition reports whether Plan.Run may have something to do for obj that
// needs the live object.
func hasTransition(obj *unstructured.Unstructured) bool {
	gvk := obj.GroupVersionKind()
	return isJob(obj) || (gvk.Group == "" && gvk.Kind == "Secret") ||
		(gvk.Group == "apps" && (gvk.Kind == "Deployment" || gvk.Kind == "StatefulSet"))
}

// bringsWebhook reports whether render holds something the API server calls
// while it judges or converts objects.
func bringsWebhook(render []*unstructured.Unstructured) bool {
	return slices.ContainsFunc(render, func(o *unstructured.Unstructured) bool {
		gvk := o.GroupVersionKind()
		switch gvk.Group + "/" + gvk.Kind {
		case "admissionregistration.k8s.io/ValidatingWebhookConfiguration",
			"admissionregistration.k8s.io/MutatingWebhookConfiguration",
			"apiregistration.k8s.io/APIService":
			return true
		case "apiextensions.k8s.io/CustomResourceDefinition":
			strategy, _, _ := unstructured.NestedString(o.Object, "spec", "conversion", "strategy")
			return strategy == "Webhook"
		}
		return false
	})
}

func noVerdict(obj *unstructured.Unstructured, err error) preflight {
	return preflight{unanswered: describeObject(obj) + ": " + err.Error(), err: err}
}

// judgeChangedJob decides about a live Job the API server refuses to update.
// obj is the Job as the render has it: a new one gets the mark of the module,
// whatever somebody set by hand on the old one.
func judgeChangedJob(
	ctx context.Context,
	c client.Client,
	in PreflightInput,
	around surroundings,
	obj, live *unstructured.Unstructured,
	err error,
) preflight {
	result := preflight{live: live, annotations: live.GetAnnotations()}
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
		return judgeNewJob(ctx, c, around, obj, live)
	}
	return result
}

// exempt reports whether obj cannot be judged alone, so that err says nothing
// about the real apply.
func exempt(err error, around surroundings, obj *unstructured.Unstructured) bool {
	gvk := obj.GroupVersionKind()
	for gk := range crdKinds(around.all) {
		if gk.Group == gvk.Group && gk.Kind == gvk.Kind {
			return true
		}
	}
	return strings.Contains(err.Error(), "does not support dry run") ||
		(apierrors.IsNotFound(err) && around.namespaces[obj.GetNamespace()]) ||
		(apierrors.IsForbidden(err) && around.rbac)
}

// refuses reports whether err is a verdict against the object: a client error
// other than a conflict or a throttle, or a kind the cluster does not serve.
func refuses(err error) bool {
	if meta.IsNoMatchError(err) {
		return true
	}
	status, ok := errors.AsType[*apierrors.StatusError](err)
	if !ok {
		return false
	}
	code := status.ErrStatus.Code
	return code >= 400 && code < 500 && !apierrors.IsConflict(err) && !apierrors.IsTooManyRequests(err)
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

// Created reports whether the Job of that name in the apply list exists now
// and did not exist when the plan was made, or has another UID: the apply that
// followed the plan created it, also when it failed later.
func (p *Plan) Created(ctx context.Context, reader client.Reader, namespace, name string) bool {
	for i, obj := range p.Apply {
		if !isJob(obj) || obj.GetNamespace() != namespace || obj.GetName() != name {
			continue
		}
		current := &unstructured.Unstructured{}
		current.SetGroupVersionKind(obj.GroupVersionKind())
		if reader.Get(ctx, client.ObjectKeyFromObject(obj), current) != nil {
			return false
		}
		return p.live[i] == nil || p.live[i].GetUID() != current.GetUID()
	}
	return false
}

// AdoptedBy reports whether the adopt annotation of live names one of
// identities. The library's verdict reads it: asked for an object outside the
// inventory that no runtime manages, it allows an apply for that reason only.
func AdoptedBy(live *unstructured.Unstructured, identities []string) bool {
	bare := live.DeepCopy()
	bare.SetLabels(nil)
	bare.SetDeletionTimestamp(nil)
	return slices.ContainsFunc(identities, func(id string) bool {
		return id != "" && ownership.CanApply(ownership.ApplyInput{Live: bare, InstanceUUID: id}).Allowed()
	})
}

// RemovedKeys names the data keys that Run removed from one Secret.
type RemovedKeys struct {
	Secret string
	Keys   []string
}

// Executed says what Run did beside the apply.
type Executed struct {
	Removed  []RemovedKeys
	Replaced []string
}

// Run applies the plan and does what an apply cannot: it removes the Secret
// keys the render no longer has (the first apply of data drops the record they
// are found by), keeps the replica count of a workload that stops rendering it,
// and deletes the Jobs to replace.
//
// Normally that is done for every object, also one that the apply will report
// as unchanged, and then the whole list is applied in stages. When a server
// error was accepted because the render brings a webhook, one object follows
// the other in the order of the apply: each gets its own step right before its
// own apply, so that what the webhook can judge gets through and nothing is
// removed for an object that is then not applied. The errors are joined.
func (p *Plan) Run(
	ctx context.Context,
	reader client.Reader,
	c client.Client,
	rm *fluxssa.ResourceManager,
	opts ApplyOptions,
) (Executed, *ApplyResult, error) {
	var done Executed
	if len(p.Settled()) < len(p.Apply) {
		return done, nil, errStillTaken
	}
	opts.named = map[ownership.Object]bool{}
	for i, live := range p.live {
		if namesFields(live) {
			opts.named[objectOf(p.Apply[i])] = true
		}
	}
	ctx = keepRenderedMarks(ctx, p.rendered)
	if !p.inTurns {
		for i := range p.Apply {
			if err := p.prepare(ctx, reader, c, i, &done); err != nil {
				return done, nil, err
			}
		}
		result, err := Apply(ctx, rm, p.Apply, opts)
		if result != nil {
			result.Unmanaged = withoutComponentLines(result.Unmanaged)
		}
		return done, result, err
	}

	order := make([]*unstructured.Unstructured, len(p.Apply))
	copy(order, p.Apply)
	sort.Stable(fluxssa.SortableUnstructureds(order))
	total := &ApplyResult{}
	var failed []error
	for _, obj := range order {
		i := slices.Index(p.Apply, obj)
		if err := p.prepare(ctx, reader, c, i, &done); err != nil {
			failed = append(failed, err)
			continue
		}
		result, err := Apply(ctx, rm, []*unstructured.Unstructured{obj}, opts)
		if err != nil {
			failed = append(failed, fmt.Errorf("%w%s", err, p.heldBy[i]))
			continue
		}
		total.Created += result.Created
		total.Updated += result.Updated
		total.Unchanged += result.Unchanged
		total.Unmanaged = append(total.Unmanaged, result.Unmanaged...)
	}
	if len(failed) > 0 {
		return done, nil, errors.Join(failed...)
	}
	total.Unmanaged = withoutComponentLines(total.Unmanaged)
	return done, total, nil
}

// prepare does what has to happen before the apply of the object at i.
func (p *Plan) prepare(ctx context.Context, reader client.Reader, c client.Client, i int, done *Executed) error {
	obj := p.Apply[i]
	kept, _ := keepUnmanaged(p.live[i], obj)
	input := fieldowner.Input{Live: p.live[i], Rendered: kept, Managers: fieldManagers()}
	if keys := fieldowner.RemovedSecretKeys(input); len(keys) > 0 {
		if err := removeKeys(ctx, c, p.live[i], keys); err != nil {
			return fmt.Errorf("removing key(s) %s of %s: %w", strings.Join(keys, ", "), describeObject(obj), err)
		}
		done.Removed = append(done.Removed, RemovedKeys{describeObject(obj), keys})
	}
	if handover, ok := fieldowner.HandOverReplicas(input); ok {
		if err := c.Patch(ctx, handover.Apply, client.Apply, //nolint:staticcheck // a server-side apply
			client.FieldOwner(handover.Manager)); err != nil {
			return fmt.Errorf("keeping the replica count of %s: %w", describeObject(obj), err)
		}
	}
	if live := p.live[i]; live != nil && slices.Contains(p.Replace, live) {
		if err := deleteJob(ctx, reader, c, live); err != nil {
			return fmt.Errorf("replacing %s: %w", describeObject(live), err)
		}
		done.Replaced = append(done.Replaced, describeObject(live))
	}
	return nil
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
