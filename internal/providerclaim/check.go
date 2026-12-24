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
	"errors"
	"fmt"
	"slices"

	"github.com/open-platform-model/library/opm/catalog"
	"github.com/open-platform-model/library/opm/registration"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"

	releasesv1alpha1 "github.com/open-platform-model/opm-controller/api/v1alpha1"
	platformstore "github.com/open-platform-model/opm-controller/internal/platform"
	"github.com/open-platform-model/opm-controller/internal/render"
	"github.com/open-platform-model/opm-controller/internal/status"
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

// Kind is the kind of the object the check judges.
const Kind = "TransformerRegistration"

// IsClaim reports whether a rendered object is a TransformerRegistration.
func IsClaim(obj *unstructured.Unstructured) bool {
	gvk := obj.GroupVersionKind()
	return gvk.Group == releasesv1alpha1.GroupVersion.Group && gvk.Kind == Kind
}

// Outcome says whether the render that holds a claim may be applied.
type Outcome int

const (
	// Proceed: the render may be applied. The zero value.
	Proceed Outcome = iota
	// Shrinks: the claim drops a contract that instances demand.
	Shrinks
	// Refused: the claim would be refused, and instances demand a contract the
	// platform would lose with it.
	Refused
	// Undecided: no verdict can be reached now.
	Undecided
)

// Decision is the result of the check of one rendered claim. Every outcome but
// [Proceed] holds back the whole render.
type Decision struct {
	Outcome Outcome

	// Claim is the name of the claim, empty with Proceed.
	Claim string

	// Dropped lists the contracts the claim drops that instances demand
	// (Shrinks).
	Dropped []string

	// Instances names the instances that would lose their provider, as
	// "<namespace>/<name>" in name order (Shrinks and Refused).
	Instances []string

	// Verdict is the refusal the claim would get (Refused).
	Verdict registration.Verdict

	// Cause says why there is no verdict (Undecided).
	Cause error
}

// Check judges the claim of one instance's render before anything of that
// render is applied.
type Check struct {
	Sources Sources

	// Reader lists the claims and instances and reads the Platform. The cached
	// client is correct: demand that is one reconcile stale over-reports, which
	// holds back an upgrade that could have proceeded, the direction a guard
	// should fail in.
	Reader client.Reader

	// APIReader reads the stored claim, uncached. The comparison with it
	// decides whether anything is judged at all.
	APIReader client.Reader

	// Instance is the instance that rendered the claim.
	Instance types.NamespacedName

	// Demands lists the contracts the new render of that instance demands.
	Demands []string
}

// Claim judges one rendered object.
//
// An object that is not a claim, a claim the cluster does not hold yet (it
// takes nothing away) and a claim that is unchanged and accepted for its spec
// return Proceed without listing anything or acquiring a catalog.
//
// A claim that drops a contract instances demand is Shrinks, whatever a
// verdict would say. Otherwise a verdict can only matter when the platform
// takes a build from the stored claim now and instances demand a contract of
// it: else the claim is Proceed, with no catalog, platform or verdict. Only
// then is it judged, as the claim reconciler would judge it once stored: a
// refusal is Refused, and no verdict is Undecided.
func (c *Check) Claim(ctx context.Context, rendered *unstructured.Unstructured) Decision {
	if !IsClaim(rendered) {
		return Decision{}
	}
	name := rendered.GetName()
	undecided := func(err error) Decision {
		return Decision{Outcome: Undecided, Claim: name, Cause: err}
	}

	var stored releasesv1alpha1.TransformerRegistration
	if err := c.APIReader.Get(ctx, types.NamespacedName{Name: name}, &stored); err != nil {
		if apierrors.IsNotFound(err) {
			return Decision{}
		}
		return undecided(fmt.Errorf("reading the stored claim: %w", err))
	}

	var next releasesv1alpha1.TransformerRegistration
	if err := runtime.DefaultUnstructuredConverter.FromUnstructured(rendered.Object, &next); err != nil {
		return undecided(fmt.Errorf("reading the rendered claim: %w", err))
	}
	if sameSpec(stored.Spec, next.Spec) && AcceptedForSpec(&stored) {
		return Decision{}
	}

	instances, err := c.instances(ctx)
	if err != nil {
		return undecided(err)
	}
	dropped := registration.Dropped(stored.Spec.Provides, next.Spec.Provides)
	if loss := registration.Stranded(dropped, instances); len(loss.Instances) > 0 {
		return Decision{Outcome: Shrinks, Claim: name, Dropped: loss.Contracts, Instances: loss.Instances}
	}

	// What a refusal would take away.
	if _, contributes := Contribution(&stored); !contributes {
		return Decision{}
	}
	loss := registration.Stranded(stored.Spec.Provides, instances)
	if len(loss.Instances) == 0 {
		return Decision{}
	}

	verdict, err := c.judge(ctx, &stored, &next)
	if err != nil {
		return undecided(err)
	}
	if verdict.Accepted {
		return Decision{}
	}
	return Decision{Outcome: Refused, Claim: name, Instances: loss.Instances, Verdict: verdict}
}

