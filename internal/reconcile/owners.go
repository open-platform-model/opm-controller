package reconcile

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sort"
	"strings"
	"sync"

	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/tools/events"
	"sigs.k8s.io/controller-runtime/pkg/client"
	logf "sigs.k8s.io/controller-runtime/pkg/log"

	corev1 "k8s.io/api/core/v1"

	releasesv1alpha1 "github.com/open-platform-model/opm-controller/api/v1alpha1"
	"github.com/open-platform-model/opm-controller/internal/status"
)

// Two objects can render one instance: the identity is made of module path,
// name and namespace, and says nothing about the object that renders it. A
// ModuleInstance or ModulePackage owns an identity from the moment it has
// recorded it together with what it applies (recordApply). Only one may come
// to own it. Where two already do, both go on, and neither deletes what the
// other lists.

// ownerClaims makes "no one else owns this identity" and "it is mine now" one
// step for all reconciles of this process, which is the only one that writes
// these records while it leads.
var ownerClaims sync.Mutex

// peer is another ModuleInstance or ModulePackage that owns an identity.
type peer struct {
	kind, namespace, name string
	// goingAway is true while the peer is being deleted with prune: it does
	// not keep what it lists.
	goingAway bool
	entries   []releasesv1alpha1.InventoryEntry
}

func (p peer) String() string { return p.kind + " " + p.namespace + "/" + p.name }

// record is what an object's status says about the identities it owns.
type record struct {
	kind       string
	uid        types.UID
	identities []string
	entries    []releasesv1alpha1.InventoryEntry
	applying   bool
}

// owns reports whether r owns one of ids.
func (r record) owns(ids []string) bool {
	if len(r.entries) == 0 && !r.applying {
		return false
	}
	return slices.ContainsFunc(r.identities, func(id string) bool { return slices.Contains(ids, id) })
}

func instanceRecord(mi *releasesv1alpha1.ModuleInstance) record {
	return record{
		kind: "ModuleInstance", uid: mi.UID,
		identities: recordedIdentities(mi.Status.InstanceUUID, mi.Status.PreviousInstanceUUID),
		entries:    inventoryEntries(mi.Status.Inventory),
		applying:   mi.Status.ApplyStartedAt != nil,
	}
}

func packageRecord(pkg *releasesv1alpha1.ModulePackage) record {
	return record{
		kind: "ModulePackage", uid: pkg.UID,
		identities: recordedIdentities(pkg.Status.InstanceUUID, pkg.Status.PreviousInstanceUUID),
		entries:    inventoryEntries(pkg.Status.Inventory),
		applying:   pkg.Status.ApplyStartedAt != nil,
	}
}

// peersOf lists, cluster-wide, the other objects that own one of ids, sorted
// by kind, namespace and name. The namespace of an instance is not bound to
// the namespace of the package that renders it.
func peersOf(ctx context.Context, reader client.Reader, self types.UID, ids []string) ([]peer, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	var instances releasesv1alpha1.ModuleInstanceList
	if err := reader.List(ctx, &instances); err != nil {
		return nil, fmt.Errorf("listing ModuleInstances for the owner of the instance: %w", err)
	}
	var packages releasesv1alpha1.ModulePackageList
	if err := reader.List(ctx, &packages); err != nil {
		return nil, fmt.Errorf("listing ModulePackages for the owner of the instance: %w", err)
	}
	var out []peer
	add := func(r record, obj client.Object, prune bool) {
		if r.uid != self && r.owns(ids) {
			out = append(out, peer{r.kind, obj.GetNamespace(), obj.GetName(),
				!obj.GetDeletionTimestamp().IsZero() && prune, r.entries})
		}
	}
	for i := range instances.Items {
		mi := &instances.Items[i]
		add(instanceRecord(mi), mi, mi.Spec.Prune)
	}
	for i := range packages.Items {
		pkg := &packages.Items[i]
		add(packageRecord(pkg), pkg, pkg.Spec.Prune)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].String() < out[j].String() })
	return out, nil
}

// duplicateOwnerError says that another object owns the identity an apply
// would take.
type duplicateOwnerError struct{ owners []peer }

func (e *duplicateOwnerError) Error() string {
	return fmt.Sprintf("%s already applies this instance (same module path, name and namespace); "+
		"nothing was applied. To move the instance here, set spec.prune to false on %s and delete it: "+
		"this object then takes over", namePeers(e.owners), namePeers(e.owners))
}

func namePeers(peers []peer) string {
	names := make([]string, len(peers))
	for i, p := range peers {
		names[i] = p.String()
	}
	return strings.Join(names, " and ")
}

// claimIdentity runs store, which records an apply of identity in the status
// of self, unless self does not own identity yet and another object does:
// then it returns a *duplicateOwnerError and nothing is stored. reader must
// read live.
func claimIdentity(ctx context.Context, reader client.Reader, self record, identity string, store func() error) error {
	if identity == "" || self.owns([]string{identity}) {
		return store()
	}
	ownerClaims.Lock()
	defer ownerClaims.Unlock()
	peers, err := peersOf(ctx, reader, self.uid, []string{identity})
	if err != nil {
		return err
	}
	if len(peers) > 0 {
		return &duplicateOwnerError{peers}
	}
	return store()
}

// sharedNote is what the Ready message of an object says when another object
// owns its identity too, and nothing when none does. A list that fails says
// nothing: the next reconcile asks again.
func sharedNote(ctx context.Context, reader client.Reader, self record) string {
	peers, err := peersOf(ctx, reader, self.uid, self.identities)
	if err != nil {
		logf.FromContext(ctx).Error(err, "Looking for another owner of the instance")
		return ""
	}
	if len(peers) == 0 {
		return ""
	}
	return fmt.Sprintf(". Also applied by %s: keep one, and set spec.prune to false on the other before you delete it",
		namePeers(peers))
}

// withoutShared returns entries without those another owner of one of ids
// lists, and reports on obj what it left out. A prune and a deletion cleanup
// judge what is left.
func withoutShared(
	ctx context.Context,
	reader client.Reader,
	recorder events.EventRecorder,
	obj client.Object,
	action string,
	ids []string,
	entries []releasesv1alpha1.InventoryEntry,
) ([]releasesv1alpha1.InventoryEntry, error) {
	if len(entries) == 0 {
		return entries, nil
	}
	peers, err := peersOf(ctx, reader, obj.GetUID(), ids)
	if err != nil {
		return nil, err
	}
	kept := entries
	var others []peer
	for _, p := range peers {
		if p.goingAway {
			continue
		}
		rest := staleEntries(kept, p.entries)
		if len(rest) < len(kept) {
			others = append(others, p)
		}
		kept = rest
	}
	if left := len(entries) - len(kept); left > 0 {
		recorder.Eventf(obj, nil, corev1.EventTypeWarning, status.LeftBehindReason, action,
			"Left %d object(s) in the cluster that %s also applies", left, namePeers(others))
	}
	return kept, nil
}

// isDuplicateOwner returns the message of err when it is a refused claim.
func isDuplicateOwner(err error) (string, bool) {
	duplicate, ok := errors.AsType[*duplicateOwnerError](err)
	if !ok {
		return "", false
	}
	return duplicate.Error(), true
}
