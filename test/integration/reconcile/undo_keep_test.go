package reconcile_test

import (
	"fmt"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"

	releasesv1alpha1 "github.com/open-platform-model/opm-controller/api/v1alpha1"
)

// An object that is marked with opmodel.dev/keep is undone like any other, and
// the mark stays as somebody set it.
var _ = Describe("Undoing edits of an object that is marked to stay", func() {
	const (
		undo   = releasesv1alpha1.DriftCorrectionUndo
		report = releasesv1alpha1.DriftCorrectionReport
	)

	// start runs an app with the ConfigMap name, whose module writes the mark
	// with the value written, or no mark when that is empty.
	start := func(kind, name string, correction releasesv1alpha1.DriftCorrection, written string) *undoSubject {
		GinkgoHelper()
		mark := ""
		if written != "" {
			mark = fmt.Sprintf("metadata: annotations: %q: %q\n", keepMark, written)
		}
		objects := always(ownedObject("v1", "ConfigMap", name, mark+`data: one: "rendered"`))
		if kind == packageKind {
			return undoPackage(name, correction, objects, configMapOf(name)).undoSubject
		}
		return undoInstance(name, correction, "", objects, configMapOf(name))
	}
	edit := func(name string) {
		GinkgoHelper()
		Expect(k8sClient.Patch(ctx, configMapOf(name), client.RawPatch(types.MergePatchType,
			[]byte(`{"metadata":{"labels":{"mine":"x"}},"data":{"one":"by hand"}}`)),
			client.FieldOwner("kubectl-edit"))).To(Succeed())
	}

	DescribeTable("puts the edit back, keeps the mark and deletes nothing",
		func(kind, name, written, byHand string) {
			s := start(kind, name, undo, written)
			before := liveConfigMapNamed(name)
			annotateByHand(name, byHand)

			edit(name)

			Eventually(func(g Gomega) {
				live := liveConfigMapNamed(name)
				g.Expect(live.Data).To(HaveKeyWithValue("one", "rendered"))
				g.Expect(live.Labels).NotTo(HaveKey("mine"))
			}, undoWithin, undoPoll).Should(Succeed())
			Consistently(annotationsOf(name), undoNever, undoPoll).Should(HaveKeyWithValue(keepMark, byHand))
			s.expectInSync(undoSettles)
			after := liveConfigMapNamed(name)
			Expect(after.UID).To(Equal(before.UID), "it is the same object")
			Expect(markManagers(after)).To(Equal([]string{kubectlAnnotate}), "the mark is still the one of the user")
			Expect(s.undoneNotes(Default)).NotTo(ContainSubstring(keepMark))
		},
		Entry("where the module writes false", instanceKind, "undo-keep-false", "false", "true"),
		Entry("where the module writes nothing", instanceKind, "undo-keep-none", "", "true"),
		Entry("where the mark has a wrong value, which counts as set", instanceKind, "undo-keep-wrong", "false", "ture"),
		Entry("in a package whose module writes false", packageKind, "undo-keep-pkg", "false", "true"),
	)

	It("does not report such a mark", func() {
		const name = "undo-keep-report"
		s := start(instanceKind, name, report, "false")
		annotateByHand(name, "true")
		edit(name)

		s.expectReported(undoSettles, And(ContainSubstring(`.data.one`), Not(ContainSubstring(keepMark))))
	})

	It("puts the mark of the module back where somebody took it off", func() {
		const name = "undo-keep-off"
		start(instanceKind, name, undo, "true")

		annotateByHand(name, "false")

		Eventually(annotationsOf(name), undoWithin, undoPoll).Should(HaveKeyWithValue(keepMark, "true"))
	})
})
