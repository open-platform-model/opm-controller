## Purpose

Define the Kubernetes events the reconcilers emit across the reconcile phases:
which outcomes produce a `Normal` or `Warning` event, their reasons and action
verbs, the events.k8s.io/v1 recorder they go through, and when a successful
render's advisory findings are surfaced as events.

## Requirements

### Requirement: Events emitted on successful apply
The controller MUST emit a `Normal` event when apply succeeds. The note SHALL also name each object with the fields that `opmodel.dev/unmanaged-fields` names and whose value is not the one of the render.

#### Scenario: Apply success event
- **GIVEN** a ModuleRelease whose reconcile reaches Phase 5 and applies resources
- **WHEN** apply completes successfully
- **THEN** a `Normal` event with reason `Applied` is emitted
- **AND** the event message includes the count of created/updated/unchanged resources

#### Scenario: A field was left alone
- **WHEN** a new version is applied over a Deployment that names `.spec.replicas` and has another count
- **THEN** the note names the Deployment and `.spec.replicas`, and no value

### Requirement: Events emitted on apply failure
The controller MUST emit a `Warning` event when apply fails.

#### Scenario: Apply failure event
- **GIVEN** a ModuleRelease whose Phase 5 apply fails
- **WHEN** the reconcile completes
- **THEN** a `Warning` event with reason `ApplyFailed` is emitted
- **AND** the event message includes the error description

### Requirement: Events emitted on prune
The controller MUST emit a `Normal` event when prune succeeds.

#### Scenario: Prune success event
- **GIVEN** a ModuleRelease with stale resources pruned in Phase 6
- **WHEN** prune completes successfully
- **THEN** a `Normal` event with reason `Pruned` is emitted with deleted count

### Requirement: Events emitted on source not ready
The controller MUST emit a `Warning` event when the source is not ready.

#### Scenario: Source not ready event
- **GIVEN** a ModuleRelease whose OCIRepository source is not ready
- **WHEN** Phase 1 detects the source is not ready
- **THEN** a `Warning` event with reason `SourceNotReady` is emitted

### Requirement: Events emitted on render failure
The controller MUST emit a `Warning` event when CUE rendering fails.

#### Scenario: Render failure event
- **GIVEN** a ModuleRelease whose CUE evaluation fails in Phase 3
- **WHEN** the reconcile completes
- **THEN** a `Warning` event with reason `RenderFailed` is emitted

### Requirement: Events emitted on suspend/resume
The controller MUST emit `Normal` events when entering or exiting suspend.

#### Scenario: Suspend event
- **GIVEN** a ModuleRelease with `spec.suspend=true`
- **WHEN** the controller reconciles and detects suspend
- **THEN** a `Normal` event with reason `Suspended` is emitted

### Requirement: Events emitted on overall success
The controller MUST emit a `Normal` event on full reconcile success.

#### Scenario: Reconciliation succeeded event
- **GIVEN** a ModuleRelease whose full reconcile (phases 0-7) completes successfully
- **WHEN** Phase 7 commits status
- **THEN** a `Normal` event with reason `ReconciliationSucceeded` is emitted

### Requirement: Events carry a stable action verb
Every event emitted by the controller MUST include a non-empty `action` field (events.k8s.io/v1) drawn from a fixed vocabulary tied to the reconcile phase rather than the outcome.

#### Scenario: Apply phase events share the Apply action
- **GIVEN** a ModuleRelease whose Phase 5 emits either `Applied` or `ApplyFailed`
- **WHEN** the event is observed via the events.k8s.io/v1 API
- **THEN** the `action` field equals `Apply` for both success and failure

#### Scenario: Prune phase events share the Prune action
- **GIVEN** a ModuleRelease whose Phase 6 emits either `Pruned` or `PruneFailed`
- **WHEN** the event is observed
- **THEN** the `action` field equals `Prune`

#### Scenario: Suspend and resume use distinct actions
- **GIVEN** a ModuleRelease entering or exiting suspend
- **WHEN** the corresponding `Suspended` or `Resumed` event is emitted
- **THEN** the `action` field equals `Suspend` or `Resume` respectively

#### Scenario: NoOp and overall success use the Reconcile action
- **GIVEN** a ModuleRelease whose reconcile completes with no drift, or completes Phase 7 successfully
- **WHEN** the corresponding `NoOp` or `ReconciliationSucceeded` event is emitted
- **THEN** the `action` field equals `Reconcile`

#### Scenario: Render-phase warnings use the Render action
- **GIVEN** a ModuleRelease whose Phase 1–4 emits `SourceNotReady`, `RenderFailed`, or a comparable warning
- **WHEN** the event is emitted
- **THEN** the `action` field equals `Render`

