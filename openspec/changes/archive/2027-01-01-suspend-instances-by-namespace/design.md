## Context

`spec.suspend` is read at one place of the reconcile, after the owner and the deletion were decided and before anything is rendered. The controller reads a Namespace today only when a deletion begins, with the right `get` and without a watch.

## Research & Decisions

### How the controller learns of the annotation
**Context**: A healthy instance is reconciled again only after its interval, and taking the annotation off has to wake the instances.
**Explored**: Reading the namespace at each reconcile only, and a watch.
**Decision**: A watch on Namespace with the metadata only. An update passes when the meaning of the annotation changed, and enqueues the instances of that namespace.
**Rationale**: Without a watch a suspension would begin and end minutes late. In a trial, 100 apps knew a change within 22 ms, and 5000 namespaces cost 8 MB of memory.
**Consequence**: The role needs `list` and `watch`. Without them the manager ends when its caches do not sync, so nothing is applied by a controller that cannot see the annotation.

### What is read
**Decision**: The reconcile reads the copy in memory that the watch keeps. When that copy does not know the namespace, it asks the API server.
**Rationale**: The event and the copy come from the same watch, so an instance that was woken reads the new value. A namespace that was just created may not be in the copy, and an instance created with it must not slip through.

### One place
**Decision**: One function answers whether an instance is suspended and why. It takes the object and `spec.suspend`, so that ModulePackages and later features can ask it too.
**Rationale**: Two answers would differ one day.

### The second look before the first write
**Context**: A render can wait for its turn for minutes, when many instances wake at once.
**Decision**: The annotation is read again right before the first write. When it suspends now, the attempt is dropped: the instance is read anew and marked as suspended, and nothing of the attempt is recorded.
**Rationale**: Otherwise an apply could begin minutes after an administrator suspended the namespace. The object is read anew because the attempt has already changed the conditions in memory, and because a reconcile request must stay pending.
**Not changed**: `spec.suspend` set during a render counts from the next reconcile, as before.

### The event once
**Context**: The `Suspended` event was sent on each reconcile. A namespace with many instances would repeat it for each of them.
**Decision**: The event is sent when the message of `Ready` changes. The message holds the cause and a value that is not allowed, so it is the only record that is needed.

### A long value
**Context**: An annotation can hold 256 KiB, and the API server refuses a condition message over 32 KiB. The status of the instance would never be written.
**Decision**: A message shows at most 64 characters of the value.

## Risks

- **The image is updated without the role.** The controller does not run, and nothing is changed in the cluster. The release notes say that both belong together.
- **Many instances wake at once.** They render one after the other, unless `--max-concurrent-renders` is raised.
