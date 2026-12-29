package main

import (
	"context"
	"testing"

	"github.com/cert-manager/cert-manager/pkg/acme/webhook/apis/acme/v1alpha1"
	"go.opentelemetry.io/otel"
	corev1 "k8s.io/api/core/v1"
	extapi "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes/fake"
	"k8s.io/component-base/metrics/legacyregistry"
)

func TestExtractRecordName(t *testing.T) {
	tests := []struct {
		name string
		fqdn string
		zone string
		want string
	}{
		{
			name: "subdomain challenge",
			fqdn: "_acme-challenge.example.com.",
			zone: "example.com.",
			want: "_acme-challenge",
		},
		{
			name: "root domain challenge",
			fqdn: "example.com.",
			zone: "example.com.",
			want: "@",
		},
		{
			name: "nested subdomain",
			fqdn: "_acme-challenge.sub.example.com.",
			zone: "example.com.",
			want: "_acme-challenge.sub",
		},
		{
			name: "names without trailing dots",
			fqdn: "_acme-challenge.example.com",
			zone: "example.com",
			want: "_acme-challenge",
		},
		{
			name: "zone does not match",
			fqdn: "_acme-challenge.example.net.",
			zone: "example.com.",
			want: "@",
		},
		{
			name: "empty zone",
			fqdn: "_acme-challenge.example.com.",
			zone: "",
			want: "@",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			solver := &gigahostDNSProviderSolver{}
			if got := solver.extractRecordName(tt.fqdn, tt.zone); got != tt.want {
				t.Errorf("extractRecordName() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestExtractZoneName(t *testing.T) {
	tests := []struct {
		name string
		zone string
		want string
	}{
		{name: "zone with trailing dot", zone: "example.com.", want: "example.com"},
		{name: "zone without trailing dot", zone: "example.com", want: "example.com"},
		{name: "empty zone", zone: "", want: ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			solver := &gigahostDNSProviderSolver{}
			if got := solver.extractZoneName(tt.zone); got != tt.want {
				t.Errorf("extractZoneName() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestLoadConfig(t *testing.T) {
	cfg, err := loadConfig(&extapi.JSON{Raw: []byte(`{"apiTokenSecretRef":{"name":"gigahost-api-token","key":"token"},"ttl":60}`)})
	if err != nil {
		t.Fatalf("loadConfig() error = %v", err)
	}
	if cfg.APITokenSecretRef.Name != "gigahost-api-token" || cfg.APITokenSecretRef.Key != "token" || cfg.TTL != 60 {
		t.Fatalf("loadConfig() = %#v, want secret reference and TTL 60", cfg)
	}

	if _, err := loadConfig(&extapi.JSON{Raw: []byte(`{"ttl":`)}); err == nil {
		t.Error("loadConfig() expected an error for invalid JSON")
	}
}

func TestGetAPIToken(t *testing.T) {
	t.Run("inline token", func(t *testing.T) {
		solver := &gigahostDNSProviderSolver{}
		cfg := &gigahostDNSProviderConfig{APIToken: "inline-token"}

		got, err := solver.getAPIToken(&v1alpha1.ChallengeRequest{}, cfg)
		if err != nil {
			t.Fatalf("getAPIToken() error = %v", err)
		}
		if got != "inline-token" {
			t.Errorf("getAPIToken() = %q, want inline-token", got)
		}
	})

	t.Run("secret in resource namespace", func(t *testing.T) {
		secret := &corev1.Secret{
			ObjectMeta: metav1.ObjectMeta{Name: "gigahost-api-token", Namespace: "tenant-a"},
			Data:       map[string][]byte{"api-token": []byte("secret-token")},
		}
		solver := &gigahostDNSProviderSolver{kubeClient: fake.NewClientset(secret)}
		cfg := &gigahostDNSProviderConfig{}
		cfg.APITokenSecretRef.Name = "gigahost-api-token"
		ch := &v1alpha1.ChallengeRequest{ResourceNamespace: "tenant-a"}

		got, err := solver.getAPIToken(ch, cfg)
		if err != nil {
			t.Fatalf("getAPIToken() error = %v", err)
		}
		if got != "secret-token" {
			t.Errorf("getAPIToken() = %q, want secret-token", got)
		}
	})

	t.Run("uninitialized client", func(t *testing.T) {
		solver := &gigahostDNSProviderSolver{}
		cfg := &gigahostDNSProviderConfig{}
		cfg.APITokenSecretRef.Name = "gigahost-api-token"

		if _, err := solver.getAPIToken(&v1alpha1.ChallengeRequest{}, cfg); err == nil {
			t.Error("getAPIToken() expected an error for an uninitialized client")
		}
	})
}

func TestSetupOTELExposesMetrics(t *testing.T) {
	if err := setupOTEL(); err != nil {
		t.Fatalf("setupOTEL() error = %v", err)
	}

	counter, err := otel.Meter("gigahost-test").Int64Counter("gigahost_test_counter")
	if err != nil {
		t.Fatalf("failed to create test counter: %v", err)
	}
	counter.Add(context.Background(), 1)

	families, err := legacyregistry.DefaultGatherer.Gather()
	if err != nil {
		t.Fatalf("failed to gather metrics: %v", err)
	}
	for _, family := range families {
		if family.GetName() == "gigahost_test_counter_total" {
			return
		}
	}
	t.Error("gigahost_test_counter_total was not exposed by the serving registry")
}
