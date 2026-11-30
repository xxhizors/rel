package log

import (
	"context"

	"github.com/xxhizors/rel/pkg/lib/common"
	"go.opentelemetry.io/otel/trace"
	"go.uber.org/zap"
)

var logger *zap.Logger

func InitialiseLogger() {
	logger, _ = zap.NewProduction(zap.AddCallerSkip(2))
}

func ensureLogger() {
	if logger == nil {
		InitialiseLogger()
	}
}

func fieldsWithContext(ctx context.Context, fields []zap.Field) []zap.Field {
	contextFields := getContextFields(ctx)
	return append(contextFields, fields...)
}

func getTenantID(ctx context.Context) string {
	if tenantID := ctx.Value("tenant_id"); tenantID != nil {
		if id, ok := tenantID.(string); ok && id != "" {
			return id
		}
	} else {
		type contextKeyTenantID string
		if tenantID := ctx.Value(contextKeyTenantID("tenant_id")); tenantID != nil {
			if id, ok := tenantID.(string); ok && id != "" {
				return id
			}
		}
	}
	return ""
}

// getContextFields extracts user ID, trace ID, and tenant ID from context and returns them as zap fields
func getContextFields(ctx context.Context) []zap.Field {
	var fields []zap.Field

	// Get user ID from context
	var userID string
	if userIDVal := ctx.Value("user_id"); userIDVal != nil {
		if id, ok := userIDVal.(string); ok && id != "" {
			userID = id
		}
	}
	if userID == "" {
		if userIDVal := ctx.Value(common.ContextKeyUserID("user_id")); userIDVal != nil {
			if id, ok := userIDVal.(string); ok && id != "" {
				userID = id
			}
		}
	}
	if userID != "" {
		fields = append(fields, zap.String("user_id", userID))
	}

	// Get trace ID from context value or OpenTelemetry span
	// Check both typed key (for context.WithValue) and string key (for backward compatibility)
	var traceID string
	type contextKeyTraceID string
	// First check typed key (preferred, avoids collisions)
	if traceIDVal := ctx.Value(contextKeyTraceID("trace_id")); traceIDVal != nil {
		if id, ok := traceIDVal.(string); ok && id != "" {
			traceID = id
		}
	}
	// Fallback to string key for backward compatibility
	if traceID == "" {
		if traceIDVal := ctx.Value("trace_id"); traceIDVal != nil {
			if id, ok := traceIDVal.(string); ok && id != "" {
				traceID = id
			}
		}
	}
	// Final fallback: extract trace ID from OpenTelemetry span if not found in context
	if traceID == "" {
		if span := trace.SpanFromContext(ctx); span != nil {
			if spanContext := span.SpanContext(); spanContext.IsValid() {
				traceID = spanContext.TraceID().String()
			}
		}
	}
	if traceID == "" {
		if traceIDVal := ctx.Value(common.ContextKeyTraceID("trace_id")); traceIDVal != nil {
			if id, ok := traceIDVal.(string); ok && id != "" {
				traceID = id
			}
		}
	}
	if traceID != "" {
		fields = append(fields, zap.String("trace_id", traceID))
	}

	// Get tenant ID from context (checks both string key for gin.Context and typed key for context.WithValue)
	// Note: We check both keys to support both gin.Context.Set("tenant_id") and context.WithValue patterns
	if tenantID := getTenantID(ctx); tenantID != "" {
		fields = append(fields, zap.String("tenant_id", tenantID))
	}

	return fields
}

// Context-aware logging functions
func InfoWithContext(ctx context.Context, msg string, fields ...zap.Field) {
	InfoWithContextSkip(ctx, msg, 0, fields...)
}

func ErrorWithContext(ctx context.Context, msg string, fields ...zap.Field) {
	ErrorWithContextSkip(ctx, msg, 0, fields...)
}

func DebugWithContext(ctx context.Context, msg string, fields ...zap.Field) {
	DebugWithContextSkip(ctx, msg, 0, fields...)
}

func WarnWithContext(ctx context.Context, msg string, fields ...zap.Field) {
	WarnWithContextSkip(ctx, msg, 0, fields...)
}

func FatalWithContext(ctx context.Context, msg string, fields ...zap.Field) {
	FatalWithContextSkip(ctx, msg, 0, fields...)
}

// *WithContextSkip allows to skip the custom caller in respective services and go to actual caller of the function
func InfoWithContextSkip(ctx context.Context, msg string, skip int, fields ...zap.Field) {
	ensureLogger()
	allFields := fieldsWithContext(ctx, fields)
	logger.WithOptions(zap.AddCallerSkip(skip)).Info(msg, allFields...)
}

func ErrorWithContextSkip(ctx context.Context, msg string, skip int, fields ...zap.Field) {
	ensureLogger()
	allFields := fieldsWithContext(ctx, fields)
	logger.WithOptions(zap.AddCallerSkip(skip)).Error(msg, allFields...)
}

func DebugWithContextSkip(ctx context.Context, msg string, skip int, fields ...zap.Field) {
	ensureLogger()
	allFields := fieldsWithContext(ctx, fields)
	logger.WithOptions(zap.AddCallerSkip(skip)).Debug(msg, allFields...)
}

func WarnWithContextSkip(ctx context.Context, msg string, skip int, fields ...zap.Field) {
	ensureLogger()
	allFields := fieldsWithContext(ctx, fields)
	logger.WithOptions(zap.AddCallerSkip(skip)).Warn(msg, allFields...)
}

func FatalWithContextSkip(ctx context.Context, msg string, skip int, fields ...zap.Field) {
	ensureLogger()
	allFields := fieldsWithContext(ctx, fields)
	logger.WithOptions(zap.AddCallerSkip(skip)).Fatal(msg, allFields...)
}
