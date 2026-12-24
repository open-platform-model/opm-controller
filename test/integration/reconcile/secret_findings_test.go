package reconcile_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing/fstest"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"cuelang.org/go/mod/modregistrytest"
	"github.com/go-logr/logr/funcr"
	"github.com/open-platform-model/library/opm/helper/platformmodule"
	"github.com/open-platform-model/library/opm/k8s/labels"
	"github.com/open-platform-model/library/opm/kernel"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	logf "sigs.k8s.io/controller-runtime/pkg/log"

	releasesv1alpha1 "github.com/open-platform-model/opm-controller/api/v1alpha1"
	"github.com/open-platform-model/opm-controller/internal/apply"
	platformstore "github.com/open-platform-model/opm-controller/internal/platform"
	opmreconcile "github.com/open-platform-model/opm-controller/internal/reconcile"
	"github.com/open-platform-model/opm-controller/internal/render"
	opmsource "github.com/open-platform-model/opm-controller/internal/source"
	"github.com/open-platform-model/opm-controller/internal/status"
)

// marker stands for a secret a user put in the values. It must reach no
// condition, no history entry, no event and no log line.
const marker = "s3cr3t-marker-91f4"

// secretCUEMod is the module file of the module and of the package: the
// dependencies of the hello fixture.
const secretCUEMod = `module: %q
language: version: "v0.17.0"
source: kind: "self"
deps: {
	"opmodel.dev/catalogs/opm@v4": v: "v4.9.2"
	"opmodel.dev/core@v1": v: "v1.2.0"%s
}
`

const secretModule = `package leak

import (
	m "opmodel.dev/core@v1"
	res "opmodel.dev/catalogs/opm/resources/v1beta1"
)

m.#Module

metadata: {
	name:       "leak"
	modulePath: %q
	version:    %q
}

#config: {
	password: m.#Secret & {$secretName: "db", $dataKey: "password"}
	replicas: int & <=10 | *1
}

debugValues: {password: value: "debug", replicas: 1}

#components: hello: {
	res.#ConfigMaps
	metadata: name: "hello"
	spec: configMaps: "hello": data: replicas: "\(#config.replicas)"
}
`

// packageFiles writes an authored package where the reconciler looks for it.
type packageFiles struct{ files map[string]string }

func (f packageFiles) Fetch(_ context.Context, _, _, dir string, _ opmsource.FetchOptions) error {
	for name, content := range f.files {
		path := filepath.Join(dir, "releases/app", name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			return err
		}
	}
	return nil
}

