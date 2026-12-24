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
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	apimeta "k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/tools/events"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	"github.com/open-platform-model/library/opm/k8s/labels"
	"github.com/open-platform-model/library/opm/kernel"

	releasesv1alpha1 "github.com/open-platform-model/opm-controller/api/v1alpha1"
	"github.com/open-platform-model/opm-controller/internal/apply"
	"github.com/open-platform-model/opm-controller/internal/render"
	"github.com/open-platform-model/opm-controller/internal/status"
)

// An instance that moves from the cli to the controller keeps its digests,
// because the render digest leaves the value of the managed-by label out. The
// first reconcile still applies the render, so the label names the controller.
var _ = Describe("The managed-by label after a takeover from the cli", func() {
	const (
		first  = "takeover-a"
		second = "takeover-b"
	)

	reconcileOnce := func(ctx context.Context, r *ModuleInstanceReconciler, nn types.NamespacedName) reconcile.Result {
		res, err := r.Reconcile(ctx, reconcile.Request{NamespacedName: nn})
		Expect(err).NotTo(HaveOccurred())
		return res
	}

	get := func(ctx context.Context, nn types.NamespacedName) *releasesv1alpha1.ModuleInstance {
		var mi releasesv1alpha1.ModuleInstance
		Expect(k8sClient.Get(ctx, nn, &mi)).To(Succeed())
		return &mi
	}

	configMap := func(ctx context.Context, name string) *corev1.ConfigMap {
		var cm corev1.ConfigMap
		Expect(k8sClient.Get(ctx, types.NamespacedName{Name: name, Namespace: periodicNamespace}, &cm)).To(Succeed())
		return &cm
	}

	// setManagedBy writes the label as a person or another tool would; an
	// empty value removes it.
	setManagedBy := func(ctx context.Context, name, value string) {
		cm := configMap(ctx, name)
		if value == "" {
			delete(cm.Labels, labels.ManagedBy)
		} else {
			cm.Labels[labels.ManagedBy] = value
		}
		Expect(k8sClient.Update(ctx, cm)).To(Succeed())
	}

	setOwner := func(ctx context.Context, nn types.NamespacedName, owner releasesv1alpha1.OwnerType) {
		mi := get(ctx, nn)
		mi.Spec.Owner = owner
		Expect(k8sClient.Update(ctx, mi)).To(Succeed())
	}

	drifted := func(ctx context.Context, nn types.NamespacedName) *metav1.Condition {
		return apimeta.FindStatusCondition(get(ctx, nn).Status.Conditions, status.DriftedCondition)
	}

	ready := func(ctx context.Context, nn types.NamespacedName) bool {
		return apimeta.IsStatusConditionTrue(get(ctx, nn).Status.Conditions, status.ReadyCondition)
	}

	// emitted returns the events recorded since the last call.
	emitted := func(r *ModuleInstanceReconciler) []string {
		recorder, ok := r.EventRecorder.(*events.FakeRecorder)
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

	// appliedInstance creates an instance that renders the ConfigMaps first
	// and second, and extra when it is set, and reconciles it once: its
	// digests are those of the render. fresh gives the next render a new
	// list, because a reconcile drops the resources of the result it is
	// handed.
	appliedInstance := func(ctx context.Context, name string, r *ModuleInstanceReconciler, extra func() *kernel.Compiled) (nn types.NamespacedName, fresh func()) {
		nn = createPeriodicInstance(ctx, name)
		DeferCleanup(func() {
			for _, cm := range []string{first, second} {
				Expect(client.IgnoreNotFound(k8sClient.Delete(ctx, &corev1.ConfigMap{
					ObjectMeta: metav1.ObjectMeta{Name: cm, Namespace: periodicNamespace},
				}))).To(Succeed())
			}
		})
		renderer, ok := r.Renderer.(*callCountingRenderer)
		Expect(ok).To(BeTrue())
		renderer.result = &render.RenderResult{
			ModuleVersion:    stubModuleVersion,
			PlatformIdentity: stubPlatformIdentity,
			SkewPolicy:       stubSkewPolicy,
		}
		fresh = func() {
			renderer.result.Resources = []*kernel.Compiled{configMapResource(first, "hello"), configMapResource(second, "hello")}
			if extra != nil {
				renderer.result.Resources = append(renderer.result.Resources, extra())
			}
		}
		fresh()
		reconcileOnce(ctx, r, nn) // finalizer
		reconcileOnce(ctx, r, nn) // apply
		Expect(get(ctx, nn).Status.History).To(HaveLen(1))
		emitted(r)
		fresh()
		return nn, fresh
	}

	// cliApplies hands the instance to the cli, lets the cli write the
	// ConfigMaps names, and hands the instance back to the controller. The
	// objects are the cli's alone, as after a first apply by the cli.
	cliApplies := func(ctx context.Context, r *ModuleInstanceReconciler, nn types.NamespacedName, names ...string) {
		setOwner(ctx, nn, releasesv1alpha1.OwnerCLI)
		for _, name := range names {
			Expect(k8sClient.Delete(ctx, configMap(ctx, name))).To(Succeed())
			Expect(k8sClient.Create(ctx, &corev1.ConfigMap{
				ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: periodicNamespace, Labels: map[string]string{
					labels.ManagedBy:               labels.ManagedByCLI,
					labels.ModuleInstanceNamespace: periodicNamespace,
					labels.ModuleInstanceUUID:      stubRenderUUID,
				}},
				Data: map[string]string{"message": "hello"},
			}, client.FieldOwner(labels.ManagedByCLI))).To(Succeed())
		}
		reconcileOnce(ctx, r, nn)
		for _, name := range names {
			Expect(configMap(ctx, name).Labels).To(HaveKeyWithValue(labels.ManagedBy, labels.ManagedByCLI),
				"the controller leaves the objects of a cli-owned instance alone")
		}
		setOwner(ctx, nn, "")
		emitted(r)
	}

	It("updates the label once and then applies nothing", func() {
		ctx := context.Background()
		createSkipPlatform(ctx)
		renderer := &callCountingRenderer{}
		r := periodicReconciler(renderer, 30*time.Minute) // the render skip is on
		nn, fresh := appliedInstance(ctx, "takeover-mi", r, nil)
		cliApplies(ctx, r, nn, first, second)
		before := get(ctx, nn)

		res := reconcileOnce(ctx, r, nn)

		for _, name := range []string{first, second} {
			Expect(configMap(ctx, name).Labels).To(HaveKeyWithValue(labels.ManagedBy, labels.ManagedByController), name)
		}
		Expect(drifted(ctx, nn)).To(BeNil(), "the apply cleared the drift")
		after := get(ctx, nn)
		Expect(ready(ctx, nn)).To(BeTrue())
		Expect(after.Status.History).To(HaveLen(len(before.Status.History)+1), "the reconcile is an apply")
		Expect(after.Status.Inventory.Revision).To(Equal(before.Status.Inventory.Revision + 1))
		Expect(after.Status.Inventory.Digest).To(Equal(before.Status.Inventory.Digest))
		Expect(after.Status.LastAppliedRenderDigest).To(Equal(before.Status.LastAppliedRenderDigest))
		Expect(res.RequeueAfter).To(beThePeriodicRequeue())
		said := emitted(r)
		Expect(said).To(ContainElement(ContainSubstring("Applied 2 resources (0 created, 2 updated, 0 unchanged)")))
		Expect(said).NotTo(ContainElement(ContainSubstring("No changes detected")))

		By("the next reconcile that renders is a NoOp")
		versions := []string{configMap(ctx, first).ResourceVersion, configMap(ctx, second).ResourceVersion}
		r.DriftRenderInterval = 0
		fresh()
		reconcileOnce(ctx, r, nn)
		Expect([]string{configMap(ctx, first).ResourceVersion, configMap(ctx, second).ResourceVersion}).To(Equal(versions))
		Expect(get(ctx, nn).Status.History).To(HaveLen(len(after.Status.History)))
		Expect(drifted(ctx, nn)).To(BeNil())
		Expect(emitted(r)).To(ContainElement(ContainSubstring("No changes detected")))
	})

	It("applies the whole render when one object carries the legacy value", func() {
		ctx := context.Background()
		r := periodicReconciler(&callCountingRenderer{}, 0)
		nn, _ := appliedInstance(ctx, "takeover-legacy-mi", r, nil)
		setManagedBy(ctx, first, labels.ManagedByLegacy)
		edited := configMap(ctx, second)
		edited.Data["message"] = "edited-by-hand"
		Expect(k8sClient.Update(ctx, edited)).To(Succeed())

		reconcileOnce(ctx, r, nn)

		Expect(configMap(ctx, first).Labels).To(HaveKeyWithValue(labels.ManagedBy, labels.ManagedByController))
		Expect(configMap(ctx, second).Data).To(HaveKeyWithValue("message", "hello"), "the apply is that of the whole render")
		Expect(drifted(ctx, nn)).To(BeNil())
	})

	DescribeTable("reports another change of the label as drift and does not correct it",
		func(name, value string) {
			ctx := context.Background()
			r := periodicReconciler(&callCountingRenderer{}, 0)
			nn, _ := appliedInstance(ctx, name, r, nil)
			setManagedBy(ctx, first, value)
			version := configMap(ctx, first).ResourceVersion

			reconcileOnce(ctx, r, nn)

			Expect(configMap(ctx, first).ResourceVersion).To(Equal(version), "nothing is applied")
			Expect(get(ctx, nn).Status.History).To(HaveLen(1))
			d := drifted(ctx, nn)
			Expect(d).NotTo(BeNil())
			Expect(d.Status).To(Equal(metav1.ConditionTrue))
			Expect(emitted(r)).To(ContainElement(ContainSubstring("No changes detected")))
		},
		Entry("a value that names no OPM runtime", "takeover-foreign-mi", "Helm"),
		Entry("a removed label", "takeover-removed-mi", ""),
	)

	It("leaves an object that carries another instance's UUID as reported drift", func() {
		ctx := context.Background()
		r := periodicReconciler(&callCountingRenderer{}, 0)
		nn, _ := appliedInstance(ctx, "takeover-shared-mi", r, nil)
		shared := configMap(ctx, first)
		shared.Labels[labels.ManagedBy] = labels.ManagedByCLI
		shared.Labels[labels.ModuleInstanceUUID] = "33333333-3333-5333-8333-333333333333"
		Expect(k8sClient.Update(ctx, shared)).To(Succeed())
		version := configMap(ctx, first).ResourceVersion

		reconcileOnce(ctx, r, nn)

		Expect(configMap(ctx, first).ResourceVersion).To(Equal(version), "nothing is applied")
		after := get(ctx, nn)
		Expect(after.Status.History).To(HaveLen(1), "the reconcile is a NoOp")
		Expect(after.Status.Inventory.Entries).To(HaveLen(2), "the object stays in the inventory")
		d := drifted(ctx, nn)
		Expect(d).NotTo(BeNil())
		Expect(d.Status).To(Equal(metav1.ConditionTrue))
		Expect(emitted(r)).To(ContainElement(ContainSubstring("No changes detected")))
	})

	It("does not run an expired Job again and drops it from the inventory", func() {
		ctx := context.Background()
		const jobName = "takeover-job"
		r := periodicReconciler(&callCountingRenderer{}, 0)
		nn, fresh := appliedInstance(ctx, "takeover-job-mi", r, func() *kernel.Compiled { return jobResource(jobName, true) })
		jobKey := types.NamespacedName{Name: jobName, Namespace: periodicNamespace}
		Expect(k8sClient.Delete(ctx, &batchv1.Job{
			ObjectMeta: metav1.ObjectMeta{Name: jobName, Namespace: periodicNamespace},
		}, client.PropagationPolicy(metav1.DeletePropagationBackground))).To(Succeed())
		Eventually(func() bool {
			return apierrors.IsNotFound(k8sClient.Get(ctx, jobKey, &batchv1.Job{}))
		}, 5*time.Second, 50*time.Millisecond).Should(BeTrue())
		cliApplies(ctx, r, nn, first)

		reconcileOnce(ctx, r, nn)

		Expect(configMap(ctx, first).Labels).To(HaveKeyWithValue(labels.ManagedBy, labels.ManagedByController))
		Expect(apierrors.IsNotFound(k8sClient.Get(ctx, jobKey, &batchv1.Job{}))).To(BeTrue(), "the expired Job is not created again")
		after := get(ctx, nn)
		Expect(after.Status.Inventory.Entries).To(HaveLen(2), "the expired Job left the inventory")

		fresh()
		reconcileOnce(ctx, r, nn)
		Expect(get(ctx, nn).Status.History).To(HaveLen(len(after.Status.History)), "the next reconcile is a NoOp")
	})

	It("leaves an object that is being deleted alone and updates the others", func() {
		ctx := context.Background()
		r := periodicReconciler(&callCountingRenderer{}, 0)
		nn, fresh := appliedInstance(ctx, "takeover-deleting-mi", r, nil)
		cliApplies(ctx, r, nn, first, second)
		held := configMap(ctx, second)
		held.Finalizers = []string{"example.com/hold"}
		Expect(k8sClient.Update(ctx, held)).To(Succeed())
		DeferCleanup(func() {
			release := configMap(ctx, second)
			// A patch, not an update: an update can conflict with a write of the
			// API server.
			Expect(k8sClient.Patch(ctx, release, client.RawPatch(types.MergePatchType,
				[]byte(`{"metadata":{"finalizers":null}}`)))).To(Succeed())
		})
		Expect(k8sClient.Delete(ctx, held)).To(Succeed())
		version := configMap(ctx, second).ResourceVersion

		reconcileOnce(ctx, r, nn)

		Expect(configMap(ctx, first).Labels).To(HaveKeyWithValue(labels.ManagedBy, labels.ManagedByController))
		Expect(configMap(ctx, second).ResourceVersion).To(Equal(version), "an object being deleted is not written")
		Expect(ready(ctx, nn)).To(BeTrue(), "it does not refuse the reconcile")
		after := get(ctx, nn)
		Expect(after.Status.Inventory.Entries).To(HaveLen(2), "it stays in the inventory")

		By("the object that is left alone does not cause another apply")
		fresh()
		reconcileOnce(ctx, r, nn)
		Expect(get(ctx, nn).Status.History).To(HaveLen(len(after.Status.History)))
	})

	It("does not write an object that another instance adopted", func() {
		ctx := context.Background()
		r := periodicReconciler(&callCountingRenderer{}, 0)
		nn, _ := appliedInstance(ctx, "takeover-adopted-mi", r, nil)
		cliApplies(ctx, r, nn, first)
		adopted := configMap(ctx, first)
		adopted.Annotations = map[string]string{labels.AnnotationAdopt: "33333333-3333-5333-8333-333333333333"}
		Expect(k8sClient.Update(ctx, adopted)).To(Succeed())
		version := configMap(ctx, first).ResourceVersion

		reconcileOnce(ctx, r, nn)

		Expect(configMap(ctx, first).ResourceVersion).To(Equal(version))
		after := get(ctx, nn)
		Expect(after.Status.History).To(HaveLen(1), "the reconcile is a NoOp")
		Expect(after.Status.Inventory.Entries).To(HaveLen(1), "the object left the inventory")
	})

	It("does not write the objects of a suspended instance", func() {
		ctx := context.Background()
		r := periodicReconciler(&callCountingRenderer{}, 0)
		nn, _ := appliedInstance(ctx, "takeover-suspended-mi", r, nil)
		cliApplies(ctx, r, nn, first)
		mi := get(ctx, nn)
		mi.Spec.Suspend = true
		Expect(k8sClient.Update(ctx, mi)).To(Succeed())

		Expect(reconcileOnce(ctx, r, nn)).To(Equal(reconcile.Result{}))
		Expect(configMap(ctx, first).Labels).To(HaveKeyWithValue(labels.ManagedBy, labels.ManagedByCLI))
	})

	It("applies nothing while the dry-run fails, and updates the label when it works again", func() {
		ctx := context.Background()
		r := periodicReconciler(&callCountingRenderer{}, 0)
		nn, fresh := appliedInstance(ctx, "takeover-nodrift-mi", r, nil)
		cliApplies(ctx, r, nn, first)
		base, err := client.NewWithWatch(cfg, client.Options{})
		Expect(err).NotTo(HaveOccurred())
		noDryRun := interceptor.NewClient(base, interceptor.Funcs{
			Patch: func(ctx context.Context, c client.WithWatch, obj client.Object, p client.Patch, opts ...client.PatchOption) error {
				o := &client.PatchOptions{}
				o.ApplyOptions(opts)
				if len(o.DryRun) > 0 {
					return fmt.Errorf("injected dry-run failure")
				}
				return c.Patch(ctx, obj, p, opts...)
			},
		})
		r.ResourceManager = apply.NewResourceManager(noDryRun, "opm-controller")

		reconcileOnce(ctx, r, nn)

		Expect(configMap(ctx, first).Labels).To(HaveKeyWithValue(labels.ManagedBy, labels.ManagedByCLI))
		Expect(ready(ctx, nn)).To(BeTrue(), "a failed drift check does not fail the reconcile")
		Expect(get(ctx, nn).Status.History).To(HaveLen(1))

		r.ResourceManager = apply.NewResourceManager(k8sClient, "opm-controller")
		fresh()
		reconcileOnce(ctx, r, nn)
		Expect(configMap(ctx, first).Labels).To(HaveKeyWithValue(labels.ManagedBy, labels.ManagedByController))
	})

	It("applies once per render, not per reconcile, when something writes the other value back", func() {
		ctx := context.Background()
		createSkipPlatform(ctx)
		renderer := &callCountingRenderer{}
		r := periodicReconciler(renderer, 30*time.Minute)
		nn, _ := appliedInstance(ctx, "takeover-contested-mi", r, nil)
		cliApplies(ctx, r, nn, first)

		// After every write of the ConfigMap the label is the cli's again, as
		// with a mutating webhook.
		base, err := client.NewWithWatch(cfg, client.Options{})
		Expect(err).NotTo(HaveOccurred())
		applies := 0
		contested := interceptor.NewClient(base, interceptor.Funcs{
			Patch: func(ctx context.Context, c client.WithWatch, obj client.Object, p client.Patch, opts ...client.PatchOption) error {
				o := &client.PatchOptions{}
				o.ApplyOptions(opts)
				if err := c.Patch(ctx, obj, p, opts...); err != nil || len(o.DryRun) > 0 {
					return err
				}
				applies++
				setManagedBy(ctx, first, labels.ManagedByCLI)
				return nil
			},
		})
		r.ResourceManager = apply.NewResourceManager(contested, "opm-controller")

		res := reconcileOnce(ctx, r, nn)
		Expect(applies).To(Equal(1), "only the contested object is written")
		Expect(res.RequeueAfter).To(beThePeriodicRequeue(), "no faster requeue")
		Expect(configMap(ctx, first).Labels).To(HaveKeyWithValue(labels.ManagedBy, labels.ManagedByCLI))

		calls := renderer.calls.Load()
		for range 3 {
			Expect(reconcileOnce(ctx, r, nn).RequeueAfter).To(beThePeriodicRequeue())
		}
		Expect(renderer.calls.Load()).To(Equal(calls), "the next reconciles skip their render")
		Expect(applies).To(Equal(1), "and apply nothing")
	})
})
