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

// Package providerclaim holds what the controller reads from the cluster about
// a TransformerRegistration: what it contributes to the platform and what the
// library's rules (opm/registration) judge it against. The claim reconciler,
// the Platform reconciler and the check before a provider upgrade is applied
// read it from here, so they cannot differ.
package providerclaim

import (
	"context"
	"fmt"
	"strings"

	"github.com/open-platform-model/library/opm/registration"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"

	releasesv1alpha1 "github.com/open-platform-model/opm-controller/api/v1alpha1"
	platformstore "github.com/open-platform-model/opm-controller/internal/platform"
)

// FinalizerName is the finalizer that holds a TransformerRegistration while
// instances still demand contracts it provides (enhancement 0015). It is
// distinct from the ModuleInstance cleanup finalizer: this one deletes nothing
// on release, it only decides when release is allowed.
const FinalizerName = "opmodel.dev/dependents"

// ContributesAfterDeletion reports whether a claim carrying a deletion
// timestamp still belongs in the platform's active set: it does exactly while
// the guard finalizer holds it.
//
// This is the pairing the finalizer needs to mean anything. Without it the
// active set drops a claim the instant it is marked for deletion, so the
// catalog leaves the next generated platform while the block is still
// reported as holding, and the dependents the block is protecting lose their
// provider anyway.
func ContributesAfterDeletion(claim *releasesv1alpha1.TransformerRegistration) bool {
	return controllerutil.ContainsFinalizer(claim, FinalizerName)
}

// AcceptedCatalog is the catalog build an accepted claim contributes: the one
// of its last acceptance, never the one its spec names now. A claim accepted
// before status.acceptedCatalog existed has no record and falls back to its
// spec until it is accepted again. Call it for an accepted claim only.
func AcceptedCatalog(claim *releasesv1alpha1.TransformerRegistration) releasesv1alpha1.AcceptedCatalog {
	if build := claim.Status.AcceptedCatalog; build != nil {
		return *build
	}
	return releasesv1alpha1.AcceptedCatalog{Catalog: claim.Spec.Catalog, Version: claim.Spec.Version}
}

// Contribution returns the build a claim contributes to the platform now, and
// whether it contributes one: it is accepted, active and, when it is being
// deleted, still held by its finalizer.
func Contribution(claim *releasesv1alpha1.TransformerRegistration) (releasesv1alpha1.AcceptedCatalog, bool) {
	if !claim.Status.Accepted || !claim.Status.Active {
		return releasesv1alpha1.AcceptedCatalog{}, false
	}
	if !claim.DeletionTimestamp.IsZero() && !ContributesAfterDeletion(claim) {
		return releasesv1alpha1.AcceptedCatalog{}, false
	}
	return AcceptedCatalog(claim), true
}

// BareVersion returns v without a leading "v": "0.1.0" and "v0.1.0" name the
// same build.
func BareVersion(v string) string { return strings.TrimPrefix(v, "v") }

// AcceptedForSpec reports whether the claim holds an acceptance for what its
// spec names now: it is accepted, the build it was accepted for is the one the
// spec names, and the recorded outcome is for this generation.
//
// observedGeneration alone does not show an edit, because a deferred verdict
// advances it too; the accepted build does, for spec.catalog and spec.version.
func AcceptedForSpec(claim *releasesv1alpha1.TransformerRegistration) bool {
	if !claim.Status.Accepted || claim.Status.ObservedGeneration != claim.Generation {
		return false
	}
	build := AcceptedCatalog(claim)
	return build.Catalog == claim.Spec.Catalog &&
		BareVersion(build.Version) == BareVersion(claim.Spec.Version)
}

// Judged is the claim in the terms the library's rules read.
func Judged(claim *releasesv1alpha1.TransformerRegistration) registration.Claim {
	judged := registration.Claim{
		Name:     claim.Name,
		Catalog:  claim.Spec.Catalog,
		Version:  claim.Spec.Version,
		Provides: claim.Spec.Provides,
		Created:  claim.CreationTimestamp.Time,
		Active:   claim.Status.Active,
		Released: !claim.DeletionTimestamp.IsZero() && !ContributesAfterDeletion(claim),
	}
	if build, contributes := Contribution(claim); contributes {
		judged.Contributes = &registration.Build{Catalog: build.Catalog, Version: build.Version}
	}
	return judged
}

// Input reads the cluster's side of a judgement of claim: the other claims,
// the catalogs the held platform package took from claims and, when there are
// any, the platform's enabled subscriptions. The caller adds the acquired
// catalog and the built platform.
func Input(
	ctx context.Context,
	reader client.Reader,
	claim registration.Claim,
	held platformstore.PackageIdentity,
) (registration.Input, error) {
	input := registration.Input{Claim: claim}

	var list releasesv1alpha1.TransformerRegistrationList
	if err := reader.List(ctx, &list); err != nil {
		return input, fmt.Errorf("listing transformer registrations: %w", err)
	}
	for i := range list.Items {
		input.Others = append(input.Others, Judged(&list.Items[i]))
	}

	for _, coordinate := range held.Claims() {
		input.HeldCatalogs = append(input.HeldCatalogs, coordinate[:strings.LastIndex(coordinate, "@")])
	}
	if len(input.HeldCatalogs) == 0 {
		return input, nil
	}
	var plat releasesv1alpha1.Platform
	key := client.ObjectKey{Name: platformstore.SingletonName}
	if err := reader.Get(ctx, key, &plat); client.IgnoreNotFound(err) != nil {
		return input, fmt.Errorf("reading the platform's subscriptions: %w", err)
	}
	for path, sub := range plat.Spec.Registry {
		if sub.Enable == nil || *sub.Enable {
			input.Subscriptions = append(input.Subscriptions, path)
		}
	}
	return input, nil
}
