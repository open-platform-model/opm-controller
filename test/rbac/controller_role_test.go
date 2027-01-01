package rbac

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"cuelang.org/go/cue"
	"cuelang.org/go/cue/cuecontext"
	rbacv1 "k8s.io/api/rbac/v1"
	"sigs.k8s.io/yaml"
)

// controllerRoles reads the controller's ClusterRole in every form it ships
// in: the generated manifest, the data of the controller module, and the
// install manifest in dist/.
func controllerRoles(t *testing.T) map[string]rbacv1.ClusterRole {
	t.Helper()
	manifest := filepath.Join("..", "..", "config", "rbac", "role.yaml")
	fromYAML, err := os.ReadFile(manifest)
	if err != nil {
		t.Fatal(err)
	}
	moduleData := filepath.Join("..", "..", "modules", "opm_controller", "zz_generated_rbac.cue")
	source, err := os.ReadFile(moduleData)
	if err != nil {
		t.Fatal(err)
	}
	fromModule, err := cuecontext.New().CompileBytes(source, cue.Filename(moduleData)).
		LookupPath(cue.ParsePath(`#rbacSource."manager-role"`)).MarshalJSON()
	if err != nil {
		t.Fatal(err)
	}

	dist := filepath.Join("..", "..", "dist", "install.yaml")
	install, err := os.ReadFile(dist)
	if err != nil {
		t.Fatal(err)
	}
	var fromDist []byte
	for doc := range strings.SplitSeq(string(install), "\n---\n") {
		if strings.Contains(doc, "\nkind: ClusterRole\n") &&
			strings.Contains(doc, "\n  name: opm-controller-manager-role\n") {
			fromDist = []byte(doc)
		}
	}

	roles := map[string]rbacv1.ClusterRole{}
	for name, data := range map[string][]byte{manifest: fromYAML, moduleData: fromModule, dist: fromDist} {
		var role rbacv1.ClusterRole
		if err := yaml.UnmarshalStrict(data, &role); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if len(role.Rules) == 0 {
			t.Fatalf("%s: no rules read; the test would pass on anything", name)
		}
		roles[name] = role
	}
	return roles
}

// verbsOn returns the verbs role grants on a resource of the API group, by
// name or by wildcard, sorted and once each.
func verbsOn(role rbacv1.ClusterRole, group, resource string) []string {
	var verbs []string
	for _, rule := range role.Rules {
		if (slices.Contains(rule.APIGroups, group) || slices.Contains(rule.APIGroups, "*")) &&
			(slices.Contains(rule.Resources, resource) || slices.Contains(rule.Resources, "*")) {
			verbs = append(verbs, rule.Verbs...)
		}
	}
	slices.Sort(verbs)
	return slices.Compact(verbs)
}

// The controller watches namespaces to hear of an annotation, and must never
// be able to change one.
func TestControllerRoleReadsNamespacesAndNothingElse(t *testing.T) {
	for name, role := range controllerRoles(t) {
		want := []string{"get", "list", "watch"}
		if got := verbsOn(role, "", "namespaces"); !slices.Equal(got, want) {
			t.Errorf("%s grants %v on namespaces, want %v", name, got, want)
		}
	}
}

func TestControllerRoleDeletesClaims(t *testing.T) {
	for name, role := range controllerRoles(t) {
		if got := verbsOn(role, "opmodel.dev", "transformerregistrations"); !slices.Contains(got, "delete") {
			t.Errorf("%s grants %v on transformerregistrations, want delete among them", name, got)
		}
	}
}
