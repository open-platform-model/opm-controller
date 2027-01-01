package reconcile_test

import (
	"encoding/json"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	corev1 "k8s.io/api/core/v1"
	rbacv1 "k8s.io/api/rbac/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/open-platform-model/library/opm/k8s/labels"
	"github.com/open-platform-model/library/opm/kernel"

	releasesv1alpha1 "github.com/open-platform-model/opm-controller/api/v1alpha1"
	"github.com/open-platform-model/opm-controller/internal/render"
	"github.com/open-platform-model/opm-controller/internal/status"
)

const markedSentence = ": it is marked with opmodel.dev/keep, so it is not deleted and created again: "

func setForceConflicts(s *waitSubject) {
	GinkgoHelper()
	obj := s.object()
	rollout := &releasesv1alpha1.RolloutSpec{ForceConflicts: true}
	switch o := obj.(type) {
	case *releasesv1alpha1.ModuleInstance:
		o.Spec.Rollout = rollout
	case *releasesv1alpha1.ModulePackage:
		o.Spec.Rollout = rollout
	}
	Expect(k8sClient.Update(ctx, obj)).To(Succeed())
}

// withData gives a rendered ConfigMap its data. The API server refuses to
// change the data of an immutable one.
func withData(result *render.RenderResult, name, value string, immutable bool) *render.RenderResult {
	GinkgoHelper()
	return editRendered(result, name, func(obj map[string]any) {
		obj["data"] = map[string]any{"value": value}
		obj["immutable"] = immutable
	})
}

func expectValue(name, value string) {
	GinkgoHelper()
	Expect(liveConfigMapNamed(name).Data).To(Equal(map[string]string{"value": value}))
}

// expectApplyRefused asserts that the last reconcile ended with a refused
// apply: Ready and one Warning event, each with all of parts, and no other
// report.
func expectApplyRefused(s *waitSubject, parts ...string) {
	GinkgoHelper()
	ready := s.ready()
	Expect(ready).NotTo(BeNil())
	Expect(ready.Status).To(Equal(metav1.ConditionFalse))
	Expect(ready.Reason).To(Equal(status.ApplyFailedReason))
	Expect(s.condition(status.StalledCondition)).To(BeNil(), "a refused apply is retried and not stalled")
	events := s.rec.withReason(status.ApplyFailedReason)
	Expect(events).To(HaveLen(1))
	Expect(events[0].eventType).To(Equal(corev1.EventTypeWarning))
	for _, part := range parts {
		Expect(ready.Message).To(ContainSubstring(part))
		Expect(events[0].note).To(ContainSubstring(part))
	}
	Expect(s.rec.withReason(status.ClaimConflictReason)).To(BeEmpty(), "ClaimConflict is for an unmarked claim")
	Expect(s.rec.withReason(status.AppliedReason)).To(BeEmpty())
}

// withObject adds an object of the instance to a render.
func withObject(result *render.RenderResult, obj map[string]any) *render.RenderResult {
	GinkgoHelper()
	meta := obj["metadata"].(map[string]any)
	meta["labels"] = map[string]any{
		labels.ManagedBy:          labels.ManagedByController,
		labels.ModuleInstanceUUID: stubInstanceUUID,
	}
	raw, err := json.Marshal(obj)
	Expect(err).NotTo(HaveOccurred())
	name := meta["name"].(string)
	result.Resources = append(result.Resources,
		&kernel.Compiled{JSON: raw, Instance: name, Component: name, Transformer: "kubernetes#simple"})
	return result
}

