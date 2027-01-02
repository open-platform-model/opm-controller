## Context

`Healthy` is judged at the end of each reconcile that went well, and again after half the time since the last apply, 5 seconds to 2 minutes. A stuck Deployment is looked at every 30 minutes. `spec.dependsOn` stops a package before its source is even resolved.

## Goals / Non-Goals

**Goals:** a failure that is final is named, `Healthy` is timely while somebody may wait for it, and a package can wait for one that works.

**Non-Goals:** a ModuleInstance that waits for another one. A change of `Ready`. Watching the objects of every app for health.

## Research & Decisions

### What has failed is judged by the library

**Decision**: `health.Failed` says that a Job or a Deployment failed, and its reason is the reason of `Healthy`. `JobFailed` wins over `ProgressDeadlineExceeded`, because a stuck rollout can still go on and a failed Job cannot.

### The faster look

**Decision**: in the 10 minutes after an apply, an undo or a request, an app that is not healthy is judged every 5 to 10 seconds, also when it is stuck or has failed. After that the times are as before. 10 and not 15 seconds, so that the reads have time.
**Rationale**: `kubectl wait` and the CLI read the condition. A look costs one read for each object and no render, unless the controller runs with `--drift-render-interval=0`.
**How**: the time of the last apply stands in the status. That of an undo or a request is kept in memory, because no status field is wanted for it. A restart of the controller looks at each app once, and then counts from the last apply.

### What `waitFor: Healthy` asks

**Decision**: the other package must be `Ready` and `Healthy`, both `True`, and the controller must have seen its present generation.
**Rationale**: a package whose new version failed can still be healthy with the old one. Waiting for that would start the shop on a database that is not as Git says.

### Nothing is installed, or only a new version waits

**Decision**: a package that was never applied does nothing until the wait ends. One that was applied goes on as always as long as its render gives what was applied. When a new artifact is served, or the render differs, the new version waits.
**How**: the last render, which an undo keeps in memory, takes the place of the new one in that reconcile. So comparing, undoing and creating deleted objects work as always, and the record of the last apply stays. A new artifact is not downloaded while it waits.
**An apply that began goes on**, also when the other package turns unhealthy meanwhile, because half of a version is no state to wait in.
**Limits**: without `Report` or `Undo` there is no kept render, so while a version waits only `Healthy` is judged. The same holds after a restart of the controller during the wait, because the source does not serve the earlier artifact any more. `Drifted` is `Unknown` then, so that nobody reads `InSync`.

### `Ready` and `Reconciling`

**Decision**: `Reconciling=True` with `DependencyNotHealthy` only while something waits. `Ready=True` stays as it is, with the generation it was about, so that `kubectl wait --for=condition=Ready` does not take the old version for a changed spec. Before the first install `Ready` is `Unknown` with the same reason.

## Interfaces

```yaml
kind: ModulePackage
spec:
  dependsOn:
    - name: database
      waitFor: Healthy   # Ready (default) or Healthy
```

Reconcile phases: before Source (a package that waits for `Ready`, or that was never applied), after Source (one whose source serves a new artifact), before Plan (a render that differs). Status: `Healthy=False/JobFailed`, `Reconciling=True/DependencyNotHealthy`.

## Risks / Trade-offs

- [Two packages get new versions in one push: the shop may be looked at before the database has seen its own] -> as with `Ready` today. The source of each is a reconcile of its own.
- [A stuck app costs reads every 10 seconds for 10 minutes] -> at most 60 looks, and then as before.
