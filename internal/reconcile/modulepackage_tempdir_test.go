package reconcile

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"k8s.io/client-go/tools/events"

	releasesv1alpha1 "github.com/open-platform-model/opm-controller/api/v1alpha1"
	opmsource "github.com/open-platform-model/opm-controller/internal/source"
)

type dirNamingFetcher struct{}

func (dirNamingFetcher) Fetch(_ context.Context, _, _, dir string, _ opmsource.FetchOptions) error {
	return fmt.Errorf("extracting artifact: creating file %s/a.cue: no space left", dir)
}

// The extraction directory is new on every attempt, so no message names it.
func TestFetchModulePackageArtifactNamesNoDirectory(t *testing.T) {
	pkg := &releasesv1alpha1.ModulePackage{}
	params := &ModulePackageParams{EventRecorder: events.NewFakeRecorder(2), Fetcher: dirNamingFetcher{}}

	_, fail := fetchModulePackageArtifact(context.Background(), params, pkg, &opmsource.ArtifactRef{}, time.Minute)

	if fail == nil || !strings.Contains(fail.errMsg, "creating file ./a.cue") {
		t.Fatalf("fail = %+v", fail)
	}
}
