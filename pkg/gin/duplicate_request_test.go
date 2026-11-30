//go:build slow

package gin

import (
	"bytes"
	"encoding/json"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/xxhizors/rel/pkg/redis"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func setupTestRedis() *redis.Redis {
	config := &redis.RedisConfig{
		Addr:     "localhost:6379",
		Password: "",
		DB:       0,
		Timeout:  time.Second * 5,
		Env:      "local",
	}

	redisClient := redis.NewRedis(config)
	if redisClient == nil {
		return nil
	}

	// Clean up test database
	err := redisClient.FlushDB()
	if err != nil {
		log.Printf("Failed to flush Redis database: %v", err)
	}
	return redisClient
}

func TestIsURLWhitelisted(t *testing.T) {
	whitelistedURLs := []string{
		"/api/orders",
		"/api/payments/*",
		"/api/users/*",
	}

	tests := []struct {
		name     string
		urlPath  string
		expected bool
	}{
		{
			name:     "exact match",
			urlPath:  "/api/orders",
			expected: true,
		},
		{
			name:     "wildcard match",
			urlPath:  "/api/payments/123",
			expected: true,
		},
		{
			name:     "wildcard match with nested path",
			urlPath:  "/api/payments/123/status",
			expected: true,
		},
		{
			name:     "pattern match with parameter",
			urlPath:  "/api/users/456",
			expected: true,
		},
		{
			name:     "no match",
			urlPath:  "/api/products",
			expected: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := isURLWhitelisted(tt.urlPath, whitelistedURLs)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestGenerateRequestHash(t *testing.T) {
	gin.SetMode(gin.TestMode)

	tests := []struct {
		name     string
		method   string
		path     string
		body     string
		query    string
		config   *DuplicateRequestConfig
		expected string
	}{
		{
			name:   "simple GET request",
			method: "GET",
			path:   "/api/test",
			config: &DuplicateRequestConfig{
				IncludeBody:        false,
				IncludeQueryParams: false,
			},
		},
		{
			name:   "POST request with body",
			method: "POST",
			path:   "/api/test",
			body:   `{"key":"value"}`,
			config: &DuplicateRequestConfig{
				IncludeBody:        true,
				IncludeQueryParams: false,
			},
		},
		{
			name:   "GET request with query params",
			method: "GET",
			path:   "/api/test",
			query:  "param1=value1&param2=value2",
			config: &DuplicateRequestConfig{
				IncludeBody:        false,
				IncludeQueryParams: true,
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(w)

			req, _ := http.NewRequest(tt.method, tt.path, bytes.NewBufferString(tt.body))
			if tt.query != "" {
				req.URL.RawQuery = tt.query
			}
			c.Request = req

			hash := generateRequestHash(c, tt.config)
			assert.NotEmpty(t, hash)
			assert.Len(t, hash, 32) // MD5 hash length
		})
	}
}

func TestDuplicateRequestMiddleware(t *testing.T) {
	redisClient := setupTestRedis()
	if redisClient == nil {
		t.Skip("Redis not available for testing")
	}

	gin.SetMode(gin.TestMode)

	config := &DuplicateRequestConfig{
		WhitelistedURLs:    []string{"/api/test"},
		TimeWindow:         5 * time.Second,
		KeyPrefix:          "test_dup_req:",
		IncludeBody:        true,
		IncludeQueryParams: true,
	}

	middleware := DuplicateRequestMiddleware(redisClient, config)

	// Create a simple handler
	handler := func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"message": "success"})
	}

	// Test first request (should succeed)
	t.Run("first request succeeds", func(t *testing.T) {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest("POST", "/api/test", bytes.NewBufferString(`{"test":"data"}`))

		middleware(c)
		if c.IsAborted() {
			t.Fatal("Request was aborted unexpectedly")
		}

		handler(c)
		assert.Equal(t, http.StatusOK, w.Code)
	})

	// Test duplicate request (should fail)
	t.Run("duplicate request fails", func(t *testing.T) {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest("POST", "/api/test", bytes.NewBufferString(`{"test":"data"}`))

		middleware(c)
		if !c.IsAborted() {
			t.Fatal("Duplicate request was not aborted")
		}

		assert.Equal(t, http.StatusConflict, w.Code)

		var response map[string]interface{}
		err := json.Unmarshal(w.Body.Bytes(), &response)
		require.NoError(t, err)
		assert.Equal(t, "Duplicate request detected", response["error"])
		assert.Equal(t, "DUPLICATE_REQUEST", response["code"])
	})

	// Test non-whitelisted URL (should pass through)
	t.Run("non-whitelisted URL passes through", func(t *testing.T) {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest("POST", "/api/other", bytes.NewBufferString(`{"test":"data"}`))

		middleware(c)
		if c.IsAborted() {
			t.Fatal("Non-whitelisted request was aborted")
		}

		handler(c)
		assert.Equal(t, http.StatusOK, w.Code)
	})
}

