package reconcile_test

import (
	"fmt"
	"strings"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	authorizationv1 "k8s.io/api/authorization/v1"
	corev1 "k8s.io/api/core/v1"
	apimeta "k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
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
	// applied and that was given to the controller, whose account may only
	// read. The cli left another value than the render in the first one.
	// saidReady receives once Ready was True after that.
	given := func(name string, correction releasesv1alpha1.DriftCorrection) (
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
		mayDo(t, readOnly)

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
})