### Requirement: Controller uses the events.k8s.io/v1 EventRecorder
The controller MUST obtain its event recorder from `manager.GetEventRecorder` and emit events via the `client-go/tools/events.EventRecorder` interface; the legacy `client-go/tools/record.EventRecorder` MUST NOT be referenced from controller production code.

#### Scenario: No legacy event recorder references in production code
- **WHEN** `golangci-lint` runs against `cmd/` and `internal/`
- **THEN** no `staticcheck` SA1019 warning is reported for `GetEventRecorderFor`
- **AND** no production source file imports `k8s.io/client-go/tools/record`

### Requirement: Events emitted when an identity change is refused
The controller MUST emit one `Warning` event with reason `IdentityChangeUnsettled` and action `Reconcile` when it refuses a second change of the instance identity. The message MUST be the message of the `Ready` condition. It MUST NOT emit the event again while `Ready` already carries that reason.

#### Scenario: Refused identity change event
- **GIVEN** a ModuleInstance whose render carries a third identity while an identity change is not settled
- **WHEN** the controller reconciles twice
- **THEN** one `Warning` event with reason `IdentityChangeUnsettled` is emitted

### Requirement: Events emitted when an apply is refused by ownership
The controller MUST emit one `Warning` event with reason `ApplyRefused` and action `Apply` when the apply verdict refuses a reconcile. The event MUST state the count of refused objects and MUST carry, for each, the library's refusal message, owners named (at most ten objects, and fewer when the messages would take the event past 1024 characters; then the number of the rest). The event text MUST NOT carry an enhancement reference. No `Applied` event is emitted by that reconcile.

#### Scenario: A refused apply
- **GIVEN** a ModuleInstance whose render names two live objects that belong to another instance
- **WHEN** the controller reconciles
- **THEN** one `Warning` event with reason `ApplyRefused` and action `Apply` is emitted
- **AND** its message states two objects and contains the library's message for each

### Requirement: Kept claims are reported once per deletion
On the deletion path the `ClaimsKept` event MUST be emitted by the first reconcile of the cleanup that reaches a release verdict: the one that removes the finalizer, or the one that starts to wait for deleted objects. A later reconcile of the same wait MUST NOT emit it again.

#### Scenario: A waiting deletion reports its kept claims once
- **GIVEN** a ModuleInstance being deleted whose inventory holds a PersistentVolumeClaim that is kept and a Deployment that takes three rechecks to disappear
- **WHEN** the deletion completes
- **THEN** exactly one event with reason `ClaimsKept` and action `Delete` was emitted

### Requirement: A render with advisory findings emits one RenderWarning event per finding
When a render succeeds with advisory findings (catalog skew under the `Warn` policy, unhandled optional traits), the reconciler SHALL emit one Warning event per distinct finding with reason `RenderWarning` and action `Render`. A render with no findings SHALL emit none.

#### Scenario: Skew under Warn is reported once

- **WHEN** a ModuleInstance's module requires a newer catalog build than the platform pins and the policy is `Warn`
- **THEN** the instance renders, reaches `Ready=True`, and one Warning event names the path and both versions

### Requirement: RenderWarning events are emitted only when the findings change
The reconciler SHALL emit the `RenderWarning` events of a render only when the object's set of findings changes between reconciles, not on every reconcile.

#### Scenario: Unchanged warnings do not repeat

- **WHEN** the same instance reconciles again with the same warnings
- **THEN** no new warning event is emitted

### Requirement: RenderWarning text is authored by the controller and keyed on facts
The `RenderWarning` event text SHALL be authored by the controller from the render's advisory diagnostic rows; the render carries no message string to pass through. The transition check for `RenderWarning` events SHALL be keyed on the facts those rows carry (for skew, the path and both versions; for an unhandled trait, the component and the trait), so that rewording an event does not present an unchanged finding set as changed.

#### Scenario: Rewording does not re-emit

- **WHEN** the controller's warning wording changes while an object's advisory rows are unchanged between reconciles
- **THEN** no new warning event is emitted for that object

### Requirement: A ClaimsKept event is emitted when claims are kept
The controller MUST emit one `Normal` event with reason `ClaimsKept` when a prune or a deletion cleanup keeps one or more PersistentVolumeClaims. The `action` field MUST be `Prune` on the stale-prune path and `Delete` on the deletion path. On the deletion path the event MUST be emitted before the finalizer is removed.

#### Scenario: Kept claims on prune
- **GIVEN** a ModuleInstance with `spec.prune=true` whose prune kept PersistentVolumeClaim `media/old-cache`
- **WHEN** the reconcile completes
- **THEN** a `Normal` event with reason `ClaimsKept` and action `Prune` is emitted
- **AND** its message contains `media/old-cache` and the count 1

