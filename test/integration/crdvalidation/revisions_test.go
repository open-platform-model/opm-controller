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

package crdvalidation_test

import (
	"context"
	"encoding/json"
	"maps"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	apiextensionsv1 "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/client-go/kubernetes/scheme"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/envtest"

	releasesv1alpha1 "github.com/open-platform-model/opm-controller/api/v1alpha1"
)

// status.revisions holds the versions that were applied, and
// spec.revisionHistoryLimit how many. The API server drops a field that the
// definition does not name, so each one is written and read back.
func TestRevisionsAtAdmission(t *testing.T) {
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
	require.NoError(t, releasesv1alpha1.AddToScheme(scheme.Scheme))
	k8sClient, err := client.New(cfg, client.Options{Scheme: scheme.Scheme})
	require.NoError(t, err)

	module := map[string]any{"path": "example.com/modules/hello@v0", "version": "0.1.0"}
	create := func(t *testing.T, name string, spec map[string]any) (*unstructured.Unstructured, error) {
		t.Helper()
		obj := &unstructured.Unstructured{Object: map[string]any{"spec": map[string]any{"module": module}}}
		maps.Copy(obj.Object["spec"].(map[string]any), spec)
		obj.SetAPIVersion(releasesv1alpha1.GroupVersion.String())
		obj.SetKind("ModuleInstance")
		obj.SetNamespace("default")
		obj.SetName(name)
		return obj, k8sClient.Create(ctx, obj)
	}

	t.Run("a list is read as it was written", func(t *testing.T) {
		obj, err := create(t, "whole", nil)
		require.NoError(t, err)
		mi := &releasesv1alpha1.ModuleInstance{}
		require.NoError(t, k8sClient.Get(ctx, client.ObjectKeyFromObject(obj), mi))
		at := metav1.NewTime(time.Date(2026, time.December, 14, 16, 40, 2, 0, time.UTC))
		healthy := metav1.NewTime(at.Add(time.Minute))
		want := []releasesv1alpha1.Revision{
			{
				Revision: 3, Module: releasesv1alpha1.ModuleReference{Path: "example.com/modules/hello@v0", Version: "0.1.0"},
				Values:    &releasesv1alpha1.RawValues{JSON: apiextensionsv1.JSON{Raw: []byte(`{"port":80}`)}},
				AppliedAt: at, HealthyAt: &healthy, RenderDigest: "sha256:one", RestoredFrom: 1,
				Catalogs:      []releasesv1alpha1.CatalogReference{{Path: "example.com/catalogs/web@v4", Version: "v4.11.0"}},
				Restore:       releasesv1alpha1.RestorePackageFields,
				PackageFields: []string{`Deployment/shop .spec.template.spec.containers[name="web"].resources`},
			},
			{
				Revision: 4, Module: releasesv1alpha1.ModuleReference{Path: "example.com/modules/hello@v0", Version: "0.2.0"},
				Values:    &releasesv1alpha1.RawValues{JSON: apiextensionsv1.JSON{Raw: []byte(`{"port":8080}`)}},
				AppliedAt: at, HealthyAt: &healthy, RenderDigest: "sha256:two", RestoredFrom: 2,
				Catalogs:      []releasesv1alpha1.CatalogReference{{Path: "example.com/catalogs/web@v4", Version: "v4.12.0"}},
				Restore:       releasesv1alpha1.RestoreExact,
				PackageFields: []string{"Service/shop"},
			},
		}
		mi.Status.Revisions = want
		require.NoError(t, k8sClient.Status().Update(ctx, mi))

		got := &releasesv1alpha1.ModuleInstance{}
		require.NoError(t, k8sClient.Get(ctx, client.ObjectKeyFromObject(obj), got))
		require.Equal(t, asJSON(t, want), asJSON(t, got.Status.Revisions))
	})

	entry := func(change func(map[string]any)) []any {
		e := map[string]any{
			"revision": int64(1), "module": maps.Clone(module),
			"appliedAt": "2026-12-14T16:40:02Z", "renderDigest": "sha256:one",
		}
		change(e)
		return []any{e}
	}
	write := func(t *testing.T, obj *unstructured.Unstructured, revisions []any) error {
		t.Helper()
		obj.Object["status"] = map[string]any{"revisions": revisions}
		return k8sClient.Status().Update(ctx, obj)
	}

	t.Run("values of any shape are kept", func(t *testing.T) {
		obj, err := create(t, "values", nil)
		require.NoError(t, err)
		values := map[string]any{
			"image": map[string]any{"tag": "1.30.5"}, "hosts": []any{"a", map[string]any{"b": nil}},
			"emptyBlock": map[string]any{}, "emptyList": []any{}, "nothing": nil, "large": int64(9007199254740993), "off": false,
		}
		require.NoError(t, write(t, obj, entry(func(e map[string]any) { e["values"] = values })))

		got := obj.DeepCopy()
		require.NoError(t, k8sClient.Get(ctx, client.ObjectKeyFromObject(obj), got))
		revisions, _, err := unstructured.NestedSlice(got.Object, "status", "revisions")
		require.NoError(t, err)
		require.Len(t, revisions, 1)
		require.Equal(t, values, revisions[0].(map[string]any)["values"])
	})

	t.Run("what an entry must have and may say", func(t *testing.T) {
		obj, err := create(t, "entries", nil)
		require.NoError(t, err)
		without := func(field string) func(map[string]any) { return func(e map[string]any) { delete(e, field) } }
		with := func(field string, value any) func(map[string]any) { return func(e map[string]any) { e[field] = value } }
		for name, tc := range map[string]struct {
			change  func(map[string]any)
			refused bool
		}{
			"only what it must have":   {func(map[string]any) {}, false},
			"Exact":                    {with("restore", "Exact"), false},
			"PackageFields":            {with("restore", "PackageFields"), false},
			"LocalModule":              {with("restore", "LocalModule"), false},
			"TooLarge":                 {with("restore", "TooLarge"), false},
			"no module":                {without("module"), true},
			"a module without version": {with("module", map[string]any{"path": "example.com/modules/hello@v0"}), true},
			"no number":                {without("revision"), true},
			"number 0":                 {with("revision", int64(0)), true},
			"no time":                  {without("appliedAt"), true},
			"no digest":                {without("renderDigest"), true},
			"another word":             {with("restore", "Maybe"), true},
		} {
			t.Run(name, func(t *testing.T) {
				require.NoError(t, k8sClient.Get(ctx, client.ObjectKeyFromObject(obj), obj))
				err := write(t, obj, entry(tc.change))
				if !tc.refused {
					require.NoError(t, err)
					return
				}
				require.True(t, apierrors.IsInvalid(err), "want an Invalid error, got %v", err)
			})
		}
	})

	t.Run("how many are remembered", func(t *testing.T) {
		for name, tc := range map[string]struct {
			spec    map[string]any
			want    any
			refused bool
		}{
			"limit-absent": {nil, nil, false},
			"limit-zero":   {map[string]any{"revisionHistoryLimit": int64(0)}, int64(0), false},
			"limit-most":   {map[string]any{"revisionHistoryLimit": int64(50)}, int64(50), false},
			"limit-less":   {map[string]any{"revisionHistoryLimit": int64(-1)}, nil, true},
			"limit-more":   {map[string]any{"revisionHistoryLimit": int64(51)}, nil, true},
		} {
			t.Run(name, func(t *testing.T) {
				obj, err := create(t, name, tc.spec)
				if tc.refused {
					require.True(t, apierrors.IsInvalid(err), "want an Invalid error, got %v", err)
					return
				}
				require.NoError(t, err)
				got := obj.DeepCopy()
				require.NoError(t, k8sClient.Get(ctx, client.ObjectKeyFromObject(obj), got))
				stored, found, err := unstructured.NestedFieldNoCopy(got.Object, "spec", "revisionHistoryLimit")
				require.NoError(t, err)
				require.Equal(t, tc.want != nil, found)
				require.Equal(t, tc.want, stored)

				typed := &releasesv1alpha1.ModuleInstance{}
				require.NoError(t, k8sClient.Get(ctx, client.ObjectKeyFromObject(obj), typed))
				require.Equal(t, tc.want == nil, typed.Spec.RevisionHistoryLimit == nil, "0 is not absent")
			})
		}
	})
}

func asJSON(t *testing.T, v any) string {
	t.Helper()
	data, err := json.Marshal(v)
	require.NoError(t, err)
	return string(data)
}
