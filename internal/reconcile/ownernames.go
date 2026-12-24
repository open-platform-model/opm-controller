package reconcile

import (
	"context"
	"regexp"

	"sigs.k8s.io/controller-runtime/pkg/client"
	logf "sigs.k8s.io/controller-runtime/pkg/log"

	releasesv1alpha1 "github.com/open-platform-model/opm-controller/api/v1alpha1"
)

// The library words an ownership verdict with the other instance's identity,
// which nobody can look up. These are the two forms it writes. The identity in
// an annotation value stays: that is what a user has to type.
var otherInstanceIdentity = regexp.MustCompile(
	`(module instance |another instance \()([0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12})`)

// nameOwners returns messages with each instance identity replaced by the
// namespace/name of the ModuleInstance that records it in its status. An
// identity no instance records stays as it is, and so does every message when
// the instances cannot be listed.
func nameOwners(ctx context.Context, reader client.Reader, messages []string) []string {
	var names map[string]string
	out := make([]string, len(messages))
	for i, message := range messages {
		out[i] = message
		if reader == nil || !otherInstanceIdentity.MatchString(message) {
			continue
		}
		if names == nil {
			names = instanceNames(ctx, reader)
		}
		out[i] = otherInstanceIdentity.ReplaceAllStringFunc(message, func(match string) string {
			parts := otherInstanceIdentity.FindStringSubmatch(match)
			if name, ok := names[parts[2]]; ok {
				return parts[1] + name
			}
			return match
		})
	}
	return out
}

// instanceNames maps each recorded instance identity to its namespace/name.
// The current identity of an instance wins over another's earlier one.
func instanceNames(ctx context.Context, reader client.Reader) map[string]string {
	names := map[string]string{}
	var list releasesv1alpha1.ModuleInstanceList
	if err := reader.List(ctx, &list); err != nil {
		logf.FromContext(ctx).V(1).Info("Cannot list module instances to name an owner", "error", err.Error())
		return names
	}
	for i := range list.Items {
		if id := list.Items[i].Status.PreviousInstanceUUID; id != "" {
			names[id] = list.Items[i].Namespace + "/" + list.Items[i].Name
		}
	}
	for i := range list.Items {
		if id := list.Items[i].Status.InstanceUUID; id != "" {
			names[id] = list.Items[i].Namespace + "/" + list.Items[i].Name
		}
	}
	return names
}