#### Scenario: Kept claims on deletion
- **GIVEN** a ModuleInstance with `spec.prune=true` being deleted, whose inventory holds PersistentVolumeClaims `media/config` and `media/cache`
- **WHEN** the deletion cleanup completes
- **THEN** a `Normal` event with reason `ClaimsKept` and action `Delete` is emitted, naming both claims

### Requirement: No ClaimsKept event is emitted when nothing was kept
The controller MUST NOT emit a `ClaimsKept` event when nothing was kept: when `spec.prune` is not true, when `spec.dataPolicy` is `Delete`, or when the stale set or the inventory holds no live claim owned by the instance.

#### Scenario: Nothing kept, no event
- **GIVEN** a ModuleInstance with `spec.prune=true` and `spec.dataPolicy=Delete` whose prune deleted a stale claim
- **WHEN** the reconcile completes
- **THEN** no event with reason `ClaimsKept` is emitted

### Requirement: The ClaimsKept message states the count, the claims and how to delete one
The `ClaimsKept` event MUST state the count, name the kept claims as `<namespace>/<name>` (at most ten, and fewer when the names would take the message past 1024 characters; then the number of the rest), say that the claims are no longer tracked, and say how to delete a claim. The event text MUST NOT carry an enhancement reference.

#### Scenario: More than ten kept claims
- **GIVEN** a deletion cleanup that keeps twelve claims
- **WHEN** the event is emitted
- **THEN** its message names ten claims and says that two more were kept

### Requirement: A ClaimConflict event is emitted when a claim recreate is refused
The controller MUST emit one `Warning` event with reason `ClaimConflict` and action `Apply` when an apply refused the forced recreate of an unmarked PersistentVolumeClaim. The controller MUST NOT also emit an `ApplyFailed` event for that apply.

#### Scenario: Refused claim recreate
- **GIVEN** a ModuleInstance with `spec.rollout.forceConflicts: true` and no `spec.dataPolicy`, whose render changes an immutable field of the live PersistentVolumeClaim `media/config`
- **WHEN** the reconcile completes
- **THEN** a `Warning` event with reason `ClaimConflict` and action `Apply` is emitted
- **AND** its message contains `media/config` and the field `spec`
- **AND** no `ApplyFailed` event is emitted

### Requirement: The ClaimConflict event names the claim and carries the Ready text
The `ClaimConflict` event MUST name the claim as `<namespace>/<name>` and carry the same text as the `Ready` condition; it therefore names the refused field when the check before the apply refused the claim, and no field when the resource manager's delete guard kept it. The event text MUST NOT carry an enhancement reference.

#### Scenario: Claim kept by the delete guard
- **GIVEN** an apply whose staged apply reached for the delete of the PersistentVolumeClaim `media/config` after its check passed
- **WHEN** the reconcile completes
- **THEN** a `Warning` event with reason `ClaimConflict` and action `Apply` is emitted
- **AND** its message contains `media/config`, names no refused field and does not say that nothing was applied

### Requirement: A LeftBehind event is emitted when objects are left in the cluster
The controller MUST emit one event with reason `LeftBehind` when a prune or a deletion cleanup leaves one or more objects in the cluster because the delete verdict skipped them. The `action` field MUST be `Prune` on the stale-prune path and `Delete` on the deletion path.

#### Scenario: An object of another instance left on prune
- **GIVEN** a ModuleInstance whose prune left ConfigMap `team-a/example` behind as another instance's
- **WHEN** the reconcile completes
- **THEN** a `Warning` event with reason `LeftBehind` and action `Prune` is emitted
- **AND** its message contains the library's message for `ConfigMap/team-a/example`

#### Scenario: Nothing left, no event
- **GIVEN** a prune that deleted every stale object
- **WHEN** the reconcile completes
- **THEN** no event with reason `LeftBehind` is emitted

### Requirement: The LeftBehind event type depends on why objects were left
The `LeftBehind` event type MUST be `Normal` when every object left is a Namespace or a CustomResourceDefinition that OPM never deletes, or is marked to stay with `opmodel.dev/keep`, and `Warning` when at least one object was left because it is not managed by OPM, belongs to another instance or is adopted by another instance.

#### Scenario: Only a Namespace left on deletion
- **GIVEN** a ModuleInstance being deleted whose inventory holds a core Namespace and a Deployment of its own
- **WHEN** the deletion cleanup completes
- **THEN** a `Normal` event with reason `LeftBehind` and action `Delete` is emitted, naming the Namespace

