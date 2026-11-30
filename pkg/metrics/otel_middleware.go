package metrics

import (
	"context"

	"github.com/gin-gonic/gin"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"
	"google.golang.org/grpc"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

// contextKeyTraceID is a custom type for trace_id context key to avoid collisions
type contextKeyTraceID string

const traceIDKey contextKeyTraceID = "trace_id"

func OpenTelemetrySpanMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		// Get the tracer
		tracer := otel.Tracer("gin-middleware")

		// Extract span context from incoming request headers
		spanCtx := otel.GetTextMapPropagator().Extract(c.Request.Context(), propagation.HeaderCarrier(c.Request.Header))

		// Start a new span for the HTTP request
		ctx, span := tracer.Start(spanCtx, c.FullPath(),
			trace.WithSpanKind(trace.SpanKindServer),
			trace.WithAttributes(
				attribute.String("http.method", c.Request.Method),
				attribute.String("http.url", c.Request.URL.String()),
				attribute.String("http.route", c.FullPath()),
				attribute.String("http.user_agent", c.Request.UserAgent()),
				attribute.String("http.remote_addr", c.ClientIP()),
			))

		// Store the span context in Gin context for later use
		c.Set("span_context", span.SpanContext())
		c.Set("current_span", span)
		c.Set("trace_id", span.SpanContext().TraceID().String())

		// Replace the request context with our traced context
		c.Request = c.Request.WithContext(ctx)

		// Process the request
		c.Next()

		// Add response attributes to the span
		span.SetAttributes(
			attribute.Int("http.status_code", c.Writer.Status()),
			attribute.Int("http.response_size", c.Writer.Size()),
		)

		// Record any errors
		if len(c.Errors) > 0 {
			span.RecordError(c.Errors.Last().Err)
			span.SetStatus(codes.Error, c.Errors.String())
		} else {
			span.SetStatus(codes.Ok, "")
		}

		// End the span
		span.End()
	}
}

// CreateTracedContext creates a proper Go context with span information from Gin context
func CreateTracedContext(c *gin.Context) context.Context {
	if c == nil {
		return context.Background()
	}

	// Try to get the span context from Gin context
	if spanCtxInterface, exists := c.Get("span_context"); exists {
		if spanCtx, ok := spanCtxInterface.(trace.SpanContext); ok && spanCtx.IsValid() {
			// Create a new context with the span context
			return trace.ContextWithSpanContext(c.Request.Context(), spanCtx)
		}
	}

	// Fallback to the request context
	return c.Request.Context()
}

// GetSpanFromGinContext extracts the span context from Gin context and creates a proper Go context
func GetCtxFromGinContext(c *gin.Context) context.Context {
	if c == nil {
		return context.Background()
	}

	// Try to get the span context from Gin context
	if spanCtxInterface, exists := c.Get("span_context"); exists {
		if spanCtx, ok := spanCtxInterface.(trace.SpanContext); ok && spanCtx.IsValid() {
			// Create a new context with the span context
			return trace.ContextWithSpanContext(c, spanCtx)
		}
	}

	return c
}

// GetCurrentSpanFromGinContext extracts the current span from Gin context
func GetCurrentSpanFromGinContext(c *gin.Context) trace.Span {
	if c == nil {
		return trace.SpanFromContext(context.Background())
	}

	if spanInterface, exists := c.Get("current_span"); exists {
		if span, ok := spanInterface.(trace.Span); ok {
			return span
		}
	}

	return trace.SpanFromContext(c.Request.Context())
}

// OpenTelemetryGRPCServerInterceptor returns a gRPC server unary interceptor for distributed tracing
func OpenTelemetryGRPCServerInterceptor() grpc.UnaryServerInterceptor {
	return func(
		ctx context.Context,
		req interface{},
		info *grpc.UnaryServerInfo,
		handler grpc.UnaryHandler,
	) (interface{}, error) {
		// Get the tracer
		tracer := otel.Tracer("grpc-server")

		// Extract span context from incoming metadata
		md, ok := metadata.FromIncomingContext(ctx)
		if !ok {
			md = metadata.New(nil)
		}

		// Extract trace context from metadata
		// If no trace context exists in metadata, Extract returns a context without a valid span context
		// In that case, tracer.Start() will automatically create a new root span with a new trace ID
		spanCtx := otel.GetTextMapPropagator().Extract(ctx, metadataTextMapCarrier(md))

		// Start a new span for the gRPC request
		// This will either continue an existing trace (if spanCtx contains one) or create a new root trace
		ctx, span := tracer.Start(spanCtx, info.FullMethod,
			trace.WithSpanKind(trace.SpanKindServer),
			trace.WithAttributes(
				attribute.String("rpc.system", "grpc"),
				attribute.String("rpc.service", info.FullMethod),
				attribute.String("rpc.method", info.FullMethod),
			))

		// Store trace_id in context for logging interceptor to use
		// For newly created spans (including root spans), span.SpanContext() is always valid
		if spanContext := span.SpanContext(); spanContext.IsValid() {
			ctx = context.WithValue(ctx, traceIDKey, spanContext.TraceID().String())
		}

		// Call the handler
		resp, err := handler(ctx, req)

		// Extract gRPC status if available
		if err != nil {
			if st, ok := status.FromError(err); ok {
				span.SetAttributes(
					attribute.String("rpc.grpc.status_code", st.Code().String()),
					attribute.Int("rpc.grpc.status_code_int", int(st.Code())),
				)
				span.RecordError(err)
				span.SetStatus(codes.Error, st.Message())
			} else {
				span.RecordError(err)
				span.SetStatus(codes.Error, err.Error())
			}
		} else {
			span.SetAttributes(
				attribute.String("rpc.grpc.status_code", "OK"),
				attribute.Int("rpc.grpc.status_code_int", 0),
			)
			span.SetStatus(codes.Ok, "")
		}

		// End the span
		span.End()

		return resp, err
	}
}

