package apply_test

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"

	fluxssa "github.com/fluxcd/pkg/ssa"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	corev1 "k8s.io/api/core/v1"
	storagev1 "k8s.io/api/storage/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	"github.com/open-platform-model/library/opm/k8s/labels"

	"github.com/open-platform-model/opm-controller/internal/apply"
)

// The names under which the commands of kubectl write.
const (
	kubectlLabel    = "kubectl-label"
	kubectlAnnotate = "kubectl-annotate"
	kubectlSet      = "kubectl-set"
	kubectlRollout  = "kubectl-rollout"
)

const (
	restartMark = "kubectl.kubernetes.io/restartedAt"
	opmNote     = "opmodel.dev/note"

	mineField  = ".metadata.labels.mine"
	debugEntry = `.spec.template.spec.containers[name="debug"]`

	deniedByPolicy = "the policy says no"
)

// shop is a Deployment with 3 replicas, the label tier and one container web
// with the variable MODE.
func shop(name string) *unstructured.Unstructured {
	GinkgoHelper()
	obj := workload(name, `{"containers":[{"name":"web","image":"nginx:1","env":[{"name":"MODE","value":"shop"}]}]}`)
	Expect(unstructured.SetNestedField(obj.Object, int64(3), "spec", "replicas")).To(Succeed())
	obj.SetLabels(map[string]string{"tier": "front"})
	return obj
}

// addLabel does what kubectl label does, or another program as manager.
func addLabel(manager string, obj *unstructured.Unstructured, key string) {
	GinkgoHelper()
	changeBy(manager, obj, fmt.Sprintf(`[{"op":"add","path":"/metadata/labels/%s","value":"x"}]`, key))
}

func annotate(manager string, obj *unstructured.Unstructured, annotations string) {
	GinkgoHelper()
	Expect(k8sClient.Patch(ctx, obj.DeepCopy(), client.RawPatch(types.MergePatchType,
		fmt.Appendf(nil, `{"metadata":{"annotations":%s}}`, annotations)), client.FieldOwner(manager))).To(Succeed())
}

func addVariable(obj *unstructured.Unstructured) {
	GinkgoHelper()
	changeBy(kubectlSet, obj,
		`[{"op":"add","path":"/spec/template/spec/containers/0/env/-","value":{"name":"DEBUG","value":"1"}}]`)
}

func addContainer(obj *unstructured.Unstructured) {
	GinkgoHelper()
	changeBy(kubectlEdit, obj,
		`[{"op":"add","path":"/spec/template/spec/containers/-","value":{"name":"debug","image":"busybox:1"}}]`)
}

// restart does what kubectl rollout restart does.
func restart(obj *unstructured.Unstructured) {
	GinkgoHelper()
	Expect(k8sClient.Patch(ctx, obj.DeepCopy(), client.RawPatch(types.StrategicMergePatchType, fmt.Appendf(nil,
		`{"spec":{"template":{"metadata":{"annotations":{%q:"2027-01-01T00:00:00Z"}}}}}`, restartMark)),
		client.FieldOwner(kubectlRollout))).To(Succeed())
}

func containersOf(name string) []string {
	GinkgoHelper()
	containers := liveWorkload(name).Spec.Template.Spec.Containers
	out := make([]string, 0, len(containers))
	for _, c := range containers {
		out = append(out, c.Name)
	}
	return out
}

func variablesOf(name string) []string {
	GinkgoHelper()
	env := liveWorkload(name).Spec.Template.Spec.Containers[0].Env
	out := make([]string, 0, len(env))
	for _, e := range env {
		out = append(out, e.Name)
	}
	return out
}

// claimOf is a PersistentVolumeClaim that asks for size, with the label tier.
func claimOf(name, size string) *unstructured.Unstructured {
	GinkgoHelper()
	return objectFrom(`{"apiVersion":"v1","kind":"PersistentVolumeClaim",
		"metadata":{"name":%[1]q,"namespace":"default","labels":{"tier":"front"}},
		"spec":{"accessModes":["ReadWriteOnce"],"storageClassName":%[1]q,"resources":{"requests":{"storage":%[2]q}}}}`,
		name, size)
}

