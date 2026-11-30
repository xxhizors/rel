package log

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"go.uber.org/zap/zaptest"
)

func TestLogMiddleware_RequestID(t *testing.T) {
	// Set up test logger
	logger = zaptest.NewLogger(t)

	gin.SetMode(gin.TestMode)
	r := gin.New()

	middleware := NewLogMiddleware()
	r.Use(middleware.LogMiddleware())

	r.GET("/test", func(c *gin.Context) {
		requestID := GetRequestID(c)
		assert.NotEmpty(t, requestID)
		c.JSON(200, gin.H{"request_id": requestID})
	})

	w := httptest.NewRecorder()
	req, _ := http.NewRequest("GET", "/test", nil)
	r.ServeHTTP(w, req)

	assert.Equal(t, 200, w.Code)

	// Check that X-Request-ID header is set
	assert.NotEmpty(t, w.Header().Get("X-Request-ID"))
}

func TestLogMiddleware_RequestLogging(t *testing.T) {
	// Set up test logger with buffer to capture logs
	var logBuffer bytes.Buffer
	encoder := zap.NewProductionEncoderConfig()
	encoder.TimeKey = ""
	encoder.LevelKey = ""
	encoder.MessageKey = ""

	logger = zap.New(zapcore.NewCore(
		zapcore.NewJSONEncoder(encoder),
		zapcore.AddSync(&logBuffer),
		zapcore.InfoLevel,
	))

	gin.SetMode(gin.TestMode)
	r := gin.New()

	middleware := NewLogMiddleware()
	r.Use(middleware.LogMiddleware())

	r.POST("/test", func(c *gin.Context) {
		c.JSON(200, gin.H{"status": "success"})
	})

	// Test request with body
	requestBody := `{"test": "data"}`
	w := httptest.NewRecorder()
	req, _ := http.NewRequest("POST", "/test", bytes.NewBufferString(requestBody))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "test-agent")

	r.ServeHTTP(w, req)

	assert.Equal(t, 200, w.Code)

	// Verify log output contains expected fields
	logOutput := logBuffer.String()
	assert.Contains(t, logOutput, `"method":"POST"`)
	assert.Contains(t, logOutput, `"path":"/test"`)
	assert.Contains(t, logOutput, `"status_code":200`)
	assert.Contains(t, logOutput, `"user_agent":"test-agent"`)
	assert.Contains(t, logOutput, `"request_body":"{\"test\": \"data\"}"`)
}

func TestLogMiddleware_ErrorLogging(t *testing.T) {
	// Set up test logger with buffer to capture logs
	var logBuffer bytes.Buffer
	encoder := zap.NewProductionEncoderConfig()
	encoder.TimeKey = ""
	encoder.LevelKey = ""
	encoder.MessageKey = ""

	logger = zap.New(zapcore.NewCore(
		zapcore.NewJSONEncoder(encoder),
		zapcore.AddSync(&logBuffer),
		zapcore.InfoLevel,
	))

	gin.SetMode(gin.TestMode)
	r := gin.New()

	middleware := NewLogMiddleware()
	r.Use(middleware.LogMiddleware())

	r.GET("/error", func(c *gin.Context) {
		c.JSON(500, gin.H{"error": "internal server error"})
	})

	w := httptest.NewRecorder()
	req, _ := http.NewRequest("GET", "/error", nil)

	r.ServeHTTP(w, req)

	assert.Equal(t, 500, w.Code)

	// Verify log output contains error response body
	logOutput := logBuffer.String()
	assert.Contains(t, logOutput, `"status_code":500`)
	assert.Contains(t, logOutput, `"response_body":"{\"error\":\"internal server error\"}"`)
}

func TestLogMiddleware_LargeRequestBody(t *testing.T) {
	// Set up test logger with buffer to capture logs
	var logBuffer bytes.Buffer
	encoder := zap.NewProductionEncoderConfig()
	encoder.TimeKey = ""
	encoder.LevelKey = ""
	encoder.MessageKey = ""

	logger = zap.New(zapcore.NewCore(
		zapcore.NewJSONEncoder(encoder),
		zapcore.AddSync(&logBuffer),
		zapcore.InfoLevel,
	))

	gin.SetMode(gin.TestMode)
	r := gin.New()

	middleware := NewLogMiddleware()
	r.Use(middleware.LogMiddleware())

	r.POST("/large", func(c *gin.Context) {
		c.JSON(200, gin.H{"status": "success"})
	})

	// Create a large request body (> 10KB)
	largeBody := bytes.Repeat([]byte("x"), 10240)
	w := httptest.NewRecorder()
	req, _ := http.NewRequest("POST", "/large", bytes.NewBuffer(largeBody))

	r.ServeHTTP(w, req)

	assert.Equal(t, 200, w.Code)

	// Verify that large request body is not logged
	logOutput := logBuffer.String()
	assert.NotContains(t, logOutput, `"request_body"`)
}

func TestLogMiddleware_QueryParameters(t *testing.T) {
	// Set up test logger with buffer to capture logs
	var logBuffer bytes.Buffer
	encoder := zap.NewProductionEncoderConfig()
	encoder.TimeKey = ""
	encoder.LevelKey = ""
	encoder.MessageKey = ""

	logger = zap.New(zapcore.NewCore(
		zapcore.NewJSONEncoder(encoder),
		zapcore.AddSync(&logBuffer),
		zapcore.InfoLevel,
	))

	gin.SetMode(gin.TestMode)
	r := gin.New()

	middleware := NewLogMiddleware()
	r.Use(middleware.LogMiddleware())

	r.GET("/search", func(c *gin.Context) {
		c.JSON(200, gin.H{"status": "success"})
	})

	w := httptest.NewRecorder()
	req, _ := http.NewRequest("GET", "/search?q=test&page=1", nil)

	r.ServeHTTP(w, req)

	assert.Equal(t, 200, w.Code)

	// Verify query parameters are logged
	logOutput := logBuffer.String()
	assert.Contains(t, logOutput, `"query":"q=test&page=1"`)
}

func TestGetRequestID(t *testing.T) {
	// Set up test logger
	logger = zaptest.NewLogger(t)

	gin.SetMode(gin.TestMode)
	c, _ := gin.CreateTestContext(httptest.NewRecorder())

	// Test when request_id is not set
	requestID := GetRequestID(c)
	assert.Empty(t, requestID)

	// Test when request_id is set
	c.Set("request_id", "test-request-id")
	requestID = GetRequestID(c)
	assert.Equal(t, "test-request-id", requestID)
}
