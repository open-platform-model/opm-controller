package reconcile_test

import (
	"bytes"
	"cmp"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	appsv1 "k8s.io/api/apps/v1"
	autoscalingv1 "k8s.io/api/autoscaling/v1"
	corev1 "k8s.io/api/core/v1"
	eventsv1 "k8s.io/api/events/v1"
	rbacv1 "k8s.io/api/rbac/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	apimeta "k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/kubernetes/scheme"
	"k8s.io/client-go/rest"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/config"
	metricsserver "sigs.k8s.io/controller-runtime/pkg/metrics/server"

	"github.com/open-platform-model/library/opm/k8s/labels"
	"github.com/open-platform-model/library/opm/kernel"

	releasesv1alpha1 "github.com/open-platform-model/opm-controller/api/v1alpha1"
	"github.com/open-platform-model/opm-controller/internal/apply"
	opmcontroller "github.com/open-platform-model/opm-controller/internal/controller"
	opmreconcile "github.com/open-platform-model/opm-controller/internal/reconcile"
	"github.com/open-platform-model/opm-controller/internal/render"
	"github.com/open-platform-model/opm-controller/internal/status"
)

const (
	// undoWithin is the longest that putting a value back may take.
	undoWithin = 5 * time.Second
	// undoSettles bounds what is no undo: a reconcile, or a watch that closes.
	undoSettles = 20 * time.Second
	// firstPause is how long the second undo of the same value waits.
	firstPause = 10 * time.Second
	// undoNever is how long a value is observed that must not go back.
	undoNever = 2 * time.Second
	undoPoll  = 50 * time.Millisecond

	undoPlatform = "gen-1"
	someUI       = "some-ui"
)

// wireRequest is one request as the API server received it.
type wireRequest struct {
	at                         time.Time
	method, path, user, accept string
	watch, dryRun              bool
}

// wireTap sees every request of a controller, and can refuse some.
type wireTap struct {
	mu       sync.Mutex
	requests []wireRequest
	open     map[string]int // the watches that are open, by path
	refuse   func(wireRequest) bool
	conflict func(wireRequest) bool
	before   func(wireRequest)
}

func (t *wireTap) config() *rest.Config {
	out := rest.CopyConfig(cfg)
	out.Wrap(func(rt http.RoundTripper) http.RoundTripper {
		return roundTripperFunc(func(req *http.Request) (*http.Response, error) {
			query := req.URL.Query()
			seen := wireRequest{
				at:     time.Now(),
				method: req.Method, path: req.URL.Path,
				user: req.Header.Get("Impersonate-User"), accept: req.Header.Get("Accept"),
				watch: query.Has("watch"), dryRun: query.Has("dryRun"),
			}
			t.mu.Lock()
			t.requests = append(t.requests, seen)
			refused := t.refuse != nil && t.refuse(seen)
			stale := t.conflict != nil && t.conflict(seen)
			before := t.before
			t.mu.Unlock()
			if before != nil {
				before(seen)
			}
			if refused {
				return refusal(req, http.StatusUnprocessableEntity, metav1.StatusReasonInvalid, "the policy says no")
			}
			if stale {
				return refusal(req, http.StatusConflict, metav1.StatusReasonConflict, "the object has been modified")
			}
			resp, err := rt.RoundTrip(req)
			if err == nil && seen.watch && resp.StatusCode == http.StatusOK {
				t.count(seen.path, 1)
				resp.Body = &closing{ReadCloser: resp.Body, closed: func() { t.count(seen.path, -1) }}
			}
			return resp, err
		})
	})
	return out
}

func (t *wireTap) count(path string, by int) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.open == nil {
		t.open = map[string]int{}
	}
	t.open[path] += by
}

// refuseWhen refuses the requests that match. Nil refuses none.
func (t *wireTap) refuseWhen(match func(wireRequest) bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.refuse = match
}

// conflictWhen answers the requests that match as if another program had
// written the object. Nil answers none so.
func (t *wireTap) conflictWhen(match func(wireRequest) bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.conflict = match
}

// beforeFirst calls do once, before the first request that matches reaches the
// API server.
func (t *wireTap) beforeFirst(match func(wireRequest) bool, do func()) {
	var once sync.Once
	t.mu.Lock()
	defer t.mu.Unlock()
	t.before = func(r wireRequest) {
		if match(r) {
			once.Do(func() {
				defer GinkgoRecover()
				do()
			})
		}
	}
}

// matching returns the requests so far that match.
func (t *wireTap) matching(match func(wireRequest) bool) []wireRequest {
	t.mu.Lock()
	defer t.mu.Unlock()
	var out []wireRequest
	for _, r := range t.requests {
		if match(r) {
			out = append(out, r)
		}
	}
	return out
}

// watches returns the watches of a resource that were asked for.
func (t *wireTap) watches(resource string) []wireRequest {
	return t.matching(func(r wireRequest) bool { return r.watch && strings.HasSuffix(r.path, "/"+resource) })
}

// openWatches is the number of watches of ConfigMaps that are open now.
func (t *wireTap) openWatches() int {
	t.mu.Lock()
	defer t.mu.Unlock()
	n := 0
	for path, open := range t.open {
		if strings.HasSuffix(path, "/configmaps") {
			n += open
		}
	}
	return n
}

