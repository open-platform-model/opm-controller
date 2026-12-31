package reconcile_test

import (
	"bytes"
	"context"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	apimeta "k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/apimachinery/pkg/util/validation/field"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	"github.com/open-platform-model/library/opm/k8s/labels"
	"github.com/open-platform-model/library/opm/kernel"

	releasesv1alpha1 "github.com/open-platform-model/opm-controller/api/v1alpha1"
	"github.com/open-platform-model/opm-controller/internal/apply"
	opmreconcile "github.com/open-platform-model/opm-controller/internal/reconcile"
	"github.com/open-platform-model/opm-controller/internal/render"
	opmsource "github.com/open-platform-model/opm-controller/internal/source"
	"github.com/open-platform-model/opm-controller/internal/status"
)

const (
	takeBackSource = "takeback-src"
	kubectlEdit    = "kubectl-edit"
)

// ownedObject compiles an object of the instance with identity A. body is the
// rest of the object, in CUE.
func ownedObject(apiVersion, kind, name, body string) *kernel.Compiled {
	return cueResource(fmt.Sprintf(`{
	apiVersion: %q
	kind:       %q
	metadata: {
		name: %q, namespace: %q
		labels: {%q: %q, %q: %q, %q: "own"}
	}
	%s
}`, apiVersion, kind, name, namespace, labels.ManagedBy, labels.ManagedByController,
		labels.ModuleInstanceUUID, identityA, labels.ModuleInstanceName, body))
}

// portedDeployment has one container web with the port http.
func portedDeployment(name string, port int) *kernel.Compiled {
	return ownedObject("apps/v1", "Deployment", name, fmt.Sprintf(`spec: {
		selector: matchLabels: app: %[1]q
		template: {
			metadata: labels: app: %[1]q
			spec: containers: [{name: "web", image: "nginx:1", ports: [{name: "http", containerPort: %[2]d}]}]
		}
	}`, name, port))
}

func portedService(name string, port int) *kernel.Compiled {
	return ownedObject("v1", "Service", name, fmt.Sprintf(
		`spec: {selector: app: "shop", ports: [{name: "http", port: %d}]}`, port))
}

func rendered(objects ...*kernel.Compiled) *render.RenderResult {
	return &render.RenderResult{Resources: objects}
}

// editPort changes the first port of a Deployment or a Service to 8080 the way
// kubectl edit does.
func editPort(obj client.Object) {
	GinkgoHelper()
	path := "/spec/template/spec/containers/0/ports/0/containerPort"
	if _, ok := obj.(*corev1.Service); ok {
		path = "/spec/ports/0/port"
	}
	Expect(k8sClient.Patch(ctx, obj, client.RawPatch(types.JSONPatchType,
		fmt.Appendf(nil, `[{"op":"replace","path":%q,"value":8080}]`, path)),
		client.FieldOwner(kubectlEdit))).To(Succeed())
}

func deploymentNamed(name string) *appsv1.Deployment {
	GinkgoHelper()
	var live appsv1.Deployment
	Expect(k8sClient.Get(ctx, types.NamespacedName{Name: name, Namespace: namespace}, &live)).To(Succeed())
	return &live
}

func serviceNamed(name string) *corev1.Service {
	GinkgoHelper()
	var live corev1.Service
	Expect(k8sClient.Get(ctx, types.NamespacedName{Name: name, Namespace: namespace}, &live)).To(Succeed())
	return &live
}

func portOfDeployment(name string) int32 {
	GinkgoHelper()
	ports := deploymentNamed(name).Spec.Template.Spec.Containers[0].Ports
	Expect(ports).To(HaveLen(1))
	return ports[0].ContainerPort
}

// takenText is what the event says about one port of a Deployment that
// kubectl edit had changed to 8080.
func takenText(name string) string {
	return `Deployment ` + namespace + `/` + name +
		`: .spec.template.spec.containers[name="web"].ports[containerPort=8080,protocol="TCP"] from ` + kubectlEdit
}

// takeBackSubject is an object of one of the two kinds that apply an app.
type takeBackSubject struct {
	reconcile func(*render.RenderResult)
	// state returns the conditions and status.applyStartedAt.
	state func() ([]metav1.Condition, *metav1.Time)
	force func()
}

