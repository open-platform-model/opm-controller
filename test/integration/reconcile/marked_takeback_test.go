package reconcile_test

import (
	"fmt"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/open-platform-model/opm-controller/internal/status"
)

var _ = Describe("An apply that takes an entry back on a marked object", func() {
	for _, kind := range []struct {
		name, short string
		new         func(name string, c client.WithWatch, rec *actionRecorder) takeBackSubject
	}{
		{"ModuleInstance", "mi", takeBackInstance},
		{"ModulePackage", "pkg", takeBackPackage},
	} {
		Describe("of a "+kind.name, func() {
			var rec *actionRecorder

			// installed applies a Deployment with port 80.
			installed := func(name string) takeBackSubject {
				GinkgoHelper()
				rec = &actionRecorder{}
				c, err := client.NewWithWatch(cfg, client.Options{Scheme: k8sClient.Scheme()})
				Expect(err).NotTo(HaveOccurred())
				s := kind.new(name, c, rec)
				DeferCleanup(func() {
					Expect(client.IgnoreNotFound(k8sClient.Delete(ctx, deploymentNamed(name),
						client.PropagationPolicy(metav1.DeletePropagationBackground)))).To(Succeed())
				})
				s.reconcile(rendered(portedDeployment(name, 80)))
				s.expectReady()
				return s
			}
			mark := func(name, value string) {
				GinkgoHelper()
				Expect(k8sClient.Patch(ctx, deploymentNamed(name), client.RawPatch(types.MergePatchType,
					fmt.Appendf(nil, `{"metadata":{"annotations":{%q:%q}}}`, keepMark, value)),
					client.FieldOwner("kubectl-annotate"))).To(Succeed())
			}

			It("keeps the mark, and names the entry and a wrong value in one event each", func() {
				name := "mtr-wrong-" + kind.short
				s := installed(name)
				editPort(deploymentNamed(name))
				mark(name, "ture")
				before := deploymentNamed(name).UID
				rec.events = nil

				s.reconcile(rendered(portedDeployment(name, 9090)))

				s.expectReady()
				live := deploymentNamed(name)
				Expect(live.UID).To(Equal(before))
				Expect(live.Annotations).To(HaveKeyWithValue(keepMark, "ture"))
				Expect(portOfDeployment(name)).To(Equal(int32(9090)))
				Expect(rec.withReason(status.FieldsTakenBackReason)).To(HaveLen(1))
				Expect(rec.withReason("InvalidMark")).To(Equal([]recordedEvent{invalidMarkEvent("Apply", "Deployment", name)}))
			})

			It("sends no InvalidMark and takes nothing when another object is refused", func() {
				name := "mtr-refused-" + kind.short
				s := installed(name)
				editPort(deploymentNamed(name))
				mark(name, "ture")
				before := deploymentNamed(name)
				rec.events = nil

				s.reconcile(rendered(portedDeployment(name, 9090), portedService(name, 99999)))

				Expect(s.ready().Reason).To(Equal(status.ApplyFailedReason))
				Expect(deploymentNamed(name).ResourceVersion).To(Equal(before.ResourceVersion))
				Expect(rec.withReason("InvalidMark")).To(BeEmpty(), "the apply touched nothing")
				Expect(rec.withReason(status.FieldsTakenBackReason)).To(BeEmpty())
			})

			It("is refused under forceConflicts when another program holds the entry", func() {
				name := "mtr-other-" + kind.short
				s := installed(name)
				s.force()
				Expect(k8sClient.Patch(ctx, deploymentNamed(name), client.RawPatch(types.JSONPatchType,
					[]byte(`[{"op":"replace","path":"/spec/template/spec/containers/0/ports/0/containerPort","value":8080}]`)),
					client.FieldOwner("some-ui"))).To(Succeed())
				mark(name, "true")
				before := deploymentNamed(name)
				rec.events = nil

				s.reconcile(rendered(portedDeployment(name, 9090)))

				ready := s.ready()
				Expect(ready.Status).To(Equal(metav1.ConditionFalse))
				Expect(ready.Reason).To(Equal(status.ApplyFailedReason))
				Expect(ready.Message).To(ContainSubstring("it is marked with opmodel.dev/keep"))
				Expect(ready.Message).To(ContainSubstring("some-ui holds"))
				after := deploymentNamed(name)
				Expect(after.UID).To(Equal(before.UID))
				Expect(after.ResourceVersion).To(Equal(before.ResourceVersion))
				Expect(rec.withReason(status.ApplyFailedReason)).To(HaveLen(1))
				Expect(rec.withReason(status.ApplyFailedReason)[0].eventType).To(Equal(corev1.EventTypeWarning))

				By("the mark is taken off: force deletes the object and creates it again")
				Expect(k8sClient.Patch(ctx, deploymentNamed(name), client.RawPatch(types.MergePatchType,
					fmt.Appendf(nil, `{"metadata":{"annotations":{%q:null}}}`, keepMark)),
					client.FieldOwner("kubectl-annotate"))).To(Succeed())
				s.reconcile(rendered(portedDeployment(name, 9090)))
				s.expectReady()
				Expect(deploymentNamed(name).UID).NotTo(Equal(before.UID))
				Expect(portOfDeployment(name)).To(Equal(int32(9090)))
			})
		})
	}
})
