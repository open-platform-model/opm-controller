package reconcile_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/onsi/gomega/gbytes"

	appsv1 "k8s.io/api/apps/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	apimeta "k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/apimachinery/pkg/util/validation/field"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"
	logf "sigs.k8s.io/controller-runtime/pkg/log"
	"sigs.k8s.io/controller-runtime/pkg/log/zap"

	"github.com/open-platform-model/library/opm/kernel"

	releasesv1alpha1 "github.com/open-platform-model/opm-controller/api/v1alpha1"
	"github.com/open-platform-model/opm-controller/internal/apply"
	opmreconcile "github.com/open-platform-model/opm-controller/internal/reconcile"
	"github.com/open-platform-model/opm-controller/internal/render"
	"github.com/open-platform-model/opm-controller/internal/status"
)

const (
	revisionsModule = "opmodel.dev/test/module"
	secondVersion   = "v0.3.0"
	// hiddenValue is a value of the instance that may stand in its spec and in
	// its list, and nowhere else.
	hiddenValue = "do-not-show-this"
)

// listTap is a client that sees each write of status.revisions, whatever kind
// of request carries it.
type listTap struct {
	// writes is how many such requests were sent.
	writes int
	// refuse answers them in place of the API server. Nil answers none.
	refuse func() error
	// before runs once, right before the next one is sent.
	before func()
	// after runs after each request that wrote a status, of any kind.
	after func()
}

func (t *listTap) sees(holdsList bool, send func() error) error {
	if holdsList {
		t.writes++
		if before := t.before; before != nil {
			t.before = nil
			before()
		}
		if t.refuse != nil {
			if err := t.refuse(); err != nil {
				return err
			}
		}
	}
	err := send()
	if err == nil && t.after != nil {
		t.after()
	}
	return err
}

func (t *listTap) client() client.WithWatch {
	GinkgoHelper()
	inner, err := client.NewWithWatch(cfg, client.Options{Scheme: k8sClient.Scheme()})
	Expect(err).NotTo(HaveOccurred())
	return interceptor.NewClient(inner, interceptor.Funcs{
		SubResourcePatch: func(
			ctx context.Context, c client.Client, sub string, obj client.Object, p client.Patch,
			opts ...client.SubResourcePatchOption,
		) error {
			data, err := p.Data(obj)
			if err != nil {
				return err
			}
			return t.sees(bytes.Contains(data, []byte("revisions")), func() error {
				return c.SubResource(sub).Patch(ctx, obj, p, opts...)
			})
		},
		SubResourceUpdate: func(
			ctx context.Context, c client.Client, sub string, obj client.Object, opts ...client.SubResourceUpdateOption,
		) error {
			return t.sees(true, func() error { return c.SubResource(sub).Update(ctx, obj, opts...) })
		},
	})
}

// valuesRenderer renders what of returns for the version and the port of the
// values, and counts.
type valuesRenderer struct {
	of    func(version string, port int) ([]*kernel.Compiled, error)
	calls int
}

func (r *valuesRenderer) RenderModule(
	_ context.Context, _, _, _, version string, values *releasesv1alpha1.RawValues,
) (*render.RenderResult, error) {
	r.calls++
	var parsed struct {
		Port int `json:"port"`
	}
	if values != nil && len(values.Raw) > 0 {
		if err := json.Unmarshal(values.Raw, &parsed); err != nil {
			return nil, err
		}
	}
	objects, err := r.of(version, parsed.Port)
	if err != nil {
		return nil, err
	}
	result := rendered(objects...)
	result.ModuleVersion = version
	result.PlatformIdentity = undoPlatform
	result.SkewPolicy = releasesv1alpha1.SkewPolicyWarn
	return result, nil
}

// versionedApp is an instance of the controller, reconciled by hand.
type versionedApp struct {
	nn       types.NamespacedName
	params   *opmreconcile.ModuleInstanceParams
	renderer *valuesRenderer
	tap      *listTap
	rec      *actionRecorder
	logs     *gbytes.Buffer
}

// port is the values of a version that differs from the others in its port.
func port(n int) string { return fmt.Sprintf(`{"port":%d}`, n) }

// oneSetting renders a ConfigMap, which is healthy as soon as it is there.
func oneSetting(name string) func(string, int) ([]*kernel.Compiled, error) {
	return func(version string, port int) ([]*kernel.Compiled, error) {
		return []*kernel.Compiled{settings(name, version+":"+strconv.Itoa(port))}, nil
	}
}

// oneDeployment renders a Deployment, which is healthy when available says so,
// and not any more when its port changes.
func oneDeployment(name string) func(string, int) ([]*kernel.Compiled, error) {
	return func(_ string, port int) ([]*kernel.Compiled, error) {
		return []*kernel.Compiled{portedDeployment(name, port)}, nil
	}
}

// newVersionedApp creates an instance with version v0.1.0 and the values, and
// registers its finalizer. Empty values are none.
func newVersionedApp(
	name, values string, of func(string, int) ([]*kernel.Compiled, error),
	change ...func(*releasesv1alpha1.ModuleInstance),
) *versionedApp {
	GinkgoHelper()
	tap := &listTap{}
	c := tap.client()
	a := &versionedApp{
		nn:       types.NamespacedName{Name: name, Namespace: namespace},
		renderer: &valuesRenderer{of: of}, tap: tap, rec: &actionRecorder{}, logs: gbytes.NewBuffer(),
	}
	a.params = &opmreconcile.ModuleInstanceParams{
		Client: c, APIReader: c, RestConfig: cfg, ResourceManager: apply.NewResourceManager(c, "opm-controller"),
		EventRecorder: a.rec, Renderer: a.renderer,
		ControllerVersion: "v1.0.0-test", LibraryVersion: "v1.0.0-test.library",
	}
	mi := &releasesv1alpha1.ModuleInstance{
		ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: namespace, Finalizers: []string{opmreconcile.FinalizerName}},
		Spec: releasesv1alpha1.ModuleInstanceSpec{
			Module: releasesv1alpha1.ModuleReference{Path: revisionsModule, Version: "v0.1.0"},
			Prune:  new(true),
			Values: rawValues(values),
		},
	}
	for _, c := range change {
		c(mi)
	}
	Expect(k8sClient.Create(ctx, mi)).To(Succeed())
	DeferCleanup(func() {
		removeInstance(a.nn)
		removeConfigMaps(name)
		Expect(client.IgnoreNotFound(k8sClient.Delete(ctx, &appsv1.Deployment{ObjectMeta: named(name)},
			client.PropagationPolicy(metav1.DeletePropagationBackground)))).To(Succeed())
	})
	return a
}

