package reconcile_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"sync"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	corev1 "k8s.io/api/core/v1"
	rbacv1 "k8s.io/api/rbac/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/rest"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/open-platform-model/library/opm/k8s/labels"
	"github.com/open-platform-model/library/opm/kernel"

	releasesv1alpha1 "github.com/open-platform-model/opm-controller/api/v1alpha1"
	"github.com/open-platform-model/opm-controller/internal/render"
	"github.com/open-platform-model/opm-controller/internal/status"
)

// keepMark is the annotation as a user writes it, not the library's name for
// it: the text is what counts.
const keepMark = "opmodel.dev/keep"

// editRendered changes the rendered object of the given name.
func editRendered(result *render.RenderResult, name string, edit func(obj map[string]any)) *render.RenderResult {
	GinkgoHelper()
	for _, compiled := range result.Resources {
		var obj map[string]any
		Expect(json.Unmarshal(compiled.JSON, &obj)).To(Succeed())
		if obj["metadata"].(map[string]any)["name"] != name {
			continue
		}
		edit(obj)
		raw, err := json.Marshal(obj)
		Expect(err).NotTo(HaveOccurred())
		compiled.JSON = raw
		return result
	}
	Fail("the render holds no object named " + name)
	return nil
}

// withKeep sets the mark on the rendered object of the given name, as a
// module that sets it does.
func withKeep(result *render.RenderResult, name, value string) *render.RenderResult {
	GinkgoHelper()
	return editRendered(result, name, func(obj map[string]any) {
		obj["metadata"].(map[string]any)["annotations"] = map[string]any{keepMark: value}
	})
}

// withSecret adds a Secret of the instance to a render.
func withSecret(result *render.RenderResult, name string) *render.RenderResult {
	GinkgoHelper()
	raw, err := json.Marshal(map[string]any{
		"apiVersion": "v1", "kind": "Secret",
		"metadata": map[string]any{"name": name, "namespace": namespace, "labels": map[string]any{
			labels.ManagedBy:          labels.ManagedByController,
			labels.ModuleInstanceUUID: stubInstanceUUID,
		}},
		"data": map[string]any{"key": "dmFsdWU="},
	})
	Expect(err).NotTo(HaveOccurred())
	result.Resources = append(result.Resources,
		&kernel.Compiled{JSON: raw, Instance: name, Component: name, Transformer: "kubernetes#simple"})
	return result
}

// annotateByHand writes the mark as `kubectl annotate` does: a merge patch
// under kubectl's own field manager. An empty value takes it off.
func annotateByHand(name, value string) {
	GinkgoHelper()
	mark := "null"
	if value != "" {
		mark = fmt.Sprintf("%q", value)
	}
	Expect(k8sClient.Patch(ctx, &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: namespace}},
		client.RawPatch(types.MergePatchType, fmt.Appendf(nil, `{"metadata":{"annotations":{%q:%s}}}`, keepMark, mark)),
		client.FieldOwner("kubectl-annotate"))).To(Succeed())
}

// markManagers names the field managers that own the mark of an object.
func markManagers(obj client.Object) []string {
	var out []string
	for _, entry := range obj.GetManagedFields() {
		if entry.FieldsV1 != nil && bytes.Contains(entry.FieldsV1.GetRawBytes(), []byte(`"f:`+keepMark+`"`)) {
			out = append(out, entry.Manager)
		}
	}
	return out
}

func subjectInventory(s *waitSubject) []string {
	GinkgoHelper()
	switch obj := s.object().(type) {
	case *releasesv1alpha1.ModuleInstance:
		return inventoryNames(obj.Status.Inventory)
	case *releasesv1alpha1.ModulePackage:
		return inventoryNames(obj.Status.Inventory)
	}
	Fail("the subject is gone")
	return nil
}

