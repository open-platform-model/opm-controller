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

// A suspended app is left alone, also by the takeover of an entry that
// somebody changed by hand.
var _ = Describe("An entry changed by hand in a suspended namespace", func() {
	annotate := func(value string) {
		GinkgoHelper()
		Expect(k8sClient.Patch(ctx, &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: namespace}},
			client.RawPatch(types.MergePatchType,
				fmt.Appendf(nil, `{"metadata":{"annotations":{%q:%s}}}`, namespaceSuspendKey, value)))).To(Succeed())
	}

	for _, kind := range []struct {
		name, short string
		new         func(name string, c client.WithWatch, rec *actionRecorder) takeBackSubject
	}{
		{"ModuleInstance", "mi", takeBackInstance},
		{"ModulePackage", "pkg", takeBackPackage},
	} {
		It("is not taken back for a "+kind.name+" before the suspension ends", func() {
			name := "nst-" + kind.short
			rec := &actionRecorder{}
			c, err := client.NewWithWatch(cfg, client.Options{Scheme: k8sClient.Scheme()})
			Expect(err).NotTo(HaveOccurred())
			s := kind.new(name, c, rec)
			DeferCleanup(func() {
				annotate("null")
				Expect(client.IgnoreNotFound(k8sClient.Delete(ctx, deploymentNamed(name),
					client.PropagationPolicy(metav1.DeletePropagationBackground)))).To(Succeed())
			})
			s.reconcile(rendered(portedDeployment(name, 80)))
			s.expectReady()
			editPort(deploymentNamed(name))
			before := deploymentNamed(name)
			rec.events = nil

			annotate(`"true"`)
			s.reconcile(rendered(portedDeployment(name, 9090)))

			Expect(s.ready().Reason).To(Equal(status.SuspendedReason))
			after := deploymentNamed(name)
			Expect(after.ResourceVersion).To(Equal(before.ResourceVersion), "nothing was written")
			Expect(rec.withReason(status.FieldsTakenBackReason)).To(BeEmpty())

			annotate("null")
			s.reconcile(rendered(portedDeployment(name, 9090)))

			s.expectReady()
			Expect(portOfDeployment(name)).To(Equal(int32(9090)))
			Expect(rec.withReason(status.FieldsTakenBackReason)).To(HaveLen(1))
		})
	}
})