#### Scenario: Only a marked object left
- **GIVEN** an instance whose prune or deletion cleanup left one marked ConfigMap
- **WHEN** the reconcile completes
- **THEN** a `Normal` event with reason `LeftBehind` is emitted, with the text `<Kind>/<namespace>/<name> is marked with opmodel.dev/keep; left in place`

#### Scenario: A marked object and an object of another instance left
- **GIVEN** an instance whose prune left a marked ConfigMap and a ConfigMap of another instance
- **WHEN** the reconcile completes
- **THEN** one `Warning` event with reason `LeftBehind` is emitted that names both, the ConfigMap of the other instance first

### Requirement: The LeftBehind message states the count and the library messages
The `LeftBehind` event MUST state the count and MUST carry, for each object, the message the library words for the skip, with owners named (at most ten objects, and fewer when the messages would take the event past 1024 characters; then the number of the rest), with the objects left for an ownership reason first. The event text MUST NOT carry an enhancement reference.

#### Scenario: A Namespace and an adopted object left on deletion
- **GIVEN** a ModuleInstance being deleted whose inventory holds a core Namespace and a ConfigMap annotated for another instance
- **WHEN** the deletion cleanup completes
- **THEN** a `Warning` event with reason `LeftBehind` and action `Delete` is emitted, naming both objects, the ConfigMap first

### Requirement: A LeftBehind event is emitted only by a committed run
The `LeftBehind` event MUST be emitted only by a run whose result is committed: on the stale-prune path by a prune that returned no error, and on the deletion path by the first reconcile of the cleanup that reaches a release verdict: the one that removes the finalizer, or the one that starts to wait for deleted objects. A later reconcile of the same wait MUST NOT emit it again.

#### Scenario: A waiting deletion reports what it left once
- **GIVEN** a ModuleInstance being deleted whose inventory holds a core Namespace and a Deployment that takes three rechecks to disappear
- **WHEN** the deletion completes
- **THEN** exactly one event with reason `LeftBehind` and action `Delete` was emitted

### Requirement: A failed prune or cleanup emits no LeftBehind event
A prune or a deletion cleanup that failed for another entry MUST NOT emit the `LeftBehind` event, because its retry judges the same entries again.

#### Scenario: A failed prune reports nothing
- **GIVEN** a prune that left one object behind and failed to delete another
- **WHEN** the reconcile ends
- **THEN** no event with reason `LeftBehind` is emitted
- **AND** the reconcile that later prunes with success emits one

### Requirement: No LeftBehind event for an absent object or a kept claim
The controller MUST NOT emit a `LeftBehind` event for an object that was already absent or for a kept PersistentVolumeClaim, which has its own event. A claim that is marked with `opmodel.dev/keep` is no kept claim: `LeftBehind` names it.

#### Scenario: Absent object and kept claim
- **WHEN** a prune or a deletion cleanup meets an object that was already absent, or keeps an unmarked PersistentVolumeClaim
- **THEN** no event with reason `LeftBehind` is emitted for them

### Requirement: An AdoptedElsewhere event is emitted when the count of adopted objects changes, whether the reconcile applies, restores or does nothing
The controller MUST emit one `Warning` event with reason `AdoptedElsewhere` and action `Apply` when a reconcile that renders finds a number of rendered objects that the apply verdict refuses as `adopted-elsewhere`, that number is not zero, and it differs from the number the `Ready` message stated before the reconcile (`status-conditions`, "The Ready message counts the objects adopted by another instance"). This holds whether the reconcile applies, restores or is a no-op.
**Source**: enhancement 0012 ("The apply guard runs on every apply, refusing foreign objects outside the inventory and any object adopted by another instance; a per-object adopt annotation is its only override").

#### Scenario: Nothing adopted elsewhere, no event
- **GIVEN** a reconcile in which the verdict allows every rendered object
- **WHEN** the reconcile completes
- **THEN** no event with reason `AdoptedElsewhere` is emitted

#### Scenario: An object is let go
- **GIVEN** an inventoried ConfigMap `team-a/settings` whose `opmodel.dev/adopt` annotation names another instance
- **WHEN** a reconcile renders
- **THEN** one `Warning` event with reason `AdoptedElsewhere` and action `Apply` is emitted, with the library's message for `ConfigMap/team-a/settings`

#### Scenario: AdoptedElsewhere event on a no-op reconcile
- **WHEN** a reconcile that renders is a no-op and finds a nonzero number of objects refused as `adopted-elsewhere` that differs from the number the `Ready` message stated before
- **THEN** one `Warning` event with reason `AdoptedElsewhere` and action `Apply` is emitted

