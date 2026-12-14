package render

import (
	"errors"
	"strings"
	"testing"

	"cuelang.org/go/cue"
	"cuelang.org/go/cue/cuecontext"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/open-platform-model/library/opm/k8s/object"
	"github.com/open-platform-model/library/opm/kernel"

	platformstore "github.com/open-platform-model/opm-controller/internal/platform"
)

// compiledObject builds one rendered object the way the kernel hands it to
// the adapter: the JSON that CUE exports for the object, plus the instance,
// component and transformer that produced it.
func compiledObject(t *testing.T, ctx *cue.Context, component, transformer, src string) *kernel.Compiled {
	t.Helper()
	v := ctx.CompileString(src)
	require.NoError(t, v.Err(), "compiling the test object")
	b, err := v.MarshalJSON()
	require.NoError(t, err, "exporting the test object to JSON")
	return &kernel.Compiled{
		JSON:        b,
		Instance:    "web",
		Component:   component,
		Transformer: transformer,
	}
}

const registrationTransformer = "opmodel.dev/catalogs/opm/transformers/transformer-registration@v4"

// The motivating case of the one-registration-per-module rule (enhancement 0015): a module shipping two
// transformer-registration components renders two cluster-scoped objects
// under one instance-derived name. The adapter refuses before anything is
// built, with the library's typed error naming the identity once and both
// carrying components with their transformers.
func TestResultFromRender_RefusesTwoRegistrationsUnderOneName(t *testing.T) {
	ctx := cuecontext.New()
	out := &kernel.RenderResult{Compiled: []*kernel.Compiled{
		compiledObject(t, ctx, "registration", registrationTransformer, `{
			apiVersion: "opmodel.dev/v1alpha1"
			kind:       "TransformerRegistration"
			metadata: name: "web"
		}`),
		compiledObject(t, ctx, "registration-copy", registrationTransformer, `{
			apiVersion: "opmodel.dev/v1alpha1"
			kind:       "TransformerRegistration"
			metadata: name: "web"
		}`),
	}}

	res, err := resultFromRender(out, platformstore.PackageIdentity{})

	assert.Nil(t, res, "a refused render must produce no partial result")
	dupErr, ok := errors.AsType[*object.DuplicateIdentitiesError](err)
	require.True(t, ok, "the library error is returned bare, got: %v", err)
	require.Len(t, dupErr.Duplicates, 1)

	msg := err.Error()
	assert.Equal(t, 1, strings.Count(msg, "opmodel.dev/v1alpha1 TransformerRegistration web"),
		"the shared identity is named once, in: %s", msg)
	assert.Contains(t, msg, `component "registration" (`+registrationTransformer+`)`)
	assert.Contains(t, msg, `component "registration-copy" (`+registrationTransformer+`)`)
}

// The healthy path is untouched: objects with distinct identities pass, and
// the result holds one compiled object per rendered object, in the kernel's
// order.
func TestResultFromRender_AdaptsDistinctIdentities(t *testing.T) {
	ctx := cuecontext.New()
	out := &kernel.RenderResult{Compiled: []*kernel.Compiled{
		compiledObject(t, ctx, "registration", registrationTransformer, `{
			apiVersion: "opmodel.dev/v1alpha1"
			kind:       "TransformerRegistration"
			metadata: name: "web"
		}`),
		compiledObject(t, ctx, "registration-other", registrationTransformer, `{
			apiVersion: "opmodel.dev/v1alpha1"
			kind:       "TransformerRegistration"
			metadata: name: "web-other"
		}`),
	}}

	res, err := resultFromRender(out, platformstore.PackageIdentity{})

	require.NoError(t, err)
	require.NotNil(t, res)
	require.Len(t, res.Resources, 2)
	assert.Equal(t, "registration", res.Resources[0].Component, "the kernel's order")
	assert.Equal(t, "registration-other", res.Resources[1].Component, "the kernel's order")
}