func setDataPolicy(s *waitSubject, policy releasesv1alpha1.DataPolicy) {
	GinkgoHelper()
	obj := s.object()
	switch o := obj.(type) {
	case *releasesv1alpha1.ModuleInstance:
		o.Spec.DataPolicy = policy
	case *releasesv1alpha1.ModulePackage:
		o.Spec.DataPolicy = policy
	}
	Expect(k8sClient.Update(ctx, obj)).To(Succeed())
}

// setVersion writes a setting and a module version into the spec where it
// holds them, which is a ModuleInstance only.
func setVersion(s *waitSubject, message, version string) {
	GinkgoHelper()
	mi, ok := s.object().(*releasesv1alpha1.ModuleInstance)
	if !ok {
		return
	}
	mi.Spec.Module.Version = version
	mi.Spec.Values = &releasesv1alpha1.RawValues{}
	mi.Spec.Values.Raw = fmt.Appendf(nil, `{"message":%q}`, message)
	Expect(k8sClient.Update(ctx, mi)).To(Succeed())
}

func expectReady(s *waitSubject) {
	GinkgoHelper()
	ready := s.ready()
	Expect(ready).NotTo(BeNil())
	Expect(ready.Status).To(Equal(metav1.ConditionTrue), "Ready: %s: %s", ready.Reason, ready.Message)
}

// deleteLog records the path of each DELETE that a client sends.
type deleteLog struct {
	mu    sync.Mutex
	paths []string
}

type roundTripper func(*http.Request) (*http.Response, error)

func (f roundTripper) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func (l *deleteLog) config() *rest.Config {
	c := rest.CopyConfig(cfg)
	c.Wrap(func(next http.RoundTripper) http.RoundTripper {
		return roundTripper(func(r *http.Request) (*http.Response, error) {
			if r.Method == http.MethodDelete {
				l.mu.Lock()
				l.paths = append(l.paths, r.URL.Path)
				l.mu.Unlock()
			}
			return next.RoundTrip(r)
		})
	})
	return c
}

func (l *deleteLog) sent() []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return append([]string(nil), l.paths...)
}