// writesTo matches every write of the named object, dry runs included.
func writesTo(resource, name string) func(wireRequest) bool {
	return func(r wireRequest) bool {
		return r.method != http.MethodGet && strings.HasSuffix(r.path, "/"+resource+"/"+name)
	}
}

// closing calls closed once when the body of an answer is closed.
type closing struct {
	io.ReadCloser
	once   sync.Once
	closed func()
}

func (c *closing) Close() error {
	c.once.Do(c.closed)
	return c.ReadCloser.Close()
}

// refusal is the answer of an API server that refuses a write.
func refusal(req *http.Request, code int, reason metav1.StatusReason, message string) (*http.Response, error) {
	body, err := json.Marshal(metav1.Status{
		TypeMeta: metav1.TypeMeta{APIVersion: "v1", Kind: "Status"}, Status: metav1.StatusFailure,
		Code: int32(code), Reason: reason, Message: message,
	})
	return &http.Response{
		StatusCode: code, Status: fmt.Sprintf("%d %s", code, http.StatusText(code)),
		Proto: "HTTP/1.1", ProtoMajor: 1, ProtoMinor: 1,
		Header: http.Header{"Content-Type": {"application/json"}},
		Body:   io.NopCloser(bytes.NewReader(body)), ContentLength: int64(len(body)), Request: req,
	}, err
}

// versionRenderer renders what of returns for the module version, and counts.
type versionRenderer struct {
	of func(version string) ([]*kernel.Compiled, error)

	mu    sync.Mutex
	calls int
}

func (r *versionRenderer) RenderModule(
	_ context.Context, _, _, _, version string, _ *releasesv1alpha1.RawValues,
) (*render.RenderResult, error) {
	r.mu.Lock()
	r.calls++
	r.mu.Unlock()
	objects, err := r.of(version)
	if err != nil {
		return nil, err
	}
	result := rendered(objects...)
	result.ModuleVersion = version
	result.PlatformIdentity = undoPlatform
	result.SkewPolicy = releasesv1alpha1.SkewPolicyWarn
	return result, nil
}

func (r *versionRenderer) count() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.calls
}

// controllerProcess is one run of a controller in a manager. The fetcher is the
// one of the ModulePackage controller.
type controllerProcess struct {
	tap      *wireTap
	renderer *versionRenderer
	fetcher  *versionFetcher
	stop     func()
}

// startController runs the controller as the manager of cmd does. Nothing but
// a change wakes an instance that is healthy: no interval is set.
func startController(of func(version string) ([]*kernel.Compiled, error)) *controllerProcess {
	GinkgoHelper()
	return startControllerWith(controllerSettings{}, of)
}

// controllerSettings are flags of the controller. An interval of zero is none
// for the reconciles, and long for the renders.
type controllerSettings struct {
	limits            opmreconcile.UndoLimits
	reconcile, render time.Duration
	// own is no flag but spec.interval of the instance.
	own time.Duration
	// workers is how many packages are reconciled at once. Zero is one.
	workers int
}

func startControllerWith(
	settings controllerSettings, of func(version string) ([]*kernel.Compiled, error),
) *controllerProcess {
	GinkgoHelper()
	p := &controllerProcess{tap: &wireTap{}, renderer: &versionRenderer{of: of}}
	p.stop = runManager(p.tap, func(mgr ctrl.Manager, restConfig *rest.Config) error {
		return p.instances(mgr, restConfig, settings)
	})
	return p
}

// runManager starts a manager with the controllers that register sets up, and
// returns what stops it.
func runManager(tap *wireTap, register func(ctrl.Manager, *rest.Config) error) (stop func()) {
	GinkgoHelper()
	restConfig := tap.config()
	skipNameValidation := true
	mgr, err := ctrl.NewManager(restConfig, ctrl.Options{
		Scheme:                 scheme.Scheme,
		Metrics:                metricsserver.Options{BindAddress: "0"},
		HealthProbeBindAddress: "0",
		Controller:             config.Controller{SkipNameValidation: &skipNameValidation},
	})
	Expect(err).NotTo(HaveOccurred())
	Expect(register(mgr, restConfig)).To(Succeed())

	mgrCtx, cancelManager := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() {
		defer GinkgoRecover()
		defer close(done)
		_ = mgr.Start(mgrCtx)
	}()
	stop = func() {
		cancelManager()
		Eventually(done, 40*time.Second).Should(BeClosed())
	}
	DeferCleanup(stop)
	return stop
}

// instances sets the ModuleInstance controller up as cmd does.
func (p *controllerProcess) instances(mgr ctrl.Manager, restConfig *rest.Config, settings controllerSettings) error {
	return (&opmcontroller.ModuleInstanceReconciler{
		ClaimSources:        unusedClaimSources(),
		Client:              mgr.GetClient(),
		APIReader:           mgr.GetAPIReader(),
		Scheme:              mgr.GetScheme(),
		RestConfig:          restConfig,
		ResourceManager:     apply.NewResourceManager(mgr.GetClient(), "opm-controller"),
		EventRecorder:       status.CutNotes(mgr.GetEventRecorder("opm-controller")),
		Renderer:            p.renderer,
		ControllerVersion:   "v1.0.0-test",
		LibraryVersion:      "v1.0.0-test.library",
		DriftRenderInterval: cmp.Or(settings.render, 30*time.Minute),
		ReconcileInterval:   settings.reconcile,
		DriftLimits:         settings.limits,
	}).SetupWithManager(mgr)
}

