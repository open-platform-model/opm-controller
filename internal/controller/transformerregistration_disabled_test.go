package controller

import (
	"context"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	releasesv1alpha1 "github.com/open-platform-model/opm-controller/api/v1alpha1"
)

var _ = Describe("The verdict of a claim whose catalog the Platform switched off", func() {
	It("says so, and says nothing of an enabled or unsubscribed one", func() {
		off, on := false, true
		plat := &releasesv1alpha1.Platform{
			ObjectMeta: metav1.ObjectMeta{Name: platformSingletonName},
			Spec: releasesv1alpha1.PlatformSpec{Registry: map[string]releasesv1alpha1.Subscription{
				"example.com/off@v0": {Version: "0.1.0", Enable: &off},
				"example.com/on@v0":  {Version: "0.1.0", Enable: &on},
			}},
		}
		r := &TransformerRegistrationReconciler{
			Client: fake.NewClientBuilder().WithScheme(k8sClient.Scheme()).WithObjects(plat).Build(),
		}
		ctx := context.Background()

		Expect(r.disabledNote(ctx, "example.com/off@v0")).To(ContainSubstring(
			`set spec.registry["example.com/off@v0"].enable to true`))
		Expect(r.disabledNote(ctx, "example.com/on@v0")).To(BeEmpty())
		Expect(r.disabledNote(ctx, "example.com/other@v0")).To(BeEmpty())
	})
})
