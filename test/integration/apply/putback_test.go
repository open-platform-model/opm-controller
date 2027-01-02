package apply_test

import (
	"encoding/base64"
	"errors"
	"fmt"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	autoscalingv1 "k8s.io/api/autoscaling/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/open-platform-model/opm-controller/internal/apply"
)

// installed applies the objects as the controller does and removes them after
// the spec.
func installed(objects ...*unstructured.Unstructured) {
	GinkgoHelper()
	DeferCleanup(func() {
		for _, o := range objects {
			Expect(client.IgnoreNotFound(k8sClient.Delete(ctx, o.DeepCopy(),
				client.PropagationPolicy(metav1.DeletePropagationBackground)))).To(Succeed())
		}
	})
	_, err := applying{client: k8sClient}.run(objects...)
	Expect(err).NotTo(HaveOccurred())
}

// threeReplicas is a webWorkload with 3 replicas and the label tier.
func threeReplicas(name string) *unstructured.Unstructured {
	GinkgoHelper()
	obj := webWorkload(name, 80)
	Expect(unstructured.SetNestedField(obj.Object, int64(3), "spec", "replicas")).To(Succeed())
	obj.SetLabels(map[string]string{"tier": "front"})
	return obj
}

// scaleToOne does what kubectl scale does: it writes the scale subresource,
// not the object.
func scaleToOne(name string) {
	GinkgoHelper()
	Expect(k8sClient.SubResource("scale").Patch(ctx, liveWorkload(name),
		client.RawPatch(types.MergePatchType, []byte(`{"spec":{"replicas":1}}`)),
		client.WithSubResourceBody(&autoscalingv1.Scale{}), client.FieldOwner("kubectl"))).To(Succeed())
	Expect(*liveWorkload(name).Spec.Replicas).To(Equal(int32(1)))
}

var _ = Describe("What DetectDrift says about a drifted object", func() {
	// changes returns the changed fields of the only drifted object.
	changes := func(render *unstructured.Unstructured) []apply.ChangedField {
		GinkgoHelper()
		result, err := apply.DetectDrift(ctx, apply.NewResourceManager(k8sClient, "opm-controller"),
			[]*unstructured.Unstructured{render.DeepCopy()})
		Expect(err).NotTo(HaveOccurred())
		Expect(result.Resources).To(HaveLen(1))
		return result.Resources[0].Fields
	}

	It("names the replica count and kubectl after kubectl scale", func() {
		app := threeReplicas("fields-scale")
		installed(app)
		scaleToOne(app.GetName())

		Expect(changes(app)).To(ConsistOf(apply.ChangedField{Field: ".spec.replicas", Manager: "kubectl"}))
	})

	It("names a container by its name and not by its position", func() {
		app := threeReplicas("fields-image")
		installed(app)
		changeBy(kubectlEdit, app, `[{"op":"replace","path":"/spec/template/spec/containers/0/image","value":"nginx:2"}]`)

		Expect(changes(app)).To(ConsistOf(apply.ChangedField{
			Field: `.spec.template.spec.containers[name="web"].image`, Manager: kubectlEdit,
		}))
	})

	It("names each field with the program that changed it", func() {
		app := threeReplicas("fields-two")
		installed(app)
		scaleToOne(app.GetName())
		changeBy(otherProgram, app, `[{"op":"replace","path":"/metadata/labels/tier","value":"back"}]`)

		Expect(changes(app)).To(ConsistOf(
			apply.ChangedField{Field: ".spec.replicas", Manager: "kubectl"},
			apply.ChangedField{Field: ".metadata.labels.tier", Manager: otherProgram},
		))
	})

	It("names a removed field without a program, because Kubernetes records none", func() {
		app := threeReplicas("fields-removed")
		installed(app)
		changeBy(kubectlEdit, app, `[{"op":"remove","path":"/metadata/labels/tier"}]`)

		Expect(changes(app)).To(ConsistOf(apply.ChangedField{Field: ".metadata.labels.tier"}))
	})

	It("names only what the render sets, not what another program added", func() {
		app := threeReplicas("fields-added")
		installed(app)
		scaleToOne(app.GetName())
		changeBy(otherProgram, app, `[{"op":"add","path":"/metadata/labels/team","value":"shop"}]`)

		Expect(changes(app)).To(ConsistOf(apply.ChangedField{Field: ".spec.replicas", Manager: "kubectl"}))
	})

	It("names the key of a Secret and no value", func() {
		encoded := func(value string) string { return base64.StdEncoding.EncodeToString([]byte(value)) }
		app := objectFrom(`{"apiVersion":"v1","kind":"Secret","metadata":{"name":"fields-secret","namespace":"default"},
			"data":{"password":%q,"user":%q}}`, encoded("from-the-module"), encoded("shop"))
		installed(app)
		changeBy(kubectlEdit, app, fmt.Sprintf(`[{"op":"replace","path":"/data/password","value":%q}]`, encoded("by-hand")))

		Expect(changes(app)).To(ConsistOf(apply.ChangedField{Field: ".data.password", Manager: kubectlEdit}))
	})
})

