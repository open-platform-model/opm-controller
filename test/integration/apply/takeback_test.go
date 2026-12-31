package apply_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	rbacv1 "k8s.io/api/rbac/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/apimachinery/pkg/util/validation/field"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"
	logf "sigs.k8s.io/controller-runtime/pkg/log"
	"sigs.k8s.io/controller-runtime/pkg/log/zap"

	"github.com/open-platform-model/library/opm/k8s/labels"

	"github.com/open-platform-model/opm-controller/internal/apply"
)

const (
	kubectlEdit = "kubectl-edit"
	// otherProgram is a program that is neither kubectl nor OPM.
	otherProgram = "some-ui"

	deploymentKind = "Deployment"
	serviceKind    = "Service"
)

func objectFrom(doc string, args ...any) *unstructured.Unstructured {
	GinkgoHelper()
	obj := &unstructured.Unstructured{}
	Expect(obj.UnmarshalJSON(fmt.Appendf(nil, doc, args...))).To(Succeed())
	return obj
}

// workload is a Deployment with the pod spec podSpec, a JSON object.
func workload(name, podSpec string) *unstructured.Unstructured {
	GinkgoHelper()
	return objectFrom(`{"apiVersion":"apps/v1","kind":"Deployment","metadata":{"name":%[1]q,"namespace":"default"},
		"spec":{"selector":{"matchLabels":{"app":%[1]q}},
		"template":{"metadata":{"labels":{"app":%[1]q}},"spec":%[2]s}}}`, name, podSpec)
}

// webWorkload is a Deployment with one container web and its port http.
func webWorkload(name string, port int) *unstructured.Unstructured {
	GinkgoHelper()
	return workload(name, fmt.Sprintf(
		`{"containers":[{"name":"web","image":"nginx:1","ports":[{"name":"http","containerPort":%d}]}]}`, port))
}

// webService is a Service with the port http. A nodePort of 0 fixes none.
func webService(name string, port, nodePort int) *unstructured.Unstructured {
	GinkgoHelper()
	if nodePort == 0 {
		return objectFrom(`{"apiVersion":"v1","kind":"Service","metadata":{"name":%q,"namespace":"default"},
			"spec":{"selector":{"app":"shop"},"ports":[{"name":"http","port":%d}]}}`, name, port)
	}
	return objectFrom(`{"apiVersion":"v1","kind":"Service","metadata":{"name":%q,"namespace":"default"},
		"spec":{"type":"NodePort","selector":{"app":"shop"},"ports":[{"name":"http","port":%d,"nodePort":%d}]}}`,
		name, port, nodePort)
}

// Fields as Kubernetes prints them in a conflict.
func containerPortField(port int) string {
	return fmt.Sprintf(`.spec.template.spec.containers[name="web"].ports[containerPort=%d,protocol="TCP"]`, port)
}

func servicePortField(port int) string {
	return fmt.Sprintf(`.spec.ports[port=%d,protocol="TCP"]`, port)
}

// changeBy writes a JSON patch the way a program that is no server-side apply
// does, as manager.
func changeBy(manager string, obj *unstructured.Unstructured, patch string) {
	GinkgoHelper()
	Expect(k8sClient.Patch(ctx, obj.DeepCopy(), client.RawPatch(types.JSONPatchType, []byte(patch)),
		client.FieldOwner(manager))).To(Succeed())
}

// changePortBy changes the first port of a webWorkload or a webService.
func changePortBy(manager string, obj *unstructured.Unstructured, port int) {
	GinkgoHelper()
	path := "/spec/template/spec/containers/0/ports/0/containerPort"
	if obj.GetKind() == serviceKind {
		path = "/spec/ports/0/port"
	}
	changeBy(manager, obj, fmt.Sprintf(`[{"op":"replace","path":%q,"value":%d}]`, path, port))
}

func liveWorkload(name string) *appsv1.Deployment {
	GinkgoHelper()
	var live appsv1.Deployment
	Expect(k8sClient.Get(ctx, types.NamespacedName{Namespace: "default", Name: name}, &live)).To(Succeed())
	return &live
}

func liveService(name string) *corev1.Service {
	GinkgoHelper()
	var live corev1.Service
	Expect(k8sClient.Get(ctx, types.NamespacedName{Namespace: "default", Name: name}, &live)).To(Succeed())
	return &live
}

// portsOf lists the ports of the first container as name=number.
func portsOf(name string) []string {
	GinkgoHelper()
	ports := liveWorkload(name).Spec.Template.Spec.Containers[0].Ports
	out := make([]string, 0, len(ports))
	for _, p := range ports {
		out = append(out, fmt.Sprintf("%s=%d", p.Name, p.ContainerPort))
	}
	return out
}

func servicePortsOf(name string) []string {
	GinkgoHelper()
	ports := liveService(name).Spec.Ports
	out := make([]string, 0, len(ports))
	for _, p := range ports {
		out = append(out, fmt.Sprintf("%s=%d", p.Name, p.Port))
	}
	return out
}

func expectNoConfigMap(name string) {
	GinkgoHelper()
	err := k8sClient.Get(ctx, types.NamespacedName{Namespace: "default", Name: name}, &corev1.ConfigMap{})
	Expect(apierrors.IsNotFound(err)).To(BeTrue(), "ConfigMap %s must not have been written: %v", name, err)
}

// takenFields lists what was taken as "<object>: <field> from <program>".
func takenFields(taken []apply.TakenBack) []string {
	var out []string
	for _, t := range taken {
		for _, f := range t.Fields {
			out = append(out, fmt.Sprintf("%s: %s from %s", t.Object, f.Field, f.Manager))
		}
	}
	return out
}

// applyRequests is a client of the API server that counts the requests of an
// apply and can step in around a takeover.
type applyRequests struct {
	client.WithWatch

	mu        sync.Mutex
	reads     int
	dryRuns   int
	writes    int      // every write that is stored, takeovers apart
	takeovers []string // the objects of the takeovers sent, in order

	beforeTakeover, afterTakeover func(obj client.Object)
	// answer stands in for the answer to a dry run when it is not nil.
	answer func(obj client.Object) error
}

func newApplyRequests() *applyRequests {
	GinkgoHelper()
	r := &applyRequests{}
	inner, err := client.NewWithWatch(cfg, client.Options{})
	Expect(err).NotTo(HaveOccurred())
	r.WithWatch = interceptor.NewClient(inner, interceptor.Funcs{
		Get: func(
			ctx context.Context, c client.WithWatch, key client.ObjectKey, obj client.Object, opts ...client.GetOption,
		) error {
			r.count(func() { r.reads++ })
			return c.Get(ctx, key, obj, opts...)
		},
		Create: func(ctx context.Context, c client.WithWatch, obj client.Object, opts ...client.CreateOption) error {
			r.count(func() { r.writes++ })
			return c.Create(ctx, obj, opts...)
		},
		Delete: func(ctx context.Context, c client.WithWatch, obj client.Object, opts ...client.DeleteOption) error {
			r.count(func() { r.writes++ })
			return c.Delete(ctx, obj, opts...)
		},
		Patch: func(
			ctx context.Context, c client.WithWatch, obj client.Object, p client.Patch, opts ...client.PatchOption,
		) error {
			if len((&client.PatchOptions{}).ApplyOptions(opts).DryRun) > 0 {
				r.count(func() { r.dryRuns++ })
				if r.answer != nil {
					if err := r.answer(obj); err != nil {
						return err
					}
				}
				return c.Patch(ctx, obj, p, opts...)
			}
			if !isTakeover(obj, p) {
				r.count(func() { r.writes++ })
				return c.Patch(ctx, obj, p, opts...)
			}
			r.count(func() { r.takeovers = append(r.takeovers, obj.GetName()) })
			if r.beforeTakeover != nil {
				r.beforeTakeover(obj)
			}
			err := c.Patch(ctx, obj, p, opts...)
			if err == nil && r.afterTakeover != nil {
				r.afterTakeover(obj)
			}
			return err
		},
	})
	return r
}

