package main

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"

	extapi "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
	"k8s.io/component-base/metrics/legacyregistry"

	"github.com/cert-manager/cert-manager/pkg/acme/webhook"
	"github.com/cert-manager/cert-manager/pkg/acme/webhook/apis/acme/v1alpha1"
	"github.com/cert-manager/cert-manager/pkg/acme/webhook/cmd"
	cmmeta "github.com/cert-manager/cert-manager/pkg/apis/meta/v1"
	"github.com/eskaufel/certman-giga/internal/gigahost"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/exporters/prometheus"
	"go.opentelemetry.io/otel/metric"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/trace"
)

const (
	providerName = "gigahost"
)

var (
	GroupName = os.Getenv("GROUP_NAME")
	tracer    trace.Tracer
	meter     metric.Meter
)

func init() {
	if GroupName == "" {
		GroupName = "acme.gigahost.no"
	}
}

func main() {
	if err := setupOTEL(); err != nil {
		panic(fmt.Sprintf("failed to setup OTEL: %v", err))
	}

	tracer = otel.Tracer("gigahost-webhook")
	meter = otel.Meter("gigahost-webhook")

	cmd.RunWebhookServer(GroupName,
		&gigahostDNSProviderSolver{},
	)
}

func setupOTEL() error {
	// Set up Prometheus exporter for metrics
	exporter, err := prometheus.New(prometheus.WithRegisterer(legacyregistry.Registerer()))
	if err != nil {
		return fmt.Errorf("failed to create prometheus exporter: %w", err)
	}

	provider := sdkmetric.NewMeterProvider(sdkmetric.WithReader(exporter))
	otel.SetMeterProvider(provider)

	return nil
}

type gigahostDNSProviderSolver struct {
	kubeClient kubernetes.Interface
}

var _ webhook.Solver = (*gigahostDNSProviderSolver)(nil)

type gigahostDNSProviderConfig struct {
	APIToken          string                   `json:"apiToken"`
	APITokenSecretRef cmmeta.SecretKeySelector `json:"apiTokenSecretRef"`
	TTL               int                      `json:"ttl,omitempty"`
}

func (c *gigahostDNSProviderSolver) Name() string {
	return providerName
}

func (c *gigahostDNSProviderSolver) Present(ch *v1alpha1.ChallengeRequest) error {
	ctx := ch.Context()
	ctx, span := tracer.Start(ctx, "Present")
	defer span.End()

	cfg, err := loadConfig(ch.Config)
	if err != nil {
		return fmt.Errorf("failed to load config: %w", err)
	}

	apiToken, err := c.getAPIToken(ch, cfg)
	if err != nil {
		return fmt.Errorf("failed to get API token: %w", err)
	}

	client := gigahost.NewClient(apiToken, meter)

	recordName := c.extractRecordName(ch.ResolvedFQDN, ch.ResolvedZone)
	zoneName := c.extractZoneName(ch.ResolvedZone)

	ttl := 300
	if cfg.TTL > 0 {
		ttl = cfg.TTL
	}

	if err := client.CreateTXTRecord(ctx, zoneName, recordName, ch.Key, ttl); err != nil {
		return fmt.Errorf("failed to create TXT record: %w", err)
	}

	return nil
}

func (c *gigahostDNSProviderSolver) CleanUp(ch *v1alpha1.ChallengeRequest) error {
	ctx := ch.Context()
	ctx, span := tracer.Start(ctx, "CleanUp")
	defer span.End()

	cfg, err := loadConfig(ch.Config)
	if err != nil {
		return fmt.Errorf("failed to load config: %w", err)
	}

	apiToken, err := c.getAPIToken(ch, cfg)
	if err != nil {
		return fmt.Errorf("failed to get API token: %w", err)
	}

	client := gigahost.NewClient(apiToken, meter)

	recordName := c.extractRecordName(ch.ResolvedFQDN, ch.ResolvedZone)
	zoneName := c.extractZoneName(ch.ResolvedZone)

	if err := client.DeleteTXTRecord(ctx, zoneName, recordName, ch.Key); err != nil {
		return fmt.Errorf("failed to delete TXT record: %w", err)
	}

	return nil
}

func (c *gigahostDNSProviderSolver) Initialize(kubeClientConfig *rest.Config, stopCh <-chan struct{}) error {
	client, err := kubernetes.NewForConfig(kubeClientConfig)
	if err != nil {
		return fmt.Errorf("failed to create Kubernetes client: %w", err)
	}
	c.kubeClient = client
	return nil
}

func (c *gigahostDNSProviderSolver) getAPIToken(ch *v1alpha1.ChallengeRequest, cfg *gigahostDNSProviderConfig) (string, error) {
	if cfg.APIToken != "" {
		return cfg.APIToken, nil
	}

	if cfg.APITokenSecretRef.Name == "" {
		return "", fmt.Errorf("neither apiToken nor apiTokenSecretRef is set")
	}

	key := cfg.APITokenSecretRef.Key
	if key == "" {
		key = "api-token"
	}

	if c.kubeClient == nil {
		return "", fmt.Errorf("kubernetes client is not initialized")
	}

	secret, err := c.kubeClient.CoreV1().Secrets(ch.ResourceNamespace).Get(
		ch.Context(),
		cfg.APITokenSecretRef.Name,
		metav1.GetOptions{},
	)
	if err != nil {
		return "", fmt.Errorf("failed to get secret %s/%s: %w",
			ch.ResourceNamespace, cfg.APITokenSecretRef.Name, err)
	}

	token, ok := secret.Data[key]
	if !ok {
		return "", fmt.Errorf("key %s not found in secret %s/%s",
			key, ch.ResourceNamespace, cfg.APITokenSecretRef.Name)
	}

	return string(token), nil
}

func (c *gigahostDNSProviderSolver) extractRecordName(fqdn, zone string) string {
	fqdn = strings.TrimSuffix(fqdn, ".")
	zone = strings.TrimSuffix(zone, ".")
	if zone == "" || fqdn == zone {
		return "@"
	}

	suffix := "." + zone
	if strings.HasSuffix(fqdn, suffix) {
		return strings.TrimSuffix(fqdn, suffix)
	}
	return "@"
}

func (c *gigahostDNSProviderSolver) extractZoneName(zone string) string {
	return strings.TrimSuffix(zone, ".")
}

func loadConfig(cfgJSON *extapi.JSON) (*gigahostDNSProviderConfig, error) {
	cfg := &gigahostDNSProviderConfig{}
	if cfgJSON == nil {
		return cfg, nil
	}

	if err := json.Unmarshal(cfgJSON.Raw, cfg); err != nil {
		return nil, fmt.Errorf("failed to unmarshal config: %w", err)
	}

	return cfg, nil
}