### Requirement: The AdoptedElsewhere event states the count and the library messages
The `AdoptedElsewhere` event MUST state the count and MUST carry the library's message for each object, with owners named, within the limits of the `ApplyRefused` event. Source: enhancement 0012 ("The apply guard runs on every apply, refusing foreign objects outside the inventory and any object adopted by another instance; a per-object adopt annotation is its only override").

#### Scenario: A second object is let go
- **GIVEN** the instance above, and a second rendered object that a user annotates for another instance
- **WHEN** a reconcile renders
- **THEN** one `AdoptedElsewhere` event is emitted that states two objects

### Requirement: No AdoptedElsewhere event while the count is unchanged
A reconcile that finds the same number as before, or that skips its render, MUST emit no `AdoptedElsewhere` event: the `Ready` message carries the state between events (`status-conditions`, "The Ready message counts the objects adopted by another instance"). Source: enhancement 0012 ("The apply guard runs on every apply, refusing foreign objects outside the inventory and any object adopted by another instance; a per-object adopt annotation is its only override").

#### Scenario: No event while nothing changes
- **GIVEN** the ConfigMap above, no longer in `status.inventory`, still rendered and still annotated
- **WHEN** a later reconcile renders
- **THEN** no event with reason `AdoptedElsewhere` is emitted and the `Ready` message still counts one object

### Requirement: A stalled render failure event carries at most 1024 characters
The `Warning` event the controller emits when a render or a package load stalls a ModuleInstance or a ModulePackage SHALL carry a message of at most 1024 characters, the longest note events.k8s.io/v1 accepts. When the failure's message fits, the event message SHALL be the message of the `Ready` condition. The `Ready` condition SHALL keep the whole message.

#### Scenario: A message that fits

- **WHEN** a ModuleInstance leaves three required values unset
- **THEN** the event message is the message of the `Ready` condition

### Requirement: A stalled render event message that does not fit keeps whole findings
When the failure's message does not fit in 1024 characters and the failure lists findings, the event message SHALL keep the text in front of the findings and whole findings from the first, and SHALL end with `; and <N> more findings`, where N is the number of findings left out.

#### Scenario: Twenty unset required values

- **WHEN** a ModuleInstance leaves twenty required `#config` values of its module unset
- **THEN** the `Ready` condition message names all twenty as `values.<field>`
- **AND** the `Warning` event with reason `RenderFailed` has a message of at most 1024 characters that names the first values in whole findings and ends with `; and <N> more findings`, and the values named and N add up to twenty

### Requirement: A stalled render event message without findings is cut and counted
Any other stalled render event message that does not fit in 1024 characters SHALL be cut between two characters and end with ` ... (<N> more characters)`.

#### Scenario: A long message without findings

- **WHEN** a render stalls with a message of 3000 characters that lists no findings
- **THEN** the event message is at most 1024 characters, starts as the condition message and ends with ` ... (<N> more characters)`

### Requirement: A DeletionInProgress event is emitted when a deletion wait starts
The controller MUST emit one Normal event with reason `DeletionInProgress` and action `Delete` when a deletion cleanup starts to wait for deleted objects. The event MUST carry the message of the condition. The controller MUST NOT repeat it at a later reconcile while `Ready` already carries that reason. A deletion that is blocked at its first reconcile emits the `DeletionBlocked` event only.

#### Scenario: One event when the wait starts
- **GIVEN** a deleting ModuleInstance whose cleanup deleted a Deployment that still exists
- **WHEN** three reconciles run while it still exists
- **THEN** exactly one Normal event with reason `DeletionInProgress` was emitted

### Requirement: A DeletionBlocked event is emitted when a deletion wait becomes blocked
The controller MUST emit one Warning event with reason `DeletionBlocked` and action `Delete` when the wait for deleted objects becomes blocked. The event MUST carry the message of the condition. The controller MUST NOT repeat it at a later reconcile while `Ready` already carries that reason. A deletion that is blocked at its first reconcile emits the `DeletionBlocked` event only.

#### Scenario: One warning when the wait is blocked
- **GIVEN** a deleting ModuleInstance that has reason `DeletionInProgress` and whose Deployment passes 10 minutes of termination
- **WHEN** the next reconciles run
- **THEN** exactly one Warning event with reason `DeletionBlocked` was emitted, and it names the Deployment

### Requirement: A DeletionUnconfirmed event is emitted when a deletion is released unread
The controller MUST emit one Warning event with reason `DeletionUnconfirmed` and action `Delete` in the reconcile that removes the cleanup finalizer without having read every object: after the ServiceAccount was deleted during the wait, and for an inventory of kept claims only whose identity is missing or failed. It MUST be emitted before the finalizer is removed.

