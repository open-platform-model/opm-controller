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

package controllermodule_test

import (
	"fmt"
	"os"
	"path/filepath"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	"github.com/open-platform-model/opm-controller/hack/controller-module/manifest"
)

const (
	// managedByLabel is the label that names the runtime of a render.
	managedByLabel = "app.kubernetes.io/managed-by"
	// installManagedBy is the managed-by value of the install manifest: the
	// runtime name of the opm cli.
	installManagedBy = "opm-cli"
)

// defaultsFile is the values file the install manifest is rendered with.
var defaultsFile = filepath.Join(repoRoot, "hack", "controller-module", "defaults.cue")

// These specs hold the renderer of the install manifest against the suite's
// own render of the module directory at empty values.
var _ = Describe("The install manifest renderer", func() {
	It("renders, one for one, the objects of the suite's render at empty values, apart from the managed-by value", func() {
		want := mustRender(moduleDir)
		got := mustRenderManifest(moduleDir)

		Expect(byIdentity(got)).To(Equal(byIdentity(suiteObjects(want))))
	})

	It("stamps app.kubernetes.io/managed-by: opm-cli on every object", func() {
		got := mustRenderManifest(moduleDir)

		Expect(got).NotTo(BeEmpty())
		for _, o := range got {
			Expect(o.GetLabels()).To(HaveKeyWithValue(managedByLabel, installManagedBy),
				"%s %s/%s", o.GetKind(), o.GetNamespace(), o.GetName())
		}
	})

	It("does not use the module's debugValues", func() {
		dir := scratchModule()
		// Non-empty debugValues: a replica count the #config default (1) is not.
		Expect(os.WriteFile(filepath.Join(dir, "zz_scratch_debug_values.cue"), []byte(
			"package opm_controller\n\ndebugValues: replicas: 3\n",
		), 0o644)).To(Succeed())
		want := mustRender(moduleDir)

		got := mustRenderManifest(dir)

		for _, o := range got {
			if o.GetKind() == "Deployment" {
				Expect(o.Object).To(HaveKeyWithValue("spec", HaveKeyWithValue("replicas", BeEquivalentTo(1))),
					"the Deployment %s keeps the #config default of replicas", o.GetName())
			}
		}
		Expect(byIdentity(got)).To(Equal(byIdentity(suiteObjects(want))))
	})

	It("writes a manifest that passes the order check and the image check", func() {
		requireTool("yq")
		got := mustRenderManifest(moduleDir)
		path := filepath.Join(GinkgoT().TempDir(), "install.yaml")
		f, err := os.Create(path)
		Expect(err).NotTo(HaveOccurred())
		Expect(manifest.Write(f, got)).To(Succeed())
		Expect(f.Close()).To(Succeed())

		runScript(repoRoot, nil, "hack/controller-module/manifest-order.sh", path)
		runScript(repoRoot, nil, "hack/controller-module/manifest-image.sh", path)
	})
})

// mustRenderManifest renders the module at dir with the install manifest's
// renderer and its values file, after the suite's registry rule: it skips
// without a registry that serves the module's pins, and fails instead under
// OPM_TEST_REGISTRY_FORCE=1.
func mustRenderManifest(dir string) []*unstructured.Unstructured {
	GinkgoHelper()
	moduleRenderEnv()
	objs, err := manifest.Render(ctx, manifest.Source{Dir: mustAbs(dir), Values: mustAbs(defaultsFile)})
	Expect(err).NotTo(HaveOccurred())
	return objs
}

// suiteObjects returns the suite's rendered objects as unstructured objects.
func suiteObjects(objs []obj) []*unstructured.Unstructured {
	out := make([]*unstructured.Unstructured, 0, len(objs))
	for _, o := range objs {
		out = append(out, &unstructured.Unstructured{Object: o.Object})
	}
	return out
}

// byIdentity keys each object by apiVersion, kind, namespace and name, with
// numbers and lists in one form and the value of the managed-by label (the
// runtime name of the render) replaced by one placeholder. It fails on two
// objects with one identity.
func byIdentity(objs []*unstructured.Unstructured) map[string]any {
	GinkgoHelper()
	out := make(map[string]any, len(objs))
	for _, o := range objs {
		key := fmt.Sprintf("%s %s %s/%s", o.GetAPIVersion(), o.GetKind(), o.GetNamespace(), o.GetName())
		Expect(out).NotTo(HaveKey(key), "two objects with one identity")
		m, ok := normalize(o.Object).(map[string]any)
		Expect(ok).To(BeTrue(), "%s is an object", key)
		if labels := dict(m, "metadata", "labels"); labels != nil {
			if _, ok := labels[managedByLabel]; ok {
				labels[managedByLabel] = "<runtime name>"
			}
		}
		out[key] = m
	}
	return out
}
