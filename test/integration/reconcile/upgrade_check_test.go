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
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"cuelang.org/go/cue/cuecontext"
	appsv1 "k8s.io/api/apps/v1"
	apimeta "k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/tools/events"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/open-platform-model/library/opm/catalog"
	oerrors "github.com/open-platform-model/library/opm/errors"
	"github.com/open-platform-model/library/opm/k8s/labels"
	"github.com/open-platform-model/library/opm/kernel"
	"github.com/open-platform-model/library/opm/module"
	"github.com/open-platform-model/library/opm/platform"

	releasesv1alpha1 "github.com/open-platform-model/opm-controller/api/v1alpha1"
	platformstore "github.com/open-platform-model/opm-controller/internal/platform"
	"github.com/open-platform-model/opm-controller/internal/providerclaim"
	opmreconcile "github.com/open-platform-model/opm-controller/internal/reconcile"
	"github.com/open-platform-model/opm-controller/internal/render"
	"github.com/open-platform-model/opm-controller/internal/status"
)

const (
	// The Ready reasons of the check that runs before a provider is applied.
	upgradeRefusedReason = "ProviderUpgradeRefused"
	upgradePendingReason = "ProviderUpgradePending"

	oldImage = "example.com/provider:1"
	newImage = "example.com/provider:2"

	// platformCore is the core build the stub platform resolved. A catalog
	// requiring a newer one is refused as BuildIncompatible.
	platformCore = "v1.0.0"
)

// versionedCatalogs answers an acquisition by catalog version and counts the
// acquisitions.
type versionedCatalogs struct {
	byVersion map[string]*catalog.Catalog
	err       error
	calls     int
}

func (c *versionedCatalogs) AcquireCatalogFromRegistry(
	_ context.Context, _, version string,
) (*catalog.Catalog, error) {
	c.calls++
	if c.err != nil {
		return nil, c.err
	}
	cat, ok := c.byVersion[version]
	if !ok {
		return nil, fmt.Errorf("catalog version %s not found", version)
	}
	return cat, nil
}

// stubCatalog implements the named contracts and requires core at the given
// build.
func stubCatalog(core string, contracts ...string) *catalog.Catalog {
	var body strings.Builder
	body.WriteString(`kind: "Catalog"
metadata: {
	modulePath: "opmodel.dev/catalogs/example@v1"
	version:    "1.0.0"
	fqn:        "opmodel.dev/catalogs/example@v1"
}
#transformers: "opmodel.dev/catalogs/example/transformers/adapter@1.0.0": requiredTraits: {
`)
	for _, contract := range contracts {
		fmt.Fprintf(&body, "\t%q: fulfilment: \"provider\"\n", contract)
	}
	body.WriteString("}\n")

	v := cuecontext.New().CompileString(body.String())
	Expect(v.Err()).NotTo(HaveOccurred())
	cat, err := catalog.NewCatalogFromValue(v)
	Expect(err).NotTo(HaveOccurred())

	const root = "/synthetic/catalog"
	cat.Source = &module.Source{Root: root, Overlay: map[string][]byte{
		filepath.Join(root, "cue.mod", "module.cue"): fmt.Appendf(nil,
			"module: \"opmodel.dev/catalogs/example@v1\"\nlanguage: version: \"v0.17.0\"\n"+
				"deps: \"opmodel.dev/core@v1\": v: %q\n", core),
	}}
	return cat
}

// stubPlatformStore holds a built platform that resolved platformCore and
// whose registry provides no contract.
func stubPlatformStore() *platformstore.Store {
	dir := GinkgoT().TempDir()
	Expect(os.MkdirAll(filepath.Join(dir, "cue.mod"), 0o750)).To(Succeed())
	Expect(os.WriteFile(filepath.Join(dir, "cue.mod", "module.cue"), fmt.Appendf(nil,
		"module: \"opmodel.dev/platforms/cluster@v0\"\nlanguage: version: \"v0.17.0\"\n"+
			"deps: \"opmodel.dev/core@v1\": v: %q\n", platformCore), 0o600)).To(Succeed())

	v := cuecontext.New().CompileString(`kind: "Platform"
type: "kubernetes"
metadata: name: "cluster"
#composedTransformers: {}
#contracts: {
	providedBy: {}
	definedBy: {}
	requiredBy: {}
	unfulfilled: []
	overSubscribed: []
	comparable: []
	fulfilled:     true
	routable:      true
	discriminated: true
}
`)
	Expect(v.Err()).NotTo(HaveOccurred())
	built, err := platform.NewPlatformFromValue(v)
	Expect(err).NotTo(HaveOccurred())

	store := platformstore.NewStore()
	store.SetGenerated(platformstore.Generated{
		Identity: platformstore.NewPackageIdentity(1, nil),
		Dir:      dir,
		Platform: built,
	})
	return store
}