// boundClaim installs the claim, binds it at 1Gi as a storage driver does and
// raises its request by hand. capacity is the size that the driver reached.
func boundClaim(name, request, capacity string) {
	GinkgoHelper()
	class := &storagev1.StorageClass{
		ObjectMeta: metav1.ObjectMeta{Name: name}, Provisioner: "example.com/disks", AllowVolumeExpansion: new(true),
	}
	Expect(k8sClient.Create(ctx, class)).To(Succeed())
	DeferCleanup(func() { Expect(k8sClient.Delete(ctx, class)).To(Succeed()) })
	installed(claimOf(name, "1Gi"))
	Expect(dropFinalizers(liveClaim(name))).To(Succeed())

	holds := func(size string) {
		GinkgoHelper()
		live := liveClaim(name)
		live.Status.Phase = corev1.ClaimBound
		live.Status.Capacity = corev1.ResourceList{corev1.ResourceStorage: resource.MustParse(size)}
		Expect(k8sClient.Status().Update(ctx, live)).To(Succeed())
	}
	holds("1Gi")
	changeBy(kubectlEdit, claimOf(name, "1Gi"),
		fmt.Sprintf(`[{"op":"replace","path":"/spec/resources/requests/storage","value":%q}]`, request))
	holds(capacity)
}

func requestOf(name string) string {
	GinkgoHelper()
	size := liveClaim(name).Spec.Resources.Requests[corev1.ResourceStorage]
	return size.String()
}

// edits compares obj with the cluster, and returns what was found.
func edits(obj *unstructured.Unstructured) *apply.DriftResult {
	GinkgoHelper()
	result, err := apply.DetectEdits(ctx, apply.NewResourceManager(k8sClient, "opm-controller"),
		[]*unstructured.Unstructured{obj.DeepCopy()})
	Expect(err).NotTo(HaveOccurred())
	return result
}

// editedFields returns the fields of the only object, none when nothing differs.
func editedFields(obj *unstructured.Unstructured) []apply.ChangedField {
	GinkgoHelper()
	result := edits(obj)
	if !result.Drifted {
		return nil
	}
	Expect(result.Resources).To(HaveLen(1))
	return result.Resources[0].Fields
}

func added(field, manager string) apply.ChangedField {
	return apply.ChangedField{Field: field, Manager: manager, Added: true}
}

