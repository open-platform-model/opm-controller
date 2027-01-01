package reconcile_test

import (
	"encoding/base64"
	"fmt"
	"strings"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	gomegatypes "github.com/onsi/gomega/types"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	apimeta "k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/open-platform-model/library/opm/kernel"

	releasesv1alpha1 "github.com/open-platform-model/opm-controller/api/v1alpha1"
	"github.com/open-platform-model/opm-controller/internal/status"
)

const (
	// reportsAgainWithin is the longest that an edit waits for its report when
	// its object was compared just before.
	reportsAgainWithin = firstPause + undoWithin
	// watchComesBack bounds when a refused watch is tried again.
	watchComesBack = time.Minute
)

// drift is the condition Drifted, and fails g when there is none.
func (s *undoSubject) drift(g Gomega) *metav1.Condition {
	GinkgoHelper()
	condition := apimeta.FindStatusCondition(s.instance(g).Status.Conditions, status.DriftedCondition)
	g.Expect(condition).NotTo(BeNil(), "there is no condition Drifted")
	return condition
}

// expectInSync waits until Drifted says that nothing differs.
func (s *undoSubject) expectInSync(within time.Duration) {
	GinkgoHelper()
	Eventually(func(g Gomega) {
		condition := s.drift(g)
		g.Expect(condition.Status).To(Equal(metav1.ConditionFalse), condition.Message)
		g.Expect(condition.Reason).To(Equal(status.InSyncReason), condition.Message)
	}, within, undoPoll).Should(Succeed())
}

// expectReported waits until Drifted names what differs.
func (s *undoSubject) expectReported(within time.Duration, message gomegatypes.GomegaMatcher) {
	GinkgoHelper()
	Eventually(func(g Gomega) {
		condition := s.drifted(g)
		g.Expect(condition.Reason).To(Equal(status.DriftDetectedReason))
		g.Expect(condition.Message).To(message)
	}, within, undoPoll).Should(Succeed())
}

// expectWatchForbidden waits until Drifted says that the instance may not
// watch its Deployments and looks every interval.
func (s *undoSubject) expectWatchForbidden(serviceAccount, interval string) {
	GinkgoHelper()
	Eventually(func(g Gomega) {
		condition := s.drift(g)
		g.Expect(condition.Status).To(Equal(metav1.ConditionFalse), condition.Message)
		g.Expect(condition.Reason).To(Equal(status.WatchForbiddenReason), condition.Message)
		g.Expect(condition.Message).To(And(
			ContainSubstring(interval), ContainSubstring(fmt.Sprintf("%q", serviceAccount)),
			ContainSubstring("list"), ContainSubstring("watch"),
			ContainSubstring("deployments.apps"), ContainSubstring("namespace "+namespace),
			Not(ContainSubstring("configmaps"))))
	}, undoSettles, undoPoll).Should(Succeed())
}

