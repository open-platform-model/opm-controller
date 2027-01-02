package apply

import (
	"context"
	"fmt"
	"slices"
	"strings"

	fluxssa "github.com/fluxcd/pkg/ssa"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"sigs.k8s.io/controller-runtime/pkg/client"
	logf "sigs.k8s.io/controller-runtime/pkg/log"
)

// PutBack applies drifted objects again, so that they get the rendered values
// back and lose what kubectl added (additionsTo). It is the apply of a normal
// reconcile, with what protects that one: nothing is written when the API
// server refuses the dry run, and a list entry in the way is taken only from a
// program that in.From allows. in.Force is not read: no object is deleted to
// make it anew. A claim that was made larger keeps its size.
//
// It returns the fields that it put back, as they were right before the apply:
// an object can be edited again after the caller compared it.
//
// An error names what was taken over before it, because the next call finds
// nothing left to take.
func PutBack(ctx context.Context, rm *fluxssa.ResourceManager, in PreflightInput) ([]ChangedField, error) {
	in.Force = false
	c := rm.Client()
	resources := make([]*unstructured.Unstructured, len(in.Resources))
	for i, obj := range in.Resources {
		resources[i] = keepGrownClaim(ctx, c, obj)
	}
	in.Resources = resources

	taken, changed, err := putBack(ctx, rm, in)
	if err != nil && len(taken) > 0 {
		names := make([]string, len(taken))
		for i, t := range taken {
			names[i] = t.String()
		}
		return nil, fmt.Errorf("after taking over %s: %w", strings.Join(names, "; "), err)
	}
	return changed, err
}

// putBack returns what it took over, and every field that it put back.
func putBack(ctx context.Context, rm *fluxssa.ResourceManager, in PreflightInput) ([]TakenBack, []ChangedField, error) {
	c := rm.Client()
	plan, err := Preflight(ctx, c, c, in)
	if err != nil {
		return nil, nil, err
	}
	taken, err := plan.TakeBack(ctx, c, c)
	if err != nil {
		return taken, nil, err
	}
	var changed []ChangedField
	for _, t := range taken {
		changed = append(changed, changedOf(t.Fields)...)
	}
	added := false
	for _, obj := range plan.Apply {
		if err := ctx.Err(); err != nil {
			return taken, nil, err
		}
		fields, err := takeAdditions(ctx, c, obj)
		if len(fields) > 0 {
			added = true
			taken = append(taken, TakenBack{Object: describeObject(obj), Fields: fields})
			for _, f := range changedOf(fields) {
				f.Added = true
				changed = append(changed, f)
			}
		}
		if err != nil {
			return taken, nil, fmt.Errorf("%s: %w", describeObject(obj), err)
		}
	}
	if added {
		// The apply now removes more than the one that was judged.
		if plan, err = Preflight(ctx, c, c, in); err != nil {
			return taken, nil, err
		}
		more, err := plan.TakeBack(ctx, c, c)
		taken = append(taken, more...)
		for _, t := range more {
			changed = append(changed, changedOf(t.Fields)...)
		}
		if err != nil {
			return taken, nil, err
		}
	}
	if len(plan.Apply) == 0 {
		return taken, nil, nil
	}
	for _, obj := range plan.Apply {
		changed = append(changed, changedValues(ctx, c, obj)...)
	}
	_, _, err = plan.Run(ctx, c, c, rm, ApplyOptions{})
	return taken, changed, err
}

// changedValues returns the fields of the render that differ in the live copy
// of obj. It only names them, so an error does not stop the apply that follows.
func changedValues(ctx context.Context, c client.Client, obj *unstructured.Unstructured) []ChangedField {
	_, fields, err := changedFields(ctx, c, obj, false)
	if err != nil {
		logf.FromContext(ctx).V(1).Info("Could not tell the fields that are put back", "reason", err.Error())
	}
	// What was added is named where it is taken over, with its program.
	return slices.DeleteFunc(fields, func(f ChangedField) bool { return f.Added })
}
