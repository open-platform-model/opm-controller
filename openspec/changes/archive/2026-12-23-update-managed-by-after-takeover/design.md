# Design

The apply guard already reads every object live and asks who holds it. The same read now tells which allowed objects of the inventory name another OPM runtime. The step that turns an unchanged reconcile into a restore then returns the whole apply list, so the normal apply, prune and status code runs.

- **An expired Job stays out of the list.** The digests are unchanged, so the Job finished, and to create it again would run it again. Without a working dry-run the controller does not know which Jobs are gone, so it applies nothing and the next render decides.
- **An object that carries another instance's UUID label does not count.** Two instances can list one object. If each updated the label after the other's write, they would overwrite each other, so the difference stays drift.
- **An object that is being deleted does not count and does not refuse the reconcile**, as in a restore.
- **The bound.** A webhook can write the other value back after each apply. The decision needs a render, and the render skip allows one render per drift render interval (30 minutes by default). The staged apply writes only the objects that differ, so the cost is one write per contested object per interval. With `--drift-render-interval=0` every reconcile renders and applies, as with an object that something deletes after every restore.
