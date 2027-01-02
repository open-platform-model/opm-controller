package apply_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"sigs.k8s.io/controller-runtime/pkg/client"
	logf "sigs.k8s.io/controller-runtime/pkg/log"
	"sigs.k8s.io/controller-runtime/pkg/log/zap"

	"github.com/open-platform-model/opm-controller/internal/apply"
)

var _ = Describe("An entry of a list whose entries have no name", Ordered, func() {
	const ours, theirs, group = "s3cret-ours", "s3cret-theirs", "entries.testing.opmodel.dev"
	tokens := func(name string, entries ...string) *unstructured.Unstructured {
		list, err := json.Marshal(entries)
		Expect(err).NotTo(HaveOccurred())
		return objectFrom(`{"apiVersion":"`+group+`/v1","kind":"Vault",
			"metadata":{"name":%q,"namespace":"default","labels":{"tier":"back"}},
			"spec":{"tokens":%s}}`, name, list)
	}
	// nothingShown expects that the list is named and none of its entries.
	nothingShown := func(text string) {
		GinkgoHelper()
		Expect(text).To(ContainSubstring(".spec.tokens[an entry]"))
		Expect(text).NotTo(ContainSubstring("s3cret"))
	}

	BeforeAll(func() {
		definition := objectFrom(`{"apiVersion":"apiextensions.k8s.io/v1","kind":"CustomResourceDefinition",
			"metadata":{"name":"vaults.` + group + `"},"spec":{"group":"` + group + `","scope":"Namespaced",
			"names":{"kind":"Vault","plural":"vaults","singular":"vault","listKind":"VaultList"},
			"versions":[{"name":"v1","served":true,"storage":true,"schema":{"openAPIV3Schema":{"type":"object","properties":{
			"spec":{"type":"object","properties":{"tokens":{"type":"array","x-kubernetes-list-type":"set",
			"items":{"type":"string"}}}}}}}}]}}`)
		Expect(k8sClient.Create(ctx, definition)).To(Succeed())
		DeferCleanup(func() { deleteCRDsAndWait(definition) })
		Eventually(func() error {
			return k8sClient.List(ctx, listOf(tokens("any")))
		}, 30*time.Second, 100*time.Millisecond).Should(Succeed())
	})

	It("is named by its list only, when somebody added one and removed one", func() {
		app := tokens("entry-report", ours)
		installed(app)
		changeBy(kubectlEdit, app, fmt.Sprintf(`[{"op":"replace","path":"/spec/tokens","value":[%q]}]`, theirs))

		fields := editedFields(app)

		Expect(fields).To(ConsistOf(
			apply.ChangedField{Field: ".spec.tokens[an entry]"}, added(".spec.tokens[an entry]", kubectlEdit)))
		nothingShown(edits(app).Names()[0])
	})

	It("is named by its list only in the log and in the error of an undo, and goes", func() {
		app := tokens("entry-undo", ours)
		installed(app)
		changeBy(kubectlEdit, app, fmt.Sprintf(`[{"op":"add","path":"/spec/tokens/-","value":%q}]`, theirs))
		var logged bytes.Buffer
		logging := logf.IntoContext(ctx, zap.New(zap.WriteTo(&logged), zap.UseDevMode(true)))
		undo := func(c client.Client) error {
			_, err := apply.PutBack(logging, apply.NewResourceManager(c, "opm-controller"), apply.PreflightInput{
				Resources:     []*unstructured.Unstructured{app.DeepCopy()},
				Render:        []*unstructured.Unstructured{app.DeepCopy()},
				Own:           func(*unstructured.Unstructured) bool { return true },
				UnchangedTask: func(*unstructured.Unstructured) (bool, bool) { return true, true },
			})
			return err
		}
		requests := newApplyRequests()
		requests.answer = func(client.Object) error {
			if len(requests.takeovers) == 0 {
				return nil
			}
			return errors.New(deniedByPolicy)
		}

		err := undo(requests)

		Expect(err).To(HaveOccurred())
		nothingShown(err.Error())
		nothingShown(logged.String())

		Expect(undo(k8sClient)).To(Succeed())
		live := listOf(app)
		Expect(k8sClient.List(ctx, live)).To(Succeed())
		left, _, err := unstructured.NestedStringSlice(live.Items[0].Object, "spec", "tokens")
		Expect(err).NotTo(HaveOccurred())
		Expect(left).To(Equal([]string{ours}))
	})
})

// listOf is an empty list of the kind of obj.
func listOf(obj *unstructured.Unstructured) *unstructured.UnstructuredList {
	list := &unstructured.UnstructuredList{}
	gvk := obj.GroupVersionKind()
	gvk.Kind += "List"
	list.SetGroupVersionKind(gvk)
	return list
}
