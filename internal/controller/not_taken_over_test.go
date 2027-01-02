package controller

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	sourcev1 "github.com/fluxcd/source-controller/api/v1"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	admissionv1 "k8s.io/api/admissionregistration/v1"
	authorizationv1 "k8s.io/api/authorization/v1"
	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	rbacv1 "k8s.io/api/rbac/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	apimeta "k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/apimachinery/pkg/util/validation/field"
	"k8s.io/apimachinery/pkg/watch"
	"k8s.io/client-go/kubernetes/scheme"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/tools/events"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	"github.com/open-platform-model/library/opm/k8s/labels"
	"github.com/open-platform-model/library/opm/kernel"

	releasesv1alpha1 "github.com/open-platform-model/opm-controller/api/v1alpha1"
	"github.com/open-platform-model/opm-controller/internal/apply"
	"github.com/open-platform-model/opm-controller/internal/livewatch"
	opmreconcile "github.com/open-platform-model/opm-controller/internal/reconcile"
	"github.com/open-platform-model/opm-controller/internal/render"
	opmsource "github.com/open-platform-model/opm-controller/internal/source"
	"github.com/open-platform-model/opm-controller/internal/status"
)

// notTakenOver is the reason as a person and a program read it.
const notTakenOver = "NotTakenOver"

var (
	everyVerb = []string{"get", "list", "watch", "create", "update", "patch", "delete"}
	readVerbs = []string{"get", "list", "watch"}
)

// freshRenderer renders new objects for each reconcile, because a reconcile
// drops the ones it is handed.
type freshRenderer struct{ of func() []*kernel.Compiled }

func (f freshRenderer) RenderModule(
	context.Context, string, string, string, string, *releasesv1alpha1.RawValues,
) (*render.RenderResult, error) {
	return &render.RenderResult{
		Resources:        f.of(),
		ModuleVersion:    stubModuleVersion,
		PlatformIdentity: stubPlatformIdentity,
		SkewPolicy:       stubSkewPolicy,
	}, nil
}

// dryRunTap answers the dry-run of an object in place of the API server, when
// answer returns an error for its name.
type dryRunTap struct {
	next   http.RoundTripper
	answer func(name string) error
}

func (t dryRunTap) RoundTrip(req *http.Request) (*http.Response, error) {
	if req.Method != http.MethodPatch || !req.URL.Query().Has("dryRun") {
		return t.next.RoundTrip(req)
	}
	err := t.answer(req.URL.Path[strings.LastIndex(req.URL.Path, "/")+1:])
	if err == nil {
		return t.next.RoundTrip(req)
	}
	var answered apierrors.APIStatus
	if !errors.As(err, &answered) {
		return nil, err
	}
	said := answered.Status()
	said.TypeMeta = metav1.TypeMeta{APIVersion: "v1", Kind: "Status"}
	body, err := json.Marshal(said)
	return &http.Response{
		StatusCode: int(said.Code), Status: fmt.Sprintf("%d %s", said.Code, http.StatusText(int(said.Code))),
		Proto: "HTTP/1.1", ProtoMajor: 1, ProtoMinor: 1,
		Header: http.Header{"Content-Type": {"application/json"}},
		Body:   io.NopCloser(bytes.NewReader(body)), ContentLength: int64(len(body)), Request: req,
	}, err
}

// seenBy shows each request to see. The controller sends them one by one.
type seenBy struct {
	next http.RoundTripper
	see  func(*http.Request)
}

func (s seenBy) RoundTrip(req *http.Request) (*http.Response, error) {
	s.see(req)
	return s.next.RoundTrip(req)
}

// answerDryRuns is the config of an API server whose dry-runs answer answers.
func answerDryRuns(answer func(name string) error) *rest.Config {
	out := rest.CopyConfig(cfg)
	out.Wrap(func(next http.RoundTripper) http.RoundTripper { return dryRunTap{next: next, answer: answer} })
	return out
}

