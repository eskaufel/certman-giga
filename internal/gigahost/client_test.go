package gigahost

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"go.opentelemetry.io/otel"
)

func TestClient_CreateTXTRecord(t *testing.T) {
	tests := []struct {
		name            string
		zone            string
		recordName      string
		value           string
		ttl             int
		existingRecords []DNSRecord
		wantErr         bool
		expectCreate    bool
	}{
		{
			name:            "create new record",
			zone:            "example.com",
			recordName:      "_acme-challenge",
			value:           "test-value",
			ttl:             300,
			existingRecords: []DNSRecord{},
			wantErr:         false,
			expectCreate:    true,
		},
		{
			name:       "record already exists",
			zone:       "example.com",
			recordName: "_acme-challenge",
			value:      "test-value",
			ttl:        300,
			existingRecords: []DNSRecord{
				{
					RecordID:    "rec123",
					RecordType:  "TXT",
					RecordName:  "_acme-challenge",
					RecordValue: "test-value",
					RecordTTL:   300,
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
				w.Header().Set("Content-Type", "application/json")
				
				switch {
				case r.Method == "GET" && strings.Contains(r.URL.Path, "/dns/zones") && !strings.Contains(r.URL.Path, "/records"):
					// Get zones endpoint
					resp := DNSZonesResponse{
						Data: []DNSZone{
							{ZoneID: "123", ZoneName: tt.zone},
						},
					}
					resp.Meta.Status = 200
					resp.Meta.StatusMessage = "200 OK"
					_ = json.NewEncoder(w).Encode(resp)
					
				case r.Method == "GET" && strings.Contains(r.URL.Path, "/records"):
					// List records endpoint
					resp := DNSRecordsResponse{
						Data: tt.existingRecords,
					}
					resp.Meta.Status = 200
					resp.Meta.StatusMessage = "200 OK"
					_ = json.NewEncoder(w).Encode(resp)
					
				case r.Method == "PUT" && strings.Contains(r.URL.Path, "/records"):
					// Create record endpoint
					createCalled = true
					w.WriteHeader(http.StatusCreated)
					resp := APIResponse{}
					resp.Meta.Status = 201
					resp.Meta.StatusMessage = "201 Created"
					_ = json.NewEncoder(w).Encode(resp)
					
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
					RecordID:    "rec123",
					RecordType:  "TXT",
					RecordName:  "_acme-challenge",
					RecordValue: "test-value",
					RecordTTL:   300,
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
					RecordID:    "rec123",
					RecordType:  "TXT",
					RecordName:  "_acme-challenge",
					RecordValue: "test-value-1",
					RecordTTL:   300,
				},
				{
					RecordID:    "rec456",
					RecordType:  "TXT",
					RecordName:  "_acme-challenge",
					RecordValue: "test-value-2",
					RecordTTL:   300,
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
				w.Header().Set("Content-Type", "application/json")
				
				switch {
				case r.Method == "GET" && strings.Contains(r.URL.Path, "/dns/zones") && !strings.Contains(r.URL.Path, "/records"):
					// Get zones endpoint
					resp := DNSZonesResponse{
						Data: []DNSZone{
							{ZoneID: "123", ZoneName: tt.zone},
						},
					}
					resp.Meta.Status = 200
					resp.Meta.StatusMessage = "200 OK"
					_ = json.NewEncoder(w).Encode(resp)
					
				case r.Method == "GET" && strings.Contains(r.URL.Path, "/records"):
					// List records endpoint
					resp := DNSRecordsResponse{
						Data: tt.existingRecords,
					}
					resp.Meta.Status = 200
					resp.Meta.StatusMessage = "200 OK"
					_ = json.NewEncoder(w).Encode(resp)
					
				case r.Method == "DELETE":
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
		resp := APIResponse{}
		resp.Meta.Status = 401
		resp.Meta.StatusMessage = "Unauthorized"
		_ = json.NewEncoder(w).Encode(resp)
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