const (
	instanceKind = "ModuleInstance"
	packageKind  = "ModulePackage"
)

// undoSubject is an app that the controller looks after.
type undoSubject struct {
	*controllerProcess
	nn types.NamespacedName
	// kind is instanceKind or packageKind.
	kind string
}

// undoApp is what both kinds of apps have.
type undoApp interface {
	client.Object
	GetConditions() []metav1.Condition
}

func (s *undoSubject) app(g Gomega) undoApp {
	GinkgoHelper()
	if s.kind == packageKind {
		var pkg releasesv1alpha1.ModulePackage
		g.Expect(k8sClient.Get(ctx, s.nn, &pkg)).To(Succeed())
		return &pkg
	}
	return s.instance(g)
}

// regards reports whether the event is on the app of s, and not on one of the
// other kind with the same name.
func (s *undoSubject) regards(e *eventsv1.Event) bool {
	return e.Regarding.Kind == s.kind && e.Regarding.Name == s.nn.Name
}

// undoInstance creates a ModuleInstance with the setting, starts the
// controller and returns when the instance is Ready. remove names objects to
// delete after the spec.
func undoInstance(
	name string, correction releasesv1alpha1.DriftCorrection, serviceAccount string,
	of func(version string) ([]*kernel.Compiled, error), remove ...client.Object,
) *undoSubject {
	GinkgoHelper()
	return undoInstanceWith(controllerSettings{}, name, correction, serviceAccount, of, remove...)
}

func undoInstanceWith(
	settings controllerSettings,
	name string, correction releasesv1alpha1.DriftCorrection, serviceAccount string,
	of func(version string) ([]*kernel.Compiled, error), remove ...client.Object,
) *undoSubject {
	GinkgoHelper()
	createUndoPlatform()
	mi := &releasesv1alpha1.ModuleInstance{
		ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: namespace, Finalizers: []string{opmreconcile.FinalizerName}},
		Spec: releasesv1alpha1.ModuleInstanceSpec{
			Module:             releasesv1alpha1.ModuleReference{Path: "opmodel.dev/test/module", Version: "v0.1.0"},
			ServiceAccountName: serviceAccount,
		},
	}
	if correction != "" {
		mi.Spec.Rollout = &releasesv1alpha1.RolloutSpec{DriftCorrection: correction}
	}
	if settings.own > 0 {
		mi.Spec.Interval = &metav1.Duration{Duration: settings.own}
	}
	Expect(k8sClient.Create(ctx, mi)).To(Succeed())
	nn := client.ObjectKeyFromObject(mi)
	DeferCleanup(func() {
		removeInstance(nn)
		for _, obj := range remove {
			Expect(client.IgnoreNotFound(k8sClient.Delete(ctx, obj,
				client.PropagationPolicy(metav1.DeletePropagationBackground)))).To(Succeed())
		}
	})
	s := &undoSubject{controllerProcess: startControllerWith(settings, of), nn: nn, kind: instanceKind}
	s.waitReady()
	return s
}

// createUndoPlatform creates the Platform that the renders name, so that a
// reconcile can tell that the inputs of its render did not change.
func createUndoPlatform() {
	GinkgoHelper()
	platform := &releasesv1alpha1.Platform{
		ObjectMeta: metav1.ObjectMeta{Name: "cluster"},
		Spec:       releasesv1alpha1.PlatformSpec{Type: "kubernetes"},
	}
	Expect(k8sClient.Create(ctx, platform)).To(Succeed())
	DeferCleanup(func() { Expect(client.IgnoreNotFound(k8sClient.Delete(ctx, platform))).To(Succeed()) })
	platform.Status.PackageIdentity = undoPlatform
	Expect(k8sClient.Status().Update(ctx, platform)).To(Succeed())
}

func (s *undoSubject) instance(g Gomega) *releasesv1alpha1.ModuleInstance {
	GinkgoHelper()
	var mi releasesv1alpha1.ModuleInstance
	g.Expect(k8sClient.Get(ctx, s.nn, &mi)).To(Succeed())
	return &mi
}

// waitReady waits until the instance is Ready for its present spec.
func (s *undoSubject) waitReady() {
	GinkgoHelper()
	Eventually(func(g Gomega) {
		mi := s.instance(g)
		ready := apimeta.FindStatusCondition(mi.Status.Conditions, status.ReadyCondition)
		g.Expect(ready).NotTo(BeNil())
		g.Expect(ready.Status).To(Equal(metav1.ConditionTrue), "reason=%s message=%s", ready.Reason, ready.Message)
		g.Expect(mi.Status.ObservedGeneration).To(Equal(mi.Generation))
	}, undoSettles, undoPoll).Should(Succeed())
}

func (s *undoSubject) condition(kind string) *metav1.Condition {
	GinkgoHelper()
	return apimeta.FindStatusCondition(s.app(Default).GetConditions(), kind)
}

func (s *undoSubject) change(mutate func(*releasesv1alpha1.ModuleInstance)) {
	GinkgoHelper()
	Eventually(func(g Gomega) {
		mi := s.instance(g)
		mutate(mi)
		g.Expect(k8sClient.Update(ctx, mi)).To(Succeed())
	}, undoSettles, undoPoll).Should(Succeed())
}

