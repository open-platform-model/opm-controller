package source

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	apimeta "k8s.io/apimachinery/pkg/api/meta"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	releasesv1alpha1 "github.com/open-platform-model/opm-controller/api/v1alpha1"
)

func TestResolveSaysThatFluxIsMissing(t *testing.T) {
	c := fake.NewClientBuilder().WithInterceptorFuncs(interceptor.Funcs{
		Get: func(context.Context, client.WithWatch, client.ObjectKey, client.Object, ...client.GetOption) error {
			return &apimeta.NoKindMatchError{GroupKind: schema.GroupKind{Kind: "OCIRepository"}}
		},
	}).Build()

	_, err := Resolve(context.Background(), c,
		releasesv1alpha1.SourceReference{Kind: SourceKindOCIRepository, Name: "nothere"}, "t4")

	require.Error(t, err)
	assert.Contains(t, err.Error(), "the Flux source-controller is not installed, so OCIRepository t4/nothere cannot be read")
	assert.True(t, apimeta.IsNoMatchError(err))
}
