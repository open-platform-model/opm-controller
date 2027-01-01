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
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/client-go/kubernetes/scheme"
	"k8s.io/client-go/tools/events"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/config"
	metricsserver "sigs.k8s.io/controller-runtime/pkg/metrics/server"

	"github.com/open-platform-model/library/opm/kernel"

	releasesv1alpha1 "github.com/open-platform-model/opm-controller/api/v1alpha1"
	"github.com/open-platform-model/opm-controller/internal/apply"
	platformstore "github.com/open-platform-model/opm-controller/internal/platform"
	"github.com/open-platform-model/opm-controller/internal/providerclaim"
	"github.com/open-platform-model/opm-controller/internal/status"
)

var _ = Describe("status.prune", func() {
	for _, kind := range []string{instanceKind, packageKind} {
		Context("of a "+kind, func() { describePruneReport(kind) })
		Context("of a "+kind+" with a wrong value of the annotation", func() { describeWrongPruneMark(kind) })
	}

	It("is written for a package whose source does not exist", func(ctx SpecContext) {
		nn := createPackage(ctx, createMarkedNamespace(ctx, pruneMark("true")), func(pkg *releasesv1alpha1.ModulePackage) {
			pkg.Spec.Prune = nil
		})
		a := &pruneApp{
			kind: packageKind, nn: nn, sent: &eventLog{}, cached: k8sClient, live: k8sClient, objects: &objectRenderer{},
		}
		a.reconcile(ctx)
		a.reconcile(ctx)
		a.expectReport(ctx, true, fromNamespace)
	})

	It("is removed from an instance that is handed over to the cli, and stays away", func(ctx SpecContext) {
		ns := createMarkedNamespace(ctx, pruneMark("ture"))
		a := newPruneApp(ctx, instanceKind, ns, ns)
		// Written by an earlier reconcile, while the controller owned it.
		a.changeStatus(ctx, func(f appFields) {
			*f.report = &releasesv1alpha1.PruneStatus{From: fromNamespace, Message: "a wrong value"}
		})
		changeInstance(ctx, a.nn, func(mi *releasesv1alpha1.ModuleInstance) { mi.Spec.Owner = releasesv1alpha1.OwnerCLI })
		for range 2 {
			a.reconcile(ctx)
			Expect(*a.fields(ctx).report).To(BeNil())
		}
		Expect(a.sent.withReason(invalidMarkEventReason)).To(BeEmpty())
	})
})

// forgetReport removes status.prune, as on an app that a controller without
// the field reconciled last.
func forgetReport(f appFields) { *f.report = nil }