var _ = Describe("Secret values in a failed render", func() {
	var (
		k                  *kernel.Kernel
		registry           string
		modulePath, semver string
		catalogOn          *platformstore.Store
		catalogOff         *platformstore.Store
		logs               bytes.Buffer
		logMu              sync.Mutex
		logged             context.Context
	)

	BeforeEach(func() {
		skipIfNoTestRegistry()
		base := os.Getenv("CUE_REGISTRY")
		modulePath = "testing.opmodel.dev/modules/leaktest/leak@v0"
		// The CUE module cache keys on path and version.
		semver = fmt.Sprintf("0.0.%d", time.Now().UnixNano())

		root := "testing.opmodel.dev_modules_leaktest_leak_v" + semver + "/"
		fake, err := modregistrytest.New(fstest.MapFS{
			root + "cue.mod/module.cue": {Data: fmt.Appendf(nil, secretCUEMod, modulePath, "")},
			root + "module.cue":         {Data: fmt.Appendf(nil, secretModule, modulePath, semver)},
		}, "")
		Expect(err).NotTo(HaveOccurred())
		DeferCleanup(fake.Close)
		registry = "testing.opmodel.dev/modules/leaktest=" + fake.Host() + "+insecure," + base

		k = kernel.New(kernel.WithRegistry(registry))
		catalogOn = generatedPlatformStore(k, registry)
		catalogOff = generatedPlatformStoreFor(k, registry, []platformmodule.Entry{
			{Path: testCatalogPath(), Version: testCatalogVersion(), Enable: false},
		}, kernel.SkewWarn)

		logs.Reset()
		// client-go logs whole request bodies, the spec with them, from
		// verbosity 8 on: that is the object itself, not what the
		// controller says about it.
		logger := funcr.New(func(prefix, args string) {
			logMu.Lock()
			defer logMu.Unlock()
			fmt.Fprintln(&logs, prefix, args)
		}, funcr.Options{Verbosity: 5})
		logged = logf.IntoContext(ctx, logger)
	})

	// search looks for the marker everywhere a user or an operator
	// reads what happened.
	search := func(what string, objectStatus any, events []string) {
		GinkgoHelper()
		raw, err := json.Marshal(objectStatus)
		Expect(err).NotTo(HaveOccurred())
		Expect(string(raw)).NotTo(ContainSubstring(marker), what+": status")
		Expect(strings.Join(events, "\n")).NotTo(ContainSubstring(marker), what+": events")
		logMu.Lock()
		defer logMu.Unlock()
		Expect(logs.String()).NotTo(ContainSubstring(marker), what+": log")
	}

	DescribeTable("reach no status, event or log of a ModuleInstance",
		func(name, values string, refusedByPlatform bool, want string) {
			store := catalogOn
			if refusedByPlatform {
				store = catalogOff
			}
			rec := &actionRecorder{}
			params := &opmreconcile.ModuleInstanceParams{
				Client:          k8sClient,
				APIReader:       k8sClient,
				RestConfig:      cfg,
				ResourceManager: apply.NewResourceManager(k8sClient, "opm-controller"),
				EventRecorder:   rec,
				Renderer: &render.KernelModuleRenderer{
					Kernel: k, Store: store, RuntimeName: labels.ManagedByController,
				},
			}
			nn := types.NamespacedName{Namespace: "default", Name: name}
			mi := &releasesv1alpha1.ModuleInstance{
				ObjectMeta: metav1.ObjectMeta{Name: nn.Name, Namespace: nn.Namespace},
				Spec: releasesv1alpha1.ModuleInstanceSpec{
					Module: releasesv1alpha1.ModuleReference{Path: modulePath, Version: "v" + semver},
					Values: &releasesv1alpha1.RawValues{},
				},
			}
			mi.Spec.Values.Raw = []byte(values)
			Expect(k8sClient.Create(ctx, mi)).To(Succeed())
			DeferCleanup(func() {
				var cur releasesv1alpha1.ModuleInstance
				Expect(k8sClient.Get(ctx, nn, &cur)).To(Succeed())
				cur.Finalizers = nil
				Expect(k8sClient.Update(ctx, &cur)).To(Succeed())
				Expect(k8sClient.Delete(ctx, &cur)).To(Succeed())
			})

			for range 2 {
				_, err := opmreconcile.ReconcileModuleInstance(logged, params, ctrl.Request{NamespacedName: nn})
				Expect(err).NotTo(HaveOccurred())
			}

			var got releasesv1alpha1.ModuleInstance
			Expect(k8sClient.Get(ctx, nn, &got)).To(Succeed())
			message := ""
			for _, c := range got.Status.Conditions {
				if c.Type == status.ReadyCondition {
					message = c.Message
				}
			}
			AddReportEntry("Ready", message)
			Expect(message).To(HavePrefix(want))
			events := make([]string, 0, len(rec.events))
			for _, e := range rec.events {
				events = append(events, fmt.Sprintf("%+v", e))
			}
			Expect(events).NotTo(BeEmpty())
			search(name, got.Status, events)
		},
		Entry("a string where the secret is a group", "leak-string",
			`{"password":"`+marker+`"}`, false, "spec.values.password"),
		Entry("a secret value of another type", "leak-type",
			`{"password":{"value":["`+marker+`"]}}`, false, "spec.values.password"),
		Entry("a misspelt secret field", "leak-misspelt",
			`{"pasword":{"value":"`+marker+`"},"password":{"value":"x"}}`, false, "spec.values.pasword"),
		Entry("a field the secret does not have", "leak-extra",
			`{"password":{"value":"`+marker+`","extra":"`+marker+`"}}`, false, "spec.values.password"),
		Entry("another value wrong beside the secret", "leak-beside",
			`{"password":{"value":"`+marker+`"},"replicas":50}`, false, "spec.values.replicas"),
		Entry("a render the platform refuses", "leak-refused",
			`{"password":{"value":"`+marker+`"}}`, true, "components.hello"),
	)

	DescribeTable("reach no status, event or log of a ModulePackage",
		func(name, values string, refusedByPlatform bool, want string) {
			store := catalogOn
			if refusedByPlatform {
				store = catalogOff
			}
			const source = "leak-src"
			watching, err := client.NewWithWatch(cfg, client.Options{Scheme: k8sClient.Scheme()})
			Expect(err).NotTo(HaveOccurred())
			c := readySource(watching, source)
			rec := &actionRecorder{}
			dep := fmt.Sprintf("\n\t%q: v: %q", modulePath, "v"+semver)
			params := &opmreconcile.ModulePackageParams{
				Client:          c,
				APIReader:       c,
				RestConfig:      cfg,
				ResourceManager: apply.NewResourceManager(c, "opm-controller"),
				EventRecorder:   rec,
				Renderer: &render.KernelPackageRenderer{
					Kernel: k, Store: store, RuntimeName: labels.ManagedByController,
				},
				Fetcher: packageFiles{files: map[string]string{
					"cue.mod/module.cue": fmt.Sprintf(secretCUEMod, "testing.opmodel.dev/releases/leaktest@v0", dep),
					"instance.cue": fmt.Sprintf("package app\n\nimport (\n\tm \"opmodel.dev/core@v1\"\n\tleak %q\n)\n\n"+
						"m.#ModuleInstance\n\nmetadata: {name: %q, namespace: \"default\"}\n\n#module: leak\n\nvalues: %s\n",
						modulePath, name, values),
				}},
			}
			nn := types.NamespacedName{Namespace: "default", Name: name}
			pkg := &releasesv1alpha1.ModulePackage{
				ObjectMeta: metav1.ObjectMeta{Name: nn.Name, Namespace: nn.Namespace},
				Spec: releasesv1alpha1.ModulePackageSpec{
					SourceRef: releasesv1alpha1.SourceReference{Kind: opmsource.SourceKindOCIRepository, Name: source},
					Path:      "releases/app",
					Interval:  metav1.Duration{Duration: time.Minute},
				},
			}
			Expect(k8sClient.Create(ctx, pkg)).To(Succeed())
			DeferCleanup(func() {
				var cur releasesv1alpha1.ModulePackage
				Expect(k8sClient.Get(ctx, nn, &cur)).To(Succeed())
				Expect(dropFinalizers(&cur)).To(Succeed())
				Expect(k8sClient.Delete(ctx, &cur)).To(Succeed())
			})

			for range 2 {
				_, err := opmreconcile.ReconcileModulePackage(logged, params, ctrl.Request{NamespacedName: nn})
				Expect(err).NotTo(HaveOccurred())
			}

			var got releasesv1alpha1.ModulePackage
			Expect(k8sClient.Get(ctx, nn, &got)).To(Succeed())
			message := ""
			for _, cond := range got.Status.Conditions {
				if cond.Type == status.ReadyCondition {
					message = cond.Message
				}
			}
			AddReportEntry("Ready", message)
			Expect(message).To(HavePrefix(want))
			events := make([]string, 0, len(rec.events))
			for _, e := range rec.events {
				events = append(events, fmt.Sprintf("%+v", e))
			}
			search(name, got.Status, events)
		},
		Entry("a string where the secret is a group", "leakp-string",
			`{password: "`+marker+`"}`, false, "values.password"),
		Entry("another value wrong beside the secret", "leakp-beside",
			`{password: value: "`+marker+`", replicas: 50}`, false, "values.replicas"),
		Entry("a render the platform refuses", "leakp-refused",
			`{password: value: "`+marker+`"}`, true, "components.hello"),
	)
})
