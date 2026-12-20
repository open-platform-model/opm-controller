# Build report: stale-moduleresolved

Base: main

## Slices

- S1, ModuleResolved is Unknown after a failed render
  - `7f1b4103` test(controller): cover ModuleResolved after a failed render and the CUE form
  - `58bbab88` fix(controller): set ModuleResolved to Unknown after a failed render
- S2, Describe ModuleResolved in the docs (text only)
  - `66ebc0db` docs(diagnostics): describe ModuleResolved Unknown after a failed render

## Assumptions

- Test writer, S1:
  - What message does the Unknown helper set? The exact text of the interface sheet, `module not confirmed: <ref>: the render did not succeed`. The unit test asserts it by equality and checks that it holds no "failed to resolve" or "not resolved".
  - What makes the stalled render error of the scenario? A plain wrapped render error, which `renderFailureReason` classifies as `RenderFailed`.
  - How do the envtest specs check that the message names the spec version? By a substring match on the reference in the CUE form. Only the True message is asserted by equality, because the spec gives it in full.
  - Is "A failed first render" tested on each reason of Ready? Yes: one table entry each for `PlatformNotReady`, the transient `ResolutionFailed` and the stalled `RenderFailed`.
  - Is the timeout tested as a first render? Yes. The scenario asks for no earlier success.
  - What module paths do the specs use? `opmodel.dev/...` paths, as the spec examples do. The stub renderers reach no registry.
- Code writer, S1:
  - Does `classifyRenderError` need a new parameter? No. It reads `mi.Spec` for the reference.
  - What counts as a major in the path? `@v` and one or more digits, after the last `@v`. A path with no such suffix stays whole.
- Text writer, S2:
  - Which row layout? The comment-placeholder style of the rows beside it.
  - How is the new row named? `the reason of Ready`, because the reason varies.
  - Which reasons are listed? `PlatformNotReady`, `ResolutionFailed`, `RenderFailed` with the other stalled render reasons, and `RenderTimedOut`.
- Docs pass:
  - Does the source row of `docs/RENDERING.md` name the message form? No. It names the spec fields, so it stays.

## Bugs, fix slices and leads

None.

## Disputed tests

None.

## Guard tests

- S1, It "sets ModuleResolved to True with the module in the CUE form after a render that succeeds": guards "A render that succeeds". Its input path has no major, and the code before the change already gave that message. The spec after it, with a path that ends in its major, is red before the code.

## Base failures and checkout failures

None.

## Failed checks

None. Each break of the code writer made its listed tests fail on their assertions.

## Stops

- The build first started in a fork that could not start sub-agents. It stopped at Set-up and resumed in the main session. No owner answer was needed.

## Commits and commands

- Project rules: `i2c.yaml` at the repo root.
- Check command: `task check:commit`, passed at each code commit (62 of 62).
- Test command: `task dev:test`, passed at Set-up, at each slice and after the docs pass.

## Docs

No doc changed in the docs pass. S2 changed `docs/site/diagnostics/controller-conditions.md`.

## Numbers

| Slice | Scenarios | Tests | Seconds of its test list |
| --- | --- | --- | --- |
| S1 | 7 | 11 | 108.6 |

| Stage | Seconds of the whole suite |
| --- | --- |
| Set-up | 91.3 |
| Whole suite and docs | 105.1 |
| Whole suite and docs | 107.9 |

## Fix round

Round 1, after verify pass 1. Base: main.

- F1, code_review: `design.md` had no Research and Decisions section. Route: fix. Outcome: fixed by `a269433a` chore(openspec): add the research and decisions of stale-moduleresolved.
- Leads F2 to F7 (smell): listed in the verify report, debt entries D15 to D20. No route.
- Test lock: no test file changed since `28c3ceaa`.
- Test command `task dev:test`: passes. Check command `task check:commit`: passes, 62 of 62.
- Questions to the owner: none.
- Project rules: `i2c.yaml` at the repo root.