#### Scenario: Released after the ServiceAccount went
- **GIVEN** a ModuleInstance with reason `DeletionInProgress` and three inventory objects, whose ServiceAccount no longer exists
- **WHEN** the controller reconciles it
- **THEN** one Warning event with reason `DeletionUnconfirmed` is emitted that names the count 3 and the missing ServiceAccount

#### Scenario: A confirmed deletion emits no such event
- **GIVEN** a deletion whose every deleted object was read as gone
- **WHEN** the finalizer is removed
- **THEN** no event with reason `DeletionUnconfirmed` is emitted

### Requirement: The DeletionUnconfirmed message states the count, the reason and the doubt
The `DeletionUnconfirmed` message MUST state the number of objects that were not read, MUST say why (the ServiceAccount is missing or cannot be impersonated), and MUST say that the objects may still exist. The event text MUST NOT carry an enhancement reference.

#### Scenario: Message of a released deletion
- **WHEN** a deletion is released without having read every object
- **THEN** the `DeletionUnconfirmed` message states the number of objects that were not read, says why (the ServiceAccount is missing or cannot be impersonated) and says that the objects may still exist

### Requirement: Every event note fits an event
The controller MUST cut the note of every event of a ModuleInstance, a ModulePackage, a Platform and a TransformerRegistration to the length the API server accepts, so that a long message writes an event too.

#### Scenario: A very long error
- **WHEN** an apply fails with a message longer than an event note may be
- **THEN** a Warning event is written with the message cut and ending in `...`

### Requirement: A FieldsTakenBack event names what an apply took back
When an apply took over list entries that another program owned, the controller MUST emit one Normal event with the reason `FieldsTakenBack` and the action `Apply` on the ModuleInstance or the ModulePackage. It MUST name each object, each field and the program that owned it. It MUST be emitted as soon as something was taken, also when the apply then fails.

#### Scenario: A port taken back
- **WHEN** an apply took port 8080 of the container `web` over from `kubectl edit`
- **THEN** one event `FieldsTakenBack` names `Deployment shop/web`, `.spec.template.spec.containers[name="web"].ports[containerPort=8080,protocol="TCP"]` and `kubectl-edit`

#### Scenario: Two objects
- **WHEN** an apply took back an entry of a Deployment and one of a Service
- **THEN** one event names both

#### Scenario: Nothing taken
- **WHEN** an apply took nothing back
- **THEN** no such event is emitted

#### Scenario: Refused afterwards
- **WHEN** the API server refuses the object for another reason after the takeover
- **THEN** the event is emitted all the same

### Requirement: A FieldsTakenBack event that is too long says how much it leaves out
When the text is longer than an event note may be, it MUST end after a whole object with the number of the others. When the first object alone is longer, its text MUST end after a whole field with the number of the others.

#### Scenario: Many fields of one object
- **WHEN** an apply took back twelve variables of a Deployment and a port of a Service
- **THEN** the event ends with the number of the fields and of the objects that it does not name

### Requirement: An InvalidMark event is emitted when a keep mark has a value that is not allowed
The controller MUST emit one `Warning` event with reason `InvalidMark` on a ModuleInstance or ModulePackage for each apply that writes, each prune and each deletion cleanup that meets objects whose annotation `opmodel.dev/keep` is neither `true` nor `false`. The action MUST be `Apply`, `Prune` or `Delete`. One event MUST name all such objects of that phase.

#### Scenario: A wrong value at an apply
- **GIVEN** a ModuleInstance whose ConfigMap `media/settings` a user marked with the value `ture`
- **WHEN** a changed render is applied
- **THEN** one `Warning` event with reason `InvalidMark` and action `Apply` names `ConfigMap/media/settings` and `"ture"`

#### Scenario: A wrong value at a prune
- **GIVEN** an instance with `spec.prune: true` and an object marked with the value `ture`
- **WHEN** a new render no longer has the object
- **THEN** the object stays, and one `InvalidMark` event with action `Prune` names it, beside the `LeftBehind` event

#### Scenario: A wrong value at a delete
- **GIVEN** an instance with `spec.prune: true` and an object marked with the value `ture`
- **WHEN** the instance is deleted
- **THEN** the object stays, the instance is gone, and one `InvalidMark` event with action `Delete` names the object

#### Scenario: A marked claim with a wrong value
- **GIVEN** an instance with `spec.prune: true` and a PersistentVolumeClaim marked with the value `ture`
- **WHEN** the instance is deleted, with `spec.dataPolicy` `Keep` or `Delete`
- **THEN** the claim stays, and the `InvalidMark` event names it

### Requirement: The value after the apply decides about the InvalidMark event
At an apply the controller MUST judge the value that the object has afterwards, as the check before the first write shows it. When that one is allowed or missing and the rendered value is not allowed, it MUST name the rendered value as one in the module. A value that the apply corrects or takes away gives no event, unless the check got no answer about the object.