var _ = Describe("forceConflicts and an object marked with opmodel.dev/keep", func() {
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
				prefix := "force-" + spec + "-" + kind.short
				s := kind.new(prefix, "")
				DeferCleanup(func() { s.forceRemove() })
				setForceConflicts(s)
				return s, func(suffix string) string { return prefix + "-" + suffix }
			}

			It("leaves it in place when it is marked in the cluster, and applies nothing", func() {
				s, name := subject("live")
				marked, plain, second, added, stale := name("marked"), name("plain"), name("second"), name("added"), name("stale")
				DeferCleanup(func() { removeConfigMaps(marked, plain, second, added, stale) })
				first := renderOf([]string{marked, plain, second, stale}, nil)
				first = withData(first, marked, "old", true)
				first = withData(first, plain, "old", true)
				s.apply(withData(first, second, "old", false))
				annotateByHand(marked, "true")
				before, plainBefore := liveConfigMapNamed(marked).UID, liveConfigMapNamed(plain).UID
				secondBefore := liveConfigMapNamed(second).ResourceVersion
				inventory := subjectInventory(s)
				s.rec.events = nil

				next := renderOf([]string{marked, plain, second, added}, nil)
				next = withData(next, marked, "new", true)
				next = withData(next, plain, "new", true)
				s.apply(withData(next, second, "new", false))

				Expect(liveConfigMapNamed(marked).UID).To(Equal(before))
				expectValue(marked, "old")
				Expect(liveConfigMapNamed(plain).UID).To(Equal(plainBefore), "the unmarked one is not created again either")
				Expect(liveConfigMapNamed(second).ResourceVersion).To(Equal(secondBefore), "nothing of the render is written")
				Expect(configMapExists(added)).To(BeFalse(), "nothing of the render is created")
				Expect(configMapExists(stale)).To(BeTrue(), "nothing is pruned")
				Expect(subjectInventory(s)).To(ConsistOf(inventory))
				expectApplyRefused(s, "ConfigMap "+namespace+"/"+marked+markedSentence, "field is immutable")

				By("the retry decides the same")
				result := s.mustReconcile()
				Expect(result.RequeueAfter).To(BeNumerically(">", 0))
				Expect(liveConfigMapNamed(marked).UID).To(Equal(before))
				Expect(configMapExists(added)).To(BeFalse())
			})

			It("leaves it in place when only the new version brings the mark", func() {
				s, name := subject("render")
				marked := name("marked")
				DeferCleanup(func() { removeConfigMaps(marked) })
				s.apply(withData(renderOf([]string{marked}, nil), marked, "old", true))
				before := liveConfigMapNamed(marked).UID
				s.rec.events = nil

				s.apply(withKeep(withData(renderOf([]string{marked}, nil), marked, "new", true), marked, "true"))

				Expect(liveConfigMapNamed(marked).UID).To(Equal(before))
				expectValue(marked, "old")
				Expect(liveConfigMapNamed(marked).Annotations).NotTo(HaveKey(keepMark), "nothing was applied")
				expectApplyRefused(s, "ConfigMap "+namespace+"/"+marked+markedSentence, "field is immutable")
			})

			for _, policy := range []releasesv1alpha1.DataPolicy{releasesv1alpha1.DataPolicyDelete, ""} {
				short := "unset"
				if policy != "" {
					short = "delete"
				}
				It("leaves a marked claim in place, with dataPolicy "+short, func() {
					s, name := subject("claim-" + short)
					config, claim := name("config"), name("claim")
					DeferCleanup(func() {
						removeClaims(claim)
						removeConfigMaps(config)
					})
					setDataPolicy(s, policy)
					s.apply(withKeep(renderWithClassedClaim(nil, claim, "fast"), claim, "true"))
					before := settledClaim(claim)
					s.rec.events = nil

					s.apply(withKeep(renderWithClassedClaim([]string{config}, claim, "slow"), claim, "true"))

					expectSameClaim(before)
					Expect(configMapExists(config)).To(BeFalse(), "nothing of the render is applied")
					expectApplyRefused(s, "PersistentVolumeClaim "+namespace+"/"+claim+markedSentence, "immutable")
				})
			}

			It("applies an update that the API server accepts", func() {
				s, name := subject("accepted")
				marked := name("marked")
				DeferCleanup(func() { removeConfigMaps(marked) })
				s.apply(withData(renderOf([]string{marked}, nil), marked, "old", false))
				annotateByHand(marked, "true")
				before := liveConfigMapNamed(marked).UID

				s.apply(withData(renderOf([]string{marked}, nil), marked, "new", false))

				expectReady(s)
				Expect(liveConfigMapNamed(marked).UID).To(Equal(before))
				expectValue(marked, "new")
			})

			It("applies the version once the mark is false, or once the change is taken back", func() {
				s, name := subject("resolved")
				marked, second := name("marked"), name("second")
				DeferCleanup(func() { removeConfigMaps(marked, second) })
				version := func(value, other string) *render.RenderResult {
					return withData(withData(renderOf([]string{marked, second}, nil), marked, value, true), second, other, false)
				}
				s.apply(version("one", "one"))
				annotateByHand(marked, "true")
				before := liveConfigMapNamed(marked).UID
				s.rec.events = nil
				s.apply(version("two", "two"))
				expectApplyRefused(s, marked)

				By("the change is taken back")
				s.apply(version("one", "three"))
				expectReady(s)
				Expect(liveConfigMapNamed(marked).UID).To(Equal(before))
				expectValue(second, "three")

				By("the change comes again, and the mark is set to false")
				s.rec.events = nil
				s.apply(version("two", "four"))
				expectApplyRefused(s, marked)
				expectValue(second, "three")
				annotateByHand(marked, "false")
				s.apply(version("two", "four"))
				expectReady(s)
				Expect(liveConfigMapNamed(marked).UID).NotTo(Equal(before))
				expectValue(marked, "two")
				expectValue(second, "four")
			})

			It("names every marked object, and the value of a mark with a typing error", func() {
				s, name := subject("message")
				marked, typo := name("marked"), name("wrong")
				DeferCleanup(func() { removeConfigMaps(marked, typo) })
				version := func(value string) *render.RenderResult {
					return withData(withData(renderOf([]string{marked, typo}, nil), marked, value, true), typo, value, true)
				}
				s.apply(version("old"))
				annotateByHand(marked, "true")
				annotateByHand(typo, "ture")
				before := liveConfigMapNamed(typo).UID
				s.rec.events = nil

				s.apply(version("new"))

				Expect(liveConfigMapNamed(typo).UID).To(Equal(before))
				expectValue(typo, "old")
				expectApplyRefused(s, "ConfigMap "+namespace+"/"+marked+markedSentence,
					"ConfigMap "+namespace+"/"+typo, "ture", "field is immutable")
			})

			// The ClusterRole of the app gives its account the right to patch
			// Secrets. It is applied first, so the check before it gets no
			// verdict on the Secret, and the apply itself reaches it.
			It("leaves it in place when the account may not judge it before the app's rights are applied", func() {
				prefix := "force-rights-" + kind.short
				emptyPatch := client.RawPatch(types.MergePatchType, []byte(`{}`))
				secrets := func(verbs ...string) rbacv1.PolicyRule {
					return rbacv1.PolicyRule{APIGroups: []string{""}, Resources: []string{"secrets"}, Verbs: verbs}
				}
				secret := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: prefix + "-secret", Namespace: namespace}}
				role := &rbacv1.ClusterRole{ObjectMeta: metav1.ObjectMeta{Name: prefix + "-app"}}
				t := newTenant(prefix, allVerbs)
				t.role.Rules = append(t.role.Rules, secrets(allVerbs...))
				Expect(k8sClient.Update(ctx, t.role)).To(Succeed())
				admin := &rbacv1.ClusterRole{
					ObjectMeta: metav1.ObjectMeta{Name: prefix + "-admin"},
					Rules: []rbacv1.PolicyRule{{APIGroups: []string{rbacv1.GroupName}, Resources: []string{"clusterroles"},
						Verbs: append([]string{"escalate"}, allVerbs...)}},
				}
				account := []rbacv1.Subject{{Kind: rbacv1.ServiceAccountKind, Name: t.name, Namespace: namespace}}
				adminBinding := &rbacv1.ClusterRoleBinding{
					ObjectMeta: metav1.ObjectMeta{Name: prefix + "-admin"}, Subjects: account,
					RoleRef: rbacv1.RoleRef{APIGroup: rbacv1.GroupName, Kind: "ClusterRole", Name: admin.Name},
				}
				appBinding := &rbacv1.RoleBinding{
					ObjectMeta: metav1.ObjectMeta{Name: prefix + "-app", Namespace: namespace}, Subjects: account,
					RoleRef: rbacv1.RoleRef{APIGroup: rbacv1.GroupName, Kind: "ClusterRole", Name: role.Name},
				}
				s := kind.new(prefix, t.name)
				DeferCleanup(func() {
					s.forceRemove()
					for _, obj := range []client.Object{secret, role, admin, adminBinding, appBinding} {
						Expect(client.IgnoreNotFound(k8sClient.Delete(ctx, obj))).To(Succeed())
					}
				})
				for _, obj := range []client.Object{admin, adminBinding, appBinding} {
					Expect(k8sClient.Create(ctx, obj)).To(Succeed())
				}
				Eventually(func() error {
					return t.client().Patch(ctx, role.DeepCopy(), emptyPatch, client.DryRunAll)
				}).Should(MatchError(ContainSubstring("not found")), "the account may write ClusterRoles by now")
				Eventually(func() error {
					return t.client().Patch(ctx, secret.DeepCopy(), emptyPatch, client.DryRunAll)
				}).Should(MatchError(ContainSubstring("not found")), "the account may write Secrets by now")

				version := func(value string, verbs ...any) *render.RenderResult {
					result := withObject(renderOf(nil, nil), map[string]any{
						"apiVersion": "rbac.authorization.k8s.io/v1", "kind": "ClusterRole",
						"metadata": map[string]any{"name": role.Name},
						"rules": []any{map[string]any{
							"apiGroups": []any{""}, "resources": []any{"secrets"}, "verbs": verbs,
						}},
					})
					return withObject(result, map[string]any{
						"apiVersion": "v1", "kind": "Secret", "immutable": true,
						"metadata": map[string]any{"name": secret.Name, "namespace": namespace,
							"annotations": map[string]any{keepMark: "true"}},
						"data": map[string]any{"key": value},
					})
				}
				setForceConflicts(s)
				deletes := &deleteLog{}
				s.setRestConfig(deletes.config())
				s.apply(version("b2xk", "get"))
				expectReady(s)
				Expect(k8sClient.Get(ctx, client.ObjectKeyFromObject(secret), secret)).To(Succeed())
				before := secret.UID

				t.role.Rules[len(t.role.Rules)-1] = secrets("get", "list", "watch", "create", "delete")
				Expect(k8sClient.Update(ctx, t.role)).To(Succeed())
				t.expectForbidden("patch the Secret", func(c client.Client) error {
					return c.Patch(ctx, secret.DeepCopy(), emptyPatch, client.DryRunAll)
				})
				s.rec.events = nil

				s.apply(version("bmV3", "get", "patch"))

				Expect(k8sClient.Get(ctx, client.ObjectKeyFromObject(role), role)).To(Succeed())
				Expect(role.Rules).To(Equal([]rbacv1.PolicyRule{secrets("get", "patch")}),
					"the check let the apply begin, and the rights came first")
				Expect(deletes.sent()).NotTo(ContainElement(ContainSubstring("/secrets/")), "no delete is sent for the Secret")
				Expect(k8sClient.Get(ctx, client.ObjectKeyFromObject(secret), secret)).To(Succeed())
				Expect(secret.UID).To(Equal(before))
				Expect(secret.Data).To(HaveKeyWithValue("key", []byte("old")))
				expectApplyRefused(s, secret.Name, keepMark)
			})
		})
	}
})
