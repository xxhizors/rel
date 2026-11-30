package grpc

import (
	"context"

	"google.golang.org/grpc"
	"google.golang.org/grpc/metadata"
)

// ContextKey is a custom type for context keys to avoid collisions
type ContextKey string

// TenantIDKey is the context key for tenant ID
// Services can use this to extract tenant ID from context: ctx.Value(grpc.TenantIDKey)
const TenantIDKey ContextKey = "tenant_id"

// HeadersKey is the context key for headers map
const HeadersKey ContextKey = "headers"

// GetTenantIDFromContext extracts tenant ID from context
// It checks both the typed key (TenantIDKey) and string key ("tenant_id") for backward compatibility
// Returns empty string if tenant ID is not found
func GetTenantIDFromContext(ctx context.Context) string {
	// First check typed key (preferred, avoids collisions)
	if tenantIDVal := ctx.Value(TenantIDKey); tenantIDVal != nil {
		if id, ok := tenantIDVal.(string); ok && id != "" {
			return id
		}
	}
	// Fallback to string key for backward compatibility
	if tenantIDVal := ctx.Value("tenant_id"); tenantIDVal != nil {
		if id, ok := tenantIDVal.(string); ok && id != "" {
			return id
		}
	}
	return ""
}

// MetadataServerInterceptor extracts metadata (like tenant ID) from incoming gRPC requests
// and stores it in context for use by handlers and other interceptors
func MetadataServerInterceptor() grpc.UnaryServerInterceptor {
	return func(
		ctx context.Context,
		req interface{},
		info *grpc.UnaryServerInfo,
		handler grpc.UnaryHandler,
	) (interface{}, error) {
		// Extract metadata from incoming context
		md, ok := metadata.FromIncomingContext(ctx)
		if !ok {
			md = metadata.New(nil)
		}

		// Map incoming metadata into a generic headers map on the context
		if len(md) > 0 {
			headers := make(map[string]string, len(md))
			for k, vals := range md {
				if len(vals) > 0 && vals[0] != "" {
					headers[k] = vals[0]
				}
			}
			if len(headers) > 0 {
				ctx = context.WithValue(ctx, HeadersKey, headers)
			}
		}

		// Extract tenant ID from incoming metadata
		// Check common metadata keys: x-tenant-id (most common), tenant-id, tenant_id
		var tenantID string
		if values := md.Get("x-tenant-id"); len(values) > 0 && values[0] != "" {
			tenantID = values[0]
		} else if values := md.Get("tenant-id"); len(values) > 0 && values[0] != "" {
			tenantID = values[0]
		} else if values := md.Get("tenant_id"); len(values) > 0 && values[0] != "" {
			tenantID = values[0]
		}

		// Store tenant ID in context if found
		if tenantID != "" {
			ctx = context.WithValue(ctx, TenantIDKey, tenantID)
		}

		// Call the handler with updated context
		return handler(ctx, req)
	}
}

// MetadataClientInterceptor extracts metadata (like tenant ID) from context
// and injects it into outgoing gRPC requests
func MetadataClientInterceptor() grpc.UnaryClientInterceptor {
	return func(
		ctx context.Context,
		method string,
		req, reply interface{},
		cc *grpc.ClientConn,
		invoker grpc.UnaryInvoker,
		opts ...grpc.CallOption,
	) error {
		// Extract tenant ID from context
		tenantID := GetTenantIDFromContext(ctx)

		// Get or create outgoing metadata
		md, ok := metadata.FromOutgoingContext(ctx)
		if !ok {
			md = metadata.New(nil)
		}

		// Inject tenant ID into metadata if found (use x-tenant-id as the standard key)
		if tenantID != "" {
			md.Set("x-tenant-id", tenantID)
		}

		// Create new context with updated metadata
		ctx = metadata.NewOutgoingContext(ctx, md)

		// Call the invoker with updated context
		return invoker(ctx, method, req, reply, cc, opts...)
	}
}
