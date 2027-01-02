package reconcile_test

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	fluxmeta "github.com/fluxcd/pkg/apis/meta"
	sourcev1 "github.com/fluxcd/source-controller/api/v1"
	apiextensionsv1 "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	apimeta "k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/rest"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/open-platform-model/library/opm/k8s/labels"
	"github.com/open-platform-model/library/opm/kernel"

	releasesv1alpha1 "github.com/open-platform-model/opm-controller/api/v1alpha1"
	"github.com/open-platform-model/opm-controller/internal/apply"
	opmcontroller "github.com/open-platform-model/opm-controller/internal/controller"
	"github.com/open-platform-model/opm-controller/internal/render"
	opmsource "github.com/open-platform-model/opm-controller/internal/source"
	"github.com/open-platform-model/opm-controller/internal/status"
)

const (
	packagePath = "releases/app"
	firstServed = "v0.1.0"
	nextServed  = "v0.2.0"
)

// fluxSourceCRDs are the source kinds of Flux without their schema. The
// controller watches them only when all three are there.
func fluxSourceCRDs() []*apiextensionsv1.CustomResourceDefinition {
	open := true
	kinds := map[string]string{
		"OCIRepository": "ocirepositories", "GitRepository": "gitrepositories", "Bucket": "buckets",
	}
	out := make([]*apiextensionsv1.CustomResourceDefinition, 0, len(kinds))
	for kind, plural := range kinds {
		group := sourcev1.GroupVersion.Group
		out = append(out, &apiextensionsv1.CustomResourceDefinition{
			ObjectMeta: metav1.ObjectMeta{Name: plural + "." + group},
			Spec: apiextensionsv1.CustomResourceDefinitionSpec{
				Group: group,
				Scope: apiextensionsv1.NamespaceScoped,
				Names: apiextensionsv1.CustomResourceDefinitionNames{
					Plural: plural, Singular: strings.ToLower(kind), Kind: kind, ListKind: kind + "List",
				},
				Versions: []apiextensionsv1.CustomResourceDefinitionVersion{{
					Name: sourcev1.GroupVersion.Version, Served: true, Storage: true,
					Subresources: &apiextensionsv1.CustomResourceSubresources{
						Status: &apiextensionsv1.CustomResourceSubresourceStatus{},
					},
					Schema: &apiextensionsv1.CustomResourceValidation{OpenAPIV3Schema: &apiextensionsv1.JSONSchemaProps{
						Type: "object", XPreserveUnknownFields: &open,
					}},
				}},
			},
		})
	}
	return out
}

// createSource creates a Flux source that serves the version.
func createSource(name, version string) {
	GinkgoHelper()
	source := &sourcev1.OCIRepository{ObjectMeta: named(name)}
	Expect(k8sClient.Create(ctx, source)).To(Succeed())
	DeferCleanup(func() { Expect(client.IgnoreNotFound(k8sClient.Delete(ctx, source))).To(Succeed()) })
	serve(name, version)
}

// serve does the work of the source controller: the source has a new artifact.
func serve(name, version string) {
	GinkgoHelper()
	Eventually(func(g Gomega) {
		var source sourcev1.OCIRepository
		g.Expect(k8sClient.Get(ctx, client.ObjectKey{Name: name, Namespace: namespace}, &source)).To(Succeed())
		source.Status.Artifact = &fluxmeta.Artifact{
			URL: "http://source-controller/" + version, Path: version, Revision: version + "@sha256:" + version,
			Digest: "sha256:" + version, LastUpdateTime: metav1.Now(),
		}
		apimeta.SetStatusCondition(&source.Status.Conditions, metav1.Condition{
			Type: fluxmeta.ReadyCondition, Status: metav1.ConditionTrue, Reason: "Succeeded",
		})
		g.Expect(k8sClient.Status().Update(ctx, &source)).To(Succeed())
	}, undoSettles, undoPoll).Should(Succeed())
}

// unserve makes the source not Ready.
func unserve(name string) {
	GinkgoHelper()
	Eventually(func(g Gomega) {
		var source sourcev1.OCIRepository
		g.Expect(k8sClient.Get(ctx, client.ObjectKey{Name: name, Namespace: namespace}, &source)).To(Succeed())
		source.Status.Artifact = nil
		apimeta.SetStatusCondition(&source.Status.Conditions, metav1.Condition{
			Type: fluxmeta.ReadyCondition, Status: metav1.ConditionFalse, Reason: "Failed",
		})
		g.Expect(k8sClient.Status().Update(ctx, &source)).To(Succeed())
	}, undoSettles, undoPoll).Should(Succeed())
}

