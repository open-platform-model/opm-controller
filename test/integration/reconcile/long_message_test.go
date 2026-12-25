package reconcile_test

import (
	"context"
	"fmt"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	oerrors "github.com/open-platform-model/library/opm/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	ctrl "sigs.k8s.io/controller-runtime"

	releasesv1alpha1 "github.com/open-platform-model/opm-controller/api/v1alpha1"
	"github.com/open-platform-model/opm-controller/internal/apply"
	opmreconcile "github.com/open-platform-model/opm-controller/internal/reconcile"
	"github.com/open-platform-model/opm-controller/internal/render"
	"github.com/open-platform-model/opm-controller/internal/status"
)

// failingRenderer refuses every render with err.
type failingRenderer struct{ err error }

func (f failingRenderer) RenderModule(
	context.Context, string, string, string, string, *releasesv1alpha1.RawValues,
) (*render.RenderResult, error) {
	return nil, f.err
}

var _ = Describe("A failure with very many problems", func() {
	DescribeTable("is written to the status, within the limit",
		func(name string, err error, contains string) {
			rec := &actionRecorder{}
			params := &opmreconcile.ModuleInstanceParams{
				Client:          k8sClient,
				APIReader:       k8sClient,
				RestConfig:      cfg,
				ResourceManager: apply.NewResourceManager(k8sClient, "opm-controller"),
				EventRecorder:   rec,
				Renderer:        failingRenderer{err: err},
			}
			nn := types.NamespacedName{Namespace: "default", Name: name}
			Expect(k8sClient.Create(ctx, &releasesv1alpha1.ModuleInstance{
				ObjectMeta: metav1.ObjectMeta{Name: nn.Name, Namespace: nn.Namespace},
				Spec: releasesv1alpha1.ModuleInstanceSpec{
					Module: releasesv1alpha1.ModuleReference{Path: "example.com/m@v0", Version: "v0.1.0"},
				},
			})).To(Succeed())
			DeferCleanup(func() {
				var cur releasesv1alpha1.ModuleInstance
				Expect(k8sClient.Get(ctx, nn, &cur)).To(Succeed())
				cur.Finalizers = nil
				Expect(k8sClient.Update(ctx, &cur)).To(Succeed())
				Expect(k8sClient.Delete(ctx, &cur)).To(Succeed())
			})

			Expect(k8sClient.Create(ctx, &releasesv1alpha1.Platform{
				ObjectMeta: metav1.ObjectMeta{Name: "cluster"},
				Spec:       releasesv1alpha1.PlatformSpec{Type: "kubernetes"},
			})).To(Succeed())
			DeferCleanup(func() {
				plat := &releasesv1alpha1.Platform{ObjectMeta: metav1.ObjectMeta{Name: "cluster"}}
				Expect(k8sClient.Delete(ctx, plat)).To(Succeed())
			})

			for range 2 {
				_, reconcileErr := opmreconcile.ReconcileModuleInstance(ctx, params, ctrl.Request{NamespacedName: nn})
				Expect(reconcileErr).NotTo(HaveOccurred())
			}

			var got releasesv1alpha1.ModuleInstance
			Expect(k8sClient.Get(ctx, nn, &got)).To(Succeed())
			Expect(got.Status.ObservedGeneration).To(Equal(got.Generation), "the status write went through")
			for _, c := range got.Status.Conditions {
				Expect(len(c.Message)).To(BeNumerically("<=", releasesv1alpha1.MaxConditionMessage), c.Type)
				if c.Type == status.ReadyCondition {
					Expect(c.Message).To(ContainSubstring(contains))
				}
			}
		},
		Entry("600 unresolved demands", "very-many-demands",
			render.ExplainedGenerated(context.Background(), manyDemands(600), ""),
			"and 595 more: see kubectl get platform cluster -o yaml"),
		Entry("a plain error of 60000 bytes", "very-long-error",
			fmt.Errorf("%s", bigText()), "and"),
	)
})

func manyDemands(n int) error {
	demands := &oerrors.UnresolvedDemandsError{}
	for i := range n {
		demands.Demands = append(demands.Demands, oerrors.UnresolvedDemand{
			Component: fmt.Sprintf("c%03d", i), FQN: fmt.Sprintf("example.com/x/resources/r%03d@v1", i), Kind: "resource",
		})
	}
	return demands
}

func bigText() string {
	text := ""
	for i := range 600 {
		text += fmt.Sprintf("problem %03d and a long explanation of it that fills the line up to a hundred bytes....\n", i)
	}
	return text
}
