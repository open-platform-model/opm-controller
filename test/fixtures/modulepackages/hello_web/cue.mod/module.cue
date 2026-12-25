module: "testing.opmodel.dev/releases/controller/hello_web@v0"
language: {
	version: "v0.17.0"
}
source: {
	kind: "self"
}
deps: {
	"opmodel.dev/catalogs/opm@v4": {
		v: "v4.10.1"
	}
	"opmodel.dev/core@v1": {
		v: "v1.2.0"
	}
	"testing.opmodel.dev/modules/controller/hello_web@v0": {
		v: "v0.1.17"
	}
}
