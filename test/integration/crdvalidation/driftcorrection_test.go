package crdvalidation_test

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/envtest"

	releasesv1alpha1 "github.com/open-platform-model/opm-controller/api/v1alpha1"
)

// spec.rollout.driftCorrection is an optional enum on ModuleInstance and
// ModulePackage. An object without it is stored without it, None, Report and
// Undo are admitted, and the API server refuses every other value.
func TestDriftCorrectionEnumAtAdmission(t *testing.T) {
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
	t.Cleanup(func() {
		require.NoError(t, testEnv.Stop())
	})
	k8sClient, err := client.New(cfg, client.Options{})
	require.NoError(t, err)

	specs := map[string]func() map[string]any{
		"ModuleInstance": func() map[string]any {
			return map[string]any{"module": map[string]any{"path": "example.com/modules/hello@v0", "version": "0.1.0"}}
		},
		"ModulePackage": func() map[string]any {
			return map[string]any{
				"path":      "releases/hello",
				"sourceRef": map[string]any{"kind": "OCIRepository", "name": "hello"},
			}
		},
	}
	for kind, spec := range specs {
		// create stores an object with the given spec.rollout and returns the
		// value of the field as the API server stored it.
		create := func(t *testing.T, name string, rollout map[string]any) (value string, found bool, err error) {
			t.Helper()
			obj := &unstructured.Unstructured{Object: map[string]any{"spec": spec()}}
			obj.SetAPIVersion(releasesv1alpha1.GroupVersion.String())
			obj.SetKind(kind)
			obj.SetNamespace("default")
			obj.SetName(name)
			require.NoError(t, unstructured.SetNestedMap(obj.Object, rollout, "spec", "rollout"))
			if err := k8sClient.Create(ctx, obj); err != nil {
				return "", false, err
			}
			value, found, nestedErr := unstructured.NestedString(obj.Object, "spec", "rollout", "driftCorrection")
			require.NoError(t, nestedErr)
			return value, found, nil
		}

		t.Run(kind+" without the field is stored without it", func(t *testing.T) {
			_, found, err := create(t, "absent", map[string]any{"forceConflicts": true})
			require.NoError(t, err)
			require.False(t, found, "the API server must apply no default")
		})

		for name, want := range map[string]releasesv1alpha1.DriftCorrection{
			"none": releasesv1alpha1.DriftCorrectionNone, "report": releasesv1alpha1.DriftCorrectionReport,
			"undo": releasesv1alpha1.DriftCorrectionUndo,
		} {
			t.Run(kind+" "+string(want)+" is admitted", func(t *testing.T) {
				got, _, err := create(t, name, map[string]any{"driftCorrection": string(want)})
				require.NoError(t, err)
				require.Equal(t, string(want), got)
			})
		}

		// A bare Off is the value false in YAML.
		for name, value := range map[string]any{"unknown": "Always", "lowercase": "undo", "empty": "", "yaml-off": false} {
			t.Run(kind+" "+name+" value is refused", func(t *testing.T) {
				_, _, err := create(t, "bad-"+name, map[string]any{"driftCorrection": value})
				require.Error(t, err)
				require.True(t, apierrors.IsInvalid(err), "want an Invalid error, got %v", err)
			})
		}
	}
}
