package providerclaim

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/open-platform-model/library/opm/catalog"
	oerrors "github.com/open-platform-model/library/opm/errors"
	"github.com/open-platform-model/library/opm/platform"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	releasesv1alpha1 "github.com/open-platform-model/opm-controller/api/v1alpha1"
	platformstore "github.com/open-platform-model/opm-controller/internal/platform"
)

type failingCatalogs struct{ err error }

func (f failingCatalogs) AcquireCatalogFromRegistry(context.Context, string, string) (*catalog.Catalog, error) {
	return nil, f.err
}

type emptyCatalogs struct{}

func (emptyCatalogs) AcquireCatalogFromRegistry(context.Context, string, string) (*catalog.Catalog, error) {
	return &catalog.Catalog{}, nil
}

// A platform file that cannot be read is reported without the generation's
// directory.
func TestCheckClaimNamesNoPlatformDirectory(t *testing.T) {
	scheme := runtime.NewScheme()
	if err := releasesv1alpha1.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	store := platformstore.NewStore()
	store.SetGenerated(platformstore.Generated{
		Identity: platformstore.NewPackageIdentity(1, nil), Dir: dir, Platform: &platform.Platform{},
	})
	c := fake.NewClientBuilder().WithScheme(scheme).
		WithRuntimeObjects(storedClaim(backup), demanding("team-b", "app", backup)).Build()
	check := &Check{
		Reader: c, APIReader: c,
		Instance: types.NamespacedName{Namespace: "team-a", Name: "provider"},
		Sources:  Sources{Store: store, Catalogs: emptyCatalogs{}},
	}

	got := check.Claim(context.Background(), renderedClaim("2.0.0", storage, backup))

	if got.Cause == nil || strings.Contains(got.Cause.Error(), dir) {
		t.Errorf("decision %d, cause %v", got.Outcome, got.Cause)
	}
}

// A catalog the check cannot acquire reaches the instance's condition as the
// library's finding, not as the kernel's text.
func TestCheckClaimWordsAnAcquisitionFailure(t *testing.T) {
	scheme := runtime.NewScheme()
	if err := releasesv1alpha1.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	store := platformstore.NewStore()
	store.SetGenerated(platformstore.Generated{
		Identity: platformstore.NewPackageIdentity(1, nil), Platform: &platform.Platform{},
	})
	for _, kind := range []oerrors.FetchKind{oerrors.FetchUnreachable, oerrors.FetchNotFound} {
		c := fake.NewClientBuilder().WithScheme(scheme).
			WithRuntimeObjects(storedClaim(backup), demanding("team-b", "app", backup)).Build()
		check := &Check{
			Reader: c, APIReader: c,
			Instance: types.NamespacedName{Namespace: "team-a", Name: "provider"},
			Sources: Sources{Store: store, Catalogs: failingCatalogs{err: &oerrors.FetchError{
				Kind: kind, Coordinate: "example.com/c@v2.0.0", Err: errors.New("kernel text"),
			}}},
		}

		got := check.Claim(context.Background(), renderedClaim("2.0.0", storage, backup))

		text := got.Verdict.Message
		if got.Cause != nil {
			text = got.Cause.Error()
		}
		if !strings.Contains(text, "example.com/c@v2.0.0") || strings.Contains(text, "kernel text") {
			t.Errorf("%v: decision %d, text %q", kind, got.Outcome, text)
		}
	}
}
