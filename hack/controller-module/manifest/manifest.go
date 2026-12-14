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

// Package manifest renders the controller module's install manifest with the
// kernel that the tree's Go module files pin, and writes it.
package manifest

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"cuelang.org/go/mod/modfile"
	"go.yaml.in/yaml/v3"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	"github.com/open-platform-model/library/opm/helper/platformmodule"
	"github.com/open-platform-model/library/opm/k8s/labels"
	"github.com/open-platform-model/library/opm/k8s/object"
	"github.com/open-platform-model/library/opm/kernel"
	"github.com/open-platform-model/library/opm/module"
	"github.com/open-platform-model/library/opm/platform"
)

const (
	// instanceName and instanceNamespace name the instance that the install
	// manifest renders.
	instanceName      = "opm-controller"
	instanceNamespace = "opm-system"

	// modulePath is the controller module in the registry, without a major.
	modulePath = "opmodel.dev/modules/opm_controller"

	// catalogPrefix starts the path of each catalog a module pins.
	catalogPrefix = "opmodel.dev/catalogs/"

	// platformName and platformPath name the generated platform. They do not
	// reach the manifest.
	platformName = "module-deps"
	platformPath = "opmodel.dev/platforms/module-deps@v0"
)

// Source names what to render.
type Source struct {
	// Dir is a module directory, rendered when Version is empty.
	Dir string
	// Version is a published version of the controller module, from the
	// registry, written as X.Y.Z with no leading v.
	Version string
	// Values is the path of the values file.
	Values string
}

// Render renders the controller module that src names as the instance
// opm-controller in opm-system.
//
// The platform is generated from the module's own catalog pins, so the
// module and the platform that renders it always agree. Every object carries
// the managed-by label of the opm CLI, because that is what the published
// manifests carry. The module's debug values are never read: the only values
// are those of src.Values.
func Render(ctx context.Context, src Source) ([]*unstructured.Unstructured, error) {
	registry := os.Getenv("CUE_REGISTRY")
	k := kernel.New(kernel.WithRegistry(registry))

	mod, err := acquire(ctx, k, src)
	if err != nil {
		return nil, fmt.Errorf("acquiring the module: %w", err)
	}

	vals, err := k.LoadSourceFromFile(src.Values)
	if err != nil {
		return nil, fmt.Errorf("loading the values: %w", err)
	}
	inst, err := k.SynthesizeInstance(ctx, kernel.InstanceInput{
		Module:    mod,
		Name:      instanceName,
		Namespace: instanceNamespace,
		Values:    []kernel.Source{vals},
	})
	if err != nil {
		return nil, fmt.Errorf("synthesizing the instance: %w", err)
	}

	plat, cleanup, err := platformFromPins(ctx, k, mod, registry)
	if err != nil {
		return nil, fmt.Errorf("generating the platform: %w", err)
	}
	// The platform reads its files while it renders, so they stay until then.
	defer cleanup()

	res, err := k.Render(ctx, kernel.RenderInput{
		Instance:    inst,
		Platform:    plat,
		RuntimeName: labels.ManagedByCLI,
	})
	if err != nil {
		return nil, fmt.Errorf("rendering: %w", err)
	}
	if dups := object.Duplicates(res.Compiled); len(dups) > 0 {
		return nil, &object.DuplicateIdentitiesError{Duplicates: dups}
	}
	exported, err := object.Export(object.Resources(res.Compiled))
	if err != nil {
		return nil, fmt.Errorf("exporting the objects: %w", err)
	}
	objs := make([]*unstructured.Unstructured, 0, len(exported))
	for i := range exported {
		objs = append(objs, exported[i].Object)
	}
	return objs, nil
}

// acquire loads the module from a directory, or from the registry when a
// version is set.
func acquire(ctx context.Context, k *kernel.Kernel, src Source) (*module.Module, error) {
	if src.Version == "" {
		abs, err := filepath.Abs(src.Dir)
		if err != nil {
			return nil, err
		}
		return k.AcquireModuleFromDir(ctx, abs)
	}
	major, _, _ := strings.Cut(src.Version, ".")
	if major == "" {
		return nil, fmt.Errorf("version %q has no major", src.Version)
	}
	return k.AcquireModuleFromRegistry(ctx, modulePath+"@v"+major, src.Version)
}

// platformFromPins generates a platform with one enabled entry for each
// catalog the module's own cue.mod/module.cue pins, and acquires it. The
// returned function removes the files the platform reads, and the caller
// calls it when it is done with the platform.
func platformFromPins(
	ctx context.Context, k *kernel.Kernel, mod *module.Module, registry string,
) (*platform.Platform, func(), error) {
	mf, err := readModFile(mod)
	if err != nil {
		return nil, nil, err
	}
	entries := catalogEntries(mf)
	roots := closureRoots(mf, entries)
	files, err := platformFiles(ctx, registry, entries, roots)
	if err != nil {
		return nil, nil, err
	}
	return acquirePlatform(ctx, k, files)
}

