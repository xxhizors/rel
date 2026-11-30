package log

import (
	"bytes"
	"io"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/xxhizors/rel/pkg/metrics"
	"github.com/google/uuid"
	"go.opentelemetry.io/otel/trace"
	"go.uber.org/zap"
)

type LogMiddleware struct {
}

// NewLogMiddleware creates a new LogMiddleware instance
func NewLogMiddleware() *LogMiddleware {
	return &LogMiddleware{}
}

// LogMiddleware returns a Gin middleware function for comprehensive request logging
func (l *LogMiddleware) LogMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		startTime := time.Now()
		requestID := uuid.New().String()

		metrics.GetMetricsAdapter().IncrementCounter("request_count", 1)

		// Set request ID in context for use in other parts of the application
		c.Set("request_id", requestID)
		c.Header("X-Request-ID", requestID)

		// Capture request body (with size limit to avoid memory issues)
		var requestBody []byte
		if c.Request.Body != nil {
			requestBody, _ = io.ReadAll(c.Request.Body)
			c.Request.Body = io.NopCloser(bytes.NewBuffer(requestBody))
		}

		// Create a custom response writer to capture response details
		blw := &bodyLogWriter{body: bytes.NewBufferString(""), ResponseWriter: c.Writer}
		c.Writer = blw

		// Process request
		c.Next()

		// Calculate duration
		duration := time.Since(startTime)

		var logFields []zap.Field

		logFields = append(logFields, []zap.Field{
			zap.String("path", c.Request.URL.Path),
		}...)

		var traceID string
		if span := trace.SpanFromContext(c.Request.Context()); span != nil {
			if spanContext := span.SpanContext(); spanContext.IsValid() {
				traceID = spanContext.TraceID().String()
			}
		}

		userEmail := ""
		updatedUserEmail, exists := c.Get("user_email")
		if exists {
			userEmail = updatedUserEmail.(string)
		}

		userID := ""
		updatedUserID, exists := c.Get("user_id")
		if exists {
			userID = updatedUserID.(string)
		}

		tenantID := getTenantID(c)

		// Add request body if present and not too large
		if len(requestBody) > 0 && len(requestBody) < 10240 { // Only log if < 10KB
			logFields = append(logFields, zap.String("request_body", string(requestBody)))
		}

		// Add response body for error status codes (with size limit)
		if c.Writer.Status() >= 400 && blw.body.Len() > 0 && blw.body.Len() < 10240 {
			logFields = append(logFields, zap.String("response_body", blw.body.String()))
		}

		// Add any errors from context
		if len(c.Errors) > 0 {
			logFields = append(logFields, zap.Strings("errors", c.Errors.Errors()))
		}

		logFields = append(logFields, []zap.Field{
			zap.String("trace_id", traceID),
			zap.String("user_email", userEmail),
			zap.String("user_id", userID),
			zap.String("tenant_id", tenantID),
			zap.String("method", c.Request.Method),
			zap.String("query", c.Request.URL.RawQuery),
			zap.String("remote_addr", c.ClientIP()),
			zap.String("user_agent", c.Request.UserAgent()),
			zap.Int("status_code", c.Writer.Status()),
			zap.Duration("duration", duration),
			zap.Int("response_size", c.Writer.Size()),
		}...)

		// Log based on status code
		switch {
		case c.Writer.Status() >= 500:
			metrics.GetMetricsAdapter().IncrementCounter("error_count", 1)
			logger.Error("HTTP Request", logFields...)
		case c.Writer.Status() >= 400:
			metrics.GetMetricsAdapter().IncrementCounter("error_count", 1)
			logger.Warn("HTTP Request", logFields...)
		default:
			logger.Info("HTTP Request", logFields...)
		}
	}
}

// bodyLogWriter is a custom response writer that captures the response body
type bodyLogWriter struct {
	gin.ResponseWriter
	body *bytes.Buffer
}

func (w *bodyLogWriter) Write(b []byte) (int, error) {
	w.body.Write(b)
	return w.ResponseWriter.Write(b)
}

func (w *bodyLogWriter) WriteString(s string) (int, error) {
	w.body.WriteString(s)
	return w.ResponseWriter.WriteString(s)
}

// GetRequestID retrieves the request ID from the Gin context
func GetRequestID(c *gin.Context) string {
	if requestID, exists := c.Get("request_id"); exists {
		if id, ok := requestID.(string); ok {
			return id
		}
	}
	return ""
}

// RecoveryMiddleware returns a Gin middleware function that recovers from panics
// and prevents the container from crashing
func RecoveryMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		defer func() {
			if err := recover(); err != nil {
				// Extract tenant ID from context if available
				tenantID := getTenantID(c)

				// Log the panic with stack trace
				logger.Error("Panic recovered in HTTP handler",
					zap.Any("error", err),
					zap.String("path", c.Request.URL.Path),
					zap.String("method", c.Request.Method),
					zap.String("request_id", GetRequestID(c)),
					zap.String("tenant_id", tenantID),
				)

				// Return 500 error response
				c.JSON(500, gin.H{
					"error":   "Internal server error",
					"message": "An unexpected error occurred",
				})
				c.Abort()
			}
		}()
		c.Next()
	}
}