// serviceAccountWith creates a ServiceAccount that may do everything with
// ConfigMaps and Jobs, and returns what gives it other rights.
func serviceAccountWith(ctx context.Context, name string) (mayDo func(verbs []string)) {
	GinkgoHelper()
	meta := metav1.ObjectMeta{Name: name, Namespace: periodicNamespace}
	rules := func(verbs []string) []rbacv1.PolicyRule {
		return []rbacv1.PolicyRule{
			{APIGroups: []string{""}, Resources: []string{"configmaps"}, Verbs: verbs},
			{APIGroups: []string{"batch"}, Resources: []string{"jobs"}, Verbs: verbs},
		}
	}
	role := &rbacv1.Role{ObjectMeta: meta, Rules: rules(everyVerb)}
	for _, obj := range []client.Object{
		&corev1.ServiceAccount{ObjectMeta: meta}, role,
		&rbacv1.RoleBinding{
			ObjectMeta: meta,
			RoleRef:    rbacv1.RoleRef{APIGroup: rbacv1.GroupName, Kind: "Role", Name: name},
			Subjects:   []rbacv1.Subject{{Kind: rbacv1.ServiceAccountKind, Name: name, Namespace: periodicNamespace}},
		},
	} {
		Expect(k8sClient.Create(ctx, obj)).To(Succeed())
		DeferCleanup(func() { Expect(client.IgnoreNotFound(k8sClient.Delete(ctx, obj))).To(Succeed()) })
	}
	// The authorizer sees a change of a role a moment later.
	served := func(mayPatch bool) {
		GinkgoHelper()
		Eventually(func(g Gomega) {
			for _, resource := range []schema.GroupResource{{Resource: "configmaps"}, {Group: "batch", Resource: "jobs"}} {
				review := &authorizationv1.SubjectAccessReview{Spec: authorizationv1.SubjectAccessReviewSpec{
					User: "system:serviceaccount:" + periodicNamespace + ":" + name,
					ResourceAttributes: &authorizationv1.ResourceAttributes{
						Namespace: periodicNamespace, Verb: "patch", Group: resource.Group, Resource: resource.Resource,
					},
				}}
				g.Expect(k8sClient.Create(ctx, review)).To(Succeed())
				g.Expect(review.Status.Allowed).To(Equal(mayPatch), resource.String())
			}
		}, 5*time.Second, 20*time.Millisecond).Should(Succeed())
	}
	served(true)
	return func(verbs []string) {
		GinkgoHelper()
		role.Rules = rules(verbs)
		Expect(k8sClient.Update(ctx, role)).To(Succeed())
		served(len(verbs) == len(everyVerb))
	}
}

// movedApp is an app of ConfigMaps that one ServiceAccount applies.
type movedApp struct {
	nn         types.NamespacedName
	r          *ModuleInstanceReconciler
	configMaps []string
	mayDo      func(verbs []string)
}

// appliedApp is an app that the controller applied: the ConfigMaps <name>-a and
// <name>-b, and what more renders.
func appliedApp(ctx context.Context, name string, more func() []*kernel.Compiled) *movedApp {
	GinkgoHelper()
	return appOf(ctx, name, []string{name + "-a", name + "-b"}, more)
}

func appOf(ctx context.Context, name string, configMaps []string, more func() []*kernel.Compiled) *movedApp {
	GinkgoHelper()
	createSkipPlatform(ctx)
	a := &movedApp{configMaps: configMaps, mayDo: serviceAccountWith(ctx, name)}
	a.nn = createPeriodicInstance(ctx, name)
	DeferCleanup(func() {
		for _, cm := range configMaps {
			Expect(client.IgnoreNotFound(k8sClient.Delete(ctx, &corev1.ConfigMap{
				ObjectMeta: metav1.ObjectMeta{Name: cm, Namespace: periodicNamespace},
			}))).To(Succeed())
		}
	})
	a.change(ctx, func(mi *releasesv1alpha1.ModuleInstance) { mi.Spec.ServiceAccountName = name })
	// The render skip is on, as in a cluster.
	a.r = periodicReconciler(&callCountingRenderer{}, 30*time.Minute)
	a.r.RestConfig, a.r.APIReader = cfg, k8sClient
	a.r.Renderer = freshRenderer{of: func() []*kernel.Compiled {
		objects := make([]*kernel.Compiled, 0, len(configMaps)+1)
		for _, cm := range configMaps {
			objects = append(objects, configMapResource(cm, "hello"))
		}
		if more != nil {
			objects = append(objects, more()...)
		}
		return objects
	}}
	a.look(ctx) // finalizer
	a.look(ctx) // apply
	Expect(a.ready(ctx).Status).To(Equal(metav1.ConditionTrue), a.ready(ctx).Message)
	a.emitted()
	return a
}

// givenByCLI is an app that the cli applied and that was just given to the
// controller, which did not look at it yet. No render of the controller is on
// record, as for an app that it never ran.
func givenByCLI(ctx context.Context, name string, more func() []*kernel.Compiled) *movedApp {
	GinkgoHelper()
	a := appliedApp(ctx, name, more)
	a.cliApplies(ctx)
	mi := a.get(ctx)
	mi.Status.LastAppliedInputs = nil
	Expect(k8sClient.Status().Update(ctx, mi)).To(Succeed())
	return a
}

