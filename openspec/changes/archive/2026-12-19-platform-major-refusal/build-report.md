# Build report

Base: main

## Slices

### S1: Refuse a core major mismatch with its own reason

- `5d779875` test(controller): cover the CoreMajorMismatch refusal
- `9998bf16` fix(controller): report a core major mismatch as CoreMajorMismatch

### S2: Describe CoreMajorMismatch in the docs

- `acf5e93d` test(docs): hold the install page to CoreMajorMismatch
- `3e93a91e` test(docs): wrap two long lines of the install page test
- `8f46f1f4` docs(site): describe the CoreMajorMismatch reason

Plan commits during the build: `130cb3a3` docs(openspec): prove the install page of S2 by its test (`Refine-Of: S2`), `cb776a03` docs(openspec): record the plan gate of the S2 refine.

## Assumptions

- S1 test writer. How do the specs reach the reconciler when the kernel is a concrete type? Through a test helper that sends the error through `platformBuildRefusal` and `failReconcile`, as the call site does. So the specs do not prove the real call site. The session checked by hand that `Reconcile` calls `platformBuildRefusal` where `AcquirePlatformFromDir` fails.
- S1 test writer. Which recheck does a bare mismatch get? The stalled interval, from the decision on the recheck. No test covers a transient cause inside a mismatch.
- S1 test writer. How do the tests name the reason? By its literal, `CoreMajorMismatch`, because the string is the public contract.
- S1 code writer. Should the API comment name the fix? Yes: a short hint for a site reader to pin a version built on the controller's core major.
- S1 code writer. Why stage the regenerated files? `task controller-module:drift` compares `config/` with the git index.
- S2 test writer. Can a sentence about an older build name `Generated`, `RenderFailed` or `BuildFailed` in a negation? No: the test reads the scenario strictly.
- S2 test writer. Is the restart half of the docs-bundle requirement (no platform held, instances report `PlatformNotReady`) tested? No: no test reads it.
- S2 code writer. Can the core 2 move paragraph keep "can then report `RenderFailed`" for an instance whose module is still on core 2? Yes: that paragraph is outside the Platform step that the test reads. The wording says "can", because the session did not trace it in the code.
- Docs writer. Does `docs/RENDERING.md` need to name the refusal? Yes: it lists the Platform refusal reasons and says how `PlatformNotReady` recovers.

## Bugs

None fixed, none left, no fix slice, no lead.

## Disputed tests

None.

## Guard tests

None. `TestCoreMajorCheckJudgesBothWordings` passes before the page change by design: it tests the check of the install page test on fixed steps, not the page.

## Base and checkout failures

None.

## Failed checks

- S2, round 1: the check command (`task dev:lint`, `lll`) failed on two lines over 120 characters in the locked test file `test/docs/install_page_test.go`. The page edits were set aside in a stash. A fresh test writer wrapped the two lines with no change of behaviour. The red check passed again on the old page, and the correction was committed as `3e93a91e`. The stash was popped. No fresh code writer ran after the correction: the page text was the same and the slice test list passed on it.

## Stops

- S2: design flaw. The first S2 writer found that `test/docs/install_page_test.go` holds the install page to the old sentence, while the seam map said that no test proves the docs. The build stopped. The refine changed the seam of the install page to that test (`130cb3a3`), and the owner approved the refined plan. The build resumed at S2, tests first. The page edits of the first writer were kept and reused.

## Project rules

Project rules: i2c.yaml repo.rules.commit, repo.rules.release, AGENTS.md ## Text rules

## Check command

Check command: `task check:commit`, passed at each code commit and after the docs commit.

## Docs

- `a42b45e4` docs: name CoreMajorMismatch in the rendering note and the install check

## Numbers

| Slice | Scenarios | Tests | Seconds of its test list |
| --- | --- | --- | --- |
| S1 | 5 | 13 | 94.9 |
| S2 | 1 | 2 | 102.7 |

| Stage | Seconds of the whole suite |
| --- | --- |
| Set-up | 97.2 |
| Whole suite and docs | 95 |
| Whole suite and docs | 106.7 |

## Fix round

Round 1, after verify pass 1.

| Finding | Check | Route | Outcome |
| --- | --- | --- | --- |
| F1 | code_review | past-commit | answered: the owner keeps `a42b45e4` as it is |
| F2 | code_review | past-commit | answered: the owner keeps `9998bf16` as it is |
| F6 | unasked | owner | answered: the owner keeps the `docs/RENDERING.md` text; the Docs list of `design.md` names it |
| F7 | unasked | owner | answered: the owner keeps the check step sentence; the Docs list of `design.md` names it |
| F9 | scenario_line | test-first | fixed in `bfdbc396` |
| F10 | fails_when_line | test-first | fixed in `bfdbc396` |
| F12 | docs | test-first | fixed in `8e077574` (spec edit and tests) and `9b06e7fe` (docs) |