#### Scenario: The render corrects the value
- **GIVEN** an object whose value `ture` came from an earlier render, and a new render that sets `true`
- **WHEN** the render is applied
- **THEN** no `InvalidMark` event is emitted

#### Scenario: A wrong value in the module under a mark set by hand
- **GIVEN** an object that a user marked `true` by hand, and a render that sets `False`
- **WHEN** the render is applied
- **THEN** the annotation is still `true`, and the `InvalidMark` event says that the object has `"False"` in the module

#### Scenario: A wrong value in the cluster and in the module
- **GIVEN** an object that a user marked `ture` by hand, and a render that sets `False`
- **WHEN** the render is applied
- **THEN** the `InvalidMark` event names the object once, with `"ture"`

#### Scenario: The render takes its own wrong value away
- **GIVEN** an object whose value `ture` came from an earlier render, and a new render without the annotation
- **WHEN** the new render is applied
- **THEN** no `InvalidMark` event is emitted

#### Scenario: The apply takes a list entry over
- **GIVEN** an object with the value `ture` set by hand and a port changed with `kubectl`
- **WHEN** the render is applied
- **THEN** one `InvalidMark` event names the object, beside the `FieldsTakenBack` event

#### Scenario: The render brings the wrong value
- **GIVEN** a render that sets the value `ture` on an object that does not exist yet
- **WHEN** the render is applied
- **THEN** an `InvalidMark` event names the object

### Requirement: A wrong keep mark stops nothing
A value that is not allowed MUST NOT change `Ready`, the outcome of the reconcile or the release of the finalizer. The controller MUST NOT emit an `InvalidMark` event for a reconcile that applies, prunes and deletes nothing, or for an apply that was refused before its first write.

#### Scenario: An instance at rest
- **GIVEN** a Ready instance with an object whose mark has the value `ture`
- **WHEN** a reconcile without a change runs
- **THEN** no `InvalidMark` event is emitted, and `Ready` stays `True`

#### Scenario: A write that fails afterwards
- **GIVEN** an object whose mark has the value `ture` and an apply whose check passed
- **WHEN** the write then fails
- **THEN** the `InvalidMark` event is emitted beside the `ApplyFailed` event

#### Scenario: A refused forced recreate
- **GIVEN** an instance with `spec.rollout.forceConflicts: true` and an object marked with the value `ture`
- **WHEN** the API server refuses its update as immutable
- **THEN** the message of `ApplyFailed` names the value and the two allowed ones, and no `InvalidMark` event is emitted

### Requirement: The InvalidMark message names objects, values and the allowed ones
The message MUST state the count, MUST name each object with its value in quotes, and MUST name `true` and `false`. It MUST name at most ten objects and then the number of the rest, MUST cut a value after 40 characters, MUST stay on one line, and MUST fit an event. It MUST say that an object is kept until the value is corrected only of an object that has the value in the cluster.

#### Scenario: One object
- **WHEN** one Cluster `shop/shop-db` has the value `ture`
- **THEN** the message is `The annotation opmodel.dev/keep has a value that is not allowed on 1 object(s): Cluster/shop/shop-db has "ture". Allowed are "true" and "false". Each object is kept until it is corrected.`

#### Scenario: One object with the value in the module only
- **WHEN** the module writes `False` on the Cluster `shop/shop-db`, which has `true` in the cluster
- **THEN** the message is `The annotation opmodel.dev/keep has a value that is not allowed on 1 object(s): Cluster/shop/shop-db has "False" in the module. Allowed are "true" and "false".`

#### Scenario: Values in the cluster and in the module
- **WHEN** one object has a wrong value in the cluster and another one only in the module
- **THEN** the message ends with `Each object with such a value in the cluster is kept until it is corrected.`

#### Scenario: Twelve objects
- **WHEN** twelve objects have a wrong value
- **THEN** the message states 12, names at most ten and gives the number of the rest

#### Scenario: A very long value
- **WHEN** the value has 5000 characters, with line breaks among them
- **THEN** the message shows its first 40 characters on one line, says that it is cut, and still names the allowed values

### Requirement: The Suspended event is sent once for each cause
The controller MUST emit the `Suspended` event when a ModuleInstance becomes suspended and when what suspends it changes, with the message of the `Ready` condition. A reconcile that finds the instance suspended for the same cause MUST NOT emit it again.

#### Scenario: Reconciled twice while suspended
- **WHEN** a suspended instance is reconciled again and its cause is the same
- **THEN** no second `Suspended` event is emitted