var _ = Describe("PutBack", func() {
	anybody := func(string) bool { return true }
	putBack := func(c client.Client, in apply.PreflightInput) error {
		_, err := apply.PutBack(ctx, apply.NewResourceManager(c, "opm-controller"), in)
		return err
	}
	input := func(obj *unstructured.Unstructured, from func(string) bool) apply.PreflightInput {
		return apply.PreflightInput{
			Resources:     []*unstructured.Unstructured{obj.DeepCopy()},
			Render:        []*unstructured.Unstructured{obj.DeepCopy()},
			Own:           func(*unstructured.Unstructured) bool { return true },
			UnchangedTask: func(*unstructured.Unstructured) (bool, bool) { return true, true },
			From:          from,
		}
	}

	It("gives a changed field its value and leaves what another program added", func() {
		app := threeReplicas("putback-value")
		installed(app)
		scaleToOne(app.GetName())
		changeBy(otherProgram, app, `[{"op":"add","path":"/metadata/labels/team","value":"shop"}]`)
		before := liveWorkload(app.GetName())

		Expect(putBack(k8sClient, input(app, anybody))).To(Succeed())

		after := liveWorkload(app.GetName())
		Expect(*after.Spec.Replicas).To(Equal(int32(3)))
		Expect(after.Labels).To(Equal(map[string]string{"tier": "front", "team": "shop"}))
		Expect(after.UID).To(Equal(before.UID))
	})

	for _, manager := range []string{kubectlEdit, otherProgram} {
		It("puts a port back that the API server refuses for the entry of "+manager, func() {
			app := webWorkload("putback-port-"+manager, 80)
			installed(app)
			changePortBy(manager, app, 8080)

			Expect(putBack(k8sClient, input(app, anybody))).To(Succeed())

			Expect(portsOf(app.GetName())).To(ConsistOf("http=80"))
		})
	}

	It("takes nothing from a program that From does not allow, and says that it is refused", func() {
		app := webWorkload("putback-not-allowed", 80)
		installed(app)
		changePortBy(otherProgram, app, 8080)
		before := liveWorkload(app.GetName())

		err := putBack(k8sClient, input(app, nil))

		Expect(err).To(MatchError(ContainSubstring("putback-not-allowed")))
		Expect(liveWorkload(app.GetName()).ResourceVersion).To(Equal(before.ResourceVersion))
	})

	It("writes nothing when the API server refuses the dry run", func() {
		app := threeReplicas("putback-denied")
		installed(app)
		scaleToOne(app.GetName())
		requests := newApplyRequests()
		requests.answer = func(client.Object) error { return errors.New("the policy says no") }

		err := putBack(requests, input(app, anybody))

		Expect(err).To(MatchError(ContainSubstring("the policy says no")))
		Expect(requests.writes).To(BeZero())
		Expect(requests.takeovers).To(BeEmpty())
		Expect(*liveWorkload(app.GetName()).Spec.Replicas).To(Equal(int32(1)))
	})

	// An object that only a deletion could change stays as it is, also when
	// the app asks for force at a normal apply.
	It("never deletes an object to make it anew", func() {
		const name = "putback-immutable"
		settings := func(value string) *unstructured.Unstructured {
			return objectFrom(`{"apiVersion":"v1","kind":"ConfigMap","metadata":{"name":%q,"namespace":"default"},
				"immutable":true,"data":{"key":%q}}`, name, value)
		}
		live := settings("by hand")
		installed(live)
		var before, after corev1.ConfigMap
		Expect(k8sClient.Get(ctx, client.ObjectKeyFromObject(live), &before)).To(Succeed())
		in := input(settings("rendered"), anybody)
		in.Force = true

		err := putBack(k8sClient, in)

		Expect(err).To(MatchError(ContainSubstring(name)))
		Expect(k8sClient.Get(ctx, client.ObjectKeyFromObject(live), &after)).To(Succeed())
		Expect(after.UID).To(Equal(before.UID))
		Expect(after.Data).To(HaveKeyWithValue("key", "by hand"))
	})
})
