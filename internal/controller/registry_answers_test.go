package controller

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/open-platform-model/library/opm/kernel"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	releasesv1alpha1 "github.com/open-platform-model/opm-controller/api/v1alpha1"
	platformstore "github.com/open-platform-model/opm-controller/internal/platform"
)

// What a TransformerRegistration and the Platform say about a registry that
// does not serve a catalog.
var _ = Describe("A registry that does not serve a catalog", func() {
	const hint = "registryAuth.secretName"
	var cacheDir string

	BeforeEach(func() {
		// The module cache must not answer for the registry under test.
		was, set := os.LookupEnv("CUE_CACHE_DIR")
		cacheDir = GinkgoT().TempDir()
		Expect(os.Setenv("CUE_CACHE_DIR", cacheDir)).To(Succeed())
		DeferCleanup(func() {
			if set {
				Expect(os.Setenv("CUE_CACHE_DIR", was)).To(Succeed())
				return
			}
			Expect(os.Unsetenv("CUE_CACHE_DIR")).To(Succeed())
		})
	})

	answering := func(code int) string {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(code) }))
		DeferCleanup(srv.Close)
		return "opmodel.dev=" + strings.TrimPrefix(srv.URL, "http://") + "+insecure"
	}

	DescribeTable("reads true on the claim and on the Platform",
		func(code int, want string, login bool) {
			ctx := context.Background()
			registry := answering(code)

			claim := createClaim(ctx, nextClaimNamespace())
			r := acceptanceReconciler(kernel.New(kernel.WithRegistry(registry)))
			claimMessage := readyOf(judge(ctx, r, claim.Name)).Message

			// Other specs leave accepted claims behind, and the Platform
			// resolves every one of them beside its own catalogs.
			deleteAllClaims()
			platforms := newPlatformReconciler(platformstore.NewStore(), kernel.New(kernel.WithRegistry(registry)), registry)
			plat := &releasesv1alpha1.Platform{
				ObjectMeta: metav1.ObjectMeta{Name: platformSingletonName},
				Spec: releasesv1alpha1.PlatformSpec{Type: "kubernetes", Registry: map[string]releasesv1alpha1.Subscription{
					"opmodel.dev/catalogs/opm@v4": {Version: "4.9.2"},
				}},
			}
			Expect(k8sClient.Create(ctx, plat)).To(Succeed())
			DeferCleanup(deletePlatform)
			_, err := platforms.Reconcile(ctx, clusterRequest)
			Expect(err).NotTo(HaveOccurred())

			for kind, message := range map[string]string{
				"TransformerRegistration": claimMessage,
				"Platform":                readyCondition(fetchPlatform()).Message,
			} {
				Expect(message).To(ContainSubstring(want), kind)
				Expect(strings.Contains(message, hint)).To(Equal(login), kind+": "+message)
			}
		},
		Entry("401", 401, "the registry refused access to", true),
		Entry("403", 403, "is not in the registry, or access to it is refused", true),
		Entry("no such module", 404, "is not in the registry", true),
		Entry("429", 429, "the registry limits the number of requests", false),
	)
})
