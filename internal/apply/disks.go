package apply

import (
	"context"
	"fmt"
	"strings"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"
	logf "sigs.k8s.io/controller-runtime/pkg/log"

	"github.com/open-platform-model/library/opm/k8s/disks"
	"github.com/open-platform-model/library/opm/k8s/labels"
)

// DiskRefusalError says that an apply of the render would start an app on
// another disk than the one that holds its data. The rule and the words are
// the library's (disks.Moves, disks.Message). No setting lifts it.
type DiskRefusalError struct{ Moves []disks.Move }

func (e *DiskRefusalError) Error() string { return disks.Message(e.Moves) }

// Within words the refusal in at most limit bytes. The library's message is
// used where it fits. Else the delete commands go, so that none is cut in
// half, and the docs page comes before the claims, so that a cut drops only
// whole volumes and counts them.
func (e *DiskRefusalError) Within(limit int) string {
	if full := e.Error(); len(full) <= limit {
		return full
	}
	var b strings.Builder
	b.WriteString("refused: the new version would start on another disk than the one that holds the data. " +
		"Nothing was changed. See the docs page \"Move to catalog 5\".")
	more := func(n int) string { return fmt.Sprintf("\nand %d more volume(s)", n) }
	for i, m := range e.Moves {
		line := fmt.Sprintf("\nvolume %s of StatefulSet %s/%s: by what OPM can see, claim %s holds the data; new claim %s",
			m.Volume, m.Namespace, m.StatefulSet, m.Today, m.New)
		if m.NewExists {
			line += " (it exists, and nobody checked what is on it)"
		}
		if b.Len()+len(line)+len(more(len(e.Moves))) > limit {
			b.WriteString(more(len(e.Moves) - i))
			break
		}
		b.WriteString(line)
	}
	return b.String()
}

// CheckDisks returns a *DiskRefusalError when an apply of applyList would let
// a StatefulSet of it start on another disk than the one that holds its data.
// render is the whole render, whose claims say which disks the new version
// brings, and sameRender says that it is the one last applied with success: a
// restore of it goes on where the claim it mounts exists. reader reads live, as the identity that applies. It writes nothing,
// and reads nothing for an apply list without a StatefulSet.
//
// A claim the identity may not read is judged by the live StatefulSet alone
// (disks.Moves). Every other failed read is returned: nothing may be written
// without the answer.
func CheckDisks(
	ctx context.Context, reader client.Reader, applyList, render []*unstructured.Unstructured, sameRender bool,
) error {
	var rendered, sets []*unstructured.Unstructured
	for _, obj := range applyList {
		if !isStatefulSet(obj) {
			continue
		}
		rendered = append(rendered, obj)
		live := &unstructured.Unstructured{}
		live.SetGroupVersionKind(obj.GroupVersionKind())
		err := reader.Get(ctx, client.ObjectKeyFromObject(obj), live)
		if apierrors.IsNotFound(err) {
			continue
		}
		if err != nil {
			return fmt.Errorf("checking the disks of StatefulSet %s/%s: %w", obj.GetNamespace(), obj.GetName(), err)
		}
		sets = append(sets, live)
	}
	if len(rendered) == 0 {
		return nil
	}
	for _, obj := range render {
		if gvk := obj.GroupVersionKind(); isCoreClaim(gvk.Group, gvk.Kind) {
			rendered = append(rendered, obj)
		}
	}
	names := disks.ClaimNames(rendered, sets)
	if len(names) == 0 {
		return nil
	}
	claims, unreadable, err := readDiskClaims(ctx, reader, rendered, names)
	if err != nil {
		return err
	}
	moves := disks.Moves(disks.Input{
		Rendered: rendered, StatefulSets: sets, Claims: claims, Unreadable: unreadable, SameRender: sameRender,
	})
	if len(moves) > 0 {
		return &DiskRefusalError{Moves: moves}
	}
	return nil
}

func isStatefulSet(obj *unstructured.Unstructured) bool {
	gvk := obj.GroupVersionKind()
	return gvk.Group == "apps" && gvk.Kind == "StatefulSet"
}

// readDiskClaims reads the claims that carry the instance label of a rendered
// StatefulSet in its namespace, and each of names by name, because a claim
// made by hand can lack the label. A claim the API server forbids to read is
// returned in unreadable.
func readDiskClaims(
	ctx context.Context,
	reader client.Reader,
	rendered []*unstructured.Unstructured,
	names []types.NamespacedName,
) (claims []*unstructured.Unstructured, unreadable map[types.NamespacedName]string, err error) {
	gvk := corev1.SchemeGroupVersion.WithKind(claimKind)
	listed := map[types.NamespacedName]bool{}
	seen := map[types.NamespacedName]bool{}
	for _, obj := range rendered {
		instance := types.NamespacedName{Namespace: obj.GetNamespace(), Name: obj.GetLabels()[labels.ModuleInstanceName]}
		if !isStatefulSet(obj) || instance.Name == "" || listed[instance] {
			continue
		}
		listed[instance] = true
		list := &unstructured.UnstructuredList{}
		list.SetGroupVersionKind(gvk)
		err := reader.List(ctx, list, client.InNamespace(instance.Namespace),
			client.MatchingLabels{labels.ModuleInstanceName: instance.Name})
		if apierrors.IsForbidden(err) {
			logf.FromContext(ctx).Info("May not list PersistentVolumeClaims, so a disk under an unexpected name is not seen",
				"namespace", instance.Namespace, "error", err.Error())
			continue
		}
		if err != nil {
			return nil, nil, fmt.Errorf("checking the disks: listing PersistentVolumeClaims in namespace %s: %w",
				instance.Namespace, err)
		}
		for i := range list.Items {
			claim := &list.Items[i]
			seen[client.ObjectKeyFromObject(claim)] = true
			claims = append(claims, claim)
		}
	}
	unreadable = map[types.NamespacedName]string{}
	for _, name := range names {
		if seen[name] {
			continue
		}
		claim := &unstructured.Unstructured{}
		claim.SetGroupVersionKind(gvk)
		switch err := reader.Get(ctx, name, claim); {
		case err == nil:
			claims = append(claims, claim)
		case apierrors.IsNotFound(err):
		case apierrors.IsForbidden(err):
			unreadable[name] = "get persistentvolumeclaims in namespace " + name.Namespace
		default:
			return nil, nil, fmt.Errorf("checking the disks: reading PersistentVolumeClaim %s: %w", name, err)
		}
	}
	return claims, unreadable, nil
}