- F12 records the owner's answer "Correct it everywhere" on the restart sentence (lead F8, debt D4). The answer changed the docs-bundle delta spec: the requirement now says that after a restart only an instance whose inputs change reports `PlatformNotReady`, with the new scenario "A restart of the controller after a core major refusal" in S2. The tests commit `8e077574` carries the spec edit. The new page check was red on the old page for the right reason; the two table tests of the checks pass as guards.
- F12 needed no code writer: the fix is in docs only, and a code writer changes no doc.
- Commits of the round: `bfdbc396` (tests), `8e077574` (spec edit and tests), `9b06e7fe` (docs).
- Questions to the owner: five, in one Inbox message; all answered with the recommended option.
- Leads: F3 (D1), F4 (D2), F5 (D3), F11 (D5). F8 (D4) became F12.
- Test command: exit 0. Check command: exit 0 (62 OpenSpec items).

### Answers

- Answer: past | a42b45e40b4feece30d85936b2c802655abf65eb | keep | title has no scope | 2026-12-19T11:31Z
- Answer: past | 9998bf168b3c5be075ad9d308edb1a4499944561 | keep | body restates the diff | 2026-12-19T11:31Z

## Fix round

Round 2, after verify pass 2.

| Finding | Check | Route | Outcome |
| --- | --- | --- | --- |
| F21 | code_review | past-commit | answered: the owner keeps `f7cf8c63` as it is |
| F22 | code_review | past-commit | answered: the owner keeps `3e93a91e` as it is |
| F23 | code_review | past-commit | answered: the owner keeps `bfdbc396` as it is |
| F24 | code_review | docs | fixed in `2fc7ca40` |
| F25 | code_review | fix | fixed in `e6057e90` (the Research & Decisions section of `design.md`) |
| F26 | code_review | fix | fixed in `e6057e90` (task 2.1 names the restart scenario) |
| F27 | scenario_line | test-first | fixed in `e6057e90` |
| F30 | docs | test-first | fixed in `e6057e90` (spec edit and tests) and `2fc7ca40` (docs) |
| F31 | docs | test-first | fixed in `2fc7ca40` |
| F32 | openspec | owner | answered: the owner's answer "Correct it with the interval" changed the spec, which no longer limits `PlatformNotReady` to an instance whose inputs change, so the core 2 upgrade sentence agrees with it |

- The owner's answer "Correct it with the interval" replaced the round 1 answer on the restart sentence: after a restart an unchanged instance skips its render only until `--drift-render-interval` has passed. The tests commit `e6057e90` carries the spec edit, the plan edits of F25 and F26, and `decisions.md` printed again. The restart page check was red on the old page for the right reason; the two table tests of the checks pass as guards.
- No code writer ran: no finding needed a code change. The plan edits of F25 and F26 are change-folder text that the session wrote.
- F31 has no test: the plan gives the conditions page no test.
- F24: the instance's core major is not checked by the kernel, so its render fails at the first step that breaks, with `RenderFailed` or `ResolutionFailed`; the page now states the failure as a rule and names both reasons.
- The mechanical sub-agent of pass 2 was started with a model named, against the flow rule; its result stands.
- Commits of the round: `e6057e90` (tests, spec and plan edits), `2fc7ca40` (docs).
- Questions to the owner: four, in one Inbox message; all answered with the recommended option.
- Leads: F13 (D6), F14 (D7), F15 (D8), F18 (D9). The tests commit also renamed `restartParagraphHoldsAll` and corrected the doc comment of F14.
- Test command: exit 0. Check command: exit 0 (62 OpenSpec items).

### Answers

- Answer: past | f7cf8c6332e06801b8dcd8aa954c26234282c2df | keep | body restates the diff | 2026-12-19T12:05Z
- Answer: past | 3e93a91ed3069c3b99dce64dd6b81536af94d413 | keep | tests commit title names the edit | 2026-12-19T12:05Z
- Answer: past | bfdbc396cacb87426f917361fcc5e3869039967b | keep | tests commit title names the edit | 2026-12-19T12:05Z

## Fix round

Round 3, after verify pass 3.

| Finding | Check | Route | Outcome |
| --- | --- | --- | --- |
| F41 | code_review | fix | fixed in `01f1b698` (RFC 2119 keywords in the goals and non-goals of `design.md`) |
| F42 | code_review | docs | fixed in `d8c7ed69` |
| F43 | code_review | docs | fixed in `d8c7ed69` |
| F51 | docs | docs | fixed in `d8c7ed69` |
| F52 | docs | docs | fixed in `d8c7ed69` |
| F53 | verify_rules | fix | fixed in `01f1b698` |

- F51 and F52: a skipped instance renders on the first reconcile after `--drift-render-interval`, and it requeues on `--instance-reconcile-interval` (`judgeSkippedInstance` in `internal/reconcile/moduleinstance.go`). The pages and `design.md` now give the wait as at most the two intervals together, as the `Drifted` row and ADR-019 do. The spec scenario stays as it is: it says "once `--drift-render-interval` has passed" and claims no bound.
- No test writer ran: no finding needed a test change. The install page test still holds the restart paragraph and the core 2 paragraph.
- The plan edit of F41 is change-folder text that the session wrote; the code writer changed only the doc comment of `PlatformReconciler`.
- Commits of the round: `01f1b698` (fix), `d8c7ed69` (docs).
- Questions to the owner: none.
- Leads: F33 (D10), F34 (D11), F35 (D12).
- Test command: exit 0. Check command: exit 0 (62 OpenSpec items).
