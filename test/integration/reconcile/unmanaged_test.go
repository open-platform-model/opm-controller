package reconcile_test

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	appsv1 "k8s.io/api/apps/v1"
	autoscalingv1 "k8s.io/api/autoscaling/v1"
	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	eventsv1 "k8s.io/api/events/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	"github.com/open-platform-model/library/opm/k8s/labels"
	"github.com/open-platform-model/library/opm/kernel"

	releasesv1alpha1 "github.com/open-platform-model/opm-controller/api/v1alpha1"
	opmreconcile "github.com/open-platform-model/opm-controller/internal/reconcile"
	"github.com/open-platform-model/opm-controller/internal/render"
	"github.com/open-platform-model/opm-controller/internal/status"
)

const (
	replicasField = ".spec.replicas"
	imageField    = `.spec.template.spec.containers[name="web"].image`
	// misspelt names no field, and position is a form that is not understood.
	misspelt = ".spec.replica"
	position = ".spec.template.spec.containers[0].image"
	// heldImage is an image that somebody set by hand.
	heldImage = "nginx:held"

	deploymentKind = "Deployment"

	// The requests of one reconcile about a Deployment that is as rendered, and
	// about one whose replicas were changed.
	requestsInOrder = 4
	requestsDrifted = 6
)

// shopAt is a rendered Deployment with the container web. Its annotation names
// fields, when there are any.
func shopAt(name, image string, replicas int, fields ...string) *kernel.Compiled {
	annotations := ""
	if len(fields) > 0 {
		annotations = fmt.Sprintf("metadata: annotations: %q: %q\n",
			labels.AnnotationUnmanagedFields, strings.Join(fields, "\n"))
	}
	return ownedObject("apps/v1", "Deployment", name, fmt.Sprintf(`%[4]sspec: {
		replicas: %[3]d
		selector: matchLabels: app: %[1]q
		template: {
			metadata: labels: app: %[1]q
			spec: containers: [{name: "web", image: %[2]q}]
		}
	}`, name, image, replicas, annotations))
}

// unmanage does what kubectl annotate does: the object names fields.
func unmanage(obj client.Object, fields ...string) {
	GinkgoHelper()
	value, err := json.Marshal(map[string]string{labels.AnnotationUnmanagedFields: strings.Join(fields, "\n")})
	Expect(err).NotTo(HaveOccurred())
	annotate(obj, string(value))
}

// manageAgain removes the annotation with kubectl annotate.
func manageAgain(obj client.Object) {
	GinkgoHelper()
	annotate(obj, fmt.Sprintf(`{%q:null}`, labels.AnnotationUnmanagedFields))
}

// scaleBy does what kubectl scale does, or another program as manager.
func scaleBy(manager, name string, replicas int) error {
	return k8sClient.SubResource("scale").Patch(ctx, deploymentOf(name),
		client.RawPatch(types.MergePatchType, fmt.Appendf(nil, `{"spec":{"replicas":%d}}`, replicas)),
		client.WithSubResourceBody(&autoscalingv1.Scale{}), client.FieldOwner(manager))
}

func scaleToFive(name string) {
	GinkgoHelper()
	Expect(scaleBy("kubectl", name, 5)).To(Succeed())
}

// holdImage sets the image of the container web by hand.
func holdImage(name string) {
	GinkgoHelper()
	editAs(kubectlSet, deploymentOf(name),
		fmt.Sprintf(`[{"op":"replace","path":"/spec/template/spec/containers/0/image","value":%q}]`, heldImage))
}

func imageOf(name string) string {
	GinkgoHelper()
	return deploymentNamed(name).Spec.Template.Spec.Containers[0].Image
}

// policyApplies is the server-side apply of a policy engine that sets the
// replicas and names the field.
func policyApplies(name string, opts ...client.PatchOption) error {
	patch := fmt.Appendf(nil, `{"apiVersion":"apps/v1","kind":"Deployment",
		"metadata":{"name":%q,"namespace":%q,"annotations":{%q:%q}},"spec":{"replicas":5}}`,
		name, namespace, labels.AnnotationUnmanagedFields, replicasField)
	return k8sClient.Patch(ctx, deploymentOf(name), client.RawPatch(types.ApplyPatchType, patch),
		append(opts, client.FieldOwner("policy-engine"))...)
}

// leavesAlone is how messages say that a named field of a Deployment differs.
func leavesAlone(name, field string) string {
	return fmt.Sprintf("Deployment %s/%s: leaves %s alone (%s)", namespace, name, field, labels.AnnotationUnmanagedFields)
}

// noField is how messages say that a line of a Deployment names no field.
func noField(name, line string) string {
	return fmt.Sprintf("Deployment %s/%s: %s: no field %q that can be left alone",
		namespace, name, labels.AnnotationUnmanagedFields, line)
}

