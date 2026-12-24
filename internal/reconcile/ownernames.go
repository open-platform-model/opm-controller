package reconcile

import (
	"context"
	"regexp"
	"strings"

	"sigs.k8s.io/controller-runtime/pkg/client"
	logf "sigs.k8s.io/controller-runtime/pkg/log"

	releasesv1alpha1 "github.com/open-platform-model/opm-controller/api/v1alpha1"
)

// The library words an ownership verdict with the other instance's identity,
// which nobody can look up. These are the forms it writes. The identity in an
// annotation value stays: that is what a user has to type.
const identityPattern = `[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}`

var (
	otherInstanceIdentity = regexp.MustCompile(`(module instance |another instance \()(` + identityPattern + `)`)
	moveRemedy            = regexp.MustCompile(
		`to move it to this instance, remove it from module instance (` + identityPattern + `), then annotate it`)
	bracketedIdentity = regexp.MustCompile(`another instance \((` + identityPattern + `)\)`)
)

const earlierIdentity = "an earlier identity of this instance"

// identityOwner is the object that records an instance identity in its status:
// a ModuleInstance or a ModulePackage.
type identityOwner struct {
	pkg             bool
	namespace, name string
}

// words is how a message names the owner, in place of "module instance <id>".
func (o identityOwner) words() string {
	if o.pkg {
		return "ModulePackage " + o.namespace + "/" + o.name
	}
	return "module instance " + o.namespace + "/" + o.name
}

// ownerOf is obj as an identity owner.
func ownerOf(obj any) identityOwner {
	switch o := obj.(type) {
	case *releasesv1alpha1.ModuleInstance:
		return identityOwner{namespace: o.Namespace, name: o.Name}
	case *releasesv1alpha1.ModulePackage:
		return identityOwner{pkg: true, namespace: o.Namespace, name: o.Name}
	}
	return identityOwner{}
}

// nameOwners returns messages with each instance identity replaced by the
// namespace/name of the object that records it in its status. An identity of
// self, which self left behind when its module path changed, is worded as
// that: naming self as another owner would say that an object belongs to
// itself. An identity nobody records stays as it is, and so does every message
// when the objects cannot be listed.
func nameOwners(ctx context.Context, reader client.Reader, self identityOwner, messages []string) []string {
	var owners map[string]identityOwner
	out := make([]string, len(messages))
	for i, message := range messages {
		out[i] = message
		if reader == nil || !otherInstanceIdentity.MatchString(message) {
			continue
		}
		if owners == nil {
			owners = identityOwners(ctx, reader)
		}
		out[i] = nameOwner(message, self, owners)
	}
	return out
}

func nameOwner(message string, self identityOwner, owners map[string]identityOwner) string {
	own := false
	// The remedy to move an object away from its owner makes no sense when
	// the owner is self: the annotation alone takes it over.
	message = moveRemedy.ReplaceAllStringFunc(message, func(match string) string {
		if o, ok := owners[moveRemedy.FindStringSubmatch(match)[1]]; ok && o == self {
			return "to take it over, annotate it"
		}
		return match
	})
	message = bracketedIdentity.ReplaceAllStringFunc(message, func(match string) string {
		if o, ok := owners[bracketedIdentity.FindStringSubmatch(match)[1]]; ok && o == self {
			own = true
			return earlierIdentity
		}
		return match
	})
	message = otherInstanceIdentity.ReplaceAllStringFunc(message, func(match string) string {
		parts := otherInstanceIdentity.FindStringSubmatch(match)
		o, ok := owners[parts[2]]
		switch {
		case !ok:
			return match
		case o == self:
			own = true
			return earlierIdentity
		case strings.HasPrefix(parts[1], "another"):
			return parts[1] + strings.TrimPrefix(o.words(), "module instance ")
		default:
			return o.words()
		}
	})
	if own && strings.HasSuffix(message, "; left in place") {
		message += ": delete it yourself if nothing needs it"
	}
	return message
}

// identityOwners maps each recorded instance identity to the object that
// records it. A current identity wins over an earlier one, and a
// ModuleInstance over a ModulePackage.
func identityOwners(ctx context.Context, reader client.Reader) map[string]identityOwner {
	owners := map[string]identityOwner{}
	var instances releasesv1alpha1.ModuleInstanceList
	if err := reader.List(ctx, &instances); err != nil {
		logf.FromContext(ctx).V(1).Info("Cannot list module instances to name an owner", "error", err.Error())
	}
	var packages releasesv1alpha1.ModulePackageList
	if err := reader.List(ctx, &packages); err != nil {
		logf.FromContext(ctx).V(1).Info("Cannot list module packages to name an owner", "error", err.Error())
	}
	add := func(id string, o identityOwner) {
		if id != "" {
			owners[id] = o
		}
	}
	for i := range packages.Items {
		add(packages.Items[i].Status.PreviousInstanceUUID, ownerOf(&packages.Items[i]))
	}
	for i := range instances.Items {
		add(instances.Items[i].Status.PreviousInstanceUUID, ownerOf(&instances.Items[i]))
	}
	for i := range packages.Items {
		add(packages.Items[i].Status.InstanceUUID, ownerOf(&packages.Items[i]))
	}
	for i := range instances.Items {
		add(instances.Items[i].Status.InstanceUUID, ownerOf(&instances.Items[i]))
	}
	return owners
}