var _ = Describe("What DetectEdits says about an addition", func() {
	It("names a label and a variable, each with the command that added it", func() {
		app := shop("add-two")
		installed(app)
		addLabel(kubectlLabel, app, "mine")
		addVariable(app)

		Expect(editedFields(app)).To(ConsistOf(added(mineField, kubectlLabel),
			added(`.spec.template.spec.containers[name="web"].env[name="DEBUG"]`, kubectlSet)))
	})

	It("says added for an addition and changed for a changed value", func() {
		app := shop("add-words")
		installed(app)
		scaleToOne(app.GetName())
		addLabel(kubectlLabel, app, "mine")

		result := edits(app)

		Expect(result.Resources).To(HaveLen(1))
		Expect(result.Resources[0].Changes()).To(And(ContainSubstring(mineField+" added by "+kubectlLabel),
			ContainSubstring(".spec.replicas changed by kubectl")))
	})

	It("names a container once and not each field below it", func() {
		app := shop("add-container")
		installed(app)
		addContainer(app)

		Expect(editedFields(app)).To(ConsistOf(added(debugEntry, kubectlEdit)))
	})

	It("names the key of a Secret", func() {
		encoded := base64.StdEncoding.EncodeToString([]byte("shop"))
		app := objectFrom(`{"apiVersion":"v1","kind":"Secret","metadata":{"name":"add-key","namespace":"default"},
			"data":{"user":%q}}`, encoded)
		installed(app)
		changeBy(kubectlEdit, app, fmt.Sprintf(`[{"op":"add","path":"/data/extra","value":%q}]`, encoded))

		Expect(editedFields(app)).To(ConsistOf(added(".data.extra", kubectlEdit)))
	})

	It("does not take a key of a Secret that was written as text for an addition", func() {
		app := objectFrom(`{"apiVersion":"v1","kind":"Secret","metadata":{"name":"add-text","namespace":"default"},
			"stringData":{"user":"shop"}}`)
		installed(app)
		encoded := base64.StdEncoding.EncodeToString([]byte("by hand"))
		changeBy(kubectlEdit, app, fmt.Sprintf(`[{"op":"replace","path":"/data/user","value":%q}]`, encoded))

		Expect(editedFields(app)).To(ConsistOf(apply.ChangedField{Field: ".data.user", Manager: kubectlEdit}))
	})

	It("does not name a finalizer", func() {
		app := newUnstructuredConfigMap("add-finalizer", map[string]string{"key": "rendered"})
		installed(app)
		changeBy(kubectlEdit, app, `[{"op":"add","path":"/metadata/finalizers","value":["example.com/mine"]}]`)
		DeferCleanup(changeBy, kubectlEdit, app, `[{"op":"remove","path":"/metadata/finalizers"}]`)

		Expect(editedFields(app)).To(BeEmpty())
	})

	It("names what kubectl applied server-side", func() {
		app := shop("add-applied")
		installed(app)
		applyLabel("kubectl", app)

		Expect(editedFields(app)).To(ConsistOf(added(mineField, "kubectl")))
	})

	It("does not name what another program added", func() {
		app := shop("add-other")
		installed(app)
		addLabel(otherProgram, app, "team")
		Expect(editedFields(app)).To(BeEmpty())

		addLabel(kubectlLabel, app, "mine")
		Expect(editedFields(app)).To(ConsistOf(added(mineField, kubectlLabel)))
	})

	It("does not name what another program holds too", func() {
		app := shop("add-shared")
		installed(app)
		addLabel(kubectlLabel, app, "mine")
		Expect(editedFields(app)).NotTo(BeEmpty(), "as long as kubectl holds it alone")

		applyLabel(otherProgram, app)

		Expect(editedFields(app)).To(BeEmpty())
	})

	It("does not name a container in which another program holds a field", func() {
		app := shop("add-shared-entry")
		installed(app)
		addContainer(app)
		Expect(editedFields(app)).NotTo(BeEmpty(), "as long as kubectl holds it alone")

		changeBy(otherProgram, app,
			`[{"op":"replace","path":"/spec/template/spec/containers/1/image","value":"busybox:2"}]`)

		Expect(editedFields(app)).To(BeEmpty())
	})

	It("does not name a restart, alone or beside another edit", func() {
		app := shop("add-restart")
		installed(app)
		restart(app)
		Expect(edits(app).Drifted).To(BeFalse())

		addLabel(kubectlLabel, app, "mine")
		Expect(editedFields(app)).To(ConsistOf(added(mineField, kubectlLabel)))
	})

	It("does not name an annotation of OPM that the render does not set, whoever wrote it", func() {
		app := shop("add-note")
		installed(app)
		annotate(otherProgram, app, `{"opmodel.dev/other":"x"}`)
		annotate(kubectlAnnotate, app, fmt.Sprintf(`{%q:"x","mine":"x"}`, opmNote))

		Expect(editedFields(app)).To(ConsistOf(added(".metadata.annotations.mine", kubectlAnnotate)))
	})

	It("names an annotation of OPM that the render sets and that was changed", func() {
		app := shop("add-note-rendered")
		app.SetAnnotations(map[string]string{opmNote: "of the module"})
		installed(app)
		annotate(kubectlAnnotate, app, fmt.Sprintf(`{%q:"by hand"}`, opmNote))

		fields := editedFields(app)
		Expect(fields).To(HaveLen(1))
		Expect(fields[0].Field).To(ContainSubstring(opmNote))
		Expect(fields[0].Added).To(BeFalse())
	})

	It("does not name a replica count that the render leaves open", func() {
		app := webWorkload("add-scale", 80)
		installed(app)
		scaleToOne(app.GetName())
		changeBy("kubectl", app, `[{"op":"replace","path":"/spec/replicas","value":4}]`)

		Expect(edits(app).Drifted).To(BeFalse())
	})

	It("does not name what was added to a claim", func() {
		const name = "add-claim"
		boundClaim(name, "2Gi", "2Gi")
		addLabel(kubectlLabel, claimOf(name, "1Gi"), "mine")

		Expect(edits(claimOf(name, "1Gi")).Drifted).To(BeFalse())
	})

	// The state after a controller that stopped between the takeover and the
	// apply: it holds a field that the render does not have.
	It("names what the controller holds and the render does not have", func() {
		app := shop("add-left")
		with := app.DeepCopy()
		with.SetLabels(map[string]string{"tier": "front", "mine": "x"})
		installed(with)

		fields := editedFields(app)
		Expect(fields).To(HaveLen(1))
		Expect(fields[0].Field).To(Equal(mineField))
		Expect(fields[0].Added).To(BeTrue())
	})

	It("is left out of DetectDrift", func() {
		app := shop("add-drift")
		installed(app)
		addLabel(kubectlLabel, app, "mine")

		result, err := apply.DetectDrift(ctx, apply.NewResourceManager(k8sClient, "opm-controller"),
			[]*unstructured.Unstructured{app.DeepCopy()})

		Expect(err).NotTo(HaveOccurred())
		Expect(result.Drifted).To(BeFalse())
	})
})