var _ = Describe("Reporting hand edits (manager-driven)", func() {
	const (
		report = releasesv1alpha1.DriftCorrectionReport
		undo   = releasesv1alpha1.DriftCorrectionUndo
	)

	reportSettings := func(flags controllerSettings, name string, more ...string) *undoSubject {
		GinkgoHelper()
		objects := make([]*kernel.Compiled, 0, 1+len(more))
		remove := make([]client.Object, 0, 1+len(more))
		for _, n := range append([]string{name}, more...) {
			objects = append(objects, settings(n, asRendered))
			remove = append(remove, configMapOf(n))
		}
		return undoInstanceWith(flags, name, report, "", always(objects...), remove...)
	}
	ofConfigMap := func(name string) string { return "ConfigMap " + namespace + "/" + name }

	Describe("with Report", func() {
		It("names a changed and an added value with their programs, and writes nothing", func() {
			const name = "report-two"
			s := undoInstance(name, report, "", always(shopOf(name)), deploymentOf(name))
			s.rolledOut(name)
			s.expectInSync(undoSettles)
			ready := s.condition(status.ReadyCondition)
			writes, renders := s.storedWrites("deployments", name), s.renderer.count()

			scaleToOne(name)
			s.expectReported(undoWithin, And(ContainSubstring("Deployment "+namespace+"/"+name),
				ContainSubstring(".spec.replicas changed by kubectl")))
			editAs(kubectlSet, deploymentOf(name),
				`[{"op":"add","path":"/spec/template/spec/containers/0/env/-","value":{"name":"EXTRA","value":"1"}}]`)
			s.expectReported(reportsAgainWithin, And(ContainSubstring(".spec.replicas changed by kubectl"),
				ContainSubstring(`.spec.template.spec.containers[name="web"].env[name="EXTRA"] added by `+kubectlSet)))

			Consistently(func(g Gomega) {
				live := deploymentNamed(name)
				g.Expect(*live.Spec.Replicas).To(Equal(int32(1)))
				g.Expect(live.Spec.Template.Spec.Containers[0].Env).To(ContainElement(HaveField("Name", "EXTRA")))
				g.Expect(s.storedWrites("deployments", name)).To(Equal(writes))
				g.Expect(s.undone(g)).To(BeEmpty())
			}, undoNever, undoPoll).Should(Succeed())
			Expect(s.condition(status.ReadyCondition)).To(Equal(ready), "Ready was not touched")
			Expect(s.renderer.count()).To(Equal(renders), "it compared with the last render")
		})

		It("names what differs beside a port that stands in the way of the comparison", func() {
			const name = "report-port"
			const port = `.spec.template.spec.containers[name="web"].ports[containerPort=8080,protocol="TCP"]`
			s := undoInstance(name, report, "", always(shopOf(name)), deploymentOf(name))

			editAs(someUI, deploymentOf(name), `[
				{"op":"replace","path":"/spec/template/spec/containers/0/ports/0/containerPort","value":8080},
				{"op":"remove","path":"/spec/template/spec/containers/0/env/0"}]`)
			scaleToOne(name)
			labelAs(kubectlLabel, deploymentOf(name), "mine")

			names := And(ContainSubstring(port+" changed by "+someUI),
				ContainSubstring(".spec.replicas changed by kubectl"),
				ContainSubstring(".metadata.labels.mine added by "+kubectlLabel),
				ContainSubstring(`.spec.template.spec.containers[name="web"].env[name="MODE"]`))
			s.expectReported(reportsAgainWithin, names)
			message := s.drift(Default).Message
			Expect(strings.Count(message, ".ports[")).To(Equal(1), message)
			Expect(message).NotTo(ContainSubstring("unmanaged-fields"))

			By("putting it back")
			s.change(func(mi *releasesv1alpha1.ModuleInstance) { mi.Spec.Rollout.DriftCorrection = undo })
			s.expectInSync(undoSettles)
			Eventually(s.undoneNotes, undoWithin, undoPoll).Should(names)
			live := deploymentNamed(name)
			Expect(*live.Spec.Replicas).To(Equal(int32(3)))
			Expect(live.Labels).NotTo(HaveKey("mine"))
		})

		It("names the key of a Secret and no value", func() {
			const name = "report-secret"
			encoded := func(value string) string { return base64.StdEncoding.EncodeToString([]byte(value)) }
			ours, theirs := "from-the-module", "typed-by-hand"
			secret := &corev1.Secret{ObjectMeta: named(name)}
			s := undoInstance(name, report, "", always(
				ownedObject("v1", "Secret", name, fmt.Sprintf(`data: password: %q`, encoded(ours)))), secret)

			editAs(kubectlEdit, secret.DeepCopy(), fmt.Sprintf(
				`[{"op":"replace","path":"/data/password","value":%q}]`, encoded(theirs)))

			s.expectReported(undoWithin, ContainSubstring(".data.password changed by "+kubectlEdit))
			for _, value := range []string{ours, theirs, encoded(ours), encoded(theirs)} {
				Expect(s.drift(Default).Message).NotTo(ContainSubstring(value))
			}
		})

		It("does not report a restart", func() {
			const name = "report-restart"
			s := undoInstance(name, report, "", always(shopOf(name)), deploymentOf(name))
			s.expectInSync(undoSettles)

			restart(name)

			Consistently(func(g Gomega) string { return s.drift(g).Reason }, undoNever, undoPoll).Should(
				Equal(status.InSyncReason))
			Expect(deploymentNamed(name).Spec.Template.Annotations).To(HaveKey(restartMark))
		})

		It("names a deleted object, and creates it again with the next render", func() {
			const name = "report-deleted"
			service := &corev1.Service{ObjectMeta: named(name)}
			s := undoInstance(name, report, "", always(portedService(name, 80)), service)
			gone := func() bool {
				return apierrors.IsNotFound(k8sClient.Get(ctx, client.ObjectKeyFromObject(service), &corev1.Service{}))
			}

			deleteNow(service.DeepCopy())

			s.expectReported(undoWithin, MatchRegexp("Service "+namespace+"/"+name+`.*deleted`))
			Consistently(gone, undoNever, undoPoll).Should(BeTrue(), "it was created again without a render")

			s.reconcileNow("render")
			Eventually(gone, undoWithin, undoPoll).Should(BeFalse())
			s.expectInSync(undoWithin)
		})

		It("does not name a finished Job that is deleted", func() {
			const name = "report-job"
			s := undoInstance(name, report, "", always(migration(name), threePods(name)), jobOf(name), deploymentOf(name))
			completed(name)
			s.rolledOut(name)
			s.expectInSync(undoSettles)

			deleteNow(jobOf(name))

			expectLeft := func() {
				GinkgoHelper()
				Consistently(func(g Gomega) {
					g.Expect(s.drift(g).Reason).To(Equal(status.InSyncReason), s.drift(g).Message)
					g.Expect(jobExists(name)).To(BeFalse())
				}, undoNever, undoPoll).Should(Succeed())
			}
			expectLeft()
			s.reconcileNow("render")
			expectLeft()
		})

		It("finds an edit that was made while the controller was down", func() {
			const name = "report-down"
			s := reportSettings(controllerSettings{}, name)
			s.stop()
			editKey(kubectlEdit, name, "one")

			startController(always(settings(name, asRendered)))

			s.expectReported(undoSettles, ContainSubstring(".data.one changed by "+kubectlEdit))
			expectStays(name)
		})

		It("puts back what it reported once the field is Undo", func() {
			const name = "report-to-undo"
			s := reportSettings(controllerSettings{}, name)
			editKey(kubectlEdit, name, "one")
			s.expectReported(undoWithin, ContainSubstring(ofConfigMap(name)))

			s.change(func(mi *releasesv1alpha1.ModuleInstance) { mi.Spec.Rollout.DriftCorrection = undo })

			expectBack(name)
			s.expectInSync(undoWithin)
		})

		It("is in order again when a new version was applied", func() {
			const name, next = "report-version", "v0.2.0"
			s := undoInstance(name, report, "", func(version string) ([]*kernel.Compiled, error) {
				if version == next {
					return []*kernel.Compiled{settings(name, "rendered anew")}, nil
				}
				return []*kernel.Compiled{settings(name, asRendered)}, nil
			}, configMapOf(name))
			editKey(kubectlEdit, name, "one")
			s.expectReported(undoWithin, ContainSubstring(ofConfigMap(name)))

			s.change(func(mi *releasesv1alpha1.ModuleInstance) { mi.Spec.Module.Version = next })

			Eventually(keyOf(name, "one"), undoSettles, undoPoll).Should(Equal("rendered anew"))
			s.expectInSync(undoWithin)
		})
	})

	Describe("a report", func() {
		It("names every object that differs until each is as rendered", func() {
			const name, other = "report-first", "report-second"
			s := reportSettings(controllerSettings{}, name, other)
			both := And(ContainSubstring(ofConfigMap(name)+" (.data.one"), ContainSubstring(ofConfigMap(other)+" (.data.one"))

			editKey(kubectlEdit, name, "one")
			s.expectReported(undoWithin, ContainSubstring(ofConfigMap(name)))
			editKey(kubectlEdit, other, "one")
			s.expectReported(undoWithin, both)
			s.reconcileNow("compare everything")
			Consistently(func(g Gomega) string { return s.drifted(g).Message }, undoNever, undoPoll).Should(both)

			By("taking the edits back by hand, without an interval")
			asBefore := fmt.Sprintf(`[{"op":"replace","path":"/data/one","value":%q}]`, asRendered)
			editAs(kubectlEdit, configMapOf(other), asBefore)
			s.expectReported(reportsAgainWithin, And(
				ContainSubstring(ofConfigMap(name)), Not(ContainSubstring(ofConfigMap(other)))))
			editAs(kubectlEdit, configMapOf(name), asBefore)
			s.expectInSync(reportsAgainWithin)
		})

		// One try is set, which Report does not count.
		It("compares an object that is written all the time once in 10 seconds, and never gives in", func() {
			const name = "report-many-writes"
			flags := controllerSettings{}
			flags.limits.MaxTries = 1
			s := reportSettings(flags, name)
			editKey(kubectlEdit, name, "one")
			s.expectReported(undoWithin, ContainSubstring(".data.one"))
			requests := func() int {
				return len(s.tap.matching(func(r wireRequest) bool {
					return !r.watch && strings.HasSuffix(r.path, "/configmaps/"+name)
				}))
			}
			before := requests()

			for i := range 10 {
				editAs(someUI, configMapOf(name), fmt.Sprintf(`[{"op":"replace","path":"/data/two","value":"write %d"}]`, i))
				time.Sleep(fightPoll)
			}

			Consistently(requests, undoNever, undoPoll).Should(Equal(before))
			s.expectReported(reportsAgainWithin, And(
				ContainSubstring(".data.one changed by "+kubectlEdit), ContainSubstring(".data.two changed by "+someUI)))
			editKey(kubectlEdit, name, "two")
			s.expectReported(reportsAgainWithin, ContainSubstring(".data.two changed by "+kubectlEdit))
			Expect(s.givenUp(Default)).To(BeEmpty())
			expectStays(name)
		})
	})

	Describe("Drifted", func() {
		DescribeTable("is False with InSync after the apply, and gone when the setting is taken off",
			func(name string, on, off releasesv1alpha1.DriftCorrection) {
				s := undoInstance(name, on, "", always(settings(name, asRendered)), configMapOf(name))
				s.expectInSync(undoWithin)

				s.change(func(mi *releasesv1alpha1.ModuleInstance) { mi.Spec.Rollout.DriftCorrection = off })

				absent := func(g Gomega) *metav1.Condition {
					return apimeta.FindStatusCondition(s.instance(g).Status.Conditions, status.DriftedCondition)
				}
				Eventually(absent, undoSettles, undoPoll).Should(BeNil())
				s.reconcileNow("compare")
				Consistently(absent, undoNever, undoPoll).Should(BeNil())
			},
			Entry("with Undo, to None", "insync-undo", undo, releasesv1alpha1.DriftCorrectionNone),
			Entry("with Report, to no field", "insync-report", report, releasesv1alpha1.DriftCorrection("")),
		)

		It("is False with InSync after an undo", func() {
			const name = "insync-undone"
			s := undoInstance(name, undo, "", always(settings(name, asRendered)), configMapOf(name))

			editKey(kubectlEdit, name, "one")

			expectBack(name)
			Eventually(s.undone, undoWithin, undoPoll).Should(HaveLen(1))
			s.expectInSync(undoWithin)
		})

		It("is not InSync any more when the instance goes to the CLI", func() {
			const name = "insync-cli"
			s := undoInstance(name, undo, "", always(settings(name, asRendered)), configMapOf(name))
			s.expectInSync(undoWithin)

			s.change(func(mi *releasesv1alpha1.ModuleInstance) { mi.Spec.Owner = releasesv1alpha1.OwnerCLI })

			Eventually(func(g Gomega) *metav1.Condition {
				return apimeta.FindStatusCondition(s.instance(g).Status.Conditions, status.DriftedCondition)
			}, undoSettles, undoPoll).Should(Or(BeNil(), HaveField("Reason", Not(Equal(status.InSyncReason)))))
		})
	})

	Describe("a ServiceAccount that may not watch Deployments", func() {
		mayNotWatch := []string{"get", "create", "update", "patch", "delete"}
		const looks = 10 * time.Second
		// looksWithin is the interval with its random addition, and the work.
		const looksWithin = looks + looks/10 + undoWithin

		DescribeTable("is named with what it lacks, and the edit goes back at the next look",
			func(name string, verbs []string, flags controllerSettings) {
				t := newTenant(name, verbs)
				t.served()
				s := undoInstanceWith(flags, name, undo, t.name, always(threePods(name), settings(name, asRendered)),
					deploymentOf(name), configMapOf(name))
				s.expectWatchForbidden(t.name, "10s")
				Expect(s.condition(status.ReadyCondition).Status).To(Equal(metav1.ConditionTrue))

				scaleToOne(name)
				Eventually(replicasOf(name), looksWithin, undoPoll).Should(Equal(int32(3)))
				s.expectWatchForbidden(t.name, "10s")

				By("an object of a kind that it may watch")
				editKey(kubectlEdit, name, "one")
				expectBack(name)
			},
			Entry("on the interval of the instance", "no-watch-own", mayNotWatch, controllerSettings{own: looks}),
			Entry("with list alone, on the interval of the controller", "no-watch-flag",
				append([]string{"list"}, mayNotWatch...), controllerSettings{reconcile: looks}),
		)

		It("is no longer named once it gets the right, and edits go back within seconds", func() {
			const name = "no-watch-given"
			t := newTenant(name, mayNotWatch)
			t.served()
			s := undoInstanceWith(controllerSettings{own: time.Hour}, name, undo, t.name,
				always(threePods(name)), deploymentOf(name))
			s.expectWatchForbidden(t.name, "1h")

			t.role.Rules[1].Verbs = allVerbs
			Expect(k8sClient.Update(ctx, t.role)).To(Succeed())

			s.expectInSync(watchComesBack)
			scaleToOne(name)
			Eventually(replicasOf(name), undoWithin, undoPoll).Should(Equal(int32(3)))
		})

		It("is named at the end when something differs too", func() {
			const name = "no-watch-differs"
			t := newTenant(name, mayNotWatch)
			t.served()
			s := undoInstanceWith(controllerSettings{own: looks}, name, report, t.name,
				always(threePods(name)), deploymentOf(name))
			s.expectWatchForbidden(t.name, "10s")

			scaleToOne(name)

			s.expectReported(looksWithin, MatchRegexp(
				`Deployment `+namespace+"/"+name+` \(\.spec\.replicas changed by kubectl.*"`+t.name+
					`".*list.*watch.*deployments\.apps.*namespace `+namespace+`$`))
			Expect(replicasOf(name)(Default)).To(Equal(int32(1)))
		})
	})
})
