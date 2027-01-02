package apply

import (
	"context"
	"fmt"
	"strings"

	fluxssa "github.com/fluxcd/pkg/ssa"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
)

// PutBack applies drifted objects again, so that they get the rendered values
// back and lose what kubectl added (additionsTo). It is the apply of a normal
// reconcile, with what protects that one: nothing is written when the API
// server refuses the dry run, and a list entry in the way is taken only from a
// program that in.From allows. in.Force is not read: no object is deleted to
// make it anew. A claim that was made larger keeps its size.
//
// An error names what was taken over before it, because the next call finds
// nothing left to take.
func PutBack(ctx context.Context, rm *fluxssa.ResourceManager, in PreflightInput) error {
	in.Force = false
	c := rm.Client()
	resources := make([]*unstructured.Unstructured, len(in.Resources))
	for i, obj := range in.Resources {
		resources[i] = keepGrownClaim(ctx, c, obj)
	}
	in.Resources = resources

	taken, err := putBack(ctx, rm, in)
	if err != nil && len(taken) > 0 {
		names := make([]string, len(taken))
		for i, t := range taken {
			names[i] = t.String()
		}
		return fmt.Errorf("after taking over %s: %w", strings.Join(names, "; "), err)
	}
	return err
}

func putBack(ctx context.Context, rm *fluxssa.ResourceManager, in PreflightInput) ([]TakenBack, error) {
	c := rm.Client()
	plan, err := Preflight(ctx, c, c, in)
	if err != nil {
		return nil, err
	}
	taken, err := plan.TakeBack(ctx, c, c)
	if err != nil {
		return taken, err
	}
	added := false
	for _, obj := range plan.Apply {
		if err := ctx.Err(); err != nil {
			return taken, err
		}
		fields, err := takeAdditions(ctx, c, obj)
		if len(fields) > 0 {
			added = true
			taken = append(taken, TakenBack{Object: describeObject(obj), Fields: fields})
		}
		if err != nil {
			return taken, fmt.Errorf("%s: %w", describeObject(obj), err)
		}
	}
	if added {
		// The apply now removes more than the one that was judged.
		if plan, err = Preflight(ctx, c, c, in); err != nil {
			return taken, err
		}
		more, err := plan.TakeBack(ctx, c, c)
		taken = append(taken, more...)
		if err != nil {
			return taken, err
		}
	}
	if len(plan.Apply) == 0 {
		return taken, nil
	}
	_, _, err = plan.Run(ctx, c, c, rm, ApplyOptions{})
	return taken, err
}