// cliApplies lets the cli write the ConfigMaps, and gives the app back.
func (a *movedApp) cliApplies(ctx context.Context) {
	GinkgoHelper()
	a.change(ctx, func(mi *releasesv1alpha1.ModuleInstance) { mi.Spec.Owner = releasesv1alpha1.OwnerCLI })
	a.look(ctx)
	for _, name := range a.configMaps {
		cm := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: periodicNamespace}}
		Expect(k8sClient.Delete(ctx, cm)).To(Succeed())
		Expect(k8sClient.Create(ctx, &corev1.ConfigMap{
			ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: periodicNamespace, Labels: map[string]string{
				labels.ManagedBy:               labels.ManagedByCLI,
				labels.ModuleInstanceNamespace: periodicNamespace,
				labels.ModuleInstanceUUID:      stubRenderUUID,
			}},
			Data: map[string]string{"message": "hello"},
		}, client.FieldOwner(labels.ManagedByCLI))).To(Succeed())
	}
	a.change(ctx, func(mi *releasesv1alpha1.ModuleInstance) { mi.Spec.Owner = releasesv1alpha1.OwnerController })
	a.emitted()
}

func (a *movedApp) get(ctx context.Context) *releasesv1alpha1.ModuleInstance {
	GinkgoHelper()
	var mi releasesv1alpha1.ModuleInstance
	Expect(k8sClient.Get(ctx, a.nn, &mi)).To(Succeed())
	return &mi
}

func (a *movedApp) change(ctx context.Context, mutate func(*releasesv1alpha1.ModuleInstance)) {
	GinkgoHelper()
	mi := a.get(ctx)
	mutate(mi)
	Expect(k8sClient.Update(ctx, mi)).To(Succeed())
}

// look is one reconcile.
func (a *movedApp) look(ctx context.Context) reconcile.Result {
	GinkgoHelper()
	res, err := a.r.Reconcile(ctx, reconcile.Request{NamespacedName: a.nn})
	Expect(err).NotTo(HaveOccurred())
	return res
}

func (a *movedApp) condition(ctx context.Context, kind string) metav1.Condition {
	GinkgoHelper()
	if c := apimeta.FindStatusCondition(a.get(ctx).Status.Conditions, kind); c != nil {
		return *c
	}
	return metav1.Condition{}
}

func (a *movedApp) ready(ctx context.Context) metav1.Condition {
	GinkgoHelper()
	return a.condition(ctx, status.ReadyCondition)
}

func (a *movedApp) expectNotTakenOver(ctx context.Context) metav1.Condition {
	GinkgoHelper()
	ready := a.ready(ctx)
	Expect(ready.Status).To(Equal(metav1.ConditionFalse), "%s: %s", ready.Reason, ready.Message)
	Expect(ready.Reason).To(Equal(notTakenOver), ready.Message)
	return ready
}

func (a *movedApp) expectReady(ctx context.Context) {
	GinkgoHelper()
	ready := a.ready(ctx)
	Expect(ready.Status).To(Equal(metav1.ConditionTrue), "%s: %s", ready.Reason, ready.Message)
}

// versions are the resourceVersions of the ConfigMaps. One that stays says that
// nobody wrote the object.
func (a *movedApp) versions(ctx context.Context) map[string]string {
	GinkgoHelper()
	out := map[string]string{}
	for _, name := range a.configMaps {
		out[name] = a.configMap(ctx, name).ResourceVersion
	}
	return out
}

func (a *movedApp) configMap(ctx context.Context, name string) *corev1.ConfigMap {
	GinkgoHelper()
	var cm corev1.ConfigMap
	Expect(k8sClient.Get(ctx, types.NamespacedName{Name: name, Namespace: periodicNamespace}, &cm)).To(Succeed())
	return &cm
}

func (a *movedApp) setManagedBy(ctx context.Context, obj client.Object, name, value string) {
	GinkgoHelper()
	obj.SetName(name)
	obj.SetNamespace(periodicNamespace)
	Expect(k8sClient.Patch(ctx, obj, client.RawPatch(types.MergePatchType,
		fmt.Appendf(nil, `{"metadata":{"labels":{%q:%q}}}`, labels.ManagedBy, value)))).To(Succeed())
}

// emitted returns the events since the last call, each as "type reason note".
func (a *movedApp) emitted() []string {
	GinkgoHelper()
	recorder, ok := a.r.EventRecorder.(*events.FakeRecorder)
	Expect(ok).To(BeTrue())
	var out []string
	for {
		select {
		case e := <-recorder.Events:
			out = append(out, e)
		default:
			return out
		}
	}
}

