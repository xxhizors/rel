package http

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/xxhizors/rel/pkg/log"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"
	"go.uber.org/zap"
)

var tracer = otel.Tracer("http")

// Pool limits overriding Go's defaults (100 idle total, 2 idle per host), which
// cause connection churn under concurrent load to the same host.
const (
	defaultMaxIdleConns        = 500
	defaultMaxIdleConnsPerHost = 100
)

// defaultTransport is shared by all adapter clients so they reuse one connection pool
var defaultTransport = newDefaultTransport()

func newDefaultTransport() *http.Transport {
	t := http.DefaultTransport.(*http.Transport).Clone()
	t.MaxIdleConns = defaultMaxIdleConns
	t.MaxIdleConnsPerHost = defaultMaxIdleConnsPerHost
	return t
}

// HTTPClient provides methods for making HTTP requests
type HTTPClient interface {
	Get(ctx context.Context, url string, options *RequestOptions) (*Response, error)
	Post(ctx context.Context, url string, body interface{}, options *RequestOptions) (*Response, error)
	PostRaw(ctx context.Context, url string, body []byte, options *RequestOptions) (*Response, error)
	Put(ctx context.Context, url string, body interface{}, options *RequestOptions) (*Response, error)
	Delete(ctx context.Context, url string, options *RequestOptions) (*Response, error)

	GetJSON(ctx context.Context, url string, response interface{}, options *RequestOptions) error
	PostJSON(ctx context.Context, url string, body interface{}, response interface{}, options *RequestOptions) error
}

// HTTPAdapter provides methods for making HTTP requests
type HTTPAdapter struct {
	client  *http.Client
	timeout time.Duration
}

// RequestOptions contains configuration for HTTP requests
type RequestOptions struct {
	Headers map[string]string
	Timeout time.Duration
	Data    interface{}
}

// Response represents the HTTP response
type Response struct {
	StatusCode int
	Body       []byte
	Headers    http.Header
}

// NewHTTPAdapter creates a new HTTP adapter with default timeout
func NewHTTPAdapter(timeout time.Duration) HTTPClient {
	return &HTTPAdapter{
		client:  &http.Client{Timeout: timeout, Transport: defaultTransport},
		timeout: timeout,
	}
}

// NewHTTPAdapterWithClient creates a new HTTP adapter with custom client
func NewHTTPAdapterWithClient(client *http.Client) HTTPClient {
	return &HTTPAdapter{
		client:  client,
		timeout: client.Timeout,
	}
}

// Get performs a GET request to the specified URL
func (h *HTTPAdapter) Get(ctx context.Context, url string, options *RequestOptions) (*Response, error) {
	var body interface{} = nil
	if options != nil && options.Data != nil {
		body = options.Data
	}
	return h.request(ctx, "GET", url, body, options)
}

// Post performs a POST request to the specified URL with JSON body
func (h *HTTPAdapter) Post(ctx context.Context, url string, body interface{}, options *RequestOptions) (*Response, error) {
	return h.request(ctx, "POST", url, body, options)
}

// PostRaw performs a POST request to the specified URL with raw body
func (h *HTTPAdapter) PostRaw(ctx context.Context, url string, body []byte, options *RequestOptions) (*Response, error) {
	return h.requestRaw(ctx, "POST", url, body, options)
}

// Put performs a PUT request to the specified URL with JSON body
func (h *HTTPAdapter) Put(ctx context.Context, url string, body interface{}, options *RequestOptions) (*Response, error) {
	return h.request(ctx, "PUT", url, body, options)
}

// Delete performs a DELETE request to the specified URL
func (h *HTTPAdapter) Delete(ctx context.Context, url string, options *RequestOptions) (*Response, error) {
	var body interface{} = nil
	if options != nil && options.Data != nil {
		body = options.Data
	}
	return h.request(ctx, "DELETE", url, body, options)
}