func describePruneReport(kind string) {
	It("is written when the render is skipped, and then nothing is written again", func(ctx SpecContext) {
		createSkipPlatform(ctx)
		a := installPruneApp(ctx, kind, createMarkedNamespace(ctx, nil), withPrune(new(true)))
		a.renderInterval = time.Hour
		a.reconcile(ctx) // records the inputs of the render
		a.changeStatus(ctx, forgetReport)
		renders := a.objects.calls.Load()

		a.reconcile(ctx)

		Expect(a.objects.calls.Load()).To(Equal(renders), "the render was skipped")
		a.expectReport(ctx, true, fromSpec)
		written := a.object(ctx).GetResourceVersion()
		a.reconcile(ctx)
		Expect(a.object(ctx).GetResourceVersion()).To(Equal(written))
	})

	It("is written when a render changes nothing", func(ctx SpecContext) {
		a := installPruneApp(ctx, kind, createMarkedNamespace(ctx, nil), withPrune(new(false)))
		a.changeStatus(ctx, forgetReport)
		renders := a.objects.calls.Load()
		a.reconcile(ctx)
		Expect(a.objects.calls.Load()).To(Equal(renders + 1))
		a.expectReport(ctx, false, fromSpec)
	})

	It("is written when the render fails", func(ctx SpecContext) {
		ns := createMarkedNamespace(ctx, pruneMark("true"))
		a := newPruneApp(ctx, kind, ns, ns)
		a.objects.err = errors.New("no resources rendered")
		a.reconcile(ctx)
		a.reconcile(ctx)
		a.expectReport(ctx, true, fromNamespace)
	})

	DescribeTable("is written for a suspended app and follows the annotation",
		func(ctx SpecContext, annotations map[string]string, specSuspend bool) {
			ns := createMarkedNamespace(ctx, annotations)
			a := newPruneApp(ctx, kind, ns, ns, func(f appFields) { *f.suspend = specSuspend })
			a.reconcile(ctx)
			a.reconcile(ctx)
			a.expectReport(ctx, false, fromDefault)

			markPrune(ctx, ns, new("true"))
			a.reconcile(ctx)
			a.expectReport(ctx, true, fromNamespace)
			markPrune(ctx, ns, nil)
			a.reconcile(ctx)
			a.expectReport(ctx, false, fromDefault)

			Expect(a.objects.calls.Load()).To(BeZero(), "it stayed suspended")
		},
		Entry("by its namespace", suspendMark("true"), false),
		Entry("by itself", nil, true),
	)

	It("follows spec.prune of the app", func(ctx SpecContext) {
		a := installPruneApp(ctx, kind, createMarkedNamespace(ctx, pruneMark("true")))
		a.expectReport(ctx, true, fromNamespace)
		a.change(ctx, withPrune(new(false)))
		a.reconcile(ctx)
		a.expectReport(ctx, false, fromSpec)
		a.change(ctx, withPrune(nil))
		a.reconcile(ctx)
		a.expectReport(ctx, true, fromNamespace)
	})

	It("is written for an app that is being deleted and waits", func(ctx SpecContext) {
		a := installPruneApp(ctx, kind, createMarkedNamespace(ctx, nil), withPrune(new(true)))
		a.changeStatus(ctx, forgetReport)
		a.cached = deleteRefused{k8sClient, keptObject}
		a.requestDelete(ctx)
		a.expectRetry(ctx)
		a.expectReport(ctx, true, fromSpec)
	})

	Context("when objects left the render and stay", func() {
		// leftBehind returns the note of the one event that names them.
		leftBehind := func(ctx context.Context, a *pruneApp) string {
			GinkgoHelper()
			a.drop(ctx)
			sent := a.sent.withReason(status.LeftBehindReason)
			Expect(sent).To(HaveLen(1))
			Expect(sent[0].eventType).To(Equal(corev1.EventTypeNormal))
			Expect(sent[0].note).To(ContainSubstring(droppedObject))
			return sent[0].note
		}
		// What the event says of spec.prune when spec.prune is the cause.
		const specIsTheCause = `spec\.prune (is|says|=)`

		It("has an event that names spec.prune when it kept them", func(ctx SpecContext) {
			a := installPruneApp(ctx, kind, createMarkedNamespace(ctx, pruneMark("true")), withPrune(new(false)))
			note := leftBehind(ctx, a)
			Expect(note).To(MatchRegexp(specIsTheCause))
			Expect(note).NotTo(ContainSubstring(pruneAnnotation))
		})

		DescribeTable("has an event that names the annotation and the namespace when they kept them",
			func(ctx SpecContext, prune *bool) {
				ns := createMarkedNamespace(ctx, pruneMark("false"))
				note := leftBehind(ctx, installPruneApp(ctx, kind, ns, withPrune(prune)))
				Expect(note).To(And(ContainSubstring(pruneAnnotation), ContainSubstring(ns)))
				Expect(note).NotTo(MatchRegexp(specIsTheCause))
			},
			Entry("against spec.prune true", new(true)),
			Entry("with spec.prune not set", nil),
		)

		It("has an event that blames no setting when none is made", func(ctx SpecContext) {
			ns := createMarkedNamespace(ctx, nil)
			note := leftBehind(ctx, installPruneApp(ctx, kind, ns))
			Expect(note).NotTo(MatchRegexp(specIsTheCause))
			Expect(note).NotTo(ContainSubstring("on the namespace " + ns + " is"))
		})
	})
}

