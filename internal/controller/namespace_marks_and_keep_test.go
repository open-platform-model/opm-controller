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

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/open-platform-model/opm-controller/internal/status"
)

// keepAnnotation is written out, because it is what a user types.
const keepAnnotation = "opmodel.dev/keep"

// markDropped writes the keep annotation on droppedObject as `kubectl annotate`
// does.
func (a *pruneApp) markDropped(ctx context.Context) {
	GinkgoHelper()
	cm := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Name: droppedObject, Namespace: a.objects.into}}
	Expect(k8sClient.Patch(ctx, cm, client.RawPatch(types.MergePatchType,
		fmt.Appendf(nil, `{"metadata":{"annotations":{%q:"true"}}}`, keepAnnotation)),
		client.FieldOwner("kubectl-annotate"))).To(Succeed())
}

// The annotations of a namespace speak for every object of its apps, the keep
// annotation for one object. Whichever asks for the object to stay wins.
var _ = Describe("An object that is marked to stay, in a namespace with an annotation", func() {
	for _, kind := range []string{instanceKind, packageKind} {
		Context("of a "+kind, func() { describeKeepBesideNamespaceMarks(kind) })
	}
})

func describeKeepBesideNamespaceMarks(kind string) {
	It("stays when its app is deleted and the namespace lets the others go", func(ctx SpecContext) {
		a := installPruneApp(ctx, kind, createMarkedNamespace(ctx, pruneMark("true")))
		a.markDropped(ctx)
		a.requestDelete(ctx)
		a.reconcileUntilGone(ctx)

		a.expectDeleted(ctx, keptObject)
		a.expectStays(ctx, droppedObject)
		sent := a.sent.withReason(status.LeftBehindReason)
		Expect(sent).To(HaveLen(1))
		Expect(sent[0].note).To(And(ContainSubstring(droppedObject), ContainSubstring(keepAnnotation)))
		Expect(sent[0].note).NotTo(ContainSubstring(pruneAnnotation))
	})

	It("stays when a new version no longer has it and the namespace lets such objects go", func(ctx SpecContext) {
		a := installPruneApp(ctx, kind, createMarkedNamespace(ctx, pruneMark("true")))
		a.markDropped(ctx)
		a.drop(ctx)

		a.expectReady(ctx)
		a.expectStays(ctx, keptObject, droppedObject)
		Expect(a.tracked(ctx)).To(Equal([]string{keptObject}))
		sent := a.sent.withReason(status.LeftBehindReason)
		Expect(sent).To(HaveLen(1))
		Expect(sent[0].note).To(ContainSubstring(keepAnnotation))
	})

	It("is named once, with the annotation of the namespace, when both are a reason to stay", func(ctx SpecContext) {
		a := installPruneApp(ctx, kind, createMarkedNamespace(ctx, pruneMark("false")), withPrune(new(true)))
		a.markDropped(ctx)
		a.drop(ctx)

		a.expectReady(ctx)
		a.expectStays(ctx, keptObject, droppedObject)
		sent := a.sent.withReason(status.LeftBehindReason)
		Expect(sent).To(HaveLen(1))
		Expect(sent[0].note).To(And(ContainSubstring(droppedObject), ContainSubstring(pruneAnnotation)))
	})

	It("keeps a mark that somebody set while the namespace was suspended", func(ctx SpecContext) {
		ns := createMarkedNamespace(ctx, pruneMark("true"))
		a := installPruneApp(ctx, kind, ns)
		annotateNamespace(ctx, ns, new("true"))
		a.markDropped(ctx)
		a.drop(ctx)
		a.expectStays(ctx, keptObject, droppedObject)
		Expect(a.tracked(ctx)).To(ContainElement(droppedObject), "a suspended app lets nothing go")

		annotateNamespace(ctx, ns, nil)
		a.reconcile(ctx)
		a.expectReady(ctx)
		a.expectStays(ctx, keptObject, droppedObject)
		Expect(a.tracked(ctx)).To(Equal([]string{keptObject}))
	})
}
