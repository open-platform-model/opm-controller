package reconcile_test

import (
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	corev1 "k8s.io/api/core/v1"

	releasesv1alpha1 "github.com/open-platform-model/opm-controller/api/v1alpha1"
	"github.com/open-platform-model/opm-controller/internal/status"
)

var _ = Describe("Objects that leave the render while prune is off", func() {
	for _, row := range []struct {
		kind       string
		newSubject func(name, sa string) *waitSubject
	}{
		{"ModuleInstance", newInstanceSubject},
		{"ModulePackage", newPackageSubject},
	} {
		It("are named in one event for a "+row.kind, func() {
			suffix := map[string]string{"ModuleInstance": "mi", "ModulePackage": "pkg"}[row.kind]
			keep, drop := "unpruned-keep-"+suffix, "unpruned-drop-"+suffix
			s := row.newSubject("unpruned-"+suffix, "")
			DeferCleanup(func() {
				s.forceRemove()
				removeConfigMaps(keep, drop)
			})
			s.apply(renderOf([]string{keep, drop}, nil))
			switch obj := s.object().(type) {
			case *releasesv1alpha1.ModuleInstance:
				obj.Spec.Prune = new(false)
				Expect(k8sClient.Update(ctx, obj)).To(Succeed())
			case *releasesv1alpha1.ModulePackage:
				obj.Spec.Prune = new(false)
				Expect(k8sClient.Update(ctx, obj)).To(Succeed())
			}
			s.rec.events = nil

			s.apply(renderOf([]string{keep}, nil))

			events := s.rec.withReason(status.LeftBehindReason)
			Expect(events).To(HaveLen(1))
			Expect(events[0].eventType).To(Equal(corev1.EventTypeNormal))
			Expect(events[0].note).To(ContainSubstring("ConfigMap/" + namespace + "/" + drop))
			Expect(events[0].note).NotTo(ContainSubstring(keep))
			Expect(events[0].note).To(ContainSubstring("may still be in the cluster"))
			Expect(configMapExists(drop)).To(BeTrue())

			s.apply(renderOf([]string{keep}, nil))
			Expect(s.rec.withReason(status.LeftBehindReason)).To(HaveLen(1))
		})
	}
})