// reconcileNow asks the controller to look at the whole instance, and waits
// until it did.
func (s *undoSubject) reconcileNow(request string) {
	GinkgoHelper()
	s.change(func(mi *releasesv1alpha1.ModuleInstance) {
		mi.Annotations = map[string]string{releasesv1alpha1.AnnotationReconcileRequestedAt: request}
	})
	Eventually(func(g Gomega) string { return s.instance(g).Status.LastHandledReconcileAt },
		undoSettles, undoPoll).Should(Equal(request))
}

// rolledOut does the work of the Deployment controller, which envtest does not
// run, and waits until the instance is healthy. A healthy instance has no
// requeue that could stand in for the watch.
func (s *undoSubject) rolledOut(name string) {
	GinkgoHelper()
	available(name)
	Eventually(func(g Gomega) bool {
		return apimeta.IsStatusConditionTrue(s.app(g).GetConditions(), status.HealthyCondition)
	}, undoSettles, undoPoll).Should(BeTrue())
}

// undone returns the events about what was put back.
func (s *undoSubject) undone(g Gomega) []eventsv1.Event {
	GinkgoHelper()
	var list eventsv1.EventList
	g.Expect(k8sClient.List(ctx, &list, client.InNamespace(namespace))).To(Succeed())
	var out []eventsv1.Event
	for _, e := range list.Items {
		if e.Reason == status.DriftUndoneReason && s.regards(&e) {
			out = append(out, e)
		}
	}
	return out
}

// undoneNotes joins the notes of those events.
func (s *undoSubject) undoneNotes(g Gomega) string {
	GinkgoHelper()
	events := s.undone(g)
	notes := make([]string, 0, len(events))
	for _, e := range events {
		notes = append(notes, e.Note)
	}
	return strings.Join(notes, "\n")
}

// always renders the same objects for each version.
func always(objects ...*kernel.Compiled) func(string) ([]*kernel.Compiled, error) {
	return func(string) ([]*kernel.Compiled, error) { return objects, nil }
}

func named(name string) metav1.ObjectMeta { return metav1.ObjectMeta{Name: name, Namespace: namespace} }

func configMapOf(name string) *corev1.ConfigMap { return &corev1.ConfigMap{ObjectMeta: named(name)} }

// settings is a rendered ConfigMap with the keys one and two and a label.
func settings(name, one string) *kernel.Compiled {
	return ownedObject("v1", "ConfigMap", name, fmt.Sprintf(
		`metadata: labels: tier: "front", data: {one: %q, two: "rendered"}`, one))
}

// threePods is a rendered Deployment with 3 replicas and the container web.
func threePods(name string) *kernel.Compiled {
	return ownedObject("apps/v1", "Deployment", name, fmt.Sprintf(`spec: {
		replicas: 3
		selector: matchLabels: app: %[1]q
		template: {
			metadata: labels: app: %[1]q
			spec: containers: [{name: "web", image: "nginx:1"}]
		}
	}`, name))
}

// scaleToOne does what kubectl scale does.
func scaleToOne(name string) {
	GinkgoHelper()
	Expect(k8sClient.SubResource("scale").Patch(ctx, deploymentNamed(name),
		client.RawPatch(types.MergePatchType, []byte(`{"spec":{"replicas":1}}`)),
		client.WithSubResourceBody(&autoscalingv1.Scale{}), client.FieldOwner("kubectl"))).To(Succeed())
}

func replicasOf(name string) func(Gomega) int32 {
	return func(g Gomega) int32 {
		var live appsv1.Deployment
		g.Expect(k8sClient.Get(ctx, types.NamespacedName{Name: name, Namespace: namespace}, &live)).To(Succeed())
		return *live.Spec.Replicas
	}
}

// editAs writes a JSON patch as a program that does not apply server-side.
func editAs(manager string, obj client.Object, patch string) {
	GinkgoHelper()
	Expect(k8sClient.Patch(ctx, obj, client.RawPatch(types.JSONPatchType, []byte(patch)),
		client.FieldOwner(manager))).To(Succeed())
}

// editKey changes a key of a ConfigMap to byHand.
func editKey(manager, name, key string) {
	GinkgoHelper()
	editAs(manager, configMapOf(name), fmt.Sprintf(`[{"op":"replace","path":"/data/%s","value":%q}]`, key, byHand))
}

func keyOf(name, key string) func(Gomega) string {
	return func(g Gomega) string {
		var live corev1.ConfigMap
		g.Expect(k8sClient.Get(ctx, types.NamespacedName{Name: name, Namespace: namespace}, &live)).To(Succeed())
		return live.Data[key]
	}
}

const (
	asRendered = "rendered"
	byHand     = "by hand"
)

// expectBack asserts that the key one of a ConfigMap is as rendered again.
func expectBack(name string) {
	GinkgoHelper()
	Eventually(keyOf(name, "one"), undoWithin, undoPoll).Should(Equal(asRendered))
}

// expectStays asserts that the edit of the key one stays.
func expectStays(name string) {
	GinkgoHelper()
	Consistently(keyOf(name, "one"), undoNever, undoPoll).Should(Equal(byHand))
}

// served waits until the API server knows the rights of the tenant.
func (t *tenant) served() {
	GinkgoHelper()
	c := t.client()
	Eventually(func() bool { return apierrors.IsNotFound(readDeployment("none")(c)) },
		undoSettles, undoPoll).Should(BeTrue())
}

