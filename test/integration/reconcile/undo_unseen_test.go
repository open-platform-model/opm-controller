package reconcile_test

import (
	"errors"
	"sync/atomic"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	corev1 "k8s.io/api/core/v1"
	apimeta "k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/open-platform-model/library/opm/kernel"

	releasesv1alpha1 "github.com/open-platform-model/opm-controller/api/v1alpha1"
	"github.com/open-platform-model/opm-controller/internal/status"
)

// expectNotLookedFor waits until Drifted says that nobody compares, with reason.
func (s *undoSubject) expectNotLookedFor(reason string) {
	GinkgoHelper()
	Eventually(func(g Gomega) {
		condition := s.drift(g)
		g.Expect(condition.Status).To(Equal(metav1.ConditionUnknown), condition.Message)
		g.Expect(condition.Reason).To(Equal(reason), condition.Message)
	}, undoSettles, undoPoll).Should(Succeed())
}

func (s *undoSubject) ready(g Gomega) bool {
	GinkgoHelper()
	return apimeta.IsStatusConditionTrue(s.app(g).GetConditions(), status.ReadyCondition)
}

var _ = Describe("An app with Undo that is in trouble (manager-driven)", func() {
	const undo = releasesv1alpha1.DriftCorrectionUndo
	type render = func(version string) ([]*kernel.Compiled, error)
	for _, kind := range []struct {
		name, short string
		new         func(name string, of render, remove ...client.Object) *undoSubject
	}{
		{"ModuleInstance", "mi", func(name string, of render, remove ...client.Object) *undoSubject {
			return undoInstance(name, undo, "", of, remove...)
		}},
		{"ModulePackage", "pkg", func(name string, of render, remove ...client.Object) *undoSubject {
			return undoPackage(name, undo, of, remove...).undoSubject
		}},
	} {
		Describe("of a "+kind.name, func() {
			It("does not run a completed Job again while another object does not work", func() {
				name := "unseen-job-" + kind.short
				s := kind.new(name, always(migration(name), threePods(name)), jobOf(name), deploymentOf(name))
				completed(name)
				Eventually(func(g Gomega) string {
					return apimeta.FindStatusCondition(s.app(g).GetConditions(), status.HealthyCondition).Message
				}, undoSettles, undoPoll).Should(And(ContainSubstring("Deployment"), Not(ContainSubstring("Job"))))

				deleteNow(jobOf(name))

				left := func(g Gomega) {
					g.Expect(jobExists(name)).To(BeFalse())
					g.Expect(s.ready(g)).To(BeTrue())
				}
				Consistently(left, undoNever, undoPoll).Should(Succeed())
				Expect(s.healthy(Default)).To(BeFalse())
			})

			It("keeps Ready when a deleted object needs a render that fails, and puts other edits back", func() {
				name := "unseen-render-" + kind.short
				service := &corev1.Service{ObjectMeta: named(name)}
				var down atomic.Bool
				s := kind.new(name, func(string) ([]*kernel.Compiled, error) {
					if down.Load() {
						return nil, errors.New("the registry does not answer")
					}
					return []*kernel.Compiled{portedService(name, 80), settings(name, asRendered)}, nil
				}, service, configMapOf(name))
				s.expectInSync(undoSettles)
				down.Store(true)

				deleteNow(service.DeepCopy())
				s.expectNotLookedFor(status.RenderFailedReason)
				Expect(s.ready(Default)).To(BeTrue())

				editKey(kubectlEdit, name, "one")
				expectBack(name)
				Expect(s.ready(Default)).To(BeTrue())

				down.Store(false)
				Eventually(func() error {
					return k8sClient.Get(ctx, client.ObjectKeyFromObject(service), &corev1.Service{})
				}, 2*time.Minute, undoPoll).Should(Succeed())
				s.expectInSync(undoSettles)
			})
		})
	}

	It("does not say that nothing differs while a new version does not render", func() {
		const name, next = "unseen-version", "v0.2.0"
		s := undoInstance(name, undo, "", func(version string) ([]*kernel.Compiled, error) {
			if version != "v0.1.0" {
				return nil, errors.New("the module does not render")
			}
			return []*kernel.Compiled{settings(name, asRendered)}, nil
		}, configMapOf(name))
		s.expectInSync(undoSettles)

		s.change(func(mi *releasesv1alpha1.ModuleInstance) { mi.Spec.Module.Version = next })
		s.expectNotLookedFor(status.RenderFailedReason)

		s.change(func(mi *releasesv1alpha1.ModuleInstance) { mi.Spec.Module.Version = "v0.1.0" })
		s.expectInSync(undoSettles)
	})

	It("names a line that names no field also for a package that is not compared", func() {
		const name = "unseen-typo"
		s := undoPackage(name, "", always(settings(name, asRendered)), configMapOf(name))
		editAs(kubectlEdit, configMapOf(name),
			`[{"op":"add","path":"/metadata/annotations","value":{"opmodel.dev/unmanaged-fields":".data.onee"}}]`)
		s.reconcileNow("look")
		Eventually(s.fieldsNotFound, undoSettles, undoPoll).Should(HaveLen(1))
	})
})
