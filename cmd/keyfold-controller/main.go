// SPDX-License-Identifier: Apache-2.0

// Command keyfold-controller runs a Kubernetes controller for the
// GitSecret CRD (api/v1alpha1): it decrypts GitSecret objects into plain
// Secrets using its own GPG private key, imported once at startup into an
// isolated GNUPGHOME. See
// internal/controller for the reconcile logic and
// docs/security/design-rationale.md for why the CRD/controller is the
// project's Kubernetes integration.
package main

import (
	"context"
	"flag"
	"fmt"
	"k8s.io/apimachinery/pkg/labels"
	"net/http"
	"os"
	"strings"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	utilruntime "k8s.io/apimachinery/pkg/util/runtime"
	"k8s.io/client-go/discovery"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/cache"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
	"sigs.k8s.io/controller-runtime/pkg/healthz"
	"sigs.k8s.io/controller-runtime/pkg/log/zap"
	"sigs.k8s.io/controller-runtime/pkg/manager"
	"sigs.k8s.io/controller-runtime/pkg/metrics/server"
	crwebhook "sigs.k8s.io/controller-runtime/pkg/webhook"

	gitsecretv1alpha1 "github.com/OpScaleHub/keyfold/api/v1alpha1"
	"github.com/OpScaleHub/keyfold/internal/controller"
	"github.com/OpScaleHub/keyfold/internal/gpgutil"
	"github.com/OpScaleHub/keyfold/internal/metricsauth"
	gswebhook "github.com/OpScaleHub/keyfold/internal/webhook"
)

var version = "dev"

var scheme = runtime.NewScheme()

func init() {
	utilruntime.Must(clientgoscheme.AddToScheme(scheme))
	utilruntime.Must(gitsecretv1alpha1.AddToScheme(scheme))
}

func main() {
	os.Exit(run(os.Args[1:], os.Environ()))
}

