package gigahost

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"go.opentelemetry.io/otel"
)

func encodeResponse(t *testing.T, w http.ResponseWriter, response interface{}) {
	t.Helper()
	if err := json.NewEncoder(w).Encode(response); err != nil {
		t.Errorf("failed to encode response: %v", err)
	}
}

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
				case r.Method == "GET" && r.URL.Path == "/dns/zones":
					// Get zones endpoint
					resp := DNSZonesResponse{
						Data: []DNSZone{
							{ZoneID: "123", ZoneName: tt.zone},
						},
					}
					resp.Meta.Status = 200
					resp.Meta.StatusMessage = "200 OK"
					encodeResponse(t, w, resp)

				case r.Method == "GET" && r.URL.Path == "/dns/zones/123/records":
					// List records endpoint
					resp := DNSRecordsResponse{
						Data: tt.existingRecords,
					}
					resp.Meta.Status = 200
					resp.Meta.StatusMessage = "200 OK"
					encodeResponse(t, w, resp)

				case r.Method == "POST" && r.URL.Path == "/dns/zones/123/records":
					// Create record endpoint
					var body DNSRecord
					if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
						t.Errorf("failed to decode create request: %v", err)
					}
					if body.RecordName != tt.recordName || body.RecordType != "TXT" || body.RecordValue != tt.value || body.RecordTTL != tt.ttl {
						t.Errorf("create request body = %#v, want name %q, type TXT, value %q, TTL %d", body, tt.recordName, tt.value, tt.ttl)
					}
					if got := r.Header.Get("Authorization"); got != "Bearer test-token" {
						t.Errorf("Authorization header = %q, want Bearer test-token", got)
					}
					createCalled = true
					w.WriteHeader(http.StatusCreated)
					resp := APIResponse{}
					resp.Meta.Status = 201
					resp.Meta.StatusMessage = "201 Created"
					encodeResponse(t, w, resp)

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
				case r.Method == "GET" && r.URL.Path == "/dns/zones":
					// Get zones endpoint
					resp := DNSZonesResponse{
						Data: []DNSZone{
							{ZoneID: "123", ZoneName: tt.zone},
						},
					}
					resp.Meta.Status = 200
					resp.Meta.StatusMessage = "200 OK"
					encodeResponse(t, w, resp)

				case r.Method == "GET" && r.URL.Path == "/dns/zones/123/records":
					// List records endpoint
					resp := DNSRecordsResponse{
						Data: tt.existingRecords,
					}
					resp.Meta.Status = 200
					resp.Meta.StatusMessage = "200 OK"
					encodeResponse(t, w, resp)

				case r.Method == "DELETE" && r.URL.Path == "/dns/zones/123/records/rec123":
					// Delete record endpoint
					if got := r.URL.Query().Get("name"); got != tt.recordName {
						t.Errorf("delete name query = %q, want %q", got, tt.recordName)
					}
					if got := r.URL.Query().Get("type"); got != "TXT" {
						t.Errorf("delete type query = %q, want TXT", got)
					}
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

func TestClient_ListTXTRecordsAcceptsStringPriority(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" || r.URL.Path != "/dns/zones/123/records" {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"meta": {"status": 200, "status_message": "200 OK"},
			"data": [
				{
					"record_id": "mx1",
					"record_name": "@",
					"record_type": "MX",
					"record_value": "mail.example.com",
					"record_ttl": 3600,
					"record_priority": "10"
				},
				{
					"record_id": "txt1",
					"record_name": "_acme-challenge",
					"record_type": "TXT",
					"record_value": "test-value",
					"record_ttl": 300,
					"record_priority": null
				}
			]
		}`))
	}))
	defer server.Close()

	client := NewClient("test-token", nil)
	client.baseURL = server.URL

	records, err := client.listTXTRecords(context.Background(), "123", "_acme-challenge")
	if err != nil {
		t.Fatalf("listTXTRecords() error = %v", err)
	}
	if len(records) != 1 || records[0].RecordID != "txt1" {
		t.Fatalf("listTXTRecords() = %#v, want only txt1", records)
	}
}

func TestClient_APIError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusUnauthorized)
		resp := APIResponse{}
		resp.Meta.Status = 401
		resp.Meta.StatusMessage = "Unauthorized"
		encodeResponse(t, w, resp)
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
