# ADR-022: Annotations on a Namespace Suspend Its Apps and Decide About Their Deletion

## Status

Accepted on 2026-12-30. The project owner approved the names, the allowed values and the rule that a "no" wins; the record was written with the change.

## Context

`spec.suspend` and `spec.prune` are set on each ModuleInstance and ModulePackage. To repair a namespace, an administrator had to suspend every app in it, remember which ones were suspended before, and could not hold an app that somebody added in the meantime. To protect or clean up a namespace, the same held for `spec.prune`. No setting said what counts for a whole cluster.

The controller deletes with the rights of an app's ServiceAccount, which often may not read its Namespace. What a delete takes away does not come back. Kubernetes stores any text as the value of an annotation, so a typing error cannot be refused.

## Decision

The controller reads two annotations of the Namespace that holds the ModuleInstance or ModulePackage: `opmodel.dev/suspend` and `opmodel.dev/prune`. The parameter `--default-prune` says what counts when neither the app nor its namespace says something.

An app is suspended when `spec.suspend` or the annotation says so. There is no way to take one app out of a suspended namespace.

For deletion a "no" wins, wherever it is set: `spec.prune: false`, then the annotation `"false"`, then `spec.prune: true`, then the annotation `"true"`, then the default. For this `spec.prune` tells "false" from "not set".

Only `"true"` and `"false"` are allowed. For any other value the careful side counts, suspended and kept, and every app of the namespace reports the error. The library reads the values, so that the controller and the CLI read them alike.

The controller reads the Namespace with its own identity: from its cache to decide about an apply and to report, and from the API server right before it deletes. When that read fails, it deletes nothing and tries again. `status.prune` reports the answer and what decided it. It is a report and never the source of a delete.

Three alternatives were considered. The target namespace of a package could count instead of the one that holds it, but a package has one target only by convention, and a user of the target could then stop the apps of an administrator. Labels in place of annotations can be selected on, but nothing selects on these. An admission webhook could refuse a wrong value, but the controller would then depend on one for a safety rule.

## Consequences

**Positive:** One command holds a namespace, also for apps that come later, and one command ends it. `spec.suspend` of each app stays as it was.

**Positive:** A mistake in a value, a missing right or a failed read never leads to a delete.

**Negative:** The role of the controller needs `list` and `watch` on namespaces. The new image does not run with the role of an earlier release.

**Negative:** An older controller ignores the annotations. After a step back, an app that only its namespace suspended starts again.

**Negative:** An older CLI does not know `status.prune`, and can say before a delete that the objects stay when the annotation or the default lets the controller delete them.

**Trade-off:** An annotation on the target namespace of a package has no effect on the package. The page about the annotations names the case.