func (s takeBackSubject) ready() *metav1.Condition {
	GinkgoHelper()
	conditions, _ := s.state()
	ready := apimeta.FindStatusCondition(conditions, status.ReadyCondition)
	Expect(ready).NotTo(BeNil())
	return ready
}

func (s takeBackSubject) expectReady() {
	GinkgoHelper()
	ready := s.ready()
	Expect(ready.Status).To(Equal(metav1.ConditionTrue), "reason=%s message=%s", ready.Reason, ready.Message)
}

// refuseAfterTakeover is a client whose dry runs of a Deployment are refused
// for a reason that no takeover answers, once a takeover was sent.
func refuseAfterTakeover() client.WithWatch {
	GinkgoHelper()
	inner, err := client.NewWithWatch(cfg, client.Options{Scheme: k8sClient.Scheme()})
	Expect(err).NotTo(HaveOccurred())
	var taken atomic.Bool
	return interceptor.NewClient(inner, interceptor.Funcs{Patch: func(
		ctx context.Context, c client.WithWatch, obj client.Object, p client.Patch, opts ...client.PatchOption,
	) error {
		if p.Type() != types.ApplyPatchType {
			data, err := p.Data(obj)
			if err != nil {
				return err
			}
			err = c.Patch(ctx, obj, p, opts...)
			if err == nil && obj.GetObjectKind().GroupVersionKind().Kind == "Deployment" &&
				bytes.Contains(data, []byte(`"managedFields"`)) {
				taken.Store(true)
			}
			return err
		}
		if taken.Load() && obj.GetObjectKind().GroupVersionKind().Kind == "Deployment" {
			return apierrors.NewInvalid(schema.GroupKind{Group: "apps", Kind: "Deployment"}, obj.GetName(), field.ErrorList{
				field.Invalid(field.NewPath("spec", "minReadySeconds"), 0, "the policy says no"),
			})
		}
		return c.Patch(ctx, obj, p, opts...)
	}})
}

func takeBackInstance(name string, c client.WithWatch, rec *actionRecorder) takeBackSubject {
	GinkgoHelper()
	params := &opmreconcile.ModuleInstanceParams{
		Client: c, APIReader: c, ResourceManager: apply.NewResourceManager(c, "opm-controller"),
		EventRecorder: rec, Renderer: &stubRenderer{},
	}
	createModuleInstance(name)
	nn := types.NamespacedName{Name: name, Namespace: namespace}
	DeferCleanup(func() { removeInstance(nn) })
	ensureFinalizer(params, nn)
	return takeBackSubject{
		reconcile: func(r *render.RenderResult) {
			GinkgoHelper()
			params.Renderer = &stubRenderer{result: r}
			Expect(reconcileInstance(params, nn)).To(Succeed())
		},
		state: func() ([]metav1.Condition, *metav1.Time) {
			GinkgoHelper()
			st := instanceStatus(nn)
			return st.Conditions, st.ApplyStartedAt
		},
		force: func() {
			GinkgoHelper()
			var mi releasesv1alpha1.ModuleInstance
			Expect(k8sClient.Get(ctx, nn, &mi)).To(Succeed())
			mi.Spec.Rollout = &releasesv1alpha1.RolloutSpec{ForceConflicts: true}
			Expect(k8sClient.Update(ctx, &mi)).To(Succeed())
		},
	}
}

