package reconcile_test

import (
	"fmt"
	"strconv"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	releasesv1alpha1 "github.com/open-platform-model/opm-controller/api/v1alpha1"
	"github.com/open-platform-model/opm-controller/internal/render"
	"github.com/open-platform-model/opm-controller/internal/status"
)

const kubectlAnnotate = "kubectl-annotate"

// appliedRecord returns what the status keeps of the last apply: the digest of
// the render and the inventory.
func appliedRecord(s *waitSubject) (string, *releasesv1alpha1.Inventory) {
	GinkgoHelper()
	switch obj := s.object().(type) {
	case *releasesv1alpha1.ModuleInstance:
		return obj.Status.LastAppliedRenderDigest, obj.Status.Inventory
	case *releasesv1alpha1.ModulePackage:
		return obj.Status.LastAppliedRenderDigest, obj.Status.Inventory
	}
	Fail("the subject is gone")
	return "", nil
}

func expectNotDrifted(s *waitSubject, step string) {
	GinkgoHelper()
	if drifted := s.condition(status.DriftedCondition); drifted != nil {
		Expect(drifted.Status).To(Equal(metav1.ConditionFalse), "%s: %s: %s", step, drifted.Reason, drifted.Message)
	}
}

var _ = Describe("An object that is marked by hand while its module writes false", func() {
	for _, kind := range []struct {
		name, short string
		new         func(name, serviceAccount string) *waitSubject
	}{
		{"ModuleInstance", "mi", newInstanceSubject},
		{"ModulePackage", "pkg", newPackageSubject},
	} {
		Context("of a "+kind.name, func() {
			// subject creates an app with one object. version is a render of
			// it with a value in its data and, when keep is not empty, with
			// the mark that the module writes.
			subject := func(spec string) (s *waitSubject, object string, version func(value, keep string) *render.RenderResult) {
				GinkgoHelper()
				prefix := "false-" + spec + "-" + kind.short
				object = prefix + "-db"
				s = kind.new(prefix, "")
				DeferCleanup(func() {
					s.forceRemove()
					removeConfigMaps(object)
				})
				return s, object, func(value, keep string) *render.RenderResult {
					GinkgoHelper()
					result := withData(renderOf([]string{object}, nil), object, value, false)
					if keep != "" {
						result = withKeep(result, object, keep)
					}
					return result
				}
			}

			It("keeps the mark through every reconcile, and stays when the app is deleted", func() {
				s, object, version := subject("hand")
				change := func(value, moduleVersion string) {
					GinkgoHelper()
					setVersion(s, value, moduleVersion)
					s.apply(version(value, "false"))
					expectReady(s)
					expectValue(object, value)
				}
				change("one", "v0.1.0")
				before := liveConfigMapNamed(object)
				Expect(before.Annotations).To(HaveKeyWithValue(keepMark, "false"), "a new object gets the value of the module")
				annotateByHand(object, "true")
				expectMark := func(step string) {
					GinkgoHelper()
					cm := liveConfigMapNamed(object)
					Expect(cm.Annotations).To(HaveKeyWithValue(keepMark, "true"), step)
					Expect(markManagers(cm)).To(Equal([]string{kubectlAnnotate}), step)
					Expect(cm.UID).To(Equal(before.UID), step)
				}

				s.mustReconcile()
				expectMark("a reconcile with nothing changed")
				change("two", "v0.1.0")
				expectMark("a changed setting")
				change("two", "v0.2.0")
				expectMark("a new version of the module")
				s.restart()
				s.mustReconcile()
				expectMark("a restart")
				change("three", "v0.2.0")
				expectMark("a changed setting after the restart")

				s.requestDelete()
				s.reconcileUntilGone()
				expectMark("the delete of the app")
				Expect(s.rec.withReason(status.LeftBehindReason)).To(HaveLen(1))
			})

			It("keeps the mark that an earlier version of the module set too", func() {
				s, object, version := subject("both")
				s.apply(version("one", ""))
				annotateByHand(object, "true")
				s.apply(version("two", "true"))
				Expect(markManagers(liveConfigMapNamed(object))).To(ConsistOf(kubectlAnnotate, "opm-controller"), "both hold it")

				s.apply(version("three", "false"))

				expectReady(s)
				expectValue(object, "three")
				Expect(liveConfigMapNamed(object).Annotations).To(HaveKeyWithValue(keepMark, "true"))

				By("the next version, when only the user is left as its owner")
				s.apply(version("four", "false"))
				expectValue(object, "four")
				Expect(liveConfigMapNamed(object).Annotations).To(HaveKeyWithValue(keepMark, "true"))
				Expect(markManagers(liveConfigMapNamed(object))).To(Equal([]string{kubectlAnnotate}))
			})

			It("loses a mark that only an earlier version of the module set, and goes with the app", func() {
				s, object, version := subject("module")
				s.apply(version("one", "true"))
				Expect(liveConfigMapNamed(object).Annotations).To(HaveKeyWithValue(keepMark, "true"))

				s.apply(version("two", "false"))

				expectReady(s)
				Expect(liveConfigMapNamed(object).Annotations).To(HaveKeyWithValue(keepMark, "false"))
				s.requestDelete()
				s.reconcileUntilGone()
				expectConfigMapGone(object)
			})

			It("goes with the app once the user took the mark off again", func() {
				s, object, version := subject("off")
				s.apply(version("one", "false"))
				annotateByHand(object, "true")
				s.apply(version("two", "false"))
				Expect(liveConfigMapNamed(object).Annotations).To(HaveKeyWithValue(keepMark, "true"))

				annotateByHand(object, "")
				s.mustReconcile()
				expectNotDrifted(s, "after the mark was taken off")
				s.apply(version("three", "false"))
				Expect(liveConfigMapNamed(object).Annotations).NotTo(HaveKeyWithValue(keepMark, "true"))

				s.requestDelete()
				s.reconcileUntilGone()
				expectConfigMapGone(object)
			})

			It("keeps a wrong value, which InvalidMark names", func() {
				s, object, version := subject("wrong")
				s.apply(version("one", "false"))
				annotateByHand(object, "ture")
				before := liveConfigMapNamed(object).UID
				s.rec.events = nil

				s.apply(version("two", "false"))

				expectReady(s)
				expectValue(object, "two")
				Expect(liveConfigMapNamed(object).Annotations).To(HaveKeyWithValue(keepMark, "ture"))
				Expect(s.rec.withReason("InvalidMark")).To(Equal([]recordedEvent{invalidMarkEvent("Apply", "ConfigMap", object)}))

				s.requestDelete()
				s.reconcileUntilGone()
				Expect(liveConfigMapNamed(object).UID).To(Equal(before))
				Expect(s.rec.withReason("InvalidMark")).To(Equal([]recordedEvent{invalidMarkEvent("Delete", "ConfigMap", object)}))
			})

			for _, last := range []string{"false", ""} {
				It("keeps the mark through a wrong value of the module, and then through "+strconv.Quote(last), func() {
					s, object, version := subject("typo" + last)
					s.apply(version("one", "false"))
					annotateByHand(object, "true")
					before := liveConfigMapNamed(object).UID
					s.rec.events = nil
					expectMark := func(value string) {
						GinkgoHelper()
						expectReady(s)
						expectValue(object, value)
						cm := liveConfigMapNamed(object)
						Expect(cm.Annotations).To(HaveKeyWithValue(keepMark, "true"))
						Expect(markManagers(cm)).To(Equal([]string{kubectlAnnotate}))
					}

					s.apply(version("two", "False"))

					expectMark("two")
					Expect(s.rec.withReason("InvalidMark")).To(Equal([]recordedEvent{{
						eventType: corev1.EventTypeWarning, reason: "InvalidMark", action: "Apply",
						note: "The annotation opmodel.dev/keep has a value that is not allowed on 1 object(s): ConfigMap/" +
							namespace + "/" + object + ` has "False" in the module. Allowed are "true" and "false".`,
					}}))
					s.mustReconcile()
					expectNotDrifted(s, "under the wrong value of the module")

					s.rec.events = nil
					s.apply(version("three", last))
					expectMark("three")
					Expect(s.rec.withReason("InvalidMark")).To(BeEmpty())

					s.requestDelete()
					s.reconcileUntilGone()
					Expect(liveConfigMapNamed(object).UID).To(Equal(before))
				})
			}

			It("is not deleted and created again under forceConflicts", func() {
				s, object, version := subject("force")
				immutable := func(value string) *render.RenderResult {
					return withKeep(withData(version(value, ""), object, value, true), object, "false")
				}
				setForceConflicts(s)
				s.apply(immutable("one"))
				annotateByHand(object, "true")
				before := liveConfigMapNamed(object).UID
				s.rec.events = nil

				s.apply(immutable("two"))

				after := liveConfigMapNamed(object)
				Expect(after.UID).To(Equal(before))
				Expect(after.Annotations).To(HaveKeyWithValue(keepMark, "true"))
				expectValue(object, "one")
				expectApplyRefused(s, "ConfigMap "+namespace+"/"+object+markedSentence, "field is immutable")
			})

			It("leaves the digest of the render and the inventory as they are", func() {
				s, object, version := subject("record")
				s.apply(version("one", "false"))
				digest, inventory := appliedRecord(s)
				Expect(digest).NotTo(BeEmpty())
				annotateByHand(object, "true")

				s.apply(version("two", "false"))
				other, _ := appliedRecord(s)
				Expect(other).NotTo(Equal(digest), "the render changed")
				s.apply(version("one", "false"))

				expectValue(object, "one")
				Expect(liveConfigMapNamed(object).Annotations).To(HaveKeyWithValue(keepMark, "true"))
				again, after := appliedRecord(s)
				Expect(again).To(Equal(digest), "the same render has the same digest, with and without the mark")
				Expect(after.Digest).To(Equal(inventory.Digest))
				Expect(after.Entries).To(Equal(inventory.Entries))

				By("the app is at rest, so nothing is written")
				written := liveConfigMapNamed(object).ResourceVersion
				s.rec.events = nil
				s.mustReconcile()
				Expect(liveConfigMapNamed(object).ResourceVersion).To(Equal(written))
				Expect(s.rec.withReason(status.AppliedReason)).To(BeEmpty())
			})
		})
	}

	// Only a ModuleInstance has a drift check.
	for i, c := range []struct{ value, rendered string }{
		{"true", "false"}, {"ture", "false"}, {"true", "False"}, {"ture", "true"},
	} {
		value := c.value
		It("is no drift with the value "+value+" over "+c.rendered+", and another change of it is", func() {
			object := fmt.Sprintf("false-drift-%d", i)
			s := newInstanceSubject(object, "")
			DeferCleanup(func() {
				s.forceRemove()
				removeConfigMaps(object)
			})
			s.apply(withKeep(withData(renderOf([]string{object}, nil), object, "one", false), object, c.rendered))
			expectReady(s)
			expectNotDrifted(s, "after the first apply")
			annotateByHand(object, value)
			marked := liveConfigMapNamed(object).ResourceVersion

			s.mustReconcile()

			expectReady(s)
			expectNotDrifted(s, "marked by hand")
			Expect(liveConfigMapNamed(object).ResourceVersion).To(Equal(marked), "nothing is written")

			By("somebody changes the data too")
			cm := liveConfigMapNamed(object)
			cm.Data["value"] = "changed-by-hand"
			Expect(k8sClient.Update(ctx, cm)).To(Succeed())
			s.mustReconcile()
			drifted := s.condition(status.DriftedCondition)
			Expect(drifted).NotTo(BeNil())
			Expect(drifted.Status).To(Equal(metav1.ConditionTrue))
			Expect(drifted.Message).To(ContainSubstring("ConfigMap " + namespace + "/" + object))
		})
	}
})
