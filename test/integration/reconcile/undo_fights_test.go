package reconcile_test

import (
	"context"
	"fmt"
	"regexp"
	"sync"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	corev1 "k8s.io/api/core/v1"
	eventsv1 "k8s.io/api/events/v1"
	apimeta "k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/open-platform-model/library/opm/kernel"

	releasesv1alpha1 "github.com/open-platform-model/opm-controller/api/v1alpha1"
	opmreconcile "github.com/open-platform-model/opm-controller/internal/reconcile"
	"github.com/open-platform-model/opm-controller/internal/status"
)

const (
	// scaler is a program that sets replicas.
	scaler       = "hpa"
	scalerWrites = "[" + `{"op":"replace","path":"/spec/replicas","value":5}` + "]"

	// fightPoll is how often a rival looks. Its times are later than the undo by
	// this much, and by what a busy machine adds.
	fightPoll = 100 * time.Millisecond
	// fightGrows bounds the first three undos with the pauses of 10 and 20
	// seconds, and fightEnds a fight with short pauses.
	fightGrows = time.Minute
	fightEnds  = 30 * time.Second
)

// rival is another program that undoes each undo.
type rival struct {
	stop func()

	mu   sync.Mutex
	seen []time.Time
}

// startRival calls act each time that ours says the object is as the
// controller wants it. Its first act is the first edit.
func startRival(ours func(context.Context) bool, act func(context.Context) error) *rival {
	GinkgoHelper()
	r := &rival{}
	rivalCtx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	r.stop = func() {
		cancel()
		<-done
	}
	DeferCleanup(r.stop)
	go func() {
		defer close(done)
		tick := time.NewTicker(fightPoll)
		defer tick.Stop()
		for {
			select {
			case <-rivalCtx.Done():
				return
			case <-tick.C:
			}
			if !ours(rivalCtx) {
				continue
			}
			at := time.Now()
			if act(rivalCtx) == nil {
				r.mu.Lock()
				r.seen = append(r.seen, at)
				r.mu.Unlock()
			}
		}
	}()
	return r
}

// undos returns when the rival saw each undo.
func (r *rival) undos() []time.Time {
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.seen) == 0 {
		return nil
	}
	return append([]time.Time(nil), r.seen[1:]...)
}

func (r *rival) count() int { return len(r.undos()) }

// expectCount waits until the rival saw n undos. It notes its own act only when
// the API server has answered, and the controller can give in before that.
func (r *rival) expectCount(n int) {
	GinkgoHelper()
	Eventually(r.count, undoWithin, undoPoll).Should(Equal(n))
}

// gapsOf returns the times between each two of at.
func gapsOf(at []time.Time) []time.Duration {
	var gaps []time.Duration
	for i := 1; i < len(at); i++ {
		gaps = append(gaps, at[i].Sub(at[i-1]))
	}
	return gaps
}

// rivalOfReplicas sets the replicas of a Deployment to 5 again and again.
func rivalOfReplicas(name string) *rival {
	GinkgoHelper()
	return startRival(func(ctx context.Context) bool {
		live := deploymentOf(name)
		return k8sClient.Get(ctx, client.ObjectKeyFromObject(live), live) == nil && *live.Spec.Replicas == 3
	}, func(ctx context.Context) error {
		return k8sClient.Patch(ctx, deploymentOf(name),
			client.RawPatch(types.JSONPatchType, []byte(scalerWrites)), client.FieldOwner(scaler))
	})
}

// rivalOfKey sets the key one of a ConfigMap to byHand again and again.
func rivalOfKey(name string) *rival {
	GinkgoHelper()
	return startRival(func(ctx context.Context) bool {
		live := configMapOf(name)
		return k8sClient.Get(ctx, client.ObjectKeyFromObject(live), live) == nil && live.Data["one"] == asRendered
	}, func(ctx context.Context) error {
		return k8sClient.Patch(ctx, configMapOf(name), client.RawPatch(types.JSONPatchType,
			fmt.Appendf(nil, `[{"op":"replace","path":"/data/one","value":%q}]`, byHand)), client.FieldOwner(someUI))
	})
}

