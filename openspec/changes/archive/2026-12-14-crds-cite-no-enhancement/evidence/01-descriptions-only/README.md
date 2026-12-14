# Trial: a citation removed from an API comment changes descriptions only

Run on 2026-12-14 in a scratch copy of the tree at `origin/main` (`16968b93`), made with `git archive`. Nothing in the repo changed.

## What was tried

1. In the copy, every `(enhancement NNNN)` was cut out of the Go comments under `api/v1alpha1/` with one `sed` call. This cut is a stand-in for the real edit: it leaves broken sentences, so the build writes each sentence again by hand.
2. `controller-gen` v0.20.1 (the version in `Taskfile.yml`) generated the CRDs again, with the arguments of `task dev:manifests`.
3. `compare.py` loaded each CRD file before and after, deleted every `description` key at any depth and compared what was left.
4. `hack/controller-module/generate.sh` generated the install module's CUE data from the copy into a scratch folder.

## What it showed

- `compare-output.txt`: each of the four CRD files is equal apart from descriptions. `compare.py` exited 0.
- `crd-diff-trial.txt`: 22 lines differ, all inside descriptions. Three of them show a sentence that the plain cut breaks, for example a description line that starts with `: a TransformerRegistration counts its`.
- The generated CRDs then hold no enhancement citation (0 matches in each file).
- The generated CUE copy of the CRDs then holds no citation either (0 matches), and the generated RBAC file has the same bytes as the tracked one.

## What it does not show

- The final wording. The trial removed the words only.
- `dist/install.yaml`. A render of `config/default` of the unchanged tree differs from the tracked file in 13 lines, all description lines of one earlier change (the leading `v` of a catalog version). That was measured apart from this trial, with `hack/render-config.sh`.

## Run it again

`python3 compare.py <folder of the CRDs before> <folder of the CRDs after>`. It needs PyYAML.
