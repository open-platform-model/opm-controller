## Context

`apply.Preflight` sends every object as a server-side dry run before the first write. A refusal stops the apply, or, under force, passes as "will be recreated", because Flux counts every invalid object as one with a field that cannot change. What only `apply.Check` refuses (a claim, a taken-in object under force) is asked after it.

## Goals / Non-Goals

**Goals:** the refusal of a list entry in the way no longer stops the apply and no longer deletes the object; no half applied app.

**Non-Goals:** undoing changes by hand that the API server does not refuse.

## Research & Decisions

### Who decides what is taken

**Context**: the rules hold for the CLI and the controller alike.
**Explored**: Flux can take over everything that a named program wrote. That removes changes by hand that are not in the way, and the version of Flux on `v1` lacks it.
**Decision**: `fieldowner.TakeOverRefused` of the library, with `opm-controller` as `Owner`, both OPM programs as `Managers` and `Kubectl` as `From`. It MUST be asked for every error of a dry run: a node port that is there twice comes as an internal error.
**Rationale**: only the entry in the way goes, and the controller holds no copy of the rule.

### When the ownership moves

**Decision**: after everything that can refuse the apply, and before the apply is recorded in the status.
The claim of the identity comes with the record, so the controller asks before a takeover whether another object owns the instance.
**Rationale**: inside the preflight a claim could still refuse the apply after the write. After the record, a refusal would leave an unfinished apply behind.

### A missing right

**Context**: a render with RBAC objects passes a dry run that is Forbidden, because the apply itself may grant the right.
**Decision**: that stays so when another object needs a takeover, but only for a missing right. The denial of a policy, a webhook or a quota has the same status, and it MUST stop the apply before anything is taken. The text of the answer tells them apart, and one that is not known counts as a denial. After its own takeover an object that is Forbidden MUST stop the apply.
**Rationale**: to stop would leave the app stuck for good, because the ClusterRole that grants the right is never written, and with `forceConflicts` such an apply goes through today. The takeover itself needs the right to write the object, so a refusal after it is a policy and no right that the apply could bring.

### One event

**Decision**: one event for the whole apply, written as soon as something was taken, also when the apply then fails. Each takeover is logged at once.
**Rationale**: within one apply the ModuleInstance stays the same version, and Kubernetes merges events of one reason on it and keeps the first text. So of one event for each object only the first would be seen. After a failed apply nothing is left to take, so no later event would name it.

### The controller stops in between

**Decision**: a takeover that was begun is finished with a time limit of its own, and no further one is begun.
**Rationale**: a request that was cut off may be stored all the same, and nothing would name it.

### An answer that is lost

**Decision**: the controller reads the object again. When its own entry holds what the takeover set, the takeover is stored: the apply goes on and the event names it. A conflict is looked at in the same way, because a client that sends the request a second time gets a conflict with its own write.
**Rationale**: the next apply finds nothing to take and would replace the value without a word. Only when the read fails too, or does not show the takeover, the error has to name it.

### Force after a takeover

**Decision**: the dry run after a takeover ignores force. An object that is then refused for another reason stops the apply, and the next try handles it as every other refusal.
**Rationale**: a refusal that is left right after a takeover can come from a new change by hand, and force would delete the object for it. An accepted object needs no second `Check`.

## Interfaces

```go
// TakenBack is what an apply took over on one object.
type TakenBack struct {
	Object string // as messages name it: Deployment shop/web
	Fields []fieldowner.TakenField
}

// Settled are the objects of the plan that need no takeover.
func (p *Plan) Settled() []*unstructured.Unstructured

// TakeBack takes over what stands in the way of the others and asks the API
// server about them again. It returns what it took also with an error.
func (p *Plan) TakeBack(ctx context.Context, reader client.Reader, c client.Client) ([]TakenBack, error)
```

```text
CheckDisks -> Preflight -> Check(Settled) -> owner of the identity -> TakeBack -> event -> record -> Run
```

Reconcile phases: Apply only.

## Risks / Trade-offs

- [The takeover is written and the object is then refused] -> no value changed, and the event names it.
- [`kubectl` changes the entry again between the preflight and the apply] -> the apply fails and the next try repairs it. Under force the object is recreated, as before.
- [A later Kubernetes words the refusal in another way] -> the library returns nothing, and the refusal is handled as before.