var _ = Describe("An object marked with opmodel.dev/keep", func() {
	for _, kind := range []struct {
		name, short string
		new         func(name, serviceAccount string) *waitSubject
	}{
		{"ModuleInstance", "mi", newInstanceSubject},
		{"ModulePackage", "pkg", newPackageSubject},
	} {
		Context("of a "+kind.name, func() {
			// subject creates the object under a name of the spec's own and
			// names the objects of its renders after it.
			subject := func(spec string) (*waitSubject, func(string) string) {
				GinkgoHelper()
				prefix := "keep-" + spec + "-" + kind.short
				s := kind.new(prefix, "")
				DeferCleanup(func() { s.forceRemove() })
				return s, func(suffix string) string { return prefix + "-" + suffix }
			}

			It("stays when the app is deleted, and the rest goes", func() {
				s, name := subject("delete")
				marked, plain := name("marked"), name("plain")
				DeferCleanup(func() { removeConfigMaps(marked, plain) })
				s.apply(withKeep(renderOf([]string{marked, plain}, nil), marked, "true"))
				before := liveConfigMapNamed(marked).UID

				s.requestDelete()
				s.reconcileUntilGone()

				after := liveConfigMapNamed(marked)
				Expect(after.UID).To(Equal(before))
				Expect(after.DeletionTimestamp.IsZero()).To(BeTrue())
				expectConfigMapGone(plain)
			})

			// The render goes back to what it was before the two came.
			It("stays when the app no longer contains it, and is no longer tracked", func() {
				s, name := subject("prune")
				app, marked, plain := name("app"), name("marked"), name("plain")
				DeferCleanup(func() { removeConfigMaps(app, marked, plain) })
				s.apply(renderOf([]string{app}, nil))
				s.apply(withKeep(renderOf([]string{app, marked, plain}, nil), marked, "true"))
				before := liveConfigMapNamed(marked).UID

				s.apply(renderOf([]string{app}, nil))

				Expect(liveConfigMapNamed(marked).UID).To(Equal(before))
				expectConfigMapGone(plain)
				expectReady(s)
				Expect(subjectInventory(s)).To(ConsistOf("ConfigMap/" + app))

				By("the mark is taken off, and the app is changed and then deleted")
				annotateByHand(marked, "")
				Expect(liveConfigMapNamed(marked).Annotations).NotTo(HaveKey(keepMark))
				s.apply(renderOf([]string{app, plain}, nil))
				expectReady(s)
				Expect(liveConfigMapNamed(marked).UID).To(Equal(before))
				s.requestDelete()
				s.reconcileUntilGone()
				Expect(liveConfigMapNamed(marked).UID).To(Equal(before), "OPM let it go and never deletes it later")
			})

			It("is taken back when a later version contains it again", func() {
				s, name := subject("again")
				app, marked := name("app"), name("marked")
				DeferCleanup(func() { removeConfigMaps(app, marked) })
				with := func() *render.RenderResult { return withKeep(renderOf([]string{app, marked}, nil), marked, "true") }
				s.apply(with())
				before := liveConfigMapNamed(marked).UID
				s.apply(renderOf([]string{app}, nil))
				Expect(subjectInventory(s)).To(ConsistOf("ConfigMap/" + app))

				s.apply(with())

				Expect(liveConfigMapNamed(marked).UID).To(Equal(before))
				Expect(subjectInventory(s)).To(ConsistOf("ConfigMap/"+app, "ConfigMap/"+marked))
				expectReady(s)
			})

			It("is taken back when the app is installed again under the same name", func() {
				s, name := subject("install")
				marked := name("marked")
				DeferCleanup(func() { removeConfigMaps(marked) })
				s.apply(withKeep(renderOf([]string{marked}, nil), marked, "true"))
				before := liveConfigMapNamed(marked).UID
				s.requestDelete()
				s.reconcileUntilGone()

				again := kind.new(s.nn.Name, "")
				again.apply(withKeep(renderOf([]string{marked}, nil), marked, "true"))

				Expect(liveConfigMapNamed(marked).UID).To(Equal(before))
				Expect(subjectInventory(again)).To(ConsistOf("ConfigMap/" + marked))
				expectReady(again)
			})

			It("stays with every value but false", func() {
				s, name := subject("values")
				values := map[string]string{
					"true": "true", "typo": "ture", "upper-true": "True", "upper-false": "False", "empty": "",
				}
				names := make([]string, 0, len(values)+1)
				names = append(names, name("false"))
				for suffix := range values {
					names = append(names, name(suffix))
				}
				DeferCleanup(func() { removeConfigMaps(names...) })
				result := withKeep(renderOf(names, nil), name("false"), "false")
				for suffix, value := range values {
					result = withKeep(result, name(suffix), value)
				}
				s.apply(result)

				s.requestDelete()
				s.reconcileUntilGone()

				expectConfigMapGone(name("false"), "false is the same as no mark")
				for suffix, value := range values {
					Expect(configMapExists(name(suffix))).To(BeTrue(), "the value %q keeps the object", value)
				}
			})

			It("does not hold the app when somebody deleted it before", func() {
				s, name := subject("gone")
				marked := name("marked")
				DeferCleanup(func() { removeConfigMaps(marked) })
				s.apply(withKeep(renderOf([]string{marked}, nil), marked, "true"))
				removeConfigMaps(marked)

				s.requestDelete()
				s.reconcileUntilGone()

				Expect(s.rec.withReason(status.LeftBehindReason)).To(BeEmpty(), "nothing was left")
			})

			It("stays when the app is deleted as a claim under dataPolicy Delete", func() {
				s, name := subject("data")
				marked, plain := name("marked"), name("plain")
				DeferCleanup(func() { removeClaims(marked, plain) })
				setDataPolicy(s, releasesv1alpha1.DataPolicyDelete)
				s.apply(withKeep(renderOf(nil, []string{marked, plain}), marked, "true"))
				before := settledClaim(marked)

				s.requestDelete()
				s.mustReconcile()
				expectClaimDeleted(plain)
				removeClaims(plain)
				s.reconcileUntilGone()

				expectSameClaim(before)
			})

			It("is named by LeftBehind as a claim, and ClaimsKept names only the unmarked one", func() {
				s, name := subject("claims")
				marked, plain := name("marked"), name("plain")
				DeferCleanup(func() { removeClaims(marked, plain) })
				s.apply(withKeep(renderOf(nil, []string{marked, plain}), marked, "true"))

				s.requestDelete()
				s.reconcileUntilGone()

				expectClaimUntouched(marked)
				expectClaimUntouched(plain)
				kept := s.rec.withReason(status.ClaimsKeptReason)
				Expect(kept).To(HaveLen(1))
				Expect(kept[0].note).To(ContainSubstring(plain))
				Expect(kept[0].note).NotTo(ContainSubstring(marked))
				left := s.rec.withReason(status.LeftBehindReason)
				Expect(left).To(HaveLen(1))
				Expect(left[0].note).To(Equal("Left 1 object(s) in the cluster: PersistentVolumeClaim/" +
					namespace + "/" + marked + " is marked with opmodel.dev/keep; left in place."))
				Expect(left[0].eventType).To(Equal(corev1.EventTypeNormal), "it stayed on purpose")
			})

			It("is named in one normal event after a prune and after a delete", func() {
				s, name := subject("event")
				app, first, second := name("app"), name("first"), name("second")
				DeferCleanup(func() { removeConfigMaps(app, first, second) })
				s.apply(withKeep(withKeep(renderOf([]string{app, first, second}, nil), first, "true"), second, "true"))
				expectNormal := func(action, marked string) {
					GinkgoHelper()
					left := s.rec.withReason(status.LeftBehindReason)
					Expect(left).To(Equal([]recordedEvent{{
						eventType: corev1.EventTypeNormal, reason: status.LeftBehindReason, action: action,
						note: "Left 1 object(s) in the cluster: ConfigMap/" + namespace + "/" + marked +
							" is marked with opmodel.dev/keep; left in place.",
					}}))
				}

				s.rec.events = nil
				s.apply(withKeep(renderOf([]string{app, second}, nil), second, "true"))
				expectNormal("Prune", first)

				s.requestDelete()
				s.reconcileUntilGone()
				expectNormal("Delete", second)
			})

			It("is named after an object of another instance, in one warning", func() {
				s, name := subject("foreign")
				// The marked one comes first by name.
				app, marked, theirs := name("app"), name("a-marked"), name("b-theirs")
				DeferCleanup(func() { removeConfigMaps(app, marked, theirs) })
				s.apply(withKeep(renderOf([]string{app, marked, theirs}, nil), marked, "true"))
				setConfigMapMeta(theirs, func(cm *corev1.ConfigMap) { cm.Labels[labels.ModuleInstanceUUID] = identityX })
				s.rec.events = nil

				s.apply(renderOf([]string{app}, nil))

				Expect(configMapExists(marked)).To(BeTrue())
				Expect(configMapExists(theirs)).To(BeTrue())
				left := s.rec.withReason(status.LeftBehindReason)
				Expect(left).To(HaveLen(1))
				Expect(left[0].eventType).To(Equal(corev1.EventTypeWarning))
				Expect(left[0].note).To(ContainSubstring("ConfigMap/" + namespace + "/" + theirs + " belongs to module instance"))
				Expect(left[0].note).To(ContainSubstring(
					"ConfigMap/" + namespace + "/" + marked + " is marked with opmodel.dev/keep"))
				Expect(strings.Index(left[0].note, theirs)).To(BeNumerically("<", strings.Index(left[0].note, marked)),
					"what needs attention comes first: %s", left[0].note)
			})

			It("holds nothing for a ServiceAccount that may not delete it", func() {
				prefix := "keep-rights-" + kind.short
				t := newTenant(prefix, allVerbs)
				t.role.Rules = append(t.role.Rules, rbacv1.PolicyRule{
					APIGroups: []string{""}, Resources: []string{"secrets"},
					Verbs: []string{"get", "list", "watch", "create", "update", "patch"},
				})
				Expect(k8sClient.Update(ctx, t.role)).To(Succeed())
				secret := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: prefix + "-secret", Namespace: namespace}}
				plain := prefix + "-plain"
				Eventually(func() error {
					return t.client().Get(ctx, client.ObjectKeyFromObject(secret), &corev1.Secret{})
				}).Should(MatchError(ContainSubstring("not found")), "the tenant may read Secrets by now")

				s := kind.new(prefix, t.name)
				DeferCleanup(func() {
					s.forceRemove()
					removeConfigMaps(plain)
					Expect(client.IgnoreNotFound(k8sClient.Delete(ctx, secret))).To(Succeed())
				})
				deletes := &deleteLog{}
				s.setRestConfig(deletes.config())
				s.apply(withKeep(withSecret(renderOf([]string{plain}, nil), secret.Name), secret.Name, "true"))
				expectReady(s)
				t.expectForbidden("delete the Secret", func(c client.Client) error {
					return c.Delete(ctx, secret.DeepCopy(), client.DryRunAll)
				})
				Expect(k8sClient.Get(ctx, client.ObjectKeyFromObject(secret), secret)).To(Succeed())
				before := secret.UID

				s.requestDelete()
				s.reconcileUntilGone()

				Expect(k8sClient.Get(ctx, client.ObjectKeyFromObject(secret), secret)).To(Succeed())
				Expect(secret.UID).To(Equal(before))
				expectConfigMapGone(plain)
				Expect(deletes.sent()).To(ContainElement("/api/v1/namespaces/"+namespace+"/configmaps/"+plain),
					"the log sees the deletes of the cleanup")
				Expect(deletes.sent()).NotTo(ContainElement(ContainSubstring("/secrets/")), "no delete is sent for the Secret")
			})

			It("keeps a mark set with kubectl through every reconcile, and stays when the app is deleted", func() {
				s, name := subject("hand")
				object := name("db")
				DeferCleanup(func() { removeConfigMaps(object) })
				// change is a new setting and version of the app: the spec
				// says so where it holds them, and the render follows.
				change := func(message, version string) {
					GinkgoHelper()
					setVersion(s, message, version)
					result := renderOf([]string{object}, nil)
					var obj map[string]any
					Expect(json.Unmarshal(result.Resources[0].JSON, &obj)).To(Succeed())
					obj["data"] = map[string]any{"message": message, "version": version}
					raw, err := json.Marshal(obj)
					Expect(err).NotTo(HaveOccurred())
					result.Resources[0].JSON = raw
					s.apply(result)
					expectReady(s)
					Expect(liveConfigMapNamed(object).Data).To(Equal(map[string]string{"message": message, "version": version}),
						"the change must reach the object")
				}
				change("one", "v0.1.0")
				before := liveConfigMapNamed(object).UID
				annotateByHand(object, "true")
				Expect(markManagers(liveConfigMapNamed(object))).To(Equal([]string{"kubectl-annotate"}))
				expectMark := func(step string) {
					GinkgoHelper()
					cm := liveConfigMapNamed(object)
					Expect(cm.Annotations).To(HaveKeyWithValue(keepMark, "true"), step)
					Expect(markManagers(cm)).To(Equal([]string{"kubectl-annotate"}), step)
					Expect(cm.UID).To(Equal(before), step)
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
			})
		})
	}
})