var _ = Describe("Undoing a changed value (manager-driven)", func() {
	const undo = releasesv1alpha1.DriftCorrectionUndo

	// undoSettings is an instance with Undo that renders ConfigMaps.
	undoSettings := func(name string, more ...string) *undoSubject {
		GinkgoHelper()
		objects := make([]*kernel.Compiled, 0, 1+len(more))
		remove := make([]client.Object, 0, 1+len(more))
		for _, n := range append([]string{name}, more...) {
			objects = append(objects, settings(n, asRendered))
			remove = append(remove, configMapOf(n))
		}
		return undoInstance(name, undo, "", always(objects...), remove...)
	}

	Describe("with Undo", func() {
		It("puts a scaled Deployment back within seconds and says so in one event", func() {
			const name = "undo-scale"
			s := undoInstance(name, undo, "", always(threePods(name)), &appsv1.Deployment{ObjectMeta: named(name)})
			s.rolledOut(name)
			ready := s.condition(status.ReadyCondition)

			scaleToOne(name)

			Eventually(replicasOf(name), undoWithin, undoPoll).Should(Equal(int32(3)))
			Eventually(s.undone, undoWithin, undoPoll).Should(HaveLen(1))
			event := s.undone(Default)[0]
			Expect(event.Type).To(Equal(corev1.EventTypeNormal))
			Expect(event.Regarding.Kind).To(Equal("ModuleInstance"))
			Expect(event.Related).NotTo(BeNil())
			Expect(event.Related.Kind).To(Equal("Deployment"))
			Expect(event.Related.Name).To(Equal(name))
			Expect(event.Note).To(And(ContainSubstring("Deployment "+namespace+"/"+name),
				ContainSubstring(".spec.replicas"), ContainSubstring("kubectl")))
			Expect(s.condition(status.ReadyCondition)).To(Equal(ready), "Ready was not touched")
			Eventually(func(g Gomega) bool {
				return apimeta.IsStatusConditionTrue(s.instance(g).Status.Conditions, status.DriftedCondition)
			}, undoWithin, undoPoll).Should(BeFalse())
		})

		It("puts back what another program changed, and leaves what it added", func() {
			const name = "undo-other"
			s := undoSettings(name)
			editAs(someUI, configMapOf(name), `[{"op":"add","path":"/metadata/labels/team","value":"shop"}]`)
			Consistently(s.undone, undoNever, undoPoll).Should(BeEmpty(), "nothing was put back")

			editKey(someUI, name, "one")

			expectBack(name)
			Expect(liveConfigMapNamed(name).Labels).To(And(
				HaveKeyWithValue("team", "shop"), HaveKeyWithValue("tier", "front")))
			Eventually(s.undoneNotes, undoWithin, undoPoll).Should(And(
				ContainSubstring(".data.one"), ContainSubstring(someUI), Not(ContainSubstring("team"))))
		})

		// The controller finds the objects of the app by the identity label, so
		// its removal looks like a deletion to a watch.
		DescribeTable("puts a removed label back",
			func(name, label string) {
				undoSettings(name)
				want := liveConfigMapNamed(name).Labels[label]
				Expect(want).NotTo(BeEmpty())

				editAs(kubectlEdit, configMapOf(name), fmt.Sprintf(
					`[{"op":"remove","path":"/metadata/labels/%s"}]`, strings.ReplaceAll(label, "/", "~1")))

				Eventually(func(g Gomega) map[string]string {
					var live corev1.ConfigMap
					g.Expect(k8sClient.Get(ctx, types.NamespacedName{Name: name, Namespace: namespace}, &live)).To(Succeed())
					return live.Labels
				}, undoWithin, undoPoll).Should(HaveKeyWithValue(label, want))
			},
			Entry("of the module", "undo-label", "tier"),
			Entry("that carries the identity", "undo-identity", labels.ModuleInstanceUUID),
		)

		It("puts an object without a namespace back", func() {
			const name = "undo-cluster-scoped"
			role := &rbacv1.ClusterRole{ObjectMeta: metav1.ObjectMeta{Name: name}}
			undoInstance(name, undo, "", always(cueResource(fmt.Sprintf(`{
				apiVersion: "rbac.authorization.k8s.io/v1", kind: "ClusterRole"
				metadata: {name: %q, labels: {%q: %q, %q: %q, tier: "front"}}
				rules: [{apiGroups: [""], resources: ["pods"], verbs: ["get"]}]
			}`, name, labels.ManagedBy, labels.ManagedByController, labels.ModuleInstanceUUID, identityA))), role)

			editAs(kubectlEdit, role.DeepCopy(), `[{"op":"replace","path":"/metadata/labels/tier","value":"back"}]`)

			Eventually(func(g Gomega) string {
				var live rbacv1.ClusterRole
				g.Expect(k8sClient.Get(ctx, client.ObjectKeyFromObject(role), &live)).To(Succeed())
				return live.Labels["tier"]
			}, undoWithin, undoPoll).Should(Equal("front"))
		})

		It("puts the same value back again after a second edit", func() {
			const name = "undo-twice"
			undoSettings(name)
			editKey(kubectlEdit, name, "one")
			expectBack(name)

			editKey(kubectlEdit, name, "one")
			Eventually(keyOf(name, "one"), firstPause+undoWithin, undoPoll).Should(Equal(asRendered))
		})

		It("names all fields of one object in one event, and a later edit in another", func() {
			const name = "undo-events"
			s := undoSettings(name)

			editAs(kubectlEdit, configMapOf(name), `[
				{"op":"replace","path":"/data/one","value":"by hand"},
				{"op":"replace","path":"/metadata/labels/tier","value":"back"}]`)
			expectBack(name)
			Eventually(s.undoneNotes, undoWithin, undoPoll).Should(And(
				ContainSubstring(".data.one"), ContainSubstring(".metadata.labels.tier")))
			Consistently(s.undone, undoNever, undoPoll).Should(HaveLen(1), "its own write is no edit")

			editKey(kubectlEdit, name, "two")
			Eventually(keyOf(name, "two"), undoWithin, undoPoll).Should(Equal(asRendered))
			Eventually(s.undoneNotes, undoWithin, undoPoll).Should(ContainSubstring(".data.two"))
			Expect(s.undone(Default)).To(HaveLen(2))
		})

		It("names the key of a Secret and neither value", func() {
			const name = "undo-secret"
			ours, theirs := "from-the-module", "typed-by-hand"
			encoded := func(value string) string { return base64.StdEncoding.EncodeToString([]byte(value)) }
			secret := &corev1.Secret{ObjectMeta: named(name)}
			s := undoInstance(name, undo, "", always(
				ownedObject("v1", "Secret", name, fmt.Sprintf(`data: password: %q`, encoded(ours)))), secret)

			editAs(kubectlEdit, secret.DeepCopy(), fmt.Sprintf(
				`[{"op":"replace","path":"/data/password","value":%q}]`, encoded(theirs)))

			Eventually(s.undoneNotes, undoWithin, undoPoll).Should(ContainSubstring(".data.password"))
			for _, value := range []string{ours, theirs, encoded(ours), encoded(theirs)} {
				Expect(s.undoneNotes(Default)).NotTo(ContainSubstring(value))
			}
			var live corev1.Secret
			Expect(k8sClient.Get(ctx, client.ObjectKeyFromObject(secret), &live)).To(Succeed())
			Expect(string(live.Data["password"])).To(Equal(ours))
		})
	})

	Describe("when the setting changes", func() {
		It("puts an earlier edit back once Undo is set, and leaves a later one once it is taken off", func() {
			const name = "undo-switch"
			s := undoInstance(name, "", "", always(settings(name, asRendered)), configMapOf(name))
			editKey(kubectlEdit, name, "one")
			expectStays(name)

			By("setting Undo")
			s.change(func(mi *releasesv1alpha1.ModuleInstance) {
				mi.Spec.Rollout = &releasesv1alpha1.RolloutSpec{DriftCorrection: undo}
			})
			expectBack(name)
			Eventually(func() int { return s.tap.openWatches() }, undoWithin, undoPoll).Should(Equal(1))

			By("taking it off")
			s.change(func(mi *releasesv1alpha1.ModuleInstance) { mi.Spec.Rollout = nil })
			Eventually(func() int { return s.tap.openWatches() }, undoSettles, undoPoll).Should(BeZero())
			editKey(kubectlEdit, name, "one")
			expectStays(name)
		})

		for _, off := range []releasesv1alpha1.DriftCorrection{"", releasesv1alpha1.DriftCorrectionNone} {
			It(fmt.Sprintf("reports a scaled Deployment, watches nothing and writes nothing with %q", off), func() {
				name := "undo-off" + strings.ToLower(string(off))
				s := undoInstance(name, off, "", always(threePods(name)), &appsv1.Deployment{ObjectMeta: named(name)})
				scaleToOne(name)

				s.reconcileNow("compare")

				Expect(replicasOf(name)(Default)).To(Equal(int32(1)))
				drifted := s.condition(status.DriftedCondition)
				Expect(drifted).NotTo(BeNil())
				Expect(drifted.Status).To(Equal(metav1.ConditionTrue))
				Expect(drifted.Reason).To(Equal(status.DriftDetectedReason))
				Expect(s.undone(Default)).To(BeEmpty())
				Expect(s.tap.watches("deployments")).To(BeEmpty())
			})
		}
	})

	Describe("compares with the last render", func() {
		It("without a new one, and records no attempt", func() {
			const name = "undo-no-render"
			s := undoSettings(name)
			renders, before := s.renderer.count(), s.instance(Default).Status

			editKey(kubectlEdit, name, "one")
			expectBack(name)
			Eventually(s.undone, undoWithin, undoPoll).Should(HaveLen(1))

			Expect(s.renderer.count()).To(Equal(renders))
			after := s.instance(Default).Status
			for _, st := range []*releasesv1alpha1.ModuleInstanceStatus{&before, &after} {
				st.Conditions, st.FailureCounters = nil, nil
			}
			Expect(after).To(Equal(before), "history, inventory, lastAttempted* and lastApplied* are as before")
		})

		It("and sends nothing for an object that nobody edited", func() {
			const edited, other = "undo-edited", "undo-not-edited"
			s := undoSettings(edited, other)
			before := len(s.tap.matching(writesTo("configmaps", other)))

			editKey(kubectlEdit, edited, "one")
			expectBack(edited)

			Consistently(func() int { return len(s.tap.matching(writesTo("configmaps", other))) },
				undoNever, undoPoll).Should(Equal(before))
		})

		It("which a new process makes once, and finds an edit from before", func() {
			const name = "undo-restart"
			s := undoSettings(name)
			s.stop()
			editKey(kubectlEdit, name, "one")

			again := startController(always(settings(name, asRendered)))
			Eventually(keyOf(name, "one"), undoSettles, undoPoll).Should(Equal(asRendered))

			editKey(kubectlEdit, name, "two")
			Eventually(keyOf(name, "two"), undoWithin, undoPoll).Should(Equal(asRendered))
			Expect(again.renderer.count()).To(Equal(1))
		})

		It("which stays Ready while a new process cannot render", func() {
			const name = "undo-restart-fails"
			s := undoSettings(name)
			s.stop()
			before := s.instance(Default).Status
			withoutDrifted := func(st releasesv1alpha1.ModuleInstanceStatus) releasesv1alpha1.ModuleInstanceStatus {
				apimeta.RemoveStatusCondition(&st.Conditions, status.DriftedCondition)
				return st
			}

			again := startController(func(string) ([]*kernel.Compiled, error) {
				return nil, errors.New("the registry does not answer")
			})
			Eventually(again.renderer.count, undoSettles, undoPoll).Should(Equal(1))

			s.expectNotLookedFor(status.RenderFailedReason)
			Consistently(func(g Gomega) releasesv1alpha1.ModuleInstanceStatus { return withoutDrifted(s.instance(g).Status) },
				undoNever, undoPoll).Should(Equal(withoutDrifted(before)), "without Undo it would not have rendered")
		})

		It("and never with the one of an earlier version", func() {
			const name, first, next = "undo-upgrade", "v0.1.0", "v0.2.0"
			s := undoInstance(name, undo, "", func(version string) ([]*kernel.Compiled, error) {
				switch version {
				case first:
					return []*kernel.Compiled{settings(name, asRendered)}, nil
				case next:
					return []*kernel.Compiled{settings(name, "rendered anew")}, nil
				}
				return nil, errors.New("the module does not render")
			}, configMapOf(name))
			one := keyOf(name, "one")

			By("editing while a new version comes")
			editKey(kubectlEdit, name, "one")
			s.change(func(mi *releasesv1alpha1.ModuleInstance) { mi.Spec.Module.Version = next })
			Eventually(one, undoSettles, undoPoll).Should(Equal("rendered anew"))
			Consistently(one, undoNever, undoPoll).Should(Equal("rendered anew"))

			By("editing after it")
			editKey(kubectlEdit, name, "one")
			Eventually(one, undoWithin, undoPoll).Should(Equal("rendered anew"))

			By("editing while a version does not render")
			s.change(func(mi *releasesv1alpha1.ModuleInstance) { mi.Spec.Module.Version = "v0.3.0" })
			Eventually(func() string { return s.condition(status.ReadyCondition).Reason },
				undoSettles, undoPoll).Should(Equal(status.RenderFailedReason))
			editKey(kubectlEdit, name, "one")
			expectStays(name)
		})
	})

	Describe("an instance that is not the controller's to change", func() {
		// letGo changes the instance and waits until its objects are no longer
		// watched.
		letGo := func(s *undoSubject, change func()) {
			GinkgoHelper()
			watches := func() int { return s.tap.openWatches() }
			Eventually(watches, undoWithin, undoPoll).Should(Equal(1), "the objects are watched before")
			change()
			Eventually(watches, undoSettles, undoPoll).Should(BeZero())
		}

		It("keeps an edit while it is suspended, and loses it after", func() {
			const name = "undo-suspended"
			s := undoSettings(name)
			letGo(s, func() {
				s.change(func(mi *releasesv1alpha1.ModuleInstance) { mi.Spec.Suspend = true })
			})
			Eventually(func(g Gomega) *metav1.Condition {
				return apimeta.FindStatusCondition(s.instance(g).Status.Conditions, status.DriftedCondition)
			}, undoSettles, undoPoll).Should(BeNil(), "nobody compares, so nobody can say that it is in sync")

			editKey(kubectlEdit, name, "one")
			expectStays(name)

			s.change(func(mi *releasesv1alpha1.ModuleInstance) { mi.Spec.Suspend = false })
			expectBack(name)
		})

		It("keeps an edit when it belongs to the CLI", func() {
			const name = "undo-cli"
			s := undoSettings(name)
			letGo(s, func() {
				s.change(func(mi *releasesv1alpha1.ModuleInstance) { mi.Spec.Owner = releasesv1alpha1.OwnerCLI })
			})

			editKey(kubectlEdit, name, "one")
			expectStays(name)
		})

		It("keeps an edit of an object that outlives the instance", func() {
			const name = "undo-deleted"
			s := undoSettings(name)
			letGo(s, func() {
				Expect(k8sClient.Delete(ctx, s.instance(Default))).To(Succeed())
				Eventually(func() bool { return instanceGone(s.nn) }, undoSettles, undoPoll).Should(BeTrue())
			})

			editKey(kubectlEdit, name, "one")
			expectStays(name)
		})
	})

	Describe("as the ServiceAccount of the instance", func() {
		It("watches the metadata of the objects in their namespace, and puts back", func() {
			const name = "undo-tenant"
			t := newTenant(name, allVerbs)
			t.served()
			s := undoInstance(name, undo, t.name, always(settings(name, asRendered), threePods(name)),
				configMapOf(name), &appsv1.Deployment{ObjectMeta: named(name)})

			editKey(kubectlEdit, name, "one")
			expectBack(name)

			for _, resource := range []string{"configmaps", "deployments"} {
				Expect(s.tap.watches(resource)).NotTo(BeEmpty(), resource)
				reads := s.tap.matching(func(r wireRequest) bool {
					return r.method == http.MethodGet && strings.HasSuffix(r.path, "/"+resource)
				})
				for _, r := range reads {
					Expect(r.user).To(Equal("system:serviceaccount:" + namespace + ":" + t.name))
					Expect(r.accept).To(ContainSubstring("as=PartialObjectMetadata"))
					Expect(r.path).To(HaveSuffix("/namespaces/" + namespace + "/" + resource))
				}
			}
		})

		It("is Ready without the right to watch, and puts back when it compares", func() {
			const name = "undo-no-watch"
			t := newTenant(name, []string{"get", "create", "update", "patch", "delete"})
			t.served()
			s := undoInstance(name, undo, t.name, always(threePods(name)), &appsv1.Deployment{ObjectMeta: named(name)})
			scaleToOne(name)

			s.reconcileNow("compare")

			Eventually(replicasOf(name), undoWithin, undoPoll).Should(Equal(int32(3)))
			s.waitReady()
		})
	})

	DescribeTable("tries again when the API server refuses",
		func(name string, dryRun bool) {
			other := name + "-other"
			s := undoSettings(name, other)
			s.tap.refuseWhen(func(r wireRequest) bool { return writesTo("configmaps", name)(r) && r.dryRun == dryRun })

			editKey(kubectlEdit, name, "one")
			editKey(kubectlEdit, other, "one")

			expectBack(other)
			Eventually(func(g Gomega) {
				conditions := s.instance(g).Status.Conditions
				drifted := apimeta.FindStatusCondition(conditions, status.DriftedCondition)
				g.Expect(drifted).NotTo(BeNil())
				g.Expect(drifted.Status).To(Equal(metav1.ConditionTrue))
				g.Expect(drifted.Message).To(ContainSubstring("ConfigMap " + namespace + "/" + name))
				g.Expect(apimeta.IsStatusConditionTrue(conditions, status.ReadyCondition)).To(BeTrue())
			}, undoSettles, undoPoll).Should(Succeed())
			Expect(keyOf(name, "one")(Default)).To(Equal(byHand))

			By("accepting the next one, without a new edit")
			s.tap.refuseWhen(nil)
			Eventually(keyOf(name, "one"), time.Minute, undoPoll).Should(Equal(asRendered))
			Eventually(func(g Gomega) bool {
				return apimeta.IsStatusConditionTrue(s.instance(g).Status.Conditions, status.DriftedCondition)
			}, undoSettles, undoPoll).Should(BeFalse())
		},
		Entry("the comparison of one object", "undo-refused-compare", true),
		Entry("the write of one object", "undo-refused-write", false),
	)
})

