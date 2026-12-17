## ADDED Requirements

### Requirement: The release config rewrites no site page
The `extra-files` of the root package in `release-please-config.json` SHALL NOT hold a page under `docs/site/`. A site page names a version through a docs-kit placeholder, which no release tool rewrites.

#### Scenario: The release config names no site page
- **WHEN** `release-please-config.json` is read
- **THEN** the `extra-files` of the package `"."` hold `internal/version/version.go` and no path under `docs/site/`

## REMOVED Requirements

### Requirement: The install page's controller version sits in release-please blocks
**Reason**: The install page names the controller version through the docs-kit placeholder `{{opm:opm-controller.version}}`, which the site fills when it pulls the docs bundle. The page holds no release-please block, and the release config no longer lists the page.
**Migration**: The requirement "The install page names its versions through placeholders" of the capability `docs-bundle` takes its place. A released bundle still names its own release: the site fills the placeholder with the version of the bundle that it pulled.

### Requirement: The install page's version blocks are tested
**Reason**: The blocks that the test read are gone. A test that compares the page with the `Version` constant has nothing to compare.
**Migration**: The scenarios "The install page names its three versions through placeholders" and "No site page holds a release tool block" of the capability `docs-bundle`, and the scenario "The release config names no site page" above, take its place. The lint of the pinned docs-kit release refuses a placeholder whose name it does not know.
