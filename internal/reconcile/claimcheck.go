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

package reconcile

import (
	"context"
	"slices"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/tools/events"
	logf "sigs.k8s.io/controller-runtime/pkg/log"

	releasesv1alpha1 "github.com/open-platform-model/opm-controller/api/v1alpha1"
	"github.com/open-platform-model/opm-controller/internal/providerclaim"
	"github.com/open-platform-model/opm-controller/internal/status"
)

// checkClaims judges the claims of a render, and the claims of the inventory
// that the render no longer holds, before anything of it reaches the cluster.
// It returns the first decision that holds the render back, or the
// zero decision. demands lists the contracts the render demands. The check is
// built from the params, and it fails closed: without ClaimSources a claim
// that needs judging holds the render back.
func checkClaims(
	ctx context.Context,
	params *ModuleInstanceParams,
	mi *releasesv1alpha1.ModuleInstance,
	demands []string,
	resources []*unstructured.Unstructured,
) providerclaim.Decision {
	// APIReader is absent only in tests that construct params by hand; the
	// cached client stands in there.
	reader := params.APIReader
	if reader == nil {
		reader = params.Client
	}
	check := &providerclaim.Check{
		Sources:   params.ClaimSources,
		Reader:    params.Client,
		APIReader: reader,
		Instance:  types.NamespacedName{Namespace: mi.Namespace, Name: mi.Name},
		Demands:   demands,
	}
	rendered := map[string]bool{}
	for _, resource := range resources {
		if providerclaim.IsClaim(resource) {
			rendered[resource.GetName()] = true
		}
		if decision := check.Claim(ctx, resource); decision.Outcome != providerclaim.Proceed {
			return decision
		}
	}
	for _, entry := range inventoryEntries(mi.Status.Inventory) {
		if entry.Group != releasesv1alpha1.GroupVersion.Group || entry.Kind != providerclaim.Kind || rendered[entry.Name] {
			continue
		}
		if decision := check.Removed(ctx, entry.Name); decision.Outcome != providerclaim.Proceed {
			return decision
		}
	}
	return providerclaim.Decision{}
}

// heldDemand is the demand a held reconcile records: the recorded one and the
// new render's, sorted. The applied version still runs, so what it demands
// stays counted; the next applied render records its own.
func heldDemand(recorded, rendered []string) []string {
	union := slices.Concat(recorded, rendered)
	slices.Sort(union)
	return slices.Compact(union)
}

// holdUpgrade reports a render that the check of its claim held back: the
// Ready condition, a Warning event and a log line. It returns the message.
//
// The claim's own conditions are left alone: the claim reconciler owns them,
// and the stored claim was not replaced.
func holdUpgrade(
	ctx context.Context,
	recorder events.EventRecorder,
	mi *releasesv1alpha1.ModuleInstance,
	decision providerclaim.Decision,
) string {
	var reason, msg string
	switch decision.Outcome {
	case providerclaim.Shrinks:
		reason = status.DependentsRemainReason
		msg = status.ProviderShrinkNote(decision.Claim, decision.Dropped, decision.Instances)
	case providerclaim.Refused:
		reason = status.ProviderUpgradeRefusedReason
		msg = status.ProviderUpgradeRefusedNote(decision.Claim,
			string(decision.Verdict.Reason), decision.Verdict.Message, decision.Instances)
	default:
		reason = status.ProviderUpgradePendingReason
		msg = status.ProviderUpgradePendingNote(decision.Claim, decision.Cause)
	}
	logf.FromContext(ctx).Info("Held back the whole render of a provider", "reason", reason, "message", msg)
	recorder.Eventf(mi, nil, corev1.EventTypeWarning, reason, "Apply", "%s", status.EventNote(msg))
	status.MarkNotReady(mi, reason, "%s", msg)
	return msg
}
