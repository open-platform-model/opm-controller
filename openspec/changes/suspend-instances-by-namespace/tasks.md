## 1. The annotation suspends an instance

- [x] 1.1 Take the library version that reads the annotation.
- [x] 1.2 Add the function that says whether an object is suspended and why, with the message, and with the read of the namespace from memory first and the API server second.
- [x] 1.3 Ask it in the instance reconcile instead of `spec.suspend`, and again before the first write.
- [x] 1.4 Give the message to the `Suspended` mark, send the event once for each cause, and add `InvalidNamespaceMark`.

## 2. The watch

- [x] 2.1 Watch Namespaces in the instance controller, metadata only, and enqueue the instances of a namespace when the meaning of the annotation changed.
- [x] 2.2 Leave out the instances of a suspended namespace when a Platform event enqueues.
- [x] 2.3 Add the rights to the RBAC marker and generate the role and the module data.