// lateWriter is a client through which another program scales a Deployment just
// before the controller's apply of it arrives.
type lateWriter struct {
	name string
	// writes is how often it does so, from now on.
	writes int
	// applies counts the applies that arrived, without dry runs, and count is
	// what the program set last.
	applies, count int
	// requests counts what was sent about the Deployment.
	requests int
}

func (w *lateWriter) client() client.WithWatch {
	GinkgoHelper()
	inner, err := client.NewWithWatch(cfg, client.Options{Scheme: k8sClient.Scheme()})
	Expect(err).NotTo(HaveOccurred())
	about := func(obj client.Object, name string) bool {
		return name == w.name && obj.GetObjectKind().GroupVersionKind().Kind == deploymentKind
	}
	return interceptor.NewClient(inner, interceptor.Funcs{
		Get: func(
			ctx context.Context, c client.WithWatch, key client.ObjectKey, obj client.Object, opts ...client.GetOption,
		) error {
			if about(obj, key.Name) {
				w.requests++
			}
			return c.Get(ctx, key, obj, opts...)
		},
		Patch: func(
			ctx context.Context, c client.WithWatch, obj client.Object, p client.Patch, opts ...client.PatchOption,
		) error {
			if !about(obj, obj.GetName()) {
				return c.Patch(ctx, obj, p, opts...)
			}
			w.requests++
			if p.Type() == types.ApplyPatchType && len((&client.PatchOptions{}).ApplyOptions(opts).DryRun) == 0 {
				w.applies++
				if w.writes > 0 {
					w.writes--
					w.count = 10 + w.applies
					if err := scaleBy(scaler, w.name, w.count); err != nil {
						return err
					}
				}
			}
			return c.Patch(ctx, obj, p, opts...)
		},
	})
}

// fieldsNotFound returns the events about lines that name no field.
func (s *undoSubject) fieldsNotFound(g Gomega) []eventsv1.Event {
	GinkgoHelper()
	var list eventsv1.EventList
	g.Expect(k8sClient.List(ctx, &list, client.InNamespace(namespace))).To(Succeed())
	var out []eventsv1.Event
	for _, e := range list.Items {
		if e.Reason == status.UnmanagedFieldNotFoundReason && s.regards(&e) {
			out = append(out, e)
		}
	}
	return out
}

