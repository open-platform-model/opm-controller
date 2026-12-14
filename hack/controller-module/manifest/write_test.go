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

package manifest_test

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	"github.com/open-platform-model/opm-controller/hack/controller-module/manifest"
)

// goldenFile holds the manifest of fixedObjects: the objects by the apply
// weight of their kind, then namespace, then name, each as one YAML document,
// with a line --- between two documents and none before the first.
var goldenFile = filepath.Join("testdata", "write.golden.yaml")

// fixedObjects is a fixed set of objects in which each sort key decides at
// least once: kinds of different weight (a CustomResourceDefinition first,
// two kinds of the default weight last), two namespaces of one weight and
// name, two names of one weight and namespace, two kinds of one weight
// ordered by name and not by kind, and cluster-scoped objects before a
// namespaced one of the same weight. They come in a mixed order.
func fixedObjects() []*unstructured.Unstructured {
	return []*unstructured.Unstructured{
		deployment("beta", "web", 2),
		u(map[string]any{
			"apiVersion": "example.com/v1",
			"kind":       "Widget",
			"metadata":   map[string]any{"name": "aaa", "namespace": "alpha"},
			"spec":       map[string]any{"size": int64(2)},
		}),
		u(map[string]any{
			"apiVersion": "v1",
			"kind":       "Service",
			"metadata":   map[string]any{"name": "web", "namespace": "beta"},
			"spec": map[string]any{
				"ports": []any{
					map[string]any{"name": "http", "port": int64(80), "targetPort": int64(8080)},
				},
				"selector": map[string]any{"app": "web"},
			},
		}),
		u(map[string]any{
			"apiVersion": "v1",
			"kind":       "Namespace",
			"metadata":   map[string]any{"name": "beta"},
		}),
		u(map[string]any{
			"apiVersion": "rbac.authorization.k8s.io/v1",
			"kind":       "Role",
			"metadata":   map[string]any{"name": "web", "namespace": "beta"},
			"rules": []any{
				map[string]any{
					"apiGroups": []any{""},
					"resources": []any{"configmaps"},
					"verbs":     []any{"get"},
				},
			},
		}),
		u(map[string]any{
			"apiVersion": "apiextensions.k8s.io/v1",
			"kind":       "CustomResourceDefinition",
			"metadata":   map[string]any{"name": "widgets.example.com"},
			"spec": map[string]any{
				"group": "example.com",
				"names": map[string]any{"kind": "Widget", "plural": "widgets"},
				"scope": "Namespaced",
				"versions": []any{
					map[string]any{"name": "v1", "served": true, "storage": true},
				},
			},
		}),
		deployment("alpha", "web", 1),
		u(map[string]any{
			"apiVersion": "example.com/v1",
			"kind":       "Gadget",
			"metadata":   map[string]any{"name": "zeta"},
			"spec":       map[string]any{},
		}),
		u(map[string]any{
			"apiVersion": "v1",
			"kind":       "ConfigMap",
			"metadata":   map[string]any{"name": "settings", "namespace": "alpha"},
			"data": map[string]any{
				"count":    "3",
				"enabled":  "true",
				"greeting": "hello",
				"notes":    "first line\nsecond line",
			},
		}),
		u(map[string]any{
			"apiVersion": "rbac.authorization.k8s.io/v1",
			"kind":       "ClusterRole",
			"metadata":   map[string]any{"name": "widget-reader"},
			"rules": []any{
				map[string]any{
					"apiGroups": []any{"example.com"},
					"resources": []any{"widgets"},
					"verbs":     []any{"get", "list"},
				},
			},
		}),
		deployment("beta", "api", 3),
		u(map[string]any{
			"apiVersion": "v1",
			"kind":       "ServiceAccount",
			"metadata":   map[string]any{"name": "app", "namespace": "beta"},
		}),
		u(map[string]any{
			"apiVersion": "v1",
			"kind":       "Namespace",
			"metadata": map[string]any{
				"name": "alpha",
				"labels": map[string]any{
					"app.kubernetes.io/name":       "alpha",
					"app.kubernetes.io/managed-by": "opm-cli",
				},
			},
		}),
	}
}

func deployment(namespace, name string, replicas int64) *unstructured.Unstructured {
	return u(map[string]any{
		"apiVersion": "apps/v1",
		"kind":       "Deployment",
		"metadata":   map[string]any{"name": name, "namespace": namespace},
		"spec": map[string]any{
			"replicas": replicas,
			"selector": map[string]any{"matchLabels": map[string]any{"app": name}},
		},
	})
}

func u(m map[string]any) *unstructured.Unstructured {
	return &unstructured.Unstructured{Object: m}
}

func TestWrite_FixedObjectsInAnyOrderGiveTheGoldenBytes(t *testing.T) {
	want, err := os.ReadFile(goldenFile)
	if err != nil {
		t.Fatalf("reading the golden file: %v", err)
	}

	orders := map[string]func([]*unstructured.Unstructured){
		"mixed":    func([]*unstructured.Unstructured) {},
		"reversed": slices.Reverse[[]*unstructured.Unstructured],
		"rotated": func(objs []*unstructured.Unstructured) {
			rotated := append(slices.Clone(objs[5:]), objs[:5]...)
			copy(objs, rotated)
		},
	}
	for name, reorder := range orders {
		t.Run(name, func(t *testing.T) {
			objs := fixedObjects()
			reorder(objs)

			var got bytes.Buffer
			if err := manifest.Write(&got, objs); err != nil {
				t.Fatalf("Write: %v", err)
			}
			if !bytes.Equal(got.Bytes(), want) {
				t.Errorf("Write wrote other bytes than %s\n--- got ---\n%s\n--- want ---\n%s", goldenFile, got.Bytes(), want)
			}
		})
	}
}