// providerDeployment is the provider's software.
func providerDeployment(name, image string) *kernel.Compiled {
	v := cuecontext.New().CompileString(fmt.Sprintf(`{
	apiVersion: "apps/v1"
	kind:       "Deployment"
	metadata: {
		name:      %q
		namespace: %q
		labels: {
			%q: %q
			%q: %q
			%q: %q
		}
	}
	spec: {
		selector: matchLabels: app: %q
		template: {
			metadata: labels: app: %q
			spec: containers: [{name: "provider", image: %q}]
		}
	}
}`, name, namespace,
		labels.ManagedBy, labels.ManagedByController,
		labels.ModuleInstanceNamespace, namespace,
		labels.ModuleInstanceUUID, stubInstanceUUID,
		name, name, image))
	Expect(v.Err()).NotTo(HaveOccurred())
	return compiledObject(v, name, "software")
}

// providerFixture is one installed provider: its accepted and active claim,
// its Deployment and the committed inventory of both.
type providerFixture struct {
	name, claim string
	nn          types.NamespacedName
	params      *opmreconcile.ModuleInstanceParams
	catalogs    *versionedCatalogs
	events      *events.FakeRecorder
}

func (f *providerFixture) render(version, image string, demands []string, provides ...string) {
	f.params.Renderer = &stubRenderer{result: &render.RenderResult{
		Resources: []*kernel.Compiled{
			claimResource(f.claim, f.name, version, provides...),
			providerDeployment(f.name, image),
		},
		RequiredContracts: demands,
	}}
}

// renderWithoutClaim renders the provider's software alone.
func (f *providerFixture) renderWithoutClaim(image string) {
	f.params.Renderer = &stubRenderer{result: &render.RenderResult{
		Resources: []*kernel.Compiled{providerDeployment(f.name, image)},
	}}
}

func (f *providerFixture) reconcile() ctrl.Result {
	result, err := opmreconcile.ReconcileModuleInstance(ctx, f.params, ctrl.Request{NamespacedName: f.nn})
	ExpectWithOffset(1, err).NotTo(HaveOccurred())
	return result
}

func (f *providerFixture) instance() releasesv1alpha1.ModuleInstance {
	var mi releasesv1alpha1.ModuleInstance
	ExpectWithOffset(1, k8sClient.Get(ctx, f.nn, &mi)).To(Succeed())
	return mi
}

func (f *providerFixture) storedClaim() releasesv1alpha1.TransformerRegistration {
	var claim releasesv1alpha1.TransformerRegistration
	ExpectWithOffset(1, k8sClient.Get(ctx, types.NamespacedName{Name: f.claim}, &claim)).To(Succeed())
	return claim
}

func (f *providerFixture) image() string {
	var d appsv1.Deployment
	ExpectWithOffset(1, k8sClient.Get(ctx, f.nn, &d)).To(Succeed())
	return d.Spec.Template.Spec.Containers[0].Image
}

func (f *providerFixture) ready() *metav1.Condition {
	mi := f.instance()
	ready := apimeta.FindStatusCondition(mi.Status.Conditions, status.ReadyCondition)
	ExpectWithOffset(1, ready).NotTo(BeNil())
	return ready
}

