/*
Copyright 2026 Firebolt Analytics.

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
	"strings"

	// Import all Kubernetes client auth plugins (e.g. Azure, GCP, OIDC, etc.)
	// to ensure that exec-entrypoint and run can make use of them.
	_ "k8s.io/client-go/plugin/pkg/client/auth"

	certmanagerv1 "github.com/cert-manager/cert-manager/pkg/apis/certmanager/v1"
	uberzap "go.uber.org/zap"
	"go.uber.org/zap/zapcore"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	"k8s.io/apimachinery/pkg/labels"
	"k8s.io/apimachinery/pkg/runtime"
	utilruntime "k8s.io/apimachinery/pkg/util/runtime"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/cache"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/healthz"
	"sigs.k8s.io/controller-runtime/pkg/log/zap"
	"sigs.k8s.io/controller-runtime/pkg/metrics/filters"
	metricsserver "sigs.k8s.io/controller-runtime/pkg/metrics/server"
	"sigs.k8s.io/controller-runtime/pkg/webhook"

	computev1alpha1 "github.com/firebolt-db/firebolt-kubernetes-operator/api/v1alpha1"
	"github.com/firebolt-db/firebolt-kubernetes-operator/internal/controller"
	fireboltmetrics "github.com/firebolt-db/firebolt-kubernetes-operator/internal/metrics"
	"github.com/firebolt-db/firebolt-kubernetes-operator/internal/telemetry"
	// +kubebuilder:scaffold:imports
)

var version = "dev"

var (
	scheme   = runtime.NewScheme()
	setupLog = ctrl.Log.WithName("setup")
)

func init() {
	utilruntime.Must(clientgoscheme.AddToScheme(scheme))
	utilruntime.Must(computev1alpha1.AddToScheme(scheme))
	// Registered so the instance controller can apply cert-manager
	// Certificate objects (the JWT signing keypair, and later TLS certs)
	// through the same typed client as every other resource it manages.
	// The operator does not run cert-manager's own controllers — it only
	// creates Certificates and reads the Secrets cert-manager produces —
	// so no other cert-manager scheme registration is needed here.
	utilruntime.Must(certmanagerv1.AddToScheme(scheme))

	// +kubebuilder:scaffold:scheme
}

func main() {
	// Subcommand dispatch before flag.Parse: the same binary also runs the
	// gateway's wake-agent sidecar (see cmd/wakeagent.go). Sniffing argv[1]
	// rather than restructuring onto a CLI framework keeps the manager's
	// existing flag surface byte-identical — every chart-rendered argument
	// still parses exactly as it did.
	if isWakeAgentInvocation(os.Args) {
		if err := runWakeAgent(os.Args[2:]); err != nil {
			setupLog.Error(err, "wake agent failed")
			os.Exit(1)
		}
		return
	}
	var showVersion bool
	var metricsAddr string
	var metricsCertPath, metricsCertName, metricsCertKey string
	var webhookCertPath, webhookCertName, webhookCertKey string
	var enableLeaderElection bool
	var probeAddr string
	var secureMetrics bool
	var enableHTTP2 bool
	var enableWebhooks bool
	var watchNamespacesArg string
	var watchLabelSelectorArg string
	var engineMaxCPUStr, engineMaxMemoryStr, engineMaxEphemeralStorageStr string
	var gatewayWakeClusterRole string
	var wakeAgentImage string
	var wakeAgentImagePullPolicy string
	var telemetryEnabled bool
	var telemetryEndpoint string
	var tlsOpts []func(*tls.Config)
	flag.BoolVar(&showVersion, "version", false, "Print the version and exit.")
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
	flag.BoolVar(&enableHTTP2, "enable-http2", false,
		"If set, HTTP/2 will be enabled for the metrics and webhook servers")
	flag.BoolVar(&enableWebhooks, "enable-webhooks", true,
		"Enable the admission webhook server. Disable when TLS certs are not available (e.g. local Kind clusters).")
	flag.StringVar(&watchNamespacesArg, "namespaces", "",
		"Comma-separated list of namespaces to watch for Firebolt CRs. Empty watches all namespaces "+
			"(cluster-wide install, requires the chart's ClusterRole). A non-empty list confines the "+
			"manager cache to those namespaces and requires per-namespace Role+RoleBinding pairs in each.")
	flag.StringVar(&watchLabelSelectorArg, "watch-label-selector", "",
		"Label selector restricting which FireboltEngine, FireboltInstance, "+
			"FireboltEngineClass, and FireboltEnginePreset objects this operator caches and "+
			"reconciles. Empty applies no restriction. The selector applies only to those four "+
			"namespaced Firebolt CRD types; child objects and third-party Secrets "+
			"(e.g. cert-manager's) are cached unfiltered, so they never need the label, and so is "+
			"the cluster-scoped ClusterFireboltEngineClass catalog, which is shared by every "+
			"install. Lets a cluster-wide install ignore CRs owned by namespace-scoped installs, "+
			"e.g. '!example.com/managed'. CRs that reference each other (an engine and its "+
			"instance or engine class) must land on the same side of the selector: label whole "+
			"stacks, never individual CRs.")
	flag.StringVar(&engineMaxCPUStr, "engine-max-cpu", "",
		"Maximum value (Kubernetes resource.Quantity, e.g. \"32\") for FireboltEngine.spec.resources requests/limits CPU. "+
			"Empty disables the bound.")
	flag.StringVar(&engineMaxMemoryStr, "engine-max-memory", "",
		"Maximum value (Kubernetes resource.Quantity, e.g. \"256Gi\") for FireboltEngine.spec.resources requests/limits memory. "+
			"Empty disables the bound.")
	flag.StringVar(&engineMaxEphemeralStorageStr, "engine-max-ephemeral-storage", "",
		"Maximum value (Kubernetes resource.Quantity, e.g. \"10Ti\") for FireboltEngine.spec.resources requests/limits ephemeral-storage. "+
			"Empty disables the bound.")
	flag.StringVar(&gatewayWakeClusterRole, "gateway-wake-cluster-role", "",
		"Name of the chart-managed ClusterRole that grants get/list/watch on endpointslices. "+
			"The operator binds this ClusterRole to each FireboltInstance's gateway ServiceAccount via "+
			"a per-instance RoleBinding, so the wake-agent sidecar can observe when a stopped engine's "+
			"endpoints appear. Empty skips the binding and disables wake-on-zero; query routing is unaffected.")
	flag.StringVar(&wakeAgentImage, "wake-agent-image", "",
		"Image for the gateway's wake-agent sidecar. Set by the chart to the operator's own image: "+
			"the agent is a subcommand of this binary, so shipping them together keeps the operator and "+
			"the demand endpoint it polls on the same version. Empty omits the sidecar and disables wake-on-zero.")
	flag.StringVar(&wakeAgentImagePullPolicy, "wake-agent-image-pull-policy", "",
		"Pull policy for the wake-agent sidecar. Empty applies Kubernetes' own tag-derived default.")
	flag.BoolVar(&telemetryEnabled, "telemetry", true,
		"Send a once-daily anonymous aggregate usage event. Set false to disable; "+
			"deployed engine containers then get DO_NOT_TRACK=1 and default engine pulls switch to GHCR.")
	flag.StringVar(&telemetryEndpoint, "telemetry-endpoint", telemetry.DefaultEndpoint,
		"Scarf Event Collection endpoint for anonymous aggregate usage events.")
	zapOpts := zap.Options{Development: false}
	zapOpts.BindFlags(flag.CommandLine)
	flag.Parse()

	if showVersion {
		_, _ = fmt.Println(version)
		os.Exit(0)
	}
	if !telemetryEnabled {
		controller.UseDirectEngineRepository()
		controller.DisableEngineTelemetry()
	}

	ctrl.SetLogger(zap.New(zapLoggerOpts(zapOpts)...))

	engineBounds, boundsErr := parseEngineResourceBounds(engineMaxCPUStr, engineMaxMemoryStr, engineMaxEphemeralStorageStr)
	if boundsErr != nil {
		setupLog.Error(boundsErr, "invalid --engine-max-* flag")
		os.Exit(1)
	}
	if !engineBounds.IsEmpty() {
		setupLog.Info("engine resource bounds enabled",
			"maxCPU", engineBounds.MaxCPU.String(),
			"maxMemory", engineBounds.MaxMemory.String(),
			"maxEphemeralStorage", engineBounds.MaxEphemeralStorage.String())
	}

	watchSelector, selectorErr := parseWatchLabelSelector(watchLabelSelectorArg)
	if selectorErr != nil {
		setupLog.Error(selectorErr, "invalid --watch-label-selector flag")
		os.Exit(1)
	}

	// if the enable-http2 flag is false (the default), http/2 should be disabled
	// due to its vulnerabilities. More specifically, disabling http/2 will
	// prevent from being vulnerable to the HTTP/2 Stream Cancellation and
	// Rapid Reset CVEs. For more information see:
	// - https://github.com/advisories/GHSA-qppj-fm5r-hxr3
	// - https://github.com/advisories/GHSA-4374-p667-p6c8
	disableHTTP2 := func(c *tls.Config) {
		setupLog.Info("disabling http/2")
		c.NextProtos = []string{"http/1.1"}
	}

	if !enableHTTP2 {
		tlsOpts = append(tlsOpts, disableHTTP2)
	}

	var webhookServer webhook.Server
	if enableWebhooks {
		webhookTLSOpts := tlsOpts
		webhookServerOptions := webhook.Options{
			TLSOpts: webhookTLSOpts,
		}

		if webhookCertPath != "" {
			setupLog.Info("Initializing webhook certificate watcher using provided certificates",
				"webhook-cert-path", webhookCertPath, "webhook-cert-name", webhookCertName, "webhook-cert-key", webhookCertKey)

			webhookServerOptions.CertDir = webhookCertPath
			webhookServerOptions.CertName = webhookCertName
			webhookServerOptions.KeyName = webhookCertKey
		}

		webhookServer = webhook.NewServer(webhookServerOptions)
	}

	// Metrics endpoint is enabled in 'config/default/kustomization.yaml'. The Metrics options configure the server.
	// More info:
	// - https://pkg.go.dev/sigs.k8s.io/controller-runtime@v0.22.4/pkg/metrics/server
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
		// https://pkg.go.dev/sigs.k8s.io/controller-runtime@v0.22.4/pkg/metrics/filters#WithAuthenticationAndAuthorization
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
	if metricsCertPath != "" {
		setupLog.Info("Initializing metrics certificate watcher using provided certificates",
			"metrics-cert-path", metricsCertPath, "metrics-cert-name", metricsCertName, "metrics-cert-key", metricsCertKey)

		metricsServerOptions.CertDir = metricsCertPath
		metricsServerOptions.CertName = metricsCertName
		metricsServerOptions.KeyName = metricsCertKey
	}

	mgrOpts := ctrl.Options{
		Scheme:                 scheme,
		Metrics:                metricsServerOptions,
		HealthProbeBindAddress: probeAddr,
		LeaderElection:         enableLeaderElection,
		LeaderElectionID:       "c662f7f5.firebolt.io",
	}

	if enableWebhooks {
		mgrOpts.WebhookServer = webhookServer
	}

	watchNamespaces := parseNamespaces(watchNamespacesArg)
	scopeManagerCache(&mgrOpts, watchNamespaces, watchSelector)

	mgr, err := ctrl.NewManager(ctrl.GetConfigOrDie(), mgrOpts)
	if err != nil {
		setupLog.Error(err, "unable to start manager")
		os.Exit(1)
	}

	var engineMetrics fireboltmetrics.EngineRecorder = fireboltmetrics.NoOpEngineRecorder{}
	var instanceMetrics fireboltmetrics.InstanceRecorder = fireboltmetrics.NoOpInstanceRecorder{}
	if metricsAddr != "0" {
		engineMetrics = fireboltmetrics.NewEngineRecorder()
		instanceMetrics = fireboltmetrics.NewInstanceRecorder()
	}

	// Wake-on-zero. The tracker polls each gateway's read-only wake agent
	// and caches the per-engine demand it reports; the engine reconciler
	// reads that cache and does the scaling. Nothing in a gateway pod ever
	// writes to the API, which is the point of the arrangement. Without an
	// agent image there is no agent to poll, so wake stays off and autoStop
	// behaves exactly as it did before the feature existed.
	wakeDemand, err := setupWakeDemand(mgr, wakeAgentImage, watchNamespaces)
	if err != nil {
		setupLog.Error(err, "unable to register wake demand tracker")
		os.Exit(1)
	}

	if err := (&controller.FireboltEngineReconciler{
		Client:          mgr.GetClient(),
		APIReader:       mgr.GetAPIReader(),
		Scheme:          mgr.GetScheme(),
		MetricsRecorder: engineMetrics,
		ResourceBounds:  engineBounds,
		WakeDemand:      wakeDemand,
	}).SetupWithManager(mgr); err != nil {
		setupLog.Error(err, "unable to create controller", "controller", "FireboltEngine")
		os.Exit(1)
	}

	if err := (&controller.FireboltInstanceReconciler{
		Client:                 mgr.GetClient(),
		Scheme:                 mgr.GetScheme(),
		MetricsRecorder:        instanceMetrics,
		GatewayWakeClusterRole: gatewayWakeClusterRole,

		WakeAgentImage:           wakeAgentImage,
		WakeAgentImagePullPolicy: corev1.PullPolicy(wakeAgentImagePullPolicy),
	}).SetupWithManager(mgr); err != nil {
		setupLog.Error(err, "unable to create controller", "controller", "FireboltInstance")
		os.Exit(1)
	}

	if err := (&controller.FireboltEngineClassReconciler{
		Client: mgr.GetClient(),
		Reader: mgr.GetAPIReader(),
		Scheme: mgr.GetScheme(),
	}).SetupWithManager(mgr); err != nil {
		setupLog.Error(err, "unable to create controller", "controller", "FireboltEngineClass")
		os.Exit(1)
	}
	if err := (&controller.FireboltEnginePresetReconciler{
		Client: mgr.GetClient(),
		Reader: mgr.GetAPIReader(),
		Scheme: mgr.GetScheme(),
	}).SetupWithManager(mgr); err != nil {
		setupLog.Error(err, "unable to create controller", "controller", "FireboltEnginePreset")
		os.Exit(1)
	}
	if enableWebhooks {
		if err := setupAdmissionWebhooks(mgr, &engineBounds); err != nil {
			setupLog.Error(err, "unable to create webhooks")
			os.Exit(1)
		}
	}

	if err := mgr.Add(&telemetry.Reporter{
		Client:          mgr.GetClient(),
		Config:          mgr.GetConfig(),
		OperatorVersion: version,
		Endpoint:        telemetryEndpoint,
		Enabled:         telemetryEnabled,
	}); err != nil {
		setupLog.Error(err, "unable to register telemetry reporter")
		os.Exit(1)
	}
	// +kubebuilder:scaffold:builder

	if err := mgr.AddHealthzCheck("healthz", healthz.Ping); err != nil {
		setupLog.Error(err, "unable to set up health check")
		os.Exit(1)
	}
	if err := mgr.AddReadyzCheck("readyz", healthz.Ping); err != nil {
		setupLog.Error(err, "unable to set up ready check")
		os.Exit(1)
	}

	setupLog.Info("starting manager", "version", version)
	if err := mgr.Start(ctrl.SetupSignalHandler()); err != nil {
		setupLog.Error(err, "problem running manager")
		os.Exit(1)
	}
}

// zapLoggerOpts builds controller-runtime zap options. Production defaults apply
// when --zap-encoder/--zap-log-level/--zap-stacktrace-level are omitted; pass
// --zap-devel for local console output. Timestamps are always RFC3339.
func zapLoggerOpts(flags zap.Options) []zap.Opts {
	opts := []zap.Opts{
		zap.UseFlagOptions(&flags),
		func(o *zap.Options) {
			o.TimeEncoder = zapcore.RFC3339TimeEncoder
		},
	}
	if flags.Development {
		return opts
	}
	if flags.NewEncoder == nil {
		opts = append(opts, zap.JSONEncoder())
	}
	if flags.Level == nil {
		lvl := uberzap.NewAtomicLevelAt(zapcore.InfoLevel)
		opts = append(opts, zap.Level(&lvl))
	}
	if flags.StacktraceLevel == nil {
		lvl := uberzap.NewAtomicLevelAt(zapcore.ErrorLevel)
		opts = append(opts, zap.StacktraceLevel(&lvl))
	}
	return opts
}

// parseEngineResourceBounds turns the three --engine-max-* flag strings
// into a single EngineResourceBounds value. Each input is parsed as a
// Kubernetes resource.Quantity; an empty string leaves the matching field
// at the zero quantity, which the validator interprets as "no bound".
// A non-empty but malformed value returns an error so the operator fails
// fast at startup instead of silently dropping the bound.
func parseEngineResourceBounds(cpu, memory, ephemeral string) (computev1alpha1.EngineResourceBounds, error) {
	var bounds computev1alpha1.EngineResourceBounds
	if cpu != "" {
		q, err := resource.ParseQuantity(cpu)
		if err != nil {
			return bounds, fmt.Errorf("--engine-max-cpu=%q: %w", cpu, err)
		}
		bounds.MaxCPU = q
	}
	if memory != "" {
		q, err := resource.ParseQuantity(memory)
		if err != nil {
			return bounds, fmt.Errorf("--engine-max-memory=%q: %w", memory, err)
		}
		bounds.MaxMemory = q
	}
	if ephemeral != "" {
		q, err := resource.ParseQuantity(ephemeral)
		if err != nil {
			return bounds, fmt.Errorf("--engine-max-ephemeral-storage=%q: %w", ephemeral, err)
		}
		bounds.MaxEphemeralStorage = q
	}
	return bounds, nil
}

// parseNamespaces splits a comma-separated namespace list into a clean
// slice. Whitespace around entries is tolerated; empty entries are
// dropped, so values like " a , b ," produce []string{"a", "b"}. An
// empty input returns a nil slice, which the caller treats as
// "cluster-wide" (no DefaultNamespaces, watch every namespace).
func parseNamespaces(s string) []string {
	if s == "" {
		return nil
	}
	parts := strings.Split(s, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if trimmed := strings.TrimSpace(p); trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}

// scopeManagerCache narrows the manager cache to the enumerated
// namespaces (--namespaces) and to the Firebolt CRs matching the watch
// label selector (--watch-label-selector). The two compose: ByObject
// entries with nil Namespaces inherit DefaultNamespaces, so a scoped
// install can additionally filter its CRs by label.
//
// The selector is applied as per-type ByObject entries rather than
// cache.Options.DefaultLabelSelector: it decides which Firebolt CRs
// this install adopts. Everything else the reconcilers read through
// the cache — child StatefulSets/Services/ConfigMaps,
// cert-manager-produced TLS and signing-key Secrets, external Postgres
// credential Secrets — carries labels this operator does not control,
// so a cache-wide selector would silently hide those objects and wedge
// every reconcile behind not-found errors.
//
// ClusterFireboltEngineClass is deliberately not in ByObject either.
// The cluster-scoped provisioning configuration is not an adoptable CR: no controller
// reconciles it, and one object is meant to serve every install in the
// cluster, which it cannot do if each install demands its own label on
// it. Filtering it would also split admission from reconcile — the
// FireboltEngine validator resolves the class through mgr.GetAPIReader
// (live, unfiltered), so an engine naming an unlabeled shared cluster class would
// be admitted and then never render, the reconciler's cached Get
// returning NotFound forever. Leaving the type out keeps both paths
// reading the same catalog.
//
// The selector partitions adoption between installs, and the deployment
// contract is that CRs referencing each other (an engine and the
// instance or engine class it points at) are labeled as a unit, never
// split across the selector. Fleet-level progress gates (auth-rotation
// convergence, fleet TLS state, CA-bundle maintenance) deliberately
// evaluate only adopted engines: under a split pair the mislabeled CR
// harms only itself, and a correctly labeled instance is never wedged
// behind an engine this install cannot reconcile. The one fleet read
// that must not trust the narrowed cache is the engine-class deletion
// guard — releasing a finalizer is irreversible — so it counts bound
// engines against the live API state instead (see
// FireboltEngineClassReconciler.Reader).
func scopeManagerCache(mgrOpts *ctrl.Options, watchNamespaces []string, watchSelector labels.Selector) {
	if len(watchNamespaces) > 0 {
		defaults := make(map[string]cache.Config, len(watchNamespaces))
		for _, ns := range watchNamespaces {
			defaults[ns] = cache.Config{}
		}
		mgrOpts.Cache.DefaultNamespaces = defaults
		setupLog.Info("manager cache scoped to enumerated namespaces", "namespaces", watchNamespaces)
	}
	if watchSelector != nil {
		mgrOpts.Cache.ByObject = map[client.Object]cache.ByObject{
			&computev1alpha1.FireboltEngine{}:       {Label: watchSelector},
			&computev1alpha1.FireboltInstance{}:     {Label: watchSelector},
			&computev1alpha1.FireboltEngineClass{}:  {Label: watchSelector},
			&computev1alpha1.FireboltEnginePreset{}: {Label: watchSelector},
		}
		setupLog.Info("manager cache restricted to Firebolt CRs matching label selector", "selector", watchSelector.String())
	}
}

// parseWatchLabelSelector turns the --watch-label-selector flag string
// into a labels.Selector. An empty input returns a nil selector, which
// the caller treats as "no restriction" (cache every Firebolt CR). A
// non-empty but malformed value returns an error so the operator fails
// fast at startup instead of silently watching everything.
func parseWatchLabelSelector(s string) (labels.Selector, error) {
	if s == "" {
		return nil, nil
	}
	sel, err := labels.Parse(s)
	if err != nil {
		return nil, fmt.Errorf("--watch-label-selector=%q: %w", s, err)
	}
	return sel, nil
}

// setupAdmissionWebhooks registers every validating webhook. Extracted
// from main so adding a CRD does not push main past the cyclomatic
// complexity cap.
func setupAdmissionWebhooks(mgr ctrl.Manager, engineBounds *computev1alpha1.EngineResourceBounds) error {
	if err := computev1alpha1.SetupFireboltInstanceWebhookWithManager(mgr); err != nil {
		return fmt.Errorf("webhook FireboltInstance: %w", err)
	}
	if err := computev1alpha1.SetupFireboltEngineClassWebhookWithManager(mgr); err != nil {
		return fmt.Errorf("webhook FireboltEngineClass: %w", err)
	}
	if err := computev1alpha1.SetupFireboltEnginePresetWebhookWithManager(mgr); err != nil {
		return fmt.Errorf("webhook FireboltEnginePreset: %w", err)
	}
	if err := computev1alpha1.SetupClusterFireboltEngineClassWebhookWithManager(mgr); err != nil {
		return fmt.Errorf("webhook ClusterFireboltEngineClass: %w", err)
	}
	if err := computev1alpha1.SetupFireboltEngineWebhookWithManager(mgr, engineBounds); err != nil {
		return fmt.Errorf("webhook FireboltEngine: %w", err)
	}
	return nil
}