// Removed judges a claim that the instance's inventory records and its new
// render no longer holds. Applying that render would leave the claim's catalog
// in the platform, held by its finalizer, beside software that no longer
// installs it. It is Shrinks, with the whole provides lost, when the platform
// takes a build from the claim now and other instances demand a contract of
// it. A claim the cluster does not hold, or one that names another instance as
// its provider, is Proceed.
func (c *Check) Removed(ctx context.Context, name string) Decision {
	undecided := func(err error) Decision {
		return Decision{Outcome: Undecided, Claim: name, Cause: err}
	}

	var stored releasesv1alpha1.TransformerRegistration
	if err := c.APIReader.Get(ctx, types.NamespacedName{Name: name}, &stored); err != nil {
		if apierrors.IsNotFound(err) {
			return Decision{}
		}
		return undecided(fmt.Errorf("reading the stored claim: %w", err))
	}
	ref := stored.Spec.ProviderRef
	if ref.Namespace != c.Instance.Namespace || ref.Name != c.Instance.Name {
		return Decision{}
	}
	if _, contributes := Contribution(&stored); !contributes {
		return Decision{}
	}

	instances, err := c.instances(ctx)
	if err != nil {
		return undecided(err)
	}
	own := c.Instance.String()
	instances = slices.DeleteFunc(instances, func(i registration.Instance) bool { return i.Name == own })
	loss := registration.Stranded(stored.Spec.Provides, instances)
	if len(loss.Instances) == 0 {
		return Decision{}
	}
	return Decision{Outcome: Shrinks, Claim: name, Dropped: loss.Contracts, Instances: loss.Instances}
}

// instances reads each instance's demand. The rendering instance counts only
// for a contract that both its recorded demand and its new render hold: what
// the upgrade stops demanding it cannot lose.
func (c *Check) instances(ctx context.Context) ([]registration.Instance, error) {
	var list releasesv1alpha1.ModuleInstanceList
	if err := c.Reader.List(ctx, &list); err != nil {
		return nil, fmt.Errorf("listing module instances: %w", err)
	}
	instances := make([]registration.Instance, 0, len(list.Items))
	for i := range list.Items {
		item := &list.Items[i]
		requires := item.Status.RequiredContracts
		if item.Namespace == c.Instance.Namespace && item.Name == c.Instance.Name {
			requires = slices.DeleteFunc(slices.Clone(requires), func(fqn string) bool {
				return !slices.Contains(c.Demands, fqn)
			})
		}
		instances = append(instances, registration.Instance{
			Name:     item.Namespace + "/" + item.Name,
			Requires: requires,
		})
	}
	return instances, nil
}

// judge gives the verdict the claim would get once next replaced stored. An
// error means no verdict can be reached now.
func (c *Check) judge(
	ctx context.Context,
	stored, next *releasesv1alpha1.TransformerRegistration,
) (registration.Verdict, error) {
	// The claim keeps its stored age and its present contribution; only what it
	// names is new.
	claim := Judged(stored)
	claim.Catalog, claim.Version, claim.Provides = next.Spec.Catalog, next.Spec.Version, next.Spec.Provides

	// The inventory of this instance will hold the claim, so the only way the
	// claim can come from another instance than the one it names is to name
	// another one.
	if ref := next.Spec.ProviderRef; ref.Namespace != c.Instance.Namespace || ref.Name != c.Instance.Name {
		return registration.Verdict{
			Reason: registration.Reason(status.ProviderMismatchReason),
			Message: fmt.Sprintf("Claim names provider ModuleInstance %s/%s, but ModuleInstance %s renders it",
				ref.Namespace, ref.Name, c.Instance),
		}, nil
	}

	if !c.Sources.Wired() {
		return registration.Verdict{}, errors.New("the controller's claim check is not wired")
	}
	generated, release, ok := c.Sources.Store.Lease()
	if !ok {
		return registration.Verdict{}, errors.New("no platform has been generated yet")
	}
	defer release()

	cat, err := c.Sources.Catalogs.AcquireCatalogFromRegistry(ctx, claim.Catalog, claim.Version)
	if err != nil {
		if ctx.Err() != nil || registration.Transient(err) {
			return registration.Verdict{}, fmt.Errorf("acquiring catalog %s at %s: %w",
				claim.Catalog, claim.Version, render.ExplainedGenerated(ctx, err, generated.Dir))
		}
		return registration.AcquisitionRefusal(claim, render.ExplainedGenerated(ctx, err, generated.Dir)), nil
	}
	// These errors can name the generated platform's directory, which is new
	// for every generation.
	worded := func(err error) error { return render.ExplainedGenerated(ctx, err, generated.Dir) }
	requirements, err := registration.PlatformRequirements(generated.Dir)
	if err != nil {
		return registration.Verdict{}, worded(err)
	}
	input, err := Input(ctx, c.Reader, claim, generated.Identity)
	if err != nil {
		return registration.Verdict{}, worded(err)
	}
	input.Catalog, input.Platform, input.Requirements = cat, generated.Platform, requirements
	verdict, err := registration.Judge(input)
	if err != nil {
		return registration.Verdict{}, worded(err)
	}
	return verdict, nil
}

// sameSpec compares two claim specs; the order of provides means nothing.
func sameSpec(a, b releasesv1alpha1.TransformerRegistrationSpec) bool {
	return a.Catalog == b.Catalog &&
		BareVersion(a.Version) == BareVersion(b.Version) &&
		a.ProviderRef == b.ProviderRef &&
		slices.Equal(slices.Sorted(slices.Values(a.Provides)), slices.Sorted(slices.Values(b.Provides)))
}