func rawValues(raw string) *releasesv1alpha1.RawValues {
	if raw == "" {
		return nil
	}
	v := &releasesv1alpha1.RawValues{}
	v.Raw = []byte(raw)
	return v
}

// reconcile is one reconcile. Its log goes to a.logs.
func (a *versionedApp) reconcile() {
	GinkgoHelper()
	logged := logf.IntoContext(ctx, zap.New(zap.WriteTo(a.logs), zap.UseDevMode(true)))
	_, err := opmreconcile.ReconcileModuleInstance(logged, a.params, ctrl.Request{NamespacedName: a.nn})
	Expect(err).NotTo(HaveOccurred())
}

func (a *versionedApp) read() *releasesv1alpha1.ModuleInstance {
	GinkgoHelper()
	var mi releasesv1alpha1.ModuleInstance
	Expect(k8sClient.Get(ctx, a.nn, &mi)).To(Succeed())
	return &mi
}

func (a *versionedApp) list() []releasesv1alpha1.Revision {
	GinkgoHelper()
	return a.read().Status.Revisions
}

// change writes the record as a person does.
func (a *versionedApp) change(mutate func(*releasesv1alpha1.ModuleInstance)) {
	GinkgoHelper()
	mi := a.read()
	mutate(mi)
	Expect(k8sClient.Update(ctx, mi)).To(Succeed())
}

func (a *versionedApp) changeStatus(mutate func(*releasesv1alpha1.ModuleInstanceStatus)) {
	GinkgoHelper()
	mi := a.read()
	mutate(&mi.Status)
	Expect(k8sClient.Status().Update(ctx, mi)).To(Succeed())
}

func (a *versionedApp) setValues(values string) {
	GinkgoHelper()
	a.change(func(mi *releasesv1alpha1.ModuleInstance) { mi.Spec.Values = rawValues(values) })
}

// applyValues is another version: other values, and a reconcile.
func (a *versionedApp) applyValues(values string) {
	GinkgoHelper()
	a.setValues(values)
	a.reconcile()
	a.expectReady()
}

// expectReady asserts that the version in spec was applied and is reported.
func (a *versionedApp) expectReady() *metav1.Condition {
	GinkgoHelper()
	mi := a.read()
	ready := apimeta.FindStatusCondition(mi.Status.Conditions, status.ReadyCondition)
	Expect(ready).NotTo(BeNil())
	Expect(ready.Status).To(Equal(metav1.ConditionTrue), "reason=%s message=%s", ready.Reason, ready.Message)
	Expect(mi.Status.ObservedGeneration).To(Equal(mi.Generation))
	Expect(mi.Status.LastAppliedConfigDigest).To(Equal(status.ConfigDigest(mi.Spec.Values)))
	return ready
}

func (a *versionedApp) expectNotReady() {
	GinkgoHelper()
	Expect(apimeta.IsStatusConditionTrue(a.read().Status.Conditions, status.ReadyCondition)).To(BeFalse())
}

// inThePast moves every time of the list and of the last apply back by hours,
// so that a time which is written again shows.
func (a *versionedApp) inThePast() {
	GinkgoHelper()
	a.changeStatus(func(s *releasesv1alpha1.ModuleInstanceStatus) {
		back := func(t metav1.Time) metav1.Time { return metav1.NewTime(t.Add(-3 * time.Hour)) }
		if s.LastAppliedAt != nil {
			at := back(*s.LastAppliedAt)
			s.LastAppliedAt = &at
		}
		for i := range s.Revisions {
			s.Revisions[i].AppliedAt = back(s.Revisions[i].AppliedAt)
			if at := s.Revisions[i].HealthyAt; at != nil {
				moved := back(*at)
				s.Revisions[i].HealthyAt = &moved
			}
		}
	})
}

// expectNumbers asserts which entries the list has, the oldest first.
func (a *versionedApp) expectNumbers(want ...int64) []releasesv1alpha1.Revision {
	GinkgoHelper()
	list := a.list()
	Expect(numbersOf(list)).To(Equal(want), "the numbers in status.revisions")
	return list
}

func numbersOf(list []releasesv1alpha1.Revision) []int64 {
	if len(list) == 0 {
		return nil
	}
	out := make([]int64, 0, len(list))
	for i := range list {
		out = append(out, list[i].Revision)
	}
	return out
}

// exactly decodes JSON and keeps each digit of its numbers.
func exactly(values *releasesv1alpha1.RawValues) any {
	GinkgoHelper()
	if values == nil || len(values.Raw) == 0 {
		return nil
	}
	d := json.NewDecoder(bytes.NewReader(values.Raw))
	d.UseNumber()
	var v any
	Expect(d.Decode(&v)).To(Succeed())
	return v
}

