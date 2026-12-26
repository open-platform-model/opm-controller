package render

import (
	"github.com/open-platform-model/library/opm/kernel"
)

// RenderResult holds the output of a successful RenderModule call: the
// rendered objects as the kernel made them, each as JSON with no CUE value,
// and the render's plain data. It carries no inventory entries and no
// digest: the reconciler reads the JSON once and builds both from it.
type RenderResult struct {
	// Resources is the ordered list of rendered Kubernetes objects, as the
	// kernel returned them: each holds the JSON of one object, made by the
	// kernel when it rendered, and the instance, component and transformer
	// that rendered it. The bytes are read-only.
	Resources []*kernel.Compiled

	// Warnings are the render's advisory findings, worded by the controller
	// (renderWarnings) from the diagnostics' rows: effectively-optional unhandled
	// traits and, under the Warn skew policy, catalog version skew. Unresolved
	// demands (undemandable resources, unhandled load-bearing traits) refuse the
	// render instead of landing here (enhancement 0010). The reconciler emits them as
	// RenderWarning events on transition, keyed on the rows below rather than on
	// these strings.
	Warnings []string

	// UnhandledTraits maps a component to the effectively-optional traits no
	// matched transformer handles, as the build reported it. Plain data: the
	// facts behind the trait warnings, the reconciler's transition key.
	UnhandledTraits map[string][]string

	// ResolvedVersions are the per-path version rows the build reports
	// (enhancement 0019): for every OPM-namespace path the instance module requires,
	// the build it asked for and the build the platform carries. Plain data;
	// the reconciler logs them at debug level, and a row marked Newer is the
	// fact behind a skew warning.
	ResolvedVersions []kernel.ResolvedVersion

	// RequiredContracts is the kernel's contract demand for the instance
	// (enhancement 0013): every #resources and #traits key of every component,
	// sorted and deduplicated, in the keyspace
	// TransformerRegistration.spec.provides carries. The render build
	// computes it from the instance alone and does not narrow it by the
	// platform, so it does not move when the platform does. Never nil. The
	// reconciler persists it on status.requiredContracts, where the claim
	// reconciler's removal guard intersects it with a claim's provides to
	// count that claim's dependents (enhancement 0015).
	RequiredContracts []string

	// ModuleVersion is the version the rendered instance's source module
	// declares in metadata.version, as the module spells it (bare SemVer),
	// read off the instance the same way on both render paths. Empty when it
	// cannot be read as a concrete string; that never fails the render. The
	// reconciler records it on status.lastAppliedVersion.
	ModuleVersion string

	// ModulePath is the path the rendered instance's source module declares in
	// metadata.modulePath, read as ModuleVersion is. Set for a ModulePackage,
	// whose spec names no module.
	ModulePath string

	// PlatformIdentity is the identity of the generated platform package this
	// render built against, in its string form (enhancement 0015):
	// the Platform CR generation plus a digest of the active claims' catalog
	// coordinates. A render holds its package under a lease for its whole
	// duration, so this is the exact registry state the render consumed, even
	// when a newer package was generated while it ran.
	PlatformIdentity string

	// SkewPolicy is the catalog skew policy of the platform record this
	// render leased, spelled as Platform.spec.skewPolicy spells it ("Warn" or
	// "Refuse"). Together with PlatformIdentity it names the platform the
	// render actually used; the reconciler records both in the render input
	// key.
	SkewPolicy string
}
