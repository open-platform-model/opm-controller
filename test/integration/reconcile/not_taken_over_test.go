package reconcile_test

import (
	"fmt"
	"strings"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	admissionv1 "k8s.io/api/admissionregistration/v1"
	authorizationv1 "k8s.io/api/authorization/v1"
	corev1 "k8s.io/api/core/v1"
	apimeta "k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/apimachinery/pkg/watch"
	"k8s.io/client-go/kubernetes/scheme"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/open-platform-model/library/opm/k8s/labels"

	releasesv1alpha1 "github.com/open-platform-model/opm-controller/api/v1alpha1"
	"github.com/open-platform-model/opm-controller/internal/status"
)

// notTakenOver is the reason as a person and a program read it.
const notTakenOver = "NotTakenOver"

var _ = Describe("Taking an app of the cli over (manager-driven)", func() {
	const (
		undo   = releasesv1alpha1.DriftCorrectionUndo
		report = releasesv1alpha1.DriftCorrectionReport
		// firstRetry is the first delay of the backoff, and time to work.
		firstRetry = 5*time.Second + undoWithin
	)
	readOnly := []string{"get", "list", "watch"}

	// mayDo changes the rights of the tenant on ConfigMaps, and waits until the
	// API server knows them.
	mayDo := func(t *tenant, verbs []string) {
		GinkgoHelper()
		t.role.Rules[0].Verbs = verbs
		Expect(k8sClient.Update(ctx, t.role)).To(Succeed())
		Eventually(func(g Gomega) bool {
			review := &authorizationv1.SubjectAccessReview{Spec: authorizationv1.SubjectAccessReviewSpec{
				User: "system:serviceaccount:" + namespace + ":" + t.name,
				ResourceAttributes: &authorizationv1.ResourceAttributes{
					Namespace: namespace, Verb: "patch", Resource: "configmaps",
				},
			}}
			g.Expect(k8sClient.Create(ctx, review)).To(Succeed())
			return review.Status.Allowed
		}, undoSettles, undoPoll).Should(Equal(len(verbs) == len(allVerbs)))
	}

	// given is an app of the ConfigMaps <name>-a and <name>-b that the cli
	// applied and that was given to the controller, after refuse made the
	// cluster refuse its changes. The cli left another value than the render in
	// the first one. saidReady receives once Ready was True after that.
	givenTo := func(name string, correction releasesv1alpha1.DriftCorrection, refuse func(*tenant)) (
		s *undoSubject, t *tenant, saidReady chan struct{},
	) {
		GinkgoHelper()
		first, second := name+"-a", name+"-b"
		t = newTenant(name, allVerbs)
		s = undoInstance(name, correction, name, always(settings(first, asRendered), settings(second, asRendered)),
			configMapOf(first), configMapOf(second))

		s.change(func(mi *releasesv1alpha1.ModuleInstance) { mi.Spec.Owner = releasesv1alpha1.OwnerCLI })
		Eventually(func(g Gomega) string {
			ready := apimeta.FindStatusCondition(s.instance(g).Status.Conditions, status.ReadyCondition)
			g.Expect(ready).NotTo(BeNil())
			return ready.Reason
		}, undoSettles, undoPoll).Should(Equal(status.ManagedExternallyReason))
		for _, cm := range []string{first, second} {
			live := liveConfigMapNamed(cm)
			value := asRendered
			if cm == first {
				value = byHand
			}
			Expect(k8sClient.Delete(ctx, configMapOf(cm))).To(Succeed())
			meta := named(cm)
			meta.Labels = live.Labels
			meta.Labels[labels.ManagedBy] = labels.ManagedByCLI
			Expect(k8sClient.Create(ctx, &corev1.ConfigMap{
				ObjectMeta: meta, Data: map[string]string{"one": value, "two": "rendered"},
			}, client.FieldOwner(labels.ManagedByCLI))).To(Succeed())
		}
		refuse(t)

		c, err := client.NewWithWatch(cfg, client.Options{Scheme: scheme.Scheme})
		Expect(err).NotTo(HaveOccurred())
		w, err := c.Watch(ctx, &releasesv1alpha1.ModuleInstanceList{}, client.InNamespace(namespace),
			client.MatchingFields{"metadata.name": name},
			&client.ListOptions{Raw: &metav1.ListOptions{ResourceVersion: s.instance(Default).ResourceVersion}})
		Expect(err).NotTo(HaveOccurred())
		DeferCleanup(w.Stop)
		saidReady = make(chan struct{}, 1)
		go func() {
			for e := range w.ResultChan() {
				mi, ok := e.Object.(*releasesv1alpha1.ModuleInstance)
				if e.Type == watch.Modified && ok &&
					apimeta.IsStatusConditionTrue(mi.Status.Conditions, status.ReadyCondition) {
					select {
					case saidReady <- struct{}{}:
					default:
					}
				}
			}
		}()
		s.change(func(mi *releasesv1alpha1.ModuleInstance) { mi.Spec.Owner = releasesv1alpha1.OwnerController })
		return s, t, saidReady
	}
	// given is such an app whose account may only read.
	given := func(name string, correction releasesv1alpha1.DriftCorrection) (*undoSubject, *tenant, chan struct{}) {
		GinkgoHelper()
		return givenTo(name, correction, func(t *tenant) { mayDo(t, readOnly) })
	}

	// tryChange asks the API server whether it takes a change of a ConfigMap.
	tryChange := func(configMap string) func() error {
		return func() error {
			return k8sClient.Patch(ctx, configMapOf(configMap),
				client.RawPatch(types.MergePatchType, []byte(`{"data":{"tried":"yes"}}`)), client.DryRunAll)
		}
	}
	// policyRefuses makes a policy that refuses each change of one ConfigMap
	// with reason, and waits until the API server applies it.
	policyRefuses := func(configMap string, reason metav1.StatusReason) *admissionv1.ValidatingAdmissionPolicyBinding {
		GinkgoHelper()
		policy := &admissionv1.ValidatingAdmissionPolicy{
			ObjectMeta: metav1.ObjectMeta{Name: configMap},
			Spec: admissionv1.ValidatingAdmissionPolicySpec{
				MatchConstraints: &admissionv1.MatchResources{ResourceRules: []admissionv1.NamedRuleWithOperations{{
					ResourceNames: []string{configMap},
					RuleWithOperations: admissionv1.RuleWithOperations{
						Operations: []admissionv1.OperationType{admissionv1.Update},
						Rule: admissionv1.Rule{
							APIGroups: []string{""}, APIVersions: []string{"v1"}, Resources: []string{"configmaps"},
						},
					},
				}}},
				Validations: []admissionv1.Validation{{Expression: "false", Message: "not here", Reason: &reason}},
			},
		}
		binding := &admissionv1.ValidatingAdmissionPolicyBinding{
			ObjectMeta: metav1.ObjectMeta{Name: configMap},
			Spec: admissionv1.ValidatingAdmissionPolicyBindingSpec{
				PolicyName: configMap, ValidationActions: []admissionv1.ValidationAction{admissionv1.Deny},
			},
		}
		for _, obj := range []client.Object{policy, binding} {
			Expect(k8sClient.Create(ctx, obj)).To(Succeed())
			DeferCleanup(func() { Expect(client.IgnoreNotFound(k8sClient.Delete(ctx, obj))).To(Succeed()) })
		}
		Eventually(tryChange(configMap), undoSettles, undoPoll).Should(MatchError(ContainSubstring("not here")))
		return binding
	}

	expectNotTakenOver := func(s *undoSubject) {
		GinkgoHelper()
		Eventually(func(g Gomega) {
			mi := s.instance(g)
			ready := apimeta.FindStatusCondition(mi.Status.Conditions, status.ReadyCondition)
			g.Expect(ready).NotTo(BeNil())
			g.Expect(ready.Status).To(Equal(metav1.ConditionFalse), "%s: %s", ready.Reason, ready.Message)
			g.Expect(ready.Reason).To(Equal(notTakenOver), ready.Message)
			g.Expect(mi.Status.ObservedGeneration).To(Equal(mi.Generation))
		}, undoWithin, undoPoll).Should(Succeed())
	}
	expectTakenOver := func(name string, within time.Duration) {
		GinkgoHelper()
		Eventually(func(g Gomega) {
			for _, cm := range []string{name + "-a", name + "-b"} {
				var live corev1.ConfigMap
				g.Expect(k8sClient.Get(ctx, client.ObjectKeyFromObject(configMapOf(cm)), &live)).To(Succeed())
				g.Expect(live.Labels).To(HaveKeyWithValue(labels.ManagedBy, labels.ManagedByController))
				g.Expect(live.Data).To(HaveKeyWithValue("one", asRendered))
			}
		}, within, undoPoll).Should(Succeed())
	}
	stored := func(name string) func(wireRequest) bool {
		return func(r wireRequest) bool {
			return !r.dryRun && (writesTo("configmaps", name+"-a")(r) || writesTo("configmaps", name+"-b")(r))
		}
	}

	It("takes the app over by itself once the account has the right", func() {
		const name = "handed-itself"
		s, t, saidReady := given(name, "")
		expectNotTakenOver(s)
		Expect(saidReady).NotTo(Receive(), "a wait for Ready must not end")

		// Nobody touches the instance after this.
		mayDo(t, allVerbs)

		expectTakenOver(name, 2*firstRetry)
		s.waitReady()
	})

	It("says that it is suspended while its namespace is, and NotTakenOver again after it", func() {
		const name = "handed-suspended"
		s, t, saidReady := given(name, undo)
		expectNotTakenOver(s)

		markNamespace(namespaceSuspendKey, suspends)
		s.expectSuspended()
		mayDo(t, allVerbs)
		Consistently(keyOf(name+"-a", "one"), undoNever, undoPoll).Should(Equal(byHand))
		mayDo(t, readOnly)

		markNamespace(namespaceSuspendKey, "")
		expectNotTakenOver(s)
		Expect(saidReady).NotTo(Receive())

		mayDo(t, allVerbs)
		expectTakenOver(name, 2*firstRetry)
		s.waitReady()
	})

	// Objects that are compared one by one wait for each other, so a later look
	// could find nothing that fails.
	for _, correction := range []releasesv1alpha1.DriftCorrection{undo, report} {
		It(fmt.Sprintf("stays not Ready with %s through all tries, and undoes nothing until then", correction), func() {
			name := "handed-" + strings.ToLower(string(correction))
			s, t, saidReady := given(name, correction)
			expectNotTakenOver(s)
			written := len(s.tap.matching(stored(name)))
			before := []string{liveConfigMapNamed(name + "-a").ResourceVersion, liveConfigMapNamed(name + "-b").ResourceVersion}

			for try := range 4 {
				s.reconcileNow(fmt.Sprintf("try-%d", try))
				expectNotTakenOver(s)
			}

			Expect(saidReady).NotTo(Receive())
			Expect(s.tap.matching(stored(name))).To(HaveLen(written), "nothing was tried to be written")
			Expect([]string{liveConfigMapNamed(name + "-a").ResourceVersion, liveConfigMapNamed(name + "-b").ResourceVersion}).
				To(Equal(before))
			Expect(keyOf(name+"-a", "one")(Default)).To(Equal(byHand))
			Expect(s.undone(Default)).To(BeEmpty())

			mayDo(t, allVerbs)
			s.reconcileNow("with-the-right")
			expectTakenOver(name, undoWithin)
			s.waitReady()
		})
	}

	// The policy refuses the first ConfigMap only. The second one is compared,
	// and differs in the label that names who looks after it.
	for _, refusal := range []struct {
		name    string
		reason  metav1.StatusReason
		drifted string
	}{
		{"handed-invalid", metav1.StatusReasonInvalid, ""},
		{"handed-forbidden", metav1.StatusReasonForbidden, status.DriftCheckForbiddenReason},
	} {
		It("calls the label of the cli no hand edit, and names a real one beside it: "+string(refusal.reason), func() {
			name, second := refusal.name, refusal.name+"-b"
			var binding *admissionv1.ValidatingAdmissionPolicyBinding
			s, _, _ := givenTo(name, "", func(*tenant) { binding = policyRefuses(name+"-a", refusal.reason) })
			expectNotTakenOver(s)
			drifted := func(g Gomega) *metav1.Condition {
				return apimeta.FindStatusCondition(s.instance(g).Status.Conditions, status.DriftedCondition)
			}
			expectNoEdit := func() {
				GinkgoHelper()
				if refusal.drifted == "" {
					Expect(drifted(Default)).To(BeNil(), "nobody edited anything")
					return
				}
				Expect(drifted(Default)).To(HaveField("Reason", refusal.drifted))
			}
			expectNoEdit()

			edit := func(value string) {
				GinkgoHelper()
				Expect(k8sClient.Patch(ctx, configMapOf(second),
					client.RawPatch(types.MergePatchType, []byte(`{"data":{"two":"`+value+`"}}`)),
					client.FieldOwner(kubectlEdit))).To(Succeed())
			}
			edit(byHand)
			s.reconcileNow("edited")
			expectNotTakenOver(s)
			Expect(drifted(Default)).NotTo(BeNil())
			Expect(drifted(Default).Reason).To(Equal(status.DriftDetectedReason))
			Expect(drifted(Default).Message).To(ContainSubstring(second + " (.data.two changed by " + kubectlEdit + ")"))

			edit("rendered")
			s.reconcileNow("edited-back")
			expectNotTakenOver(s)
			expectNoEdit()

			Expect(k8sClient.Delete(ctx, binding)).To(Succeed())
			Eventually(tryChange(name+"-a"), undoSettles, undoPoll).Should(Succeed())
			s.reconcileNow("without-the-policy")
			expectTakenOver(name, undoWithin)
			s.waitReady()
			Expect(drifted(Default)).To(BeNil())
		})
	}
})