// applyLabel applies the label mine server-side, so that manager holds it
// beside everybody who wrote the same value.
func applyLabel(manager string, obj *unstructured.Unstructured) {
	GinkgoHelper()
	label := objectFrom(`{"apiVersion":%q,"kind":%q,"metadata":{"name":%q,"namespace":"default","labels":{"mine":"x"}}}`,
		obj.GetAPIVersion(), obj.GetKind(), obj.GetName())
	Expect(k8sClient.Patch(ctx, label, client.Apply, //nolint:staticcheck // the apply that kubectl sends
		client.FieldOwner(manager))).To(Succeed())
}

// Both comparisons go through the same objects.
var _ = Describe("The comparison of several objects", func() {
	type compare func(
		context.Context, *fluxssa.ResourceManager, []*unstructured.Unstructured,
	) (*apply.DriftResult, error)
	for name, compareWith := range map[string]compare{"drift": apply.DetectDrift, "edits": apply.DetectEdits} {
		detect := func(c client.Client, objects ...*unstructured.Unstructured) (*apply.DriftResult, error) {
			return compareWith(ctx, apply.NewResourceManager(c, "opm-controller"), objects)
		}

		It("goes on after an object that the API server refuses: "+name, func() {
			refused := newUnstructuredConfigMap("several-refused-"+name, map[string]string{"key": "rendered"})
			edited := newUnstructuredConfigMap("several-edited-"+name, map[string]string{"key": "rendered"})
			absent := newUnstructuredConfigMap("several-absent-"+name, map[string]string{"key": "rendered"})
			installed(refused, edited)
			changeBy(kubectlEdit, edited, `[{"op":"replace","path":"/data/key","value":"by hand"}]`)
			requests := newApplyRequests()
			requests.answer = func(obj client.Object) error {
				if obj.GetName() == refused.GetName() {
					return errors.New(deniedByPolicy)
				}
				return nil
			}

			result, err := detect(requests, refused, edited, absent)

			Expect(err).To(MatchError(And(ContainSubstring(deniedByPolicy), ContainSubstring(refused.GetName()))))
			Expect(result).NotTo(BeNil(), "the others were compared")
			Expect(result.Drifted).To(BeTrue())
			Expect(result.Names()).To(ConsistOf(HavePrefix("ConfigMap default/" + edited.GetName())))
			Expect(result.Missing).To(ConsistOf(HaveField("GetName()", absent.GetName())))
		})

		It("does not fail for a claim that was made larger, and does not name it: "+name, func() {
			claim := "several-grown-" + name
			boundClaim(claim, "2Gi", "2Gi")
			edited := newUnstructuredConfigMap("several-beside-"+name, map[string]string{"key": "rendered"})
			installed(edited)
			changeBy(kubectlEdit, edited, `[{"op":"replace","path":"/data/key","value":"by hand"}]`)

			result, err := detect(k8sClient, claimOf(claim, "1Gi"), edited)

			Expect(err).NotTo(HaveOccurred())
			Expect(result.Names()).To(ConsistOf(HavePrefix("ConfigMap default/" + edited.GetName())))
		})
	}
})

