package crdvalidation_test

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/client-go/kubernetes/scheme"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/envtest"

	releasesv1alpha1 "github.com/open-platform-model/opm-controller/api/v1alpha1"
)

// spec.interval of a ModuleInstance is optional and longer than zero.
func TestInstanceIntervalAtAdmission(t *testing.T) {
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

	create := func(name, interval string) error {
		obj := &unstructured.Unstructured{Object: map[string]any{"spec": map[string]any{
			"module":   map[string]any{"path": "example.com/modules/hello@v0", "version": "0.1.0"},
			"interval": interval,
		}}}
		obj.SetAPIVersion(releasesv1alpha1.GroupVersion.String())
		obj.SetKind("ModuleInstance")
		obj.SetNamespace("default")
		obj.SetName(name)
		return k8sClient.Create(ctx, obj)
	}

	for name, interval := range map[string]string{"minutes": "5m", "mixed": "1h30m", "seconds": "10s", "short": "500ms"} {
		t.Run(interval+" is admitted", func(t *testing.T) {
			require.NoError(t, create(name, interval))
		})
	}
	for name, interval := range map[string]string{
		"zero-seconds": "0s", "zero": "0", "zero-mixed": "0h0m0s",
		"negative": "-5m", "no-duration": "often", "no-unit": "5", "empty": "",
	} {
		t.Run(name+" is refused", func(t *testing.T) {
			err := create(name, interval)
			require.Error(t, err)
			require.True(t, apierrors.IsInvalid(err), "want an Invalid error, got %v", err)
		})
	}

	// The controller writes an instance with this type, and so do others.
	t.Run("an instance of the Go type without an interval is stored without one", func(t *testing.T) {
		mi := &releasesv1alpha1.ModuleInstance{
			ObjectMeta: metav1.ObjectMeta{Name: "absent", Namespace: "default"},
			Spec: releasesv1alpha1.ModuleInstanceSpec{
				Module: releasesv1alpha1.ModuleReference{Path: "example.com/modules/hello@v0", Version: "0.1.0"},
			},
		}
		require.NoError(t, k8sClient.Create(ctx, mi))
		stored := &unstructured.Unstructured{}
		stored.SetGroupVersionKind(releasesv1alpha1.GroupVersion.WithKind("ModuleInstance"))
		require.NoError(t, k8sClient.Get(ctx, client.ObjectKeyFromObject(mi), stored))
		_, found, err := unstructured.NestedFieldNoCopy(stored.Object, "spec", "interval")
		require.NoError(t, err)
		require.False(t, found, "the API server must apply no default")
	})
}
