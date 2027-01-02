package apply_test

import (
	"errors"
	"fmt"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/open-platform-model/opm-controller/internal/apply"
)

var _ = Describe("A marked object with a list entry in the way", func() {
	var requests *applyRequests

	BeforeEach(func() { requests = newApplyRequests() })

	// edited installs a Deployment with port 80 and the rendered mark, and lets
	// manager change the port to 8080.
	edited := func(name, rendered, manager string) {
		GinkgoHelper()
		DeferCleanup(func() {
			Expect(client.IgnoreNotFound(k8sClient.Delete(ctx, webWorkload(name, 80),
				client.PropagationPolicy(metav1.DeletePropagationBackground)))).To(Succeed())
		})
		_, err := applying{client: k8sClient}.run(withMark(webWorkload(name, 80), rendered))
		Expect(err).NotTo(HaveOccurred())
		changePortBy(manager, webWorkload(name, 80), 8080)
	}
	markOf := func(name string) string {
		GinkgoHelper()
		if value, set := liveWorkload(name).Annotations[keepMark]; set {
			return value
		}
		return noMark
	}
	plan := func(force bool, objects ...*unstructured.Unstructured) (*apply.Plan, error) {
		GinkgoHelper()
		return apply.Preflight(ctx, requests, requests, apply.PreflightInput{
			Resources: objects, Render: objects, Force: force,
			Own:           func(*unstructured.Unstructured) bool { return true },
			UnchangedTask: func(*unstructured.Unstructured) (bool, bool) { return false, false },
		})
	}

	for _, rendered := range []string{noMark, "false"} {
		for _, force := range []bool{false, true} {
			It(fmt.Sprintf("gets its port and keeps the mark set by hand, render %s, force %t", rendered, force), func() {
				name := fmt.Sprintf("mt-hand-%t-%t", rendered == noMark, force)
				edited(name, rendered, kubectlEdit)
				// kubectl edit holds the port and the mark in one entry.
				changeBy(kubectlEdit, webWorkload(name, 80),
					`[{"op":"add","path":"/metadata/annotations","value":{"opmodel.dev/keep":"true"}}]`)
				before := liveWorkload(name).UID

				for _, port := range []int{9090, 9091} {
					_, err := applying{client: requests, force: force}.run(withMark(webWorkload(name, port), rendered))
					Expect(err).NotTo(HaveOccurred())
					Expect(portsOf(name)).To(ConsistOf(fmt.Sprintf("http=%d", port)))
					Expect(markOf(name)).To(Equal("true"))
				}
				Expect(liveWorkload(name).UID).To(Equal(before))
				Expect(requests.takeovers).To(HaveLen(1), "only the first apply has something to take")
			})
		}
	}

	It("keeps a mark that is set by hand between the check and the takeover, over the false of the render", func() {
		const name = "mt-between"
		edited(name, "false", kubectlEdit)
		requests.beforeTakeover = func(client.Object) {
			requests.beforeTakeover = nil
			markByHand(webWorkload(name, 80), "true")
		}

		_, err := applying{client: requests}.run(withMark(webWorkload(name, 9090), "false"))

		Expect(err).NotTo(HaveOccurred())
		Expect(portsOf(name)).To(ConsistOf("http=9090"))
		Expect(markOf(name)).To(Equal("true"))
	})

	It("gets the true of the module when a wrong mark is taken off between the check and the takeover", func() {
		const name = "mt-between-off"
		edited(name, noMark, kubectlEdit)
		markByHand(webWorkload(name, 80), "ture")
		requests.beforeTakeover = func(client.Object) {
			requests.beforeTakeover = nil
			changeBy("kubectl-annotate", webWorkload(name, 80),
				`[{"op":"remove","path":"/metadata/annotations/opmodel.dev~1keep"}]`)
		}

		_, err := applying{client: requests}.run(withMark(webWorkload(name, 9090), "true"))

		Expect(err).NotTo(HaveOccurred())
		Expect(portsOf(name)).To(ConsistOf("http=9090"))
		Expect(markOf(name)).To(Equal("true"))
	})

	DescribeTable("names a wrong value as it is after the apply, once",
		func(name, installed, byHand, rendered string, want ...string) {
			edited(name, installed, kubectlEdit)
			markByHand(webWorkload(name, 80), byHand)

			got, err := plan(false, withMark(webWorkload(name, 9090), rendered))
			Expect(err).NotTo(HaveOccurred())
			_, err = got.TakeBack(ctx, requests, requests)
			Expect(err).NotTo(HaveOccurred())

			values := make([]string, 0, len(got.InvalidMarks))
			for _, mark := range got.InvalidMarks {
				Expect(mark.Object.Name).To(Equal(name))
				if mark.InModule {
					mark.Value += inModule
				}
				values = append(values, mark.Value)
			}
			Expect(values).To(ConsistOf(want))
		},
		Entry("set by hand", "mt-wrong-hand", noMark, "ture", noMark, "ture"),
		Entry("set by hand over false", "mt-wrong-false", "false", "ture", "false", "ture"),
		Entry("in the module, under a mark set by hand", "mt-wrong-module", noMark, "true", "False", "False"+inModule),
		Entry("brought by the render", "mt-wrong-render", noMark, noMark, "ture", "ture"),
		Entry("taken away by the render that brought it", "mt-wrong-gone", "ture", noMark, noMark),
		Entry("an allowed one", "mt-right", noMark, "true", noMark),
	)

	for _, c := range []struct{ name, live, rendered string }{
		{"mt-other-live", "true", noMark},
		{"mt-other-render", noMark, "true"},
		{"mt-other-wrong", "ture", noMark},
	} {
		It("stays under force when another program holds the entry: "+c.name, func() {
			edited(c.name, noMark, otherProgram)
			markByHand(webWorkload(c.name, 80), c.live)
			before := liveWorkload(c.name)

			taken, err := applying{client: requests, force: true}.run(
				withMark(webWorkload(c.name, 9090), c.rendered), newUnstructuredConfigMap(c.name, nil))

			Expect(errors.As(err, new(*apply.RefusedError))).To(BeTrue(), "error: %v", err)
			Expect(errors.As(err, new(*apply.MarkedKeptError))).To(BeTrue(), "error: %v", err)
			Expect(err.Error()).To(ContainSubstring("it is marked with opmodel.dev/keep"))
			Expect(err.Error()).To(ContainSubstring("(some-ui holds " + containerPortField(8080)))
			Expect(taken).To(BeEmpty())
			Expect(requests.takeovers).To(BeEmpty())
			Expect(requests.writes).To(BeZero())
			after := liveWorkload(c.name)
			Expect(after.UID).To(Equal(before.UID))
			Expect(after.ResourceVersion).To(Equal(before.ResourceVersion))
			expectNoConfigMap(c.name)
		})
	}

	It("is refused under force, and nothing is taken over on another object", func() {
		const name, marked = "mt-beside", "mt-beside-marked"
		edited(name, noMark, kubectlEdit)
		edited(marked, noMark, otherProgram)
		markByHand(webWorkload(marked, 80), "true")
		before := liveWorkload(name)

		_, err := applying{client: requests, force: true}.run(webWorkload(name, 9090), webWorkload(marked, 9090))

		Expect(err).To(MatchError(ContainSubstring("Deployment default/" + name + ":")))
		Expect(err).To(MatchError(ContainSubstring("Deployment default/" + marked + ": it is marked with opmodel.dev/keep")))
		Expect(requests.takeovers).To(BeEmpty())
		Expect(requests.writes).To(BeZero())
		Expect(liveWorkload(name).ResourceVersion).To(Equal(before.ResourceVersion))
	})

	It("is drifted by its port, not by the mark set over the false of the render", func() {
		const name = "mt-drift"
		edited(name, "false", kubectlEdit)
		markByHand(webWorkload(name, 80), "true")
		rm := apply.NewResourceManager(k8sClient, "opm-controller")
		render := withMark(webWorkload(name, 9090), "false")

		result, err := apply.DetectDrift(ctx, rm, []*unstructured.Unstructured{render})
		Expect(err).NotTo(HaveOccurred())
		Expect(result.Names()).To(ConsistOf(And(HavePrefix("Deployment default/"+name+" ("),
			ContainSubstring("ontainerPort"), Not(ContainSubstring(keepMark)))))

		_, err = applying{client: k8sClient}.run(render)
		Expect(err).NotTo(HaveOccurred())
		result, err = apply.DetectDrift(ctx, rm, []*unstructured.Unstructured{render})
		Expect(err).NotTo(HaveOccurred())
		Expect(result.Names()).To(BeEmpty())
		Expect(markOf(name)).To(Equal("true"))
	})
})