func TestGetDuplicateRequestStats(t *testing.T) {
	redisClient := setupTestRedis()
	if redisClient == nil {
		t.Skip("Redis not available for testing")
	}

	config := &DuplicateRequestConfig{
		WhitelistedURLs: []string{"/api/test"},
		KeyPrefix:       "test_stats:",
	}

	// Add some test keys
	testKeys := []string{"test_stats:key1", "test_stats:key2", "test_stats:key3"}
	for _, key := range testKeys {
		err := redisClient.Set(key, "1", time.Minute)
		require.NoError(t, err)
	}

	stats, err := GetDuplicateRequestStats(redisClient, config)
	require.NoError(t, err)
	assert.Equal(t, int64(3), stats.TotalRequests)
	assert.Equal(t, config.WhitelistedURLs, stats.WhitelistedURLs)
}

func TestClearDuplicateRequestCache(t *testing.T) {
	redisClient := setupTestRedis()
	if redisClient == nil {
		t.Skip("Redis not available for testing")
	}

	config := &DuplicateRequestConfig{
		KeyPrefix: "test_clear:",
	}

	// Add some test keys
	testKeys := []string{"test_clear:key1", "test_clear:key2"}
	for _, key := range testKeys {
		err := redisClient.Set(key, "1", time.Minute)
		require.NoError(t, err)
	}

	// Verify keys exist
	keys, err := redisClient.Keys("test_clear:*")
	require.NoError(t, err)
	assert.Len(t, keys, 2)

	// Clear cache
	err = ClearDuplicateRequestCache(redisClient, config)
	require.NoError(t, err)

	// Verify keys are cleared
	keys, err = redisClient.Keys("test_clear:*")
	require.NoError(t, err)
	assert.Len(t, keys, 0)
}

func TestRequestBodyRestoration(t *testing.T) {
	redisClient := setupTestRedis()
	if redisClient == nil {
		t.Skip("Redis not available for testing")
	}

	gin.SetMode(gin.TestMode)

	config := &DuplicateRequestConfig{
		WhitelistedURLs:    []string{"/api/test"},
		TimeWindow:         5 * time.Second,
		KeyPrefix:          "test_dup_req:",
		IncludeBody:        true,
		IncludeQueryParams: false,
		MaxBodySize:        1024 * 1024, // 1MB
	}

	middleware := DuplicateRequestMiddleware(redisClient, config)

	// Create a handler that reads the body
	handler := func(c *gin.Context) {
		body, err := io.ReadAll(c.Request.Body)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to read body"})
			return
		}
		c.JSON(http.StatusOK, gin.H{"body": string(body)})
	}

	// Test that body is restored after duplicate detection
	t.Run("body is restored for subsequent handlers", func(t *testing.T) {
		requestBody := `{"test":"data"}`
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest("POST", "/api/test", bytes.NewBufferString(requestBody))

		// First request should succeed
		middleware(c)
		if c.IsAborted() {
			t.Fatal("Request was aborted unexpectedly")
		}

		handler(c)
		assert.Equal(t, http.StatusOK, w.Code)

		var response map[string]interface{}
		err := json.Unmarshal(w.Body.Bytes(), &response)
		require.NoError(t, err)
		assert.Equal(t, requestBody, response["body"])
	})

	// Test that duplicate request still has body available
	t.Run("duplicate request body is still available", func(t *testing.T) {
		requestBody := `{"test":"data"}`
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest("POST", "/api/test", bytes.NewBufferString(requestBody))

		// This should be a duplicate and get aborted
		middleware(c)
		if !c.IsAborted() {
			t.Fatal("Duplicate request was not aborted")
		}

		assert.Equal(t, http.StatusConflict, w.Code)
	})

	// Test large body handling
	t.Run("large body is handled gracefully", func(t *testing.T) {
		// Create a large body (larger than MaxBodySize)
		largeBody := strings.Repeat("a", int(config.MaxBodySize)+1000)
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest("POST", "/api/test", bytes.NewBufferString(largeBody))

		// Should continue processing even if body is too large
		middleware(c)
		if c.IsAborted() {
			t.Fatal("Request was aborted unexpectedly for large body")
		}

		handler(c)
		assert.Equal(t, http.StatusOK, w.Code)

		var response map[string]interface{}
		err := json.Unmarshal(w.Body.Bytes(), &response)
		require.NoError(t, err)
		assert.Equal(t, largeBody, response["body"])
	})
}