// installProvider installs a provider at storedVersion that provides
// contractBackup. Its claim is accepted and active, and the reconcile that
// installs it fetches no catalog, because the claim is unchanged.
func installProvider(name string) *providerFixture {
	f := &providerFixture{
		name:  name,
		claim: namespace + "." + name,
		nn:    types.NamespacedName{Name: name, Namespace: namespace},
		catalogs: &versionedCatalogs{byVersion: map[string]*catalog.Catalog{
			storedVersion:   stubCatalog(platformCore, contractBackup),
			upgradedVersion: stubCatalog("v1.1.0", contractBackup),
			"3.0.0":         stubCatalog(platformCore, contractBackup),
		}},
		events: events.NewFakeRecorder(100),
	}
	storeClaim(f.claim, name, contractBackup)
	createModuleInstance(name)
	f.params = reconcileParams()
	f.params.EventRecorder = f.events
	f.params.APIReader = k8sClient
	f.params.ClaimSources = providerclaim.Sources{Catalogs: f.catalogs, Store: stubPlatformStore()}
	DeferCleanup(func() {
		Expect(client.IgnoreNotFound(k8sClient.Delete(ctx, &appsv1.Deployment{
			ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: namespace},
		}))).To(Succeed())
		Expect(client.IgnoreNotFound(k8sClient.Delete(ctx, &releasesv1alpha1.TransformerRegistration{
			ObjectMeta: metav1.ObjectMeta{Name: f.claim},
		}))).To(Succeed())
		cleanupInstance(f.nn)
	})
	f.render(storedVersion, oldImage, nil, contractBackup)
	ensureFinalizer(f.params, f.nn)
	f.reconcile()
	Expect(f.ready().Status).To(Equal(metav1.ConditionTrue))
	Expect(f.image()).To(Equal(oldImage))
	return f
}

// dependent creates an instance that demands the contracts and removes it
// after the spec.
func dependent(name string, contracts ...string) types.NamespacedName {
	nn := demandContracts(name, contracts...)
	DeferCleanup(func() {
		Expect(client.IgnoreNotFound(k8sClient.Delete(ctx, &releasesv1alpha1.ModuleInstance{
			ObjectMeta: metav1.ObjectMeta{Name: nn.Name, Namespace: nn.Namespace},
		}))).To(Succeed())
	})
	return nn
}

// expectNothingApplied asserts that the software, the claim, the inventory and
// the applied digests are those of the installed version.
func expectNothingApplied(
	f *providerFixture,
	installed releasesv1alpha1.ModuleInstance,
	claim releasesv1alpha1.TransformerRegistration,
) {
	GinkgoHelper()
	Expect(f.image()).To(Equal(oldImage))
	after := f.storedClaim()
	Expect(after.Spec).To(Equal(claim.Spec))
	Expect(after.ResourceVersion).To(Equal(claim.ResourceVersion))
	mi := f.instance()
	Expect(mi.Status.Inventory).To(Equal(installed.Status.Inventory))
	Expect(mi.Status.LastAppliedRenderDigest).To(Equal(installed.Status.LastAppliedRenderDigest))
	Expect(mi.Status.LastAppliedConfigDigest).To(Equal(installed.Status.LastAppliedConfigDigest))
	Expect(mi.Status.LastAppliedSourceDigest).To(Equal(installed.Status.LastAppliedSourceDigest))
	Expect(mi.Status.InstanceUUID).To(Equal(installed.Status.InstanceUUID))
}