func takeBackPackage(name string, c client.WithWatch, rec *actionRecorder) takeBackSubject {
	GinkgoHelper()
	served := readySource(c, takeBackSource)
	params := &opmreconcile.ModulePackageParams{
		Client: served, APIReader: served, RestConfig: cfg,
		ResourceManager: apply.NewResourceManager(served, "opm-controller"),
		EventRecorder:   rec, Fetcher: packageDirFetcher{path: "releases/app"},
	}
	nn := types.NamespacedName{Name: name, Namespace: namespace}
	Expect(k8sClient.Create(ctx, &releasesv1alpha1.ModulePackage{
		ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: namespace},
		Spec: releasesv1alpha1.ModulePackageSpec{
			SourceRef: releasesv1alpha1.SourceReference{Kind: opmsource.SourceKindOCIRepository, Name: takeBackSource},
			Path:      "releases/app",
			Interval:  metav1.Duration{Duration: time.Minute},
		},
	})).To(Succeed())
	read := func() *releasesv1alpha1.ModulePackage {
		GinkgoHelper()
		var pkg releasesv1alpha1.ModulePackage
		Expect(k8sClient.Get(ctx, nn, &pkg)).To(Succeed())
		return &pkg
	}
	DeferCleanup(func() {
		pkg := read()
		Expect(dropFinalizers(pkg)).To(Succeed())
		Expect(client.IgnoreNotFound(k8sClient.Delete(ctx, pkg))).To(Succeed())
	})
	reconcile := func(r *render.RenderResult) {
		GinkgoHelper()
		params.Renderer = &stubPackageRenderer{result: r}
		_, err := opmreconcile.ReconcileModulePackage(ctx, params, ctrl.Request{NamespacedName: nn})
		Expect(err).NotTo(HaveOccurred())
	}
	reconcile(rendered()) // the finalizer
	return takeBackSubject{
		reconcile: reconcile,
		state: func() ([]metav1.Condition, *metav1.Time) {
			GinkgoHelper()
			st := read().Status
			return st.Conditions, st.ApplyStartedAt
		},
		force: func() {
			GinkgoHelper()
			pkg := read()
			pkg.Spec.Rollout = &releasesv1alpha1.RolloutSpec{ForceConflicts: true}
			Expect(k8sClient.Update(ctx, pkg)).To(Succeed())
		},
	}
}