func run(args []string, environ []string) int {
	fs := flag.NewFlagSet("keyfold-controller", flag.ContinueOnError)
	metricsAddr := fs.String("metrics-bind-address", ":8443", "address the metrics endpoint binds to (env METRICS_BIND_ADDRESS)")
	metricsSecure := fs.Bool("metrics-secure", true, "serve metrics over HTTPS behind Kubernetes authn/authz (TokenReview + SubjectAccessReview); false serves plain, unauthenticated HTTP (env METRICS_SECURE=false)")
	healthAddr := fs.String("health-probe-bind-address", ":8081", "address the liveness/readiness probe endpoint binds to (env HEALTH_PROBE_BIND_ADDRESS)")
	leaderElect := fs.Bool("leader-elect", false, "enable leader election so only one replica reconciles at a time (env LEADER_ELECT)")
	watchNamespaces := fs.String("watch-namespaces", "", "comma-separated namespaces to confine the cache and reconciler to (env WATCH_NAMESPACES); empty watches all namespaces")
	gpgPrivateKeyFile := fs.String("gpg-private-key-file", "", "path to this controller's armored GPG private key, imported at startup (env GPG_PRIVATE_KEY_FILE)")
	printPublicKey := fs.Bool("print-public-key", false, "import the key, print its fingerprint and armored PUBLIC key to stdout, and exit (for handing to whoever seals GitSecrets to this controller)")
	enableWebhook := fs.Bool("enable-webhook", false, "serve the GitSecret validating admission webhook (env ENABLE_WEBHOOK)")
	webhookService := fs.String("webhook-service", "keyfold-webhook", "name of the Service fronting the webhook, for the self-signed serving cert SAN (env WEBHOOK_SERVICE)")
	webhookConfigName := fs.String("webhook-config-name", "keyfold", "name of the ValidatingWebhookConfiguration to inject the self-signed CA into (env WEBHOOK_CONFIG_NAME)")
	webhookKeyring := fs.String("webhook-recipient-keyring", "", "name of a ConfigMap in POD_NAMESPACE whose keyring.yaml lists every allowed recipient with its public key; the webhook then verifies which keys each encryptedKey is really wrapped to (env WEBHOOK_RECIPIENT_KEYRING)")
	requirePersistentCA := fs.Bool("webhook-require-persistent-ca", false, "fail startup instead of falling back to a per-pod webhook CA when the CA Secret is unavailable; needed with more than one replica (env WEBHOOK_REQUIRE_PERSISTENT_CA)")
	defaultRequiredRoles := fs.String("webhook-default-required-roles", "", "comma-separated roles every GitSecret must include a recipient of, in namespaces without their own role annotations; needs --webhook-recipient-keyring (env WEBHOOK_DEFAULT_REQUIRED_ROLES)")
	defaultAllowedRoles := fs.String("webhook-default-allowed-roles", "", "comma-separated roles GitSecret recipients may have, in namespaces without their own role annotations; needs --webhook-recipient-keyring (env WEBHOOK_DEFAULT_ALLOWED_ROLES)")
	servePubKeyAddr := fs.String("serve-pubkey-address", "", "if set, serve GET /pubkey (this controller's fingerprint + armored public key) on this address, e.g. :8082 (env SERVE_PUBKEY_ADDRESS)")
	publishConfigMap := fs.String("publish-public-key-configmap", "", "if set, upsert a ConfigMap of this name (in POD_NAMESPACE) with the controller's fingerprint + public key and exit -- run as a one-shot Job (env PUBLISH_PUBLIC_KEY_CONFIGMAP)")
	showVersion := fs.Bool("version", false, "print version and exit")
	if err := fs.Parse(args); err != nil {
		return exitUsage
	}
	if *showVersion {
		fmt.Println("keyfold-controller", version)
		return 0
	}

	env := envMap(environ)
	gpgKeyPath := firstNonEmpty(*gpgPrivateKeyFile, env["GPG_PRIVATE_KEY_FILE"])
	if gpgKeyPath == "" {
		fmt.Fprintln(os.Stderr, "missing required configuration: --gpg-private-key-file/GPG_PRIVATE_KEY_FILE")
		return exitUsage
	}

	logger := zap.New(zap.UseDevMode(env["LOG_DEV_MODE"] == "true"))
	ctrl.SetLogger(logger)
	setupLog := ctrl.Log.WithName("setup")

	gpgKey, err := os.ReadFile(gpgKeyPath)
	if err != nil {
		setupLog.Error(err, "read GPG private key file", "path", gpgKeyPath)
		return exitError
	}

	// An isolated, process-private GNUPGHOME -- never the operator's own
	// keyring, and cleaned up on exit. The in-memory key bytes are zeroed
	// once imported.
	gnupgHome, err := os.MkdirTemp("", "keyfold-controller-gnupg-*")
	if err != nil {
		setupLog.Error(err, "create GNUPGHOME")
		return exitError
	}
	defer os.RemoveAll(gnupgHome)
	if err := os.Chmod(gnupgHome, 0o700); err != nil {
		setupLog.Error(err, "chmod GNUPGHOME")
		return exitError
	}
	os.Setenv("GNUPGHOME", gnupgHome)
	defer os.Unsetenv("GNUPGHOME") // belt-and-suspenders: the temp dir itself is already removed by the defer above; this just avoids leaving the env var pointing at a now-gone path for the rest of process teardown.

	if !gpgutil.Available() {
		setupLog.Error(nil, "gpg binary not found on PATH")
		return exitError
	}
	if err := gpgutil.ImportSecretKey(gpgKey); err != nil {
		setupLog.Error(err, "import GPG private key")
		return exitError
	}
	for i := range gpgKey {
		gpgKey[i] = 0
	}
	gpgKey = nil

	keys, err := gpgutil.ListSecretKeys()
	if err != nil || len(keys) == 0 {
		setupLog.Error(err, "list imported secret key")
		return exitError
	}
	ownFingerprint := keys[0].Fingerprint
	ownPubKey, err := gpgutil.ExportPublicKey(ownFingerprint)
	if err != nil {
		setupLog.Error(err, "export public key")
		return exitError
	}

	if *printPublicKey {
		fmt.Println(ownFingerprint)
		os.Stdout.Write(ownPubKey)
		return 0
	}

	if cmName := firstNonEmpty(*publishConfigMap, env["PUBLISH_PUBLIC_KEY_CONFIGMAP"]); cmName != "" {
		ns := firstNonEmpty(env["POD_NAMESPACE"], env["WEBHOOK_NAMESPACE"])
		if ns == "" {
			setupLog.Error(nil, "--publish-public-key-configmap needs POD_NAMESPACE set (downward API)")
			return exitError
		}
		if err := publishPubKeyConfigMap(cmName, ns, ownFingerprint, ownPubKey); err != nil {
			setupLog.Error(err, "publish public-key ConfigMap")
			return exitError
		}
		setupLog.Info("published public-key ConfigMap", "name", cmName, "namespace", ns, "fingerprint", ownFingerprint)
		return 0
	}

	webhookOn := *enableWebhook || env["ENABLE_WEBHOOK"] == "true"
	pubKeyAddr := firstNonEmpty(*servePubKeyAddr, env["SERVE_PUBKEY_ADDRESS"])

	mgrOpts := ctrl.Options{
		Scheme:                 scheme,
		Metrics:                metricsOptions(*metricsAddr, *metricsSecure && env["METRICS_SECURE"] != "false"),
		HealthProbeBindAddress: *healthAddr,
		LeaderElection:         *leaderElect,
		LeaderElectionID:       "keyfold-controller.keyfold.opscalehub.io",
	}

	// Only cache the Secrets this controller writes, never every Secret in
	// the (watched) cluster: the informer would otherwise hold every
	// Secret's plaintext in memory (threat T9).
	mgrOpts.Cache = cache.Options{ByObject: map[client.Object]cache.ByObject{
		&corev1.Secret{}: {Label: labels.SelectorFromSet(labels.Set{controller.ManagedByLabel: controller.ManagedByValue})},
	}}
	if nsList := parseWatchNamespaces(firstNonEmpty(*watchNamespaces, env["WATCH_NAMESPACES"])); len(nsList) > 0 {
		defaults := make(map[string]cache.Config, len(nsList))
		for _, ns := range nsList {
			defaults[ns] = cache.Config{}
		}
		mgrOpts.Cache.DefaultNamespaces = defaults
		setupLog.Info("cache confined to namespaces", "namespaces", nsList)
	}

	var webhookCerts *gswebhook.Certs
	if webhookOn {
		svc := firstNonEmpty(env["WEBHOOK_SERVICE"], *webhookService)
		ns := firstNonEmpty(env["POD_NAMESPACE"], env["WEBHOOK_NAMESPACE"])
		if ns == "" {
			setupLog.Error(nil, "webhook enabled but no namespace: set POD_NAMESPACE (downward API) or WEBHOOK_NAMESPACE")
			return exitError
		}
		// Keep the CA in a Secret so every restart signs its serving cert
		// with the CA already in the caBundle: no window in which admission
		// fails TLS while the new pod waits for the leader lease. Without
		// access to that Secret, fall back to a per-pod CA.
		caSecret := firstNonEmpty(env["WEBHOOK_CA_SECRET"], firstNonEmpty(env["WEBHOOK_CONFIG_NAME"], *webhookConfigName)+"-webhook-ca")
		webhookCerts, err = persistentWebhookCerts(svc, ns, caSecret)
		if err != nil && (*requirePersistentCA || env["WEBHOOK_REQUIRE_PERSISTENT_CA"] == "true") {
			setupLog.Error(err, "webhook CA Secret unavailable, and a per-pod CA would not be trusted with more than one replica", "secret", ns+"/"+caSecret)
			return exitError
		}
		if err != nil {
			setupLog.Error(err, "webhook CA Secret unavailable; using a per-pod CA (admission fails TLS after each restart until the new CA is injected)", "secret", ns+"/"+caSecret)
			webhookCerts, err = gswebhook.GenerateCerts(svc, ns)
		} else {
			setupLog.Info("webhook serving cert signed by the persisted CA", "secret", ns+"/"+caSecret)
		}
		if err != nil {
			setupLog.Error(err, "generate webhook serving cert")
			return exitError
		}
		defer os.RemoveAll(webhookCerts.CertDir)
		mgrOpts.WebhookServer = crwebhook.NewServer(crwebhook.Options{
			Port:    9443,
			CertDir: webhookCerts.CertDir,
		})
	}

	mgr, err := ctrl.NewManager(ctrl.GetConfigOrDie(), mgrOpts)
	if err != nil {
		setupLog.Error(err, "unable to start manager")
		return exitError
	}

	if err := (&controller.GitSecretReconciler{Client: mgr.GetClient(), Reader: mgr.GetAPIReader()}).SetupWithManager(mgr); err != nil {
		setupLog.Error(err, "unable to create controller", "controller", "GitSecret")
		return exitError
	}

	if webhookOn {
		kr := firstNonEmpty(*webhookKeyring, env["WEBHOOK_RECIPIENT_KEYRING"])
		var reqRoles, allowRoles []string
		if raw := firstNonEmpty(*defaultRequiredRoles, env["WEBHOOK_DEFAULT_REQUIRED_ROLES"]); raw != "" {
			if reqRoles, err = gswebhook.ParseRoles(raw, "--webhook-default-required-roles"); err != nil {
				setupLog.Error(err, "invalid default role policy")
				return exitError
			}
		}
		if raw := firstNonEmpty(*defaultAllowedRoles, env["WEBHOOK_DEFAULT_ALLOWED_ROLES"]); raw != "" {
			if allowRoles, err = gswebhook.ParseRoles(raw, "--webhook-default-allowed-roles"); err != nil {
				setupLog.Error(err, "invalid default role policy")
				return exitError
			}
		}
		if err := gswebhook.SetupWithManager(mgr, firstNonEmpty(env["POD_NAMESPACE"], env["WEBHOOK_NAMESPACE"]), kr, reqRoles, allowRoles); err != nil {
			setupLog.Error(err, "unable to set up validating webhook")
			return exitError
		}
		cfgName := firstNonEmpty(env["WEBHOOK_CONFIG_NAME"], *webhookConfigName)
		if err := mgr.Add(gswebhook.InjectCABundle(mgr, cfgName, webhookCerts.CAPEM)); err != nil {
			setupLog.Error(err, "unable to schedule caBundle injection")
			return exitError
		}
		setupLog.Info("validating webhook enabled", "path", gswebhook.WebhookPath, "recipientKeyring", kr, "defaultRequiredRoles", reqRoles, "defaultAllowedRoles", allowRoles)
	}

	if pubKeyAddr != "" {
		if err := mgr.Add(servePubKey(pubKeyAddr, ownFingerprint, ownPubKey)); err != nil {
			setupLog.Error(err, "unable to schedule pubkey server")
			return exitError
		}
		setupLog.Info("serving GET /pubkey", "address", pubKeyAddr, "fingerprint", ownFingerprint)
	}

	if err := mgr.AddHealthzCheck("healthz", healthz.Ping); err != nil {
		setupLog.Error(err, "unable to set up health check")
		return exitError
	}
	// Ready means able to do the job: the informer cache has synced, which
	// needs a reachable apiserver. A plain ping would report Ready for a pod
	// that cannot reach the API at all -- and with the webhook on, Services
	// would route admission calls to it.
	apiCheck, err := apiReachableCheck(mgr)
	if err != nil {
		setupLog.Error(err, "unable to set up apiserver ready check")
		return exitError
	}
	if err := mgr.AddReadyzCheck("apiserver", apiCheck); err != nil {
		setupLog.Error(err, "unable to set up ready check")
		return exitError
	}
	if err := mgr.AddReadyzCheck("informer-cache", cacheSyncedCheck(mgr)); err != nil {
		setupLog.Error(err, "unable to set up ready check")
		return exitError
	}
	if webhookOn {
		if err := mgr.AddReadyzCheck("webhook", mgr.GetWebhookServer().StartedChecker()); err != nil {
			setupLog.Error(err, "unable to set up webhook ready check")
			return exitError
		}
	}

	setupLog.Info("starting manager", "version", version, "fingerprint", ownFingerprint)
	if err := mgr.Start(ctrl.SetupSignalHandler()); err != nil {
		setupLog.Error(err, "problem running manager")
		return exitError
	}
	return 0
}

