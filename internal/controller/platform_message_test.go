package controller

import (
	"testing"

	"github.com/stretchr/testify/assert"

	releasesv1alpha1 "github.com/open-platform-model/opm-controller/api/v1alpha1"
)

func TestGeneratedMessageNamesAnUnknownType(t *testing.T) {
	plat := &releasesv1alpha1.Platform{Spec: releasesv1alpha1.PlatformSpec{Type: "kubernetes"}}
	assert.NotContains(t, generatedMessage(plat), "spec.type")
	plat.Spec.Type = "nonsense"
	assert.Contains(t, generatedMessage(plat), `spec.type "nonsense" is not "kubernetes"`)
}