// saidReady watches the instance from now on. The function it returns reports
// whether Ready was True at any time since then, also for a moment.
func (a *movedApp) saidReady(ctx context.Context) func() bool {
	GinkgoHelper()
	c, err := client.NewWithWatch(cfg, client.Options{Scheme: scheme.Scheme})
	Expect(err).NotTo(HaveOccurred())
	from := a.get(ctx).ResourceVersion
	w, err := c.Watch(ctx, &releasesv1alpha1.ModuleInstanceList{}, client.InNamespace(a.nn.Namespace),
		client.MatchingFields{"metadata.name": a.nn.Name},
		&client.ListOptions{Raw: &metav1.ListOptions{ResourceVersion: from}})
	Expect(err).NotTo(HaveOccurred())
	DeferCleanup(w.Stop)
	return func() bool {
		GinkgoHelper()
		said, last := false, a.get(ctx).ResourceVersion
		for seen := from; seen != last; {
			var e watch.Event
			Eventually(w.ResultChan(), 5*time.Second).Should(Receive(&e))
			mi, ok := e.Object.(*releasesv1alpha1.ModuleInstance)
			Expect(ok).To(BeTrue(), "%v", e)
			seen = mi.ResourceVersion
			said = said || apimeta.IsStatusConditionTrue(mi.Status.Conditions, status.ReadyCondition)
		}
		from = last
		return said
	}
}

// policyAgainst makes an admission policy that refuses each change of a
// ConfigMap with reason, and waits until the API server knows it.
func policyAgainst(ctx context.Context, policy, configMap string, reason metav1.StatusReason) {
	GinkgoHelper()
	meta := metav1.ObjectMeta{Name: policy}
	fail := admissionv1.Fail
	for _, obj := range []client.Object{
		&admissionv1.ValidatingAdmissionPolicy{ObjectMeta: meta, Spec: admissionv1.ValidatingAdmissionPolicySpec{
			FailurePolicy: &fail,
			MatchConstraints: &admissionv1.MatchResources{ResourceRules: []admissionv1.NamedRuleWithOperations{{
				ResourceNames: []string{configMap},
				RuleWithOperations: admissionv1.RuleWithOperations{
					Operations: []admissionv1.OperationType{admissionv1.Update},
					Rule: admissionv1.Rule{
						APIGroups: []string{""}, APIVersions: []string{"v1"}, Resources: []string{"configmaps"},
					},
				},
			}}},
			Validations: []admissionv1.Validation{{Expression: "false", Message: "the shop is closed", Reason: &reason}},
		}},
		&admissionv1.ValidatingAdmissionPolicyBinding{ObjectMeta: meta, Spec: admissionv1.ValidatingAdmissionPolicyBindingSpec{
			PolicyName: policy, ValidationActions: []admissionv1.ValidationAction{admissionv1.Deny},
		}},
	} {
		Expect(k8sClient.Create(ctx, obj)).To(Succeed())
		DeferCleanup(func() { Expect(client.IgnoreNotFound(k8sClient.Delete(ctx, obj))).To(Succeed()) })
	}
	Eventually(func() error {
		return k8sClient.Patch(ctx, &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Name: configMap, Namespace: periodicNamespace}},
			client.RawPatch(types.MergePatchType, []byte(`{"metadata":{"annotations":{"probe":"1"}}}`)), client.DryRunAll)
	}, 10*time.Second, 50*time.Millisecond).Should(MatchError(ContainSubstring(policy)))
}