const (
	exitUsage = 2
	exitError = 1
)

// publishPubKeyConfigMap upserts a ConfigMap holding the controller's own
// fingerprint and armored public key, so sealers (or a keyring builder)
// can read it with kubectl without the controller having to serve HTTP.
// Intended to run as a one-shot Job.
func publishPubKeyConfigMap(name, namespace, fingerprint string, pub []byte) error {
	c, err := client.New(ctrl.GetConfigOrDie(), client.Options{Scheme: scheme})
	if err != nil {
		return fmt.Errorf("build client: %w", err)
	}
	cm := &corev1.ConfigMap{
		ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: namespace},
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	_, err = controllerutil.CreateOrUpdate(ctx, c, cm, func() error {
		cm.Data = map[string]string{
			"fingerprint": fingerprint,
			"publicKey":   string(pub),
		}
		return nil
	})
	return err
}

// servePubKey returns a manager.Runnable serving GET /pubkey -- the
// controller's own fingerprint on the first line, then its armored public
// key. Public data; no auth. Anything else 404s.
func servePubKey(addr, fingerprint string, pub []byte) manager.Runnable {
	body := append([]byte(fingerprint+"\n"), pub...)
	return manager.RunnableFunc(func(ctx context.Context) error {
		mux := http.NewServeMux()
		mux.HandleFunc("/pubkey", func(w http.ResponseWriter, r *http.Request) {
			if r.Method != http.MethodGet {
				http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
				return
			}
			w.Header().Set("Content-Type", "text/plain; charset=utf-8")
			w.Write(body)
		})
		srv := &http.Server{Addr: addr, Handler: mux, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second, WriteTimeout: 10 * time.Second, IdleTimeout: 60 * time.Second}
		go func() {
			<-ctx.Done()
			shutCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			_ = srv.Shutdown(shutCtx)
		}()
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			return err
		}
		return nil
	})
}

