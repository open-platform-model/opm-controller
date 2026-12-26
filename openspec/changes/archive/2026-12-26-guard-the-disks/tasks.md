## 1. Guard the disks

Seam: the reconcilers under envtest
Evidence: none

- [x] 1.1 Refuse, before the first write, an apply that would leave the data of a StatefulSet behind
- [x] 1.2 Never delete a claim that lost its instance label
