package apply

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"
	logf "sigs.k8s.io/controller-runtime/pkg/log"

	"github.com/open-platform-model/library/opm/k8s/fieldowner"
)

const (
	// takeBackAttempts is how often TakeBack takes over one object that others
	// write in between.
	takeBackAttempts = 3

	// takeBackGrace is how long a takeover may still take after the controller
	// was told to stop: a request that is cut off can be stored all the same,
	// and nothing would name what it took.
	takeBackGrace = 10 * time.Second
)

// TakenBack is what an apply took over on one object, so that the API server
// no longer refuses it.
type TakenBack struct {
	// Object names the object as the messages do, such as Deployment shop/web.
	Object string
	Fields []fieldowner.TakenField
}

// String names the object, and each field with the program that held it.
func (t TakenBack) String() string { return t.Object + ": " + fieldList(t.Fields) }

// Short is String in at most limit characters: it ends after a whole field
// with the number of the others.
func (t TakenBack) Short(limit int) string {
	text := t.String()
	for n := len(t.Fields) - 1; len(text) > limit && n >= 0; n-- {
		text = fmt.Sprintf("%s: %s and %d more field(s)", t.Object, fieldList(t.Fields[:n]), len(t.Fields)-n)
		if n == 0 {
			text = fmt.Sprintf("%s: %d field(s)", t.Object, len(t.Fields))
		}
	}
	return text
}

func fieldList(fields []fieldowner.TakenField) string {
	texts := make([]string, len(fields))
	for i, f := range fields {
		texts[i] = fieldName(f.Field) + " from " + f.Manager
	}
	return strings.Join(texts, ", ")
}

// errStillTaken is the error of a plan that runs without its takeovers.
var errStillTaken = errors.New("the plan has objects that need a takeover first")

// answerRefusal asks the library what the apply of obj has to take over so
// that the API server accepts it. Every error is worth asking about: a node
// port that is there twice comes as an internal error. When only programs
// that from does not allow stand in the way, heldBy names what they hold. Nil
// allows kubectl.
func answerRefusal(
	live, obj *unstructured.Unstructured, refusal error, from func(manager string) bool,
) (move *fieldowner.Takeover, heldBy []fieldowner.TakenField) {
	if from == nil {
		from = fieldowner.Kubectl
	}
	if found, ok := takeoverFrom(live, obj, refusal, from); ok {
		return &found, nil
	}
	found, ok := takeoverFrom(live, obj, refusal, func(string) bool { return true })
	if !ok {
		return nil, nil
	}
	for _, f := range found.Fields {
		if !from(f.Manager) && !slices.Contains(fieldManagers(), f.Manager) {
			heldBy = append(heldBy, f)
		}
	}
	return nil, heldBy
}

// takeoverFrom asks the library which entries of the programs that from
// allows stand in the way of obj.
func takeoverFrom(
	live, obj *unstructured.Unstructured, refusal error, from func(manager string) bool,
) (fieldowner.Takeover, bool) {
	return fieldowner.TakeOverRefused(fieldowner.TakeoverInput{
		Input:   fieldowner.Input{Live: live, Rendered: obj, Managers: fieldManagers()},
		Owner:   controllerFieldManager,
		Refusal: refusal,
		From:    from,
	})
}

// heldByNote ends the refusal of an object with what other programs hold.
func heldByNote(heldBy []fieldowner.TakenField) string {
	if len(heldBy) == 0 {
		return ""
	}
	held := make([]string, len(heldBy))
	for i, f := range heldBy {
		held[i] = f.Manager + " holds " + fieldName(f.Field)
	}
	return " (" + strings.Join(held, ", ") + ", which the module does not have)"
}

// Settled returns the objects of the plan that need no takeover. What can
// still refuse the apply is asked about them before TakeBack.
func (p *Plan) Settled() []*unstructured.Unstructured {
	settled := make([]*unstructured.Unstructured, 0, len(p.Apply))
	for i, obj := range p.Apply {
		if p.open[i] == nil {
			settled = append(settled, obj)
		}
	}
	return settled
}

// TakeBack takes over the ownership of what stands in the way of the objects
// that Preflight found refused for it, and asks the API server about them
// again. It changes no value. It returns what it took also with an error:
// *RefusedError when the API server refuses an object for another reason,
// *UnansweredError when there is no verdict, when others keep writing the
// object, or when ctx ends. A plan without such objects sends nothing.
func (p *Plan) TakeBack(ctx context.Context, reader client.Reader, c client.Client) ([]TakenBack, error) {
	var taken []TakenBack
	for i, obj := range p.Apply {
		if p.open[i] == nil {
			continue
		}
		if err := ctx.Err(); err != nil {
			return taken, unansweredBy(noVerdict(obj, err))
		}
		fields, result := p.takeBackOne(ctx, reader, c, i)
		if len(fields) > 0 {
			taken = append(taken, TakenBack{Object: describeObject(obj), Fields: fields})
		}
		switch {
		case result.unanswered != "":
			return taken, unansweredBy(result)
		case result.denied:
			// The takeover wrote this object, so what denies it now is no right
			// that the apply could bring.
			return taken, &RefusedError{Messages: []string{describeObject(obj) + ": " + result.err.Error()}, errs: []error{result.err}}
		case result.message != "":
			return taken, &RefusedError{Messages: []string{result.message}, errs: []error{result.err}}
		}
		p.open[i], p.live[i], p.heldBy[i] = nil, result.live, result.heldBy
		p.inTurns = p.inTurns || result.accepted
		if result.send != nil {
			// A keep mark that was set or taken off by hand since the preflight
			// counts too.
			p.Apply[i] = result.send
		}
		p.InvalidMarks = append(p.InvalidMarks, invalidMarksAfter(p.rendered[i], result.annotations)...)
	}
	return taken, nil
}

