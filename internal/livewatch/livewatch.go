package livewatch

import (
	"cmp"
	"context"
	"encoding/json"
	"hash/fnv"
	"maps"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/apimachinery/pkg/watch"
	"k8s.io/client-go/metadata"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/tools/cache"
	logf "sigs.k8s.io/controller-runtime/pkg/log"

	"github.com/open-platform-model/library/opm/k8s/labels"
)

// firstListWait is the longest that Watch waits for the first lists.
const firstListWait = 3 * time.Second

// App names the instance whose objects are watched.
type App = types.NamespacedName

// Object names one object of an app.
type Object struct {
	Kind            schema.GroupKind
	Namespace, Name string
}

// ObjectOf is the name of obj.
func ObjectOf(obj *unstructured.Unstructured) Object {
	return Object{obj.GroupVersionKind().GroupKind(), obj.GetNamespace(), obj.GetName()}
}

// Identity is who watches, and what narrows the watches to one app.
type Identity struct {
	// ServiceAccount is the one that Config acts as, empty for the controller.
	ServiceAccount string
	Config         *rest.Config
	// Instance is the value of the label that carries the instance identity.
	Instance string
}

func (i Identity) same(other Identity) bool {
	return i.ServiceAccount == other.ServiceAccount && i.Instance == other.Instance
}

// Watcher watches the objects of apps. Each app has one watch for each kind
// and namespace of its objects, which receives metadata only. A nil Watcher
// watches nothing.
type Watcher struct {
	mapper meta.RESTMapper

	mu   sync.Mutex
	apps map[App]*app
	wake func(App)
	// closed says that the process ends: no watch is opened any more.
	closed bool
}

type app struct {
	identity Identity
	client   metadata.Interface
	watches  map[place]*openWatch
	// edited says of each edited object whether the fields that it names to be
	// left alone changed.
	edited map[Object]bool
	// hushed are the objects whose edits are remembered and wake nobody, except
	// one of the named fields.
	hushed map[Object]struct{}
	// completed are the Jobs that had completed when they were last seen, also
	// those that are gone since.
	completed map[Object]bool
	// news says that a watch was refused or opened again since Unwatched, and
	// reopened that one was opened since Reopened.
	news, reopened bool
	// quiet says that an edit is remembered and wakes nobody. An app is quiet
	// until Arm.
	quiet bool
}

// place is what one watch covers.
type place struct {
	resource  schema.GroupVersionResource
	kind      schema.GroupKind
	namespace string
}

type openWatch struct {
	stop context.CancelFunc
	// listed is closed when the watch is open for the first time, or failed.
	listed chan struct{}
	// refused says that the API server forbade the last list or watch.
	refused bool
}

// Place is a resource in a namespace, or in the cluster.
type Place struct {
	Resource  schema.GroupResource
	Namespace string
}

// New returns a Watcher without watches.
func New(mapper meta.RESTMapper) *Watcher {
	return &Watcher{mapper: mapper, apps: map[App]*app{}}
}

// OnEdit sets what is called when an object of an app was edited or deleted.
// It must not block.
func (w *Watcher) OnEdit(wake func(App)) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.wake = wake
}

// Start waits until ctx ends and closes every watch.
func (w *Watcher) Start(ctx context.Context) error {
	<-ctx.Done()
	w.mu.Lock()
	defer w.mu.Unlock()
	w.closed = true
	for _, a := range w.apps {
		a.stop()
	}
	clear(w.apps)
	return nil
}

// Watch makes the watches of name those that objects need: it opens the ones
// that are missing and closes the others. It returns when the new ones have
// listed once, so an edit that a later read does not see is reported. It gives
// that up after firstListWait: a watch that is refused goes on trying and
// holds nobody.
func (w *Watcher) Watch(ctx context.Context, name App, as Identity, objects []*unstructured.Unstructured) error {
	if w == nil {
		return nil
	}
	opened, err := w.open(ctx, name, as, objects)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, firstListWait)
	defer cancel()
	for _, o := range opened {
		select {
		case <-o.listed:
		case <-ctx.Done():
			return nil
		}
	}
	return nil
}