var _ = Describe("An apply that takes back what kubectl changed", func() {
	for _, kind := range []struct {
		name, short string
		new         func(name string, c client.WithWatch, rec *actionRecorder) takeBackSubject
	}{
		{"ModuleInstance", "mi", takeBackInstance},
		{"ModulePackage", "pkg", takeBackPackage},
	} {
		Describe("of a "+kind.name, func() {
			var rec *actionRecorder

			BeforeEach(func() { rec = &actionRecorder{} })

			direct := func() client.WithWatch {
				GinkgoHelper()
				c, err := client.NewWithWatch(cfg, client.Options{Scheme: k8sClient.Scheme()})
				Expect(err).NotTo(HaveOccurred())
				return c
			}
			remove := func(objects ...client.Object) {
				DeferCleanup(func() {
					for _, o := range objects {
						Expect(client.IgnoreNotFound(k8sClient.Delete(ctx, o,
							client.PropagationPolicy(metav1.DeletePropagationBackground)))).To(Succeed())
					}
				})
			}
			at := func(name string) metav1.ObjectMeta { return metav1.ObjectMeta{Name: name, Namespace: namespace} }

			// install applies the objects and forgets the events of it.
			install := func(s takeBackSubject, objects ...*kernel.Compiled) {
				GinkgoHelper()
				s.reconcile(rendered(objects...))
				s.expectReady()
				Expect(rec.withReason(status.FieldsTakenBackReason)).To(BeEmpty(), "nothing was taken")
				rec.events = nil
			}

			It("says in one event what went, from whom, and applies", func() {
				name := "tbr-port-" + kind.short
				remove(&appsv1.Deployment{ObjectMeta: at(name)})
				s := kind.new(name, direct(), rec)
				install(s, portedDeployment(name, 80))
				editPort(deploymentNamed(name))

				s.reconcile(rendered(portedDeployment(name, 9090)))

				s.expectReady()
				Expect(portOfDeployment(name)).To(Equal(int32(9090)))
				events := rec.withReason(status.FieldsTakenBackReason)
				Expect(events).To(Equal([]recordedEvent{{
					eventType: corev1.EventTypeNormal, reason: "FieldsTakenBack", action: "Apply",
					note: "Took back for the apply: " + takenText(name),
				}}))
				Expect(rec.withReason(status.AppliedReason)).To(HaveLen(1))

				By("the next version of the app takes nothing")
				rec.events = nil
				s.reconcile(rendered(portedDeployment(name, 9091)))
				s.expectReady()
				Expect(portOfDeployment(name)).To(Equal(int32(9091)))
				Expect(rec.withReason(status.FieldsTakenBackReason)).To(BeEmpty())
			})

			It("names two objects in one event", func() {
				name := "tbr-two-" + kind.short
				remove(&appsv1.Deployment{ObjectMeta: at(name)}, &corev1.Service{ObjectMeta: at(name)})
				s := kind.new(name, direct(), rec)
				install(s, portedDeployment(name, 80), portedService(name, 80))
				editPort(deploymentNamed(name))
				editPort(serviceNamed(name))

				s.reconcile(rendered(portedDeployment(name, 9090), portedService(name, 9090)))

				s.expectReady()
				events := rec.withReason(status.FieldsTakenBackReason)
				Expect(events).To(HaveLen(1))
				Expect(events[0].note).To(ContainSubstring(takenText(name)))
				Expect(events[0].note).To(ContainSubstring(
					`Service ` + namespace + `/` + name + `: .spec.ports[port=8080,protocol="TCP"] from ` + kubectlEdit))
			})

			It("ends a long event after a whole object, with the number of the others", func() {
				const count = 14
				before := make([]*kernel.Compiled, 0, count)
				after := make([]*kernel.Compiled, 0, count)
				names := make([]string, 0, count)
				for i := range count {
					name := fmt.Sprintf("tbr-long-%s-%02d", kind.short, i)
					names = append(names, name)
					remove(&appsv1.Deployment{ObjectMeta: at(name)})
					before = append(before, portedDeployment(name, 80))
					after = append(after, portedDeployment(name, 9090))
				}
				s := kind.new("tbr-long-"+kind.short, direct(), rec)
				install(s, before...)
				for _, name := range names {
					editPort(deploymentNamed(name))
				}

				s.reconcile(rendered(after...))

				s.expectReady()
				events := rec.withReason(status.FieldsTakenBackReason)
				Expect(events).To(HaveLen(1))
				note := events[0].note
				Expect(len(note)).To(BeNumerically("<=", status.EventNoteLimit))
				whole := 0
				for _, name := range names {
					if strings.Contains(note, name) {
						Expect(note).To(ContainSubstring(takenText(name)), "an object is named whole or not at all")
						whole++
					}
				}
				Expect(whole).To(BeNumerically(">", 1))
				Expect(whole).To(BeNumerically("<", count))
				rest := note[strings.LastIndex(note, kubectlEdit)+len(kubectlEdit):]
				number := regexp.MustCompile(`\d+`).FindString(rest)
				Expect(number).To(Equal(strconv.Itoa(count-whole)), "the end of the note: %q", rest)
			})

			It("is told also when the object is then refused for another reason, and no apply is recorded", func() {
				name := "tbr-after-" + kind.short
				remove(&appsv1.Deployment{ObjectMeta: at(name)})
				s := kind.new(name, refuseAfterTakeover(), rec)
				install(s, portedDeployment(name, 80))
				editPort(deploymentNamed(name))

				s.reconcile(rendered(portedDeployment(name, 9090)))

				ready := s.ready()
				Expect(ready.Status).To(Equal(metav1.ConditionFalse))
				Expect(ready.Reason).To(Equal(status.ApplyFailedReason))
				Expect(ready.Message).To(ContainSubstring("the policy says no"))
				_, startedAt := s.state()
				Expect(startedAt).To(BeNil(), "no apply is recorded")
				Expect(portOfDeployment(name)).To(Equal(int32(8080)), "no value changed")
				events := rec.withReason(status.FieldsTakenBackReason)
				Expect(events).To(HaveLen(1))
				Expect(events[0].note).To(ContainSubstring(takenText(name)))
				Expect(rec.withReason(status.AppliedReason)).To(BeEmpty())
			})

			It("takes nothing when a claim of the app may not be deleted under force", func() {
				name := "tbr-claim-" + kind.short
				remove(&appsv1.Deployment{ObjectMeta: at(name)})
				DeferCleanup(func() { removeClaims(name) })
				claim := func(class string) *kernel.Compiled {
					return ownedObject("v1", "PersistentVolumeClaim", name, fmt.Sprintf(
						`spec: {accessModes: ["ReadWriteOnce"], resources: requests: storage: "1Gi", storageClassName: %q}`, class))
				}
				s := kind.new(name, direct(), rec)
				s.force()
				install(s, portedDeployment(name, 80), claim("fast"))
				held := settledClaim(name)
				editPort(deploymentNamed(name))
				before := deploymentNamed(name)

				s.reconcile(rendered(portedDeployment(name, 9090), claim("slow")))

				conditions, _ := s.state()
				expectClaimConflict(conditions, rec, name)
				expectSameClaim(held)
				after := deploymentNamed(name)
				Expect(after.ResourceVersion).To(Equal(before.ResourceVersion))
				Expect(after.ManagedFields).To(Equal(before.ManagedFields))
				Expect(rec.withReason(status.FieldsTakenBackReason)).To(BeEmpty())
			})

			It("takes nothing when an object that the app takes in may not be deleted under force", func() {
				name := "tbr-taken-in-" + kind.short
				remove(&appsv1.Deployment{ObjectMeta: at(name)}, &corev1.ConfigMap{ObjectMeta: at(name)})
				s := kind.new(name, direct(), rec)
				s.force()
				install(s, portedDeployment(name, 80))
				immutable := true
				adopted := &corev1.ConfigMap{ObjectMeta: at(name), Data: map[string]string{"key": "old"}, Immutable: &immutable}
				adopted.Annotations = map[string]string{labels.AnnotationAdopt: identityA}
				Expect(k8sClient.Create(ctx, adopted)).To(Succeed())
				editPort(deploymentNamed(name))
				before := deploymentNamed(name)

				s.reconcile(rendered(portedDeployment(name, 9090),
					ownedObject("v1", "ConfigMap", name, `immutable: true, data: key: "new"`)))

				Expect(s.ready().Message).To(ContainSubstring("an object it is taking in"))
				Expect(liveConfigMapNamed(name).UID).To(Equal(adopted.UID))
				after := deploymentNamed(name)
				Expect(after.ResourceVersion).To(Equal(before.ResourceVersion))
				Expect(after.ManagedFields).To(Equal(before.ManagedFields))
				Expect(rec.withReason(status.FieldsTakenBackReason)).To(BeEmpty())
			})

			It("takes nothing when another object owns the instance", func() {
				name := "tbr-owned-" + kind.short
				remove(&appsv1.Deployment{ObjectMeta: at(name)})
				first := kind.new(name, direct(), rec)
				install(first, portedDeployment(name, 80))
				editPort(deploymentNamed(name))
				before := deploymentNamed(name)

				second := kind.new(name+"-two", direct(), rec)
				second.reconcile(rendered(portedDeployment(name, 9090)))

				Expect(second.ready().Reason).To(Equal(status.DuplicateOwnerReason))
				_, startedAt := second.state()
				Expect(startedAt).To(BeNil(), "no apply is recorded")
				after := deploymentNamed(name)
				Expect(after.ResourceVersion).To(Equal(before.ResourceVersion))
				Expect(after.ManagedFields).To(Equal(before.ManagedFields))
				Expect(rec.withReason(status.FieldsTakenBackReason)).To(BeEmpty())
			})

			It("takes back the port of a Deployment that the app takes in, under force, and keeps its UID", func() {
				name := "tbr-adopt-" + kind.short
				remove(&appsv1.Deployment{ObjectMeta: at(name)})
				s := kind.new(name, direct(), rec)
				s.force()
				app := map[string]string{"app": name}
				adopted := &appsv1.Deployment{ObjectMeta: at(name), Spec: appsv1.DeploymentSpec{
					Selector: &metav1.LabelSelector{MatchLabels: app},
					Template: corev1.PodTemplateSpec{
						ObjectMeta: metav1.ObjectMeta{Labels: app},
						Spec: corev1.PodSpec{Containers: []corev1.Container{{
							Name: "web", Image: "nginx:1",
							Ports: []corev1.ContainerPort{{Name: "http", ContainerPort: 80}},
						}}},
					},
				}}
				adopted.Annotations = map[string]string{labels.AnnotationAdopt: identityA}
				Expect(k8sClient.Create(ctx, adopted, client.FieldOwner("kubectl-create"))).To(Succeed())

				s.reconcile(rendered(portedDeployment(name, 9090)))

				s.expectReady()
				Expect(portOfDeployment(name)).To(Equal(int32(9090)))
				Expect(deploymentNamed(name).UID).To(Equal(adopted.UID))
				Expect(rec.withReason(status.FieldsTakenBackReason)).To(HaveLen(1))
			})
		})
	}
})