var _ = Describe("An apply over an object that names fields", func() {
	for _, kind := range []struct {
		name, short string
		new         func(name string, c client.WithWatch, rec *actionRecorder) takeBackSubject
	}{
		{"ModuleInstance", "mi", takeBackInstance},
		{"ModulePackage", "pkg", takeBackPackage},
	} {
		Describe("of a "+kind.name, func() {
			var (
				rec    *actionRecorder
				writer *lateWriter
			)
			BeforeEach(func() { rec = &actionRecorder{} })

			// install applies the objects for the first time.
			install := func(name string, objects ...*kernel.Compiled) takeBackSubject {
				GinkgoHelper()
				writer = &lateWriter{name: name}
				DeferCleanup(func() {
					Expect(client.IgnoreNotFound(k8sClient.Delete(ctx, deploymentOf(name),
						client.PropagationPolicy(metav1.DeletePropagationBackground)))).To(Succeed())
				})
				s := kind.new(name, writer.client(), rec)
				s.reconcile(rendered(objects...))
				s.expectReady()
				rec.events = nil
				return s
			}

			It("keeps the value that was set by hand, until the annotation goes away", func() {
				name := "unm-hand-" + kind.short
				s := install(name, shopAt(name, "nginx:1", 3))
				scaleToFive(name)
				unmanage(deploymentOf(name), replicasField)

				s.reconcile(rendered(shopAt(name, "nginx:2", 3)))

				s.expectReady()
				live := deploymentNamed(name)
				Expect(imageOf(name)).To(Equal("nginx:2"))
				Expect(*live.Spec.Replicas).To(Equal(int32(5)))
				Expect(live.Annotations).To(HaveKeyWithValue(labels.AnnotationUnmanagedFields, replicasField))
				for _, m := range live.ManagedFields {
					if m.Manager != kubectlAnnotate {
						Expect(string(m.FieldsV1.GetRawBytes())).NotTo(ContainSubstring(labels.AnnotationUnmanagedFields), m.Manager)
					}
				}

				By("removing the annotation")
				manageAgain(deploymentOf(name))
				s.reconcile(rendered(shopAt(name, "nginx:3", 3)))
				s.expectReady()
				Expect(imageOf(name)).To(Equal("nginx:3"))
				Expect(replicasOf(name)(Default)).To(Equal(int32(3)))
			})

			It("points to the annotation when a kept entry of a list makes the object invalid", func() {
				name := "unm-port-" + kind.short
				DeferCleanup(func() {
					Expect(client.IgnoreNotFound(k8sClient.Delete(ctx, &corev1.Service{ObjectMeta: named(name)}))).To(Succeed())
				})
				s := install(name, shopAt(name, "nginx:1", 3), portedService(name, 80))
				service := func() *corev1.Service { return &corev1.Service{ObjectMeta: named(name)} }
				editPort(service())
				unmanage(service(), `.spec.ports[port=8080,protocol="TCP"]`)

				s.reconcile(rendered(shopAt(name, "nginx:2", 3), portedService(name, 80)))

				ready := s.ready()
				Expect(ready.Reason).To(Equal(status.ApplyFailedReason))
				Expect(ready.Message).To(And(ContainSubstring("Duplicate value"),
					ContainSubstring("names in "+labels.AnnotationUnmanagedFields)))

				By("naming the whole list")
				manageAgain(service())
				unmanage(service(), ".spec.ports")
				s.reconcile(rendered(shopAt(name, "nginx:3", 3), portedService(name, 80)))
				s.expectReady()
				Expect(imageOf(name)).To(Equal("nginx:3"))
				live := serviceNamed(name)
				Expect(live.Spec.Ports).To(HaveLen(1))
				Expect(live.Spec.Ports[0].Port).To(Equal(int32(8080)))
			})

			It("leaves the field to another program, whose next apply meets no conflict", func() {
				name := "unm-policy-" + kind.short
				s := install(name, shopAt(name, "nginx:1", 3))
				Expect(policyApplies(name, client.ForceOwnership)).To(Succeed())

				s.reconcile(rendered(shopAt(name, "nginx:2", 3)))

				s.expectReady()
				Expect(imageOf(name)).To(Equal("nginx:2"))
				Expect(policyApplies(name)).To(Succeed())
				Expect(replicasOf(name)(Default)).To(Equal(int32(5)))
			})

			It("keeps the value of a field that the render names", func() {
				name := "unm-rendered-" + kind.short
				s := install(name, shopAt(name, "nginx:1", 3, replicasField))
				Expect(replicasOf(name)(Default)).To(Equal(int32(3)), "the field is set once")
				scaleToFive(name)

				s.reconcile(rendered(shopAt(name, "nginx:2", 4, replicasField)))

				s.expectReady()
				Expect(imageOf(name)).To(Equal("nginx:2"))
				Expect(replicasOf(name)(Default)).To(Equal(int32(5)))
			})

			It("does not refuse a StatefulSet for a volume that was moved by hand and is named", func() {
				app := diskApp{ns: namespace, name: "unm-disk-" + kind.short}
				const moved = "moved-by-hand"
				version := func(image string) *render.RenderResult {
					return &render.RenderResult{Resources: []*kernel.Compiled{
						app.catalog4("data").Resources[0], app.statefulSet(image, nil, []string{"data"}),
					}}
				}
				set := &appsv1.StatefulSet{ObjectMeta: named(app.set())}
				DeferCleanup(func() {
					Expect(client.IgnoreNotFound(k8sClient.Delete(ctx, set.DeepCopy(),
						client.PropagationPolicy(metav1.DeletePropagationBackground)))).To(Succeed())
					removeClaims(app.oldClaim("data"), moved+"-"+kind.short)
				})
				s := kind.new(app.name, (&lateWriter{}).client(), rec)
				s.reconcile(version("db:1"))
				s.expectReady()
				app.makeClaim(moved+"-"+kind.short, "data")
				editAs(kubectlEdit, set.DeepCopy(), fmt.Sprintf(`[{"op":"replace",
					"path":"/spec/template/spec/volumes/0/persistentVolumeClaim/claimName","value":%q}]`, moved+"-"+kind.short))
				s.reconcile(version("db:2"))
				Expect(s.ready().Reason).To(Equal(status.DiskRefusedReason), "without the annotation it is refused")

				unmanage(set.DeepCopy(), `.spec.template.spec.volumes[name="data"].persistentVolumeClaim.claimName`)
				s.reconcile(version("db:2"))

				s.expectReady()
				Expect(k8sClient.Get(ctx, client.ObjectKeyFromObject(set), set)).To(Succeed())
				Expect(set.Spec.Template.Spec.Containers[0].Image).To(Equal("db:2"))
				Expect(set.Spec.Template.Spec.Volumes[0].PersistentVolumeClaim.ClaimName).To(Equal(moved + "-" + kind.short))
			})

			Describe("gives an object that is made anew every value of the render", func() {
				It("after it was deleted", func() {
					name := "unm-deleted-" + kind.short
					s := install(name, shopAt(name, "nginx:1", 3, replicasField))
					scaleToFive(name)
					deleteNow(deploymentOf(name))
					expectGone(types.NamespacedName{Name: name, Namespace: namespace}, &appsv1.Deployment{})

					s.reconcile(rendered(shopAt(name, "nginx:1", 3, replicasField)))

					s.expectReady()
					Expect(replicasOf(name)(Default)).To(Equal(int32(3)))
				})

				It("when forceConflicts deletes and creates it", func() {
					name := "unm-forced-" + kind.short
					s := install(name, shopAt(name, "nginx:1", 3, replicasField))
					s.force()
					scaleToFive(name)
					before := deploymentNamed(name).UID

					// The selector of a Deployment cannot be changed.
					s.reconcile(rendered(ownedObject("apps/v1", "Deployment", name, fmt.Sprintf(`
						metadata: annotations: %q: %q
						spec: {
							replicas: 3
							selector: matchLabels: {app: %[3]q, more: "x"}
							template: {
								metadata: labels: {app: %[3]q, more: "x"}
								spec: containers: [{name: "web", image: "nginx:2"}]
							}
						}`, labels.AnnotationUnmanagedFields, replicasField, name))))

					s.expectReady()
					Expect(deploymentNamed(name).UID).NotTo(Equal(before))
					Expect(replicasOf(name)(Default)).To(Equal(int32(3)))
				})

				It("when a finished Job is replaced", func() {
					name := "unm-job-" + kind.short
					task := func(image string) *kernel.Compiled {
						return ownedObject("batch/v1", "Job", name, fmt.Sprintf(`
							metadata: annotations: %q: ".spec.parallelism"
							spec: {
								parallelism: 1
								template: spec: {restartPolicy: "Never", containers: [{name: "migrate", image: %q}]}
							}`, labels.AnnotationUnmanagedFields, image))
					}
					DeferCleanup(func() {
						Expect(client.IgnoreNotFound(k8sClient.Delete(ctx, jobOf(name),
							client.PropagationPolicy(metav1.DeletePropagationBackground)))).To(Succeed())
					})
					s := install(name, task("busybox:1"))
					editAs(kubectlEdit, jobOf(name), `[{"op":"replace","path":"/spec/parallelism","value":2}]`)
					completed(name)

					s.reconcile(rendered(task("busybox:2")))

					s.expectReady()
					live := &batchv1.Job{}
					Expect(k8sClient.Get(ctx, client.ObjectKeyFromObject(jobOf(name)), live)).To(Succeed())
					Expect(live.Spec.Template.Spec.Containers[0].Image).To(Equal("busybox:2"))
					Expect(*live.Spec.Parallelism).To(Equal(int32(1)))
				})
			})

			Describe("while another program writes", func() {
				It("keeps what was written after the read", func() {
					name := "unm-late-" + kind.short
					s := install(name, shopAt(name, "nginx:1", 3))
					unmanage(deploymentOf(name), replicasField)
					writer.applies, writer.writes = 0, 1

					s.reconcile(rendered(shopAt(name, "nginx:2", 3)))

					s.expectReady()
					Expect(imageOf(name)).To(Equal("nginx:2"))
					Expect(writer.writes).To(BeZero(), "the program wrote")
					Expect(replicasOf(name)(Default)).To(Equal(int32(writer.count)))
				})

				It("does not delete the object for that with forceConflicts", func() {
					name := "unm-late-forced-" + kind.short
					s := install(name, shopAt(name, "nginx:1", 3))
					s.force()
					unmanage(deploymentOf(name), replicasField)
					before := deploymentNamed(name).UID
					writer.applies, writer.writes = 0, 2

					s.reconcile(rendered(shopAt(name, "nginx:2", 3)))

					s.expectReady()
					Expect(deploymentNamed(name).UID).To(Equal(before))
					Expect(imageOf(name)).To(Equal("nginx:2"))
					Expect(replicasOf(name)(Default)).To(Equal(int32(writer.count)))
				})

				It("gives up after five attempts, and goes on with the next reconcile", func() {
					name := "unm-busy-" + kind.short
					s := install(name, shopAt(name, "nginx:1", 3))
					unmanage(deploymentOf(name), replicasField)
					writer.applies, writer.writes = 0, 50

					s.reconcile(rendered(shopAt(name, "nginx:2", 3)))

					Expect(s.ready().Status).To(Equal(metav1.ConditionFalse))
					Expect(writer.applies).To(And(BeNumerically(">", 1), BeNumerically("<=", 5)))
					Expect(imageOf(name)).To(Equal("nginx:1"))
					Expect(replicasOf(name)(Default)).To(Equal(int32(writer.count)))

					writer.writes = 0
					s.reconcile(rendered(shopAt(name, "nginx:2", 3)))
					s.expectReady()
					Expect(imageOf(name)).To(Equal("nginx:2"))
					Expect(replicasOf(name)(Default)).To(Equal(int32(writer.count)))
				})

				It("applies an object without the annotation as before, in one request", func() {
					name := "unm-plain-" + kind.short
					s := install(name, shopAt(name, "nginx:1", 3))
					writer.applies, writer.writes = 0, 1

					s.reconcile(rendered(shopAt(name, "nginx:2", 3)))

					s.expectReady()
					Expect(writer.applies).To(Equal(1))
					Expect(replicasOf(name)(Default)).To(Equal(int32(3)))
				})
			})

			Describe("says", func() {
				It("which fields it left alone, without a value", func() {
					name := "unm-says-" + kind.short
					s := install(name, shopAt(name, "nginx:1", 3))
					holdImage(name)
					unmanage(deploymentOf(name), replicasField, imageField)

					s.reconcile(rendered(shopAt(name, "nginx:2", 4)))

					s.expectReady()
					Expect(imageOf(name)).To(Equal(heldImage))
					applied := rec.withReason(status.AppliedReason)
					Expect(applied).To(HaveLen(1))
					Expect(applied[0].note).To(MatchRegexp(`^Applied 1 resources \(0 created, \d updated, \d unchanged\); `))
					Expect(applied[0].note).To(And(ContainSubstring("Deployment "+namespace+"/"+name+": leaves "),
						ContainSubstring(replicasField), ContainSubstring(imageField), Not(ContainSubstring("nginx"))))

					By("a render that agrees with the count")
					rec.events = nil
					s.reconcile(rendered(shopAt(name, "nginx:3", 3)))
					applied = rec.withReason(status.AppliedReason)
					Expect(applied).To(HaveLen(1))
					Expect(applied[0].note).To(HaveSuffix("; " + leavesAlone(name, imageField)))
					Expect(rec.withReason(status.UnmanagedFieldNotFoundReason)).To(BeEmpty())
				})

				It("a typing error of a component once, and not a field that only one of its objects has", func() {
					name := "unm-component-" + kind.short
					service := func(port int) *kernel.Compiled {
						return ownedObject("v1", "Service", name, fmt.Sprintf(
							`metadata: annotations: %q: %q, spec: {selector: app: "shop", ports: [{name: "http", port: %d}]}`,
							labels.AnnotationUnmanagedFields, replicasField+"\n"+misspelt, port))
					}
					DeferCleanup(func() {
						Expect(client.IgnoreNotFound(k8sClient.Delete(ctx, &corev1.Service{ObjectMeta: named(name)}))).To(Succeed())
					})
					s := install(name, shopAt(name, "nginx:1", 3, replicasField, misspelt), service(80))
					rec.events = nil

					s.reconcile(rendered(shopAt(name, "nginx:2", 3, replicasField, misspelt), service(81)))

					s.expectReady()
					events := rec.withReason(status.UnmanagedFieldNotFoundReason)
					Expect(events).To(HaveLen(1), "the recorder joins two and keeps one text")
					Expect(events[0].note).To(And(
						ContainSubstring("Deployment "+namespace+"/"+name), ContainSubstring("Service "+namespace+"/"+name),
						ContainSubstring(fmt.Sprintf("%q", misspelt)), Not(ContainSubstring(fmt.Sprintf("%q", replicasField)))))
				})

				It("which lines name no field, and goes on without them", func() {
					name := "unm-lines-" + kind.short
					s := install(name, shopAt(name, "nginx:1", 3))
					scaleToFive(name)
					unmanage(deploymentOf(name), position, replicasField, misspelt)

					s.reconcile(rendered(shopAt(name, "nginx:2", 3)))

					s.expectReady()
					Expect(imageOf(name)).To(Equal("nginx:2"))
					Expect(replicasOf(name)(Default)).To(Equal(int32(5)))
					events := rec.withReason(status.UnmanagedFieldNotFoundReason)
					Expect(events).NotTo(BeEmpty())
					notes := make([]string, len(events))
					for i, e := range events {
						Expect(e.eventType).To(Equal(corev1.EventTypeWarning))
						Expect(e.note).To(ContainSubstring("Deployment " + namespace + "/" + name))
						notes[i] = e.note
					}
					all := strings.Join(notes, "\n")
					for _, line := range []string{position, misspelt} {
						Expect(strings.Count(all, fmt.Sprintf("%q", line))).To(Equal(1), "%s in %s", line, all)
					}
					Expect(all).NotTo(ContainSubstring(fmt.Sprintf("%q", replicasField)))
				})
			})
		})
	}
})

