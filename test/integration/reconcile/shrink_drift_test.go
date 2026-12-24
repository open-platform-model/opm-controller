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

package reconcile_test

import (
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	corev1 "k8s.io/api/core/v1"
	apimeta "k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/tools/events"
	ctrl "sigs.k8s.io/controller-runtime"

	releasesv1alpha1 "github.com/open-platform-model/opm-controller/api/v1alpha1"
	opmreconcile "github.com/open-platform-model/opm-controller/internal/reconcile"
	"github.com/open-platform-model/opm-controller/internal/status"
)

// driftCondition returns the instance's Drifted condition, or nil.
func driftCondition(nn types.NamespacedName) *metav1.Condition {
	var mi releasesv1alpha1.ModuleInstance
	Expect(k8sClient.Get(ctx, nn, &mi)).To(Succeed())
	return apimeta.FindStatusCondition(mi.Status.Conditions, status.DriftedCondition)
}

// mutateSidecar changes the applied ConfigMap out of band, which is genuine
// drift: the cluster moved away from what the controller asserts.
func mutateSidecar(name string) {
	var cm corev1.ConfigMap
	nn := types.NamespacedName{Name: name, Namespace: namespace}
	Expect(k8sClient.Get(ctx, nn, &cm)).To(Succeed())
	cm.Data["payload"] = "tampered"
	Expect(k8sClient.Update(ctx, &cm)).To(Succeed())
}

var _ = Describe("Reconcile Drift Of A Refused Upgrade", func() {
	// Drift means the cluster diverged from what the controller asserts. While
	// an upgrade is refused the controller asserts nothing of the new render, so
	// it compares nothing and corrects nothing.
	It("runs no drift check and corrects nothing while the upgrade is refused", func() {
		providerName := "drift-refused-mr"
		claimName := namespace + "." + providerName
		consumer := demandContracts("drift-refused-consumer-mr", contractBackup)

		storeClaim(claimName, providerName, contractStorage, contractBackup)
		createModuleInstance(providerName)
		nn := types.NamespacedName{Name: providerName, Namespace: namespace}

		params := reconcileParams()
		params.EventRecorder = events.NewFakeRecorder(30)
		params.APIReader = k8sClient
		params.ClaimSources = shrinkClaimSources(contractStorage, contractBackup)
		ensureFinalizer(params, nn)

		By("the provider is applied with both contracts")
		params.Renderer = &stubRenderer{result: providerRenderResult(
			claimName, providerName, contractStorage, contractBackup,
		)}
		Expect(reconcileInstance(params, nn)).To(Succeed())

		By("an applied object is changed by hand and the upgrade that drops a contract is refused")
		mutateSidecar(providerName + "-cm")
		params.Renderer = &stubRenderer{result: providerRenderResult(
			claimName, providerName, contractStorage,
		)}
		for range 2 {
			result, err := opmreconcile.ReconcileModuleInstance(ctx, params, ctrl.Request{NamespacedName: nn})
			Expect(err).NotTo(HaveOccurred())
			Expect(result.RequeueAfter).To(BeNumerically(">", 0))
		}

		var cm corev1.ConfigMap
		Expect(k8sClient.Get(ctx,
			types.NamespacedName{Name: providerName + "-cm", Namespace: namespace}, &cm)).To(Succeed())
		Expect(cm.Data).To(HaveKeyWithValue("payload", "tampered"))
		Expect(driftCondition(nn)).To(BeNil())

		cleanupShrinkFixtures(claimName, providerName, nn, consumer)
	})

	// The skipped check is a property of the refusal, not of the claim.
	It("compares again once the upgrade goes through", func() {
		providerName := "drift-returns-mr"
		claimName := namespace + "." + providerName
		consumer := demandContracts("drift-returns-consumer-mr", contractBackup)

		storeClaim(claimName, providerName, contractStorage, contractBackup)
		createModuleInstance(providerName)
		nn := types.NamespacedName{Name: providerName, Namespace: namespace}

		params := reconcileParams()
		params.EventRecorder = events.NewFakeRecorder(30)
		params.APIReader = k8sClient
		params.ClaimSources = shrinkClaimSources(contractStorage)
		params.Renderer = &stubRenderer{result: providerRenderResult(
			claimName, providerName, contractStorage,
		)}
		ensureFinalizer(params, nn)

		_, err := opmreconcile.ReconcileModuleInstance(ctx, params, ctrl.Request{NamespacedName: nn})
		Expect(err).NotTo(HaveOccurred())

		By("the dependent releases the contract, so the upgrade goes through")
		var dependent releasesv1alpha1.ModuleInstance
		Expect(k8sClient.Get(ctx, consumer, &dependent)).To(Succeed())
		dependent.Status.RequiredContracts = nil
		Expect(k8sClient.Status().Update(ctx, &dependent)).To(Succeed())

		_, err = opmreconcile.ReconcileModuleInstance(ctx, params, ctrl.Request{NamespacedName: nn})
		Expect(err).NotTo(HaveOccurred())

		By("the claim is tampered with out of band")
		var claim releasesv1alpha1.TransformerRegistration
		Expect(k8sClient.Get(ctx, types.NamespacedName{Name: claimName}, &claim)).To(Succeed())
		claim.Spec.Version = "9.9.9"
		Expect(k8sClient.Update(ctx, &claim)).To(Succeed())

		_, err = opmreconcile.ReconcileModuleInstance(ctx, params, ctrl.Request{NamespacedName: nn})
		Expect(err).NotTo(HaveOccurred())

		By("the claim is back in the comparison and its drift is reported")
		drifted := driftCondition(nn)
		Expect(drifted).NotTo(BeNil())
		Expect(drifted.Status).To(Equal(metav1.ConditionTrue))

		cleanupShrinkFixtures(claimName, providerName, nn, consumer)
	})
})
