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

package providerclaim

import (
	"context"

	"github.com/open-platform-model/library/opm/catalog"

	platformstore "github.com/open-platform-model/opm-controller/internal/platform"
)

// CatalogAcquirer acquires a published catalog by coordinate. The manager
// passes the shared library Kernel, whose AcquireCatalogFromRegistry both
// fetches and shape-gates: an artifact of another kind is refused by the
// library, not by a rule this repo maintains (enhancement 0015).
type CatalogAcquirer interface {
	AcquireCatalogFromRegistry(ctx context.Context, modPath, version string) (*catalog.Catalog, error)
}

// Sources is what judging a claim needs beside the cluster: the catalogs it
// names and the platform it would join. It is what the claim reconciler holds,
// handed to the check that runs before a provider is applied.
type Sources struct {
	Catalogs CatalogAcquirer
	Store    *platformstore.Store
}

// Wired reports whether both sources are set.
func (s Sources) Wired() bool {
	return s.Catalogs != nil && s.Store != nil
}
