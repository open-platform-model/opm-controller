/*
Copyright 2026.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package controller

import (
	"context"
	"fmt"
	"strings"
	"sync/atomic"
	"time"
	"unicode/utf8"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	apimeta "k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/kubernetes/scheme"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	releasesv1alpha1 "github.com/open-platform-model/opm-controller/api/v1alpha1"
	"github.com/open-platform-model/opm-controller/internal/apply"
	"github.com/open-platform-model/opm-controller/internal/render"
	"github.com/open-platform-model/opm-controller/internal/status"
)

// The annotation and the event reason are written out: they are what an
// administrator types and reads, so a renamed constant must fail here.
const (
	suspendAnnotation      = "opmodel.dev/suspend"
	invalidMarkEventReason = "InvalidNamespaceMark"
	specSuspendMessage     = "Reconciliation is suspended"
	firstVersion           = "v0.1.0"
	nextVersion            = "v0.2.0"
)

// namespaceSuspendMessage is the Ready message of an instance that only the
// annotation of its namespace suspends.
func namespaceSuspendMessage(namespace string) string {
	return "Reconciliation is suspended by the annotation opmodel.dev/suspend on the namespace " + namespace
}

// versionRenderer renders the stub ConfigMap with the module version as its
// message, so the cluster shows which version was applied. during, when set,
// runs while the render does.
type versionRenderer struct {
	calls  atomic.Int32
	during func()
	// into is the namespace of the rendered object, the instance's when empty.
	into string
}

func (r *versionRenderer) RenderModule(
	_ context.Context, _, namespace, _, version string, _ *releasesv1alpha1.RawValues,
) (*render.RenderResult, error) {
	r.calls.Add(1)
	if r.during != nil {
		r.during()
	}
	if r.into != "" {
		namespace = r.into
	}
	values := &releasesv1alpha1.RawValues{}
	values.Raw = fmt.Appendf(nil, `{"message": %q}`, version)
	return stubRenderResult(namespace, values), nil
}

// sentEvent is one event as the reconciler sent it.
type sentEvent struct {
	eventType, reason, action, note string
}

// eventLog records every event with its action, which the stock FakeRecorder
// drops.
type eventLog struct {
	events []sentEvent
}

func (l *eventLog) Eventf(_, _ runtime.Object, eventType, reason, action, note string, args ...any) {
	l.events = append(l.events, sentEvent{eventType, reason, action, fmt.Sprintf(note, args...)})
}

func (l *eventLog) withReason(reason string) []sentEvent {
	var out []sentEvent
	for _, e := range l.events {
		if e.reason == reason {
			out = append(out, e)
		}
	}
	return out
}

// namespaceReads answers the read of a Namespace with err while it returns
// one, whatever Go type the read asks for, and passes every other call on.
type namespaceReads struct {
	client.Client
	err func() error
}

func (c namespaceReads) Get(
	ctx context.Context, key client.ObjectKey, obj client.Object, opts ...client.GetOption,
) error {
	_, typed := obj.(*corev1.Namespace)
	if typed || obj.GetObjectKind().GroupVersionKind().Kind == "Namespace" {
		if err := c.err(); err != nil {
			return err
		}
	}
	return c.Client.Get(ctx, key, obj, opts...)
}

// createMarkedNamespace creates a namespace of its own for a spec. An empty
// annotations map leaves it unmarked. Envtest never removes a namespace, so
// the name is generated.
func createMarkedNamespace(ctx context.Context, annotations map[string]string) string {
	GinkgoHelper()
	ns := &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{GenerateName: "suspend-", Annotations: annotations}}
	Expect(k8sClient.Create(ctx, ns)).To(Succeed())
	return ns.Name
}

func suspendMark(value string) map[string]string {
	return map[string]string{suspendAnnotation: value}
}

// annotateNamespace sets the suspend annotation, or removes it when value is
// nil.
func annotateNamespace(ctx context.Context, name string, value *string) {
	GinkgoHelper()
	setNamespaceAnnotation(ctx, name, suspendAnnotation, value)
}

func setNamespaceAnnotation(ctx context.Context, name, key string, value *string) {
	GinkgoHelper()
	var ns corev1.Namespace
	Expect(k8sClient.Get(ctx, client.ObjectKey{Name: name}, &ns)).To(Succeed())
	base := ns.DeepCopy()
	if value == nil {
		delete(ns.Annotations, key)
	} else {
		if ns.Annotations == nil {
			ns.Annotations = map[string]string{}
		}
		ns.Annotations[key] = *value
	}
	Expect(k8sClient.Patch(ctx, &ns, client.MergeFrom(base))).To(Succeed())
}

func createVersionedInstance(
	ctx context.Context, namespace string, mutate ...func(*releasesv1alpha1.ModuleInstance),
) types.NamespacedName {
	GinkgoHelper()
	mi := &releasesv1alpha1.ModuleInstance{
		ObjectMeta: metav1.ObjectMeta{Name: "app", Namespace: namespace},
		Spec: releasesv1alpha1.ModuleInstanceSpec{
			Module: releasesv1alpha1.ModuleReference{Path: "opmodel.dev/test/module", Version: firstVersion},
			Prune:  new(true),
		},
	}
	for _, m := range mutate {
		m(mi)
	}
	Expect(k8sClient.Create(ctx, mi)).To(Succeed())
	return client.ObjectKeyFromObject(mi)
}

func changeInstance(ctx context.Context, nn types.NamespacedName, mutate func(*releasesv1alpha1.ModuleInstance)) {
	GinkgoHelper()
	mi := readInstance(ctx, nn)
	mutate(mi)
	Expect(k8sClient.Update(ctx, mi)).To(Succeed())
}

// toNextVersion moves an instance to the version after the one it was created with.
func toNextVersion(mi *releasesv1alpha1.ModuleInstance) { mi.Spec.Module.Version = nextVersion }

func readInstance(ctx context.Context, nn types.NamespacedName) *releasesv1alpha1.ModuleInstance {
	GinkgoHelper()
	var mi releasesv1alpha1.ModuleInstance
	Expect(k8sClient.Get(ctx, nn, &mi)).To(Succeed())
	return &mi
}

// deployedVersion is the version the cluster holds in namespace, empty when
// nothing was applied there.
func deployedVersion(ctx context.Context, namespace string) string {
	GinkgoHelper()
	var cm corev1.ConfigMap
	err := k8sClient.Get(ctx, client.ObjectKey{Namespace: namespace, Name: "test-module"}, &cm)
	if apierrors.IsNotFound(err) {
		return ""
	}
	Expect(err).NotTo(HaveOccurred())
	return cm.Data["message"]
}

// attemptRecord is the status without what a suspended reconcile may write:
// the conditions, the observed generation and the report on prune.
func attemptRecord(mi *releasesv1alpha1.ModuleInstance) releasesv1alpha1.ModuleInstanceStatus {
	st := *mi.Status.DeepCopy()
	st.Conditions = nil
	st.Prune = nil
	st.ObservedGeneration = 0
	return st
}

// expectSuspended asserts the conditions of a suspended instance and returns
// the Ready message.
func expectSuspended(mi *releasesv1alpha1.ModuleInstance) string {
	GinkgoHelper()
	ready := apimeta.FindStatusCondition(mi.Status.Conditions, status.ReadyCondition)
	Expect(ready).NotTo(BeNil(), "a suspended instance has a Ready condition")
	Expect(ready.Status).To(Equal(metav1.ConditionFalse))
	Expect(ready.Reason).To(Equal("Suspended"))
	Expect(apimeta.FindStatusCondition(mi.Status.Conditions, status.ReconcilingCondition)).To(BeNil())
	Expect(apimeta.FindStatusCondition(mi.Status.Conditions, status.StalledCondition)).To(BeNil())
	return ready.Message
}

func expectInstanceReady(mi *releasesv1alpha1.ModuleInstance) {
	GinkgoHelper()
	Expect(apimeta.IsStatusConditionTrue(mi.Status.Conditions, status.ReadyCondition)).To(BeTrue(),
		"conditions: %v", mi.Status.Conditions)
}

var _ = Describe("ModuleInstance in a namespace with the suspend annotation", func() {
	var (
		log      *eventLog
		renderer *versionRenderer
	)

	BeforeEach(func() {
		log, renderer = &eventLog{}, &versionRenderer{}
	})

	newReconciler := func() *ModuleInstanceReconciler {
		return &ModuleInstanceReconciler{
			Client:            k8sClient,
			APIReader:         k8sClient,
			Scheme:            k8sClient.Scheme(),
			ResourceManager:   apply.NewResourceManager(k8sClient, "opm-controller"),
			EventRecorder:     log,
			Renderer:          renderer,
			ControllerVersion: testControllerVersion,
			LibraryVersion:    testLibraryVersion,
			ReconcileInterval: time.Hour,
		}
	}

	reconcileOnce := func(ctx context.Context, r *ModuleInstanceReconciler, nn types.NamespacedName) reconcile.Result {
		GinkgoHelper()
		res, err := r.Reconcile(ctx, reconcile.Request{NamespacedName: nn})
		Expect(err).NotTo(HaveOccurred())
		return res
	}
	// settle runs the reconcile that adds the finalizer and the one after it.
	settle := func(ctx context.Context, r *ModuleInstanceReconciler, nn types.NamespacedName) reconcile.Result {
		GinkgoHelper()
		reconcileOnce(ctx, r, nn)
		return reconcileOnce(ctx, r, nn)
	}

	Context("what is held", func() {
		It("does not render or apply a version change and keeps the status fields", func(ctx SpecContext) {
			ns := createMarkedNamespace(ctx, nil)
			nn := createVersionedInstance(ctx, ns)
			r := newReconciler()
			settle(ctx, r, nn)
			before := readInstance(ctx, nn)
			expectInstanceReady(before)
			Expect(before.Status.Inventory).NotTo(BeNil())

			annotateNamespace(ctx, ns, new("true"))
			changeInstance(ctx, nn, toNextVersion)
			res := reconcileOnce(ctx, r, nn)

			Expect(renderer.calls.Load()).To(Equal(int32(1)), "only the first version was rendered")
			Expect(deployedVersion(ctx, ns)).To(Equal(firstVersion))
			Expect(res).To(Equal(reconcile.Result{}), "a suspended instance is not requeued")
			after := readInstance(ctx, nn)
			expectSuspended(after)
			Expect(attemptRecord(after)).To(Equal(attemptRecord(before)))
		})

		It("does not restore an object that somebody deleted", func(ctx SpecContext) {
			ns := createMarkedNamespace(ctx, nil)
			nn := createVersionedInstance(ctx, ns)
			r := newReconciler()
			settle(ctx, r, nn)
			annotateNamespace(ctx, ns, new("true"))
			Expect(k8sClient.Delete(ctx, &corev1.ConfigMap{
				ObjectMeta: metav1.ObjectMeta{Name: "test-module", Namespace: ns},
			})).To(Succeed())

			reconcileOnce(ctx, r, nn)

			Expect(deployedVersion(ctx, ns)).To(BeEmpty())
			expectSuspended(readInstance(ctx, nn))
		})

		It("installs nothing of an instance that arrives while the namespace is suspended", func(ctx SpecContext) {
			ns := createMarkedNamespace(ctx, suspendMark("true"))
			nn := createVersionedInstance(ctx, ns)

			res := settle(ctx, newReconciler(), nn)

			Expect(renderer.calls.Load()).To(BeZero())
			Expect(deployedVersion(ctx, ns)).To(BeEmpty())
			Expect(res).To(Equal(reconcile.Result{}))
			mi := readInstance(ctx, nn)
			expectSuspended(mi)
			Expect(mi.Status.History).To(BeEmpty())
		})

		It("goes on with the new version when the annotation is gone", func(ctx SpecContext) {
			ns := createMarkedNamespace(ctx, suspendMark("true"))
			nn := createVersionedInstance(ctx, ns)
			r := newReconciler()
			settle(ctx, r, nn)
			expectSuspended(readInstance(ctx, nn))
			changeInstance(ctx, nn, toNextVersion)

			annotateNamespace(ctx, ns, nil)
			reconcileOnce(ctx, r, nn)

			Expect(deployedVersion(ctx, ns)).To(Equal(nextVersion))
			expectInstanceReady(readInstance(ctx, nn))
			Expect(log.withReason(status.ResumedReason)).To(HaveLen(1))
		})
	})

	// These hold without the annotation being read at all. They guard what the
	// annotation must not reach.
	Context("what goes on", func() {
		It("reconciles when the value is false", func(ctx SpecContext) {
			ns := createMarkedNamespace(ctx, suspendMark("false"))
			nn := createVersionedInstance(ctx, ns)
			settle(ctx, newReconciler(), nn)
			Expect(deployedVersion(ctx, ns)).To(Equal(firstVersion))
			expectInstanceReady(readInstance(ctx, nn))
			Expect(log.withReason(invalidMarkEventReason)).To(BeEmpty())
		})

		It("reconciles an instance of another namespace that installs into the suspended one", func(ctx SpecContext) {
			suspended := createMarkedNamespace(ctx, suspendMark("true"))
			home := createMarkedNamespace(ctx, nil)
			renderer.into = suspended
			nn := createVersionedInstance(ctx, home)
			settle(ctx, newReconciler(), nn)
			Expect(deployedVersion(ctx, suspended)).To(Equal(firstVersion))
			expectInstanceReady(readInstance(ctx, nn))
		})

		It("runs the deletion cleanup", func(ctx SpecContext) {
			ns := createMarkedNamespace(ctx, nil)
			nn := createVersionedInstance(ctx, ns)
			r := newReconciler()
			settle(ctx, r, nn)
			annotateNamespace(ctx, ns, new("true"))
			Expect(k8sClient.Delete(ctx, readInstance(ctx, nn))).To(Succeed())

			Eventually(func(g Gomega) {
				_, err := r.Reconcile(ctx, reconcile.Request{NamespacedName: nn})
				g.Expect(err).NotTo(HaveOccurred())
				g.Expect(apierrors.IsNotFound(k8sClient.Get(ctx, nn, &releasesv1alpha1.ModuleInstance{}))).To(BeTrue())
			}).WithTimeout(10 * time.Second).WithPolling(100 * time.Millisecond).Should(Succeed())
			Expect(deployedVersion(ctx, ns)).To(BeEmpty())
		})

		It("reports a CLI-owned instance as managed externally", func(ctx SpecContext) {
			ns := createMarkedNamespace(ctx, suspendMark("true"))
			nn := createVersionedInstance(ctx, ns, func(mi *releasesv1alpha1.ModuleInstance) {
				mi.Spec.Owner = releasesv1alpha1.OwnerCLI
			})
			reconcileOnce(ctx, newReconciler(), nn)
			ready := apimeta.FindStatusCondition(readInstance(ctx, nn).Status.Conditions, status.ReadyCondition)
			Expect(ready).NotTo(BeNil())
			Expect(ready.Reason).To(Equal(status.ManagedExternallyReason))
		})
	})

	Context("the Ready message", func() {
		It("names the annotation and the namespace when only they suspend", func(ctx SpecContext) {
			ns := createMarkedNamespace(ctx, suspendMark("true"))
			nn := createVersionedInstance(ctx, ns)
			settle(ctx, newReconciler(), nn)
			Expect(expectSuspended(readInstance(ctx, nn))).To(Equal(namespaceSuspendMessage(ns)))
		})

		It("names both causes, and only spec.suspend after the annotation is gone", func(ctx SpecContext) {
			ns := createMarkedNamespace(ctx, suspendMark("true"))
			nn := createVersionedInstance(ctx, ns, func(mi *releasesv1alpha1.ModuleInstance) { mi.Spec.Suspend = true })
			r := newReconciler()
			settle(ctx, r, nn)
			Expect(expectSuspended(readInstance(ctx, nn))).To(And(
				ContainSubstring("spec.suspend"), ContainSubstring(suspendAnnotation), ContainSubstring(ns)))

			annotateNamespace(ctx, ns, nil)
			reconcileOnce(ctx, r, nn)
			Expect(expectSuspended(readInstance(ctx, nn))).To(Equal(specSuspendMessage))
			Expect(deployedVersion(ctx, ns)).To(BeEmpty())
		})

		DescribeTable("shows a value that is not allowed, and suspends",
			func(ctx SpecContext, value, shown string) {
				ns := createMarkedNamespace(ctx, suspendMark(value))
				nn := createVersionedInstance(ctx, ns)
				settle(ctx, newReconciler(), nn)
				Expect(expectSuspended(readInstance(ctx, nn))).To(And(
					ContainSubstring(shown), ContainSubstring(suspendAnnotation), ContainSubstring(ns),
					ContainSubstring(`"true"`), ContainSubstring(`"false"`)))
				Expect(deployedVersion(ctx, ns)).To(BeEmpty())
			},
			Entry("a typing error", "ture", "ture"),
			Entry("another case", "True", "True"),
			Entry("an empty value, which can only be shown in quotes", "", `""`),
		)

		It("shows the beginning of a value of 100 kilobytes", func(ctx SpecContext) {
			// Three bytes a character: a cut between bytes would break one.
			value := "begin-" + strings.Repeat("€", 100*1024/3)
			ns := createMarkedNamespace(ctx, suspendMark(value))
			nn := createVersionedInstance(ctx, ns)
			settle(ctx, newReconciler(), nn)

			message := expectSuspended(readInstance(ctx, nn))
			Expect(message).To(ContainSubstring("begin-€"))
			Expect(strings.Count(message, "€")).To(BeNumerically("<=", 64-len("begin-")), "at most 64 characters of the value")
			Expect(message).NotTo(ContainSubstring(string(utf8.RuneError)))
			for _, e := range log.events {
				Expect(len(e.note)).To(BeNumerically("<=", status.EventNoteLimit), "the note of %s", e.reason)
				Expect(utf8.ValidString(e.note)).To(BeTrue(), "the note of %s", e.reason)
			}
			Expect(log.withReason(invalidMarkEventReason)).To(HaveLen(1))
		})
	})

	Context("the events", func() {
		DescribeTable("sends Suspended once while the cause stays the same",
			func(ctx SpecContext, annotations map[string]string, specSuspend bool) {
				ns := createMarkedNamespace(ctx, annotations)
				nn := createVersionedInstance(ctx, ns, func(mi *releasesv1alpha1.ModuleInstance) { mi.Spec.Suspend = specSuspend })
				settle(ctx, newReconciler(), nn)
				message := expectSuspended(readInstance(ctx, nn))
				// A restarted controller remembers nothing but the status.
				reconcileOnce(ctx, newReconciler(), nn)

				Expect(log.withReason(status.SuspendedReason)).To(Equal([]sentEvent{
					{corev1.EventTypeNormal, status.SuspendedReason, "Suspend", message},
				}))
			},
			Entry("by the annotation", suspendMark("true"), false),
			Entry("by spec.suspend", nil, true),
			Entry("by both", suspendMark("true"), true),
		)

		It("sends Suspended again when the cause changes", func(ctx SpecContext) {
			ns := createMarkedNamespace(ctx, suspendMark("true"))
			nn := createVersionedInstance(ctx, ns)
			r := newReconciler()
			settle(ctx, r, nn)
			changeInstance(ctx, nn, func(mi *releasesv1alpha1.ModuleInstance) { mi.Spec.Suspend = true })
			reconcileOnce(ctx, r, nn)
			both := expectSuspended(readInstance(ctx, nn))
			annotateNamespace(ctx, ns, nil)
			reconcileOnce(ctx, r, nn)

			sent := log.withReason(status.SuspendedReason)
			Expect(sent).To(HaveLen(3))
			Expect(sent[0].note).To(Equal(namespaceSuspendMessage(ns)))
			Expect(sent[1].note).To(And(Equal(both), ContainSubstring("spec.suspend")))
			Expect(sent[2].note).To(Equal(specSuspendMessage))
			Expect(log.withReason(status.ResumedReason)).To(BeEmpty(), "it was suspended all the time")
		})

		It("warns once for each wrong value", func(ctx SpecContext) {
			ns := createMarkedNamespace(ctx, suspendMark("ture"))
			nn := createVersionedInstance(ctx, ns)
			r := newReconciler()
			settle(ctx, r, nn)
			reconcileOnce(ctx, newReconciler(), nn)

			sent := log.withReason(invalidMarkEventReason)
			Expect(sent).To(HaveLen(1))
			Expect(sent[0].eventType).To(Equal(corev1.EventTypeWarning))
			Expect(sent[0].action).To(Equal("Suspend"))
			Expect(sent[0].note).To(And(
				ContainSubstring(suspendAnnotation), ContainSubstring("ture"), ContainSubstring(ns)))

			annotateNamespace(ctx, ns, new("yes"))
			reconcileOnce(ctx, r, nn)
			reconcileOnce(ctx, r, nn)
			sent = log.withReason(invalidMarkEventReason)
			Expect(sent).To(HaveLen(2))
			Expect(sent[1].note).To(ContainSubstring("yes"))
		})

		It("does not repeat the warning when spec.suspend is set beside the same wrong value", func(ctx SpecContext) {
			ns := createMarkedNamespace(ctx, suspendMark("ture"))
			nn := createVersionedInstance(ctx, ns)
			r := newReconciler()
			settle(ctx, r, nn)
			changeInstance(ctx, nn, func(mi *releasesv1alpha1.ModuleInstance) { mi.Spec.Suspend = true })
			reconcileOnce(ctx, r, nn)

			Expect(log.withReason(status.SuspendedReason)).To(HaveLen(2), "the cause changed")
			Expect(log.withReason(invalidMarkEventReason)).To(HaveLen(1), "the wrong value did not")
		})
	})

	Context("when the namespace is suspended after the reconcile began", func() {
		It("applies nothing of a first install and records no attempt", func(ctx SpecContext) {
			ns := createMarkedNamespace(ctx, nil)
			nn := createVersionedInstance(ctx, ns)
			r := newReconciler()
			reconcileOnce(ctx, r, nn) // finalizer
			before := readInstance(ctx, nn)
			renderer.during = func() { annotateNamespace(ctx, ns, new("true")) }

			res := reconcileOnce(ctx, r, nn)

			Expect(renderer.calls.Load()).To(Equal(int32(1)))
			Expect(deployedVersion(ctx, ns)).To(BeEmpty())
			Expect(res).To(Equal(reconcile.Result{}))
			after := readInstance(ctx, nn)
			Expect(expectSuspended(after)).To(Equal(namespaceSuspendMessage(ns)))
			Expect(attemptRecord(after)).To(Equal(attemptRecord(before)))
			Expect(log.withReason(status.SuspendedReason)).To(HaveLen(1))
		})

		It("keeps the applied version and its record", func(ctx SpecContext) {
			ns := createMarkedNamespace(ctx, nil)
			nn := createVersionedInstance(ctx, ns)
			r := newReconciler()
			settle(ctx, r, nn)
			before := readInstance(ctx, nn)
			changeInstance(ctx, nn, toNextVersion)
			renderer.during = func() { annotateNamespace(ctx, ns, new("true")) }

			reconcileOnce(ctx, r, nn)

			Expect(renderer.calls.Load()).To(Equal(int32(2)))
			Expect(deployedVersion(ctx, ns)).To(Equal(firstVersion))
			after := readInstance(ctx, nn)
			expectSuspended(after)
			Expect(attemptRecord(after)).To(Equal(attemptRecord(before)))
		})

		It("applies nothing when the annotation came while the instance waited for a render slot", func(ctx SpecContext) {
			ns := createMarkedNamespace(ctx, nil)
			nn := createVersionedInstance(ctx, ns)
			r := newReconciler()
			r.RenderSlots = render.NewSlots(1)
			reconcileOnce(ctx, r, nn) // finalizer
			release, err := r.RenderSlots.Acquire(ctx)
			Expect(err).NotTo(HaveOccurred())
			DeferCleanup(release)

			done := make(chan error, 1)
			go func() {
				_, err := r.Reconcile(ctx, reconcile.Request{NamespacedName: nn})
				done <- err
			}()
			Consistently(done).WithTimeout(500*time.Millisecond).ShouldNot(Receive(), "it waits for the slot")
			annotateNamespace(ctx, ns, new("true"))
			release()

			Eventually(done).WithTimeout(10 * time.Second).Should(Receive(BeNil()))
			Expect(deployedVersion(ctx, ns)).To(BeEmpty())
			expectSuspended(readInstance(ctx, nn))
		})

		It("keeps a reconcile request for the time after the suspension", func(ctx SpecContext) {
			ns := createMarkedNamespace(ctx, nil)
			nn := createVersionedInstance(ctx, ns)
			r := newReconciler()
			settle(ctx, r, nn)
			changeInstance(ctx, nn, func(mi *releasesv1alpha1.ModuleInstance) {
				mi.Spec.Module.Version = nextVersion
				mi.Annotations = map[string]string{releasesv1alpha1.AnnotationReconcileRequestedAt: "one"}
			})
			renderer.during = func() { annotateNamespace(ctx, ns, new("true")) }
			reconcileOnce(ctx, r, nn)
			mi := readInstance(ctx, nn)
			expectSuspended(mi)
			Expect(mi.Status.LastHandledReconcileAt).To(BeEmpty(), "the request is still pending")

			renderer.during = nil
			annotateNamespace(ctx, ns, nil)
			reconcileOnce(ctx, r, nn)

			Expect(readInstance(ctx, nn).Status.LastHandledReconcileAt).To(Equal("one"))
			Expect(deployedVersion(ctx, ns)).To(Equal(nextVersion))
		})
	})

	Context("when the namespace cannot be read", func() {
		namespaces := schema.GroupResource{Resource: "namespaces"}
		serverError := func() error { return apierrors.NewServiceUnavailable("try again") }
		forbidden := func() error { return apierrors.NewForbidden(namespaces, "any", nil) }
		notFound := func() error { return apierrors.NewNotFound(namespaces, "any") }

		// failing makes both readers of r answer the read of a Namespace with err.
		failing := func(r *ModuleInstanceReconciler, err func() error) *ModuleInstanceReconciler {
			r.Client = namespaceReads{k8sClient, err}
			r.APIReader = namespaceReads{k8sClient, err}
			return r
		}
		expectRetry := func(ctx context.Context, r *ModuleInstanceReconciler, nn types.NamespacedName) {
			GinkgoHelper()
			res, err := r.Reconcile(ctx, reconcile.Request{NamespacedName: nn})
			if err == nil {
				Expect(res.RequeueAfter).To(And(BeNumerically(">", 0), BeNumerically("<", time.Hour)),
					"it asks for a retry, not only for the periodic reconcile")
			}
		}

		DescribeTable("applies nothing and tries again",
			func(ctx SpecContext, err func() error) {
				ns := createMarkedNamespace(ctx, nil)
				nn := createVersionedInstance(ctx, ns)
				settle(ctx, newReconciler(), nn)
				changeInstance(ctx, nn, toNextVersion)

				expectRetry(ctx, failing(newReconciler(), err), nn)
				Expect(deployedVersion(ctx, ns)).To(Equal(firstVersion))

				reconcileOnce(ctx, newReconciler(), nn)
				Expect(deployedVersion(ctx, ns)).To(Equal(nextVersion), "it goes on when the read works again")
			},
			Entry("on a server error", serverError),
			Entry("without the right to read", forbidden),
		)

		It("applies nothing when only the read before the first write fails", func(ctx SpecContext) {
			ns := createMarkedNamespace(ctx, nil)
			nn := createVersionedInstance(ctx, ns)
			reconcileOnce(ctx, newReconciler(), nn) // finalizer
			var down atomic.Bool
			renderer.during = func() { down.Store(true) }

			expectRetry(ctx, failing(newReconciler(), func() error {
				if down.Load() {
					return serverError()
				}
				return nil
			}), nn)

			Expect(renderer.calls.Load()).To(Equal(int32(1)), "the first read worked")
			Expect(deployedVersion(ctx, ns)).To(BeEmpty())
		})

		It("asks the API server when the copy in memory does not know the namespace", func(ctx SpecContext) {
			ns := createMarkedNamespace(ctx, suspendMark("true"))
			nn := createVersionedInstance(ctx, ns)
			r := newReconciler()
			r.Client = namespaceReads{k8sClient, notFound}

			settle(ctx, r, nn)

			Expect(deployedVersion(ctx, ns)).To(BeEmpty())
			Expect(expectSuspended(readInstance(ctx, nn))).To(Equal(namespaceSuspendMessage(ns)))
		})

		It("reconciles when the API server says that the namespace does not exist", func(ctx SpecContext) {
			ns := createMarkedNamespace(ctx, nil)
			nn := createVersionedInstance(ctx, ns)
			settle(ctx, failing(newReconciler(), notFound), nn)
			Expect(deployedVersion(ctx, ns)).To(Equal(firstVersion))
		})
	})
})

var _ = Describe("Platform watch mapper and suspended namespaces", func() {
	platform := &releasesv1alpha1.Platform{ObjectMeta: metav1.ObjectMeta{Name: platformSingletonName}}
	mapped := func(wrap func(client.Client) client.Client, namespaces map[string]map[string]string) []reconcile.Request {
		objects := make([]client.Object, 0, 2*len(namespaces))
		for name, annotations := range namespaces {
			objects = append(objects,
				&corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: name, Annotations: annotations}},
				&releasesv1alpha1.ModuleInstance{
					ObjectMeta: metav1.ObjectMeta{Name: "app", Namespace: name},
					Spec: releasesv1alpha1.ModuleInstanceSpec{
						Module: releasesv1alpha1.ModuleReference{Path: "opmodel.dev/test/module", Version: firstVersion},
					},
				})
		}
		c := wrap(fake.NewClientBuilder().
			WithScheme(scheme.Scheme).
			WithObjects(objects...).
			WithIndex(&releasesv1alpha1.ModuleInstance{}, moduleInstancePlatformIndex, moduleInstancePlatform).
			Build())
		r := &ModuleInstanceReconciler{Client: c, APIReader: c, Scheme: scheme.Scheme}
		return r.mapPlatformToModuleInstances(context.Background(), platform)
	}
	request := func(namespace string) reconcile.Request {
		return reconcile.Request{NamespacedName: types.NamespacedName{Namespace: namespace, Name: "app"}}
	}

	It("does not enqueue the instances of a suspended namespace", func() {
		same := func(c client.Client) client.Client { return c }
		Expect(mapped(same, map[string]map[string]string{
			"plain":     nil,
			"allowed":   suspendMark("false"),
			"suspended": suspendMark("true"),
			"typo":      suspendMark("ture"),
		})).To(ConsistOf(request("plain"), request("allowed")))
	})

	It("enqueues an instance whose namespace cannot be read", func() {
		outage := func(c client.Client) client.Client {
			return namespaceReads{c, func() error { return apierrors.NewServiceUnavailable("try again") }}
		}
		Expect(mapped(outage, map[string]map[string]string{
			"suspended": suspendMark("true"),
		})).To(ConsistOf(request("suspended")))
	})
})
