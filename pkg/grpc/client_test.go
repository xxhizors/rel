package grpc_test

import (
	"context"
	"time"

	"github.com/xxhizors/rel/pkg/log"
	"go.uber.org/zap"

	"github.com/xxhizors/rel/pkg/grpc"
)

// ExampleNewClient demonstrates how to create a new gRPC client
func ExampleNewClient() {
	// Create a client with default configuration
	config := grpc.DefaultGRPCClientConfig("localhost:50051")
	client := grpc.NewClient(config)

	// Connect to the server
	ctx := context.Background()
	if err := client.Connect(ctx); err != nil {
		// Handle error
		return
	}
	defer func() {
		if closeErr := client.Close(); closeErr != nil {
			log.ErrorWithContext(ctx, "failed to close client", zap.Error(closeErr))
		}
	}()

	// Use the connection to create service clients
	// Example with a generated proto client:
	// conn, _ := client.GetConnection()
	// catalogClient := morpheusv1.NewCatalogServiceClient(conn)
	// response, err := catalogClient.GetCatalogItems(ctx, &morpheusv1.GetCatalogItemsRequest{Ids: []string{"1", "2"}})
}

// Example_clientWithTLS demonstrates how to create a client with TLS
func Example_clientWithTLS() {
	config := grpc.DefaultGRPCClientConfig("example.com:443").
		WithTLS(&grpc.TLSConfig{
			ServerName:         "example.com",
			CertFile:           "/path/to/client.crt",
			KeyFile:            "/path/to/client.key",
			CAFile:             "/path/to/ca.crt",
			InsecureSkipVerify: false,
		}).
		WithTimeout(15 * time.Second)

	client := grpc.NewClient(config)

	ctx := context.Background()
	if err := client.Connect(ctx); err != nil {
		// Handle error
		return
	}
	defer func() {
		if closeErr := client.Close(); closeErr != nil {
			log.ErrorWithContext(ctx, "failed to close client", zap.Error(closeErr))
		}
	}()
}

// Example_clientHealthCheck demonstrates how to perform a health check
func Example_clientHealthCheck() {
	config := grpc.DefaultGRPCClientConfig("localhost:50051")
	client := grpc.NewClient(config)

	ctx := context.Background()
	if err := client.Connect(ctx); err != nil {
		// Handle error
		return
	}
	defer func() {
		if closeErr := client.Close(); closeErr != nil {
			log.ErrorWithContext(ctx, "failed to close client", zap.Error(closeErr))
		}
	}()

	// Optionally wait for the connection to become ready
	_ = client.WaitForReady(ctx)

	// Perform health check
	if err := client.HealthCheck(ctx); err != nil {
		// Server is not healthy
		return
	}

	// Server is healthy, proceed with operations
}

// Example_clientWithCustomOptions demonstrates how to use custom dial options
func Example_clientWithCustomOptions() {
	config := grpc.DefaultGRPCClientConfig("localhost:50051").
		WithMaxMsgSize(10 * 1024 * 1024). // 10MB
		WithLogging(true).
		WithCallTimeout(60 * time.Second).
		WithKeepAlive(&grpc.KeepAliveConfig{
			Time:                60 * time.Second,
			Timeout:             10 * time.Second,
			PermitWithoutStream: true,
		})

	client := grpc.NewClient(config)

	ctx := context.Background()
	if err := client.Connect(ctx); err != nil {
		// Handle error
		return
	}
	defer func() {
		if closeErr := client.Close(); closeErr != nil {
			log.ErrorWithContext(ctx, "failed to close client", zap.Error(closeErr))
		}
	}()
}

// Example_clientWithRetry demonstrates retry configuration
func Example_clientWithRetry() {
	retryConfig := grpc.DefaultRetryConfig()
	retryConfig.MaxRetries = 5
	retryConfig.InitialBackoff = 200 * time.Millisecond
	retryConfig.MaxBackoff = 10 * time.Second
	retryConfig.BackoffMultiplier = 1.5

	config := grpc.DefaultGRPCClientConfig("localhost:50051").
		WithRetryConfig(retryConfig)

	client := grpc.NewClient(config)

	ctx := context.Background()
	if err := client.Connect(ctx); err != nil {
		// Handle error
		return
	}
	defer func() {
		if closeErr := client.Close(); closeErr != nil {
			log.ErrorWithContext(ctx, "failed to close client", zap.Error(closeErr))
		}
	}()
}

// Example_clientWithHeaders demonstrates default headers/metadata
func Example_clientWithHeaders() {
	config := grpc.DefaultGRPCClientConfig("localhost:50051").
		WithDefaultHeaders(map[string]string{
			"authorization": "Bearer token123",
			"x-request-id":  "req-123",
		})

	client := grpc.NewClient(config)

	ctx := context.Background()
	if err := client.Connect(ctx); err != nil {
		// Handle error
		return
	}
	defer func() {
		if closeErr := client.Close(); closeErr != nil {
			log.ErrorWithContext(ctx, "failed to close client", zap.Error(closeErr))
		}
	}()

	// All requests will include the default headers
	// You can also add per-request headers:
	ctx = client.WithMetadata(ctx, map[string]string{
		"x-custom-header": "custom-value",
	})
}

// Example_clientWithPerCallTimeout demonstrates using the client's call timeout helper
func Example_clientWithPerCallTimeout() {
	config := grpc.DefaultGRPCClientConfig("localhost:50051").
		WithCallTimeout(5 * time.Second)

	client := grpc.NewClient(config)

	ctx := context.Background()
	if err := client.Connect(ctx); err != nil {
		// Handle error
		return
	}
	defer func() {
		if closeErr := client.Close(); closeErr != nil {
			log.ErrorWithContext(ctx, "failed to close client", zap.Error(closeErr))
		}
	}()

	// Derive a context that will be automatically cancelled after the configured call timeout
	callCtx, cancel := client.WithTimeout(ctx)
	defer cancel()

	// Use callCtx when invoking RPCs
	_ = callCtx
}

// Example_clientReconnect demonstrates reconnecting a client
func Example_clientReconnect() {
	config := grpc.DefaultGRPCClientConfig("localhost:50051")
	client := grpc.NewClient(config)

	ctx := context.Background()
	if err := client.Connect(ctx); err != nil {
		// Handle error
		return
	}
	defer func() {
		if closeErr := client.Close(); closeErr != nil {
			log.ErrorWithContext(ctx, "failed to close client", zap.Error(closeErr))
		}
	}()

	// Trigger a reconnect (for example after a transient failure)
	if err := client.Reconnect(ctx); err != nil {
		// Handle error
		return
	}
}
