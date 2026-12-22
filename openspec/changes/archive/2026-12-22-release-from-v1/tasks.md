## 1. Release from `v1`

Seam: `release-line.sh` offline test; `image.sh` offline test; the workflow scan test and the
wiring check.

- [x] 1.1 Add `.github/scripts/release-line.sh`, its test and `task release-line:test`
- [x] 1.2 Serve `main` and `v1` in `release.yml`: the release-line job, the target branch, the
  `latest` answer, the docs runs on `main`, the module image dispatch and the recovery dispatch
- [x] 1.3 Make `module-image.yml` work on the dispatched branch, and refuse in `image.sh` a tag of
  another branch
- [x] 1.4 Run `Lint`, `Tests`, `E2E Tests` and `Cite lint` on pushes to `v1`, and add the
  release-line check to `Lint`
- [x] 1.5 Add the input `refresh-units` to `docs.yml`
- [x] 1.6 Publish a controller release that is not the highest final version with
  `make_latest=false`
- [x] 1.7 Accept `v1` in the documented signature check, and describe the release branches in
  `AGENTS.md` and `references/`
