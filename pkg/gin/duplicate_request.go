package gin

import (
	"bytes"
	"crypto/md5"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"time"

	"context"

	"github.com/gin-gonic/gin"
	"github.com/xxhizors/rel/pkg/log"
	"github.com/xxhizors/rel/pkg/redis"
)

// DuplicateRequestConfig holds configuration for duplicate request detection
type DuplicateRequestConfig struct {
	// Whitelisted URLs that should be checked for duplicates
	WhitelistedURLs []string
	// Excluded URLs that should not be checked for duplicates (even if matched by wildcard patterns)
	ExcludedURLs []string
	// Time window in seconds to consider requests as duplicates
	TimeWindow time.Duration
	// Redis key prefix for storing request hashes
	KeyPrefix string
	// Whether to include request body in duplicate detection
	IncludeBody bool
	// Whether to include query parameters in duplicate detection
	IncludeQueryParams bool
	// Whether to include headers in duplicate detection
	IncludeHeaders bool
	// Headers to include in duplicate detection (if IncludeHeaders is true)
	IncludedHeaders []string
	// Maximum body size in bytes for duplicate detection (default: 10MB)
	MaxBodySize int64
}

// DefaultDuplicateRequestConfig returns a default configuration
func DefaultDuplicateRequestConfig() *DuplicateRequestConfig {
	return &DuplicateRequestConfig{
		WhitelistedURLs:    []string{},
		TimeWindow:         30 * time.Second,
		KeyPrefix:          "dup_req:",
		IncludeBody:        true,
		IncludeQueryParams: true,
		IncludeHeaders:     false,
		IncludedHeaders:    []string{},
		MaxBodySize:        10 * 1024 * 1024, // 10MB default
	}
}

// DuplicateRequestMiddleware creates a middleware to detect and filter duplicate requests
func DuplicateRequestMiddleware(redisClient *redis.Redis, config *DuplicateRequestConfig) gin.HandlerFunc {
	if config == nil {
		config = DefaultDuplicateRequestConfig()
	}

	return func(c *gin.Context) {
		// Check if the current URL is excluded first
		if isURLExcluded(c.Request.URL.Path, config.ExcludedURLs) {
			c.Next()
			return
		}

		// Check if the current URL is whitelisted
		if !isURLWhitelisted(c.Request.URL.Path, c.Request.Method, config.WhitelistedURLs) {
			c.Next()
			return
		}

		// Generate request hash
		requestHash := generateRequestHash(c, config)
		if requestHash == "" {
			c.Next()
			return
		}

		if redisClient == nil {
			c.Next()
			return
		}

		// Create Redis key
		redisKey := fmt.Sprintf("%s%s", config.KeyPrefix, requestHash)

		// Check if this request hash already exists in Redis
		exists, err := redisClient.Exists(c.Request.Context(), redisKey)
		if err != nil {
			log.ErrorWithContext(c.Request.Context(), fmt.Sprintf("Failed to check duplicate request in Redis: %v", err))
			c.Next()
			return
		}

		if exists {
			// Duplicate request detected
			log.WarnWithContext(c.Request.Context(), fmt.Sprintf("Duplicate request detected for URL: %s", c.Request.URL.Path))
			c.JSON(http.StatusConflict, gin.H{
				"error":   "Duplicate request detected",
				"message": "This request has already been processed",
				"code":    "DUPLICATE_REQUEST",
			})
			c.Abort()
			return
		}

		// Store the request hash in Redis with expiration
		err = redisClient.Set(c.Request.Context(), redisKey, "1", config.TimeWindow)
		if err != nil {
			log.ErrorWithContext(c.Request.Context(), fmt.Sprintf("Failed to store request hash in Redis: %v", err))
			// Continue processing even if Redis storage fails
		}

		c.Next()
	}
}

// isURLWhitelisted checks if the given URL path is in the whitelist
func isURLWhitelisted(urlPath string, method string, whitelistedURLs []string) bool {
	if len(whitelistedURLs) == 0 {
		return false
	}

	methods := []string{"POST", "PUT", "DELETE"}

	for _, whitelistedURL := range whitelistedURLs {
		// Exact match
		if urlPath == whitelistedURL && slices.Contains(methods, method) {
			return true
		}

		// Wildcard match (ends with *)
		if strings.HasSuffix(whitelistedURL, "*") {
			prefix := strings.TrimSuffix(whitelistedURL, "*")
			if strings.HasPrefix(urlPath, prefix) && slices.Contains(methods, method) {
				return true
			}
		}
	}

	return false
}