var _ = Describe("PutBack of an addition", func() {
	putBack := func(c client.Client, obj *unstructured.Unstructured) error {
		_, err := apply.PutBack(ctx, apply.NewResourceManager(c, "opm-controller"), apply.PreflightInput{
			Resources:     []*unstructured.Unstructured{obj.DeepCopy()},
			Render:        []*unstructured.Unstructured{obj.DeepCopy()},
			Own:           func(*unstructured.Unstructured) bool { return true },
			UnchangedTask: func(*unstructured.Unstructured) (bool, bool) { return true, true },
			From:          func(string) bool { return true },
		})
		return err
	}

	It("removes a label, a variable and a container, and keeps the object", func() {
		app := shop("gone-three")
		installed(app)
		before := liveWorkload(app.GetName())
		addLabel(kubectlLabel, app, "mine")
		addVariable(app)
		addContainer(app)

		Expect(putBack(k8sClient, app)).To(Succeed())

		after := liveWorkload(app.GetName())
		Expect(after.UID).To(Equal(before.UID))
		Expect(after.Labels).To(Equal(map[string]string{"tier": "front"}))
		Expect(variablesOf(app.GetName())).To(ConsistOf("MODE"))
		Expect(containersOf(app.GetName())).To(ConsistOf("web"))
		Expect(after.Spec).To(Equal(before.Spec), "the rest is as it was installed")
		Expect(edits(app).Drifted).To(BeFalse())
	})

	It("removes what kubectl applied server-side", func() {
		app := shop("gone-applied")
		installed(app)
		applyLabel("kubectl", app)

		Expect(putBack(k8sClient, app)).To(Succeed())

		Expect(liveWorkload(app.GetName()).Labels).NotTo(HaveKey("mine"))
	})

	It("leaves what another program added or holds too", func() {
		app := shop("gone-other")
		installed(app)
		addLabel(otherProgram, app, "team")
		addContainer(app)
		changeBy(otherProgram, app,
			`[{"op":"replace","path":"/spec/template/spec/containers/1/image","value":"busybox:2"}]`)
		addLabel(kubectlLabel, app, "mine")

		Expect(putBack(k8sClient, app)).To(Succeed())

		Expect(liveWorkload(app.GetName()).Labels).To(Equal(map[string]string{"tier": "front", "team": "x"}))
		debug := liveWorkload(app.GetName()).Spec.Template.Spec.Containers
		Expect(debug).To(HaveLen(2), "the container stays as a whole")
		Expect(debug[1].Image).To(Equal("busybox:2"))
		Expect(debug[1].Name).To(Equal("debug"))
	})

	It("leaves the mark of a restart, also the second time", func() {
		app := shop("gone-restart")
		installed(app)
		restart(app)
		for range 2 {
			scaleToOne(app.GetName())
			addLabel(kubectlLabel, app, "mine")

			Expect(putBack(k8sClient, app)).To(Succeed())

			live := liveWorkload(app.GetName())
			Expect(*live.Spec.Replicas).To(Equal(int32(3)))
			Expect(live.Labels).NotTo(HaveKey("mine"))
			Expect(live.Spec.Template.Annotations).To(HaveKey(restartMark), "else the pods start again")
		}
	})

	It("leaves an annotation of OPM beside another one that goes", func() {
		app := shop("gone-note")
		installed(app)
		annotate(kubectlAnnotate, app, fmt.Sprintf(`{%q:"x","mine":"x"}`, opmNote))

		Expect(putBack(k8sClient, app)).To(Succeed())

		Expect(liveWorkload(app.GetName()).Annotations).To(Equal(map[string]string{opmNote: "x"}))
	})

	It("leaves the mark that hands a Namespace over, and removes the annotation beside it", func() {
		app := objectFrom(`{"apiVersion":"v1","kind":"Namespace","metadata":{"name":"gone-namespace",
			"labels":{"tier":"front"}}}`)
		installed(app)
		annotate(kubectlAnnotate, app, fmt.Sprintf(`{%q:"x","mine":"x"}`, labels.AnnotationAdopt))

		Expect(putBack(k8sClient, app)).To(Succeed())

		var live corev1.Namespace
		Expect(k8sClient.Get(ctx, client.ObjectKeyFromObject(app), &live)).To(Succeed())
		Expect(live.Annotations).To(Equal(map[string]string{labels.AnnotationAdopt: "x"}))
	})

	It("leaves a replica count that the render does not set", func() {
		app := webWorkload("gone-scale", 80)
		app.SetLabels(map[string]string{"tier": "front"})
		installed(app)
		changeBy("kubectl", app, `[{"op":"replace","path":"/spec/replicas","value":4}]`)
		addLabel(kubectlLabel, app, "mine")

		Expect(putBack(k8sClient, app)).To(Succeed())

		live := liveWorkload(app.GetName())
		Expect(*live.Spec.Replicas).To(Equal(int32(4)))
		Expect(live.Labels).NotTo(HaveKey("mine"))
	})

	DescribeTable("gives a claim its label back and never asks for a smaller size",
		func(name, rendered, request, capacity string) {
			boundClaim(name, request, capacity)
			claim := claimOf(name, rendered)
			changeBy(kubectlLabel, claim, `[{"op":"replace","path":"/metadata/labels/tier","value":"back"},
				{"op":"add","path":"/metadata/labels/mine","value":"x"}]`)
			before := liveClaim(name)

			Expect(putBack(k8sClient, claim)).To(Succeed())

			Expect(liveClaim(name).UID).To(Equal(before.UID))
			Expect(liveClaim(name).Labels).To(Equal(map[string]string{"tier": "front", "mine": "x"}),
				"what was added to a claim stays")
			Expect(requestOf(name)).To(Equal(request))
		},
		// The API server refuses 1Gi here.
		Entry("when the disk has grown", "gone-grown", "1Gi", "2Gi", "2Gi"),
		// It would accept 2Gi here, because the disk has not grown yet.
		Entry("when the disk still grows", "gone-growing", "2Gi", "3Gi", "1Gi"),
	)

	It("takes an addition over only after the API server accepted the render", func() {
		app := shop("gone-order")
		installed(app)
		addLabel(kubectlLabel, app, "mine")
		requests := newApplyRequests()
		asked := 0
		requests.beforeTakeover = func(client.Object) { asked = requests.dryRuns }

		Expect(putBack(requests, app)).To(Succeed())

		Expect(requests.takeovers).To(HaveLen(1))
		Expect(asked).To(BeNumerically(">", 0))
	})

	It("takes nothing when the API server refuses the object", func() {
		app := shop("gone-denied")
		installed(app)
		addLabel(kubectlLabel, app, "mine")
		before := liveWorkload(app.GetName())
		requests := newApplyRequests()
		requests.answer = func(client.Object) error { return errors.New(deniedByPolicy) }

		Expect(putBack(requests, app)).To(MatchError(ContainSubstring(deniedByPolicy)))

		Expect(requests.takeovers).To(BeEmpty())
		Expect(requests.writes).To(BeZero())
		Expect(liveWorkload(app.GetName()).ManagedFields).To(Equal(before.ManagedFields))
	})

	It("names what it took when the API server refuses the object after that, and the next one removes it", func() {
		app := shop("gone-later")
		installed(app)
		addLabel(kubectlLabel, app, "mine")
		requests := newApplyRequests()
		requests.answer = refuseAfterTakeover(func() bool { return len(requests.takeovers) > 0 })

		Expect(putBack(requests, app)).To(MatchError(And(
			ContainSubstring(deniedByPolicy), ContainSubstring(mineField), ContainSubstring(kubectlLabel))))
		Expect(liveWorkload(app.GetName()).Labels).To(HaveKey("mine"))

		Expect(edits(app).Drifted).To(BeTrue(), "it is still found")
		Expect(putBack(k8sClient, app)).To(Succeed())
		Expect(liveWorkload(app.GetName()).Labels).NotTo(HaveKey("mine"))
	})

	It("goes on when the answer to a stored takeover is lost", func() {
		app := shop("gone-lost")
		installed(app)
		addLabel(kubectlLabel, app, "mine")
		requests := newApplyRequests()
		lossy := interceptor.NewClient(requests, interceptor.Funcs{Patch: func(
			ctx context.Context, c client.WithWatch, obj client.Object, p client.Patch, opts ...client.PatchOption,
		) error {
			takeover := isTakeover(obj, p)
			if err := c.Patch(ctx, obj, p, opts...); err != nil || !takeover {
				return err
			}
			return errors.New("the connection was lost")
		}})

		Expect(putBack(lossy, app)).To(Succeed())

		Expect(requests.takeovers).To(HaveLen(1))
		Expect(liveWorkload(app.GetName()).Labels).NotTo(HaveKey("mine"))
	})

	It("loses nothing of a program that writes at the same time", func() {
		app := shop("gone-race")
		installed(app)
		addLabel(kubectlLabel, app, "mine")
		requests := newApplyRequests()
		wrote := false
		requests.beforeTakeover = func(client.Object) {
			if !wrote {
				wrote = true
				addLabel(otherProgram, app, "team")
			}
		}

		// Whether the first or the next one removes the label is open.
		Eventually(func() error { return putBack(requests, app) }).Should(Succeed())

		Expect(wrote).To(BeTrue())
		Expect(liveWorkload(app.GetName()).Labels).To(Equal(map[string]string{"tier": "front", "team": "x"}))
	})
})
