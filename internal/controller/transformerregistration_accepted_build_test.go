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

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/open-platform-model/library/opm/helper/platformmodule"
	"github.com/open-platform-model/library/opm/platform"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/tools/events"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/event"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	releasesv1alpha1 "github.com/open-platform-model/opm-controller/api/v1alpha1"
	platformstore "github.com/open-platform-model/opm-controller/internal/platform"
	"github.com/open-platform-model/opm-controller/internal/status"
)

// editClaim applies a spec edit to the stored claim and returns it as stored.
func editClaim(
	ctx context.Context,
	name string,
	edit func(*releasesv1alpha1.TransformerRegistrationSpec),
) releasesv1alpha1.TransformerRegistration {
	GinkgoHelper()
	var claim releasesv1alpha1.TransformerRegistration
	Expect(k8sClient.Get(ctx, types.NamespacedName{Name: name}, &claim)).To(Succeed())
	edit(&claim.Spec)
	Expect(k8sClient.Update(ctx, &claim)).To(Succeed())
	return claim
}

// deferJudgement reconciles the claim with no generated platform, so no
// verdict can be reached.
func deferJudgement(ctx context.Context, name string) releasesv1alpha1.TransformerRegistration {
	GinkgoHelper()
	r := &TransformerRegistrationReconciler{
		Client:        k8sClient,
		Scheme:        k8sClient.Scheme(),
		EventRecorder: events.NewFakeRecorder(10),
		Store:         platformstore.NewStore(),
	}
	return judge(ctx, r, name)
}

// holdPackage puts a generated package into the reconciler's store: the given
// built platform, under an identity that names the claim coordinates it took.
func holdPackage(r *TransformerRegistrationReconciler, p *platform.Platform, claims ...platformstore.ClaimCoordinate) {
	GinkgoHelper()
	r.Store.SetGenerated(platformstore.Generated{
		Identity: platformstore.NewPackageIdentity(1, claims),
		Dir:      platformDirWith(map[string]string{"opmodel.dev/core@v1": "v1.0.0"}),
		Platform: p,
	})
}

// storedAcceptedBuild reads status.acceptedCatalog as the API server holds it,
// nil when the claim carries none.
func storedAcceptedBuild(ctx context.Context, name string) map[string]string {
	GinkgoHelper()
	claim := &unstructured.Unstructured{}
	claim.SetGroupVersionKind(releasesv1alpha1.GroupVersion.WithKind(claimKind))
	Expect(k8sClient.Get(ctx, client.ObjectKey{Name: name}, claim)).To(Succeed())
	build, _, err := unstructured.NestedStringMap(claim.Object, "status", "acceptedCatalog")
	Expect(err).NotTo(HaveOccurred())
	return build
}

// expectPlatformBuild asserts the one build the Platform takes from the claim,
// through each of its three reads.
func expectPlatformBuild(claim releasesv1alpha1.TransformerRegistration, catalogPath, version string) {
	GinkgoHelper()
	coordinate := platformstore.ClaimCoordinate{Catalog: catalogPath, Version: version}

	contributed, contributes := claimContribution(&claim)
	Expect(contributes).To(BeTrue())
	Expect(contributed).To(Equal(coordinate))

	claims := []releasesv1alpha1.TransformerRegistration{claim}
	Expect(claimCoordinates(claims)).To(Equal([]platformstore.ClaimCoordinate{coordinate}))
	Expect(platformEntries(&releasesv1alpha1.Platform{}, claims)).To(Equal(
		[]platformmodule.Entry{{Path: catalogPath, Version: version, Enable: true}}))
}