var _ = Describe("Drift detection of an object that names fields, without driftCorrection", func() {
	It("finds no drift in the named field, and another one beside it", func() {
		const name = "unm-drift"
		rec := &actionRecorder{}
		s := takeBackInstance(name, (&lateWriter{}).client(), rec)
		DeferCleanup(func() { Expect(client.IgnoreNotFound(k8sClient.Delete(ctx, deploymentOf(name)))).To(Succeed()) })
		same := rendered(shopAt(name, "nginx:1", 3))
		s.reconcile(same)
		s.expectReady()
		scaleToFive(name)
		unmanage(deploymentOf(name), replicasField, misspelt)
		rec.events = nil
		drifted := func() *metav1.Condition {
			return driftCondition(types.NamespacedName{Name: name, Namespace: namespace})
		}

		s.reconcile(same)

		Expect(drifted()).To(Or(BeNil(), HaveField("Status", metav1.ConditionFalse)))
		Expect(rec.withReason(status.UnmanagedFieldNotFoundReason)).To(ConsistOf(
			WithTransform(func(e recordedEvent) string { return e.note }, Equal(noField(name, misspelt)))),
			"it compared after a render")

		holdImage(name)
		s.reconcile(same)

		Expect(drifted()).NotTo(BeNil())
		Expect(drifted().Status).To(Equal(metav1.ConditionTrue))
		Expect(drifted().Message).To(And(ContainSubstring(imageField), Not(ContainSubstring(replicasField+" changed"))))
		Expect(replicasOf(name)(Default)).To(Equal(int32(5)), "nothing is put back")
	})

	// The numbers are those from before the annotation existed.
	It("sends no more requests for an object without the annotation than before", func() {
		const name = "unm-requests"
		writer := &lateWriter{name: name}
		s := takeBackInstance(name, writer.client(), &actionRecorder{})
		DeferCleanup(func() { Expect(client.IgnoreNotFound(k8sClient.Delete(ctx, deploymentOf(name)))).To(Succeed()) })
		same := rendered(shopAt(name, "nginx:1", 3))
		s.reconcile(same)
		s.expectReady()
		requests := func() int {
			GinkgoHelper()
			writer.requests = 0
			s.reconcile(same)
			return writer.requests
		}

		Expect(requests()).To(BeNumerically("<=", requestsInOrder))
		scaleToFive(name)
		Expect(requests()).To(BeNumerically("<=", requestsDrifted))
	})
})