func describeWrongPruneMark(kind string) {
	message := func(ctx context.Context, a *pruneApp) string {
		GinkgoHelper()
		report := *a.fields(ctx).report
		Expect(report).NotTo(BeNil(), "status.prune is written")
		Expect(report.Value).To(BeFalse())
		return report.Message
	}

	DescribeTable("has a message that names the annotation, the value and the namespace until it is corrected",
		func(ctx SpecContext, prune *bool, from string) {
			ns := createMarkedNamespace(ctx, pruneMark("ture"))
			a := installPruneApp(ctx, kind, ns, withPrune(prune))
			Expect(message(ctx, a)).To(And(
				ContainSubstring(pruneAnnotation), ContainSubstring("ture"), ContainSubstring(ns)))
			Expect((*a.fields(ctx).report).From).To(Equal(from))

			markPrune(ctx, ns, new("false"))
			a.reconcile(ctx)
			Expect(message(ctx, a)).To(BeEmpty())
		},
		Entry("with spec.prune true", new(true), fromNamespace),
		Entry("with spec.prune not set", nil, fromNamespace),
		Entry("with spec.prune false", new(false), fromSpec),
	)

	It("shows the beginning of a value of 100 kilobytes", func(ctx SpecContext) {
		// Three bytes a character: a cut between bytes would break one.
		value := "begin-" + strings.Repeat("€", 100*1024/3)
		a := installPruneApp(ctx, kind, createMarkedNamespace(ctx, pruneMark(value)))
		shown := message(ctx, a)
		Expect(shown).To(ContainSubstring("begin-€"))
		Expect(strings.Count(shown, "€")).To(BeNumerically("<=", 64-len("begin-")), "at most 64 characters of the value")
		Expect(shown).NotTo(ContainSubstring(string(utf8.RuneError)))
		sent := a.sent.withReason(invalidMarkEventReason)
		Expect(sent).To(HaveLen(1))
		Expect(len(sent[0].note)).To(BeNumerically("<=", status.EventNoteLimit))
	})

	It("has one warning for each wrong value", func(ctx SpecContext) {
		ns := createMarkedNamespace(ctx, pruneMark("ture"))
		a := installPruneApp(ctx, kind, ns)
		a.reconcile(ctx)

		sent := a.sent.withReason(invalidMarkEventReason)
		Expect(sent).To(HaveLen(1))
		Expect(sent[0].eventType).To(Equal(corev1.EventTypeWarning))
		Expect(sent[0].action).To(Equal("Prune"))
		Expect(sent[0].note).To(And(
			ContainSubstring(pruneAnnotation), ContainSubstring("ture"), ContainSubstring(ns)))

		a.change(ctx, withPrune(new(false)))
		a.reconcile(ctx)
		Expect(a.sent.withReason(invalidMarkEventReason)).To(HaveLen(1), "the wrong value is the same")

		markPrune(ctx, ns, new("yes"))
		a.reconcile(ctx)
		a.reconcile(ctx)
		sent = a.sent.withReason(invalidMarkEventReason)
		Expect(sent).To(HaveLen(2))
		Expect(sent[1].note).To(ContainSubstring("yes"))
	})

	It("has one warning for each annotation when both are wrong", func(ctx SpecContext) {
		ns := createMarkedNamespace(ctx, map[string]string{suspendAnnotation: "ture", pruneAnnotation: "ture"})
		a := newPruneApp(ctx, kind, ns, ns)
		for range 3 {
			a.reconcile(ctx)
		}

		sent := a.sent.withReason(invalidMarkEventReason)
		Expect(sent).To(HaveLen(2))
		notes := map[string]string{}
		for _, e := range sent {
			notes[e.action] = e.note
		}
		Expect(notes).To(And(
			HaveKeyWithValue("Suspend", ContainSubstring(suspendAnnotation)),
			HaveKeyWithValue("Prune", ContainSubstring(pruneAnnotation))))
	})
}