#### Scenario: The cause changes
- **GIVEN** an instance suspended by the annotation of its namespace
- **WHEN** `spec.suspend` is set to `true` too
- **THEN** a `Suspended` event with the new message is emitted

### Requirement: A wrong value of a namespace annotation is reported by a warning
When the value of `opmodel.dev/suspend` on the namespace of a ModuleInstance is not allowed, the controller MUST emit a `Warning` event with reason `InvalidNamespaceMark` and action `Suspend` on the instance, which names the annotation, the value and the namespace. It MUST be emitted once for each wrong value.

#### Scenario: A typing error
- **WHEN** the annotation of namespace `shop` is set to `ture`
- **THEN** each instance the controller reconciles in it gets one `InvalidNamespaceMark` event that names `opmodel.dev/suspend`, `ture` and `shop`

#### Scenario: Another wrong value
- **WHEN** the value changes from `ture` to `yes`
- **THEN** one more event names `yes`

#### Scenario: Reconciled again
- **WHEN** the instance is reconciled again with the same wrong value
- **THEN** no further event is emitted

### Requirement: The events of a suspended namespace are sent for a package
For a ModulePackage the controller MUST emit the `Suspended` event once for each cause and the `InvalidNamespaceMark` event once for each wrong value, as for a ModuleInstance.

#### Scenario: Reconciled twice while suspended
- **WHEN** a suspended package is reconciled again and its cause is the same
- **THEN** no second `Suspended` event is emitted

#### Scenario: A typing error
- **WHEN** the annotation has the value `ture`
- **THEN** the package gets one `InvalidNamespaceMark` event that names the annotation, the value and the namespace

### Requirement: A wrong value of the prune annotation is reported by a warning
When the value of `opmodel.dev/prune` on the namespace of a ModuleInstance or a ModulePackage is not allowed, the controller MUST emit a `Warning` event with reason `InvalidNamespaceMark` and action `Prune` on the object, which names the annotation, the value and the namespace, once for each wrong value.

#### Scenario: Both annotations are wrong
- **WHEN** `opmodel.dev/suspend` and `opmodel.dev/prune` both have the value `ture`
- **THEN** the object gets one event for each of the two

#### Scenario: Reconciled again
- **WHEN** the object is reconciled again with the same wrong value
- **THEN** no further event is emitted

### Requirement: An event names what was put back
For each object that the controller puts back, it SHALL emit one Normal event with the reason `DriftUndone` on the ModuleInstance, related to that object. The note SHALL name the object, each field in the form in which Kubernetes prints it in a conflict, and the program that changed it where Kubernetes records one. The note MUST NOT contain a value, because it can be a password. When nothing was put back, no such event is emitted.

#### Scenario: The event of a scaled Deployment
- **WHEN** a Deployment `shop` in the namespace `shop` that was scaled with `kubectl` is put back
- **THEN** the note names `Deployment shop/shop`, `.spec.replicas` and `kubectl`

#### Scenario: A Secret was edited
- **WHEN** the value of a key of a Secret is put back
- **THEN** the note names the key and holds neither the value of the edit nor the one of the module

#### Scenario: Two edits one after the other give two events
- **WHEN** one field of an object is put back, and another field of the same object a moment later
- **THEN** both fields are found in events

### Requirement: A line that names no field gives a warning
The controller SHALL emit a `Warning` event `UnmanagedFieldNotFound` that names the object and each line of its `opmodel.dev/unmanaged-fields` that names no field: when it applied the object, when it looked at it after a render (also of a ModulePackage that is not compared), and with `Report` or `Undo` when an edit brought such a line. The reconcile SHALL go on as if the line were not there. A periodic comparison without a render emits none.

#### Scenario: Two objects in one look
- **WHEN** two objects of the app each hold such a line
- **THEN** one event names both

#### Scenario: A position in place of a name
- **WHEN** the annotation holds `.spec.template.spec.containers[0].image` and a new version is applied
- **THEN** there is a `Warning` event `UnmanagedFieldNotFound` that names the Deployment and the line
- **AND** the instance is `Ready` and the image is the one of the new version

### Requirement: An annotation of a component warns only when no object has the field
A module sets the annotation on a component, and each object of the component gets it. A line that the render sets SHALL give no warning when it names a field of another object of the same component whose render has the line too.

#### Scenario: The replicas of a component with a Service
- **GIVEN** a component with a Deployment and a Service, whose annotation names `.spec.replicas`
- **WHEN** it is applied
- **THEN** no `UnmanagedFieldNotFound` names the Service

#### Scenario: A typing error in the module
- **WHEN** the annotation of the component names `.spec.replica`
- **THEN** the warning names the objects that carry it
