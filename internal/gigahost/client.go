package gigahost

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	neturl "net/url"
	"time"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
)

const (
	defaultBaseURL = "https://api.gigahost.no/api/v0"
	defaultTimeout = 30 * time.Second
)

// Client represents a Gigahost API client
type Client struct {
	baseURL    string
	apiToken   string
	httpClient *http.Client
	meter      metric.Meter

	// Metrics
	recordsCreated  metric.Int64Counter
	recordsDeleted  metric.Int64Counter
	apiCallDuration metric.Float64Histogram
}

// DNSRecord represents a DNS record in Gigahost API
type DNSRecord struct {
	RecordID    string `json:"record_id,omitempty"`
	RecordName  string `json:"record_name"`
	RecordType  string `json:"record_type"`
	RecordValue string `json:"record_value"`
	RecordTTL   int    `json:"record_ttl"`
	// RecordPriority is raw because the API returns either a number or a string.
	RecordPriority json.RawMessage `json:"record_priority,omitempty"`
}

// DNSZone represents a DNS zone in Gigahost API
type DNSZone struct {
	ZoneID   string `json:"zone_id"`
	ZoneName string `json:"zone_name"`
}

// APIResponse represents the standard API response wrapper
type APIResponse struct {
	Meta struct {
		Status        int    `json:"status"`
		StatusMessage string `json:"status_message"`
	} `json:"meta"`
	Data json.RawMessage `json:"data"`
}

// DNSRecordsResponse represents the response from listing DNS records
type DNSRecordsResponse struct {
	Meta struct {
		Status        int    `json:"status"`
		StatusMessage string `json:"status_message"`
	} `json:"meta"`
	Data []DNSRecord `json:"data"`
}

// DNSZonesResponse represents the response from listing DNS zones
type DNSZonesResponse struct {
	Meta struct {
		Status        int    `json:"status"`
		StatusMessage string `json:"status_message"`
	} `json:"meta"`
	Data []DNSZone `json:"data"`
}

// NewClient creates a new Gigahost API client
func NewClient(apiToken string, meter metric.Meter) *Client {
	client := &Client{
		baseURL:  defaultBaseURL,
		apiToken: apiToken,
		httpClient: &http.Client{
			Timeout: defaultTimeout,
		},
		meter: meter,
	}

	// Initialize metrics
	if meter != nil {
		var err error
		client.recordsCreated, err = meter.Int64Counter(
			"gigahost.dns.records.created",
			metric.WithDescription("Number of DNS records created"),
		)
		if err != nil {
			// Log error but continue - metrics are optional
			log.Printf("WARNING: failed to create records_created metric: %v", err)
		}

		client.recordsDeleted, err = meter.Int64Counter(
			"gigahost.dns.records.deleted",
			metric.WithDescription("Number of DNS records deleted"),
		)
		if err != nil {
			log.Printf("WARNING: failed to create records_deleted metric: %v", err)
		}

		client.apiCallDuration, err = meter.Float64Histogram(
			"gigahost.api.call.duration",
			metric.WithDescription("Duration of API calls in seconds"),
			metric.WithUnit("s"),
		)
		if err != nil {
			log.Printf("WARNING: failed to create api_call_duration metric: %v", err)
		}
	}

	return client
}

// CreateTXTRecord creates a TXT record for DNS challenge
func (c *Client) CreateTXTRecord(ctx context.Context, zoneName, recordName, value string, ttl int) error {
	start := time.Now()
	defer func() {
		if c.apiCallDuration != nil {
			duration := time.Since(start).Seconds()
			c.apiCallDuration.Record(ctx, duration,
				metric.WithAttributes(
					attribute.String("operation", "create_txt_record"),
					attribute.String("zone", zoneName),
				))
		}
	}()

	// First, get the zone ID from zone name
	zoneID, err := c.getZoneID(ctx, zoneName)
	if err != nil {
		return fmt.Errorf("failed to get zone ID for %s: %w", zoneName, err)
	}

	// Check if a record with the same name and content already exists
	records, err := c.listTXTRecords(ctx, zoneID, recordName)
	if err != nil {
		return fmt.Errorf("failed to list existing records: %w", err)
	}

	// Check if record already exists with the same content
	for _, record := range records {
		if record.RecordValue == value {
			// Record already exists, no need to create
			return nil
		}
	}

	// Create the record using the JSON API endpoint.
	url := fmt.Sprintf("%s/dns/zones/%s/records", c.baseURL, zoneID)

	// Build the JSON request body.
	data := map[string]interface{}{
		"record_name":  recordName,
		"record_type":  "TXT",
		"record_value": value,
		"record_ttl":   ttl,
	}

	if err := c.doRequest(ctx, "POST", url, data, nil); err != nil {
		return err
	}

	if c.recordsCreated != nil {
		c.recordsCreated.Add(ctx, 1,
			metric.WithAttributes(
				attribute.String("zone", zoneName),
				attribute.String("record_name", recordName),
			))
	}

	return nil
}