func (r *applyRequests) count(add func()) {
	r.mu.Lock()
	defer r.mu.Unlock()
	add()
}

// isTakeover reports whether p changes the ownership of fields.
func isTakeover(obj client.Object, p client.Patch) bool {
	if p.Type() == types.ApplyPatchType {
		return false
	}
	data, err := p.Data(obj)
	return err == nil && bytes.Contains(data, []byte(`"managedFields"`))
}

// applying is one apply of an app, by the steps a reconcile does.
type applying struct {
	ctx    context.Context
	client client.Client
	force  bool
	// besides are rendered objects that this apply does not send.
	besides []*unstructured.Unstructured
}

func (a applying) run(objects ...*unstructured.Unstructured) ([]apply.TakenBack, error) {
	GinkgoHelper()
	runCtx := a.ctx
	if runCtx == nil {
		runCtx = ctx
	}
	rm := apply.NewResourceManager(a.client, "opm-controller")
	opts := apply.ApplyOptions{Force: a.force}
	plan, err := apply.Preflight(runCtx, a.client, a.client, apply.PreflightInput{
		Resources:     objects,
		Render:        slices.Concat(objects, a.besides),
		Force:         a.force,
		Own:           func(*unstructured.Unstructured) bool { return true },
		UnchangedTask: func(*unstructured.Unstructured) (bool, bool) { return false, false },
	})
	if err != nil {
		return nil, err
	}
	if err := apply.Check(runCtx, rm, plan.Settled(), opts); err != nil {
		return nil, err
	}
	taken, err := plan.TakeBack(runCtx, a.client, a.client)
	if err != nil {
		return taken, err
	}
	_, _, err = plan.Run(runCtx, a.client, a.client, rm, opts)
	return taken, err
}