// rivalOfService deletes a Service again and again.
func rivalOfService(name string) *rival {
	GinkgoHelper()
	service := func() *corev1.Service { return &corev1.Service{ObjectMeta: named(name)} }
	return startRival(func(ctx context.Context) bool {
		live := service()
		return k8sClient.Get(ctx, client.ObjectKeyFromObject(live), live) == nil && live.DeletionTimestamp.IsZero()
	}, func(ctx context.Context) error { return k8sClient.Delete(ctx, service()) })
}

// drifted returns the condition when it is True, and fails g otherwise.
func (s *undoSubject) drifted(g Gomega) *metav1.Condition {
	GinkgoHelper()
	condition := apimeta.FindStatusCondition(s.app(g).GetConditions(), status.DriftedCondition)
	g.Expect(condition).NotTo(BeNil())
	g.Expect(condition.Status).To(Equal(metav1.ConditionTrue))
	return condition
}

// expectGivenUp waits until the controller gave in, and returns the message.
func (s *undoSubject) expectGivenUp() string {
	GinkgoHelper()
	var message string
	Eventually(func(g Gomega) {
		condition := s.drifted(g)
		g.Expect(condition.Reason).To(Equal(status.DriftUndoGivenUpReason), condition.Message)
		message = condition.Message
	}, fightEnds, undoPoll).Should(Succeed())
	return message
}

// expectNotDrifted waits until nothing differs any more.
func (s *undoSubject) expectNotDrifted() {
	GinkgoHelper()
	Eventually(func(g Gomega) bool {
		return apimeta.IsStatusConditionTrue(s.app(g).GetConditions(), status.DriftedCondition)
	}, undoSettles, undoPoll).Should(BeFalse())
}

// givenUp returns the events about the objects that the controller gave in for.
func (s *undoSubject) givenUp(g Gomega) []eventsv1.Event {
	GinkgoHelper()
	var list eventsv1.EventList
	g.Expect(k8sClient.List(ctx, &list, client.InNamespace(namespace))).To(Succeed())
	var out []eventsv1.Event
	for _, e := range list.Items {
		if e.Reason == status.DriftUndoGivenUpReason && s.regards(&e) {
			out = append(out, e)
		}
	}
	return out
}

