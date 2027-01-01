package apply

import (
	"context"
	"fmt"
	"strings"

	fluxssa "github.com/fluxcd/pkg/ssa"
)

// PutBack applies drifted objects again, so that they get the rendered values
// back. It is the apply of a normal reconcile, with what protects that one:
// nothing is written when the API server refuses the dry run, and a list entry
// in the way is taken only from a program that in.From allows. in.Force is not
// read: no object is deleted to make it anew.
//
// An error names what was taken over before it, because the next call finds
// nothing left to take.
func PutBack(ctx context.Context, rm *fluxssa.ResourceManager, in PreflightInput) error {
	in.Force = false
	c := rm.Client()
	plan, err := Preflight(ctx, c, c, in)
	if err != nil {
		return err
	}
	taken, err := plan.TakeBack(ctx, c, c)
	if err == nil && len(plan.Apply) > 0 {
		_, _, err = plan.Run(ctx, c, c, rm, ApplyOptions{})
	}
	if err != nil && len(taken) > 0 {
		names := make([]string, len(taken))
		for i, t := range taken {
			names[i] = t.String()
		}
		return fmt.Errorf("after taking over %s: %w", strings.Join(names, "; "), err)
	}
	return err
}