// OpenTelemetryGRPCClientInterceptor returns a gRPC client unary interceptor for distributed tracing
func OpenTelemetryGRPCClientInterceptor() grpc.UnaryClientInterceptor {
	return func(
		ctx context.Context,
		method string,
		req, reply interface{},
		cc *grpc.ClientConn,
		invoker grpc.UnaryInvoker,
		opts ...grpc.CallOption,
	) error {
		// Get the tracer
		tracer := otel.Tracer("grpc-client")

		// Determine the span context to use for trace continuation
		// This supports both scenarios:
		// 1. Called from Gin router: span is already in context (from c.Request.Context())
		// 2. Called from gRPC server: span is already in context (from server interceptor)
		// 3. Edge case: trace context might be in metadata but not yet in context
		spanCtx := ctx

		// Check if there's already an active span in the context
		// If not, try to extract trace context from metadata as a fallback
		// This handles edge cases where trace context might be in metadata but not yet extracted
		if span := trace.SpanFromContext(ctx); span == nil || !span.SpanContext().IsValid() {
			// No valid span in context, try extracting from metadata
			if outgoingMD, ok := metadata.FromOutgoingContext(ctx); ok {
				// Extract trace context from metadata
				// If no trace context exists in metadata, Extract returns the context unchanged
				extractedCtx := otel.GetTextMapPropagator().Extract(ctx, metadataTextMapCarrier(outgoingMD))
				// Only use extracted context if it has a valid span context
				if extractedSpan := trace.SpanFromContext(extractedCtx); extractedSpan != nil && extractedSpan.SpanContext().IsValid() {
					spanCtx = extractedCtx
				}
			}
		}

		// Start a new span for the gRPC call
		// This will either continue an existing trace (if spanCtx contains one) or create a new root trace
		// tracer.Start() automatically handles trace continuation from the context
		ctx, span := tracer.Start(spanCtx, method,
			trace.WithSpanKind(trace.SpanKindClient),
			trace.WithAttributes(
				attribute.String("rpc.system", "grpc"),
				attribute.String("rpc.service", method),
				attribute.String("rpc.method", method),
				attribute.String("rpc.net.peer.name", cc.Target()),
			))

		// Inject trace context into metadata for propagation to downstream services
		md, ok := metadata.FromOutgoingContext(ctx)
		if !ok {
			md = metadata.New(nil)
		}
		otel.GetTextMapPropagator().Inject(ctx, metadataTextMapCarrier(md))
		ctx = metadata.NewOutgoingContext(ctx, md)

		// Call the invoker
		err := invoker(ctx, method, req, reply, cc, opts...)

		// Extract gRPC status if available
		if err != nil {
			if st, ok := status.FromError(err); ok {
				span.SetAttributes(
					attribute.String("rpc.grpc.status_code", st.Code().String()),
					attribute.Int("rpc.grpc.status_code_int", int(st.Code())),
				)
				span.RecordError(err)
				span.SetStatus(codes.Error, st.Message())
			} else {
				span.RecordError(err)
				span.SetStatus(codes.Error, err.Error())
			}
		} else {
			span.SetAttributes(
				attribute.String("rpc.grpc.status_code", "OK"),
				attribute.Int("rpc.grpc.status_code_int", 0),
			)
			span.SetStatus(codes.Ok, "")
		}

		// End the span
		span.End()

		return err
	}
}

// metadataTextMapCarrier is a helper to convert gRPC metadata to a text map carrier for OpenTelemetry propagation
type metadataTextMapCarrier metadata.MD

// Get returns the value associated with the passed key.
func (m metadataTextMapCarrier) Get(key string) string {
	values := metadata.MD(m).Get(key)
	if len(values) == 0 {
		return ""
	}
	return values[0]
}

// Set stores the key-value pair.
func (m metadataTextMapCarrier) Set(key, value string) {
	metadata.MD(m).Set(key, value)
}

// Keys lists the keys stored in this carrier.
func (m metadataTextMapCarrier) Keys() []string {
	keys := make([]string, 0, len(m))
	for k := range metadata.MD(m) {
		keys = append(keys, k)
	}
	return keys
}
