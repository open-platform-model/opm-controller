# Design

The manager option `LeaderElectionReleaseOnCancel` does this. It is safe only when nothing writes to the cluster after the release:

- The manager stops the reconcilers and waits for them before it releases the lease (`engageStopProcedure` of controller-runtime 0.25.2). It stops waiting after 30 seconds, but the pod is killed after 10 seconds, so a slow reconcile ends with the pod and the lease expires as before.
- `main` returns right after `mgr.Start`, and does no cleanup.
- The one goroutine that can outlive a reconcile is a render past its timeout. It renders and converts, and it writes nothing to the cluster.

An e2e spec stops the controller and reads the holder of the lease. An expired lease keeps its last holder, so an empty holder can only come from the release. A unit test would only repeat the option.