var _ = Describe("The message of Drifted", func() {
	// drifted installs the object, edits it and returns the message.
	drifted := func(name string, object *kernel.Compiled, live client.Object, edit func()) string {
		GinkgoHelper()
		c, err := client.NewWithWatch(cfg, client.Options{Scheme: k8sClient.Scheme()})
		Expect(err).NotTo(HaveOccurred())
		DeferCleanup(func() { Expect(client.IgnoreNotFound(k8sClient.Delete(ctx, live))).To(Succeed()) })
		s := takeBackInstance(name, c, &actionRecorder{})
		s.reconcile(rendered(object))
		s.expectReady()
		edit()

		s.reconcile(rendered(object))

		s.expectReady()
		condition := driftCondition(types.NamespacedName{Name: name, Namespace: namespace})
		Expect(condition).NotTo(BeNil())
		Expect(condition.Reason).To(Equal(status.DriftDetectedReason))
		return condition.Message
	}

	It("names the replicas and kubectl after kubectl scale", func() {
		const name = "drift-says-scale"
		message := drifted(name, threePods(name), &appsv1.Deployment{ObjectMeta: named(name)},
			func() { scaleToOne(name) })
		Expect(message).To(And(ContainSubstring("Deployment "+namespace+"/"+name),
			ContainSubstring(".spec.replicas"), ContainSubstring("kubectl")))
	})

	It("names a container by its name", func() {
		const name = "drift-says-image"
		message := drifted(name, threePods(name), &appsv1.Deployment{ObjectMeta: named(name)}, func() {
			editAs(kubectlEdit, &appsv1.Deployment{ObjectMeta: named(name)},
				`[{"op":"replace","path":"/spec/template/spec/containers/0/image","value":"nginx:2"}]`)
		})
		Expect(message).To(And(ContainSubstring(`.spec.template.spec.containers[name="web"].image`),
			ContainSubstring(kubectlEdit), Not(ContainSubstring("nginx"))))
	})

	It("names the key of a Secret and no value", func() {
		const name = "drift-says-secret"
		encoded := func(value string) string { return base64.StdEncoding.EncodeToString([]byte(value)) }
		ours, theirs := encoded("from-the-module"), encoded("by-hand")
		message := drifted(name, ownedObject("v1", "Secret", name, fmt.Sprintf(`data: password: %q`, ours)),
			&corev1.Secret{ObjectMeta: named(name)}, func() {
				editAs(kubectlEdit, &corev1.Secret{ObjectMeta: named(name)}, fmt.Sprintf(
					`[{"op":"replace","path":"/data/password","value":%q}]`, theirs))
			})
		Expect(message).To(ContainSubstring(".data.password"))
		for _, value := range []string{ours, theirs, "from-the-module", "by-hand"} {
			Expect(message).NotTo(ContainSubstring(value))
		}
	})
})