func unansweredBy(result preflight) error {
	return &UnansweredError{Messages: []string{result.unanswered}, errs: []error{result.err}}
}

// takeBackOne takes over the object at i until the API server accepts it. A
// takeover holds only for the object that was read, so each further one starts
// from a new read and a new dry run.
func (p *Plan) takeBackOne(ctx context.Context, reader client.Reader, c client.Client, i int) ([]fieldowner.TakenField, preflight) {
	obj, live, move := p.rendered[i], p.live[i], p.open[i]
	var fields []fieldowner.TakenField
	for attempt := 1; ; attempt++ {
		err := sendTakeover(ctx, c, live, move)
		if err != nil && !refuses(err) && takeoverStored(ctx, reader, live, move) {
			err = nil
		}
		switch {
		case err == nil:
			for _, f := range move.Fields {
				logf.FromContext(ctx).Info("Took a list entry back", "kind", obj.GetKind(),
					"namespace", obj.GetNamespace(), "name", obj.GetName(), "field", fieldName(f.Field), "manager", f.Manager)
				if !slices.Contains(fields, f) {
					fields = append(fields, f)
				}
			}
		case !apierrors.IsConflict(err) && !apierrors.IsNotFound(err):
			// It may still be stored later, and then the next apply finds
			// nothing to take. So the error names the fields.
			err = fmt.Errorf("taking back %s: %w", fieldList(move.Fields), err)
			if refuses(err) {
				return fields, preflight{message: describeObject(obj) + ": " + err.Error(), err: err}
			}
			return fields, noVerdict(obj, err)
		}
		result := p.judge(ctx, reader, c, obj)
		if result.open == nil {
			return fields, result
		}
		if attempt == takeBackAttempts {
			return fields, noVerdict(obj, fmt.Errorf("another program kept changing it: %w", result.err))
		}
		live, move = result.live, result.open
	}
}

// sendTakeover writes the ownership that move sets, on the object that was
// read. It is finished also when ctx ends.
func sendTakeover(ctx context.Context, c client.Client, live *unstructured.Unstructured, move *fieldowner.Takeover) error {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), takeBackGrace)
	defer cancel()
	return c.Patch(ctx, live.DeepCopy(), client.RawPatch(types.MergePatchType, move.Patch),
		client.FieldOwner(controllerFieldManager))
}

// takeoverStored reports whether the API server stored move although its answer
// says otherwise or was lost. A client that sends a request again after a lost
// answer gets a conflict with its own write. It reads the object also when ctx
// ends. When it cannot tell, the answer is no.
func takeoverStored(ctx context.Context, reader client.Reader, before *unstructured.Unstructured, move *fieldowner.Takeover) bool {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), takeBackGrace)
	defer cancel()
	now, want := &unstructured.Unstructured{}, &unstructured.Unstructured{}
	now.SetGroupVersionKind(before.GroupVersionKind())
	if json.Unmarshal(move.Patch, &want.Object) != nil ||
		reader.Get(ctx, client.ObjectKeyFromObject(before), now) != nil || now.GetUID() != before.GetUID() {
		return false
	}
	// A field that a program held and move takes from it must be gone there and
	// must stand with the controller, which may have shared it before. Whole
	// entries are not compared: others may have written in between.
	had, wanted, has := managedPaths(before), managedPaths(want), managedPaths(now)
	const owner = controllerFieldManager + "/" + string(metav1.ManagedFieldsOperationApply)
	taken := 0
	for program, paths := range had {
		for path := range paths {
			if wanted[program][path] {
				continue
			}
			if has[program][path] || (wanted[owner][path] && !has[owner][path]) {
				return false
			}
			taken++
		}
	}
	return taken > 0
}

// managedPaths returns the paths of the fields of obj that each program holds,
// by its name and the way it writes.
func managedPaths(obj *unstructured.Unstructured) map[string]map[string]bool {
	held := map[string]map[string]bool{}
	for _, m := range obj.GetManagedFields() {
		if m.FieldsV1 == nil || m.Subresource != "" {
			continue
		}
		program := m.Manager + "/" + string(m.Operation)
		if held[program] == nil {
			held[program] = map[string]bool{}
		}
		var fields map[string]any
		if json.Unmarshal(m.FieldsV1.GetRawBytes(), &fields) == nil {
			addPaths(held[program], "", fields)
		}
	}
	return held
}

// addPaths adds the paths that have nothing below them. The ones above do not
// count: they come back with any other field that the same program writes.
func addPaths(paths map[string]bool, at string, fields map[string]any) {
	for key, below := range fields {
		path := at + "\n" + key
		if deeper, ok := below.(map[string]any); ok && len(deeper) > 0 {
			addPaths(paths, path, deeper)
			continue
		}
		paths[path] = true
	}
}