func (w *Watcher) open(ctx context.Context, name App, as Identity, objects []*unstructured.Unstructured) ([]*openWatch, error) {
	places := w.placesOf(ctx, objects)
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.closed {
		return nil, nil
	}
	a := w.apps[name]
	if a == nil || !a.identity.same(as) {
		c, err := metadata.NewForConfig(as.Config)
		if err != nil {
			return nil, err
		}
		a.stop()
		a = &app{identity: as, client: c, watches: map[place]*openWatch{}, edited: map[Object]bool{}, completed: map[Object]bool{}, quiet: true}
		w.apps[name] = a
	}
	maps.DeleteFunc(a.watches, func(p place, o *openWatch) bool {
		if slices.Contains(places, p) {
			return false
		}
		o.stop()
		return true
	})
	var opened []*openWatch
	for _, p := range places {
		if a.watches[p] == nil {
			a.watches[p] = w.start(ctx, name, a, p)
			opened = append(opened, a.watches[p])
		}
	}
	return opened, nil
}

func (a *app) stop() {
	if a == nil {
		return
	}
	for _, o := range a.watches {
		o.stop()
	}
}

// placesOf returns each kind and namespace of objects once. A kind that the
// API server does not serve yet is left out: the next call asks again.
func (w *Watcher) placesOf(ctx context.Context, objects []*unstructured.Unstructured) []place {
	var places []place
	for _, obj := range objects {
		gvk := obj.GroupVersionKind()
		mapping, err := w.mapper.RESTMapping(gvk.GroupKind(), gvk.Version)
		if err != nil {
			logf.FromContext(ctx).V(1).Info("Not watching a kind that is not served", "kind", gvk.String(), "reason", err.Error())
			continue
		}
		p := place{resource: mapping.Resource, kind: gvk.GroupKind()}
		if mapping.Scope.Name() == meta.RESTScopeNameNamespace {
			p.namespace = obj.GetNamespace()
		}
		if !slices.Contains(places, p) {
			places = append(places, p)
		}
	}
	return places
}

// start opens the watch of p. The caller holds the lock.
func (w *Watcher) start(ctx context.Context, name App, a *app, p place) *openWatch {
	log := logf.FromContext(ctx).WithValues("resource", p.resource.String(), "watchedNamespace", p.namespace)
	// The watch outlives the reconcile that opens it.
	ctx, stop := context.WithCancel(context.WithoutCancel(ctx))
	o := &openWatch{stop: stop, listed: make(chan struct{})}
	first := sync.OnceFunc(func() { close(o.listed) })
	opened := make(chan struct{})
	open := sync.OnceFunc(func() { close(opened) })

	objects, selector := a.client.Resource(p.resource).Namespace(p.namespace), labels.ModuleInstanceUUID+"="+a.identity.Instance
	informer := cache.NewSharedIndexInformer(cache.ToListWatcherWithWatchListSemantics(&cache.ListWatch{
		ListWithContextFunc: func(ctx context.Context, options metav1.ListOptions) (runtime.Object, error) {
			options.LabelSelector = selector
			list, err := objects.List(ctx, options)
			if apierrors.IsForbidden(err) {
				w.heard(name, a, o, true)
			}
			return list, err
		},
		WatchFuncWithContext: func(ctx context.Context, options metav1.ListOptions) (watch.Interface, error) {
			options.LabelSelector = selector
			changes, err := objects.Watch(ctx, options)
			if forbidden := apierrors.IsForbidden(err); forbidden || err == nil {
				w.heard(name, a, o, forbidden)
			}
			if err == nil {
				open()
			}
			return changes, err
		},
	}, a.client), &metav1.PartialObjectMetadata{}, 0, cache.Indexers{})
	seen := func(obj any) {
		if m, ok := obj.(*metav1.PartialObjectMetadata); ok && p.kind == job {
			w.saw(name, a, Object{p.kind, m.Namespace, m.Name}, m.Annotations[completed] == "true")
		}
	}
	edited := func(obj any, named bool) {
		if m, ok := obj.(*metav1.PartialObjectMetadata); ok {
			w.report(name, a, Object{p.kind, m.Namespace, m.Name}, named)
		}
	}
	// None of these fails on an informer that has not started.
	_ = informer.SetTransform(onlyMark)
	_ = informer.SetWatchErrorHandlerWithContext(func(_ context.Context, _ *cache.Reflector, err error) {
		log.V(1).Info("Watching the objects of an instance failed, trying again", "reason", err.Error())
		first()
	})
	registration, err := informer.AddEventHandler(cache.ResourceEventHandlerFuncs{
		// A new object is the controller's own.
		AddFunc: seen,
		UpdateFunc: func(before, after any) {
			seen(after)
			was, ok := before.(*metav1.PartialObjectMetadata)
			if is, isOK := after.(*metav1.PartialObjectMetadata); ok && isOK && was.Annotations[mark] != is.Annotations[mark] {
				edited(after, was.Annotations[named] != is.Annotations[named])
			}
		},
		// The object is the one that was deleted, or the last one that was seen.
		DeleteFunc: func(obj any) {
			if gone, ok := obj.(cache.DeletedFinalStateUnknown); ok {
				obj = gone.Obj
			}
			seen(obj)
			edited(obj, false)
		},
	})
	if err != nil {
		log.Error(err, "Failed to watch the objects of an instance")
		first()
		return o
	}
	go informer.RunWithContext(ctx)
	go func() {
		cache.WaitForCacheSync(ctx.Done(), registration.HasSynced)
		select {
		case <-opened:
		case <-ctx.Done():
		}
		first()
	}()
	return o
}