// isURLExcluded checks if the given URL path is in the exclusion list
func isURLExcluded(urlPath string, excludedURLs []string) bool {
	if len(excludedURLs) == 0 {
		return false
	}

	for _, excludedURL := range excludedURLs {
		// Exact match
		if urlPath == excludedURL {
			return true
		}

		// Wildcard match (ends with *)
		if strings.HasSuffix(excludedURL, "*") {
			prefix := strings.TrimSuffix(excludedURL, "*")
			if strings.HasPrefix(urlPath, prefix) {
				return true
			}
		}
	}

	return false
}

// readRequestBodySafely reads the request body and restores it for subsequent handlers
func readRequestBodySafely(c *gin.Context, maxBodySize int64) ([]byte, error) {
	if c.Request.Body == nil {
		return nil, nil
	}

	// Check content length to avoid reading very large bodies
	if c.Request.ContentLength > maxBodySize {
		return nil, fmt.Errorf("request body too large for duplicate detection (max: %d bytes)", maxBodySize)
	}

	// Read the body
	bodyBytes, err := io.ReadAll(c.Request.Body)
	if err != nil {
		return nil, err
	}

	// Restore the body for subsequent handlers
	c.Request.Body = io.NopCloser(bytes.NewBuffer(bodyBytes))

	return bodyBytes, nil
}

// generateRequestHash creates a unique hash for the request based on configuration
func generateRequestHash(c *gin.Context, config *DuplicateRequestConfig) string {
	var hashComponents []string

	// Always include method and path
	hashComponents = append(hashComponents, c.Request.Method)
	hashComponents = append(hashComponents, c.Request.URL.Path)

	// Include query parameters if configured
	if config.IncludeQueryParams && c.Request.URL.RawQuery != "" {
		hashComponents = append(hashComponents, c.Request.URL.RawQuery)
	}

	// Include headers if configured
	if config.IncludeHeaders && len(config.IncludedHeaders) > 0 {
		for _, headerName := range config.IncludedHeaders {
			if headerValue := c.GetHeader(headerName); headerValue != "" {
				hashComponents = append(hashComponents, fmt.Sprintf("%s:%s", headerName, headerValue))
			}
		}
	}

	// Include request body if configured
	if config.IncludeBody && c.Request.Body != nil {
		// For POST/PUT/PATCH requests, try to read body
		if c.Request.Method == "POST" || c.Request.Method == "PUT" || c.Request.Method == "PATCH" || c.Request.Method == "DELETE" {
			// Read body safely without consuming it
			bodyBytes, err := readRequestBodySafely(c, config.MaxBodySize)
			if err != nil {
				// Log error but continue processing
				log.ErrorWithContext(c.Request.Context(), fmt.Sprintf("Failed to read request body for duplicate detection: %v", err))
			} else if len(bodyBytes) > 0 {
				hashComponents = append(hashComponents, string(bodyBytes))
			}
		}
	}

	// Create hash from components
	hashInput := strings.Join(hashComponents, "|")
	hash := md5.Sum([]byte(hashInput))
	return hex.EncodeToString(hash[:])
}

// DuplicateRequestStats holds statistics about duplicate request detection
type DuplicateRequestStats struct {
	TotalRequests     int64    `json:"total_requests"`
	DuplicateRequests int64    `json:"duplicate_requests"`
	WhitelistedURLs   []string `json:"whitelisted_urls"`
}

// GetDuplicateRequestStats returns statistics about duplicate request detection
func GetDuplicateRequestStats(ctx context.Context, redisClient *redis.Redis, config *DuplicateRequestConfig) (*DuplicateRequestStats, error) {
	// Get all keys with the prefix
	keys, err := redisClient.Keys(ctx, fmt.Sprintf("%s*", config.KeyPrefix))
	if err != nil {
		return nil, fmt.Errorf("failed to get Redis keys: %v", err)
	}

	stats := &DuplicateRequestStats{
		TotalRequests:     int64(len(keys)),
		DuplicateRequests: 0, // This would need to be tracked separately
		WhitelistedURLs:   config.WhitelistedURLs,
	}

	return stats, nil
}

// ClearDuplicateRequestCache clears all duplicate request cache entries
func ClearDuplicateRequestCache(ctx context.Context, redisClient *redis.Redis, config *DuplicateRequestConfig) error {
	keys, err := redisClient.Keys(ctx, fmt.Sprintf("%s*", config.KeyPrefix))
	if err != nil {
		return fmt.Errorf("failed to get Redis keys: %v", err)
	}

	for _, key := range keys {
		err := redisClient.Delete(ctx, key)
		if err != nil {
			log.ErrorWithContext(context.Background(), fmt.Sprintf("Failed to delete Redis key %s: %v", key, err))
		}
	}

	return nil
}