var _ = Describe("TransformerRegistration: the build of the last acceptance", func() {
	var (
		ctx                 context.Context
		namespace, catalog  string
		contract            string
		accepted            releasesv1alpha1.TransformerRegistration
		newVersion          = func(s *releasesv1alpha1.TransformerRegistrationSpec) { s.Version = "9.9.9" }
		acceptAsItNowStands = func() releasesv1alpha1.TransformerRegistration {
			return judge(ctx, acceptanceReconciler(&stubCatalogs{cat: providerCatalog(contract)}), accepted.Name)
		}
	)

	BeforeEach(func() {
		ctx = context.Background()
		namespace = nextClaimNamespace()
		catalog = claimCatalogFor(namespace)
		contract = claimContract(namespace)
		accepted = activatedClaim(ctx, namespace, contract)
	})

	It("records the accepted build on the claim", func() {
		Expect(storedAcceptedBuild(ctx, accepted.Name)).To(Equal(map[string]string{
			"catalog": catalog, "version": "1.0.0",
		}))
	})

	It("stays in the platform while an edit is not judged", func() {
		edited := editClaim(ctx, accepted.Name, newVersion)
		expectPlatformBuild(edited, catalog, "1.0.0")

		deferred := deferJudgement(ctx, accepted.Name)
		Expect(deferred.Status.Accepted).To(BeTrue())
		Expect(deferred.Status.ObservedGeneration).To(Equal(deferred.Generation))
		expectPlatformBuild(deferred, catalog, "1.0.0")
	})

	It("wakes the platform when the acceptance moves, not on the edit", func() {
		p := claimContributionPredicate()
		edited := editClaim(ctx, accepted.Name, newVersion)
		Expect(p.Update(event.UpdateEvent{ObjectOld: &accepted, ObjectNew: &edited})).To(BeFalse())

		judged := acceptAsItNowStands()
		Expect(p.Update(event.UpdateEvent{ObjectOld: &edited, ObjectNew: &judged})).To(BeTrue())
		expectPlatformBuild(judged, catalog, "9.9.9")
	})

	It("does not hold an edit whose first judgement was deferred", func() {
		editClaim(ctx, accepted.Name, newVersion)
		deferJudgement(ctx, accepted.Name)

		result, after, _ := rejudge(ctx, &stubCatalogs{err: unreachableErr()}, accepted.Name)

		expectRefused(result, after)
	})

	It("is cleared by a refusal and set again by the next acceptance", func() {
		editClaim(ctx, accepted.Name, newVersion)
		_, refused, _ := rejudge(ctx, &stubCatalogs{cat: providerCatalog()}, accepted.Name)
		Expect(refused.Status.Accepted).To(BeFalse())
		Expect(storedAcceptedBuild(ctx, accepted.Name)).To(BeNil())

		Expect(acceptAsItNowStands().Status.Accepted).To(BeTrue())
		Expect(storedAcceptedBuild(ctx, accepted.Name)).To(Equal(map[string]string{
			"catalog": catalog, "version": "9.9.9",
		}))
	})

	It("keeps holding its catalog against a second claim while an edit is not judged", func() {
		moved := claimContract(namespace + "-moved")
		editClaim(ctx, accepted.Name, func(s *releasesv1alpha1.TransformerRegistrationSpec) {
			s.Catalog = claimCatalogFor(namespace + "-moved")
			s.Provides = []string{moved}
		})

		other := nextClaimNamespace()
		second := createClaimListing(ctx, other, catalog, contract)
		ownProvidedInventory(ctx, other, second.Name)
		_, judged, _ := rejudge(ctx, &stubCatalogs{cat: providerCatalog(contract)}, second.Name)

		Expect(judged.Status.Accepted).To(BeFalse())
		Expect(readyOf(judged).Reason).To(Equal(status.DuplicateClaimReason))
		Expect(readyOf(judged).Message).To(ContainSubstring(accepted.Name))
	})

	Context("moved to another catalog with the same contracts", func() {
		var target string

		// judgeAgainstHeld judges the claim against a platform whose package
		// still takes the accepted build from the claim, beside the given
		// further providers of the contract.
		judgeAgainstHeld := func(further ...string) releasesv1alpha1.TransformerRegistration {
			GinkgoHelper()
			byEntry := map[string][]string{catalog: {contract}}
			for _, entry := range further {
				byEntry[entry] = []string{contract}
			}
			r := acceptanceReconciler(&stubCatalogs{cat: providerCatalog(contract)})
			holdPackage(r, platformProviding(byEntry),
				platformstore.ClaimCoordinate{Catalog: catalog, Version: "1.0.0"})
			return judge(ctx, r, accepted.Name)
		}

		subscribe := func(enable bool) {
			GinkgoHelper()
			plat := &releasesv1alpha1.Platform{
				ObjectMeta: metav1.ObjectMeta{Name: platformSingletonName},
				Spec: releasesv1alpha1.PlatformSpec{
					Type: "kubernetes",
					Registry: map[string]releasesv1alpha1.Subscription{
						catalog: {Version: "1.0.0", Enable: &enable},
					},
				},
			}
			Expect(k8sClient.Create(ctx, plat)).To(Succeed())
			DeferCleanup(deletePlatform)
		}

		BeforeEach(func() {
			target = claimCatalogFor(namespace + "-next")
			editClaim(ctx, accepted.Name, func(s *releasesv1alpha1.TransformerRegistrationSpec) {
				s.Catalog = target
			})
		})

		It("is accepted at the first judgement, and stays so before the platform is rebuilt", func() {
			for range 2 {
				judged := judgeAgainstHeld()
				Expect(judged.Status.Accepted).To(BeTrue())
				Expect(storedAcceptedBuild(ctx, accepted.Name)).To(HaveKeyWithValue("catalog", target))
			}
		})

		It("is accepted when the subscription of the old catalog is disabled", func() {
			subscribe(false)
			Expect(judgeAgainstHeld().Status.Accepted).To(BeTrue())
		})

		It("is refused when the old catalog is also an enabled subscription", func() {
			subscribe(true)
			judged := judgeAgainstHeld()
			Expect(judged.Status.Accepted).To(BeFalse())
			Expect(readyOf(judged).Reason).To(Equal(status.ContractSubscribedReason))
			Expect(readyOf(judged).Message).To(ContainSubstring(catalog))
		})

		It("is refused when another entry provides the contract", func() {
			other := claimCatalogFor(namespace + "-other")
			judged := judgeAgainstHeld(other)
			Expect(readyOf(judged).Reason).To(Equal(status.ContractSubscribedReason))
			Expect(readyOf(judged).Message).To(ContainSubstring(other))
		})

		It("is refused when another claim contributes the old catalog too", func() {
			second := storeActiveClaim(namespace+".second", catalog, "1.0.0")
			DeferCleanup(func() { Expect(k8sClient.Delete(ctx, second)).To(Succeed()) })

			judged := judgeAgainstHeld()
			Expect(readyOf(judged).Reason).To(Equal(status.ContractClaimedReason))
			Expect(readyOf(judged).Message).To(ContainSubstring(second.Name))
		})
	})

	It("is refused an edit that needs a newer shared catalog than the platform has", func() {
		edited := editClaim(ctx, accepted.Name, newVersion)
		expectPlatformBuild(edited, catalog, "1.0.0")

		r := buildCompatReconciler(
			requiringCatalog(map[string]string{"opmodel.dev/catalogs/opm@v4": "v4.2.0"}, contract),
			map[string]string{"opmodel.dev/catalogs/opm@v4": "v4.1.0"})
		judged := judge(ctx, r, accepted.Name)

		Expect(judged.Status.Accepted).To(BeFalse())
		Expect(readyOf(judged).Reason).To(Equal(status.BuildIncompatibleReason))
		Expect(storedAcceptedBuild(ctx, accepted.Name)).To(BeNil())
	})

	It("is read from the spec on a claim accepted before it was recorded", func() {
		name := accepted.Name
		var stored releasesv1alpha1.TransformerRegistration
		Expect(k8sClient.Get(ctx, types.NamespacedName{Name: name}, &stored)).To(Succeed())
		Expect(k8sClient.Status().Patch(ctx, &stored,
			client.RawPatch(types.MergePatchType, []byte(`{"status":{"acceptedCatalog":null}}`)))).To(Succeed())

		expectPlatformBuild(editClaim(ctx, name, newVersion), catalog, "9.9.9")

		_, err := acceptanceReconciler(&stubCatalogs{cat: providerCatalog(contract)}).
			Reconcile(ctx, reconcile.Request{NamespacedName: types.NamespacedName{Name: name}})
		Expect(err).NotTo(HaveOccurred())
		Expect(storedAcceptedBuild(ctx, name)).To(HaveKeyWithValue("version", "9.9.9"))
	})
})
