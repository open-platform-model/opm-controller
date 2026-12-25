package render

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"cuelang.org/go/mod/modregistrytest"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/open-platform-model/library/opm/kernel"

	platformstore "github.com/open-platform-model/opm-controller/internal/platform"
)

// A published module that does not build is reported under spec.module: a path
// in it, such as metadata.name, is not a field of the ModuleInstance.
func TestKernelModuleRenderer_BrokenModuleNamesSpecModule(t *testing.T) {
	// The CUE module cache keys on path and version.
	version := fmt.Sprintf("v0.1.%d", time.Now().UnixNano())
	root := "example.test_broken_" + version + "/"
	registry, err := modregistrytest.New(fstest.MapFS{
		root + "cue.mod/module.cue": {Data: []byte("module: \"example.test/broken@v0\"\n" +
			"language: version: \"v0.17.0\"\nsource: kind: \"self\"\n")},
		root + "module.cue": {Data: []byte("package broken\n\nkind: \"Module\"\n" +
			"metadata: name: \"a\"\nmetadata: name: 1\n")},
	}, "")
	require.NoError(t, err)
	t.Cleanup(registry.Close)

	store := platformstore.NewStore()
	store.SetGenerated(platformstore.Generated{Identity: platformstore.NewPackageIdentity(1, nil)})
	r := &KernelModuleRenderer{Kernel: kernel.New(kernel.WithRegistry(registry.Host() + "+insecure")), Store: store}

	_, err = r.RenderModule(context.Background(), "a", "default", "example.test/broken@v0", version, nil)

	require.Error(t, err)
	assert.ErrorIs(t, err, ErrAcquire)
	for line := range strings.SplitSeq(err.Error(), "\n") {
		assert.True(t, strings.HasPrefix(line, "spec.module: "), "line: %s", line)
	}
}