// readModFile reads and parses the module file of mod, from the overlay when
// the module has one there, else from the disk.
func readModFile(mod *module.Module) (*modfile.File, error) {
	file := filepath.Join(mod.Source.Root, "cue.mod", "module.cue")
	data, ok := mod.Source.Overlay[file]
	if !ok {
		var err error
		if data, err = os.ReadFile(file); err != nil {
			return nil, fmt.Errorf("reading the module file: %w", err)
		}
	}
	mf, err := modfile.Parse(data, file)
	if err != nil {
		return nil, fmt.Errorf("parsing %s: %w", file, err)
	}
	return mf, nil
}

// catalogEntries returns one enabled entry for each catalog that mf pins,
// sorted by path so that the platform does not depend on map order.
func catalogEntries(mf *modfile.File) []platformmodule.Entry {
	entries := []platformmodule.Entry{}
	for path, dep := range mf.Deps {
		if !strings.HasPrefix(path, catalogPrefix) || dep == nil {
			continue
		}
		entries = append(entries, platformmodule.Entry{
			Path: path, Version: strings.TrimPrefix(dep.Version, "v"), Enable: true,
		})
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].Path < entries[j].Path })
	return entries
}

// closureRoots returns the roots of the dependency closure: the entries, and
// the core pin of mf when it has one with a version.
func closureRoots(mf *modfile.File, entries []platformmodule.Entry) []platformmodule.Dep {
	roots := platformmodule.Roots(entries)
	if core, ok := mf.Deps[platformmodule.CorePath]; ok && core != nil && core.Version != "" {
		roots = append(roots, platformmodule.Dep{Path: platformmodule.CorePath, Version: core.Version})
	}
	return roots
}

// platformFiles resolves the dependency closure of roots in the registry and
// generates the files of the platform.
func platformFiles(
	ctx context.Context, registry string, entries []platformmodule.Entry, roots []platformmodule.Dep,
) (platformmodule.Files, error) {
	reg, err := platformmodule.NewRegistry(platformmodule.RegistryConfig{Registry: registry, Env: os.Environ()})
	if err != nil {
		return nil, fmt.Errorf("opening the registry: %w", err)
	}
	deps, err := platformmodule.Closure(ctx, reg, roots)
	if err != nil {
		return nil, fmt.Errorf("resolving the dependency closure: %w", err)
	}
	files, err := platformmodule.Generate(platformmodule.Input{
		Name: platformName, Type: "kubernetes", ModulePath: platformPath, Entries: entries, Deps: deps,
	})
	if err != nil {
		return nil, fmt.Errorf("building the platform files: %w", err)
	}
	return files, nil
}

// acquirePlatform writes files to a scratch folder and acquires the platform
// from it. On success it returns the function that removes the folder, and on
// failure it has removed the folder already.
func acquirePlatform(
	ctx context.Context, k *kernel.Kernel, files platformmodule.Files,
) (plat *platform.Platform, cleanup func(), err error) {
	dir, err := os.MkdirTemp("", "manifest-platform-")
	if err != nil {
		return nil, nil, fmt.Errorf("creating the scratch folder: %w", err)
	}
	defer func() {
		if err != nil {
			_ = os.RemoveAll(dir)
		}
	}()
	if err = files.WriteTo(dir); err != nil {
		return nil, nil, fmt.Errorf("writing the platform files: %w", err)
	}
	if plat, err = k.AcquirePlatformFromDir(ctx, dir); err != nil {
		return nil, nil, fmt.Errorf("acquiring the platform: %w", err)
	}
	return plat, func() { _ = os.RemoveAll(dir) }, nil
}

// Write writes objs to w as the install manifest: the objects by the apply
// weight of their kind, then namespace, then name, each as one YAML document
// with a line --- between two documents. It reorders objs.
func Write(w io.Writer, objs []*unstructured.Unstructured) error {
	sort.SliceStable(objs, func(i, j int) bool {
		wi, wj := object.Weight(objs[i].GroupVersionKind()), object.Weight(objs[j].GroupVersionKind())
		if wi != wj {
			return wi < wj
		}
		if a, b := objs[i].GetNamespace(), objs[j].GetNamespace(); a != b {
			return a < b
		}
		return objs[i].GetName() < objs[j].GetName()
	})
	for i, o := range objs {
		if i > 0 {
			if _, err := io.WriteString(w, "---\n"); err != nil {
				return err
			}
		}
		b, err := yaml.Marshal(o.Object)
		if err != nil {
			return fmt.Errorf("encoding %s %s: %w", o.GetKind(), o.GetName(), err)
		}
		if _, err := w.Write(b); err != nil {
			return err
		}
	}
	return nil
}