// expectHealthy asserts that the entry was seen healthy between the two times.
func expectHealthy(entry releasesv1alpha1.Revision, from, to time.Time) {
	GinkgoHelper()
	Expect(entry.HealthyAt).NotTo(BeNil(), "healthyAt of revision %d", entry.Revision)
	expectBetween(entry.HealthyAt.Time, from, to)
}

func expectBetween(at, from, to time.Time) {
	GinkgoHelper()
	// The record holds whole seconds.
	Expect(at).To(And(BeTemporally(">=", from.Truncate(time.Second)), BeTemporally("<=", to)))
}

var _ = Describe("The versions of an instance that the controller looks after", func() {
	Describe("what is remembered", func() {
		It("notes two versions, each with its own values and the digest of its apply", func() {
			a := newVersionedApp("rev-two", port(80), oneSetting("rev-two"))
			start := time.Now()
			a.reconcile()
			a.expectReady()
			firstDigest := a.read().Status.LastAppliedRenderDigest
			list := a.expectNumbers(1)
			expectBetween(list[0].AppliedAt.Time, start, time.Now())
			expectHealthy(list[0], start, time.Now())

			a.inThePast()
			first := a.list()[0]
			second := time.Now()
			a.change(func(mi *releasesv1alpha1.ModuleInstance) {
				mi.Spec.Module.Version = secondVersion
				mi.Spec.Values = rawValues(port(8080))
			})
			a.reconcile()
			a.expectReady()

			list = a.expectNumbers(1, 2)
			Expect(list[0]).To(Equal(first), "the entry of the earlier version stays as it is")
			Expect(list[0].Module).To(Equal(releasesv1alpha1.ModuleReference{Path: revisionsModule, Version: "v0.1.0"}))
			Expect(list[0].Values.Raw).To(MatchJSON(port(80)))
			Expect(list[0].RenderDigest).To(Equal(firstDigest))
			Expect(list[0].Restore).To(Equal(releasesv1alpha1.RestoreExact))
			Expect(list[1].Module).To(Equal(releasesv1alpha1.ModuleReference{Path: revisionsModule, Version: secondVersion}))
			Expect(list[1].Values.Raw).To(MatchJSON(port(8080)))
			Expect(list[1].RenderDigest).To(And(Equal(a.read().Status.LastAppliedRenderDigest), Not(Equal(firstDigest))))
			Expect(list[1].Restore).To(Equal(releasesv1alpha1.RestoreExact))
			Expect(list[1].RestoredFrom).To(BeZero())
			expectBetween(list[1].AppliedAt.Time, second, time.Now())
			expectHealthy(list[1], second, time.Now())
		})

		It("has the version in the list before Ready reports it", func() {
			a := newVersionedApp("rev-order", port(80), oneSetting("rev-order"))
			var reported, late int
			a.tap.after = func() {
				mi := a.read()
				ready := apimeta.FindStatusCondition(mi.Status.Conditions, status.ReadyCondition)
				if ready == nil || ready.Status != metav1.ConditionTrue || ready.ObservedGeneration != mi.Generation {
					return
				}
				reported++
				n := len(mi.Status.Revisions)
				if n == 0 || string(mi.Status.Revisions[n-1].Values.Raw) != string(mi.Spec.Values.Raw) {
					late++
				}
			}
			a.reconcile()
			a.applyValues(port(8080))

			Expect(reported).To(BeNumerically(">=", 2), "each version was reported")
			Expect(late).To(BeZero(), "Ready was written for a version that the list did not have")
			a.expectNumbers(1, 2)
		})

		It("does not write the list again when nothing changed", func() {
			createUndoPlatform()
			a := newVersionedApp("rev-same", port(80), oneSetting("rev-same"))
			a.reconcile()
			a.inThePast()
			before := a.expectNumbers(1)
			a.tap.writes = 0

			By("rendering")
			a.reconcile()
			a.reconcile()
			a.expectReady()
			Expect(a.list()).To(Equal(before))

			By("skipping the render")
			a.params.DriftRenderInterval = 30 * time.Minute
			a.reconcile()
			renders := a.renderer.calls
			a.reconcile()
			Expect(a.renderer.calls).To(Equal(renders), "the render was skipped")
			Expect(a.list()).To(Equal(before))
			Expect(a.tap.writes).To(BeZero(), "requests that write the list")
		})

		DescribeTable("keeps the values as they are, and adds one entry only",
			func(name, values string) {
				createUndoPlatform()
				a := newVersionedApp(name, values, oneSetting(name))
				for range 3 {
					a.reconcile()
				}
				a.params.DriftRenderInterval = 30 * time.Minute
				a.reconcile()
				a.reconcile()
				a.expectReady()

				list := a.expectNumbers(1)
				spec := a.read().Spec.Values
				if values == "" {
					Expect(exactly(list[0].Values)).To(Or(BeNil(), BeEmpty()))
					return
				}
				Expect(exactly(spec)).To(Equal(exactly(rawValues(values))), "what the API server keeps of spec.values")
				Expect(exactly(list[0].Values)).To(Equal(exactly(spec)))
			},
			Entry("with null", "rev-null", `{"port":80,"nothing":null,"deep":{"nothing":null,"list":[null,{"a":null}]}}`),
			Entry("with an empty object", "rev-empty", `{"port":80,"empty":{},"list":[]}`),
			Entry("with a large whole number", "rev-number", `{"port":80,"big":9007199254740993}`),
			Entry("with values that are an empty object", "rev-nothing", `{}`),
			Entry("without values", "rev-absent", ""),
		)

		It("does not note a version that cannot be built", func() {
			const name = "rev-unbuilt"
			a := newVersionedApp(name, port(80), func(version string, port int) ([]*kernel.Compiled, error) {
				if port == 1 {
					return nil, errors.New("no resources rendered")
				}
				return oneSetting(name)(version, port)
			})
			a.reconcile()
			a.inThePast()
			before := a.expectNumbers(1)

			a.setValues(port(1))
			a.reconcile()
			a.expectNotReady()
			Expect(a.list()).To(Equal(before))

			By("the repaired version is the next one")
			a.applyValues(port(81))
			list := a.expectNumbers(1, 2)
			Expect(list[1].Values.Raw).To(MatchJSON(port(81)))
		})

		It("does not note a version of which the cluster refuses an object", func() {
			const name = "rev-refused"
			a := newVersionedApp(name, port(80), func(version string, port int) ([]*kernel.Compiled, error) {
				objects, err := oneSetting(name)(version, port)
				if port == 1 {
					objects = append(objects, ownedObject("v1", "ConfigMap", name+"-b", `data: "no key": "x"`))
				}
				return objects, err
			})
			a.reconcile()
			a.inThePast()
			before := a.expectNumbers(1)

			a.setValues(port(1))
			a.reconcile()
			a.expectNotReady()
			Expect(a.list()).To(Equal(before))

			By("the version before it, written again by hand, is the newest entry already")
			a.applyValues(port(80))
			a.expectNumbers(1)
		})

		It("does not note the first version when it was never applied", func() {
			fails := true
			const name = "rev-first-fails"
			a := newVersionedApp(name, port(80), func(version string, port int) ([]*kernel.Compiled, error) {
				if fails {
					return nil, errors.New("no resources rendered")
				}
				return oneSetting(name)(version, port)
			})
			a.reconcile()
			Expect(a.list()).To(BeEmpty())
			fails = false
			a.reconcile()
			a.expectNumbers(1)
		})

		It("only renews the digest when the catalog alone changed", func() {
			const name = "rev-catalog"
			catalog := "one"
			a := newVersionedApp(name, port(80), func(string, int) ([]*kernel.Compiled, error) {
				return []*kernel.Compiled{settings(name, catalog)}, nil
			})
			a.reconcile()
			a.inThePast()
			before := a.expectNumbers(1)[0]

			catalog = "two"
			a.reconcile()
			a.expectReady()

			after := a.expectNumbers(1)[0]
			Expect(after.RenderDigest).To(And(Equal(a.read().Status.LastAppliedRenderDigest), Not(Equal(before.RenderDigest))))
			after.RenderDigest = before.RenderDigest
			Expect(after).To(Equal(before), "nothing but the digest changed")
		})

		DescribeTable("notes what runs at the first look after an update of the controller",
			func(name string, skips bool) {
				createUndoPlatform()
				a := newVersionedApp(name, port(80), oneSetting(name))
				if skips {
					a.params.DriftRenderInterval = 30 * time.Minute
				}
				a.reconcile()
				By("the record as a controller leaves it that does not know the list")
				a.inThePast()
				a.changeStatus(func(s *releasesv1alpha1.ModuleInstanceStatus) { s.Revisions = nil })
				applied := a.read().Status.LastAppliedAt
				renders, start := a.renderer.calls, time.Now()

				a.reconcile()

				if skips {
					Expect(a.renderer.calls).To(Equal(renders), "the render was skipped")
				}
				entry := a.expectNumbers(1)[0]
				Expect(entry.AppliedAt.Time).To(BeTemporally("==", applied.Time), "the time of the last apply")
				Expect(a.read().Status.LastAppliedAt).To(Equal(applied), "nothing was applied")
				Expect(entry.Values.Raw).To(MatchJSON(port(80)))
				Expect(entry.Module.Version).To(Equal("v0.1.0"))
				Expect(entry.RenderDigest).To(Equal(a.read().Status.LastAppliedRenderDigest))
				Expect(entry.Restore).To(Equal(releasesv1alpha1.RestoreExact))
				expectHealthy(entry, start, time.Now())
			},
			Entry("in a reconcile that renders", "rev-update", false),
			Entry("in a reconcile that skips its render", "rev-update-skip", true),
		)

		It("goes on with the list of the CLI", func() {
			const name = "rev-from-cli"
			a := newVersionedApp(name, port(80), oneSetting(name), func(mi *releasesv1alpha1.ModuleInstance) {
				mi.Spec.Owner = releasesv1alpha1.OwnerCLI
				mi.Spec.Module.Version = secondVersion
			})
			long := metav1.NewTime(time.Date(2026, time.December, 14, 16, 40, 2, 0, time.UTC))
			healthy := metav1.NewTime(long.Add(time.Minute))
			written := []releasesv1alpha1.Revision{
				{
					Revision: 4, Module: releasesv1alpha1.ModuleReference{Path: revisionsModule, Version: "v0.1.0"},
					Values: rawValues(port(80)), AppliedAt: long, HealthyAt: &healthy, RenderDigest: "sha256:four", RestoredFrom: 2,
					Catalogs:      []releasesv1alpha1.CatalogReference{{Path: "example.com/catalogs/web@v4", Version: "v4.11.0"}},
					Restore:       releasesv1alpha1.RestorePackageFields,
					PackageFields: []string{"Deployment/shop .spec.replicas"},
				},
				{
					Revision: 5, Module: releasesv1alpha1.ModuleReference{Path: revisionsModule, Version: secondVersion},
					Values: rawValues(port(80)), AppliedAt: long, HealthyAt: &healthy, RenderDigest: "sha256:five",
					Restore: releasesv1alpha1.RestoreExact,
				},
			}
			a.changeStatus(func(s *releasesv1alpha1.ModuleInstanceStatus) { s.Revisions = written })
			written = a.list()

			a.change(func(mi *releasesv1alpha1.ModuleInstance) { mi.Spec.Owner = "" })
			a.reconcile()
			a.expectReady()
			list := a.expectNumbers(4, 5)
			Expect(list[0]).To(Equal(written[0]))
			Expect(list[1].AppliedAt).To(Equal(written[1].AppliedAt))
			Expect(list[1].HealthyAt).To(Equal(written[1].HealthyAt))
			Expect(list[1].RenderDigest).To(Equal(a.read().Status.LastAppliedRenderDigest))

			a.applyValues(port(81))
			list = a.expectNumbers(4, 5, 6)
			Expect(list[0]).To(Equal(written[0]))
			Expect(list[2].Values.Raw).To(MatchJSON(port(81)))
		})

		It("writes nothing into the list while the CLI looks after the instance", func() {
			a := newVersionedApp("rev-to-cli", port(80), oneSetting("rev-to-cli"))
			a.reconcile()
			a.inThePast()
			before := a.expectNumbers(1)
			a.tap.writes = 0

			a.change(func(mi *releasesv1alpha1.ModuleInstance) { mi.Spec.Owner = releasesv1alpha1.OwnerCLI })
			a.reconcile()
			By("another version of the CLI, and a limit that is for the CLI to keep")
			a.change(func(mi *releasesv1alpha1.ModuleInstance) {
				mi.Spec.Values = rawValues(port(81))
				mi.Spec.RevisionHistoryLimit = new(int32(0))
			})
			a.reconcile()

			Expect(a.list()).To(Equal(before))
			Expect(a.tap.writes).To(BeZero(), "requests that write the list")
		})
	})

	Describe("when a version was healthy", func() {
		DescribeTable("notes the first time it sees the version healthy, and keeps it",
			func(name string, skips bool) {
				createUndoPlatform()
				a := newVersionedApp(name, port(80), oneDeployment(name))
				if skips {
					a.params.DriftRenderInterval = 30 * time.Minute
				}
				a.reconcile()
				a.expectReady()
				Expect(a.expectNumbers(1)[0].HealthyAt).To(BeNil(), "it is not healthy yet")
				a.reconcile()
				Expect(a.expectNumbers(1)[0].HealthyAt).To(BeNil(), "it is not healthy yet")

				available(name)
				renders, start := a.renderer.calls, time.Now()
				a.reconcile()
				expectHealthy(a.expectNumbers(1)[0], start, time.Now())

				a.inThePast()
				seen := a.list()[0].HealthyAt
				crashed(name)
				a.reconcile()
				Expect(apimeta.IsStatusConditionFalse(a.read().Status.Conditions, status.HealthyCondition)).To(BeTrue())
				Expect(a.expectNumbers(1)[0].HealthyAt).To(Equal(seen), "the app is down now")
				available(name)
				a.reconcile()
				Expect(a.expectNumbers(1)[0].HealthyAt).To(Equal(seen), "the app is healthy again")
				if skips {
					Expect(a.renderer.calls).To(Equal(renders), "no render since the app became healthy")
				}
			},
			Entry("in reconciles that render", "rev-later", false),
			Entry("in reconciles that skip their render", "rev-later-skip", true),
		)

		It("notes it for an app whose edits are put back (manager-driven)", func() {
			const name = "rev-later-undo"
			s := undoInstance(name, releasesv1alpha1.DriftCorrectionUndo, "", always(threePods(name)),
				&appsv1.Deployment{ObjectMeta: named(name)})
			Expect(numbersOf(s.instance(Default).Status.Revisions)).To(Equal([]int64{1}))
			Expect(s.instance(Default).Status.Revisions[0].HealthyAt).To(BeNil())

			s.rolledOut(name)

			Eventually(func(g Gomega) {
				list := s.instance(g).Status.Revisions
				g.Expect(numbersOf(list)).To(Equal([]int64{1}))
				g.Expect(list[0].HealthyAt).NotTo(BeNil())
			}, time.Minute, undoPoll).Should(Succeed())
		})

		It("notes no time for a version that never becomes healthy", func() {
			const name = "rev-never"
			a := newVersionedApp(name, port(80), oneDeployment(name))
			a.reconcile()
			available(name)
			a.reconcile()
			Expect(a.expectNumbers(1)[0].HealthyAt).NotTo(BeNil())

			By("an image that does not exist: the new pods do not start")
			a.applyValues(port(81))
			a.reconcile()
			stuck(name)
			a.reconcile()

			list := a.expectNumbers(1, 2)
			Expect(list[0].HealthyAt).NotTo(BeNil())
			Expect(list[1].HealthyAt).To(BeNil())
		})

		It("does not take the health of the earlier version for the new one", func() {
			const name = "rev-not-applied"
			unbuilt := 0
			a := newVersionedApp(name, port(80), func(version string, port int) ([]*kernel.Compiled, error) {
				if port == unbuilt {
					return nil, errors.New("no resources rendered")
				}
				return oneDeployment(name)(version, port)
			})
			a.reconcile()
			available(name)
			a.reconcile()
			a.expectNumbers(1)

			By("the new version is in the list, because the CLI began to apply it and was interrupted")
			a.changeStatus(func(s *releasesv1alpha1.ModuleInstanceStatus) {
				s.Revisions = append(s.Revisions, releasesv1alpha1.Revision{
					Revision: 2, Module: s.Revisions[0].Module, Values: rawValues(port(81)),
					AppliedAt: metav1.Now(), RenderDigest: "sha256:new", Restore: releasesv1alpha1.RestoreExact,
				})
			})
			before := a.list()
			unbuilt = 81
			a.setValues(port(81))
			a.reconcile()
			a.reconcile()
			a.expectNotReady()
			Expect(apimeta.IsStatusConditionTrue(a.read().Status.Conditions, status.HealthyCondition)).
				To(BeTrue(), "the earlier version goes on")
			Expect(a.list()).To(Equal(before))
		})
	})

	Describe("a way back", func() {
		// restore writes an earlier version as the command does.
		restore := func(a *versionedApp, entry releasesv1alpha1.Revision, from *string) {
			GinkgoHelper()
			a.change(func(mi *releasesv1alpha1.ModuleInstance) {
				mi.Spec.Module, mi.Spec.Values = entry.Module, entry.Values
				if from != nil {
					mi.Annotations = map[string]string{releasesv1alpha1.AnnotationRestoredFrom: *from}
				}
			})
			a.reconcile()
			a.expectReady()
		}
		twoVersions := func(name string) *versionedApp {
			GinkgoHelper()
			a := newVersionedApp(name, port(80), oneSetting(name))
			a.reconcile()
			a.change(func(mi *releasesv1alpha1.ModuleInstance) {
				mi.Spec.Module.Version = secondVersion
				mi.Spec.Values = rawValues(port(81))
			})
			a.reconcile()
			a.expectReady()
			a.expectNumbers(1, 2)
			return a
		}

		It("is noted with the number of the version that came back, and not for the version after it", func() {
			a := twoVersions("rev-back")

			restore(a, a.list()[0], new("1"))
			list := a.expectNumbers(1, 2, 3)
			Expect(list[2].RestoredFrom).To(Equal(int64(1)))
			Expect(list[2].Module.Version).To(Equal("v0.1.0"))
			Expect(list[2].Values.Raw).To(MatchJSON(port(80)))
			Expect(list[2].RenderDigest).To(Equal(list[0].RenderDigest))
			Expect(list[2].HealthyAt).NotTo(BeNil())
			a.reconcile()
			Expect(a.list()).To(Equal(list), "a later reconcile changes nothing")

			By("the annotation is left over")
			a.applyValues(port(82))
			list = a.expectNumbers(1, 2, 3, 4)
			Expect(list[2].RestoredFrom).To(Equal(int64(1)))
			Expect(list[3].RestoredFrom).To(BeZero())
			Expect(a.read().Annotations).To(HaveKeyWithValue(releasesv1alpha1.AnnotationRestoredFrom, "1"),
				"the annotation is the command's to remove")
		})

		DescribeTable("is not noted for the version of entry 1 that somebody wrote by hand",
			func(name string, annotation *string) {
				a := twoVersions(name)
				restore(a, a.list()[0], annotation)
				list := a.expectNumbers(1, 2, 3)
				Expect(list[2].Values.Raw).To(MatchJSON(port(80)))
				Expect(list[2].RestoredFrom).To(BeZero())
			},
			Entry("without the annotation", "rev-hand", nil),
			Entry("with a number that is not in the list", "rev-hand-unknown", new("7")),
			Entry("with the number of another version", "rev-hand-other", new("2")),
			Entry("with the number of the new entry itself", "rev-hand-self", new("3")),
			Entry("with a word", "rev-hand-word", new("one")),
			Entry("with nothing in it", "rev-hand-empty", new("")),
			Entry("with a negative number", "rev-hand-negative", new("-1")),
			Entry("with a number that is too large", "rev-hand-large", new("99999999999999999999")),
		)

		It("is not noted when the annotation comes without another version", func() {
			a := twoVersions("rev-annotation-only")
			before := a.list()
			a.change(func(mi *releasesv1alpha1.ModuleInstance) {
				mi.Annotations = map[string]string{releasesv1alpha1.AnnotationRestoredFrom: "2"}
			})
			a.reconcile()
			Expect(a.list()).To(Equal(before))
		})
	})

	Describe("the limit", func() {
		limit := func(n int32) func(*releasesv1alpha1.ModuleInstance) {
			return func(mi *releasesv1alpha1.ModuleInstance) { mi.Spec.RevisionHistoryLimit = &n }
		}

		It("keeps the last two with a limit of 2", func() {
			a := newVersionedApp("rev-limit", port(1), oneSetting("rev-limit"), limit(2))
			a.reconcile()
			for n := 2; n <= 4; n++ {
				a.applyValues(port(n))
			}
			list := a.expectNumbers(3, 4)
			Expect(list[0].Values.Raw).To(MatchJSON(port(3)))
			Expect(list[1].Values.Raw).To(MatchJSON(port(4)))
		})

		It("keeps the last ten without one", func() {
			a := newVersionedApp("rev-limit-default", port(1), oneSetting("rev-limit-default"))
			a.reconcile()
			for n := 2; n <= 12; n++ {
				a.applyValues(port(n))
			}
			a.expectNumbers(3, 4, 5, 6, 7, 8, 9, 10, 11, 12)
		})

		// expectNoList asserts that the record does not have the field at all.
		expectNoList := func(a *versionedApp) {
			GinkgoHelper()
			raw := &unstructured.Unstructured{}
			raw.SetGroupVersionKind(releasesv1alpha1.GroupVersion.WithKind(instanceKind))
			Expect(k8sClient.Get(ctx, a.nn, raw)).To(Succeed())
			_, there, err := unstructured.NestedFieldNoCopy(raw.Object, "status", "revisions")
			Expect(err).NotTo(HaveOccurred())
			Expect(there).To(BeFalse(), "status.revisions is there")
		}

		It("removes the list with 0, and applies nothing for that", func() {
			a := newVersionedApp("rev-off", port(80), oneSetting("rev-off"))
			a.reconcile()
			a.applyValues(port(81))
			a.expectNumbers(1, 2)
			a.inThePast()
			applied := a.read().Status.LastAppliedAt
			object := liveConfigMapNamed("rev-off").ResourceVersion
			a.rec.events = nil

			a.change(limit(0))
			a.reconcile()

			expectNoList(a)
			a.expectReady()
			Expect(a.read().Status.LastAppliedAt).To(Equal(applied))
			Expect(liveConfigMapNamed("rev-off").ResourceVersion).To(Equal(object))
			Expect(a.rec.withReason(status.AppliedReason)).To(BeEmpty())

			By("nothing is remembered from then on, and nothing is written for it")
			a.tap.writes = 0
			a.reconcile()
			a.applyValues(port(82))
			expectNoList(a)
			Expect(a.tap.writes).To(BeZero(), "requests that write the list")
		})

		It("removes the list with 0 also while the version in spec cannot be built", func() {
			const name = "rev-off-unbuilt"
			a := newVersionedApp(name, port(80), func(version string, port int) ([]*kernel.Compiled, error) {
				if port == 1 {
					return nil, errors.New("no resources rendered")
				}
				return oneSetting(name)(version, port)
			})
			a.reconcile()
			a.expectNumbers(1)
			a.change(func(mi *releasesv1alpha1.ModuleInstance) {
				mi.Spec.Values = rawValues(port(1))
				limit(0)(mi)
			})
			a.reconcile()
			a.expectNotReady()
			expectNoList(a)
		})
	})

	Describe("what the list leaves alone", func() {
		secretValues := func(n int) string { return fmt.Sprintf(`{"port":%d,"password":%q}`, n, hiddenValue) }
		reasons := func(a *versionedApp) []string {
			out := make([]string, 0, len(a.rec.events))
			for _, e := range a.rec.events {
				out = append(out, e.reason)
			}
			return out
		}
		// expectHidden asserts that the value stands in no place where somebody
		// who may not read the values can see it.
		expectHidden := func(a *versionedApp) {
			GinkgoHelper()
			st := a.read().Status
			st.Revisions = nil
			written, err := json.Marshal(st)
			Expect(err).NotTo(HaveOccurred())
			Expect(string(written)).NotTo(ContainSubstring(hiddenValue), "the status beside the list")
			for _, e := range a.rec.events {
				Expect(e.note).NotTo(ContainSubstring(hiddenValue), "the event %s", e.reason)
			}
			Expect(string(a.logs.Contents())).NotTo(ContainSubstring(hiddenValue), "the log")
		}
		// quoting is an answer that quotes a value, as the API server does.
		quoting := func() error {
			return apierrors.NewInvalid(schema.GroupKind{Group: releasesv1alpha1.GroupVersion.Group, Kind: instanceKind},
				"shop", field.ErrorList{field.Invalid(field.NewPath("status", "revisions"), hiddenValue, "the policy says no")})
		}

		DescribeTable("applies and reports a version as before when the list cannot be written",
			func(name string, answer func(tries int) error, logged string) {
				a := newVersionedApp(name, secretValues(80), oneSetting(name))
				a.reconcile()
				before, counters := a.expectReady(), a.read().Status.FailureCounters
				a.expectNumbers(1)
				expectHidden(a)
				usual := reasons(a)
				a.rec.events = nil

				a.tap.writes = 0
				a.tap.refuse = func() error { return answer(a.tap.writes) }
				a.setValues(secretValues(81))
				a.reconcile()

				ready := a.expectReady()
				Expect(ready.Reason).To(Equal(before.Reason))
				Expect(ready.Message).To(Equal(before.Message))
				mi := a.read()
				Expect(mi.Status.FailureCounters).To(Equal(counters))
				Expect(mi.Status.NextRetryAt).To(BeNil())
				Expect(mi.Status.History).To(HaveLen(2))
				Expect(mi.Status.History[0].Phase).To(Equal(mi.Status.History[1].Phase))
				Expect(mi.Status.History[0].Message).To(Equal(mi.Status.History[1].Message))
				Expect(liveConfigMapNamed(name).Data).To(HaveKeyWithValue("one", "v0.1.0:81"))
				Expect(reasons(a)).To(Equal(usual), "the events")
				Expect(a.tap.writes).To(BeNumerically(">", 0), "the controller tried to write the list")
				Expect(a.tap.writes).To(BeNumerically("<", 50), "it gives up")
				Expect(string(a.logs.Contents())).To(ContainSubstring(logged), "the reason is in the log")
				expectHidden(a)
				a.expectNumbers(1)

				By("the next reconcile notes it")
				a.tap.refuse = nil
				a.reconcile()
				list := a.expectNumbers(1, 2)
				Expect(list[1].Values.Raw).To(MatchJSON(secretValues(81)))
				Expect(list[1].RenderDigest).To(Equal(mi.Status.LastAppliedRenderDigest))
				Expect(list[1].AppliedAt.Time).To(BeTemporally("==", mi.Status.LastAppliedAt.Time))
				expectHidden(a)
			},
			Entry("because the API server refuses it", "rev-refuse",
				func(int) error { return quoting() }, string(metav1.StatusReasonInvalid)),
			Entry("because somebody else always writes first", "rev-conflict",
				func(tries int) error {
					if tries >= 50 {
						// Ends a controller that never gives up.
						return quoting()
					}
					return apierrors.NewConflict(schema.GroupResource{Group: releasesv1alpha1.GroupVersion.Group,
						Resource: "moduleinstances"}, "shop", errors.New("the object has been modified"))
				}, string(metav1.StatusReasonConflict)),
		)

		It("keeps an entry that somebody else added meanwhile", func() {
			a := newVersionedApp("rev-race-list", port(80), oneSetting("rev-race-list"))
			a.reconcile()
			a.expectNumbers(1)

			a.tap.before = func() {
				a.changeStatus(func(s *releasesv1alpha1.ModuleInstanceStatus) {
					other := *s.Revisions[0].DeepCopy()
					other.Revision, other.Module.Version, other.RenderDigest = 2, "v0.1.5", "sha256:other"
					s.Revisions = append(s.Revisions, other)
				})
			}
			a.applyValues(port(81))

			list := a.expectNumbers(1, 2, 3)
			Expect(list[1].Module.Version).To(Equal("v0.1.5"))
			Expect(list[2].Values.Raw).To(MatchJSON(port(81)))
			Expect(list[2].RenderDigest).To(Equal(a.read().Status.LastAppliedRenderDigest))
		})

		It("does not note a version that somebody wrote while the one before it was applied", func() {
			a := newVersionedApp("rev-race-spec", port(80), oneSetting("rev-race-spec"))
			a.reconcile()
			a.expectNumbers(1)

			a.tap.before = func() { a.setValues(port(82)) }
			a.setValues(port(81))
			a.reconcile()

			mi := a.read()
			Expect(mi.Spec.Values.Raw).To(MatchJSON(port(82)))
			Expect(mi.Status.ObservedGeneration).To(BeNumerically("<", mi.Generation), "the new spec was not looked at yet")
			Expect(mi.Status.LastAppliedConfigDigest).To(Equal(status.ConfigDigest(rawValues(port(81)))))
			for _, entry := range mi.Status.Revisions {
				Expect(entry.Values.Raw).NotTo(MatchJSON(port(82)), "it was not applied")
			}

			a.reconcile()
			a.expectReady()
			list := a.list()
			newest := list[len(list)-1]
			Expect(newest.Values.Raw).To(MatchJSON(port(82)))
			Expect(newest.RenderDigest).To(Equal(a.read().Status.LastAppliedRenderDigest))
		})

		It("applies as before under a definition without the list, and notes the version once it has one", func() {
			usual := newVersionedApp("rev-definition", port(80), oneSetting("rev-definition"))
			usual.reconcile()
			want := usual.expectReady()
			usual.expectNumbers(1)
			removeInstance(usual.nn)
			removeConfigMaps(usual.nn.Name)

			withList := removeListFromDefinition()
			a := newVersionedApp("rev-no-definition", port(80), oneSetting("rev-no-definition"))
			a.reconcile()
			ready := a.expectReady()
			Expect(ready.Reason).To(Equal(want.Reason))
			Expect(ready.Message).To(Equal(want.Message))
			Expect(reasons(a)).To(Equal(reasons(usual)), "the events")
			Expect(a.list()).To(BeEmpty())
			a.applyValues(port(81))
			a.reconcile()
			a.expectReady()

			withList()
			a.reconcile()
			Expect(a.expectNumbers(1)[0].Values.Raw).To(MatchJSON(port(81)))
		})
	})
})