var _ = Describe("Undoing edits of an object that names fields (manager-driven)", func() {
	const (
		undo   = releasesv1alpha1.DriftCorrectionUndo
		report = releasesv1alpha1.DriftCorrectionReport
	)

	// held is an instance whose Deployment names its replicas and has five.
	held := func(name string, correction releasesv1alpha1.DriftCorrection) *undoSubject {
		GinkgoHelper()
		s := undoInstance(name, correction, "", always(shopOf(name)), deploymentOf(name))
		unmanage(deploymentOf(name), replicasField)
		scaleToFive(name)
		return s
	}
	expectFiveStays := func(name string) {
		GinkgoHelper()
		Consistently(replicasOf(name), undoNever, undoPoll).Should(Equal(int32(5)))
	}
	// expectLeft waits until Drifted is InSync with a message that holds all of
	// parts.
	expectLeft := func(s *undoSubject, within time.Duration, parts ...string) {
		GinkgoHelper()
		Eventually(func(g Gomega) {
			condition := s.drift(g)
			g.Expect(condition.Status).To(Equal(metav1.ConditionFalse), condition.Message)
			g.Expect(condition.Reason).To(Equal(status.InSyncReason), condition.Message)
			for _, part := range parts {
				g.Expect(condition.Message).To(ContainSubstring(part))
			}
		}, within, undoPoll).Should(Succeed())
	}

	Describe("with Undo", func() {
		It("ends a fight when the annotation is set during a pause", func() {
			const name = "unm-fight"
			s := undoInstance(name, undo, "", always(threePods(name)), deploymentOf(name))
			program := rivalOfReplicas(name)
			s.expectReported(undoSettles, ContainSubstring("next at "))

			unmanage(deploymentOf(name), replicasField)

			expectLeft(s, firstPause+undoWithin, leavesAlone(name, replicasField))
			undos := program.count()
			expectFiveStays(name)
			Expect(program.count()).To(Equal(undos))
		})

		It("is in order when the annotation is set after the controller gave in", func() {
			const name = "unm-given-up"
			flags := controllerSettings{limits: opmreconcile.UndoLimits{MaxTries: 1}, reconcile: time.Second}
			s := undoInstanceWith(flags, name, undo, "", always(threePods(name)), deploymentOf(name))
			rivalOfReplicas(name)
			s.expectGivenUp()

			unmanage(deploymentOf(name), replicasField)

			expectLeft(s, undoSettles, leavesAlone(name, replicasField))
			expectFiveStays(name)
		})

		It("puts another field back, and the named one once the annotation is gone", func() {
			const name = "unm-beside"
			s := held(name, undo)
			expectLeft(s, undoSettles, leavesAlone(name, replicasField))

			holdImage(name)

			Eventually(func() string { return imageOf(name) }, undoWithin, undoPoll).Should(Equal("nginx:1"))
			expectFiveStays(name)
			Expect(s.undoneNotes(Default)).NotTo(ContainSubstring(replicasField))

			By("removing the annotation")
			manageAgain(deploymentOf(name))
			Eventually(replicasOf(name), undoWithin, undoPoll).Should(Equal(int32(3)))
		})

		It("leaves the field to a program that names it with its own apply", func() {
			const name = "unm-undo-policy"
			s := undoInstance(name, undo, "", always(threePods(name)), deploymentOf(name))

			Expect(policyApplies(name, client.ForceOwnership)).To(Succeed())

			expectLeft(s, undoSettles, leavesAlone(name, replicasField))
			expectFiveStays(name)
			Expect(s.undone(Default)).To(BeEmpty())
			Expect(policyApplies(name)).To(Succeed(), "its next apply meets no conflict")
		})

		It("leaves a variable that was added and is named, and removes what is not", func() {
			const name, variable = "unm-variable", `.spec.template.spec.containers[name="web"].env[name="DEBUG"]`
			s := undoInstance(name, undo, "", always(shopOf(name)), deploymentOf(name))
			editAs(kubectlEdit, deploymentOf(name), fmt.Sprintf(`[
				{"op":"add","path":"/metadata/annotations","value":{%q:%q}},
				{"op":"add","path":"/spec/template/spec/containers/0/env/-","value":{"name":"DEBUG","value":"1"}}]`,
				labels.AnnotationUnmanagedFields, variable))

			labelAs(kubectlLabel, deploymentOf(name), "mine")

			Eventually(func() map[string]string { return deploymentNamed(name).Labels },
				firstPause+undoWithin, undoPoll).ShouldNot(HaveKey("mine"))
			expectLeft(s, undoWithin, leavesAlone(name, variable))
			Consistently(func() []corev1.EnvVar { return deploymentNamed(name).Spec.Template.Spec.Containers[0].Env },
				undoNever, undoPoll).Should(ContainElement(HaveField("Name", "DEBUG")))
			Expect(s.undoneNotes(Default)).NotTo(ContainSubstring("DEBUG"))
		})

		It("puts the annotation of the module back, and keeps the named value", func() {
			const name = "unm-module"
			s := undoInstance(name, undo, "", always(shopAt(name, "nginx:1", 3, replicasField)), deploymentOf(name))
			scaleToFive(name)
			expectLeft(s, undoSettles, leavesAlone(name, replicasField))

			manageAgain(deploymentOf(name))

			Eventually(func() map[string]string { return deploymentNamed(name).Annotations }, undoWithin, undoPoll).
				Should(HaveKeyWithValue(labels.AnnotationUnmanagedFields, replicasField))
			expectFiveStays(name)
		})

		It("creates a deleted object with every value of the render", func() {
			const name = "unm-undo-deleted"
			s := undoInstance(name, undo, "", always(shopAt(name, "nginx:1", 3, replicasField)), deploymentOf(name))
			scaleToFive(name)
			expectLeft(s, undoSettles, leavesAlone(name, replicasField))

			deleteNow(deploymentOf(name))

			Eventually(replicasOf(name), undoWithin, undoPoll).Should(Equal(int32(3)))
			Eventually(func(g Gomega) {
				g.Expect(s.drift(g).Message).NotTo(ContainSubstring(replicasField))
			}, undoWithin, undoPoll).Should(Succeed())
			expectLeft(s, undoWithin)
		})

		It("puts an edit of a StatefulSet back whose named volume was moved", func() {
			app, moved := diskApp{ns: namespace, name: "unm-undo-disk"}, "unm-undo-disk-moved"
			set := &appsv1.StatefulSet{ObjectMeta: named(app.set())}
			DeferCleanup(func() { removeClaims(app.oldClaim("data"), moved) })
			s := undoInstance(app.name, undo, "", always(app.catalog4("data").Resources...), set.DeepCopy())
			app.makeClaim(moved, "data")
			editAs(kubectlEdit, set.DeepCopy(), fmt.Sprintf(`[
				{"op":"add","path":"/metadata/annotations","value":{%q:%q}},
				{"op":"replace","path":"/spec/template/spec/volumes/0/persistentVolumeClaim/claimName","value":%q}]`,
				labels.AnnotationUnmanagedFields,
				`.spec.template.spec.volumes[name="data"].persistentVolumeClaim.claimName`, moved))
			expectLeft(s, undoSettles, "StatefulSet "+namespace+"/"+app.set())

			editAs(kubectlEdit, set.DeepCopy(),
				`[{"op":"replace","path":"/spec/template/spec/containers/0/image","value":"db:9"}]`)

			Eventually(func(g Gomega) {
				live := set.DeepCopy()
				g.Expect(k8sClient.Get(ctx, client.ObjectKeyFromObject(set), live)).To(Succeed())
				g.Expect(live.Spec.Template.Spec.Containers[0].Image).To(Equal("db:1"))
				g.Expect(live.Spec.Template.Spec.Volumes[0].PersistentVolumeClaim.ClaimName).To(Equal(moved))
			}, undoWithin, undoPoll).Should(Succeed())
		})

		It("names the field that an apply lacks when the undo is refused as invalid", func() {
			const name, port = "unm-invalid", `.spec.template.spec.containers[name="web"].livenessProbe.httpGet.port`
			s := undoInstance(name, undo, "", always(ownedObject("apps/v1", "Deployment", name, fmt.Sprintf(`spec: {
				selector: matchLabels: app: %[1]q
				template: {
					metadata: labels: app: %[1]q
					spec: containers: [{
						name: "web", image: "nginx:1"
						livenessProbe: httpGet: {path: "/", port: 80}
					}]
				}
			}`, name))), deploymentOf(name))

			editAs(kubectlEdit, deploymentOf(name), fmt.Sprintf(`[
				{"op":"add","path":"/metadata/annotations","value":{%q:%q}},
				{"op":"remove","path":"/spec/template/spec/containers/0/livenessProbe"}]`,
				labels.AnnotationUnmanagedFields, port))

			Eventually(func(g Gomega) {
				condition := s.drifted(g)
				g.Expect(condition.Message).To(And(ContainSubstring("Deployment "+namespace+"/"+name),
					ContainSubstring("spec.template.spec.containers[0].livenessProbe.httpGet.port"),
					Not(ContainSubstring("must be")), Not(ContainSubstring("Invalid value"))))
			}, undoSettles, undoPoll).Should(Succeed())
			Expect(s.condition(status.ReadyCondition).Status).To(Equal(metav1.ConditionTrue))
		})

		// One try is set, so the first one that counts is the last.
		It("does not count a conflict with a write of another program as a try", func() {
			const name = "unm-conflict"
			flags := controllerSettings{limits: opmreconcile.UndoLimits{MaxTries: 1}}
			s := undoInstanceWith(flags, name, undo, "", always(settings(name, asRendered)), configMapOf(name))
			unmanage(configMapOf(name), ".data.two")
			editKey(kubectlEdit, name, "two")
			expectLeft(s, undoSettles, ".data.two")
			s.tap.conflictWhen(func(r wireRequest) bool { return writesTo("configmaps", name)(r) && !r.dryRun })
			before := s.storedWrites("configmaps", name)

			editKey(kubectlEdit, name, "one")

			Eventually(func() int { return s.storedWrites("configmaps", name) }, undoWithin, undoPoll).
				Should(BeNumerically(">", before), "it tried")
			Consistently(func(g Gomega) {
				g.Expect(s.givenUp(g)).To(BeEmpty())
				g.Expect(s.drift(g).Reason).NotTo(Equal(status.DriftUndoGivenUpReason))
			}, undoNever, undoPoll).Should(Succeed())

			s.tap.conflictWhen(nil)
			Eventually(keyOf(name, "one"), firstPause+undoWithin, undoPoll).Should(Equal(asRendered))
			Expect(keyOf(name, "two")(Default)).To(Equal(byHand))
		})
	})

	Describe("the message of Drifted", func() {
		for correction, short := range map[releasesv1alpha1.DriftCorrection]string{undo: "undo", report: "report"} {
			It("names the field left alone with "+string(correction)+", without a value", func() {
				name := "unm-message-" + short
				s := undoInstance(name, correction, "", always(shopAt(name, "nginx:1", 3)), deploymentOf(name))
				unmanage(deploymentOf(name), imageField)
				holdImage(name)

				expectLeft(s, undoSettles, leavesAlone(name, imageField))
				Expect(s.drift(Default).Message).NotTo(ContainSubstring("nginx"))
				Expect(imageOf(name)).To(Equal(heldImage))
			})
		}

		It("names it beside what differs with Report", func() {
			const name = "unm-message-both"
			s := held(name, report)
			expectLeft(s, undoSettles, leavesAlone(name, replicasField))

			labelAs(kubectlLabel, deploymentOf(name), "mine")

			s.expectReported(firstPause+undoWithin, MatchRegexp(regexp.QuoteMeta(mineField+" added by "+kubectlLabel)+
				".*"+regexp.QuoteMeta(leavesAlone(name, replicasField))))
			Expect(s.drift(Default).Message).NotTo(ContainSubstring(replicasField + " changed"))
		})

		It("names a line that names no field, and one event does, also when it looks again and again", func() {
			const name = "unm-typing-error"
			s := undoInstanceWith(controllerSettings{reconcile: time.Second}, name, undo, "",
				always(threePods(name)), deploymentOf(name))
			unmanage(deploymentOf(name), misspelt, replicasField)

			scaleToFive(name)

			expectLeft(s, undoSettles, leavesAlone(name, replicasField), fmt.Sprintf("%q", misspelt))
			expectFiveStays(name)
			Eventually(s.fieldsNotFound, undoWithin, undoPoll).ShouldNot(BeEmpty())
			// The two edits give up to two events. Kubernetes counts a repeated
			// one in its series.
			said := func(g Gomega) int {
				n := 0
				for _, e := range s.fieldsNotFound(g) {
					g.Expect(e.Type).To(Equal(corev1.EventTypeWarning))
					g.Expect(e.Note).To(Equal(noField(name, misspelt)))
					n++
					if e.Series != nil {
						n += int(e.Series.Count)
					}
				}
				return n
			}
			before := said(Default)
			Consistently(said, 4*time.Second, undoPoll).Should(Equal(before), "a periodic look says it again")
		})
	})
})
