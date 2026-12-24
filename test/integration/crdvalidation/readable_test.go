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
	"k8s.io/client-go/kubernetes/scheme"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/envtest"
	"sigs.k8s.io/yaml"

	releasesv1alpha1 "github.com/open-platform-model/opm-controller/api/v1alpha1"
)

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
		for _, c := range crd.Spec.Versions[0].AdditionalPrinterColumns {
			columns[c.Name] = c
			if c.Type == "date" {
				assert.Equal(t, ".metadata.creationTimestamp", c.JSONPath, "%s: column %s", file, c.Name)
			}
		}
		for _, name := range []string{"Ready", "Reason", "Age", "Message"} {
			assert.Contains(t, columns, name, file)
		}
		assert.Equal(t, int32(1), columns["Message"].Priority, "%s: Message is a -o wide column", file)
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
	if dir := firstEnvtestBinaryDir(t); dir != "" {
		testEnv.BinaryAssetsDirectory = dir
	}
	cfg, err := testEnv.Start()
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, testEnv.Stop()) })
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

	storedBeforeTheRules(ctx, t, k8sClient, instance("old.name"))
}

// storedBeforeTheRules stores bad under a schema without the name rule, puts
// the rule back and shows that the object is still editable.
func storedBeforeTheRules(
	ctx context.Context, t *testing.T, c client.Client, bad *releasesv1alpha1.ModuleInstance,
) {
	t.Helper()
	require.NoError(t, apiextensionsv1.AddToScheme(scheme.Scheme))
	key := client.ObjectKey{Name: "moduleinstances.opmodel.dev"}
	var crd apiextensionsv1.CustomResourceDefinition
	require.NoError(t, c.Get(ctx, key, &crd))
	rules := crd.Spec.Versions[0].Schema.OpenAPIV3Schema.XValidations
	require.NotEmpty(t, rules)

	setRules := func(to apiextensionsv1.ValidationRules) {
		require.NoError(t, c.Get(ctx, key, &crd))
		crd.Spec.Versions[0].Schema.OpenAPIV3Schema.XValidations = to
		require.NoError(t, c.Update(ctx, &crd))
	}
	setRules(nil)
	requireEventually(t, func() bool { return c.Create(ctx, bad.DeepCopy()) == nil },
		"the object should be storable without the rule")
	require.NoError(t, c.Get(ctx, client.ObjectKeyFromObject(bad), bad))
	bad.Status.ObservedGeneration = 1
	require.NoError(t, c.Status().Update(ctx, bad))

	setRules(rules)
	requireEventually(t, func() bool {
		probe := bad.DeepCopy()
		probe.ObjectMeta = metav1.ObjectMeta{Name: "new.name", Namespace: bad.Namespace}
		if err := c.Create(ctx, probe); err != nil {
			return true
		}
		_ = c.Delete(ctx, probe)
		return false
	}, "the rule should be enforced again")

	bad.Finalizers = []string{"example.com/hold"}
	require.NoError(t, c.Update(ctx, bad), "a stored object stays editable")
	bad.Finalizers = nil
	require.NoError(t, c.Update(ctx, bad))
}