// metricsOptions serves /metrics over HTTPS behind the apiserver's
// TokenReview + SubjectAccessReview by default, so a scraper needs a token
// allowed to GET the /metrics non-resource URL; the serving cert is
// self-signed and generated in memory. secure=false keeps the old plain,
// unauthenticated HTTP endpoint as an explicit opt-out.
func metricsOptions(addr string, secure bool) server.Options {
	opts := server.Options{BindAddress: addr}
	if secure {
		opts.SecureServing = true
		opts.FilterProvider = metricsauth.FilterProvider
	}
	return opts
}

// apiReachableCheck is a readiness check that the apiserver answers
// GET /version (allowed for any authenticated identity) within 2s. The
// informer-cache check alone is not enough: if the apiserver is down when
// the controller starts, discovery fails, no informer is ever created, and
// "wait for cache sync" passes vacuously.
func apiReachableCheck(mgr manager.Manager) (healthz.Checker, error) {
	dc, err := discovery.NewDiscoveryClientForConfigAndClient(mgr.GetConfig(), mgr.GetHTTPClient())
	if err != nil {
		return nil, err
	}
	return func(req *http.Request) error {
		ctx, cancel := context.WithTimeout(req.Context(), 2*time.Second)
		defer cancel()
		if err := dc.RESTClient().Get().AbsPath("/version").Do(ctx).Error(); err != nil {
			return fmt.Errorf("apiserver unreachable: %w", err)
		}
		return nil
	}, nil
}

