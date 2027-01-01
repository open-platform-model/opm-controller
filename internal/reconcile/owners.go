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
	"github.com/open-platform-model/opm-controller/internal/apply"
	"github.com/open-platform-model/opm-controller/internal/status"
)

// Two objects can render one instance: the identity is made of module path,
// name and namespace, and says nothing about the object that renders it. A
// ModuleInstance or ModulePackage owns an identity from the moment it has
// recorded it together with what it applies (recordApply). Only one may come
// to own it. Where two already do, both go on. No prune or deletion removes an
// object that another instance or package lists, whatever its identity: two
// owners stop being peers when one changes its module path, and still hold the
// same objects.

// ownerClaims makes "no one else owns this identity" and "it is mine now" one
// step for all reconciles of this process, which is the only one that writes
// these records while it leads.
var ownerClaims sync.Mutex

// peer is another ModuleInstance or ModulePackage that owns an identity.
type peer struct {
	kind, namespace, name string
	// deleting is true while the controller deletes the peer. prune is its
	// spec.prune: whether it keeps what it lists is asked with keepsObjects.
	deleting bool
	prune    *bool
	// cliOwned is a ModuleInstance the cli manages: the controller neither
	// applies nor deletes its objects.
	cliOwned bool
	entries  []releasesv1alpha1.InventoryEntry
}

// keepsObjects reports whether the peer keeps what it lists. Only one that is
// being deleted with its objects does not, by the annotation of its own
// namespace.
func (p peer) keepsObjects(ctx context.Context, rule pruneRule) (bool, error) {
	if !p.deleting {
		return true, nil
	}
	decision, err := rule.beforeDelete(ctx, p.namespace, p.prune)
	return !decision.Value, err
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

// otherObjects lists, cluster-wide, every other ModuleInstance and
// ModulePackage that records an identity or an inventory, sorted by kind,
// namespace and name. Two lists, and no read for each object.
func otherObjects(ctx context.Context, reader client.Reader, self types.UID) ([]peer, []record, error) {
	var instances releasesv1alpha1.ModuleInstanceList
	if err := reader.List(ctx, &instances); err != nil {
		return nil, nil, fmt.Errorf("listing ModuleInstances for the owner of the instance: %w", err)
	}
	var packages releasesv1alpha1.ModulePackageList
	if err := reader.List(ctx, &packages); err != nil {
		return nil, nil, fmt.Errorf("listing ModulePackages for the owner of the instance: %w", err)
	}
	var (
		peers   []peer
		records []record
	)
	add := func(r record, obj client.Object, prune *bool, cliOwned bool) {
		if r.uid == self {
			return
		}
		peers = append(peers, peer{
			kind: r.kind, namespace: obj.GetNamespace(), name: obj.GetName(),
			deleting: !obj.GetDeletionTimestamp().IsZero() && !cliOwned, prune: prune,
			cliOwned: cliOwned, entries: r.entries,
		})
		records = append(records, r)
	}
	for i := range instances.Items {
		mi := &instances.Items[i]
		add(instanceRecord(mi), mi, mi.Spec.Prune, mi.Spec.Owner == releasesv1alpha1.OwnerCLI)
	}
	for i := range packages.Items {
		pkg := &packages.Items[i]
		add(packageRecord(pkg), pkg, pkg.Spec.Prune, false)
	}
	return peers, records, nil
}

// peersOf returns the other objects that own one of ids. The namespace of an
// instance is not bound to the namespace of the package that renders it, so
// every namespace is asked.
func peersOf(ctx context.Context, reader client.Reader, self types.UID, ids []string) ([]peer, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	peers, records, err := otherObjects(ctx, reader, self)
	if err != nil {
		return nil, err
	}
	var out []peer
	for i, r := range records {
		if r.owns(ids) {
			out = append(out, peers[i])
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].String() < out[j].String() })
	return out, nil
}

// duplicateOwnerError says that another object owns the identity an apply
// would take.
type duplicateOwnerError struct {
	owners []peer
	// forPackage says that the refused object is a ModulePackage.
	forPackage bool
}