var _ = Describe("An app of the cli that the cluster does not let the controller take over", func() {
	ctx := context.Background()
	configMaps := schema.GroupResource{Resource: "configmaps"}
	saOf := func(name string) string { return "system:serviceaccount:" + periodicNamespace + ":" + name }
	// job is a Job whose managed-by label a test sets.
	job := func(name string) func() []*kernel.Compiled {
		DeferCleanup(func() {
			Expect(client.IgnoreNotFound(k8sClient.Delete(ctx, &batchv1.Job{
				ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: periodicNamespace},
			}, client.PropagationPolicy(metav1.DeletePropagationBackground)))).To(Succeed())
		})
		return func() []*kernel.Compiled { return []*kernel.Compiled{jobResource(name, false)} }
	}

	It("is not Ready from the first look on, and is taken over once the account has the right", func() {
		const name = "handed-rights"
		a := givenByCLI(ctx, name, nil)
		a.mayDo(readVerbs)
		versions, before := a.versions(ctx), a.get(ctx)
		saidReady := a.saidReady(ctx)

		res := a.look(ctx)

		ready := a.expectNotTakenOver(ctx)
		Expect(ready.Message).To(And(
			ContainSubstring(saOf(name)), ContainSubstring("patch"), ContainSubstring("configmaps"),
			ContainSubstring(a.configMaps[0])))
		Expect(saidReady()).To(BeFalse(), "a wait for Ready must not end")
		Expect(a.versions(ctx)).To(Equal(versions), "nothing is applied")
		mi := a.get(ctx)
		Expect(mi.Status.ObservedGeneration).To(Equal(mi.Generation))
		Expect(mi.Status.Inventory).To(Equal(before.Status.Inventory))
		Expect(mi.Status.LastAppliedAt).To(Equal(before.Status.LastAppliedAt))
		Expect(apimeta.FindStatusCondition(mi.Status.Conditions, status.StalledCondition)).To(BeNil())
		Expect(a.condition(ctx, status.DriftedCondition)).To(And(
			HaveField("Status", metav1.ConditionUnknown), HaveField("Reason", status.DriftCheckForbiddenReason)))

		By("it tries again by itself")
		Expect(res.RequeueAfter).To(And(BeNumerically(">", 0), BeNumerically("<=", opmreconcile.BackoffMaxDelay)))
		Expect(mi.Status.NextRetryAt).NotTo(BeNil())
		Expect(mi.Status.FailureCounters).NotTo(BeNil())
		Expect(mi.Status.FailureCounters.Drift).To(Equal(int64(1)))
		Expect(mi.Status.FailureCounters.Reconcile).To(Equal(int64(1)))

		By("it says so in one event, and not with each try")
		event := HavePrefix("Warning " + notTakenOver + " ")
		Expect(a.emitted()).To(ContainElement(event))
		a.look(ctx)
		a.expectNotTakenOver(ctx)
		Expect(a.emitted()).NotTo(ContainElement(event))
		Expect(a.get(ctx).Status.FailureCounters.Reconcile).To(Equal(int64(2)))
		Expect(saidReady()).To(BeFalse())
		Expect(a.versions(ctx)).To(Equal(versions))

		By("the account gets the right")
		a.mayDo(everyVerb)
		a.look(ctx)
		a.expectReady(ctx)
		for _, cm := range a.configMaps {
			Expect(a.configMap(ctx, cm).Labels).To(HaveKeyWithValue(labels.ManagedBy, labels.ManagedByController), cm)
		}
		mi = a.get(ctx)
		Expect(mi.Status.NextRetryAt).To(BeNil())
		Expect(mi.Status.FailureCounters.Drift).To(BeZero())
		Expect(mi.Status.FailureCounters.Reconcile).To(BeZero())
		Expect(apimeta.FindStatusCondition(mi.Status.Conditions, status.DriftedCondition)).To(BeNil())
	})

	It("waits at most five minutes between two tries", func() {
		a := givenByCLI(ctx, "handed-backoff", nil)
		a.mayDo(readVerbs)
		mi := a.get(ctx)
		mi.Status.FailureCounters = &releasesv1alpha1.FailureCounters{Reconcile: 40}
		Expect(k8sClient.Status().Update(ctx, mi)).To(Succeed())

		res := a.look(ctx)

		a.expectNotTakenOver(ctx)
		Expect(res.RequeueAfter).To(Equal(opmreconcile.BackoffMaxDelay))
	})

	DescribeTable("names the policy that refuses one object, and takes over nothing",
		func(name string, reason metav1.StatusReason) {
			a := givenByCLI(ctx, name, nil)
			policyAgainst(ctx, name+"-policy", a.configMaps[1], reason)
			versions := a.versions(ctx)

			a.look(ctx)

			ready := a.expectNotTakenOver(ctx)
			Expect(ready.Message).To(And(ContainSubstring(name+"-policy"), ContainSubstring(a.configMaps[1])))
			Expect(a.versions(ctx)).To(Equal(versions), "not even the object that may be changed")
			Expect(a.condition(ctx, status.StalledCondition)).To(BeZero())
		},
		Entry("as invalid", "handed-policy-invalid", metav1.StatusReasonInvalid),
		Entry("as forbidden", "handed-policy-forbidden", metav1.StatusReasonForbidden),
	)

	// answered is an app whose dry-runs get an answer in place of the one of
	// the API server.
	answered := func(name string, answer func(string) error) *movedApp {
		GinkgoHelper()
		a := givenByCLI(ctx, name, nil)
		a.r.RestConfig = answerDryRuns(answer)
		return a
	}
	always := func(err error) func(string) error { return func(string) error { return err } }

	DescribeTable("counts an answer that a person has to act on",
		func(name string, answer error) {
			a := answered(name, always(answer))
			versions := a.versions(ctx)

			a.look(ctx)

			Expect(a.expectNotTakenOver(ctx).Message).To(ContainSubstring(a.configMaps[0]))
			Expect(a.versions(ctx)).To(Equal(versions))
		},
		Entry("400", "handed-400", apierrors.NewBadRequest("the field is unknown")),
		Entry("405", "handed-405", apierrors.NewMethodNotSupported(configMaps, "patch")),
		Entry("413", "handed-413", apierrors.NewRequestEntityTooLargeError("limit is 3145728")),
	)

	It("names the field of an object that is not valid, and not its value", func() {
		const secret = "s3cret-of-the-shop"
		a := answered("handed-value", always(apierrors.NewInvalid(schema.GroupKind{Kind: "ConfigMap"}, "handed-value-a", field.ErrorList{
			field.Invalid(field.NewPath("data", "password"), secret, "must not hold "+secret),
			field.Required(field.NewPath("data", "user"), "is needed"),
		})))

		a.look(ctx)

		Expect(a.expectNotTakenOver(ctx).Message).To(And(ContainSubstring("handed-value-a"),
			ContainSubstring("data.password"), ContainSubstring("data.user")))
		mi, err := json.Marshal(a.get(ctx).Status)
		Expect(err).NotTo(HaveOccurred())
		Expect(string(mi)).NotTo(ContainSubstring(secret), "in no place of the status")
		Expect(a.emitted()).NotTo(ContainElement(ContainSubstring(secret)))
	})

	It("tells the refusal that stays when another object fails for a moment", func() {
		a := answered("handed-both", func(name string) error {
			if name == "handed-both-a" {
				return apierrors.NewServiceUnavailable("try again")
			}
			return apierrors.NewForbidden(configMaps, name, errors.New("the shop is closed"))
		})

		a.look(ctx)

		Expect(a.expectNotTakenOver(ctx).Message).To(ContainSubstring("handed-both-b"))
	})

	DescribeTable("leaves Ready as it was for a failure that passes by itself",
		func(name string, answer error) {
			a := answered(name, always(answer))
			versions := a.versions(ctx)

			a.look(ctx)

			a.expectReady(ctx)
			Expect(a.versions(ctx)).To(Equal(versions), "nothing is applied")
			Expect(a.get(ctx).Status.FailureCounters.Drift).To(Equal(int64(1)), "the check did fail")
			Expect(a.emitted()).NotTo(ContainElement(ContainSubstring(notTakenOver)))

			By("the next look compares again, and takes the app over")
			a.r.RestConfig = cfg
			a.look(ctx)
			Expect(a.configMap(ctx, a.configMaps[0]).Labels).To(HaveKeyWithValue(labels.ManagedBy, labels.ManagedByController))
		},
		Entry("no answer in time", "handed-deadline", context.DeadlineExceeded),
		Entry("a timeout of the server", "handed-504", apierrors.NewTimeoutError("took too long", 0)),
		Entry("a server error", "handed-500", apierrors.NewInternalError(errors.New("etcd is away"))),
		Entry("a server that is not there", "handed-503", apierrors.NewServiceUnavailable("starting")),
		Entry("a webhook that does not answer", "handed-webhook", apierrors.NewInternalError(errors.New(
			`failed calling webhook "shop.example.com": failed to call webhook: connection refused`))),
		Entry("a conflict", "handed-409", apierrors.NewConflict(configMaps, "x", errors.New("the object has been modified"))),
		Entry("too many requests", "handed-429", apierrors.NewTooManyRequestsError("slow down")),
		Entry("an object that is not found", "handed-404", apierrors.NewNotFound(configMaps, "x")),
	)

	It("keeps its report when the next look fails for a moment", func() {
		refusal := always(apierrors.NewForbidden(configMaps, "x", errors.New("the shop is closed")))
		a := answered("handed-then-503", refusal)
		a.look(ctx)
		before := a.expectNotTakenOver(ctx)
		a.emitted()

		a.r.RestConfig = answerDryRuns(always(apierrors.NewServiceUnavailable("try again")))
		a.look(ctx)
		Expect(a.expectNotTakenOver(ctx).Message).To(Equal(before.Message))
		Expect(a.emitted()).To(BeEmpty(), "it is told once")

		a.r.RestConfig = cfg
		a.look(ctx)
		a.expectReady(ctx)
		Expect(a.configMap(ctx, a.configMaps[0]).Labels).To(HaveKeyWithValue(labels.ManagedBy, labels.ManagedByController))
	})

	It("compares again after such a failure when the controller ran the app before the cli did", func() {
		a := appliedApp(ctx, "handed-back", nil)
		Expect(a.get(ctx).Status.LastAppliedInputs).NotTo(BeNil(), "the render of that time is on record")
		a.cliApplies(ctx)
		a.r.RestConfig = answerDryRuns(always(apierrors.NewServiceUnavailable("try again")))
		a.look(ctx)
		a.expectReady(ctx)

		a.r.RestConfig = cfg
		a.look(ctx)

		Expect(a.configMap(ctx, a.configMaps[0]).Labels).To(HaveKeyWithValue(labels.ManagedBy, labels.ManagedByController))
	})

	It("is found after an upgrade when an earlier controller called it Ready", func() {
		a := appliedApp(ctx, "handed-old", nil)
		inputs := a.get(ctx).Status.LastAppliedInputs
		Expect(inputs).NotTo(BeNil())
		a.cliApplies(ctx)
		// What the earlier controller left: Ready, the inputs of its render,
		// and the objects of the cli.
		a.r.RestConfig = answerDryRuns(always(apierrors.NewServiceUnavailable("try again")))
		a.look(ctx)
		a.expectReady(ctx)
		left := a.get(ctx)
		left.Status.LastAppliedInputs = inputs
		Expect(k8sClient.Status().Update(ctx, left)).To(Succeed())
		a.r.RestConfig = cfg
		a.mayDo(readVerbs)

		a.r.ControllerVersion = upgradedControllerVersion
		a.look(ctx)

		Expect(a.expectNotTakenOver(ctx).Message).To(ContainSubstring(saOf("handed-old")))
	})

	It("is not taken over when only a Job names the controller", func() {
		const jobName = "handed-job-ours"
		a := givenByCLI(ctx, "handed-job", job(jobName))
		var live batchv1.Job
		Expect(k8sClient.Get(ctx, types.NamespacedName{Name: jobName, Namespace: periodicNamespace}, &live)).To(Succeed())
		Expect(live.Labels).To(HaveKeyWithValue(labels.ManagedBy, labels.ManagedByController))
		a.mayDo(readVerbs)

		a.look(ctx)

		a.expectNotTakenOver(ctx)
	})

	// What follows holds before the change too. It guards the apps that the
	// controller runs.
	expectStaysReady := func(a *movedApp) {
		GinkgoHelper()
		for range 3 {
			a.r.DriftRenderInterval = 0
			a.look(ctx)
			a.expectReady(ctx)
			Expect(a.condition(ctx, status.DriftedCondition)).To(And(
				HaveField("Status", metav1.ConditionUnknown), HaveField("Reason", status.DriftCheckForbiddenReason)))
		}
		Expect(a.emitted()).NotTo(ContainElement(ContainSubstring(notTakenOver)))
	}

	It("leaves an app Ready that was taken over, though a Job still names the cli", func() {
		const jobName = "handed-runs-job"
		a := givenByCLI(ctx, "handed-runs", job(jobName))
		a.look(ctx)
		a.expectReady(ctx)
		Expect(a.configMap(ctx, a.configMaps[0]).Labels).To(HaveKeyWithValue(labels.ManagedBy, labels.ManagedByController))
		a.setManagedBy(ctx, &batchv1.Job{}, jobName, labels.ManagedByCLI)
		a.mayDo(readVerbs)

		expectStaysReady(a)
	})

	It("leaves an app Ready when one object got the value of the cli back", func() {
		a := appliedApp(ctx, "handed-webhook-label", nil)
		a.setManagedBy(ctx, &corev1.ConfigMap{}, a.configMaps[0], labels.ManagedByCLI)
		a.mayDo(readVerbs)

		expectStaysReady(a)
	})

	It("does not count the value that earlier controllers wrote", func() {
		a := appliedApp(ctx, "handed-legacy", nil)
		for _, name := range a.configMaps {
			a.setManagedBy(ctx, &corev1.ConfigMap{}, name, labels.ManagedByLegacy)
		}
		a.mayDo(readVerbs)

		expectStaysReady(a)
	})

	It("does not report an app that consists of Jobs only", func() {
		const jobName = "handed-only-job"
		a := appOf(ctx, "handed-only", nil, job(jobName))
		a.setManagedBy(ctx, &batchv1.Job{}, jobName, labels.ManagedByCLI)
		a.mayDo(readVerbs)

		expectStaysReady(a)
	})

	DescribeTable("reads each object once before the first dry-run",
		func(name string, ofCLI bool) {
			configMaps := make([]string, 10)
			for i := range configMaps {
				configMaps[i] = fmt.Sprintf("%s-%d", name, i)
			}
			a := appOf(ctx, name, configMaps, nil)
			if ofCLI {
				a.cliApplies(ctx)
			}
			a.r.DriftRenderInterval = 0
			reads, compared := map[string]int{}, false
			a.r.RestConfig = rest.CopyConfig(cfg)
			a.r.RestConfig.Wrap(func(next http.RoundTripper) http.RoundTripper {
				return seenBy{next: next, see: func(req *http.Request) {
					_, object, named := strings.Cut(req.URL.Path, "/configmaps/")
					compared = compared || req.URL.Query().Has("dryRun")
					if named && !compared && req.Method == http.MethodGet {
						reads[object]++
					}
				}}
			})

			a.look(ctx)

			Expect(compared).To(BeTrue())
			Expect(reads).To(HaveLen(len(configMaps)))
			// The comparison reads the first object once more.
			for _, object := range configMaps[1:] {
				Expect(reads).To(HaveKeyWithValue(object, 1))
			}
		},
		Entry("of an app that it runs", "handed-reads", false),
		Entry("of an app that the cli gave it", "handed-reads-cli", true),
	)

	// A package compares its objects only with Report or Undo.
	It("never reports a ModulePackage so, which has no owner", func() {
		const name = "handed-package"
		createSkipPlatform(ctx)
		mayDo := serviceAccountWith(ctx, name)
		src := &sourcev1.OCIRepository{
			ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: periodicNamespace},
			Spec:       sourcev1.OCIRepositorySpec{URL: "oci://example.com/repo", Interval: metav1.Duration{Duration: time.Minute}},
		}
		Expect(k8sClient.Create(ctx, src)).To(Succeed())
		setReadyArtifact(ctx, src, "sha256:handed")
		pkg := &releasesv1alpha1.ModulePackage{
			ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: periodicNamespace},
			Spec: releasesv1alpha1.ModulePackageSpec{
				SourceRef: releasesv1alpha1.SourceReference{Kind: opmsource.SourceKindOCIRepository, Name: name},
				Path:      "releases/app", Interval: metav1.Duration{Duration: time.Minute}, ServiceAccountName: name,
				Rollout: &releasesv1alpha1.RolloutSpec{DriftCorrection: releasesv1alpha1.DriftCorrectionReport},
			},
		}
		Expect(k8sClient.Create(ctx, pkg)).To(Succeed())
		rendered := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Name: "test-module", Namespace: periodicNamespace}}
		DeferCleanup(func() {
			for _, obj := range []client.Object{rendered, pkg, src} {
				Expect(client.IgnoreNotFound(k8sClient.Delete(ctx, obj))).To(Succeed())
			}
		})
		recorder := events.NewFakeRecorder(100)
		r := &ModulePackageReconciler{
			Client: k8sClient, APIReader: k8sClient, RestConfig: cfg, Scheme: k8sClient.Scheme(),
			ResourceManager:   apply.NewResourceManager(k8sClient, "opm-controller"),
			EventRecorder:     recorder,
			Fetcher:           &stubFetcher{pathInArtifact: "releases/app"},
			Renderer:          &stubPackageRenderer{result: stubRenderResult(periodicNamespace, nil)},
			ControllerVersion: testControllerVersion, LibraryVersion: testLibraryVersion,
			undo: opmreconcile.NewUndo(livewatch.New(k8sClient.RESTMapper()), opmreconcile.UndoLimits{}),
		}
		DeferCleanup(func() { r.undo.Forget(client.ObjectKeyFromObject(pkg)) })
		look := func() []metav1.Condition {
			GinkgoHelper()
			r.Renderer = &stubPackageRenderer{result: stubRenderResult(periodicNamespace, nil)}
			_, err := r.Reconcile(ctx, reconcile.Request{NamespacedName: client.ObjectKeyFromObject(pkg)})
			Expect(err).NotTo(HaveOccurred())
			Expect(k8sClient.Get(ctx, client.ObjectKeyFromObject(pkg), pkg)).To(Succeed())
			return pkg.Status.Conditions
		}
		look()
		Expect(apimeta.IsStatusConditionTrue(look(), status.ReadyCondition)).To(BeTrue())
		Expect(k8sClient.Patch(ctx, rendered.DeepCopy(), client.RawPatch(types.MergePatchType,
			fmt.Appendf(nil, `{"metadata":{"labels":{%q:%q}}}`, labels.ManagedBy, labels.ManagedByCLI)))).To(Succeed())
		mayDo(readVerbs)

		conditions := look()

		Expect(apimeta.IsStatusConditionTrue(conditions, status.ReadyCondition)).To(BeTrue())
		Expect(apimeta.FindStatusCondition(conditions, status.DriftedCondition)).To(
			HaveField("Reason", status.DriftCheckForbiddenReason), "the check was refused")
	})
})
