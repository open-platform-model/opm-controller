## 1. The annotation suspends a package

- [x] 1.1 Ask the shared function in the package reconcile instead of `spec.suspend`, and again before the first write.
- [x] 1.2 Send the events through the shared function.
- [x] 1.3 Watch Namespaces in the package controller, metadata only, and enqueue the packages of a namespace when the meaning of the annotation changed.