// A compiled object reaches the result as the kernel returned it: the same
// object, with the same JSON, instance, component and transformer. The
// adapter makes no copy and does not decode it.
func TestResultFromRender_PassesTheCompiledObjectOn(t *testing.T) {
	ctx := cuecontext.New()
	compiled := compiledObject(t, ctx, "web", "opmodel.dev/catalogs/opm/transformers/expose@v4", `{
		apiVersion: "v1"
		kind:       "Service"
		metadata: {name: "web", namespace: "web-system"}
	}`)
	out := &kernel.RenderResult{Compiled: []*kernel.Compiled{compiled}}

	res, err := resultFromRender(out, platformstore.PackageIdentity{})

	require.NoError(t, err)
	require.Len(t, res.Resources, 1)
	got := res.Resources[0]
	assert.Same(t, compiled, got, "the result holds the kernel's compiled object, not a copy")
	assert.JSONEq(t, `{"apiVersion":"v1","kind":"Service","metadata":{"name":"web","namespace":"web-system"}}`, string(got.JSON))
	assert.Equal(t, "web", got.Instance)
	assert.Equal(t, "web", got.Component)
	assert.Equal(t, "opmodel.dev/catalogs/opm/transformers/expose@v4", got.Transformer)
}

// Only the shared identity is reported: a render carrying one duplicated
// Deployment and one distinct Service names the Deployment and nothing else,
// so the module author is pointed at the two components to fix.
func TestResultFromRender_NamesOnlyTheSharedIdentity(t *testing.T) {
	ctx := cuecontext.New()
	out := &kernel.RenderResult{Compiled: []*kernel.Compiled{
		compiledObject(t, ctx, "web", "opmodel.dev/catalogs/opm/transformers/deployment@v4", `{
			apiVersion: "apps/v1"
			kind:       "Deployment"
			metadata: {name: "web", namespace: "web-system"}
		}`),
		compiledObject(t, ctx, "web-copy", "opmodel.dev/catalogs/opm/transformers/deployment@v4", `{
			apiVersion: "apps/v1"
			kind:       "Deployment"
			metadata: {name: "web", namespace: "web-system"}
		}`),
		compiledObject(t, ctx, "web", "opmodel.dev/catalogs/opm/transformers/expose@v4", `{
			apiVersion: "v1"
			kind:       "Service"
			metadata: {name: "web", namespace: "web-system"}
		}`),
	}}

	res, err := resultFromRender(out, platformstore.PackageIdentity{})

	assert.Nil(t, res)
	dupErr, ok := errors.AsType[*object.DuplicateIdentitiesError](err)
	require.True(t, ok, "the library error is returned bare, got: %v", err)
	require.Len(t, dupErr.Duplicates, 1)
	assert.Equal(t, "Deployment", dupErr.Duplicates[0].Identity.Kind)

	msg := err.Error()
	assert.Contains(t, msg, "apps/v1 Deployment web-system/web")
	assert.NotContains(t, msg, "Service")
}

// The demand is the kernel's: the adapter carries the list the render build
// reported on its diagnostics through unchanged (enhancement 0013).
func TestResultFromRender_ReportsKernelDemand(t *testing.T) {
	want := []string{
		"opmodel.dev/catalogs/opm/resources/config-maps@v1beta1",
		"opmodel.dev/catalogs/opm/traits/scaling@v1beta1",
	}
	out := &kernel.RenderResult{Diagnostics: kernel.RenderDiagnostics{RequiredContracts: want}}

	res, err := resultFromRender(out, platformstore.PackageIdentity{})

	require.NoError(t, err)
	assert.Equal(t, want, res.RequiredContracts)
}

// An absent list reads as an empty, non-nil one, so status never alternates
// between an absent and an empty requiredContracts.
func TestResultFromRender_EmptyDemandIsNotNil(t *testing.T) {
	out := &kernel.RenderResult{Diagnostics: kernel.RenderDiagnostics{RequiredContracts: nil}}

	res, err := resultFromRender(out, platformstore.PackageIdentity{})

	require.NoError(t, err)
	require.NotNil(t, res.RequiredContracts)
	assert.Empty(t, res.RequiredContracts)
}
