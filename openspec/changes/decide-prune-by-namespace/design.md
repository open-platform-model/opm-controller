## Context

`spec.prune` is read in four places: the prune after an apply and the deletion cleanup, each for both kinds, and the check whether another app that lists the same object is going away. It is a plain boolean, so `false` and "not set" cannot be told apart. The controller already watches the annotations of namespaces and has one function that reads them.

## Research & Decisions

### A no wins
**Explored**: The setting nearest to the app wins, as in most tools, and "no" wins.
**Decision**: A "no" wins, wherever it is set.
**Rationale**: What stayed by mistake is quickly deleted, and what was deleted does not come back. An administrator who protects a namespace must not have to look at each app.

### Reading live
**Context**: The suspend annotation is read from the copy that the watch keeps. That copy can be a moment old.
**Decision**: Before a deletion the namespace is read from the API server. The report in `status.prune` uses the copy.
**Rationale**: A deletion cannot be undone, and one read per deletion costs nothing. A report that is a moment old is corrected by the watch.
**Consequence**: When the read fails, nothing is deleted and the attempt is repeated. Only an app that says "no" itself needs no answer.

### One function
**Decision**: One function takes `spec.prune`, the annotation and the default, and returns the answer, what decided it, and a sentence for messages. Every place asks it. The default reaches it as `DefaultPrune` in the two reconcilers and in the parameters of the two reconcile functions, and `cmd` sets it from the launch parameter.

### Writing the status
**Explored**: The write at the end of a reconcile; a write of its own.
**Decision**: A write of its own at the start of a reconcile, only when the answer, its source or the message changed.
**Rationale**: A reconcile has six ways to end, and some of them write nothing on purpose. One write at the start holds for all.

### Another app that lists the same object
**Context**: An object that two apps list is kept until the last one goes. An app that is being deleted counts as going only when it deletes its objects.
**Decision**: The question is asked for the other app with the annotation of its own namespace, and only for apps that are being deleted and list one of the objects.
**Rationale**: Otherwise two apps that are deleted together would each think that the other one goes, and the object that one namespace protects would be deleted.

### `spec.prune` as a pointer
**Decision**: The Go field becomes `*bool`. The schema of the CRD stays a boolean that may be absent.
**Rationale**: Only so do `false` and "not set" differ. Objects in the cluster keep their form.

### The name `from`
**Decision**: `Spec`, `Namespace` and `Default`.
**Rationale**: They hold for both kinds.

### No setting in the controller module
**Decision**: The parameter goes through `#config.extraArgs`.
**Rationale**: It works today, and a setting could never be taken away.

## Risks

- **A cli 1.6.0 beside this controller** says wrongly that objects stay. The release notes say which one to update first.
- **Somebody sets `--default-prune` on a cluster in use.** From then on a deleted app without `spec.prune` is gone. Nothing is deleted at the moment of the change, and `status.prune` shows on each app what would happen.