var _ = Describe("Check a provider upgrade before anything is applied", func() {
	It("fetches no catalog for an unchanged, accepted claim", func() {
		f := installProvider("check-unchanged-mr")
		f.render(storedVersion, newImage, nil, contractBackup)
		f.reconcile()
		Expect(f.image()).To(Equal(newImage))
		Expect(f.catalogs.calls).To(BeZero())
	})

	It("applies an accepted upgrade", func() {
		f := installProvider("check-accepted-mr")
		dependent("check-accepted-app", contractBackup)
		f.render("3.0.0", newImage, nil, contractBackup)
		f.reconcile()
		Expect(f.ready().Status).To(Equal(metav1.ConditionTrue))
		Expect(f.image()).To(Equal(newImage))
		Expect(f.storedClaim().Spec.Version).To(Equal("3.0.0"))
		Expect(f.catalogs.calls).To(Equal(1))
		Expect(f.ready().Status).To(Equal(metav1.ConditionTrue))
	})

	It("applies nothing of a refused upgrade while an instance depends on the provider", func() {
		f := installProvider("check-refused-mr")
		app := dependent("check-refused-app", contractBackup)
		installed, claim := f.instance(), f.storedClaim()

		f.render(upgradedVersion, newImage, nil, contractBackup)
		Expect(f.reconcile().RequeueAfter).To(BeNumerically(">", 0))

		expectNothingApplied(f, installed, claim)
		ready := f.ready()
		Expect(ready.Status).To(Equal(metav1.ConditionFalse))
		Expect(ready.Reason).To(Equal(upgradeRefusedReason))
		Expect(ready.Message).To(ContainSubstring(f.claim))
		Expect(ready.Message).To(ContainSubstring("BuildIncompatible"))
		Expect(ready.Message).To(ContainSubstring("1 module instance(s)"))
		Expect(ready.Message).To(ContainSubstring(app.Namespace + "/" + app.Name))
		Expect(ready.Message).To(ContainSubstring("nothing of this render was applied"))
		Expect(countBufferedEvents(f.events, upgradeRefusedReason)).To(Equal(1))

		By("a deleted object of the installed version is not restored while the refusal stands")
		Expect(k8sClient.Delete(ctx, &appsv1.Deployment{
			ObjectMeta: metav1.ObjectMeta{Name: f.name, Namespace: namespace},
		})).To(Succeed())
		f.reconcile()
		var d appsv1.Deployment
		Expect(k8sClient.Get(ctx, f.nn, &d)).NotTo(Succeed())

		By("a repaired version goes through with no manual step")
		f.render("3.0.0", newImage, nil, contractBackup)
		f.reconcile()
		Expect(f.ready().Status).To(Equal(metav1.ConditionTrue))
		Expect(f.image()).To(Equal(newImage))
		Expect(f.storedClaim().Spec.Version).To(Equal("3.0.0"))
		Expect(f.ready().Status).To(Equal(metav1.ConditionTrue))
	})

	It("applies a refused upgrade that no instance depends on", func() {
		f := installProvider("check-unused-mr")
		f.render(upgradedVersion, newImage, nil, contractBackup)
		f.reconcile()
		Expect(f.ready().Status).To(Equal(metav1.ConditionTrue))
		Expect(f.image()).To(Equal(newImage))
		Expect(f.storedClaim().Spec.Version).To(Equal(upgradedVersion))
		Expect(f.catalogs.calls).To(BeZero(), "nothing could be lost, so nothing is judged")
	})

	It("needs no verdict for a changed claim that no instance depends on", func() {
		f := installProvider("check-nobody-mr")
		f.catalogs.err = &oerrors.FetchError{Kind: oerrors.FetchUnreachable, Err: errors.New("dial tcp: no route")}
		f.params.ClaimSources.Store = platformstore.NewStore()

		f.render("3.0.0", newImage, nil, contractBackup)
		f.reconcile()
		Expect(f.image()).To(Equal(newImage))
		Expect(f.ready().Status).To(Equal(metav1.ConditionTrue))
		Expect(f.catalogs.calls).To(BeZero())
	})

	It("applies a refused upgrade of a claim that contributes nothing", func() {
		f := installProvider("check-inactive-mr")
		dependent("check-inactive-app", contractBackup)
		claim := f.storedClaim()
		claim.Status.Accepted = false
		claim.Status.Active = false
		Expect(k8sClient.Status().Update(ctx, &claim)).To(Succeed())

		f.render(upgradedVersion, newImage, nil, contractBackup)
		f.reconcile()
		Expect(f.image()).To(Equal(newImage))
		Expect(f.catalogs.calls).To(BeZero())
	})

	DescribeTable("applies nothing while there is no verdict, and retries",
		func(name string, breakIt func(*providerFixture), repair func(*providerFixture)) {
			f := installProvider(name)
			dependent(name+"-app", contractBackup)
			installed, claim := f.instance(), f.storedClaim()
			breakIt(f)
			f.render("3.0.0", newImage, nil, contractBackup)
			Expect(f.reconcile().RequeueAfter).To(BeNumerically("~", opmreconcile.BackoffBaseDelay))

			expectNothingApplied(f, installed, claim)
			ready := f.ready()
			Expect(ready.Status).To(Equal(metav1.ConditionFalse))
			Expect(ready.Reason).To(Equal(upgradePendingReason))
			Expect(ready.Message).To(ContainSubstring("nothing of this render was applied"))

			repair(f)
			f.reconcile()
			Expect(f.ready().Status).To(Equal(metav1.ConditionTrue))
			Expect(f.image()).To(Equal(newImage))
		},
		Entry("the registry is unreachable", "check-outage-mr",
			func(f *providerFixture) {
				f.catalogs.err = &oerrors.FetchError{Kind: oerrors.FetchUnreachable, Err: errors.New("dial tcp: no route")}
			},
			func(f *providerFixture) { f.catalogs.err = nil }),
		Entry("no platform has been generated", "check-noplatform-mr",
			func(f *providerFixture) { f.params.ClaimSources.Store = platformstore.NewStore() },
			func(f *providerFixture) { f.params.ClaimSources.Store = stubPlatformStore() }),
		Entry("the claim sources are not wired", "check-unwired-mr",
			func(f *providerFixture) { f.params.ClaimSources = providerclaim.Sources{} },
			func(f *providerFixture) {
				f.params.ClaimSources = providerclaim.Sources{Catalogs: f.catalogs, Store: stubPlatformStore()}
			}),
	)

	It("does not count the provider's own instance once its new render drops the demand", func() {
		f := installProvider("check-own-mr")
		mi := f.instance()
		mi.Status.RequiredContracts = []string{contractBackup}
		Expect(k8sClient.Status().Update(ctx, &mi)).To(Succeed())

		f.render(upgradedVersion, newImage, nil, contractBackup)
		f.reconcile()
		Expect(f.image()).To(Equal(newImage))
	})

	It("counts the provider's own instance while its new render still demands the contract", func() {
		f := installProvider("check-selfdemand-mr")
		mi := f.instance()
		mi.Status.RequiredContracts = []string{contractBackup}
		Expect(k8sClient.Status().Update(ctx, &mi)).To(Succeed())

		f.render(upgradedVersion, newImage, []string{contractBackup}, contractBackup)
		f.reconcile()
		Expect(f.image()).To(Equal(oldImage))
		Expect(f.ready().Reason).To(Equal(upgradeRefusedReason))
		Expect(f.ready().Message).To(ContainSubstring(namespace + "/" + f.name))
	})

	It("does not check a claim the cluster does not hold yet", func() {
		f := installProvider("check-new-mr")
		claim := f.storedClaim()
		claim.Finalizers = nil
		Expect(k8sClient.Delete(ctx, &claim)).To(Succeed())
		dependent("check-new-app", contractBackup)

		f.render(upgradedVersion, newImage, nil, contractBackup)
		f.reconcile()
		Expect(f.image()).To(Equal(newImage))
		Expect(f.catalogs.calls).To(BeZero())
	})

	It("holds a render that no longer holds a claim other instances depend on", func() {
		f := installProvider("check-removed-mr")
		app := dependent("check-removed-app", contractBackup)
		installed, claim := f.instance(), f.storedClaim()

		f.renderWithoutClaim(newImage)
		Expect(f.reconcile().RequeueAfter).To(BeNumerically(">", 0))

		expectNothingApplied(f, installed, claim)
		ready := f.ready()
		Expect(ready.Reason).To(Equal(status.DependentsRemainReason))
		Expect(ready.Message).To(ContainSubstring(f.claim))
		Expect(ready.Message).To(ContainSubstring(contractBackup))
		Expect(ready.Message).To(ContainSubstring(app.Namespace + "/" + app.Name))
		Expect(f.catalogs.calls).To(BeZero())
	})

	It("applies a render without the claim when no other instance depends on it", func() {
		f := installProvider("check-unclaimed-mr")
		mi := f.instance()
		mi.Status.RequiredContracts = []string{contractBackup}
		Expect(k8sClient.Status().Update(ctx, &mi)).To(Succeed())

		f.renderWithoutClaim(newImage)
		f.reconcile()
		Expect(f.image()).To(Equal(newImage))
	})

	It("keeps the recorded demand beside the new one while a render is held", func() {
		const oldDemand, newDemand = "opmodel.dev/contract.Old", "opmodel.dev/contract.New"
		f := installProvider("check-demand-mr")
		dependent("check-demand-app", contractBackup)
		mi := f.instance()
		mi.Status.RequiredContracts = []string{oldDemand}
		Expect(k8sClient.Status().Update(ctx, &mi)).To(Succeed())

		f.render(upgradedVersion, newImage, []string{newDemand}, contractBackup)
		f.reconcile()
		f.reconcile()
		Expect(f.instance().Status.RequiredContracts).To(Equal([]string{newDemand, oldDemand}))

		By("an applied render writes its own demand")
		f.render("3.0.0", newImage, []string{newDemand}, contractBackup)
		f.reconcile()
		Expect(f.instance().Status.RequiredContracts).To(Equal([]string{newDemand}))
	})

	It("applies nothing but status when the upgrade drops a demanded contract", func() {
		f := installProvider("check-shrink-mr")
		dependent("check-shrink-app", contractBackup)
		installed, claim := f.instance(), f.storedClaim()

		f.render("3.0.0", newImage, nil, contractStorage)
		Expect(f.reconcile().RequeueAfter).To(BeNumerically(">", 0))

		expectNothingApplied(f, installed, claim)
		Expect(f.ready().Reason).To(Equal(status.DependentsRemainReason))
		Expect(f.catalogs.calls).To(BeZero(), "a shrink is refused without a fetch")
	})
})