// request performs an HTTP request with JSON or form-encoded body
func (h *HTTPAdapter) request(ctx context.Context, method, urlStr string, body interface{}, options *RequestOptions) (*Response, error) {
	var bodyBytes []byte
	var err error
	opts := options

	if body != nil {
		if form, ok := body.(url.Values); ok {
			bodyBytes = []byte(form.Encode())
			if opts == nil {
				opts = &RequestOptions{}
			}
			if opts.Headers == nil {
				opts.Headers = map[string]string{"Content-Type": "application/x-www-form-urlencoded"}
			}
			if opts.Headers["Content-Type"] == "" {
				headers := make(map[string]string)
				for k, v := range opts.Headers {
					headers[k] = v
				}
				headers["Content-Type"] = "application/x-www-form-urlencoded"
				opts = &RequestOptions{Headers: headers, Timeout: opts.Timeout, Data: opts.Data}
			}
		} else {
			bodyBytes, err = json.Marshal(body)
			if err != nil {
				return nil, fmt.Errorf("failed to marshal request body: %w", err)
			}
		}
	}

	return h.requestRaw(ctx, method, urlStr, bodyBytes, opts)
}

// requestRaw performs an HTTP request with raw body
func (h *HTTPAdapter) requestRaw(ctx context.Context, method, urlStr string, body []byte, options *RequestOptions) (*Response, error) {
	spanAttrs := []attribute.KeyValue{
		attribute.String("http.method", method),
		attribute.String("http.url", urlStr),
	}
	if len(body) > 0 {
		spanAttrs = append(spanAttrs, attribute.Int("http.request.body.size", len(body)))
	}
	if u, err := url.Parse(urlStr); err == nil && u.Host != "" {
		spanAttrs = append(spanAttrs, attribute.String("server.address", u.Host))
	}

	ctx, span := tracer.Start(ctx, "HTTP.Request",
		trace.WithSpanKind(trace.SpanKindClient),
		trace.WithAttributes(spanAttrs...),
	)
	defer span.End()

	var req *http.Request
	var err error

	if body != nil {
		req, err = http.NewRequestWithContext(ctx, method, urlStr, bytes.NewBuffer(body))
	} else {
		req, err = http.NewRequestWithContext(ctx, method, urlStr, nil)
	}

	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, err.Error())
		return nil, fmt.Errorf("failed to create request: %w", err)
	}

	// Set default headers
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")

	// Apply custom headers if provided
	if options != nil && options.Headers != nil {
		for key, value := range options.Headers {
			req.Header.Set(key, value)
		}
	}

	otel.GetTextMapPropagator().Inject(ctx, propagation.HeaderCarrier(req.Header))

	// Log request
	h.logRequest(ctx, method, urlStr, req.Header, body)

	// Use custom timeout if provided, otherwise use default
	client := h.client
	if options != nil && options.Timeout > 0 {
		client = &http.Client{Timeout: options.Timeout, Transport: h.client.Transport}
	}

	// Execute request
	startTime := time.Now()
	resp, err := client.Do(req)
	duration := time.Since(startTime)

	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, err.Error())
		log.ErrorWithContext(ctx, "HTTP request failed",
			zap.String("method", method),
			zap.String("url", urlStr),
			zap.Duration("duration", duration),
			zap.Error(err),
		)
		return nil, fmt.Errorf("failed to execute request: %w", err)
	}
	defer func() {
		if closeErr := resp.Body.Close(); closeErr != nil {
			span.RecordError(closeErr)
			log.ErrorWithContext(ctx, "failed to close response body", zap.Error(closeErr))
		}
	}()

	// Read response body
	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		span.SetAttributes(attribute.Int("http.status_code", resp.StatusCode))
		span.RecordError(err)
		span.SetStatus(codes.Error, err.Error())
		log.ErrorWithContext(ctx, "failed to read response body",
			zap.String("method", method),
			zap.String("url", urlStr),
			zap.Int("status_code", resp.StatusCode),
			zap.Error(err),
		)
		return nil, fmt.Errorf("failed to read response body: %w", err)
	}

	span.SetAttributes(
		attribute.Int("http.status_code", resp.StatusCode),
		attribute.Int("http.response_size", len(respBody)),
	)
	if resp.StatusCode >= 200 && resp.StatusCode < 400 {
		span.SetStatus(codes.Ok, "")
	} else {
		span.SetStatus(codes.Error, fmt.Sprintf("HTTP %d", resp.StatusCode))
	}

	// Log response (request body included so bulk/concurrent calls can be correlated)
	h.logResponse(ctx, method, urlStr, resp.StatusCode, resp.Header, body, respBody, duration)

	return &Response{
		StatusCode: resp.StatusCode,
		Body:       respBody,
		Headers:    resp.Header,
	}, nil
}

