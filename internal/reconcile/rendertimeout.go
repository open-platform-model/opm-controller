package reconcile

import (
	"errors"
	"fmt"
	"math/rand/v2"
	"time"

	"github.com/open-platform-model/opm-controller/internal/render"
)

// renderKey names one object for the render pool, so the pool can refuse a
// second render of an object whose timed-out render is still running.
func renderKey(kind, namespace, name string) string {
	return kind + "/" + namespace + "/" + name
}

// renderTimeoutMessage returns the RenderTimedOut message for an error from
// render.Slots.Run, and false when the error is not a render timeout.
func renderTimeoutMessage(err error, timeout time.Duration) (string, bool) {
	switch {
	case errors.Is(err, render.ErrRenderTimedOut):
		return fmt.Sprintf("render did not finish within %s; its render slot stays held until the render returns, "+
			"and --render-timeout sets the limit", timeout), true
	case errors.Is(err, render.ErrRenderStillRunning):
		return fmt.Sprintf("the previous render of this object did not finish within %s and is still running; no new render was started", timeout), true
	}
	return "", false
}

const (
	// reportWaitAfter is how long an object waits for a render slot before its
	// Ready message says so.
	reportWaitAfter = 5 * time.Second
	// reportWaitEvery bounds how often the status of one waiting object is
	// written again.
	reportWaitEvery = 30 * time.Second
	// slotRetry is the shortest delay after which an object that got no slot
	// asks again; up to as much is added at random.
	slotRetry = time.Second
)

func slotRetryDelay() time.Duration { return slotRetry + rand.N(slotRetry) }
