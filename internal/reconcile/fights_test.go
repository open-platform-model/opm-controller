package reconcile

import (
	"testing"
	"time"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	"github.com/open-platform-model/opm-controller/internal/livewatch"
)

// fought plays a program that sets its value again right after each undo, and
// returns the times of the undos, and when the controller gave in.
func fought(f *fights, obj *unstructured.Unstructured, now time.Time) (undos []time.Duration, end time.Duration) {
	id, start := livewatch.ObjectOf(obj), now
	for range 100 {
		switch f.differs(obj, "Deployment shop/web", ".spec.replicas changed by hpa", []string{".spec.replicas"}, now) {
		case undoNow:
			undos = append(undos, now.Sub(start))
			f.setUndone(id, []string{".spec.replicas"}, now)
		case undoLater:
			now = now.Add(f.next(now))
		case giveUp, gaveUp:
			return undos, now.Sub(start)
		}
	}
	return undos, 0
}

func aDeployment() *unstructured.Unstructured {
	return &unstructured.Unstructured{Object: map[string]any{
		"apiVersion": "apps/v1", "kind": "Deployment",
		"metadata": map[string]any{"name": "web", "namespace": "shop"},
	}}
}

func TestAFightWithoutSettings(t *testing.T) {
	undos, _ := fought(newFights(UndoLimits{}, false), aDeployment(), time.Now())
	if len(undos) != 20 {
		t.Fatalf("%d undos, want 20", len(undos))
	}
	for i, want := range []time.Duration{0, 10 * time.Second, 30 * time.Second, 70 * time.Second} {
		if undos[i] != want {
			t.Errorf("undo %d came after %s, want %s", i+1, undos[i], want)
		}
	}
	if last := undos[19] - undos[18]; last != time.Hour {
		t.Errorf("the last pause was %s, want 1h", last)
	}
	if undos[19] < 11*time.Hour || undos[19] > 12*time.Hour {
		t.Errorf("the last undo came after %s, want about 11 hours", undos[19])
	}
}

func TestARefusedUndoEndsToo(t *testing.T) {
	f, now := newFights(UndoLimits{}, false), time.Now()
	for try := 1; ; try++ {
		if f.setFailed(notUndone{object: aDeployment(), name: "Deployment shop/web (not put back: Invalid)"}, now) {
			if try != 20 {
				t.Errorf("gave up after %d tries, want 20", try)
			}
			break
		}
		now = now.Add(f.next(now))
	}
	_, over := f.left([]*unstructured.Unstructured{aDeployment()})
	if len(over) != 1 || over[0].name != "Deployment shop/web (not put back: Invalid, tried 20 times)" {
		t.Errorf("left over: %v", over)
	}
}

func TestAValueThatHeldForAnHourBeginsAnew(t *testing.T) {
	f, obj, now := newFights(UndoLimits{}, false), aDeployment(), time.Now()
	fields := []string{".spec.replicas"}
	for range 5 {
		f.setUndone(livewatch.ObjectOf(obj), fields, now)
	}
	if got := f.differs(obj, "", "", fields, now.Add(59*time.Minute)); got != undoNow {
		t.Fatalf("the pause of 160 s is over, got %v", got)
	}
	f.setUndone(livewatch.ObjectOf(obj), fields, now)
	if got := f.differs(obj, "", "", fields, now.Add(time.Hour)); got != undoNow {
		t.Fatalf("got %v", got)
	}
	f.setUndone(livewatch.ObjectOf(obj), fields, now)
	f.differs(obj, "", "", fields, now)
	if got := f.next(now); got != firstPause {
		t.Errorf("the next pause is %s, want the first one again", got)
	}
}

// An object that was given up is tried again at each look at the whole app. A
// refusal that goes on is no second end.
func TestARefusalThatGoesOnIsGivenUpOnce(t *testing.T) {
	f, obj, now := newFights(UndoLimits{MaxTries: 3}, false), aDeployment(), time.Now()
	id, fields, ends := livewatch.ObjectOf(obj), []string{".spec.replicas"}, 0
	refused := func(looks int) {
		for range looks {
			now = now.Add(2 * time.Hour)
			if got := f.differs(obj, "web", "", fields, now); got != undoNow {
				t.Fatalf("differs() = %v, want another try", got)
			}
			if f.setFailed(notUndone{object: obj, name: "web (not put back)", compared: true}, now) {
				ends++
			}
		}
	}

	refused(6)
	if ends != 1 {
		t.Errorf("given up %d times, want once", ends)
	}
	if _, over := f.left([]*unstructured.Unstructured{obj}); len(over) != 1 {
		t.Errorf("given up are %v, want the object", over)
	}

	f.setUndone(id, fields, now)
	refused(3)
	if ends != 2 {
		t.Errorf("given up %d times, want once more after an undo that was accepted", ends)
	}
}

// A named field ends a fight, so the value of the module comes back at once
// when the name is taken away again.
func TestFightEndsWhenTheFieldIsNamed(t *testing.T) {
	f, obj, now := newFights(UndoLimits{MaxTries: 1}, false), aDeployment(), time.Now()
	id, fields := livewatch.ObjectOf(obj), []string{".spec.replicas"}
	f.setUndone(id, fields, now)
	if got := f.differs(obj, "web", "", fields, now); got != giveUp {
		t.Fatalf("differs() = %v, want giveUp", got)
	}

	f.saw(map[livewatch.Object]bool{id: false}, now)
	if !f.waits(id, now, false) {
		t.Fatal("an edit of a value ends the wait")
	}
	f.saw(map[livewatch.Object]bool{id: true}, now)
	if f.waits(id, now, false) {
		t.Fatal("the named fields changed, and the object still waits")
	}
	f.setRight(id, now)

	if got := f.differs(obj, "web", "", fields, now); got != undoNow {
		t.Errorf("differs() after the field was named = %v, want undoNow", got)
	}
}
