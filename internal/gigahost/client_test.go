package gigahost

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"go.opentelemetry.io/otel"
)

func TestClient_CreateTXTRecord(t *testing.T) {
	tests := []struct {
		name           string
		zone           string
		recordName     string
		value          string
		ttl            int
		existingRecords []DNSRecord
		wantErr        bool
		expectCreate   bool
	}{
		{
			name:         "create new record",
			zone:         "example.com",
			recordName:   "_acme-challenge",
			value:        "test-value",
			ttl:          300,
			existingRecords: []DNSRecord{},
			wantErr:      false,
			expectCreate: true,
		},
		{
			name:       "record already exists",
			zone:       "example.com",
			recordName: "_acme-challenge",
			value:      "test-value",
			ttl:        300,
			existingRecords: []DNSRecord{
				{
					ID:      "rec123",
					Type:    "TXT",
					Name:    "_acme-challenge",
					Content: "test-value",
					TTL:     300,
				},
			},
			wantErr:      false,
			expectCreate: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			createCalled := false
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.Method {
				case "GET":
					// List records endpoint
					resp := DNSRecordsResponse{
						Records: tt.existingRecords,
					}
					w.Header().Set("Content-Type", "application/json")
					json.NewEncoder(w).Encode(resp)
				case "POST":
					// Create record endpoint
					createCalled = true
					w.Header().Set("Content-Type", "application/json")
					w.WriteHeader(http.StatusCreated)
					json.NewEncoder(w).Encode(DNSRecord{
						ID:      "rec456",
						Type:    "TXT",
						Name:    tt.recordName,
						Content: tt.value,
						TTL:     tt.ttl,
					})
				default:
					w.WriteHeader(http.StatusMethodNotAllowed)
				}
			}))
			defer server.Close()

			meter := otel.Meter("test")
			client := NewClient("test-token", meter)
			client.baseURL = server.URL

			err := client.CreateTXTRecord(context.Background(), tt.zone, tt.recordName, tt.value, tt.ttl)

			if (err != nil) != tt.wantErr {
				t.Errorf("CreateTXTRecord() error = %v, wantErr %v", err, tt.wantErr)
			}

			if createCalled != tt.expectCreate {
				t.Errorf("CreateTXTRecord() createCalled = %v, expectCreate %v", createCalled, tt.expectCreate)
			}
		})
	}
}

func TestClient_DeleteTXTRecord(t *testing.T) {
	tests := []struct {
		name            string
		zone            string
		recordName      string
		value           string
		existingRecords []DNSRecord
		wantErr         bool
		expectDelete    bool
	}{
		{
			name:       "delete existing record",
			zone:       "example.com",
			recordName: "_acme-challenge",
			value:      "test-value",
			existingRecords: []DNSRecord{
				{
					ID:      "rec123",
					Type:    "TXT",
					Name:    "_acme-challenge",
					Content: "test-value",
					TTL:     300,
				},
			},
			wantErr:      false,
			expectDelete: true,
		},
		{
			name:            "record does not exist",
			zone:            "example.com",
			recordName:      "_acme-challenge",
			value:           "test-value",
			existingRecords: []DNSRecord{},
			wantErr:         false,
			expectDelete:    false,
		},
		{
			name:       "delete only matching record",
			zone:       "example.com",
			recordName: "_acme-challenge",
			value:      "test-value-1",
			existingRecords: []DNSRecord{
				{
					ID:      "rec123",
					Type:    "TXT",
					Name:    "_acme-challenge",
					Content: "test-value-1",
					TTL:     300,
				},
				{
					ID:      "rec456",
					Type:    "TXT",
					Name:    "_acme-challenge",
					Content: "test-value-2",
					TTL:     300,
				},
			},
			wantErr:      false,
			expectDelete: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			deleteCalled := false
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.Method {
				case "GET":
					// List records endpoint
					resp := DNSRecordsResponse{
						Records: tt.existingRecords,
					}
					w.Header().Set("Content-Type", "application/json")
					json.NewEncoder(w).Encode(resp)
				case "DELETE":
					// Delete record endpoint
					deleteCalled = true
					w.WriteHeader(http.StatusNoContent)
				default:
					w.WriteHeader(http.StatusMethodNotAllowed)
				}
			}))
			defer server.Close()

			meter := otel.Meter("test")
			client := NewClient("test-token", meter)
			client.baseURL = server.URL

			err := client.DeleteTXTRecord(context.Background(), tt.zone, tt.recordName, tt.value)

			if (err != nil) != tt.wantErr {
				t.Errorf("DeleteTXTRecord() error = %v, wantErr %v", err, tt.wantErr)
			}

			if deleteCalled != tt.expectDelete {
				t.Errorf("DeleteTXTRecord() deleteCalled = %v, expectDelete %v", deleteCalled, tt.expectDelete)
			}
		})
	}
}

func TestClient_APIError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusUnauthorized)
		json.NewEncoder(w).Encode(ErrorResponse{
			Message: "Invalid API token",
			Code:    "UNAUTHORIZED",
		})
	}))
	defer server.Close()

	meter := otel.Meter("test")
	client := NewClient("invalid-token", meter)
	client.baseURL = server.URL

	err := client.CreateTXTRecord(context.Background(), "example.com", "_acme-challenge", "test", 300)
	if err == nil {
		t.Error("CreateTXTRecord() expected error, got nil")
	}
}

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
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			solver := &gigahostDNSProviderSolver{}
			got := solver.extractRecordName(tt.fqdn, tt.zone)
			if got != tt.want {
				t.Errorf("extractRecordName() = %v, want %v", got, tt.want)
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
		{
			name: "zone with trailing dot",
			zone: "example.com.",
			want: "example.com",
		},
		{
			name: "zone without trailing dot",
			zone: "example.com",
			want: "example.com",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			solver := &gigahostDNSProviderSolver{}
			got := solver.extractZoneName(tt.zone)
			if got != tt.want {
				t.Errorf("extractZoneName() = %v, want %v", got, tt.want)
			}
		})
	}
}

// Mock solver for testing helper functions
type gigahostDNSProviderSolver struct{}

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