// The manager-driven proof of the watch on namespaces. Nothing is reconciled
// again within the hour, so a report that changes within seconds came from the
// watch.
var _ = Describe("the prune annotation of a namespace reaches its apps (manager-driven)", func() {
	const (
		soon = 10 * time.Second
		poll = 50 * time.Millisecond
	)

	start := func(a *pruneApp) {
		GinkgoHelper()
		mgr, err := ctrl.NewManager(cfg, ctrl.Options{
			Scheme:                 scheme.Scheme,
			Metrics:                metricsserver.Options{BindAddress: "0"},
			HealthProbeBindAddress: "0",
			Controller:             config.Controller{SkipNameValidation: new(true)},
		})
		Expect(err).NotTo(HaveOccurred())
		a.cached, a.live = mgr.GetClient(), mgr.GetAPIReader()
		switch r := a.reconciler().(type) {
		case *ModuleInstanceReconciler:
			r.ClaimSources = providerclaim.Sources{Catalogs: kernel.New(), Store: platformstore.NewStore()}
			r.ResourceManager = apply.NewResourceManager(mgr.GetClient(), "opm-controller")
			r.EventRecorder = events.NewFakeRecorder(1024)
			Expect(r.SetupWithManager(mgr)).To(Succeed())
		case *ModulePackageReconciler:
			r.ResourceManager = apply.NewResourceManager(mgr.GetClient(), "opm-controller")
			r.EventRecorder = events.NewFakeRecorder(1024)
			Expect(r.SetupWithManager(mgr)).To(Succeed())
		}

		mgrCtx, cancelMgr := context.WithCancel(context.Background())
		stopped := make(chan struct{})
		go func() {
			defer GinkgoRecover()
			defer close(stopped)
			Expect(mgr.Start(mgrCtx)).To(Succeed())
		}()
		DeferCleanup(func() {
			cancelMgr()
			Eventually(stopped).WithTimeout(time.Minute).Should(BeClosed())
		})
	}

	for _, kind := range []string{instanceKind, packageKind} {
		It("updates status.prune of a Ready "+kind+" and writes none of its objects", func(ctx SpecContext) {
			ns := createMarkedNamespace(ctx, nil)
			a := newPruneApp(ctx, kind, ns, ns)
			start(a)
			eventuallyReports := func(value bool, from, message string) {
				GinkgoHelper()
				Eventually(func() *releasesv1alpha1.PruneStatus {
					return *a.fields(ctx).report
				}).WithTimeout(soon).WithPolling(poll).Should(HaveValue(And(
					HaveField("Value", value), HaveField("From", from), HaveField("Message", ContainSubstring(message)))))
			}
			versions := func() []string {
				GinkgoHelper()
				out := make([]string, 0, 2)
				for _, name := range []string{keptObject, droppedObject} {
					var cm corev1.ConfigMap
					Expect(k8sClient.Get(ctx, client.ObjectKey{Namespace: ns, Name: name}, &cm)).To(Succeed())
					out = append(out, string(cm.UID)+cm.ResourceVersion)
				}
				return out
			}
			Eventually(func(g Gomega) {
				g.Expect(a.fields(ctx).conditions).To(ContainElement(And(
					HaveField("Type", status.ReadyCondition), HaveField("Status", BeEquivalentTo("True")))))
			}).WithTimeout(soon).WithPolling(poll).Should(Succeed())
			before := versions()
			eventuallyReports(false, fromDefault, "")

			// "false" and no annotation both keep, and are not the same: the
			// report names what decided.
			markPrune(ctx, ns, new("false"))
			eventuallyReports(false, fromNamespace, "")
			markPrune(ctx, ns, new("true"))
			eventuallyReports(true, fromNamespace, "")
			markPrune(ctx, ns, new("ture"))
			eventuallyReports(false, fromNamespace, "ture")
			markPrune(ctx, ns, new("yes"))
			eventuallyReports(false, fromNamespace, "yes")
			markPrune(ctx, ns, nil)
			eventuallyReports(false, fromDefault, "")

			Expect(versions()).To(Equal(before))
			a.expectReady(ctx)
		})
	}
})