// GetJSON performs a GET request and unmarshals the response into the provided interface
func (h *HTTPAdapter) GetJSON(ctx context.Context, url string, response interface{}, options *RequestOptions) error {
	resp, err := h.Get(ctx, url, options)
	if err != nil {
		return err
	}
	return json.Unmarshal(resp.Body, response)
}

// PostJSON performs a POST request with JSON body and unmarshals the response into the provided interface
func (h *HTTPAdapter) PostJSON(ctx context.Context, url string, body interface{}, response interface{}, options *RequestOptions) error {
	resp, err := h.Post(ctx, url, body, options)
	if err != nil {
		return err
	}
	return json.Unmarshal(resp.Body, response)
}

// IsSuccess checks if the response status code indicates success (2xx)
func (r *Response) IsSuccess() bool {
	return r.StatusCode >= 200 && r.StatusCode < 300
}

// GetBodyString returns the response body as a string
func (r *Response) GetBodyString() string {
	return string(r.Body)
}

// GetHeader returns a specific header value
func (r *Response) GetHeader(key string) string {
	return r.Headers.Get(key)
}

// logRequest logs the HTTP request details
func (h *HTTPAdapter) logRequest(ctx context.Context, method, url string, headers http.Header, body []byte) {
	// Sanitize headers to hide sensitive information
	sanitizedHeaders := h.sanitizeHeaders(headers)

	fields := []zap.Field{
		zap.String("method", method),
		zap.String("url", url),
		zap.Any("headers", sanitizedHeaders),
	}

	if len(body) > 0 {
		bodyStr := string(body)
		fields = append(fields, zap.String("body", bodyStr))
	}

	log.InfoWithContext(ctx, "HTTP request", fields...)
}

// logResponse logs the HTTP response details, along with the request body that produced it
// so that responses to bulk/concurrent calls can be matched back to their originating request.
func (h *HTTPAdapter) logResponse(ctx context.Context, method, url string, statusCode int, headers http.Header, requestBody []byte, body []byte, duration time.Duration) {
	fields := []zap.Field{
		zap.String("method", method),
		zap.String("url", url),
		zap.Int("status_code", statusCode),
		zap.Duration("duration", duration),
		zap.Any("headers", headers),
	}

	if len(requestBody) > 0 {
		fields = append(fields, zap.String("request_body", string(requestBody)))
	}

	if len(body) > 0 {
		// Log body as string for readability, but limit size to avoid huge logs
		bodyStr := string(body)
		fields = append(fields, zap.String("body", bodyStr))
	}

	// Use appropriate log level based on status code
	if statusCode >= 200 && statusCode < 300 {
		log.InfoWithContext(ctx, "HTTP response", fields...)
	} else if statusCode >= 400 && statusCode < 500 {
		log.WarnWithContext(ctx, "HTTP response (client error)", fields...)
	} else if statusCode >= 500 {
		log.ErrorWithContext(ctx, "HTTP response (server error)", fields...)
	} else {
		log.InfoWithContext(ctx, "HTTP response", fields...)
	}
}

// sanitizeHeaders removes or masks sensitive header values
func (h *HTTPAdapter) sanitizeHeaders(headers http.Header) map[string]string {
	sanitized := make(map[string]string)
	sensitiveHeaders := map[string]bool{
		"authorization":          true,
		"x-api-key":              true,
		"cookie":                 true,
		"set-cookie":             true,
		"x-shopify-access-token": true,
	}

	for key, values := range headers {
		lowerKey := strings.ToLower(key)
		if sensitiveHeaders[lowerKey] {
			if len(values) > 0 && len(values[0]) > 0 {
				// Mask the value but show it exists
				sanitized[key] = "***REDACTED***"
			}
		} else {
			// Join multiple values with comma
			sanitized[key] = strings.Join(values, ", ")
		}
	}

	return sanitized
}

var _ HTTPClient = (*HTTPAdapter)(nil)