// removeListFromDefinition installs the definition of ModuleInstance without
// status.revisions, as an older release has it, and returns what installs the
// one of the tree again.
func removeListFromDefinition() (restore func()) {
	GinkgoHelper()
	probe := &releasesv1alpha1.ModuleInstance{
		ObjectMeta: metav1.ObjectMeta{Name: "rev-definition-probe", Namespace: namespace},
		Spec: releasesv1alpha1.ModuleInstanceSpec{
			Owner:  releasesv1alpha1.OwnerCLI,
			Module: releasesv1alpha1.ModuleReference{Path: revisionsModule, Version: "v0.1.0"},
		},
	}
	Expect(k8sClient.Create(ctx, probe)).To(Succeed())
	DeferCleanup(func() { removeInstance(client.ObjectKeyFromObject(probe)) })
	path := []string{"schema", "openAPIV3Schema", "properties", "status", "properties", "revisions"}

	name := types.NamespacedName{Name: "moduleinstances." + releasesv1alpha1.GroupVersion.Group}

	// install writes the field, or removes it, and waits until the API server
	// serves the definition.
	install := func(schemaOfList any) (before any) {
		GinkgoHelper()
		Eventually(func(g Gomega) {
			crd := &unstructured.Unstructured{}
			crd.SetGroupVersionKind(schema.GroupVersionKind{
				Group: "apiextensions.k8s.io", Version: "v1", Kind: "CustomResourceDefinition"})
			g.Expect(k8sClient.Get(ctx, name, crd)).To(Succeed())
			versions, _, err := unstructured.NestedSlice(crd.Object, "spec", "versions")
			g.Expect(err).NotTo(HaveOccurred())
			g.Expect(versions).To(HaveLen(1))
			version := versions[0].(map[string]any)
			before, _, err = unstructured.NestedFieldCopy(version, path...)
			g.Expect(err).NotTo(HaveOccurred())
			if schemaOfList == nil {
				unstructured.RemoveNestedField(version, path...)
			} else {
				g.Expect(unstructured.SetNestedField(version, schemaOfList, path...)).To(Succeed())
			}
			g.Expect(unstructured.SetNestedSlice(crd.Object, versions, "spec", "versions")).To(Succeed())
			g.Expect(k8sClient.Update(ctx, crd)).To(Succeed())
		}, time.Minute, undoPoll).Should(Succeed())
		Eventually(func(g Gomega) {
			g.Expect(k8sClient.Get(ctx, client.ObjectKeyFromObject(probe), probe)).To(Succeed())
			probe.Status.Revisions = []releasesv1alpha1.Revision{{
				Revision: 1, Module: probe.Spec.Module, AppliedAt: metav1.Now(), RenderDigest: "sha256:probe",
			}}
			g.Expect(k8sClient.Status().Update(ctx, probe)).To(Succeed())
			g.Expect(k8sClient.Get(ctx, client.ObjectKeyFromObject(probe), probe)).To(Succeed())
			g.Expect(probe.Status.Revisions).To(HaveLen(map[bool]int{true: 0, false: 1}[schemaOfList == nil]))
		}, time.Minute, undoPoll).Should(Succeed())
		return before
	}

	list := install(nil)
	Expect(list).NotTo(BeNil(), "the definition of the tree has the list")
	installed := false
	restore = func() {
		GinkgoHelper()
		if !installed {
			install(list)
			installed = true
		}
	}
	DeferCleanup(restore)
	return restore
}
