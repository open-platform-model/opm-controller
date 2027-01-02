/*
Copyright 2026.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package main

import (
	"crypto/tls"
	"flag"
	"fmt"
	"os"
	"time"

	// Import all Kubernetes client auth plugins (e.g. Azure, GCP, OIDC, etc.)
	// to ensure that exec-entrypoint and run can make use of them.
	_ "k8s.io/client-go/plugin/pkg/client/auth"

	sourcev1 "github.com/fluxcd/source-controller/api/v1"
	"github.com/open-platform-model/library/opm/kernel"
	"k8s.io/apimachinery/pkg/runtime"
	utilruntime "k8s.io/apimachinery/pkg/util/runtime"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/healthz"
	"sigs.k8s.io/controller-runtime/pkg/log/zap"
	"sigs.k8s.io/controller-runtime/pkg/metrics/filters"
	metricsserver "sigs.k8s.io/controller-runtime/pkg/metrics/server"
	"sigs.k8s.io/controller-runtime/pkg/webhook"

	"github.com/open-platform-model/library/opm/k8s/labels"

	releasesv1alpha1 "github.com/open-platform-model/opm-controller/api/v1alpha1"
	"github.com/open-platform-model/opm-controller/internal/apply"
	"github.com/open-platform-model/opm-controller/internal/controller"
	_ "github.com/open-platform-model/opm-controller/internal/metrics"
	platformstore "github.com/open-platform-model/opm-controller/internal/platform"
	"github.com/open-platform-model/opm-controller/internal/providerclaim"
	"github.com/open-platform-model/opm-controller/internal/reconcile"
	"github.com/open-platform-model/opm-controller/internal/render"
	"github.com/open-platform-model/opm-controller/internal/source"
	"github.com/open-platform-model/opm-controller/internal/status"
	opmversion "github.com/open-platform-model/opm-controller/internal/version"
	// +kubebuilder:scaffold:imports
)

var (
	scheme   = runtime.NewScheme()
	setupLog = ctrl.Log.WithName("setup")
)

func init() {
	utilruntime.Must(clientgoscheme.AddToScheme(scheme))
	utilruntime.Must(releasesv1alpha1.AddToScheme(scheme))
	utilruntime.Must(sourcev1.AddToScheme(scheme))
	// +kubebuilder:scaffold:scheme
}

const (
	// defaultRegistry is the built-in CUE registry mapping: opmodel.dev/* and
	// testing.opmodel.dev/* come from GHCR, everything else from registry.cue.works.
	defaultRegistry = "testing.opmodel.dev=ghcr.io/open-platform-model," +
		"opmodel.dev=ghcr.io/open-platform-model,registry.cue.works"

	// Registry sources reported by resolveRegistry, in precedence order.
	registrySourceFlag    = "flag"
	registrySourceEnv     = "env"
	registrySourceDefault = "default"
)

// nolint:gocyclo
func main() {
	var registry string
	var cueCacheDir string
	var platformDir string
	var defaultServiceAccount string
	var maxConcurrentRenders int
	var driftRenderInterval time.Duration
	var instanceReconcileInterval time.Duration
	var renderTimeout time.Duration
	var driftLimits reconcile.UndoLimits
	var metricsAddr string
	var metricsCertPath, metricsCertName, metricsCertKey string
	var webhookCertPath, webhookCertName, webhookCertKey string
	var enableLeaderElection bool
	var probeAddr string
	var secureMetrics bool
	var enableHTTP2 bool
	var defaultPrune bool
	var tlsOpts []func(*tls.Config)
	flag.StringVar(&metricsAddr, "metrics-bind-address", "0", "The address the metrics endpoint binds to. "+
		"Use :8443 for HTTPS or :8080 for HTTP, or leave as 0 to disable the metrics service.")
	flag.StringVar(&probeAddr, "health-probe-bind-address", ":8081", "The address the probe endpoint binds to.")
	flag.BoolVar(&enableLeaderElection, "leader-elect", false,
		"Enable leader election for controller manager. "+
			"Enabling this will ensure there is only one active controller manager.")
	flag.BoolVar(&secureMetrics, "metrics-secure", true,
		"If set, the metrics endpoint is served securely via HTTPS. Use --metrics-secure=false to use HTTP instead.")
	flag.StringVar(&webhookCertPath, "webhook-cert-path", "", "The directory that contains the webhook certificate.")
	flag.StringVar(&webhookCertName, "webhook-cert-name", "tls.crt", "The name of the webhook certificate file.")
	flag.StringVar(&webhookCertKey, "webhook-cert-key", "tls.key", "The name of the webhook key file.")
	flag.StringVar(&metricsCertPath, "metrics-cert-path", "",
		"The directory that contains the metrics server certificate.")
	flag.StringVar(&metricsCertName, "metrics-cert-name", "tls.crt", "The name of the metrics server certificate file.")
	flag.StringVar(&metricsCertKey, "metrics-cert-key", "tls.key", "The name of the metrics server key file.")
	flag.StringVar(&registry, "registry", "",
		"CUE registry mapping for resolving module dependencies (CUE_REGISTRY syntax). "+
			"If empty, the OPM_REGISTRY env var is used; if that is also empty, the built-in default "+
			"routes opmodel.dev/* and testing.opmodel.dev/* to ghcr.io/open-platform-model "+
			"with registry.cue.works as fallback.")
	flag.StringVar(&cueCacheDir, "cue-cache-dir", "/tmp/cue-cache",
		"Directory for CUE module download cache.")
	flag.StringVar(&platformDir, "platform-dir", "/tmp/opm-platform",
		"Directory the controller writes the generated platform CUE module to, one subdirectory per "+
			"Platform generation. Emptied at start; the module is regenerated from the Platform CR on "+
			"the first reconcile. Must be writable (the shipped manifest mounts an emptyDir at /tmp).")
	flag.StringVar(&defaultServiceAccount, "default-service-account", "",
		"Name of the ServiceAccount to impersonate when a ModuleInstance or ModulePackage has an empty "+
			"spec.serviceAccountName. The SA is resolved in the resource's own namespace (not the "+
			"controller's); it must exist in each tenant namespace or the reconcile stalls with "+
			"ImpersonationFailed. Empty (default) preserves today's behavior: fall back to the "+
			"controller's own identity.")
	flag.IntVar(&maxConcurrentRenders, "max-concurrent-renders", 1,
		"Maximum number of renders in flight at once, ModuleInstances and ModulePackages together. Each "+
			"of the two reconcilers works on more objects than this at once, so that a slow render does "+
			"not hold the others. Renders share "+
			"nothing, so the bound is memory, not cores: budget about 61 MB plus 7.75 MB per component of "+
			"the largest module per concurrent render, on top of a 0.3 GB base, against the pod's memory "+
			"limit. Throughput saturates at about physical cores divided by 1.6 renders "+
			"in flight. The default of 1 renders one object at a time across both kinds; the Platform "+
			"controller is always serial.")
	flag.DurationVar(&driftRenderInterval, "drift-render-interval", 30*time.Minute,
		"Longest a ModuleInstance or ModulePackage reconcile skips its render after the last render that "+
			"left the cluster holding its output, while the render's inputs are unchanged (module source, "+
			"values, platform package identity, catalog skew policy, controller and library versions) and the "+
			"object is Ready and has observed its generation. A skipped reconcile renders nothing and runs no "+
			"drift detection, so drift is re-evaluated at most once per interval per unchanged object, "+
			"unless spec.rollout.driftCorrection is Report or Undo. The interval schedules no "+
			"reconcile of its own (--instance-reconcile-interval does, for a healthy ModuleInstance). "+
			"0 disables the skip: every reconcile renders.")
	registerInstanceReconcileIntervalFlag(flag.CommandLine, &instanceReconcileInterval)
	registerRenderTimeoutFlag(flag.CommandLine, &renderTimeout)
	registerDriftLimitFlags(flag.CommandLine, &driftLimits)
	registerDefaultPruneFlag(flag.CommandLine, &defaultPrune)
	flag.BoolVar(&enableHTTP2, "enable-http2", false,
		"If set, HTTP/2 will be enabled for the metrics and webhook servers")
	opts := zap.Options{
		Development: true,
	}
	opts.BindFlags(flag.CommandLine)
	flag.Parse()

	ctrl.SetLogger(zap.New(zap.UseFlagOptions(&opts)))

	if maxConcurrentRenders < 1 {
		setupLog.Error(nil, "Invalid flag value: --max-concurrent-renders must be at least 1", "value", maxConcurrentRenders)
		os.Exit(1)
	}
	if err := validateDriftRenderInterval(driftRenderInterval); err != nil {
		setupLog.Error(err, "Invalid flag value", "value", driftRenderInterval.String())
		os.Exit(1)
	}
	if err := validateInstanceReconcileInterval(instanceReconcileInterval); err != nil {
		setupLog.Error(err, "Invalid flag value", "value", instanceReconcileInterval.String())
		os.Exit(1)
	}
	if err := validateDriftLimits(driftLimits); err != nil {
		setupLog.Error(err, "Invalid flag value")
		os.Exit(1)
	}
	if err := validateRenderTimeout(renderTimeout); err != nil {
		setupLog.Error(err, "Invalid flag value", "value", renderTimeout.String())
		os.Exit(1)
	}

	// The controller and library versions are parts of every render input key,
	// so an upgrade of either renders every object once. Read once here and
	// injected, so the reconcilers hold no process globals.
	controllerVersion := opmversion.Full()
	libraryVersion := opmversion.Library()
	setupLog.Info("Starting opm-controller", "version", controllerVersion, "libraryVersion", libraryVersion,
		"driftRenderInterval", driftRenderInterval.String(), "renderTimeout", renderTimeout.String(),
		"instanceReconcileInterval", instanceReconcileInterval.String())

	// if the enable-http2 flag is false (the default), http/2 should be disabled
	// due to its vulnerabilities. More specifically, disabling http/2 will
	// prevent from being vulnerable to the HTTP/2 Stream Cancellation and
	// Rapid Reset CVEs. For more information see:
	// - https://github.com/advisories/GHSA-qppj-fm5r-hxr3
	// - https://github.com/advisories/GHSA-4374-p667-p6c8
	disableHTTP2 := func(c *tls.Config) {
		setupLog.Info("Disabling HTTP/2")
		c.NextProtos = []string{"http/1.1"}
	}

	if !enableHTTP2 {
		tlsOpts = append(tlsOpts, disableHTTP2)
	}

	// Initial webhook TLS options
	webhookTLSOpts := tlsOpts
	webhookServerOptions := webhook.Options{
		TLSOpts: webhookTLSOpts,
	}

	if len(webhookCertPath) > 0 {
		setupLog.Info("Initializing webhook certificate watcher using provided certificates",
			"webhook-cert-path", webhookCertPath, "webhook-cert-name", webhookCertName, "webhook-cert-key", webhookCertKey)

		webhookServerOptions.CertDir = webhookCertPath
		webhookServerOptions.CertName = webhookCertName
		webhookServerOptions.KeyName = webhookCertKey
	}

	webhookServer := webhook.NewServer(webhookServerOptions)

	// Metrics endpoint is enabled in 'config/default/kustomization.yaml'. The Metrics options configure the server.
	// More info:
	// - https://pkg.go.dev/sigs.k8s.io/controller-runtime@v0.23.1/pkg/metrics/server
	// - https://book.kubebuilder.io/reference/metrics.html
	metricsServerOptions := metricsserver.Options{
		BindAddress:   metricsAddr,
		SecureServing: secureMetrics,
		TLSOpts:       tlsOpts,
	}

	if secureMetrics {
		// FilterProvider is used to protect the metrics endpoint with authn/authz.
		// These configurations ensure that only authorized users and service accounts
		// can access the metrics endpoint. The RBAC are configured in 'config/rbac/kustomization.yaml'. More info:
		// https://pkg.go.dev/sigs.k8s.io/controller-runtime@v0.23.1/pkg/metrics/filters#WithAuthenticationAndAuthorization
		metricsServerOptions.FilterProvider = filters.WithAuthenticationAndAuthorization
	}

	// If the certificate is not specified, controller-runtime will automatically
	// generate self-signed certificates for the metrics server. While convenient for development and testing,
	// this setup is not recommended for production.
	//
	// TODO(user): If you enable certManager, uncomment the following lines:
	// - [METRICS-WITH-CERTS] at config/default/kustomization.yaml to generate and use certificates
	// managed by cert-manager for the metrics server.
	// - [PROMETHEUS-WITH-CERTS] at config/prometheus/kustomization.yaml for TLS certification.
	if len(metricsCertPath) > 0 {
		setupLog.Info("Initializing metrics certificate watcher using provided certificates",
			"metrics-cert-path", metricsCertPath, "metrics-cert-name", metricsCertName, "metrics-cert-key", metricsCertKey)

		metricsServerOptions.CertDir = metricsCertPath
		metricsServerOptions.CertName = metricsCertName
		metricsServerOptions.KeyName = metricsCertKey
	}

	restConfig := ctrl.GetConfigOrDie()
	mgr, err := ctrl.NewManager(restConfig, ctrl.Options{
		Scheme:                 scheme,
		Metrics:                metricsServerOptions,
		WebhookServer:          webhookServer,
		HealthProbeBindAddress: probeAddr,
		LeaderElection:         enableLeaderElection,
		LeaderElectionID:       "4cc9e43e.opmodel.dev",
		// A stopping controller gives up its lease, so the next pod takes over
		// at once and does not wait for the lease to expire. The manager
		// releases it only after the reconcilers have returned, or after its
		// graceful shutdown timeout (30 seconds). The pod's termination grace
		// period (10 seconds) must stay below that timeout, and nothing may
		// write to the cluster after mgr.Start returns: either would let two
		// controllers write at the same time.
		LeaderElectionReleaseOnCancel: true,
	})
	if err != nil {
		setupLog.Error(err, "Failed to start manager")
		os.Exit(1)
	}

	// Registry precedence: --registry flag > OPM_REGISTRY env > built-in default.
	registry, registrySource := resolveRegistry(registry)
	setupLog.Info("Resolved CUE registry", "registry", registry, "source", registrySource)

	// Set CUE environment variables before any CUE loading.
	// These must be set in main() before mgr.Start() spawns goroutines,
	// because os.Setenv is not goroutine-safe.
	if registry != "" {
		for _, key := range []string{"CUE_REGISTRY", "OPM_REGISTRY"} {
			if err := os.Setenv(key, registry); err != nil {
				setupLog.Error(err, "Failed to set environment variable", "key", key)
				os.Exit(1)
			}
		}
	}
	if err := os.Setenv("CUE_CACHE_DIR", cueCacheDir); err != nil {
		setupLog.Error(err, "Failed to set environment variable", "key", "CUE_CACHE_DIR")
		os.Exit(1)
	}

	// Construct the single long-lived library Kernel. Per library/AGENTS.md a
	// long-running consumer MUST keep one Kernel (and therefore one schema
	// *Cache) alive for the process lifetime — never reconstruct it per
	// reconcile. It is configured from the resolved registry value. Every
	// verb builds in a context of its own (library ADR-007), so the Kernel is
	// shared across the controllers with no gate; concurrency is bounded by
	// --max-concurrent-renders on the render paths, through the one render
	// slot pool below.
	k := kernel.New(
		kernel.WithRegistry(registry),
	)

	// Smoke-verify core-schema resolution at startup so a misconfigured or
	// unreachable registry fails fast here instead of at the first reconcile.
	version, err := verifyCoreSchema(k)
	if err != nil {
		setupLog.Error(err, "Failed to resolve OPM core schema")
		os.Exit(1)
	}
	setupLog.Info("OPM core schema resolved", "version", version)

	// Single-slot, generation-keyed holder for the cluster Platform.
	// Constructed once and shared with the PlatformReconciler (writer) and the
	// render path (readers).
	platformStore := platformstore.NewStore()

	// The generated platform module lives on ephemeral disk; the CR is the
	// source of truth. Empty the directory so nothing stale from a previous
	// container survives, then let the first Platform reconcile regenerate.
	platformLayout := platformstore.Layout{Root: platformDir}
	if err := platformLayout.Reset(); err != nil {
		setupLog.Error(err, "Failed to prepare platform module directory", "dir", platformDir)
		os.Exit(1)
	}

	resourceManager := apply.NewResourceManager(mgr.GetClient(), "opm-controller")

	// One render slot pool for the process: both render paths take a slot
	// around each render and the export of its result for apply, so --max-concurrent-renders bounds renders of both
	// kinds together, which is what sizes the pod's memory. Pass this one
	// pointer to every render-bearing reconciler; a nil pool never blocks.
	// Waiting for a slot is bounded, so that most workers stay free for what
	// needs no render.
	renderSlots := render.NewSlots(maxConcurrentRenders).
		LimitWaiting(renderSeats(maxConcurrentRenders), renderPatience)

	if err := (&controller.ModuleInstanceReconciler{
		Client:          mgr.GetClient(),
		APIReader:       mgr.GetAPIReader(),
		Scheme:          mgr.GetScheme(),
		RestConfig:      restConfig,
		ResourceManager: resourceManager,
		EventRecorder:   status.CutNotes(mgr.GetEventRecorder("opm-controller")),
		Renderer: &render.KernelModuleRenderer{
			Kernel:      k,
			Store:       platformStore,
			Registry:    registry,
			RuntimeName: labels.ManagedByController,
		},
		ClaimSources:          providerclaim.Sources{Catalogs: k, Store: platformStore},
		DefaultServiceAccount: defaultServiceAccount,
		DefaultPrune:          defaultPrune,
		Kernel:                k,
		Workers:               reconcileWorkers(maxConcurrentRenders),
		RenderSlots:           renderSlots,
		RenderTimeout:         renderTimeout,
		ControllerVersion:     controllerVersion,
		LibraryVersion:        libraryVersion,
		DriftRenderInterval:   driftRenderInterval,
		ReconcileInterval:     instanceReconcileInterval,
		DriftLimits:           driftLimits,
	}).SetupWithManager(mgr); err != nil {
		setupLog.Error(err, "Failed to create controller", "controller", "ModuleInstance")
		os.Exit(1)
	}
	if err := (&controller.ModulePackageReconciler{
		Client:          mgr.GetClient(),
		APIReader:       mgr.GetAPIReader(),
		Scheme:          mgr.GetScheme(),
		RestConfig:      restConfig,
		ResourceManager: resourceManager,
		EventRecorder:   status.CutNotes(mgr.GetEventRecorder("opm-controller")),
		Fetcher:         &source.ArtifactFetcher{},
		Renderer: &render.KernelPackageRenderer{
			Kernel:      k,
			Store:       platformStore,
			RuntimeName: labels.ManagedByController,
		},
		DefaultServiceAccount: defaultServiceAccount,
		DefaultPrune:          defaultPrune,
		Kernel:                k,
		Workers:               reconcileWorkers(maxConcurrentRenders),
		RenderSlots:           renderSlots,
		RenderTimeout:         renderTimeout,
		PlatformStore:         platformStore,
		ControllerVersion:     controllerVersion,
		LibraryVersion:        libraryVersion,
		DriftRenderInterval:   driftRenderInterval,
		DriftLimits:           driftLimits,
	}).SetupWithManager(mgr); err != nil {
		setupLog.Error(err, "Failed to create controller", "controller", "ModulePackage")
		os.Exit(1)
	}
	if err := (&controller.ProviderClaimReportReconciler{
		Client: mgr.GetClient(),
	}).SetupWithManager(mgr); err != nil {
		setupLog.Error(err, "Failed to create controller", "controller", "ProviderClaimReport")
		os.Exit(1)
	}
	if err := (&controller.PlatformReconciler{
		Client:        mgr.GetClient(),
		Scheme:        mgr.GetScheme(),
		EventRecorder: status.CutNotes(mgr.GetEventRecorder("opm-controller")),
		Kernel:        k,
		Store:         platformStore,
		Registry:      registry,
		Layout:        platformLayout,
	}).SetupWithManager(mgr); err != nil {
		setupLog.Error(err, "Failed to create controller", "controller", "Platform")
		os.Exit(1)
	}
	if err := (&controller.TransformerRegistrationReconciler{
		Client:        mgr.GetClient(),
		Scheme:        mgr.GetScheme(),
		EventRecorder: status.CutNotes(mgr.GetEventRecorder("opm-controller")),
		Catalogs:      k,
		Store:         platformStore,
	}).SetupWithManager(mgr); err != nil {
		setupLog.Error(err, "Failed to create controller", "controller", "TransformerRegistration")
		os.Exit(1)
	}
	// +kubebuilder:scaffold:builder

	if err := mgr.AddHealthzCheck("healthz", healthz.Ping); err != nil {
		setupLog.Error(err, "Failed to set up health check")
		os.Exit(1)
	}
	if err := mgr.AddReadyzCheck("readyz", healthz.Ping); err != nil {
		setupLog.Error(err, "Failed to set up ready check")
		os.Exit(1)
	}

	setupLog.Info("Starting manager")
	if err := mgr.Start(ctrl.SetupSignalHandler()); err != nil {
		setupLog.Error(err, "Failed to run manager")
		os.Exit(1)
	}
}

// verifyCoreSchema forces the kernel's otherwise-lazy core-schema fetch so a
// misconfigured or unreachable registry fails fast at startup. It returns the
// resolved schema version on success. Kept separate from main() so the failure
// path is assertable without os.Exit.
func verifyCoreSchema(k *kernel.Kernel) (string, error) {
	if _, err := k.SchemaCache().Get(); err != nil {
		return "", err
	}
	return k.SchemaCache().ResolvedVersion(), nil
}

// resolveRegistry picks the effective CUE registry mapping and reports which
// source supplied it.
// Precedence: --registry flag value > OPM_REGISTRY env var > defaultRegistry.
// The result is never empty, so a stock install resolves opmodel.dev from GHCR.
func resolveRegistry(flagValue string) (registry, src string) {
	if flagValue != "" {
		return flagValue, registrySourceFlag
	}
	if env := os.Getenv("OPM_REGISTRY"); env != "" {
		return env, registrySourceEnv
	}
	return defaultRegistry, registrySourceDefault
}

// validateDriftRenderInterval refuses a negative --drift-render-interval;
// zero disables the render skip and is valid.
func validateDriftRenderInterval(d time.Duration) error {
	if d < 0 {
		return fmt.Errorf("--drift-render-interval must not be negative (0 disables the render skip), got %s", d)
	}
	return nil
}

// defaultInstanceReconcileInterval is the default of
// --instance-reconcile-interval: the bound on how stale the Healthy condition
// of an unchanged ModuleInstance can be. Between two renders the periodic
// reconcile only reads the inventory, so ten minutes is cheap (ADR-019).
const defaultInstanceReconcileInterval = 10 * time.Minute

// registerInstanceReconcileIntervalFlag registers
// --instance-reconcile-interval on fs.
func registerInstanceReconcileIntervalFlag(fs *flag.FlagSet, p *time.Duration) {
	fs.DurationVar(p, "instance-reconcile-interval", defaultInstanceReconcileInterval,
		"How long after a ModuleInstance reconcile that ended well (applied, no change, or a skipped "+
			"render) with nothing still rolling out the instance is reconciled again, with up to 10 "+
			"percent added at random. spec.interval of an instance takes its place. Without "+
			"spec.rollout.driftCorrection nothing watches the objects an instance applied, so this is what "+
			"keeps its Healthy and Drifted conditions current and creates an object deleted by hand "+
			"again. While the render inputs are unchanged the periodic reconcile only judges health; it "+
			"renders, detects drift and restores missing objects once per --drift-render-interval. "+
			"Suspended and CLI-owned instances are not requeued. 0 disables the periodic reconcile.")
}

// validateInstanceReconcileInterval refuses a negative
// --instance-reconcile-interval; zero disables the periodic reconcile and is
// valid.
func validateInstanceReconcileInterval(d time.Duration) error {
	if d < 0 {
		return fmt.Errorf("--instance-reconcile-interval must not be negative (0 disables the periodic reconcile), got %s", d)
	}
	return nil
}

// defaultRenderTimeout is the default of --render-timeout, two orders of
// magnitude above any render measured so far (enhancement 0019 measured
// about two seconds for a 129-component module), so only a render stuck on
// I/O reaches it.
const defaultRenderTimeout = 10 * time.Minute

// registerRenderTimeoutFlag registers --render-timeout on fs.
func registerRenderTimeoutFlag(fs *flag.FlagSet, p *time.Duration) {
	fs.DurationVar(p, "render-timeout", defaultRenderTimeout,
		"Longest one ModuleInstance or ModulePackage render may run once it holds a render slot "+
			"(platform lease, acquisition, synthesis, the render build and the export for apply); "+
			"the wait for a slot is not counted. At the deadline the failure is recorded on the object "+
			"(Ready=False, reason RenderTimedOut) and retried on the backoff. The render itself stops "+
			"at its next stage only when its current I/O honours cancellation (a dependency fetch "+
			"inside CUE's loader does not), and its slot stays held until it returns, so "+
			"--max-concurrent-renders still bounds memory. 0 disables the deadline.")
}

// registerDefaultPruneFlag registers --default-prune on fs.
func registerDefaultPruneFlag(fs *flag.FlagSet, p *bool) {
	fs.BoolVar(p, "default-prune", false,
		"Whether the controller deletes the objects of a ModuleInstance or ModulePackage, when it is deleted "+
			"and when a new version no longer holds them, if neither its spec.prune nor the annotation "+
			"opmodel.dev/prune on its namespace says something. PersistentVolumeClaims also need "+
			"spec.dataPolicy Delete.")
}

// validateRenderTimeout refuses a negative --render-timeout; zero disables
// the deadline and is valid.
func validateRenderTimeout(d time.Duration) error {
	if d < 0 {
		return fmt.Errorf("--render-timeout must not be negative (0 disables the deadline), got %s", d)
	}
	return nil
}

// renderPatience is how long a reconcile blocks for a render slot before it
// gives its worker back and asks again.
const renderPatience = 3 * time.Second

// renderSeats is how many reconciles of both kinds may block for a slot at
// once.
func renderSeats(renders int) int { return renders + 3 }

// reconcileWorkers is the number of objects of one kind reconciled at once:
// enough for every render and every seat, and five more for the work that
// needs no render.
func reconcileWorkers(renders int) int { return renders + renderSeats(renders) + 5 }

// registerDriftLimitFlags registers --drift-max-tries and --drift-max-pause on
// fs.
func registerDriftLimitFlags(fs *flag.FlagSet, limits *reconcile.UndoLimits) {
	fs.IntVar(&limits.MaxTries, "drift-max-tries", 20,
		"How often the controller puts the same edit of an object back when another program sets its value again "+
			"(spec.rollout.driftCorrection: Undo). After that it gives in for the object and reports it.")
	fs.DurationVar(&limits.MaxPause, "drift-max-pause", time.Hour,
		"The longest pause between two of these tries. The pauses begin at 10 seconds and double up to this.")
}

// validateDriftLimits refuses a number of tries below 1 and a pause of zero or
// less.
func validateDriftLimits(limits reconcile.UndoLimits) error {
	if limits.MaxTries < 1 {
		return fmt.Errorf("--drift-max-tries must be 1 or more, got %d", limits.MaxTries)
	}
	if limits.MaxPause <= 0 {
		return fmt.Errorf("--drift-max-pause must be more than 0, got %s", limits.MaxPause)
	}
	return nil
}
