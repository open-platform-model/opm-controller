/*
Copyright 2026.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0
*/

package reconcile

import (
	"errors"
	"fmt"
	"testing"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	apimeta "k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime/schema"

	releasesv1alpha1 "github.com/open-platform-model/opm-controller/api/v1alpha1"
	"github.com/open-platform-model/opm-controller/internal/status"
)

// TestMarkApplyFailure_NoMatchIsApplyFailed covers the scenario "Discovery
// never serves the kind": the no-match error Apply returns when the discovery
// retry gives up is reported as ApplyFailed and retried, with or without an
// impersonated identity.
func TestMarkApplyFailure_NoMatchIsApplyFailed(t *testing.T) {
	noMatch := fmt.Errorf("failed to apply resources: %w", &apimeta.NoKindMatchError{
		GroupKind:        schema.GroupKind{Group: "never.example.com", Kind: "Doohickey"},
		SearchedVersions: []string{"v1"},
	})
	for _, sa := range []string{"", "tenant-sa"} {
		t.Run(fmt.Sprintf("service account %q", sa), func(t *testing.T) {
			mi := &releasesv1alpha1.ModuleInstance{}
			outcome := markApplyFailure(mi, noMatch, sa)
			if outcome != FailedTransient {
				t.Fatalf("outcome = %v, want %v", outcome, FailedTransient)
			}
			ready := apimeta.FindStatusCondition(mi.Status.Conditions, status.ReadyCondition)
			if ready == nil {
				t.Fatal("Ready condition not set")
			}
			if ready.Reason != status.ApplyFailedReason {
				t.Fatalf("Ready reason = %q, want %q", ready.Reason, status.ApplyFailedReason)
			}
		})
	}
}

// TestIsMissingRight covers the Forbidden answers of the API server: only
// those of the authorizer say that the ServiceAccount lacks a right.
func TestIsMissingRight(t *testing.T) {
	configMaps := schema.GroupResource{Resource: "configmaps"}
	const user = `"system:serviceaccount:ns:applier"`
	for name, tc := range map[string]struct {
		cause string
		want  bool
	}{
		"refused request": {`User ` + user + ` cannot create resource "configmaps" in API group "" in the namespace "ns"`, true},
		"refused grant": {`user ` + user + ` (groups=["system:authenticated"]) is attempting to grant ` +
			`RBAC permissions not currently held`, true},
		"full quota":            {`exceeded quota: q, requested: configmaps=1, used: configmaps=4, limited: configmaps=4`, false},
		"quota without a count": {`status unknown for quota: q`, false},
		"limit range":           {`maximum cpu usage per Container is 1, but limit is 2`, false},
		"pod security":          {`violates PodSecurity "restricted:latest": privileged`, false},
		"namespace going away":  {`unable to create new content in namespace ns because it is being terminated`, false},
	} {
		err := fmt.Errorf("apply: %w", apierrors.NewForbidden(configMaps, "a", errors.New(tc.cause)))
		if got := isMissingRight(err); got != tc.want {
			t.Errorf("%s: isMissingRight = %t, want %t", name, got, tc.want)
		}
	}
}

// A Forbidden without the usual wording, as discovery gives it under a refused
// impersonation, still counts as a missing right.
func TestIsMissingRight_OtherWording(t *testing.T) {
	for msg, want := range map[string]bool{
		"unknown": true,
		`admission webhook "policy.example.com" denied the request: no`: false,
	} {
		err := &apierrors.StatusError{ErrStatus: metav1.Status{Reason: metav1.StatusReasonForbidden, Message: msg}}
		if got := isMissingRight(err); got != want {
			t.Errorf("%q: isMissingRight = %t, want %t", msg, got, want)
		}
	}
}