var _ = Describe("Undoing the same again (manager-driven)", func() {
	const undo = releasesv1alpha1.DriftCorrectionUndo

	settingsWith := func(flags controllerSettings, name string, more ...string) *undoSubject {
		GinkgoHelper()
		objects := make([]*kernel.Compiled, 0, 1+len(more))
		remove := make([]client.Object, 0, 1+len(more))
		for _, n := range append([]string{name}, more...) {
			objects = append(objects, settings(n, asRendered))
			remove = append(remove, configMapOf(n))
		}
		return undoInstanceWith(flags, name, undo, "", always(objects...), remove...)
	}
	limited := func(tries int, pause time.Duration) controllerSettings {
		return controllerSettings{limits: opmreconcile.UndoLimits{MaxTries: tries, MaxPause: pause}}
	}
	// editUntilGivenUp edits the key one until the controller, which has one
	// try, gives in.
	editUntilGivenUp := func(s *undoSubject, name string) {
		GinkgoHelper()
		editKey(kubectlEdit, name, "one")
		expectBack(name)
		editKey(kubectlEdit, name, "one")
		s.expectGivenUp()
		Expect(keyOf(name, "one")(Default)).To(Equal(byHand))
	}
	// expectDoubled asserts pauses of 10 and 20 seconds between three undos. The
	// bounds are wide, because the machine may be busy.
	expectDoubled := func(undos []time.Time) {
		GinkgoHelper()
		gaps := gapsOf(undos[:3])
		Expect(gaps[0]).To(And(BeNumerically(">", 8*time.Second), BeNumerically("<", 17*time.Second)), "%v", gaps)
		Expect(gaps[1]).To(And(BeNumerically(">", 18*time.Second), BeNumerically("<", 35*time.Second)), "%v", gaps)
	}

	Describe("waits", func() {
		It("10 seconds, then twice as long, and says how often and until when", func() {
			const name = "fight-grows"
			s := undoInstance(name, undo, "", always(threePods(name)), deploymentOf(name))
			s.rolledOut(name)
			ready := s.condition(status.ReadyCondition)

			program := rivalOfReplicas(name)

			Eventually(program.count, fightGrows, undoPoll).Should(BeNumerically(">=", 3))
			undos := program.undos()
			expectDoubled(undos)

			next := regexp.MustCompile(`^1 resource\(s\) drifted from desired state: Deployment ` + namespace + "/" + name +
				` \(\.spec\.replicas changed by ` + scaler + `, put back 3 times, next at (\d\d:\d\d:\d\d) UTC\)$`)
			var at string
			Eventually(func(g Gomega) {
				condition := s.drifted(g)
				g.Expect(condition.Reason).To(Equal(status.DriftDetectedReason))
				found := next.FindStringSubmatch(condition.Message)
				g.Expect(found).NotTo(BeNil(), condition.Message)
				at = found[1]
			}, undoWithin, undoPoll).Should(Succeed())
			named, err := time.Parse(time.TimeOnly, at)
			Expect(err).NotTo(HaveOccurred())
			last := undos[2].UTC()
			lastOfDay := time.Date(named.Year(), named.Month(), named.Day(),
				last.Hour(), last.Minute(), last.Second(), 0, time.UTC)
			// The next one can be on the next day.
			pause := (named.Sub(lastOfDay) + 24*time.Hour) % (24 * time.Hour)
			Expect(pause).To(BeNumerically("~", 40*time.Second, 8*time.Second))
			Expect(s.condition(status.ReadyCondition)).To(Equal(ready), "Ready was not touched")
		})

		It("in the same way when a Service is deleted again and again", func() {
			const name = "fight-deleted-grows"
			s := undoInstance(name, undo, "", always(portedService(name, 80)), &corev1.Service{ObjectMeta: named(name)})

			program := rivalOfService(name)

			Eventually(program.count, fightGrows, undoPoll).Should(BeNumerically(">=", 3))
			expectDoubled(program.undos())
			Eventually(func(g Gomega) string { return s.drifted(g).Message }, undoWithin, undoPoll).Should(MatchRegexp(
				`Service ` + namespace + "/" + name + ` \(deleted, put back 3 times, next at \d\d:\d\d:\d\d UTC\)`))
		})

		It("no longer than the longest pause that is set", func() {
			const name, pause = "fight-longest", 2 * time.Second
			settingsWith(limited(20, pause), name)

			program := rivalOfKey(name)

			Eventually(program.count, fightEnds, undoPoll).Should(BeNumerically(">=", 4))
			for _, gap := range gapsOf(program.undos()[:4]) {
				Expect(gap).To(And(BeNumerically(">", time.Second), BeNumerically("<", firstPause-time.Second)))
			}
		})

		It("with one object, and puts another one back at once", func() {
			const name, other = "fight-beside", "fight-beside-other"
			s := settingsWith(controllerSettings{}, name, other)
			rivalOfKey(name)
			Eventually(func(g Gomega) string { return s.drifted(g).Message }, undoWithin, undoPoll).Should(And(
				ContainSubstring("ConfigMap "+namespace+"/"+name+" (.data.one changed by "+someUI),
				ContainSubstring("next at ")))
			writes := s.storedWrites("configmaps", name)

			editKey(kubectlEdit, other, "one")

			expectBack(other)
			Expect(s.storedWrites("configmaps", name)).To(Equal(writes))
			Expect(keyOf(name, "one")(Default)).To(Equal(byHand))
		})

		It("not with another field of the object that was just put back", func() {
			const name = "fight-other-field"
			undoInstance(name, undo, "", always(threePods(name)), deploymentOf(name))
			scaleToOne(name)
			Eventually(replicasOf(name), undoWithin, undoPoll).Should(Equal(int32(3)))

			labelAs(kubectlLabel, deploymentOf(name), "mine")

			Eventually(func() map[string]string { return deploymentNamed(name).Labels },
				undoWithin, undoPoll).ShouldNot(HaveKey("mine"))
		})

		It("and compares the object once, however often it is written", func() {
			const name = "fight-many-writes"
			s := settingsWith(controllerSettings{}, name)
			editKey(kubectlEdit, name, "one")
			expectBack(name)
			write := func(i int) {
				GinkgoHelper()
				editAs(someUI, configMapOf(name), fmt.Sprintf(`[{"op":"replace","path":"/data/one","value":"write %d"}]`, i))
			}
			write(1)
			Eventually(func(g Gomega) string { return s.drifted(g).Message },
				undoWithin, undoPoll).Should(ContainSubstring("next at "))
			// An edit that woke the instance would at least read the object.
			requests := func() int {
				return len(s.tap.matching(func(r wireRequest) bool {
					return !r.watch && regexp.MustCompile("/configmaps/"+name+"$").MatchString(r.path)
				}))
			}
			// The reconcile that named the pause may be followed by one more.
			before := requests()
			Eventually(func() bool {
				last := before
				time.Sleep(2 * time.Second)
				before = requests()
				return before == last
			}, undoSettles, undoPoll).Should(BeTrue())

			for i := 2; i <= 10; i++ {
				write(i)
				time.Sleep(fightPoll)
			}

			Consistently(requests, undoNever, undoPoll).Should(Equal(before))
			Expect(keyOf(name, "one")(Default)).To(Equal("write 10"))

			By("putting it back after the pause, without a new edit")
			Eventually(keyOf(name, "one"), firstPause+undoWithin, undoPoll).Should(Equal(asRendered))
		})

		It("longer each time when the API server refuses an undo", func() {
			const name = "fight-refused-grows"
			s := settingsWith(controllerSettings{}, name)
			refused := func(r wireRequest) bool { return writesTo("configmaps", name)(r) && !r.dryRun }
			s.tap.refuseWhen(refused)
			before := s.storedWrites("configmaps", name)

			editKey(kubectlEdit, name, "one")

			tries := func() []time.Time {
				requests := s.tap.matching(refused)[before:]
				at := make([]time.Time, len(requests))
				for i, r := range requests {
					at[i] = r.at
				}
				return at
			}
			Eventually(tries, fightGrows, undoPoll).Should(HaveLen(3))
			expectDoubled(tries())
		})
	})

	Describe("gives in", func() {
		It("after the tries that are set, and looks after the other objects", func() {
			const name, other = "fight-ends", "fight-ends-other"
			s := undoInstanceWith(limited(3, 3*time.Second), name, undo, "",
				always(threePods(name), settings(other, asRendered)), deploymentOf(name), configMapOf(other))
			s.rolledOut(name)
			ready := s.condition(status.ReadyCondition)
			ofName := "Deployment " + namespace + "/" + name
			gaveUp := "gave up putting 1 object(s) back: " + ofName +
				" (.spec.replicas changed by " + scaler + ", put back 3 times)"

			program := rivalOfReplicas(name)

			Expect(s.expectGivenUp()).To(Equal(gaveUp))
			program.expectCount(3)
			Eventually(s.givenUp, undoWithin, undoPoll).Should(HaveLen(1))
			event := s.givenUp(Default)[0]
			Expect(event.Type).To(Equal(corev1.EventTypeWarning))
			Expect(event.Regarding.Kind).To(Equal("ModuleInstance"))
			Expect(event.Note).To(Equal(ofName + ": gave up after 3 tries, .spec.replicas changed by " + scaler))
			Expect(s.condition(status.ReadyCondition)).To(Equal(ready), "Ready was not touched")

			By("another field of the same object")
			writes := s.storedWrites("deployments", name)
			labelAs(kubectlLabel, deploymentOf(name), "mine")
			// Longer than the longest pause.
			Consistently(func(g Gomega) {
				g.Expect(replicasOf(name)(g)).To(Equal(int32(5)))
				g.Expect(s.storedWrites("deployments", name)).To(Equal(writes))
			}, 5*time.Second, undoPoll).Should(Succeed())
			Expect(deploymentNamed(name).Labels).To(HaveKey("mine"))

			By("another object, twice")
			editKey(kubectlEdit, other, "one")
			expectBack(other)
			Expect(s.drifted(Default).Message).To(ContainSubstring(ofName))
			editKey(kubectlEdit, other, "one")
			Eventually(func(g Gomega) {
				condition := s.drifted(g)
				g.Expect(condition.Reason).To(Equal(status.DriftUndoGivenUpReason))
				g.Expect(condition.Message).To(MatchRegexp(
					regexp.QuoteMeta("gave up putting 1 object(s) back: "+ofName) + `.*; .*ConfigMap ` + namespace + "/" + other +
						` \(\.data\.one changed by ` + kubectlEdit + `, .*next at `))
			}, undoWithin, undoPoll).Should(Succeed())
			Eventually(keyOf(other, "one"), undoSettles, undoPoll).Should(Equal(asRendered))
			Eventually(func(g Gomega) string { return s.drifted(g).Message }, undoWithin, undoPoll).Should(And(
				ContainSubstring(ofName), Not(ContainSubstring(other))))
			Expect(s.drifted(Default).Reason).To(Equal(status.DriftUndoGivenUpReason))
			Expect(s.givenUp(Default)).To(HaveLen(1))
		})

		It("after 20 tries without a setting", func() {
			const name = "fight-default"
			s := settingsWith(limited(0, 100*time.Millisecond), name)

			program := rivalOfKey(name)

			Expect(s.expectGivenUp()).To(ContainSubstring("put back 20 times"))
			program.expectCount(20)
			Eventually(s.givenUp, undoWithin, undoPoll).Should(HaveExactElements(
				HaveField("Note", ContainSubstring("20 tries"))))
		})

		It("for a Service that is deleted again and again", func() {
			const name = "fight-deleted-ends"
			s := undoInstanceWith(limited(2, time.Second), name, undo, "",
				always(portedService(name, 80)), &corev1.Service{ObjectMeta: named(name)})

			program := rivalOfService(name)

			Expect(s.expectGivenUp()).To(ContainSubstring("Service " + namespace + "/" + name + " (deleted, put back 2 times)"))
			program.expectCount(2)
			Consistently(program.count, 3*time.Second, undoPoll).Should(Equal(2), "it was created again")
			Eventually(s.givenUp, undoWithin, undoPoll).Should(HaveExactElements(HaveField("Note", And(
				ContainSubstring("Service "+namespace+"/"+name), ContainSubstring("2 tries"), ContainSubstring("deleted")))))
			Expect(s.condition(status.ReadyCondition).Status).To(Equal(metav1.ConditionTrue))
		})

		It("also when a pause is longer than the time that a value has to hold", func() {
			const name = "fight-long-pause"
			flags := limited(2, 6*time.Second)
			flags.limits.HeldFor = 3 * time.Second
			s := settingsWith(flags, name)

			program := rivalOfKey(name)

			s.expectGivenUp()
			program.expectCount(2)
		})

		It("for an object that the API server refuses, and names the reason", func() {
			const name = "fight-refused"
			s := settingsWith(limited(3, time.Second), name)
			s.tap.refuseWhen(func(r wireRequest) bool { return writesTo("configmaps", name)(r) && !r.dryRun })
			before := s.storedWrites("configmaps", name)

			editKey(kubectlEdit, name, "one")

			Expect(s.expectGivenUp()).To(And(ContainSubstring("ConfigMap "+namespace+"/"+name+" (not put back"),
				ContainSubstring(".data.one changed by "+kubectlEdit), ContainSubstring("tried 3 times")))
			Consistently(func() int { return s.storedWrites("configmaps", name) - before },
				undoNever, undoPoll).Should(Equal(3))
			Eventually(s.givenUp, undoWithin, undoPoll).Should(HaveExactElements(
				HaveField("Note", ContainSubstring("3 tries"))))

			By("accepting the next one, which is asked for")
			s.tap.refuseWhen(nil)
			s.reconcileNow("the policy is gone")
			expectBack(name)
			s.expectNotDrifted()
		})
	})

	Describe("begins anew", func() {
		It("when a reconcile is requested", func() {
			const name = "fight-request"
			s := settingsWith(limited(2, time.Second), name)
			program := rivalOfKey(name)
			s.expectGivenUp()
			program.stop()

			s.reconcileNow("look again")

			expectBack(name)
			s.expectNotDrifted()

			By("an edit after it")
			editKey(kubectlEdit, name, "one")
			expectBack(name)
		})

		It("with a new version", func() {
			const name, next = "fight-version", "v0.2.0"
			s := undoInstanceWith(limited(1, 0), name, undo, "", func(version string) ([]*kernel.Compiled, error) {
				if version == next {
					return []*kernel.Compiled{settings(name, "rendered anew")}, nil
				}
				return []*kernel.Compiled{settings(name, asRendered)}, nil
			}, configMapOf(name))
			editUntilGivenUp(s, name)

			s.change(func(mi *releasesv1alpha1.ModuleInstance) { mi.Spec.Module.Version = next })

			Eventually(keyOf(name, "one"), undoSettles, undoPoll).Should(Equal("rendered anew"))
			s.waitReady()
			s.expectNotDrifted()
			editKey(kubectlEdit, name, "one")
			Eventually(keyOf(name, "one"), undoWithin, undoPoll).Should(Equal("rendered anew"))
		})

		It("when Undo is taken off and set again", func() {
			const name = "fight-switch"
			s := settingsWith(limited(1, 0), name)
			editUntilGivenUp(s, name)
			s.change(func(mi *releasesv1alpha1.ModuleInstance) { mi.Spec.Rollout = nil })
			s.waitReady()

			s.change(func(mi *releasesv1alpha1.ModuleInstance) {
				mi.Spec.Rollout = &releasesv1alpha1.RolloutSpec{DriftCorrection: undo}
			})

			Eventually(keyOf(name, "one"), undoSettles, undoPoll).Should(Equal(asRendered))
			s.expectNotDrifted()
		})

		It("when the value held for the time that is set", func() {
			const name, held = "fight-held", 3 * time.Second
			flags := controllerSettings{limits: opmreconcile.UndoLimits{HeldFor: held}}
			settingsWith(flags, name)
			editKey(kubectlEdit, name, "one")
			expectBack(name)
			editKey(kubectlEdit, name, "one")
			Consistently(keyOf(name, "one"), undoNever, undoPoll).Should(Equal(byHand), "the second one waits")
			Eventually(keyOf(name, "one"), firstPause+undoWithin, undoPoll).Should(Equal(asRendered))

			// The next pause would be 20 seconds.
			Consistently(keyOf(name, "one"), held+2*time.Second, undoPoll).Should(Equal(asRendered))
			editKey(kubectlEdit, name, "one")

			expectBack(name)
		})

		It("not with a render that only its interval asked for", func() {
			const name = "fight-interval"
			flags := limited(1, time.Second)
			flags.reconcile, flags.render = time.Second, 2*time.Second
			s := settingsWith(flags, name)
			editUntilGivenUp(s, name)
			renders := s.renderer.count()

			Eventually(s.renderer.count, fightEnds, undoPoll).Should(BeNumerically(">=", renders+2))

			Consistently(func(g Gomega) {
				g.Expect(keyOf(name, "one")(g)).To(Equal(byHand))
				g.Expect(s.drifted(g).Reason).To(Equal(status.DriftUndoGivenUpReason))
				g.Expect(s.givenUp(g)).To(HaveLen(1))
			}, undoNever, undoPoll).Should(Succeed())
		})
	})

	It("is no longer reported when somebody sets the rendered value after the end", func() {
		const name = "fight-right-again"
		flags := limited(1, 0)
		flags.reconcile = time.Second
		s := settingsWith(flags, name)
		editUntilGivenUp(s, name)

		editAs(kubectlEdit, configMapOf(name), fmt.Sprintf(`[{"op":"replace","path":"/data/one","value":%q}]`, asRendered))

		s.expectNotDrifted()
	})
})