var _ = Describe("A list entry in the way of an apply", func() {
	var requests *applyRequests

	BeforeEach(func() { requests = newApplyRequests() })

	// install applies the objects for the first time.
	install := func(objects ...*unstructured.Unstructured) {
		GinkgoHelper()
		DeferCleanup(func() {
			for _, o := range objects {
				Expect(client.IgnoreNotFound(k8sClient.Delete(ctx, o.DeepCopy(),
					client.PropagationPolicy(metav1.DeletePropagationBackground)))).To(Succeed())
			}
		})
		_, err := applying{client: k8sClient}.run(objects...)
		Expect(err).NotTo(HaveOccurred())
	}

	// expectUntouched asserts that no object and no ownership was written.
	expectUntouched := func(before *appsv1.Deployment) {
		GinkgoHelper()
		after := liveWorkload(before.Name)
		Expect(after.UID).To(Equal(before.UID))
		Expect(after.ManagedFields).To(Equal(before.ManagedFields), "the ownership is as before")
		Expect(after.ResourceVersion).To(Equal(before.ResourceVersion))
		Expect(requests.takeovers).To(BeEmpty(), "no takeover may be sent")
		Expect(requests.writes).To(BeZero(), "no object may be written")
	}

	Describe("that kubectl or the opm CLI holds", func() {
		for _, next := range []int{9090, 80} {
			It(fmt.Sprintf("goes, and port %d of the render is applied after an edit from 80 to 8080", next), func() {
				name := fmt.Sprintf("tb-edit-%d", next)
				install(webWorkload(name, 80))
				changePortBy(kubectlEdit, webWorkload(name, 80), 8080)
				before := liveWorkload(name)

				taken, err := applying{client: requests}.run(webWorkload(name, next))

				Expect(err).NotTo(HaveOccurred())
				Expect(portsOf(name)).To(ConsistOf(fmt.Sprintf("http=%d", next)))
				Expect(takenFields(taken)).To(ConsistOf(
					"Deployment default/" + name + ": " + containerPortField(8080) + " from " + kubectlEdit))
				Expect(liveWorkload(name).Generation).To(Equal(before.Generation+1), "the pods start again once")
			})
		}

		It("goes after a rollout was undone", func() {
			const name = "tb-undo"
			install(webWorkload(name, 80))
			_, err := applying{client: k8sClient}.run(webWorkload(name, 9090))
			Expect(err).NotTo(HaveOccurred())
			// kubectl rollout undo puts the template of the earlier ReplicaSet
			// in place of the current one, under the manager name kubectl.
			changeBy("kubectl", webWorkload(name, 0), `[{"op":"replace","path":"/spec/template","value":{
				"metadata":{"labels":{"app":"tb-undo"}},
				"spec":{"containers":[{"name":"web","image":"nginx:1",
					"ports":[{"name":"http","containerPort":80,"protocol":"TCP"}]}]}}}]`)
			Expect(portsOf(name)).To(ConsistOf("http=80"))

			taken, err := applying{client: requests}.run(webWorkload(name, 7070))

			Expect(err).NotTo(HaveOccurred())
			Expect(portsOf(name)).To(ConsistOf("http=7070"))
			Expect(takenFields(taken)).To(ConsistOf(
				"Deployment default/" + name + ": " + containerPortField(80) + " from kubectl"))
		})

		It("goes when only the opm CLI holds it", func() {
			const name = "tb-cli"
			first := webWorkload(name, 80)
			DeferCleanup(func() { Expect(client.IgnoreNotFound(k8sClient.Delete(ctx, webWorkload(name, 80)))).To(Succeed()) })
			Expect(k8sClient.Patch(ctx, first, client.Apply, //nolint:staticcheck // as the CLI applies
				client.FieldOwner(labels.ManagedByCLI), client.ForceOwnership)).To(Succeed())

			taken, err := applying{client: requests}.run(webWorkload(name, 9090))

			Expect(err).NotTo(HaveOccurred())
			Expect(portsOf(name)).To(ConsistOf("http=9090"))
			Expect(takenFields(taken)).To(ConsistOf(
				"Deployment default/" + name + ": " + containerPortField(80) + " from " + labels.ManagedByCLI))
		})

		It("goes from the port of a Service", func() {
			const name = "tb-service"
			install(webService(name, 80, 0))
			changePortBy(kubectlEdit, webService(name, 80, 0), 8080)

			taken, err := applying{client: requests}.run(webService(name, 9090, 0))

			Expect(err).NotTo(HaveOccurred())
			Expect(servicePortsOf(name)).To(ConsistOf("http=9090"))
			Expect(takenFields(taken)).To(ConsistOf(
				"Service default/" + name + ": " + servicePortField(8080) + " from " + kubectlEdit))
		})

		webhook := objectFrom(`{"apiVersion":"admissionregistration.k8s.io/v1","kind":"ValidatingWebhookConfiguration",
			"metadata":{"name":"tb-webhook"}}`)
		for what, besides := range map[string][]*unstructured.Unstructured{
			"":                                    nil,
			", in a render that brings a webhook": {webhook},
		} {
			It("goes from a Service with a fixed node port, which is refused with an internal error"+what, func() {
				name, nodePort := "tb-nodeport", 30181
				if besides != nil {
					name, nodePort = "tb-nodeport-webhook", 30182
				}
				install(webService(name, 80, nodePort))
				changePortBy(kubectlEdit, webService(name, 80, nodePort), 8080)

				taken, err := applying{client: requests, besides: besides}.run(webService(name, 9090, nodePort))

				Expect(err).NotTo(HaveOccurred())
				Expect(servicePortsOf(name)).To(ConsistOf("http=9090"))
				Expect(liveService(name).Spec.Ports[0].NodePort).To(Equal(int32(nodePort)))
				Expect(takenFields(taken)).To(ConsistOf(
					"Service default/" + name + ": " + servicePortField(8080) + " from " + kubectlEdit))
			})
		}

		It("goes from two ports of a Service in one go, when only one of them has a fixed node port", func() {
			const name = "tb-two-ports"
			service := func(http, metrics int) *unstructured.Unstructured {
				return objectFrom(`{"apiVersion":"v1","kind":"Service","metadata":{"name":%q,"namespace":"default"},
					"spec":{"type":"NodePort","selector":{"app":"shop"},"ports":[
					{"name":"http","port":%d,"nodePort":30186},{"name":"metrics","port":%d}]}}`, name, http, metrics)
			}
			install(service(80, 90))
			changeBy(kubectlEdit, service(80, 90), `[{"op":"replace","path":"/spec/ports/0/port","value":8080},
				{"op":"replace","path":"/spec/ports/1/port","value":8090}]`)

			taken, err := applying{client: requests}.run(service(9080, 9090))

			Expect(err).NotTo(HaveOccurred())
			Expect(takenFields(taken)).To(ConsistOf(
				"Service default/"+name+": "+servicePortField(8080)+" from "+kubectlEdit,
				"Service default/"+name+": "+servicePortField(8090)+" from "+kubectlEdit))
			Expect(requests.takeovers).To(HaveLen(1), "one takeover for both")
			Expect(servicePortsOf(name)).To(ConsistOf("http=9080", "metrics=9090"))
		})

		DescribeTable("goes from the pods of a Deployment",
			func(name, first, patch, next string, holds func(corev1.PodSpec)) {
				install(workload(name, first))
				changeBy("kubectl-patch", workload(name, first), patch)

				taken, err := applying{client: requests}.run(workload(name, next))

				Expect(err).NotTo(HaveOccurred())
				holds(liveWorkload(name).Spec.Template.Spec)
				Expect(taken).NotTo(BeEmpty())
			},
			Entry("a variable that was pointed to a Secret", "tb-variable",
				`{"containers":[{"name":"web","image":"nginx:1","env":[{"name":"PASSWORD","value":"x"}]}]}`,
				`[{"op":"replace","path":"/spec/template/spec/containers/0/env/0",
					"value":{"name":"PASSWORD","valueFrom":{"secretKeyRef":{"name":"db","key":"PASSWORD"}}}}]`,
				`{"containers":[{"name":"web","image":"nginx:1","env":[{"name":"PASSWORD","value":"x"}]}]}`,
				func(pods corev1.PodSpec) {
					Expect(pods.Containers[0].Env).To(Equal([]corev1.EnvVar{{Name: "PASSWORD", Value: "x"}}))
				}),
			Entry("another source of a volume", "tb-volume",
				`{"containers":[{"name":"web","image":"nginx:1"}],
					"volumes":[{"name":"data","persistentVolumeClaim":{"claimName":"data"}}]}`,
				`[{"op":"replace","path":"/spec/template/spec/volumes/0","value":{"name":"data","emptyDir":{}}}]`,
				`{"containers":[{"name":"web","image":"nginx:1"}],
					"volumes":[{"name":"data","persistentVolumeClaim":{"claimName":"data"}}]}`,
				func(pods corev1.PodSpec) {
					Expect(pods.Volumes).To(HaveLen(1))
					Expect(pods.Volumes[0].EmptyDir).To(BeNil())
					Expect(pods.Volumes[0].PersistentVolumeClaim).NotTo(BeNil())
				}),
			Entry("a volume that was moved to a claim", "tb-claim",
				`{"containers":[{"name":"web","image":"nginx:1"}],"volumes":[{"name":"data","emptyDir":{}}]}`,
				`[{"op":"replace","path":"/spec/template/spec/volumes/0",
					"value":{"name":"data","persistentVolumeClaim":{"claimName":"data"}}}]`,
				`{"containers":[{"name":"web","image":"nginx:1"}],"volumes":[{"name":"data","emptyDir":{}}]}`,
				func(pods corev1.PodSpec) {
					Expect(pods.Volumes).To(HaveLen(1))
					Expect(pods.Volumes[0].EmptyDir).NotTo(BeNil())
					Expect(pods.Volumes[0].PersistentVolumeClaim).To(BeNil())
				}),
			Entry("another path of a mount whose volume the render dropped", "tb-mount",
				`{"containers":[{"name":"web","image":"nginx:1","volumeMounts":[{"name":"data","mountPath":"/data"}]}],
					"volumes":[{"name":"data","emptyDir":{}}]}`,
				`[{"op":"replace","path":"/spec/template/spec/containers/0/volumeMounts/0/mountPath","value":"/other"}]`,
				`{"containers":[{"name":"web","image":"nginx:1"}]}`,
				func(pods corev1.PodSpec) {
					Expect(pods.Containers[0].VolumeMounts).To(BeEmpty())
					Expect(pods.Volumes).To(BeEmpty())
				}),
			Entry("another kind of a probe", "tb-probe",
				`{"containers":[{"name":"web","image":"nginx:1","livenessProbe":{"httpGet":{"path":"/","port":80}}}]}`,
				`[{"op":"remove","path":"/spec/template/spec/containers/0/livenessProbe/httpGet"},
					{"op":"add","path":"/spec/template/spec/containers/0/livenessProbe/tcpSocket","value":{"port":80}}]`,
				`{"containers":[{"name":"web","image":"nginx:1","livenessProbe":{"httpGet":{"path":"/","port":80}}}]}`,
				func(pods corev1.PodSpec) {
					Expect(pods.Containers[0].LivenessProbe.TCPSocket).To(BeNil())
					Expect(pods.Containers[0].LivenessProbe.HTTPGet).NotTo(BeNil())
				}),
		)

		It("leaves what was added by hand beside it, and a second apply changes nothing", func() {
			const name = "tb-beside"
			install(webWorkload(name, 80))
			changePortBy(kubectlEdit, webWorkload(name, 80), 8080)
			changeBy(kubectlEdit, webWorkload(name, 80), `[
				{"op":"add","path":"/spec/template/spec/containers/0/ports/-","value":{"name":"metrics","containerPort":9100}},
				{"op":"add","path":"/spec/template/spec/containers/-","value":{"name":"debug","image":"busybox:1"}}]`)
			changeBy("kubectl-set", webWorkload(name, 80), `[
				{"op":"add","path":"/spec/template/spec/containers/0/env","value":[{"name":"EXTRA","value":"1"}]},
				{"op":"replace","path":"/spec/template/spec/containers/0/image","value":"nginx:2"}]`)
			changeBy("kubectl-rollout", webWorkload(name, 80), `[{"op":"add","path":"/spec/template/metadata/annotations",
				"value":{"kubectl.kubernetes.io/restartedAt":"2026-12-30T10:00:00Z"}}]`)
			before := liveWorkload(name)

			taken, err := applying{client: requests}.run(webWorkload(name, 9090))

			Expect(err).NotTo(HaveOccurred())
			Expect(portsOf(name)).To(ConsistOf("http=9090", "metrics=9100"))
			after := liveWorkload(name)
			Expect(after.Generation).To(Equal(before.Generation+1), "the pods start again once")
			template := after.Spec.Template
			Expect(template.Annotations).To(HaveKeyWithValue("kubectl.kubernetes.io/restartedAt", "2026-12-30T10:00:00Z"))
			Expect(template.Spec.Containers).To(HaveLen(2))
			Expect(template.Spec.Containers[1].Name).To(Equal("debug"))
			Expect(template.Spec.Containers[0].Env).To(Equal([]corev1.EnvVar{{Name: "EXTRA", Value: "1"}}))
			Expect(template.Spec.Containers[0].Image).To(Equal("nginx:1"), "a value that the module sets goes back")
			Expect(takenFields(taken)).To(ConsistOf(
				"Deployment default/" + name + ": " + containerPortField(8080) + " from " + kubectlEdit))

			By("the same render again")
			sent := len(requests.takeovers)
			taken, err = applying{client: requests}.run(webWorkload(name, 9090))
			Expect(err).NotTo(HaveOccurred())
			Expect(taken).To(BeEmpty())
			Expect(requests.takeovers).To(HaveLen(sent))
			Expect(liveWorkload(name).ResourceVersion).To(Equal(after.ResourceVersion))
		})

		for _, holder := range []string{kubectlEdit, labels.ManagedByCLI} {
			It("goes under force too, and the Deployment keeps its UID: "+holder, func() {
				name := "tb-force-" + holder
				install(webWorkload(name, 80))
				changePortBy(holder, webWorkload(name, 80), 8080)
				before := liveWorkload(name)

				taken, err := applying{client: requests, force: true}.run(webWorkload(name, 9090))

				Expect(err).NotTo(HaveOccurred())
				Expect(portsOf(name)).To(ConsistOf("http=9090"))
				Expect(liveWorkload(name).UID).To(Equal(before.UID), "the Deployment must not be created again")
				Expect(taken).To(HaveLen(1))
			})
		}
	})

	It("costs no request and takes nothing when the API server accepts every object", func() {
		const name = "tb-accepted"
		cm := newUnstructuredConfigMap(name, map[string]string{"key": "old"})
		install(webWorkload(name, 80), cm)
		changeBy("kubectl-set", webWorkload(name, 80), `[
			{"op":"replace","path":"/spec/template/spec/containers/0/image","value":"nginx:2"},
			{"op":"add","path":"/spec/template/spec/containers/0/ports/-","value":{"name":"metrics","containerPort":9100}}]`)
		objects := []*unstructured.Unstructured{
			webWorkload(name, 9090), newUnstructuredConfigMap(name, map[string]string{"key": "new"}),
		}

		plan, err := apply.Preflight(ctx, requests, requests, apply.PreflightInput{Resources: objects, Render: objects})
		Expect(err).NotTo(HaveOccurred())
		Expect(plan.Settled()).To(Equal(objects))
		taken, err := plan.TakeBack(ctx, requests, requests)

		Expect(err).NotTo(HaveOccurred())
		Expect(taken).To(BeEmpty())
		Expect(requests.reads).To(Equal(2), "one read for each object")
		Expect(requests.dryRuns).To(Equal(2), "one dry run for each object")
		Expect(requests.takeovers).To(BeEmpty())
		Expect(requests.writes).To(BeZero())
	})

	It("is open in the plan until it is taken: it is not settled, and Run refuses the plan", func() {
		const name = "tb-open"
		install(webWorkload(name, 80))
		changePortBy(kubectlEdit, webWorkload(name, 80), 8080)
		before := liveWorkload(name)
		cm := newUnstructuredConfigMap(name, map[string]string{"key": "new"})
		DeferCleanup(removeConfigMap, name)
		objects := []*unstructured.Unstructured{webWorkload(name, 9090), cm}

		plan, err := apply.Preflight(ctx, requests, requests, apply.PreflightInput{Resources: objects, Render: objects})
		Expect(err).NotTo(HaveOccurred(), "an object that can be repaired is no refusal")
		Expect(plan.Settled()).To(Equal([]*unstructured.Unstructured{cm}))
		rm := apply.NewResourceManager(requests, "opm-controller")
		_, _, err = plan.Run(ctx, requests, requests, rm, apply.ApplyOptions{})

		Expect(err).To(HaveOccurred())
		expectUntouched(before)
		expectNoConfigMap(name)
	})

	Describe("is left alone when the apply stops", func() {
		// edited is a Deployment whose port could be taken over.
		edited := func(name string) *appsv1.Deployment {
			GinkgoHelper()
			install(webWorkload(name, 80))
			changePortBy(kubectlEdit, webWorkload(name, 80), 8080)
			return liveWorkload(name)
		}

		It("over a mistake in another object, and both are named", func() {
			const name = "tb-mistake"
			before := edited(name)

			taken, err := applying{client: requests}.run(webWorkload(name, 9090),
				webService(name, 99999, 0), newUnstructuredConfigMap(name, map[string]string{"key": "new"}))

			Expect(errors.As(err, new(*apply.RefusedError))).To(BeTrue(), "error: %v", err)
			Expect(err.Error()).To(ContainSubstring("Service default/" + name))
			Expect(err.Error()).To(ContainSubstring("Deployment default/" + name))
			Expect(taken).To(BeEmpty())
			expectUntouched(before)
			expectNoConfigMap(name)
		})

		It("over another object that gets no answer, which is named", func() {
			const name = "tb-unanswered"
			before := edited(name)
			requests.answer = func(obj client.Object) error {
				if obj.GetObjectKind().GroupVersionKind().Kind == serviceKind {
					return apierrors.NewInternalError(errors.New("the store is away"))
				}
				return nil
			}

			taken, err := applying{client: requests}.run(webWorkload(name, 9090), webService(name, 80, 0))

			Expect(err).To(MatchError(ContainSubstring("the store is away")))
			Expect(err.Error()).To(ContainSubstring("Service default/" + name))
			Expect(taken).To(BeEmpty())
			expectUntouched(before)
		})

		It("over a mistake of the render in the same object", func() {
			const name = "tb-own-mistake"
			before := edited(name)

			taken, err := applying{client: requests}.run(workload(name, `{"containers":[{"name":"web","image":"nginx:1",
				"ports":[{"name":"http","containerPort":9090},{"name":"http","containerPort":9091}]}]}`))

			Expect(errors.As(err, new(*apply.RefusedError))).To(BeTrue(), "error: %v", err)
			Expect(err.Error()).To(ContainSubstring("Duplicate value"))
			Expect(taken).To(BeEmpty())
			expectUntouched(before)
		})

		It("over a missing right for another object", func() {
			const name = "tb-right"
			before := edited(name)
			tenant := tenantWithoutServices(name)

			taken, err := applying{client: tenant}.run(webWorkload(name, 9090), webService(name, 80, 0))

			Expect(err).To(MatchError(ContainSubstring(`cannot patch resource "services"`)))
			Expect(err.Error()).To(ContainSubstring("Service default/" + name))
			Expect(taken).To(BeEmpty())
			expectUntouched(before)
		})

		It("over a policy that denies a new object of an app that brings roles", func() {
			const name = "tb-policy"
			before := edited(name)
			requests.answer = func(obj client.Object) error {
				if obj.GetObjectKind().GroupVersionKind().Kind != serviceKind {
					return nil
				}
				return apierrors.NewForbidden(schema.GroupResource{Resource: "services"}, name,
					errors.New("ValidatingAdmissionPolicy 'no-services' with binding 'all' denied request: not here"))
			}
			role := objectFrom(`{"apiVersion":"rbac.authorization.k8s.io/v1","kind":"Role",
				"metadata":{"name":%q,"namespace":"default"},"rules":[]}`, name)

			taken, err := applying{client: requests}.run(webWorkload(name, 9090), webService(name, 80, 0), role)

			Expect(errors.As(err, new(*apply.RefusedError))).To(BeTrue(), "error: %v", err)
			Expect(err.Error()).To(ContainSubstring("not here"))
			Expect(err.Error()).To(ContainSubstring("Deployment default/" + name))
			Expect(taken).To(BeEmpty())
			expectUntouched(before)
		})

		It("over a Service that another program holds, in an app that brings a webhook", func() {
			const name = "tb-webhook-held"
			install(webService(name, 80, 30187))
			changePortBy(otherProgram, webService(name, 80, 30187), 8081)
			before := edited(name)
			webhook := objectFrom(`{"apiVersion":"admissionregistration.k8s.io/v1","kind":"ValidatingWebhookConfiguration",
				"metadata":{"name":"tb-webhook-held"}}`)

			taken, err := applying{client: requests, besides: []*unstructured.Unstructured{webhook}}.run(
				webWorkload(name, 9090), webService(name, 9090, 30187))

			Expect(errors.As(err, new(*apply.RefusedError))).To(BeTrue(), "error: %v", err)
			Expect(err.Error()).To(ContainSubstring("(some-ui holds " + servicePortField(8081)))
			Expect(taken).To(BeEmpty())
			expectUntouched(before)
		})
	})

	Describe("that another program holds", func() {
		for _, force := range []bool{false, true} {
			It(fmt.Sprintf("refuses a Service with a fixed node port and names the program, force %t", force), func() {
				name, nodePort := "tb-ui-nodeport", 30183
				if force {
					name, nodePort = "tb-ui-nodeport-force", 30184
				}
				install(webService(name, 80, nodePort))
				changePortBy(otherProgram, webService(name, 80, nodePort), 8080)
				before := liveService(name)

				taken, err := applying{client: requests, force: force}.run(webService(name, 9090, nodePort))

				Expect(errors.As(err, new(*apply.RefusedError))).To(BeTrue(), "a refusal and no missing answer: %v", err)
				Expect(err.Error()).To(ContainSubstring(
					"(some-ui holds " + servicePortField(8080) + ", which the module does not have)"))
				Expect(taken).To(BeEmpty())
				Expect(liveService(name).ResourceVersion).To(Equal(before.ResourceVersion))
			})
		}

		It("refuses the port of a Deployment and names the program and the field", func() {
			const name = "tb-ui"
			install(webWorkload(name, 80))
			changePortBy(otherProgram, webWorkload(name, 80), 8080)
			before := liveWorkload(name)

			taken, err := applying{client: requests}.run(webWorkload(name, 9090),
				newUnstructuredConfigMap(name, map[string]string{"key": "new"}))

			Expect(errors.As(err, new(*apply.RefusedError))).To(BeTrue(), "error: %v", err)
			Expect(err.Error()).To(ContainSubstring("Deployment default/" + name))
			Expect(err.Error()).To(ContainSubstring(
				"(some-ui holds " + containerPortField(8080) + ", which the module does not have)"))
			Expect(taken).To(BeEmpty())
			expectUntouched(before)
			expectNoConfigMap(name)
		})

		Describe("only in a detail of the port that kubectl changed", func() {
			// detailed is a Deployment whose port 80 kubectl changed to 8080, and
			// on which another program then set a host port.
			detailed := func(name string) *appsv1.Deployment {
				GinkgoHelper()
				install(webWorkload(name, 80))
				changePortBy(kubectlEdit, webWorkload(name, 80), 8080)
				changeBy(otherProgram, webWorkload(name, 80),
					`[{"op":"add","path":"/spec/template/spec/containers/0/ports/0/hostPort","value":30080}]`)
				return liveWorkload(name)
			}
			held := "(some-ui holds " + containerPortField(8080)

			It("refuses the apply, names the program and takes nothing, until kubectl changes the port again", func() {
				const name = "tb-ui-detail"
				before := detailed(name)

				taken, err := applying{client: requests}.run(webWorkload(name, 9090))

				Expect(errors.As(err, new(*apply.RefusedError))).To(BeTrue(), "error: %v", err)
				Expect(err.Error()).To(ContainSubstring(held))
				Expect(taken).To(BeEmpty())
				expectUntouched(before)

				By("the way out that the page names")
				changePortBy(kubectlEdit, webWorkload(name, 80), 8081)
				_, err = applying{client: k8sClient}.run(webWorkload(name, 9090))
				Expect(err).NotTo(HaveOccurred())
				Expect(portsOf(name)).To(ConsistOf("http=9090"))
			})

			It("deletes the Deployment under force and creates it again, and takes nothing", func() {
				const name = "tb-ui-detail-force"
				before := detailed(name)

				taken, err := applying{client: requests, force: true}.run(webWorkload(name, 9090))

				Expect(err).NotTo(HaveOccurred())
				Expect(taken).To(BeEmpty())
				Expect(requests.takeovers).To(BeEmpty())
				Expect(liveWorkload(name).UID).NotTo(Equal(before.UID))
				Expect(portsOf(name)).To(ConsistOf("http=9090"))
			})
		})

		It("is no reason to spare the Deployment under force: it is deleted and created again", func() {
			const name = "tb-ui-force"
			install(webWorkload(name, 80))
			changePortBy(otherProgram, webWorkload(name, 80), 8080)
			before := liveWorkload(name)

			taken, err := applying{client: requests, force: true}.run(webWorkload(name, 9090))

			Expect(err).NotTo(HaveOccurred())
			Expect(taken).To(BeEmpty())
			Expect(requests.takeovers).To(BeEmpty())
			Expect(portsOf(name)).To(ConsistOf("http=9090"))
			Expect(liveWorkload(name).UID).NotTo(Equal(before.UID))
		})
	})

	Describe("while somebody else writes the object", func() {
		annotate := func(obj client.Object, value int) {
			GinkgoHelper()
			live := liveWorkload(obj.GetName())
			Expect(k8sClient.Patch(ctx, live, client.RawPatch(types.MergePatchType,
				fmt.Appendf(nil, `{"metadata":{"annotations":{"example.com/seen":"%d"}}}`, value)),
				client.FieldOwner("some-operator"))).To(Succeed())
		}

		It("is judged again after one conflict, and taken", func() {
			const name = "tb-conflict"
			install(webWorkload(name, 80))
			changePortBy(kubectlEdit, webWorkload(name, 80), 8080)
			requests.beforeTakeover = func(obj client.Object) {
				if len(requests.takeovers) == 1 {
					annotate(obj, 1)
				}
			}

			taken, err := applying{client: requests}.run(webWorkload(name, 9090))

			Expect(err).NotTo(HaveOccurred())
			Expect(requests.takeovers).To(HaveLen(2))
			Expect(portsOf(name)).To(ConsistOf("http=9090"))
			Expect(liveWorkload(name).Annotations).To(HaveKeyWithValue("example.com/seen", "1"))
			Expect(takenFields(taken)).To(ConsistOf(
				"Deployment default/" + name + ": " + containerPortField(8080) + " from " + kubectlEdit))
		})

		It("is given up after the third conflict, as an apply without an answer", func() {
			const name = "tb-conflicts"
			install(webWorkload(name, 80))
			changePortBy(kubectlEdit, webWorkload(name, 80), 8080)
			requests.beforeTakeover = func(obj client.Object) { annotate(obj, len(requests.takeovers)) }

			taken, err := applying{client: requests}.run(webWorkload(name, 9090),
				newUnstructuredConfigMap(name, map[string]string{"key": "new"}))

			Expect(errors.As(err, new(*apply.UnansweredError))).To(BeTrue(), "error: %v", err)
			Expect(err.Error()).To(ContainSubstring("Deployment default/" + name))
			Expect(requests.takeovers).To(HaveLen(3))
			Expect(requests.writes).To(BeZero())
			Expect(taken).To(BeEmpty())
			Expect(portsOf(name)).To(ConsistOf("http=8080"))
			expectNoConfigMap(name)
		})

		It("is taken again when kubectl changed it right after the takeover", func() {
			const name = "tb-again"
			install(webWorkload(name, 80))
			changePortBy(kubectlEdit, webWorkload(name, 80), 8080)
			requests.afterTakeover = func(client.Object) {
				if len(requests.takeovers) == 1 {
					changePortBy(kubectlEdit, webWorkload(name, 80), 8081)
				}
			}

			taken, err := applying{client: requests}.run(webWorkload(name, 9090))

			Expect(err).NotTo(HaveOccurred())
			Expect(requests.takeovers).To(HaveLen(2))
			Expect(portsOf(name)).To(ConsistOf("http=9090"))
			Expect(takenFields(taken)).To(ConsistOf(
				"Deployment default/"+name+": "+containerPortField(8080)+" from "+kubectlEdit,
				"Deployment default/"+name+": "+containerPortField(8081)+" from "+kubectlEdit))
		})

		It("is given up when kubectl changes it after each of three takeovers, and names what was taken", func() {
			const name = "tb-again-ever"
			install(webWorkload(name, 80))
			changePortBy(kubectlEdit, webWorkload(name, 80), 8080)
			requests.afterTakeover = func(client.Object) {
				changePortBy(kubectlEdit, webWorkload(name, 80), 8080+len(requests.takeovers))
			}

			taken, err := applying{client: requests}.run(webWorkload(name, 9090))

			Expect(errors.As(err, new(*apply.UnansweredError))).To(BeTrue(), "error: %v", err)
			Expect(requests.takeovers).To(HaveLen(3))
			Expect(requests.writes).To(BeZero())
			Expect(takenFields(taken)).To(ContainElement(ContainSubstring(containerPortField(8080))))
			Expect(portsOf(name)).To(ConsistOf("http=8083"))
		})
	})

	for _, force := range []bool{false, true} {
		It(fmt.Sprintf("stops the apply when the object is refused otherwise after the takeover, force %t", force), func() {
			name := fmt.Sprintf("tb-refused-after-%t", force)
			install(webWorkload(name, 80))
			changePortBy(kubectlEdit, webWorkload(name, 80), 8080)
			before := liveWorkload(name)
			requests.answer = refuseAfterTakeover(func() bool { return len(requests.takeovers) > 0 })

			taken, err := applying{client: requests, force: force}.run(webWorkload(name, 9090),
				newUnstructuredConfigMap(name, map[string]string{"key": "new"}))

			Expect(errors.As(err, new(*apply.RefusedError))).To(BeTrue(), "error: %v", err)
			Expect(err.Error()).To(ContainSubstring("the policy says no"))
			Expect(takenFields(taken)).To(ConsistOf(
				"Deployment default/"+name+": "+containerPortField(8080)+" from "+kubectlEdit),
				"what was taken is returned with the error")
			Expect(requests.writes).To(BeZero())
			after := liveWorkload(name)
			Expect(after.UID).To(Equal(before.UID))
			Expect(after.Generation).To(Equal(before.Generation), "no value of the object changed")
			Expect(after.Spec).To(Equal(before.Spec))
			expectNoConfigMap(name)
		})
	}

	for _, force := range []bool{false, true} {
		It(fmt.Sprintf("goes when the render grants the right that another object lacks, force %t", force), func() {
			name := fmt.Sprintf("tb-grant-%t", force)
			install(webWorkload(name, 80))
			tenant := tenantWithoutServices(name)
			changePortBy(kubectlEdit, webWorkload(name, 80), 8080)
			before := liveWorkload(name)
			at := metav1.ObjectMeta{Name: name}
			// It may write ClusterRoles, also one that grants what it lacks.
			for _, obj := range []client.Object{
				&rbacv1.ClusterRole{ObjectMeta: at, Rules: []rbacv1.PolicyRule{
					{APIGroups: []string{rbacv1.GroupName}, Resources: []string{"clusterroles"}, Verbs: []string{"*"}},
				}},
				&rbacv1.ClusterRoleBinding{
					ObjectMeta: at,
					RoleRef:    rbacv1.RoleRef{APIGroup: rbacv1.GroupName, Kind: "ClusterRole", Name: name},
					Subjects:   []rbacv1.Subject{{Kind: rbacv1.ServiceAccountKind, Name: name, Namespace: "default"}},
				},
			} {
				Expect(k8sClient.Create(ctx, obj)).To(Succeed())
				DeferCleanup(func() { Expect(client.IgnoreNotFound(k8sClient.Delete(ctx, obj))).To(Succeed()) })
			}
			clusterRoles := &rbacv1.ClusterRole{ObjectMeta: at}
			Eventually(func() error {
				return tenant.Get(ctx, client.ObjectKeyFromObject(clusterRoles), clusterRoles)
			}).WithTimeout(10 * time.Second).WithPolling(50 * time.Millisecond).Should(Succeed())
			grant := objectFrom(`{"apiVersion":"rbac.authorization.k8s.io/v1","kind":"ClusterRole",
				"metadata":{"name":%q},"rules":[
				{"apiGroups":["rbac.authorization.k8s.io"],"resources":["clusterroles"],"verbs":["*"]},
				{"apiGroups":[""],"resources":["services"],"verbs":["*"]}]}`, name)

			By("the first try writes the ClusterRole, a later one has the right")
			taken, err := applying{client: tenant, force: force}.run(webWorkload(name, 9090), grant, webService(name, 80, 0))
			Expect(takenFields(taken)).To(ConsistOf(
				"Deployment default/" + name + ": " + containerPortField(8080) + " from " + kubectlEdit))
			if err != nil {
				Expect(err).To(MatchError(ContainSubstring(`resource "services"`)))
				Eventually(func() error {
					_, err := applying{client: tenant, force: force}.run(webWorkload(name, 9090), grant, webService(name, 80, 0))
					return err
				}).WithTimeout(20 * time.Second).WithPolling(500 * time.Millisecond).Should(Succeed())
			}

			Expect(portsOf(name)).To(ConsistOf("http=9090"))
			Expect(liveWorkload(name).UID).To(Equal(before.UID))
			Expect(liveService(name).Spec.Ports).To(HaveLen(1))
		})
	}

	It("stops the apply when a policy denies the object after the takeover, also in a render that holds a Role", func() {
		const name = "tb-denied-after"
		install(webWorkload(name, 80))
		changePortBy(kubectlEdit, webWorkload(name, 80), 8080)
		requests.answer = func(obj client.Object) error {
			if obj.GetObjectKind().GroupVersionKind().Kind != "Deployment" || len(requests.takeovers) == 0 {
				return nil
			}
			return apierrors.NewForbidden(schema.GroupResource{Group: "apps", Resource: "deployments"}, name,
				errors.New("the policy says no"))
		}
		role := objectFrom(`{"apiVersion":"rbac.authorization.k8s.io/v1","kind":"Role",
			"metadata":{"name":%q,"namespace":"default"},"rules":[]}`, name)

		taken, err := applying{client: requests}.run(webWorkload(name, 9090), role)

		Expect(errors.As(err, new(*apply.RefusedError))).To(BeTrue(), "error: %v", err)
		Expect(err.Error()).To(ContainSubstring("the policy says no"))
		Expect(taken).To(HaveLen(1))
		Expect(requests.writes).To(BeZero())
	})

	Describe("when the answer to the takeover is lost", func() {
		// lossy stores each takeover, runs then and answers with answer. After
		// that it reads nothing more when blind is true.
		lossy := func(answer error, blind bool, then func()) client.Client {
			GinkgoHelper()
			inner, err := client.NewWithWatch(cfg, client.Options{})
			Expect(err).NotTo(HaveOccurred())
			lost := false
			return interceptor.NewClient(inner, interceptor.Funcs{
				Patch: func(
					ctx context.Context, c client.WithWatch, obj client.Object, p client.Patch, opts ...client.PatchOption,
				) error {
					if err := c.Patch(ctx, obj, p, opts...); err != nil || !isTakeover(obj, p) {
						return err
					}
					lost = true
					then()
					return answer
				},
				Get: func(
					ctx context.Context, c client.WithWatch, key client.ObjectKey, obj client.Object, opts ...client.GetOption,
				) error {
					if lost && blind {
						return errors.New("client connection lost")
					}
					return c.Get(ctx, key, obj, opts...)
				},
			})
		}

		for i, answer := range []error{
			errors.New("client connection lost"),
			apierrors.NewInternalError(errors.New("the store is away")),
			// What a client gets that sends the request a second time.
			apierrors.NewConflict(schema.GroupResource{Group: "apps", Resource: "deployments"}, "x", errors.New("modified")),
		} {
			It("goes on when the object says that it was stored, and tells what went: "+answer.Error(), func() {
				name := fmt.Sprintf("tb-lost-%d", i)
				install(webWorkload(name, 80))
				changePortBy(kubectlEdit, webWorkload(name, 80), 8080)

				taken, err := applying{client: lossy(answer, false, func() {})}.run(webWorkload(name, 9090))

				Expect(err).NotTo(HaveOccurred())
				Expect(takenFields(taken)).To(ConsistOf(
					"Deployment default/" + name + ": " + containerPortField(8080) + " from " + kubectlEdit))
				Expect(portsOf(name)).To(ConsistOf("http=9090"))
			})
		}

		DescribeTable("tells what went also when kubectl changed something else in between", func(manager string) {
			name := "tb-lost-image-" + manager
			install(webWorkload(name, 80))
			changePortBy(kubectlEdit, webWorkload(name, 80), 8080)
			conflict := apierrors.NewConflict(schema.GroupResource{Group: "apps", Resource: "deployments"}, name,
				errors.New("modified"))

			taken, err := applying{client: lossy(conflict, false, func() {
				changeBy(manager, webWorkload(name, 80),
					`[{"op":"replace","path":"/spec/template/spec/containers/0/image","value":"nginx:2"}]`)
			})}.run(webWorkload(name, 9090))

			Expect(err).NotTo(HaveOccurred())
			Expect(takenFields(taken)).To(ConsistOf(
				"Deployment default/" + name + ": " + containerPortField(8080) + " from " + kubectlEdit))
			Expect(portsOf(name)).To(ConsistOf("http=9090"))
		},
			Entry("by another command", "kubectl-set"),
			Entry("by the command that changed the port", kubectlEdit),
		)

		Describe("and the controller shares the port with kubectl", func() {
			tcp := func(name string, port int) *unstructured.Unstructured {
				return workload(name, fmt.Sprintf(`{"containers":[{"name":"web","image":"nginx:1",
					"ports":[{"name":"http","containerPort":%d,"protocol":"TCP"}]}]}`, port))
			}
			// share has kubectl change the port to 8080, and the module follow
			// with another change, because an apply that changes nothing is not sent.
			share := func(name string) {
				GinkgoHelper()
				install(tcp(name, 80))
				changePortBy(kubectlEdit, tcp(name, 80), 8080)
				_, err := applying{client: k8sClient}.run(workload(name, `{"containers":[{"name":"web","image":"nginx:2",
					"ports":[{"name":"http","containerPort":8080,"protocol":"TCP"}]}]}`))
				Expect(err).NotTo(HaveOccurred())
				Expect(managersOf(liveWorkload(name))).To(ContainElement(kubectlEdit))
			}

			It("tells what went when it was stored", func() {
				const name = "tb-lost-shared"
				share(name)
				conflict := apierrors.NewConflict(schema.GroupResource{Group: "apps", Resource: "deployments"}, name,
					errors.New("modified"))

				taken, err := applying{client: lossy(conflict, false, func() {})}.run(tcp(name, 9090))

				Expect(err).NotTo(HaveOccurred())
				Expect(takenFields(taken)).To(ConsistOf(
					"Deployment default/" + name + ": " + containerPortField(8080) + " from " + kubectlEdit))
				Expect(portsOf(name)).To(ConsistOf("http=9090"))
			})

			It("sends the takeover again when another write was the reason for the conflict", func() {
				const name = "tb-conflict-shared"
				share(name)
				requests.beforeTakeover = func(client.Object) {
					if len(requests.takeovers) == 1 {
						changeBy("some-operator", tcp(name, 0),
							`[{"op":"add","path":"/metadata/annotations","value":{"example.com/seen":"1"}}]`)
					}
				}

				taken, err := applying{client: requests}.run(tcp(name, 9090))

				Expect(err).NotTo(HaveOccurred())
				Expect(requests.takeovers).To(HaveLen(2), "the first one was not stored")
				Expect(takenFields(taken)).To(ConsistOf(
					"Deployment default/" + name + ": " + containerPortField(8080) + " from " + kubectlEdit))
				Expect(managersOf(liveWorkload(name))).NotTo(ContainElement(kubectlEdit))
			})
		})

		It("is named by the error when the object cannot be read either", func() {
			const name = "tb-lost-blind"
			install(webWorkload(name, 80))
			changePortBy(kubectlEdit, webWorkload(name, 80), 8080)

			_, err := applying{client: lossy(errors.New("client connection lost"), true, func() {})}.run(webWorkload(name, 9090))

			Expect(errors.As(err, new(*apply.UnansweredError))).To(BeTrue(), "error: %v", err)
			Expect(err.Error()).To(ContainSubstring("Deployment default/" + name))
			Expect(err.Error()).To(ContainSubstring(containerPortField(8080) + " from " + kubectlEdit))

			By("the next try goes through")
			_, err = applying{client: k8sClient}.run(webWorkload(name, 9090))
			Expect(err).NotTo(HaveOccurred())
			Expect(portsOf(name)).To(ConsistOf("http=9090"))
		})
	})

	It("fails only its Service when another program holds it in a render that brings a webhook", func() {
		const name = "tb-ui-webhook"
		install(webWorkload(name, 80), webService(name, 80, 30185))
		changePortBy(otherProgram, webService(name, 80, 30185), 8081)
		webhook := objectFrom(`{"apiVersion":"admissionregistration.k8s.io/v1","kind":"ValidatingWebhookConfiguration",
			"metadata":{"name":"tb-ui-webhook"}}`)

		_, err := applying{client: k8sClient, besides: []*unstructured.Unstructured{webhook}}.run(
			webWorkload(name, 9090), webService(name, 9090, 30185))

		Expect(err).To(MatchError(ContainSubstring("(some-ui holds " + servicePortField(8081))))
		Expect(portsOf(name)).To(ConsistOf("http=9090"), "the rest of the app is applied")
		Expect(servicePortsOf(name)).To(ConsistOf("http=8081"))
	})

	It("is taken to the end when the controller stops, logged, and no other is begun", func() {
		names := []string{"tb-stop-a", "tb-stop-b"}
		next := make([]*unstructured.Unstructured, 0, len(names))
		before := map[string]*appsv1.Deployment{}
		for _, name := range names {
			install(webWorkload(name, 80))
			changePortBy(kubectlEdit, webWorkload(name, 80), 8080)
			before[name] = liveWorkload(name)
			next = append(next, webWorkload(name, 9090))
		}
		var log bytes.Buffer
		stopping, stop := context.WithCancel(logf.IntoContext(ctx, zap.New(zap.WriteTo(&log))))
		defer stop()
		requests.beforeTakeover = func(client.Object) { stop() }

		taken, err := applying{ctx: stopping, client: requests}.run(next...)

		Expect(err).To(HaveOccurred())
		Expect(requests.takeovers).To(HaveLen(1), "no other takeover is begun")
		first := requests.takeovers[0]
		second := names[1-slices.Index(names, first)]
		Expect(takenFields(taken)).To(ConsistOf(
			"Deployment default/" + first + ": " + containerPortField(8080) + " from " + kubectlEdit))
		Expect(managersOf(liveWorkload(first))).NotTo(ContainElement(kubectlEdit), "the takeover in hand is finished")
		Expect(log.String()).To(ContainSubstring(first))
		Expect(log.String()).To(ContainSubstring(kubectlEdit))
		Expect(log.String()).To(ContainSubstring("containerPort=8080"))
		Expect(liveWorkload(second).ManagedFields).To(Equal(before[second].ManagedFields))
		Expect(requests.writes).To(BeZero())

		By("the next try goes well")
		_, err = applying{client: k8sClient}.run(next...)
		Expect(err).NotTo(HaveOccurred())
		for _, name := range names {
			Expect(portsOf(name)).To(ConsistOf("http=9090"))
		}
	})
})

