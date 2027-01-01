package reconcile_test

import (
	"net/http"
	"strings"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	appsv1 "k8s.io/api/apps/v1"
	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	apimeta "k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/open-platform-model/library/opm/kernel"

	releasesv1alpha1 "github.com/open-platform-model/opm-controller/api/v1alpha1"
	"github.com/open-platform-model/opm-controller/internal/status"
)

const (
	// healthLate is the latest that Healthy may be while an app is followed.
	healthLate = 15 * time.Second
	// oneLook is longer than the pause between two looks at a followed app. A
	// spec that lets it pass does not meet a look that was planned before.
	oneLook = 12 * time.Second
)

// setDeployment does the work of the Deployment controller, which envtest does
// not run.
func setDeployment(name string, of func(*appsv1.Deployment) appsv1.DeploymentStatus) {
	GinkgoHelper()
	Eventually(func(g Gomega) {
		live := deploymentOf(name)
		g.Expect(k8sClient.Get(ctx, client.ObjectKeyFromObject(live), live)).To(Succeed())
		live.Status = of(live)
		g.Expect(k8sClient.Status().Update(ctx, live)).To(Succeed())
	}, undoSettles, undoPoll).Should(Succeed())
}

// available ends the rollout of a Deployment.
func available(name string) {
	GinkgoHelper()
	setDeployment(name, func(live *appsv1.Deployment) appsv1.DeploymentStatus {
		n := *live.Spec.Replicas
		return appsv1.DeploymentStatus{
			ObservedGeneration: live.Generation, Replicas: n, UpdatedReplicas: n, ReadyReplicas: n, AvailableReplicas: n,
		}
	})
}

// crashed takes the pods of a Deployment down.
func crashed(name string) {
	GinkgoHelper()
	setDeployment(name, func(live *appsv1.Deployment) appsv1.DeploymentStatus {
		n := *live.Spec.Replicas
		return appsv1.DeploymentStatus{
			ObservedGeneration: live.Generation, Replicas: n, UpdatedReplicas: n, UnavailableReplicas: n,
		}
	})
}

// stuck puts a Deployment past its progress deadline.
func stuck(name string) {
	GinkgoHelper()
	setDeployment(name, func(live *appsv1.Deployment) appsv1.DeploymentStatus {
		return appsv1.DeploymentStatus{
			ObservedGeneration: live.Generation, Replicas: *live.Spec.Replicas,
			Conditions: []appsv1.DeploymentCondition{{
				Type: appsv1.DeploymentProgressing, Status: corev1.ConditionFalse, Reason: "ProgressDeadlineExceeded",
			}},
		}
	})
}

// failedForGood ends a Job in failure, as the Job controller does.
func failedForGood(name string) {
	GinkgoHelper()
	job := jobOf(name)
	Expect(k8sClient.Get(ctx, client.ObjectKeyFromObject(job), job)).To(Succeed())
	now := metav1.Now()
	job.Status.StartTime, job.Status.Failed = &now, 1
	for _, kind := range []batchv1.JobConditionType{batchv1.JobFailureTarget, batchv1.JobFailed} {
		job.Status.Conditions = append(job.Status.Conditions, batchv1.JobCondition{
			Type: kind, Status: corev1.ConditionTrue, Reason: batchv1.JobReasonBackoffLimitExceeded,
			LastProbeTime: now, LastTransitionTime: now,
		})
	}
	Expect(k8sClient.Status().Update(ctx, job)).To(Succeed())
}

// appliedAgo moves the last apply of the app into the past.
func (s *undoSubject) appliedAgo(ago time.Duration) {
	GinkgoHelper()
	Eventually(func(g Gomega) {
		at := metav1.NewTime(time.Now().Add(-ago))
		app := s.app(g)
		switch app := app.(type) {
		case *releasesv1alpha1.ModuleInstance:
			app.Status.LastAppliedAt = &at
		case *releasesv1alpha1.ModulePackage:
			app.Status.LastAppliedAt = &at
		}
		g.Expect(k8sClient.Status().Update(ctx, app)).To(Succeed())
	}, undoSettles, undoPoll).Should(Succeed())
}

// judged returns Healthy as "reason: message".
func (s *undoSubject) judged(g Gomega) string {
	GinkgoHelper()
	condition := apimeta.FindStatusCondition(s.app(g).GetConditions(), status.HealthyCondition)
	g.Expect(condition).NotTo(BeNil(), "there is no condition Healthy")
	return condition.Reason + ": " + condition.Message
}

// looks is how often the controller read the Deployment.
func (s *undoSubject) looks(name string) int {
	return len(s.tap.matching(func(r wireRequest) bool {
		return r.method == http.MethodGet && !r.watch && strings.HasSuffix(r.path, "/deployments/"+name)
	}))
}

// followedApp is an app of either kind.
type followedApp struct {
	*undoSubject
	reconcileNow func(request string)
}

func startApp(
	kind, name string, correction releasesv1alpha1.DriftCorrection, remove []client.Object, objects ...*kernel.Compiled,
) followedApp {
	GinkgoHelper()
	if kind == packageKind {
		pkg := undoPackage(name, correction, always(objects...), remove...)
		return followedApp{pkg.undoSubject, pkg.reconcileNow}
	}
	s := undoInstance(name, correction, "", always(objects...), remove...)
	return followedApp{s, s.reconcileNow}
}

