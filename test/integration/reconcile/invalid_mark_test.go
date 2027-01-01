package reconcile_test

import (
	"fmt"
	"io"
	"net/http"
	"strings"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/client-go/rest"

	releasesv1alpha1 "github.com/open-platform-model/opm-controller/api/v1alpha1"
	"github.com/open-platform-model/opm-controller/internal/status"
)

// invalidMarkEvent is the one event for a single object with the value ture.
func invalidMarkEvent(action, kind, name string) recordedEvent {
	return recordedEvent{
		eventType: corev1.EventTypeWarning, reason: "InvalidMark", action: action,
		note: "The annotation opmodel.dev/keep has a value that is not allowed on 1 object(s): " +
			kind + "/" + namespace + "/" + name + ` has "ture". Allowed are "true" and "false". ` +
			"Each object is kept until it is corrected.",
	}
}

// failingWrites answers every real write of the named ConfigMap with a server
// error. A dry run of it passes.
func failingWrites(name string) *rest.Config {
	return failingRequests(http.MethodPatch, name)
}

// failingRequests answers every request with the method for the named ConfigMap
// with a server error, except a dry run.
func failingRequests(method, name string) *rest.Config {
	c := rest.CopyConfig(cfg)
	c.Wrap(func(next http.RoundTripper) http.RoundTripper {
		return roundTripper(func(r *http.Request) (*http.Response, error) {
			if r.Method != method || r.URL.Query().Has("dryRun") ||
				!strings.HasSuffix(r.URL.Path, "/configmaps/"+name) {
				return next.RoundTrip(r)
			}
			return &http.Response{
				StatusCode: http.StatusInternalServerError, Request: r, ProtoMajor: 1, ProtoMinor: 1,
				Header: http.Header{"Content-Type": []string{"application/json"}},
				Body: io.NopCloser(strings.NewReader(`{"kind":"Status","apiVersion":"v1","status":"Failure",` +
					`"reason":"InternalError","message":"injected write failure","code":500}`)),
			}, nil
		})
	})
	return c
}