// refuseAfterTakeover answers each dry run of a Deployment with a refusal that
// no takeover answers, once taken says that a takeover was sent.
func refuseAfterTakeover(taken func() bool) func(client.Object) error {
	return func(obj client.Object) error {
		if !taken() || obj.GetObjectKind().GroupVersionKind().Kind != deploymentKind {
			return nil
		}
		return apierrors.NewInvalid(schema.GroupKind{Group: "apps", Kind: deploymentKind}, obj.GetName(), field.ErrorList{
			field.Invalid(field.NewPath("spec", "minReadySeconds"), 0, "the policy says no"),
		})
	}
}

func managersOf(obj client.Object) []string {
	managed := obj.GetManagedFields()
	out := make([]string, 0, len(managed))
	for _, m := range managed {
		out = append(out, m.Manager)
	}
	return out
}

// tenantWithoutServices returns a client that acts as a ServiceAccount which
// may do everything on Deployments, ConfigMaps and Roles and only read
// Services.
func tenantWithoutServices(name string) client.Client {
	GinkgoHelper()
	at := metav1.ObjectMeta{Name: name, Namespace: "default"}
	all := []string{"get", "list", "watch", "create", "update", "patch", "delete"}
	for _, obj := range []client.Object{
		&corev1.ServiceAccount{ObjectMeta: at},
		&rbacv1.Role{ObjectMeta: at, Rules: []rbacv1.PolicyRule{
			{APIGroups: []string{"apps"}, Resources: []string{"deployments"}, Verbs: all},
			{APIGroups: []string{""}, Resources: []string{"configmaps"}, Verbs: all},
			{APIGroups: []string{rbacv1.GroupName}, Resources: []string{"roles"}, Verbs: all},
			{APIGroups: []string{""}, Resources: []string{"services"}, Verbs: []string{"get"}},
		}},
		&rbacv1.RoleBinding{
			ObjectMeta: at,
			RoleRef:    rbacv1.RoleRef{APIGroup: rbacv1.GroupName, Kind: "Role", Name: name},
			Subjects:   []rbacv1.Subject{{Kind: rbacv1.ServiceAccountKind, Name: name, Namespace: "default"}},
		},
	} {
		Expect(k8sClient.Create(ctx, obj)).To(Succeed())
		DeferCleanup(func() { Expect(client.IgnoreNotFound(k8sClient.Delete(ctx, obj))).To(Succeed()) })
	}
	tenant, err := apply.NewImpersonatedClient(ctx, cfg, k8sClient, k8sClient.Scheme(), "default", name)
	Expect(err).NotTo(HaveOccurred())
	// The authorizer sees a new binding a moment after the write.
	Eventually(func() error {
		return tenant.Get(ctx, types.NamespacedName{Namespace: "default", Name: name}, &appsv1.Deployment{})
	}, 10*time.Second, 50*time.Millisecond).Should(Succeed())
	return tenant
}