var _ = Describe("How soon Healthy is right (manager-driven)", func() {
	judgedAs := func(s followedApp, reason string) {
		GinkgoHelper()
		Eventually(s.judged, healthLate, undoPoll).Should(HavePrefix(reason + ":"))
	}
	deploymentApp := func(kind, name string, correction releasesv1alpha1.DriftCorrection) followedApp {
		GinkgoHelper()
		return startApp(kind, name, correction, []client.Object{deploymentOf(name)}, threePods(name))
	}

	DescribeTable("names a Job that ended in failure",
		func(kind, name string) {
			s := startApp(kind, name, "", []client.Object{jobOf(name), deploymentOf(name)}, threePods(name), migration(name))
			available(name)

			failedForGood(name)

			judgedAs(s, status.JobFailedReason)
			Expect(s.judged(Default)).To(ContainSubstring("Job " + namespace + "/" + name))
			Expect(s.condition(status.HealthyCondition).Status).To(Equal(metav1.ConditionFalse))
			Expect(s.condition(status.ReadyCondition).Status).To(Equal(metav1.ConditionTrue))

			By("a Deployment that is stuck beside it")
			stuck(name)
			Eventually(s.judged, healthLate, undoPoll).Should(MatchRegexp(
				"^JobFailed: .*Job " + namespace + "/" + name + ".*Deployment " + namespace + "/" + name))
		},
		Entry("of an instance", instanceKind, "follow-job"),
		Entry("of a package", packageKind, "follow-job-pkg"),
	)

	DescribeTable("is right within 15 seconds, 4 minutes after the apply, without a render",
		func(kind, name string, isStuck bool) {
			s := deploymentApp(kind, name, "")
			reason := status.NotRolledOutReason
			if isStuck {
				stuck(name)
				reason = status.ProgressDeadlineExceededReason
			}
			judgedAs(s, reason)
			s.appliedAgo(4 * time.Minute)
			renders := s.renderer.count()
			time.Sleep(oneLook)
			Expect(s.judged(Default)).To(HavePrefix(reason + ":"))

			available(name)

			Eventually(s.healthy, healthLate, undoPoll).Should(BeTrue())
			Expect(s.renderer.count()).To(Equal(renders), "it rendered")
		},
		Entry("for an instance that rolls out", instanceKind, "follow-slow", false),
		Entry("for an instance that is stuck", instanceKind, "follow-stuck", true),
		Entry("for a package that rolls out", packageKind, "follow-slow-pkg", false),
		Entry("for a package that is stuck", packageKind, "follow-stuck-pkg", true),
	)

	It("goes on looking at the other objects when a Job has failed", func() {
		const name = "follow-beside-job"
		s := startApp(instanceKind, name, "", []client.Object{jobOf(name), deploymentOf(name)},
			threePods(name), migration(name))
		failedForGood(name)
		judgedAs(s, status.JobFailedReason)
		s.appliedAgo(4 * time.Minute)
		time.Sleep(oneLook)
		Expect(s.judged(Default)).To(ContainSubstring("0/2 objects ready"))

		available(name)

		Eventually(s.judged, healthLate, undoPoll).Should(ContainSubstring("1/2 objects ready"))
	})

	DescribeTable("is right within 15 seconds after a request on an app that is stuck for an hour",
		func(kind, name string) {
			s := deploymentApp(kind, name, "")
			stuck(name)
			judgedAs(s, status.ProgressDeadlineExceededReason)
			s.appliedAgo(time.Hour)
			time.Sleep(oneLook)

			s.reconcileNow("look again")
			time.Sleep(oneLook)
			available(name)

			Eventually(s.healthy, healthLate, undoPoll).Should(BeTrue())
		},
		Entry("for an instance", instanceKind, "follow-request"),
		Entry("for a package", packageKind, "follow-request-pkg"),
	)

	DescribeTable("is right within 15 seconds after an undo, an hour after the apply",
		func(kind, name string) {
			s := deploymentApp(kind, name, releasesv1alpha1.DriftCorrectionUndo)
			s.rolledOut(name)
			s.appliedAgo(time.Hour)
			scaleToOne(name)
			Eventually(replicasOf(name), undoWithin, undoPoll).Should(Equal(int32(3)))
			judgedAs(s, status.NotRolledOutReason)
			time.Sleep(oneLook)

			available(name)

			Eventually(s.healthy, healthLate, undoPoll).Should(BeTrue())
		},
		Entry("for an instance", instanceKind, "follow-undo"),
		Entry("for a package", packageKind, "follow-undo-pkg"),
	)

	DescribeTable("looks seldom when 10 minutes have passed",
		func(kind, name string, isStuck bool) {
			s := deploymentApp(kind, name, "")
			reason := status.NotRolledOutReason
			if isStuck {
				stuck(name)
				reason = status.ProgressDeadlineExceededReason
			}
			judgedAs(s, reason)
			s.appliedAgo(11 * time.Minute)
			time.Sleep(oneLook)
			before := s.looks(name)
			Expect(before).To(BeNumerically(">", 0))

			Consistently(func() int { return s.looks(name) }, oneLook, undoPoll).Should(Equal(before))
			Expect(s.judged(Default)).To(HavePrefix(reason + ":"))
		},
		Entry("at an instance that rolls out", instanceKind, "follow-ends", false),
		Entry("at an instance that is stuck", instanceKind, "follow-ends-stuck", true),
		Entry("at a package that is stuck", packageKind, "follow-ends-pkg", true),
	)
})