// versionFetcher writes the version of the artifact where the renderer reads
// it, and counts.
type versionFetcher struct {
	mu      sync.Mutex
	calls   int
	refused string // the version whose download fails
	failed  int
	fetched map[string]int // the downloads of each version
}

func (f *versionFetcher) Fetch(_ context.Context, _, digest, dir string, _ opmsource.FetchOptions) error {
	version := strings.TrimPrefix(digest, "sha256:")
	f.mu.Lock()
	f.calls++
	if f.fetched == nil {
		f.fetched = map[string]int{}
	}
	f.fetched[version]++
	refuse := version == f.refused
	if refuse {
		f.failed++
	}
	f.mu.Unlock()
	if refuse {
		return errors.New("the source controller does not answer")
	}
	pkgDir := filepath.Join(dir, packagePath)
	if err := os.MkdirAll(pkgDir, 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(pkgDir, "instance.cue"), []byte("package app\n"), 0o600); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(pkgDir, "version"), []byte(version), 0o600)
}

func (f *versionFetcher) count() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.calls
}

// of is how often the version was downloaded.
func (f *versionFetcher) of(version string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.fetched[version]
}

// failures is how often the download that is refused was tried.
func (f *versionFetcher) failures() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.failed
}

// refuse lets the download of the version fail. "" refuses none.
func (f *versionFetcher) refuse(version string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.refused = version
}

// Render renders what of returns for the version that the fetcher wrote.
func (r *versionRenderer) Render(ctx context.Context, packageDir string) (string, *render.RenderResult, error) {
	version, err := os.ReadFile(filepath.Join(packageDir, "version"))
	if err != nil {
		return "", nil, err
	}
	result, err := r.RenderModule(ctx, "", "", "", string(version), nil)
	return render.KindModuleInstance, result, err
}

// packages sets the ModulePackage controller up as cmd does.
func (p *controllerProcess) packages(mgr ctrl.Manager, restConfig *rest.Config, settings controllerSettings) error {
	return (&opmcontroller.ModulePackageReconciler{
		Client:              mgr.GetClient(),
		APIReader:           mgr.GetAPIReader(),
		Scheme:              mgr.GetScheme(),
		RestConfig:          restConfig,
		ResourceManager:     apply.NewResourceManager(mgr.GetClient(), "opm-controller"),
		EventRecorder:       status.CutNotes(mgr.GetEventRecorder("opm-controller")),
		Fetcher:             p.fetcher,
		Renderer:            p.renderer,
		ControllerVersion:   "v1.0.0-test",
		LibraryVersion:      "v1.0.0-test.library",
		DriftRenderInterval: cmp.Or(settings.render, 30*time.Minute),
		DriftLimits:         settings.limits,
		Workers:             settings.workers,
	}).SetupWithManager(mgr)
}

func startPackageController(
	settings controllerSettings, of func(version string) ([]*kernel.Compiled, error),
) *controllerProcess {
	GinkgoHelper()
	p := &controllerProcess{tap: &wireTap{}, renderer: &versionRenderer{of: of}, fetcher: &versionFetcher{}}
	p.stop = runManager(p.tap, func(mgr ctrl.Manager, restConfig *rest.Config) error {
		return p.packages(mgr, restConfig, settings)
	})
	return p
}

// packageSubject is a ModulePackage that the controller looks after. Its
// source has its name.
type packageSubject struct{ *undoSubject }

// undoPackage creates a ModulePackage with the setting and its source, starts
// the controller and returns when the package is Ready. remove names objects to
// delete after the spec.
func undoPackage(
	name string, correction releasesv1alpha1.DriftCorrection,
	of func(version string) ([]*kernel.Compiled, error), remove ...client.Object,
) *packageSubject {
	GinkgoHelper()
	return undoPackageWith(controllerSettings{own: time.Hour}, name, correction, nil, of, remove...)
}

// undoPackageWith is undoPackage with flags of the controller, and with what
// change does to the package before it is created. settings.own is its interval.
func undoPackageWith(
	settings controllerSettings, name string, correction releasesv1alpha1.DriftCorrection,
	change func(*releasesv1alpha1.ModulePackage),
	of func(version string) ([]*kernel.Compiled, error), remove ...client.Object,
) *packageSubject {
	GinkgoHelper()
	createUndoPlatform()
	nn := createUndoPackage(settings, name, correction, change, remove...)
	s := &packageSubject{&undoSubject{
		controllerProcess: startPackageController(settings, of), nn: nn, kind: packageKind,
	}}
	s.waitReady()
	return s
}

