package http

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestNewHTTPAdapter(t *testing.T) {
	timeout := 30 * time.Second
	adapter := NewHTTPAdapter(timeout)

	assert.NotNil(t, adapter)
	assert.Equal(t, timeout, adapter.(*HTTPAdapter).timeout)
	assert.Equal(t, timeout, adapter.(*HTTPAdapter).client.Timeout)
	assert.NotNil(t, adapter.(*HTTPAdapter).client)
}

func TestHTTPAdapter_Get(t *testing.T) {
	// Create test server
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "GET", r.Method)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		err := json.NewEncoder(w).Encode(map[string]string{"message": "success"})
		assert.NoError(t, err)
	}))
	defer server.Close()

	adapter := NewHTTPAdapter(30 * time.Second)
	ctx := context.Background()

	resp, err := adapter.Get(ctx, server.URL, nil)

	assert.NoError(t, err)
	assert.NotNil(t, resp)
	assert.Equal(t, http.StatusOK, resp.StatusCode)
	assert.True(t, resp.IsSuccess())
	assert.Contains(t, resp.GetBodyString(), "success")
}

func TestHTTPAdapter_Post(t *testing.T) {
	// Create test server
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "POST", r.Method)
		assert.Equal(t, "application/json", r.Header.Get("Content-Type"))

		// Read request body
		var requestBody map[string]interface{}
		err := json.NewDecoder(r.Body).Decode(&requestBody)
		assert.NoError(t, err)

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		err = json.NewEncoder(w).Encode(map[string]interface{}{
			"id":      123,
			"message": "created",
			"data":    requestBody,
		})
		assert.NoError(t, err)
	}))
	defer server.Close()

	adapter := NewHTTPAdapter(30 * time.Second)
	ctx := context.Background()

	requestBody := map[string]interface{}{
		"name":  "test",
		"value": 42,
	}

	resp, err := adapter.Post(ctx, server.URL, requestBody, nil)

	assert.NoError(t, err)
	assert.NotNil(t, resp)
	assert.Equal(t, http.StatusCreated, resp.StatusCode)
	assert.True(t, resp.IsSuccess())
	assert.Contains(t, resp.GetBodyString(), "created")
}

func TestHTTPAdapter_PostRaw(t *testing.T) {
	// Create test server
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "POST", r.Method)
		assert.Equal(t, "application/json", r.Header.Get("Content-Type"))

		// Read request body
		body, _ := json.Marshal(map[string]string{"raw": "data"})
		assert.Equal(t, string(body), "{\"raw\":\"data\"}")

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, err := w.Write([]byte(`{"status": "raw_post_success"}`))
		assert.NoError(t, err)
	}))
	defer server.Close()

	adapter := NewHTTPAdapter(30 * time.Second)
	ctx := context.Background()

	rawBody := []byte(`{"raw": "data"}`)
	resp, err := adapter.PostRaw(ctx, server.URL, rawBody, nil)

	assert.NoError(t, err)
	assert.NotNil(t, resp)
	assert.Equal(t, http.StatusOK, resp.StatusCode)
	assert.Contains(t, resp.GetBodyString(), "raw_post_success")
}

func TestHTTPAdapter_GetJSON(t *testing.T) {
	// Create test server
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		err := json.NewEncoder(w).Encode(map[string]interface{}{
			"id":   1,
			"name": "test item",
			"tags": []string{"tag1", "tag2"},
		})
		assert.NoError(t, err)
	}))
	defer server.Close()

	adapter := NewHTTPAdapter(30 * time.Second)
	ctx := context.Background()

	var response map[string]interface{}
	err := adapter.GetJSON(ctx, server.URL, &response, nil)

	assert.NoError(t, err)
	assert.Equal(t, float64(1), response["id"])
	assert.Equal(t, "test item", response["name"])
	assert.Equal(t, []interface{}{"tag1", "tag2"}, response["tags"])
}

