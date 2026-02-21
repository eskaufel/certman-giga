package gigahost

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"strings"
	"time"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
)

const (
	defaultBaseURL = "https://api.gigahost.no/v1"
	defaultTimeout = 30 * time.Second
)

// Client represents a Gigahost API client
type Client struct {
	baseURL    string
	apiToken   string
	httpClient *http.Client
	meter      metric.Meter

	// Metrics
	recordsCreated metric.Int64Counter
	recordsDeleted metric.Int64Counter
	apiCallDuration metric.Float64Histogram
}

// DNSRecord represents a DNS record in Gigahost API
type DNSRecord struct {
	ID      string `json:"id,omitempty"`
	Type    string `json:"type"`
	Name    string `json:"name"`
	Content string `json:"content"`
	TTL     int    `json:"ttl"`
}

// DNSRecordsResponse represents the response from listing DNS records
type DNSRecordsResponse struct {
	Records []DNSRecord `json:"records"`
}

// ErrorResponse represents an error response from the API
type ErrorResponse struct {
	Message string `json:"message"`
	Code    string `json:"code"`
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
func (c *Client) CreateTXTRecord(ctx context.Context, zone, name, value string, ttl int) error {
	start := time.Now()
	defer func() {
		if c.apiCallDuration != nil {
			duration := time.Since(start).Seconds()
			c.apiCallDuration.Record(ctx, duration,
				metric.WithAttributes(
					attribute.String("operation", "create_txt_record"),
					attribute.String("zone", zone),
				))
		}
	}()

	// First, check if a record with the same name and content already exists
	records, err := c.listTXTRecords(ctx, zone, name)
	if err != nil {
		return fmt.Errorf("failed to list existing records: %w", err)
	}

	// Check if record already exists with the same content
	for _, record := range records {
		if record.Content == value {
			// Record already exists, no need to create
			return nil
		}
	}

	record := DNSRecord{
		Type:    "TXT",
		Name:    name,
		Content: value,
		TTL:     ttl,
	}

	url := fmt.Sprintf("%s/domains/%s/records", c.baseURL, zone)
	if err := c.doRequest(ctx, "POST", url, record, nil); err != nil {
		return err
	}

	if c.recordsCreated != nil {
		c.recordsCreated.Add(ctx, 1,
			metric.WithAttributes(
				attribute.String("zone", zone),
				attribute.String("record_name", name),
			))
	}

	return nil
}

// DeleteTXTRecord deletes a TXT record
func (c *Client) DeleteTXTRecord(ctx context.Context, zone, name, value string) error {
	start := time.Now()
	defer func() {
		if c.apiCallDuration != nil {
			duration := time.Since(start).Seconds()
			c.apiCallDuration.Record(ctx, duration,
				metric.WithAttributes(
					attribute.String("operation", "delete_txt_record"),
					attribute.String("zone", zone),
				))
		}
	}()

	// List all TXT records for the zone
	records, err := c.listTXTRecords(ctx, zone, name)
	if err != nil {
		return fmt.Errorf("failed to list records: %w", err)
	}

	// Find and delete the matching record(s)
	deleted := false
	for _, record := range records {
		if record.Content == value {
			url := fmt.Sprintf("%s/domains/%s/records/%s", c.baseURL, zone, record.ID)
			if err := c.doRequest(ctx, "DELETE", url, nil, nil); err != nil {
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
				attribute.String("zone", zone),
				attribute.String("record_name", name),
			))
	}

	return nil
}

// listTXTRecords lists all TXT records for a zone with optional name filter
func (c *Client) listTXTRecords(ctx context.Context, zone, name string) ([]DNSRecord, error) {
	url := fmt.Sprintf("%s/domains/%s/records?type=TXT", c.baseURL, zone)
	
	var response DNSRecordsResponse
	if err := c.doRequest(ctx, "GET", url, nil, &response); err != nil {
		return nil, err
	}

	// Filter by name if specified
	if name == "" || name == "@" {
		return response.Records, nil
	}

	var filtered []DNSRecord
	for _, record := range response.Records {
		if record.Name == name || strings.HasPrefix(record.Name, name+".") {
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
	defer resp.Body.Close()

	if resp.StatusCode >= 400 {
		var errResp ErrorResponse
		if err := json.NewDecoder(resp.Body).Decode(&errResp); err != nil {
			// If we can't decode the error, return a generic error
			return fmt.Errorf("API request failed with status %d", resp.StatusCode)
		}
		return fmt.Errorf("API error: %s (code: %s)", errResp.Message, errResp.Code)
	}

	if respBody != nil && resp.StatusCode != http.StatusNoContent {
		if err := json.NewDecoder(resp.Body).Decode(respBody); err != nil {
			return fmt.Errorf("failed to decode response: %w", err)
		}
	}

	return nil
}