// heard remembers what the API server said to a list or a watch of o, and
// wakes the app when that is another answer than before.
func (w *Watcher) heard(name App, a *app, o *openWatch, refused bool) {
	w.mu.Lock()
	if w.apps[name] != a || o.refused == refused {
		w.mu.Unlock()
		return
	}
	o.refused, a.news = refused, true
	a.reopened = a.reopened || !refused
	wake := w.wake
	if a.quiet {
		wake = nil
	}
	w.mu.Unlock()
	if wake != nil {
		wake(name)
	}
}

// Reopened reports whether a refused watch was opened since the last call:
// edits from before were not seen then.
func (w *Watcher) Reopened(name App) bool {
	if w == nil {
		return false
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	a := w.apps[name]
	if a == nil {
		return false
	}
	reopened := a.reopened
	a.reopened = false
	return reopened
}

// Unwatched returns what the identity of name may not list or watch, sorted.
func (w *Watcher) Unwatched(name App) []Place {
	if w == nil {
		return nil
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	a := w.apps[name]
	if a == nil {
		return nil
	}
	a.news = false
	var places []Place
	for p, o := range a.watches {
		if o.refused {
			places = append(places, Place{p.resource.GroupResource(), p.namespace})
		}
	}
	slices.SortFunc(places, func(a, b Place) int {
		return cmp.Or(cmp.Compare(a.Resource.String(), b.Resource.String()), cmp.Compare(a.Namespace, b.Namespace))
	})
	return places
}

// mark is the annotation under which onlyMark keeps its hash, and named the
// one for the hash of the fields that the object names to be left alone. Under
// completed it says whether a status has the time at which a Job completed.
const (
	mark      = "mark"
	named     = "named"
	completed = "completed"
)

var job = schema.GroupKind{Group: "batch", Kind: "Job"}

// onlyMark reduces the metadata of an object to its name, a hash of what each
// write changes, except one of the status, and whether it completed.
func onlyMark(obj any) (any, error) {
	m, ok := obj.(*metav1.PartialObjectMetadata)
	if !ok {
		return obj, nil
	}
	// A list is transformed again when the informer replays it.
	if _, done := m.Annotations[mark]; done && len(m.Annotations) == 3 && m.ManagedFields == nil {
		return m, nil
	}
	h := fnv.New64a()
	e := json.NewEncoder(h)
	// None of these fails to encode, and a hash takes every write.
	_ = e.Encode([]any{m.Generation, m.Labels, m.Annotations, m.Finalizers, m.DeletionTimestamp})
	done := false
	for _, f := range m.ManagedFields {
		if f.Subresource != "status" {
			_ = e.Encode(f)
		} else if f.FieldsV1 != nil {
			// The metadata does not hold the status, but the names of its fields.
			// Kubernetes sets this one only when a Job succeeded.
			done = done || strings.Contains(f.FieldsV1.GetRawString(), `"f:completionTime"`)
		}
	}
	fields := fnv.New64a()
	_, _ = fields.Write([]byte(m.Annotations[labels.AnnotationUnmanagedFields]))
	return &metav1.PartialObjectMetadata{TypeMeta: m.TypeMeta, ObjectMeta: metav1.ObjectMeta{
		Name: m.Name, Namespace: m.Namespace, UID: m.UID, ResourceVersion: m.ResourceVersion,
		Annotations: map[string]string{
			mark: strconv.FormatUint(h.Sum64(), 16), named: strconv.FormatUint(fields.Sum64(), 16),
			completed: strconv.FormatBool(done),
		},
	}}, nil
}

// report remembers an edit, unless a belongs to an identity that was replaced.
// named says that the fields to be left alone changed.
func (w *Watcher) report(name App, a *app, obj Object, named bool) {
	w.mu.Lock()
	if w.apps[name] != a {
		w.mu.Unlock()
		return
	}
	a.edited[obj] = a.edited[obj] || named
	wake := w.wake
	if a.quiet || !a.wakes() {
		wake = nil
	}
	w.mu.Unlock()
	if wake != nil {
		wake(name)
	}
}

// saw remembers whether a Job had completed when it was last seen.
func (w *Watcher) saw(name App, a *app, obj Object, done bool) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.apps[name] != a {
		return
	}
	if done {
		a.completed[obj] = true
	} else {
		delete(a.completed, obj)
	}
}

// Completed reports whether a Job of name had completed when a watch saw it
// last, also when it is gone.
func (w *Watcher) Completed(name App, obj Object) bool {
	if w == nil {
		return false
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	a := w.apps[name]
	return a != nil && a.completed[obj]
}

// Edited returns the objects of name that were edited, and forgets them. The
// value says whether the fields that the object names to be left alone changed.
func (w *Watcher) Edited(name App) map[Object]bool {
	if w == nil {
		return nil
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	a := w.apps[name]
	if a == nil {
		return nil
	}
	edited := a.edited
	a.edited = map[Object]bool{}
	return edited
}

// Hush lets edits of objects, and of no other object of name, wake nobody,
// except a change of the fields that one names to be left alone.
func (w *Watcher) Hush(name App, objects map[Object]struct{}) {
	if w == nil {
		return
	}
	w.mu.Lock()
	wake := w.wake
	a := w.apps[name]
	if a != nil {
		a.hushed = objects
	}
	if a == nil || a.quiet || !a.wakes() {
		wake = nil
	}
	w.mu.Unlock()
	if wake != nil {
		wake(name)
	}
}

// wakes reports whether something is remembered that may wake the app.
func (a *app) wakes() bool {
	for obj, named := range a.edited {
		if _, hushed := a.hushed[obj]; named || !hushed {
			return true
		}
	}
	return a.news
}

// Arm lets edits of the objects of name wake it, also those from before.
func (w *Watcher) Arm(name App) {
	if w == nil {
		return
	}
	w.mu.Lock()
	wake := w.wake
	a := w.apps[name]
	if a == nil || !a.wakes() {
		wake = nil
	}
	if a != nil {
		a.quiet = false
	}
	w.mu.Unlock()
	if wake != nil {
		wake(name)
	}
}

// Quiet lets edits of the objects of name wake nobody until the next Arm.
func (w *Watcher) Quiet(name App) {
	if w == nil {
		return
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	if a := w.apps[name]; a != nil {
		a.quiet = true
	}
}

// Forget closes the watches of name.
func (w *Watcher) Forget(name App) {
	if w == nil {
		return
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	w.apps[name].stop()
	delete(w.apps, name)
}
