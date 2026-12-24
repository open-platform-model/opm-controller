package crdvalidation_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	apiextensionsv1 "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/discovery"
	"k8s.io/client-go/kubernetes/scheme"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/envtest"
	"sigs.k8s.io/yaml"

	releasesv1alpha1 "github.com/open-platform-model/opm-controller/api/v1alpha1"
)

// columnsBefore are the columns each kind had in 1.1.0, in order.
var columnsBefore = map[string][]string{
	"ModuleInstance":          {"Ready", "Healthy", "Module", "Version", "Retry"},
	"ModulePackage":           {"Ready", "Healthy", "Source", "Path", "Revision", "Retry"},
	"Platform":                {"Type", "Ready", "Reason", "Controller"},
	"TransformerRegistration": {"Catalog", "Version", "Accepted", "Active"},
}

// kubectl get of each kind shows why an object is not ready and how old it
// is, and no column prints a future time as an age.
func TestPrinterColumnsSayWhy(t *testing.T) {
	files, err := filepath.Glob(filepath.Join("..", "..", "..", "config", "crd", "bases", "*.yaml"))
	require.NoError(t, err)
	require.Len(t, files, 4)
	for _, file := range files {
		raw, err := os.ReadFile(file)
		require.NoError(t, err)
		var crd apiextensionsv1.CustomResourceDefinition
		require.NoError(t, yaml.Unmarshal(raw, &crd))
		columns := map[string]apiextensionsv1.CustomResourceColumnDefinition{}
		names := make([]string, 0, len(crd.Spec.Versions[0].AdditionalPrinterColumns))
		for _, c := range crd.Spec.Versions[0].AdditionalPrinterColumns {
			names = append(names, c.Name)
			columns[c.Name] = c
			if c.Type == "date" {
				assert.Equal(t, ".metadata.creationTimestamp", c.JSONPath, "%s: column %s", file, c.Name)
			}
		}
		for _, name := range []string{"Ready", "Reason", "Age", "Message"} {
			assert.Contains(t, columns, name, file)
		}
		assert.Equal(t, int32(1), columns["Message"].Priority, "%s: Message is a -o wide column", file)
		// A script that reads a column by its number finds it where it was.
		before := columnsBefore[crd.Spec.Names.Kind]
		require.NotEmpty(t, before, file)
		assert.Equal(t, before, names[:len(before)], "%s: the earlier columns keep their places", file)
		assert.Equal(t, "Age", names[len(names)-1], file)
	}
}

// Names and registry keys that can never work are refused when they are
// written, and an object stored before the rule stays editable.
func TestUnworkableNamesRefusedAtAdmission(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Minute)
	defer cancel()

	testEnv := &envtest.Environment{
		CRDDirectoryPaths:     []string{filepath.Join("..", "..", "..", "config", "crd", "bases")},
		ErrorIfCRDPathMissing: true,
	}
	// KUBEBUILDER_ASSETS picks the API server version to test against.
	if os.Getenv("KUBEBUILDER_ASSETS") == "" {
		testEnv.BinaryAssetsDirectory = firstEnvtestBinaryDir(t)
	}
	cfg, err := testEnv.Start()
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, testEnv.Stop()) })
	version, err := discovery.NewDiscoveryClientForConfigOrDie(cfg).ServerVersion()
	require.NoError(t, err)
	t.Logf("API server %s", version.GitVersion)
	require.NoError(t, releasesv1alpha1.AddToScheme(scheme.Scheme))
	k8sClient, err := client.New(cfg, client.Options{Scheme: scheme.Scheme})
	require.NoError(t, err)

	instance := func(name string) *releasesv1alpha1.ModuleInstance {
		return &releasesv1alpha1.ModuleInstance{
			ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: "default"},
			Spec: releasesv1alpha1.ModuleInstanceSpec{
				Module: releasesv1alpha1.ModuleReference{Path: "example.com/m@v0", Version: "v0.1.0"},
			},
		}
	}
	for _, name := range []string{"dot.name", strings.Repeat("a", 64)} {
		err := k8sClient.Create(ctx, instance(name))
		require.Error(t, err, name)
		assert.Contains(t, err.Error(), "for example my-app")
	}
	good := instance(strings.Repeat("a", 63))
	require.NoError(t, k8sClient.Create(ctx, good))

	registry := func(keys ...string) map[string]releasesv1alpha1.Subscription {
		out := map[string]releasesv1alpha1.Subscription{}
		for _, k := range keys {
			out[k] = releasesv1alpha1.Subscription{Version: "4.0.1"}
		}
		return out
	}
	plat := &releasesv1alpha1.Platform{
		ObjectMeta: metav1.ObjectMeta{Name: "cluster"},
		Spec:       releasesv1alpha1.PlatformSpec{Type: "anything", Registry: registry("opmodel.dev/catalogs/opm")},
	}
	err = k8sClient.Create(ctx, plat.DeepCopy())
	require.Error(t, err)
	assert.Contains(t, err.Error(), "add the major, for example opmodel.dev/catalogs/opm@v4")

	plat.Spec.Registry = registry("opmodel.dev/catalogs/opm@v4")
	require.NoError(t, k8sClient.Create(ctx, plat), "an unknown type is accepted")
	plat.Spec.Registry = registry("opmodel.dev/catalogs/opm@v4", "example.com/c")
	require.Error(t, k8sClient.Update(ctx, plat), "a new key without a major is refused")
	require.NoError(t, k8sClient.Delete(ctx, plat))

	storedInstanceStaysEditable(ctx, t, k8sClient, instance("old.name"))
	storedPlatformStaysEditable(ctx, t, k8sClient, &releasesv1alpha1.Platform{
		ObjectMeta: metav1.ObjectMeta{Name: "cluster"},
		Spec:       releasesv1alpha1.PlatformSpec{Type: "kubernetes", Registry: registry("example.com/old")},
	}, registry("example.com/old", "example.com/good@v1"), registry("example.com/old", "example.com/new"))
}

