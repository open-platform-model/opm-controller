package render

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// What a ModuleInstance and a ModulePackage say about a registry that does not
// serve a module: true for each answer, with the next step when the answer can
// mean that access is refused.
func TestRegistryAnswersInTheMessage(t *testing.T) {
	const hint = "registryAuth.secretName"
	answering := func(code int) string {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(code) }))
		t.Cleanup(srv.Close)
		return strings.TrimPrefix(srv.URL, "http://") + "+insecure"
	}
	// A loopback name other than 127.0.0.1 is spoken to over TLS, and the
	// certificate of the test server does not hold it.
	untrusted := func() string {
		srv := httptest.NewUnstartedServer(http.NotFoundHandler())
		listener, err := net.Listen("tcp", "127.0.0.2:0")
		require.NoError(t, err)
		srv.Listener = listener
		srv.StartTLS()
		t.Cleanup(srv.Close)
		return strings.TrimPrefix(srv.URL, "https://")
	}
	tests := []struct {
		name  string
		reg   string
		want  string
		login bool
	}{
		{"401", answering(401), "the registry refused access to example.test/fetch/dep@v0.1.0", true},
		// CUE drops the status of a refused tag lookup, so a module that does
		// not exist and one the registry refuses read the same.
		{"403", answering(403), "is not in the registry, or access to it is refused", true},
		{"no such module", answering(404), "example.test/fetch/dep@v0.1.0 is not in the registry", true},
		{"429", answering(429), "the registry limits the number of requests", false},
		{"untrusted certificate", untrusted(), "the certificate of the registry is not trusted", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			isolateCUECache(t)
			_, moduleErr := moduleRendererFor(tt.reg).RenderModule(
				context.Background(), "a", "default", "example.test/fetch/dep@v0", "v0.1.0", nil)
			packages := newPackageRenderer()
			packages.Kernel = moduleRendererFor(tt.reg).Kernel
			_, _, packageErr := packages.Render(context.Background(), dependentInstancePackage(t))

			for kind, err := range map[string]error{"ModuleInstance": moduleErr, "ModulePackage": packageErr} {
				require.Error(t, err, kind)
				assert.Contains(t, err.Error(), tt.want, kind)
				assert.Equal(t, tt.login, strings.Contains(err.Error(), hint), "%s: %s", kind, err)
			}
		})
	}
}
