package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"

	extapi "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	"k8s.io/client-go/rest"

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
	exporter, err := prometheus.New()
	if err != nil {
		return fmt.Errorf("failed to create prometheus exporter: %w", err)
	}

	provider := sdkmetric.NewMeterProvider(sdkmetric.WithReader(exporter))
	otel.SetMeterProvider(provider)

	return nil
}

type gigahostDNSProviderSolver struct{}

type gigahostDNSProviderConfig struct {
	APIToken           string                   `json:"apiToken"`
	APITokenSecretRef  cmmeta.SecretKeySelector `json:"apiTokenSecretRef"`
	TTL                int                      `json:"ttl,omitempty"`
	PropagationTimeout int                      `json:"propagationTimeout,omitempty"`
}

func (c *gigahostDNSProviderSolver) Name() string {
	return providerName
}

func (c *gigahostDNSProviderSolver) Present(ch *v1alpha1.ChallengeRequest) error {
	ctx := context.Background()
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
	ctx := context.Background()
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
	return nil
}

func (c *gigahostDNSProviderSolver) getAPIToken(ch *v1alpha1.ChallengeRequest, cfg *gigahostDNSProviderConfig) (string, error) {
	if cfg.APIToken != "" {
		return cfg.APIToken, nil
	}

	if cfg.APITokenSecretRef.Name == "" {
		return "", fmt.Errorf("neither apiToken nor apiTokenSecretRef is set")
	}

	sec, err := loadSecret(ch.ResourceNamespace, cfg.APITokenSecretRef.Name)
	if err != nil {
		return "", fmt.Errorf("failed to load secret %s/%s: %w",
			ch.ResourceNamespace, cfg.APITokenSecretRef.Name, err)
	}

	key := cfg.APITokenSecretRef.Key
	if key == "" {
		key = "api-token"
	}

	token, ok := sec[key]
	if !ok {
		return "", fmt.Errorf("key %s not found in secret %s/%s",
			key, ch.ResourceNamespace, cfg.APITokenSecretRef.Name)
	}

	return string(token), nil
}

func (c *gigahostDNSProviderSolver) extractRecordName(fqdn, zone string) string {
	if idx := len(fqdn) - len(zone); idx > 0 {
		return fqdn[:idx-1]
	}
	return "@"
}

func (c *gigahostDNSProviderSolver) extractZoneName(zone string) string {
	if len(zone) > 0 && zone[len(zone)-1] == '.' {
		return zone[:len(zone)-1]
	}
	return zone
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

func loadSecret(namespace, name string) (map[string][]byte, error) {
	// This is a simplified version. In production, you would use the Kubernetes client
	// to fetch the secret. For now, we'll return an error as the actual implementation
	// requires the Kubernetes client to be properly initialized in the Initialize method.
	return nil, fmt.Errorf("secret loading not yet implemented - use Initialize method to set up K8s client")
}