// storeWithoutRules creates obj while its CRD has no validation rule on the
// root or on spec, puts the rules back and waits until probe is refused.
func storeWithoutRules(
	ctx context.Context, t *testing.T, c client.Client, crdName string, obj client.Object, probe func() bool,
) {
	t.Helper()
	require.NoError(t, apiextensionsv1.AddToScheme(scheme.Scheme))
	key := client.ObjectKey{Name: crdName}
	var crd apiextensionsv1.CustomResourceDefinition
	require.NoError(t, c.Get(ctx, key, &crd))
	// The rules on the root, on spec and on spec.registry, in this order.
	rules := func(to *[3]apiextensionsv1.ValidationRules) (was [3]apiextensionsv1.ValidationRules) {
		require.NoError(t, c.Get(ctx, key, &crd))
		schema := crd.Spec.Versions[0].Schema.OpenAPIV3Schema
		spec := schema.Properties["spec"]
		registry, hasRegistry := spec.Properties["registry"]
		was = [3]apiextensionsv1.ValidationRules{schema.XValidations, spec.XValidations, registry.XValidations}
		if to == nil {
			return was
		}
		schema.XValidations, spec.XValidations = to[0], to[1]
		if hasRegistry {
			registry.XValidations = to[2]
			spec.Properties["registry"] = registry
		}
		schema.Properties["spec"] = spec
		require.NoError(t, c.Update(ctx, &crd))
		return was
	}
	before := rules(nil)
	rules(&[3]apiextensionsv1.ValidationRules{})
	requireEventually(t, func() bool { return c.Create(ctx, obj.DeepCopyObject().(client.Object)) == nil },
		"the object should be storable without the rules")
	rules(&before)
	requireEventually(t, probe, "the rules should be enforced again")
	require.NoError(t, c.Get(ctx, client.ObjectKeyFromObject(obj), obj))
}

func storedInstanceStaysEditable(
	ctx context.Context, t *testing.T, c client.Client, bad *releasesv1alpha1.ModuleInstance,
) {
	t.Helper()
	storeWithoutRules(ctx, t, c, "moduleinstances.opmodel.dev", bad, func() bool {
		probe := bad.DeepCopy()
		probe.ObjectMeta = metav1.ObjectMeta{Name: "new.name", Namespace: bad.Namespace}
		err := c.Create(ctx, probe, client.DryRunAll)
		return err != nil
	})
	bad.Status.ObservedGeneration = 1
	require.NoError(t, c.Status().Update(ctx, bad), "a status write passes")
	bad.Finalizers = []string{"example.com/hold"}
	require.NoError(t, c.Update(ctx, bad), "a stored object stays editable")
	bad.Finalizers = nil
	require.NoError(t, c.Update(ctx, bad))
}

func storedPlatformStaysEditable(
	ctx context.Context, t *testing.T, c client.Client, plat *releasesv1alpha1.Platform,
	withGood, withNew map[string]releasesv1alpha1.Subscription,
) {
	t.Helper()
	storeWithoutRules(ctx, t, c, "platforms.opmodel.dev", plat, func() bool {
		var cur releasesv1alpha1.Platform
		require.NoError(t, c.Get(ctx, client.ObjectKeyFromObject(plat), &cur))
		cur.Spec.Registry = withNew
		return c.Update(ctx, &cur, client.DryRunAll) != nil
	})

	// The controller's first write on a stored object.
	plat.Status.ControllerVersion = "v1.2.0"
	require.NoError(t, c.Status().Update(ctx, plat), "a status write passes")
	plat.Labels = map[string]string{"a": "b"}
	require.NoError(t, c.Update(ctx, plat), "a label edit passes")
	plat.Spec.Registry = withGood
	require.NoError(t, c.Update(ctx, plat), "a good key beside a stored bad one passes")
	plat.Spec.Registry = withNew
	require.Error(t, c.Update(ctx, plat), "a new bad key is refused")
}
