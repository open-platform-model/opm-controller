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
	"slices"
	"testing"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	releasesv1alpha1 "github.com/open-platform-model/opm-controller/api/v1alpha1"
)

const (
	claimName = "team-a.provider"
	backup    = "opmodel.dev/contract.Backup"
	storage   = "opmodel.dev/contract.Storage"
)

func renderedClaim(version string, provides ...string) *unstructured.Unstructured {
	values := make([]any, 0, len(provides))
	for _, fqn := range provides {
		values = append(values, fqn)
	}
	return &unstructured.Unstructured{Object: map[string]any{
		"apiVersion": releasesv1alpha1.GroupVersion.String(),
		"kind":       claimKind,
		"metadata":   map[string]any{"name": claimName},
		"spec": map[string]any{
			"catalog":     "opmodel.dev/catalogs/example@v1",
			"version":     version,
			"provides":    values,
			"providerRef": map[string]any{"namespace": "team-a", "name": "provider"},
		},
	}}
}

// storedClaim is accepted for its spec and active.
func storedClaim(provides ...string) *releasesv1alpha1.TransformerRegistration {
	return &releasesv1alpha1.TransformerRegistration{
		ObjectMeta: metav1.ObjectMeta{Name: claimName},
		Spec: releasesv1alpha1.TransformerRegistrationSpec{
			Catalog:     "opmodel.dev/catalogs/example@v1",
			Version:     "1.0.0",
			Provides:    provides,
			ProviderRef: releasesv1alpha1.ProviderReference{Namespace: "team-a", Name: "provider"},
		},
		Status: releasesv1alpha1.TransformerRegistrationStatus{Accepted: true, Active: true},
	}
}

func demanding(namespace, name string, contracts ...string) *releasesv1alpha1.ModuleInstance {
	return &releasesv1alpha1.ModuleInstance{
		ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: namespace},
		Status:     releasesv1alpha1.ModuleInstanceStatus{RequiredContracts: contracts},
	}
}

// Every case runs without claim sources: a claim that reaches a judgement is
// Undecided, never applied.
func TestCheckClaim(t *testing.T) {
	configMap := &unstructured.Unstructured{Object: map[string]any{
		"apiVersion": "v1",
		"kind":       "ConfigMap",
		"metadata":   map[string]any{"name": claimName, "namespace": "team-a"},
	}}
	otherProvider := renderedClaim("2.0.0", backup)
	otherProvider.Object["spec"].(map[string]any)["providerRef"] = map[string]any{"namespace": "team-a", "name": "else"}
	tests := []struct {
		name          string
		rendered      *unstructured.Unstructured
		demands       []string
		objects       []runtime.Object
		want          Outcome
		wantDropped   []string
		wantInstances []string
	}{
		{
			name:     "an object that is not a claim proceeds",
			rendered: configMap,
			objects:  []runtime.Object{storedClaim(backup), demanding("team-b", "app", backup)},
		},
		{
			name:     "a claim the cluster does not hold proceeds",
			rendered: renderedClaim("1.0.0", storage),
			objects:  []runtime.Object{demanding("team-b", "app", backup)},
		},
		{
			name:     "an unchanged, accepted claim proceeds",
			rendered: renderedClaim("v1.0.0", backup, storage),
			objects:  []runtime.Object{storedClaim(storage, backup), demanding("team-b", "app", backup)},
		},
		{
			name:     "a changed claim nobody can judge is undecided while instances depend on it",
			rendered: renderedClaim("2.0.0", storage, backup),
			objects:  []runtime.Object{storedClaim(storage, backup), demanding("team-b", "app", backup)},
			want:     Undecided,
		},
		{
			name:     "a changed claim that no instance depends on proceeds unjudged",
			rendered: renderedClaim("2.0.0", storage, backup),
			objects:  []runtime.Object{storedClaim(storage, backup)},
		},
		{
			name:     "a shrink of a demanded contract names only what is demanded",
			rendered: renderedClaim("2.0.0"),
			objects: []runtime.Object{
				storedClaim(storage, backup),
				demanding("team-c", "second", backup),
				demanding("team-b", "first", backup, backup),
				demanding("team-d", "other", "opmodel.dev/contract.Unused"),
			},
			want:          Shrinks,
			wantDropped:   []string{backup},
			wantInstances: []string{"team-b/first", "team-c/second"},
		},
		{
			name:     "a shrink nobody demands is judged",
			rendered: renderedClaim("1.0.0", storage),
			objects:  []runtime.Object{storedClaim(storage, backup), demanding("team-c", "app", storage)},
			want:     Undecided,
		},
		{
			name:     "the provider's own demand does not count once its new render drops it",
			rendered: renderedClaim("2.0.0", storage),
			objects:  []runtime.Object{storedClaim(storage, backup), demanding("team-a", "provider", backup)},
		},
		{
			name:          "the provider's own demand counts while its new render holds it",
			rendered:      renderedClaim("2.0.0", storage),
			demands:       []string{backup},
			objects:       []runtime.Object{storedClaim(storage, backup), demanding("team-a", "provider", backup)},
			want:          Shrinks,
			wantDropped:   []string{backup},
			wantInstances: []string{"team-a/provider"},
		},
		{
			name:          "a claim naming another provider instance is refused while instances depend on it",
			rendered:      otherProvider,
			objects:       []runtime.Object{storedClaim(backup), demanding("team-b", "app", backup)},
			want:          Refused,
			wantInstances: []string{"team-b/app"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			scheme := runtime.NewScheme()
			if err := releasesv1alpha1.AddToScheme(scheme); err != nil {
				t.Fatal(err)
			}
			c := fake.NewClientBuilder().WithScheme(scheme).WithRuntimeObjects(tt.objects...).Build()
			check := &Check{
				Reader:    c,
				APIReader: c,
				Instance:  types.NamespacedName{Namespace: "team-a", Name: "provider"},
				Demands:   tt.demands,
			}

			got := check.Claim(context.Background(), tt.rendered)
			if got.Outcome != tt.want {
				t.Fatalf("Outcome = %d, want %d (decision %+v, cause %v)", got.Outcome, tt.want, got, got.Cause)
			}
			if !slices.Equal(got.Dropped, tt.wantDropped) {
				t.Errorf("Dropped = %v, want %v", got.Dropped, tt.wantDropped)
			}
			if !slices.Equal(got.Instances, tt.wantInstances) {
				t.Errorf("Instances = %v, want %v", got.Instances, tt.wantInstances)
			}
			if got.Outcome == Undecided && got.Cause == nil {
				t.Error("an undecided claim carries no cause")
			}
		})
	}
}