func createUndoPackage(
	settings controllerSettings, name string, correction releasesv1alpha1.DriftCorrection,
	change func(*releasesv1alpha1.ModulePackage), remove ...client.Object,
) client.ObjectKey {
	GinkgoHelper()
	createSource(name, firstServed)
	pkg := &releasesv1alpha1.ModulePackage{
		ObjectMeta: named(name),
		Spec: releasesv1alpha1.ModulePackageSpec{
			SourceRef: releasesv1alpha1.SourceReference{Kind: opmsource.SourceKindOCIRepository, Name: name},
			Path:      packagePath,
			Interval:  metav1.Duration{Duration: settings.own},
		},
	}
	if correction != "" {
		pkg.Spec.Rollout = &releasesv1alpha1.RolloutSpec{DriftCorrection: correction}
	}
	if change != nil {
		change(pkg)
	}
	Expect(k8sClient.Create(ctx, pkg)).To(Succeed())
	nn := client.ObjectKeyFromObject(pkg)
	DeferCleanup(func() {
		live := &releasesv1alpha1.ModulePackage{ObjectMeta: named(name)}
		Expect(client.IgnoreNotFound(dropFinalizers(live))).To(Succeed())
		Expect(client.IgnoreNotFound(k8sClient.Delete(ctx, live))).To(Succeed())
		for _, obj := range remove {
			Expect(client.IgnoreNotFound(k8sClient.Delete(ctx, obj,
				client.PropagationPolicy(metav1.DeletePropagationBackground)))).To(Succeed())
		}
	})
	return nn
}

func (s *packageSubject) pkg(g Gomega) *releasesv1alpha1.ModulePackage {
	GinkgoHelper()
	var pkg releasesv1alpha1.ModulePackage
	g.Expect(k8sClient.Get(ctx, s.nn, &pkg)).To(Succeed())
	return &pkg
}

// waitReady waits until the package is Ready for its present spec.
func (s *packageSubject) waitReady() {
	GinkgoHelper()
	Eventually(func(g Gomega) {
		pkg := s.pkg(g)
		ready := apimeta.FindStatusCondition(pkg.Status.Conditions, status.ReadyCondition)
		g.Expect(ready).NotTo(BeNil())
		g.Expect(ready.Status).To(Equal(metav1.ConditionTrue), "reason=%s message=%s", ready.Reason, ready.Message)
		g.Expect(pkg.Status.ObservedGeneration).To(Equal(pkg.Generation))
	}, undoSettles, undoPoll).Should(Succeed())
}

func (s *packageSubject) change(mutate func(*releasesv1alpha1.ModulePackage)) {
	GinkgoHelper()
	changePackage(s.nn, mutate)
}

func changePackage(nn client.ObjectKey, mutate func(*releasesv1alpha1.ModulePackage)) {
	GinkgoHelper()
	Eventually(func(g Gomega) {
		var pkg releasesv1alpha1.ModulePackage
		g.Expect(k8sClient.Get(ctx, nn, &pkg)).To(Succeed())
		mutate(&pkg)
		g.Expect(k8sClient.Update(ctx, &pkg)).To(Succeed())
	}, undoSettles, undoPoll).Should(Succeed())
}

// reconcileNow asks the controller to look at the whole package, and waits
// until it did.
func (s *packageSubject) reconcileNow(request string) {
	GinkgoHelper()
	s.change(func(pkg *releasesv1alpha1.ModulePackage) {
		pkg.Annotations = map[string]string{releasesv1alpha1.AnnotationReconcileRequestedAt: request}
	})
	Eventually(func(g Gomega) string { return s.pkg(g).Status.LastHandledReconcileAt },
		undoSettles, undoPoll).Should(Equal(request))
}

// settingsOf is the ConfigMap of settings in an app of another identity.
func settingsOf(identity, name string) *kernel.Compiled {
	return cueResource(fmt.Sprintf(`{
		apiVersion: "v1", kind: "ConfigMap"
		metadata: {name: %q, namespace: %q, labels: {%q: %q, %q: %q}}
		data: one: %q
	}`, name, namespace, labels.ManagedBy, labels.ManagedByController, labels.ModuleInstanceUUID, identity, asRendered))
}