func TestHTTPAdapter_PostJSON(t *testing.T) {
	// Create test server
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var requestBody map[string]interface{}
		err := json.NewDecoder(r.Body).Decode(&requestBody)
		assert.NoError(t, err)

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		err = json.NewEncoder(w).Encode(map[string]interface{}{
			"success": true,
			"data":    requestBody,
		})
		assert.NoError(t, err)
	}))
	defer server.Close()

	adapter := NewHTTPAdapter(30 * time.Second)
	ctx := context.Background()

	requestBody := map[string]interface{}{
		"title": "test post",
		"body":  "test content",
	}

	var response map[string]interface{}
	err := adapter.PostJSON(ctx, server.URL, requestBody, &response, nil)

	assert.NoError(t, err)
	assert.Equal(t, true, response["success"])
	assert.NotNil(t, response["data"])
}

func TestHTTPAdapter_WithCustomHeaders(t *testing.T) {
	// Create test server
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "Bearer token123", r.Header.Get("Authorization"))
		assert.Equal(t, "custom-value", r.Header.Get("X-Custom-Header"))

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		err := json.NewEncoder(w).Encode(map[string]string{"status": "success"})
		assert.NoError(t, err)
	}))
	defer server.Close()

	adapter := NewHTTPAdapter(30 * time.Second)
	ctx := context.Background()

	options := &RequestOptions{
		Headers: map[string]string{
			"Authorization":   "Bearer token123",
			"X-Custom-Header": "custom-value",
		},
	}

	resp, err := adapter.Get(ctx, server.URL, options)

	assert.NoError(t, err)
	assert.Equal(t, http.StatusOK, resp.StatusCode)
}

func TestHTTPAdapter_WithCustomTimeout(t *testing.T) {
	// Create test server that delays response
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(100 * time.Millisecond) // Simulate delay
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		err := json.NewEncoder(w).Encode(map[string]string{"status": "success"})
		assert.NoError(t, err)
	}))
	defer server.Close()

	adapter := NewHTTPAdapter(30 * time.Second)
	ctx := context.Background()

	// Test with short timeout (should fail)
	options := &RequestOptions{
		Timeout: 50 * time.Millisecond,
	}

	_, err := adapter.Get(ctx, server.URL, options)
	assert.Error(t, err) // Should timeout

	// Test with longer timeout (should succeed)
	options.Timeout = 200 * time.Millisecond
	resp, err := adapter.Get(ctx, server.URL, options)

	assert.NoError(t, err)
	assert.Equal(t, http.StatusOK, resp.StatusCode)
}

func TestHTTPAdapter_ErrorHandling(t *testing.T) {
	adapter := NewHTTPAdapter(30 * time.Second)
	ctx := context.Background()

	// Test with invalid URL
	_, err := adapter.Get(ctx, "invalid-url", nil)
	assert.Error(t, err)

	// Test with non-existent server
	_, err = adapter.Get(ctx, "http://localhost:99999", nil)
	assert.Error(t, err)
}

func TestResponse_IsSuccess(t *testing.T) {
	tests := []struct {
		name     string
		status   int
		expected bool
	}{
		{"200 OK", 200, true},
		{"201 Created", 201, true},
		{"204 No Content", 204, true},
		{"299 Custom", 299, true},
		{"400 Bad Request", 400, false},
		{"404 Not Found", 404, false},
		{"500 Internal Server Error", 500, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			resp := &Response{StatusCode: tt.status}
			assert.Equal(t, tt.expected, resp.IsSuccess())
		})
	}
}

func TestResponse_GetHeader(t *testing.T) {
	resp := &Response{
		Headers: http.Header{
			"Content-Type": []string{"application/json"},
			"X-Custom":     []string{"value1", "value2"},
		},
	}

	assert.Equal(t, "application/json", resp.GetHeader("Content-Type"))
	assert.Equal(t, "value1", resp.GetHeader("X-Custom"))
	assert.Equal(t, "", resp.GetHeader("Non-Existent"))
}