var _ = Describe("The InvalidMark event", func() {
	for _, kind := range []struct {
		name, short string
		new         func(name, serviceAccount string) *waitSubject
	}{
		{"ModuleInstance", "mi", newInstanceSubject},
		{"ModulePackage", "pkg", newPackageSubject},
	} {
		Context("of a "+kind.name, func() {
			subject := func(spec string) (*waitSubject, func(string) string) {
				GinkgoHelper()
				prefix := "wrong-" + spec + "-" + kind.short
				s := kind.new(prefix, "")
				DeferCleanup(func() { s.forceRemove() })
				return s, func(suffix string) string { return prefix + "-" + suffix }
			}
			invalid := func(s *waitSubject) []recordedEvent { return s.rec.withReason("InvalidMark") }

			It("names the object and the value at an apply, and none at rest", func() {
				s, name := subject("apply")
				object, plain := name("settings"), name("plain")
				DeferCleanup(func() { removeConfigMaps(object, plain) })
				s.apply(withData(renderOf([]string{object, plain}, nil), object, "one", false))
				Expect(invalid(s)).To(BeEmpty(), "nothing is marked")
				annotateByHand(object, "ture")

				By("a reconcile without a change")
				s.mustReconcile()
				Expect(invalid(s)).To(BeEmpty())
				expectReady(s)

				By("a changed render")
				s.apply(withData(renderOf([]string{object, plain}, nil), object, "two", false))
				Expect(invalid(s)).To(Equal([]recordedEvent{invalidMarkEvent("Apply", "ConfigMap", object)}))
				expectReady(s)
				expectValue(object, "two")
				Expect(liveConfigMapNamed(object).Annotations).To(HaveKeyWithValue(keepMark, "ture"))

				By("at rest again")
				s.rec.events = nil
				s.mustReconcile()
				Expect(invalid(s)).To(BeEmpty())
				expectReady(s)
			})

			It("names the value that the object has, and else the one in the module", func() {
				s, name := subject("render")
				names := []string{name("over-true"), name("over-false"), name("to-wrong"), name("hand")}
				added := name("added")
				DeferCleanup(func() { removeConfigMaps(append(names, added)...) })
				s.apply(renderOf(names, nil))
				annotateByHand(names[0], "ture")
				annotateByHand(names[1], "ture")
				annotateByHand(names[2], "true")
				annotateByHand(names[3], "typo")
				s.rec.events = nil

				next := renderOf(append(names, added), nil)
				next = withKeep(next, names[0], "true")
				next = withKeep(next, names[1], "false")
				next = withKeep(next, names[2], "wrong")
				s.apply(withKeep(next, added, "ture"))

				expectReady(s)
				Expect(liveConfigMapNamed(names[0]).Annotations).To(HaveKeyWithValue(keepMark, "ture"))
				Expect(liveConfigMapNamed(names[2]).Annotations).To(HaveKeyWithValue(keepMark, "true"))
				Expect(invalid(s)).To(HaveLen(1), "one event for all objects")
				note := invalid(s)[0].note
				Expect(note).To(ContainSubstring("on 5 object(s)"))
				Expect(note).To(ContainSubstring("ConfigMap/" + namespace + "/" + names[2] + ` has "wrong" in the module`))
				Expect(note).To(ContainSubstring("ConfigMap/" + namespace + "/" + names[3] + ` has "typo"`))
				Expect(note).To(ContainSubstring("ConfigMap/" + namespace + "/" + added + ` has "ture"`))
				for _, n := range names[:2] {
					Expect(note).To(ContainSubstring("ConfigMap/"+namespace+"/"+n+` has "ture"`),
						"a value set by hand stays over what the render has")
				}
				Expect(strings.Count(note, "in the module")).To(Equal(1))
			})

			It("is one for twelve objects, with a very long value among them", func() {
				s, name := subject("many")
				names := make([]string, 12)
				for i := range names {
					names[i] = name(fmt.Sprintf("%02d", i))
				}
				DeferCleanup(func() { removeConfigMaps(names...) })
				result := renderOf(names, nil)
				for _, n := range names {
					result = withKeep(result, n, "ture")
				}
				s.apply(withKeep(result, names[0], strings.Repeat("long\n", 1000)))

				expectReady(s)
				Expect(invalid(s)).To(HaveLen(1))
				note := invalid(s)[0].note
				Expect(note).To(ContainSubstring("on 12 object(s)"))
				Expect(note).To(ContainSubstring(`Allowed are "true" and "false".`))
				Expect(len(note)).To(BeNumerically("<=", status.EventNoteLimit))
				Expect(note).NotTo(ContainSubstring("\n"))
			})

			It("comes at a prune beside LeftBehind, and names only what the prune met", func() {
				s, name := subject("prune")
				app, marked, theirs := name("app"), name("marked"), name("theirs")
				DeferCleanup(func() { removeConfigMaps(app, marked, theirs) })
				s.apply(renderOf([]string{app, marked, theirs}, nil))
				for _, n := range []string{app, marked, theirs} {
					annotateByHand(n, "ture")
				}
				setConfigMapMeta(theirs, func(cm *corev1.ConfigMap) {
					cm.Labels["module-instance.opmodel.dev/uuid"] = identityX
				})
				before := liveConfigMapNamed(marked).UID
				s.rec.events = nil

				s.apply(renderOf([]string{app}, nil))

				Expect(liveConfigMapNamed(marked).UID).To(Equal(before))
				Expect(configMapExists(theirs)).To(BeTrue())
				Expect(invalid(s)).To(ConsistOf(
					invalidMarkEvent("Apply", "ConfigMap", app), invalidMarkEvent("Prune", "ConfigMap", marked)))
				left := s.rec.withReason(status.LeftBehindReason)
				Expect(left).To(HaveLen(1))
				Expect(left[0].note).To(ContainSubstring(marked))
				expectReady(s)
			})

			It("comes at a delete, which completes", func() {
				s, name := subject("delete")
				marked, allowed, plain := name("marked"), name("allowed"), name("plain")
				DeferCleanup(func() { removeConfigMaps(marked, allowed, plain) })
				s.apply(renderOf([]string{marked, allowed, plain}, nil))
				annotateByHand(marked, "ture")
				annotateByHand(allowed, "true")
				before := liveConfigMapNamed(marked).UID

				s.requestDelete()
				s.reconcileUntilGone()

				Expect(liveConfigMapNamed(marked).UID).To(Equal(before))
				expectConfigMapGone(plain)
				Expect(invalid(s)).To(Equal([]recordedEvent{invalidMarkEvent("Delete", "ConfigMap", marked)}))
				Expect(s.rec.withReason(status.LeftBehindReason)).To(HaveLen(1))
			})

			for _, policy := range []releasesv1alpha1.DataPolicy{
				releasesv1alpha1.DataPolicyKeep, releasesv1alpha1.DataPolicyDelete,
			} {
				It("names a claim at a delete with dataPolicy "+string(policy), func() {
					s, name := subject("claim-" + strings.ToLower(string(policy)))
					claim := name("data")
					DeferCleanup(func() { removeClaims(claim) })
					setDataPolicy(s, policy)
					s.apply(withKeep(renderOf(nil, []string{claim}), claim, "ture"))
					before := settledClaim(claim)

					s.requestDelete()
					s.reconcileUntilGone()

					expectSameClaim(before)
					Expect(invalid(s)).To(Equal([]recordedEvent{invalidMarkEvent("Delete", "PersistentVolumeClaim", claim)}))
				})
			}

			It("comes also when the write fails after the check passed", func() {
				prefix := "wrong-write-" + kind.short
				object, broken := prefix+"-settings", prefix+"-broken"
				t := newTenant(prefix, allVerbs)
				s := kind.new(prefix, t.name)
				DeferCleanup(func() {
					s.forceRemove()
					removeConfigMaps(object, broken)
				})
				version := func(value string) {
					GinkgoHelper()
					s.apply(withData(withData(renderOf([]string{object, broken}, nil), object, value, false), broken, value, false))
				}
				version("one")
				expectReady(s)
				annotateByHand(object, "ture")
				s.rec.events = nil

				s.setRestConfig(failingWrites(broken))
				version("two")

				ready := s.ready()
				Expect(ready.Reason).To(Equal(status.ApplyFailedReason))
				Expect(ready.Message).To(ContainSubstring("injected write failure"))
				Expect(s.rec.withReason(status.ApplyFailedReason)).To(HaveLen(1))
				expectValue(broken, "one")
				Expect(invalid(s)).To(Equal([]recordedEvent{invalidMarkEvent("Apply", "ConfigMap", object)}))
			})

			It("does not come at a prune that fails, and comes when the retry prunes", func() {
				prefix := "wrong-prune-fails-" + kind.short
				app, marked, stuck := prefix+"-app", prefix+"-marked", prefix+"-stuck"
				t := newTenant(prefix, allVerbs)
				s := kind.new(prefix, t.name)
				DeferCleanup(func() {
					s.forceRemove()
					removeConfigMaps(app, marked, stuck)
				})
				s.apply(renderOf([]string{app, marked, stuck}, nil))
				expectReady(s)
				annotateByHand(marked, "ture")
				s.rec.events = nil

				s.setRestConfig(failingRequests(http.MethodDelete, stuck))
				s.apply(renderOf([]string{app}, nil))

				Expect(s.ready().Reason).To(Equal(status.PruneFailedReason))
				Expect(configMapExists(stuck)).To(BeTrue())
				Expect(invalid(s)).To(BeEmpty(), "a failed prune reports no result")

				s.setRestConfig(cfg)
				s.apply(renderOf([]string{app}, nil))

				expectConfigMapGone(stuck)
				Expect(invalid(s)).To(Equal([]recordedEvent{invalidMarkEvent("Prune", "ConfigMap", marked)}))
			})

			It("does not come for a refused forced recreate, whose message names the value", func() {
				s, name := subject("force")
				marked, other := name("marked"), name("other")
				DeferCleanup(func() { removeConfigMaps(marked, other) })
				setForceConflicts(s)
				s.apply(withData(renderOf([]string{marked, other}, nil), marked, "old", true))
				annotateByHand(marked, "ture")
				annotateByHand(other, "ture")
				before := liveConfigMapNamed(marked).UID
				s.rec.events = nil

				s.apply(withData(renderOf([]string{marked, other}, nil), marked, "new", true))

				Expect(liveConfigMapNamed(marked).UID).To(Equal(before))
				expectApplyRefused(s, marked, `"ture"`, `"true"`, `"false"`)
				Expect(invalid(s)).To(BeEmpty(), "the apply touched nothing")
			})
		})
	}
})
