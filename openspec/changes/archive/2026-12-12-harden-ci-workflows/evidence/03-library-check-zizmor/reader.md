# Reader notes: cargo zizmor 1.33.1

Written by the session on 2026-12-12, from the sheet and from read-only calls of the GitHub API. No
separate reader agent ran: this session may start no sub-agent.

- Flags of the sheet: none.
- Look-alike name: none found. The crate, the PyPI package and the GitHub project
  `zizmorcore/zizmor` share the name, and the release file comes from that GitHub project.
- Security reports: the project has one published advisory (2026-07-21, medium: debug logging
  prints the GitHub credentials that it was given). The scan of this change runs offline with no
  token and no debug logging, so the advisory does not reach it. No `SECURITY.md` stands at the
  root of the repository.
- The release file of v1.33.1 for linux amd64 carries two attestations in the GitHub API, and its
  sha256 equals the pin of this change.
- Scorecard and direct dependencies read `unknown` on the sheet. The change runs the prebuilt
  release file, checked against a committed sha256, and builds nothing from the crate.
- The library repository checked the same version on the same day, with the same result.