// DeleteTXTRecord deletes a TXT record
func (c *Client) DeleteTXTRecord(ctx context.Context, zoneName, recordName, value string) error {
	start := time.Now()
	defer func() {
		if c.apiCallDuration != nil {
			duration := time.Since(start).Seconds()
			c.apiCallDuration.Record(ctx, duration,
				metric.WithAttributes(
					attribute.String("operation", "delete_txt_record"),
					attribute.String("zone", zoneName),
				))
		}
	}()

	// First, get the zone ID from zone name
	zoneID, err := c.getZoneID(ctx, zoneName)
	if err != nil {
		return fmt.Errorf("failed to get zone ID for %s: %w", zoneName, err)
	}

	// List all TXT records for the zone
	records, err := c.listTXTRecords(ctx, zoneID, recordName)
	if err != nil {
		return fmt.Errorf("failed to list records: %w", err)
	}

	// Find and delete the matching record(s)
	deleted := false
	for _, record := range records {
		if record.RecordValue == value {
			query := neturl.Values{}
			query.Set("name", record.RecordName)
			query.Set("type", record.RecordType)
			endpoint := fmt.Sprintf("%s/dns/zones/%s/records/%s?%s", c.baseURL, zoneID, record.RecordID, query.Encode())
			if err := c.doRequest(ctx, "DELETE", endpoint, nil, nil); err != nil {
				return err
			}
			deleted = true
		}
	}

	if !deleted {
		// Record not found - this is not necessarily an error for cleanup
		return nil
	}

	if c.recordsDeleted != nil {
		c.recordsDeleted.Add(ctx, 1,
			metric.WithAttributes(
				attribute.String("zone", zoneName),
				attribute.String("record_name", recordName),
			))
	}

	return nil
}

// getZoneID retrieves the zone ID for a given zone name
func (c *Client) getZoneID(ctx context.Context, zoneName string) (string, error) {
	url := fmt.Sprintf("%s/dns/zones", c.baseURL)

	var response DNSZonesResponse
	if err := c.doRequest(ctx, "GET", url, nil, &response); err != nil {
		return "", err
	}

	// Find the zone with matching name
	for _, zone := range response.Data {
		if zone.ZoneName == zoneName {
			return zone.ZoneID, nil
		}
	}

	return "", fmt.Errorf("zone %s not found", zoneName)
}

// listTXTRecords lists all TXT records for a zone with optional name filter
func (c *Client) listTXTRecords(ctx context.Context, zoneID, recordName string) ([]DNSRecord, error) {
	url := fmt.Sprintf("%s/dns/zones/%s/records", c.baseURL, zoneID)

	var response DNSRecordsResponse
	if err := c.doRequest(ctx, "GET", url, nil, &response); err != nil {
		return nil, err
	}

	// Filter by TXT type and name if specified
	var filtered []DNSRecord
	for _, record := range response.Data {
		if record.RecordType != "TXT" {
			continue
		}

		if recordName == "" || recordName == "@" {
			if record.RecordName == "@" || record.RecordName == "" {
				filtered = append(filtered, record)
			}
		} else if record.RecordName == recordName {
			filtered = append(filtered, record)
		}
	}

	return filtered, nil
}

// doRequest performs an HTTP request to the Gigahost API
func (c *Client) doRequest(ctx context.Context, method, url string, reqBody, respBody interface{}) error {
	var body io.Reader
	if reqBody != nil {
		data, err := json.Marshal(reqBody)
		if err != nil {
			return fmt.Errorf("failed to marshal request body: %w", err)
		}
		body = bytes.NewReader(data)
	}

	req, err := http.NewRequestWithContext(ctx, method, url, body)
	if err != nil {
		return fmt.Errorf("failed to create request: %w", err)
	}

	req.Header.Set("Authorization", "Bearer "+c.apiToken)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("request failed: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	// Read the response body
	respData, err := io.ReadAll(resp.Body)
	if err != nil {
		return fmt.Errorf("failed to read response body: %w", err)
	}

	// Check for error status codes
	if resp.StatusCode >= 400 {
		// Try to parse as API response with meta field
		var apiResp APIResponse
		if err := json.Unmarshal(respData, &apiResp); err == nil {
			return fmt.Errorf("API request failed: %s (status: %d)",
				apiResp.Meta.StatusMessage, apiResp.Meta.Status)
		}
		// Fallback to generic error
		return fmt.Errorf("API request failed with status %d: %s", resp.StatusCode, string(respData))
	}

	// Decode response if needed
	if respBody != nil && resp.StatusCode != http.StatusNoContent && len(respData) > 0 {
		if err := json.Unmarshal(respData, respBody); err != nil {
			return fmt.Errorf("failed to decode response: %w", err)
		}
	}

	return nil
}
