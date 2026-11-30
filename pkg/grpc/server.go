package grpc

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"runtime"
	"time"

	"github.com/xxhizors/rel/pkg/log"
	"github.com/xxhizors/rel/pkg/metrics"
	"go.uber.org/zap"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/health"
	"google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/status"
)

type GRPCConfig struct {
	Address string
}

// Server represents the gRPC server
type Server struct {
	grpcServer *grpc.Server
	config     *GRPCConfig
	healthSvc  *health.Server
}

// NewServer creates a new gRPC server instance
func NewServer(cfg *GRPCConfig) *Server {
	// Create gRPC server with chained interceptors:
	// 1. Metadata (extracts tenant ID from metadata and stores in context)
	// 2. OpenTelemetry (for distributed tracing, reads tenant ID from context)
	// 3. Recovery (catches panics)
	// 4. Logging (logs requests/responses)
	opts := []grpc.ServerOption{
		grpc.ChainUnaryInterceptor(
			MetadataServerInterceptor(),
			metrics.OpenTelemetryGRPCServerInterceptor(),
			recoveryInterceptor,
			loggingInterceptor,
		),
	}

	grpcServer := grpc.NewServer(opts...)

	// Register health service
	healthSvc := health.NewServer()
	grpc_health_v1.RegisterHealthServer(grpcServer, healthSvc)
	healthSvc.SetServingStatus("", grpc_health_v1.HealthCheckResponse_SERVING)

	return &Server{
		grpcServer: grpcServer,
		config:     cfg,
		healthSvc:  healthSvc,
	}
}

// RegisterService registers a service with the gRPC server
func (s *Server) RegisterService(desc *grpc.ServiceDesc, impl interface{}) {
	s.grpcServer.RegisterService(desc, impl)
}

// Start starts the gRPC server
func (s *Server) Start() error {
	address := s.config.Address
	listener, err := net.Listen("tcp", address)
	if err != nil {
		return fmt.Errorf("failed to listen on %s: %w", address, err)
	}

	log.InfoWithContext(context.Background(), fmt.Sprintf("gRPC server starting on %s", address))

	if err := s.grpcServer.Serve(listener); err != nil {
		return fmt.Errorf("failed to serve gRPC: %w", err)
	}

	return nil
}

// Stop gracefully stops the gRPC server
func (s *Server) Stop() {
	log.InfoWithContext(context.Background(), "Stopping gRPC server...")
	s.healthSvc.SetServingStatus("", grpc_health_v1.HealthCheckResponse_NOT_SERVING)
	s.grpcServer.GracefulStop()
	log.InfoWithContext(context.Background(), "gRPC server stopped")
}

// GetServer returns the underlying gRPC server
func (s *Server) GetServer() *grpc.Server {
	return s.grpcServer
}

// recoveryInterceptor recovers from panics and logs them using the log package
func recoveryInterceptor(
	ctx context.Context,
	req interface{},
	info *grpc.UnaryServerInfo,
	handler grpc.UnaryHandler,
) (resp interface{}, err error) {
	defer func() {
		if r := recover(); r != nil {
			// Get stack trace
			stack := make([]byte, 4096)
			stackSize := runtime.Stack(stack, false)

			// Log the panic with context fields
			log.ErrorWithContext(ctx, "Panic recovered in gRPC handler",
				zap.Any("error", r),
				zap.String("method", info.FullMethod),
				zap.String("stack", string(stack[:stackSize])),
			)

			// Return internal error status instead of panicking
			err = status.Errorf(codes.Internal, "internal server error: %v", r)
		}
	}()

	return handler(ctx, req)
}

// loggingInterceptor logs gRPC requests and responses with timing and context information
func loggingInterceptor(
	ctx context.Context,
	req interface{},
	info *grpc.UnaryServerInfo,
	handler grpc.UnaryHandler,
) (interface{}, error) {
	startTime := time.Now()

	// Serialize request for logging
	var requestJSON string
	if reqJSON, err := json.Marshal(req); err == nil {
		requestJSON = string(reqJSON)
	} else {
		requestJSON = fmt.Sprintf("<failed to serialize: %v>", err)
	}

	// Log incoming request
	log.InfoWithContext(ctx, "gRPC request started",
		zap.String("method", info.FullMethod),
		zap.String("request", requestJSON),
	)

	// Call the handler
	resp, err := handler(ctx, req)

	// Calculate duration
	duration := time.Since(startTime)

	// Serialize response for logging
	var responseJSON string
	if resp != nil {
		if respJSON, marshalErr := json.Marshal(resp); marshalErr == nil {
			responseJSON = string(respJSON)
		} else {
			responseJSON = fmt.Sprintf("<failed to serialize: %v>", marshalErr)
		}
	}

	// Prepare log fields
	logFields := []zap.Field{
		zap.String("method", info.FullMethod),
		zap.String("request", requestJSON),
		zap.Duration("duration", duration),
	}

	// Log based on result
	if err != nil {
		// Extract gRPC status if available
		if st, ok := status.FromError(err); ok {
			logFields = append(logFields,
				zap.String("grpc_code", st.Code().String()),
				zap.String("grpc_message", st.Message()),
			)
		}
		logFields = append(logFields, zap.Error(err))
		if responseJSON != "" {
			logFields = append(logFields, zap.String("response", responseJSON))
		}

		// Log error with context
		log.ErrorWithContext(ctx, "gRPC request failed", logFields...)
	} else {
		// Add response to log fields for successful requests
		if responseJSON != "" {
			logFields = append(logFields, zap.String("response", responseJSON))
		}
		// Log success
		log.InfoWithContext(ctx, "gRPC request completed", logFields...)
	}

	return resp, err
}
