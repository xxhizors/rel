package lib

import (
	"context"
	"errors"

	"github.com/gin-gonic/gin"
	"github.com/xxhizors/rel/pkg/grpc"
	"github.com/xxhizors/rel/pkg/lib/common"
	"github.com/xxhizors/rel/pkg/log"
	"github.com/xxhizors/rel/pkg/metrics"
)

type CustomContext struct {
	Ctx context.Context
}

func NewCustomContext(ctx context.Context) CustomContext {
	if val, ok := ctx.(*gin.Context); ok {
		ctx = metrics.GetCtxFromGinContext(val)
	}

	customCtx := CustomContext{Ctx: ctx}
	if ctx.Value("user_id") != nil {
		customCtx = customCtx.WithUserID(ctx.Value("user_id").(string))
	}

	// Extract trace ID from context and store it for easy access
	if ctx.Value("trace_id") != nil {
		customCtx = customCtx.WithTraceID(ctx.Value("trace_id").(string))
	}

	if ctx.Value("user_email") != nil {
		customCtx = customCtx.WithUserEmail(ctx.Value("user_email").(string))
	}

	if ctx.Value("tenant_id") != nil {
		customCtx = customCtx.WithTenantID(ctx.Value("tenant_id").(string))
	}

	return customCtx
}

func (c CustomContext) GetUserID(ctx CustomContext) (string, CustomError) {
	userID := ctx.Ctx.Value(common.ContextKeyUserID("user_id"))
	if userID == nil {
		return "", NewCustomError(ctx, ErrorCodeInvalidUser, errors.New("user ID not found in context"))
	}
	return userID.(string), EmptyCustomError()
}

func (c CustomContext) GetUserEmail(ctx CustomContext) string {
	userEmail := ctx.Ctx.Value(common.ContextKeyUserEmail("user_email"))
	if userEmail == nil {
		return ""
	}
	return userEmail.(string)
}

func (c CustomContext) WithUserID(userID string) CustomContext {
	return CustomContext{Ctx: context.WithValue(c.Ctx, common.ContextKeyUserID("user_id"), userID)}
}

func (c CustomContext) WithTraceID(traceID string) CustomContext {
	return CustomContext{Ctx: context.WithValue(c.Ctx, common.ContextKeyTraceID("trace_id"), traceID)}
}

func (c CustomContext) WithUserEmail(userEmail string) CustomContext {
	return CustomContext{Ctx: context.WithValue(c.Ctx, common.ContextKeyUserEmail("user_email"), userEmail)}
}

func (c CustomContext) GetTraceID() string {
	if traceID := c.Ctx.Value(common.ContextKeyTraceID("trace_id")); traceID != nil {
		if id, ok := traceID.(string); ok && id != "" {
			return id
		}
	}
	return ""
}

func (c CustomContext) WithTenantID(tenantID string) CustomContext {
	return CustomContext{Ctx: context.WithValue(c.Ctx, grpc.TenantIDKey, tenantID)}
}

// WithTenantID adds tenant ID to context
func WithTenantID(ctx context.Context, tenantId string) context.Context {
	return context.WithValue(ctx, grpc.TenantIDKey, tenantId)
}

// GetTenantID retrieves tenant ID directly from context.Context
// This is a standalone function for convenience when you have a context.Context directly
// It checks both the typed key (for context.WithValue) and string key (for gin.Context.Set)
// Returns empty string and false if tenant ID is not found
func GetTenantID(ctx context.Context) (string, bool) {
	// Try typed key first (for context.WithValue)
	if tenantId, ok := ctx.Value(grpc.TenantIDKey).(string); ok && tenantId != "" {
		return tenantId, true
	}
	// Fallback to string key (for gin.Context.Set)
	if tenantId, ok := ctx.Value("tenant_id").(string); ok && tenantId != "" {
		return tenantId, true
	}

	log.ErrorWithContext(ctx, "Tenant ID not found in context")
	metrics.GetMetricsAdapter().IncrementCounter("tenant_id_not_found", 1)

	return "", false
}

// GetHeaders returns all headers stored on the CustomContext, if any.
func (c CustomContext) GetHeaders() map[string]string {
	if headers, ok := c.Ctx.Value(grpc.HeadersKey).(map[string]string); ok && headers != nil {
		return headers
	}
	return nil
}

// GetHeader returns a single header value by name from the CustomContext.
// If no headers are present or the specific header is not found, it returns an empty string.
func (c CustomContext) GetHeader(name string) string {
	headers := c.GetHeaders()
	if headers == nil {
		return ""
	}
	if val, ok := headers[name]; ok {
		return val
	}
	return ""
}