func (e *duplicateOwnerError) Error() string {
	msg := fmt.Sprintf("%s already applies this instance (same module path, name and namespace); "+
		"nothing was applied. ", namePeers(e.owners))
	ways := make([]string, len(e.owners))
	for i, p := range e.owners {
		switch {
		case e.forPackage && p.provides():
			return msg + fmt.Sprintf("%s is a provider, and a provider cannot move to a ModulePackage: "+
				"keep it, and delete this object", p)
		case p.cliOwned:
			// opm instance delete removes the workloads whatever spec.prune
			// says; the record alone has no finalizer that deletes anything.
			ways[i] = fmt.Sprintf("run kubectl delete moduleinstance %s -n %s, which removes only the record "+
				"of the cli (do not run opm instance delete, which removes the objects)", p.name, p.namespace)
		default:
			ways[i] = fmt.Sprintf("set spec.prune to false on %s and delete it", p)
		}
	}
	return msg + "To move the instance here, " + strings.Join(ways, ", and ") + ": this object then takes over"
}

// provides reports whether the peer lists a claim of a provider.
func (p peer) provides() bool {
	return slices.ContainsFunc(p.entries, func(e releasesv1alpha1.InventoryEntry) bool {
		return e.Group == releasesv1alpha1.GroupVersion.Group && e.Kind == "TransformerRegistration"
	})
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
	if err := checkIdentity(ctx, reader, self, identity); err != nil {
		return err
	}
	return store()
}

// checkIdentity returns what claimIdentity would refuse identity with, and
// claims nothing.
func checkIdentity(ctx context.Context, reader client.Reader, self record, identity string) error {
	if identity == "" || self.owns([]string{identity}) {
		return nil
	}
	peers, err := peersOf(ctx, reader, self.uid, []string{identity})
	if err != nil {
		return err
	}
	if len(peers) > 0 {
		return &duplicateOwnerError{owners: peers, forPackage: self.kind == "ModulePackage"}
	}
	return nil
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

// withoutShared returns entries without those another instance or package
// lists, unless the object's adopt annotation names this instance (read with
// live, the identity that deletes; without it the object counts as shared), and reports on obj what it left out. A prune and a deletion cleanup
// judge what is left. Another one that is being deleted with its objects, by
// rule, does not count.
func withoutShared(
	ctx context.Context,
	rule pruneRule,
	reader client.Reader,
	recorder events.EventRecorder,
	obj client.Object,
	action string,
	live client.Reader,
	identities []string,
	entries []releasesv1alpha1.InventoryEntry,
) ([]releasesv1alpha1.InventoryEntry, error) {
	if len(entries) == 0 {
		return entries, nil
	}
	peers, _, err := otherObjects(ctx, reader, obj.GetUID())
	if err != nil {
		return nil, err
	}
	kept := entries
	var others []peer
	for _, p := range peers {
		rest := staleEntries(kept, p.entries)
		if len(rest) == len(kept) {
			continue
		}
		keeps, err := p.keepsObjects(ctx, rule)
		if err != nil {
			return nil, err
		}
		if !keeps {
			continue
		}
		others = append(others, p)
		kept = rest
	}
	kept = withAdopted(ctx, live, identities, entries, kept)
	if left := len(entries) - len(kept); left > 0 {
		recorder.Eventf(obj, nil, corev1.EventTypeWarning, status.LeftBehindReason, action,
			"Left %d object(s) in the cluster that %s also lists", left, namePeers(others))
	}
	return kept, nil
}

// withAdopted returns kept with those of entries whose object is adopted by
// one of identities, in the order of entries.
func withAdopted(
	ctx context.Context,
	live client.Reader,
	identities []string,
	entries, kept []releasesv1alpha1.InventoryEntry,
) []releasesv1alpha1.InventoryEntry {
	shared := staleEntries(entries, kept)
	if live == nil || len(shared) == 0 {
		return kept
	}
	return staleEntries(entries, slices.DeleteFunc(shared, func(e releasesv1alpha1.InventoryEntry) bool {
		read := readEntry(ctx, live, e)
		return read.obj != nil && apply.AdoptedBy(read.obj, identities)
	}))
}

// isDuplicateOwner returns the message of err when it is a refused claim.
func isDuplicateOwner(err error) (string, bool) {
	duplicate, ok := errors.AsType[*duplicateOwnerError](err)
	if !ok {
		return "", false
	}
	return duplicate.Error(), true
}
