## 1. The decision

- [x] 1.1 Make `spec.prune` a pointer in both kinds and add `status.prune`, with descriptions for the reader of the site. Generate the CRDs, the deepcopy code and the module data.
- [x] 1.2 Add the function that decides, with the table, and the read of the namespace from memory or live.
- [x] 1.3 Add `--default-prune` and pass it to both reconcilers.

## 2. Asking it

- [x] 2.1 Ask it live in the deletion cleanup of both kinds, before anything is deleted.
- [x] 2.2 Ask it live in the prune after an apply of both kinds, when something left the render.
- [x] 2.3 Ask it for another app that lists the same object and is being deleted.
- [x] 2.4 Name the setting that kept objects in the `LeftBehind` event.

## 3. Reporting it

- [x] 3.1 Write `status.prune` on every path of both reconciles, and remove it from an instance of the cli.
- [x] 3.2 Send `InvalidNamespaceMark` once for each wrong value.
- [x] 3.3 Let the watch on namespaces pass a change of the annotation.
