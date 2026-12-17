## REMOVED Requirements

### Requirement: deps:cascade warns about install page drift and leaves the page unchanged
**Reason**: The task reads no site page. Its check of the install page's sample versions was taken out when those versions left the page, and the requirement stayed behind. The page now names the catalog through a docs-kit placeholder and names no core version, so it holds no version that a cascade could leave behind.
**Migration**: None. The task has no step that reads or writes a page under `docs/site/`. The site fills the catalog version of the page from the docs bundle of the catalog.