// cacheSyncedCheck is a readiness check that passes once the manager's
// informer cache has synced. It waits at most a second per probe.
func cacheSyncedCheck(mgr manager.Manager) healthz.Checker {
	return func(req *http.Request) error {
		ctx, cancel := context.WithTimeout(req.Context(), time.Second)
		defer cancel()
		if !mgr.GetCache().WaitForCacheSync(ctx) {
			return fmt.Errorf("informer cache not synced: the apiserver is unreachable or the controller is still starting")
		}
		return nil
	}
}

func envMap(environ []string) map[string]string {
	m := make(map[string]string, len(environ))
	for _, kv := range environ {
		k, v, ok := strings.Cut(kv, "=")
		if ok {
			m[k] = v
		}
	}
	return m
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if v != "" {
			return v
		}
	}
	return ""
}

// parseWatchNamespaces splits a comma-separated namespace list, trimming
// spaces and dropping empties. An empty or all-blank input returns nil,
// which the caller treats as "watch every namespace".
func parseWatchNamespaces(csv string) []string {
	var out []string
	for _, n := range strings.Split(csv, ",") {
		if n = strings.TrimSpace(n); n != "" {
			out = append(out, n)
		}
	}
	return out
}

// persistentWebhookCerts signs a serving cert with the CA kept in Secret
// namespace/name, creating that Secret on first start.
func persistentWebhookCerts(service, namespace, secret string) (*gswebhook.Certs, error) {
	c, err := client.New(ctrl.GetConfigOrDie(), client.Options{Scheme: scheme})
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	crt, key, err := gswebhook.LoadOrCreateCA(ctx, c, namespace, secret)
	if err != nil {
		return nil, err
	}
	return gswebhook.CertsFromCA(service, namespace, crt, key)
}
