package grpc

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"fmt"
	"os"
	"sync"
	"time"

	"github.com/xxhizors/rel/pkg/log"
	"github.com/xxhizors/rel/pkg/metrics"
	"go.uber.org/zap"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/connectivity"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/keepalive"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

// Client represents a gRPC client with connection management
type Client struct {
	config       *GRPCClientConfig
	conn         *grpc.ClientConn
	connMu       sync.RWMutex
	healthClient grpc_health_v1.HealthClient
}

// GRPCClientConfig holds configuration for the gRPC client
type GRPCClientConfig struct {
	// Address is the target server address (e.g., "localhost:50051")
	Address string

	// Timeout is the connection timeout
	Timeout time.Duration

	// CallTimeout is the default timeout for RPC calls (default: 30s)
	CallTimeout time.Duration

	// UseTLS enables TLS for the connection
	UseTLS bool

	// TLSConfig holds TLS configuration (optional, used when UseTLS is true)
	TLSConfig *TLSConfig

	// KeepAlive configuration
	KeepAlive *KeepAliveConfig

	// MaxMsgSize is the maximum message size in bytes (default: 4MB)
	MaxMsgSize int

	// EnableLogging enables request/response logging
	EnableLogging bool

	// RetryConfig holds retry configuration for failed calls
	RetryConfig *RetryConfig

	// DefaultHeaders are metadata headers sent with every request
	DefaultHeaders map[string]string

	// CustomDialOptions allows adding custom gRPC dial options
	CustomDialOptions []grpc.DialOption
}

// RetryConfig holds retry configuration
type RetryConfig struct {
	// MaxRetries is the maximum number of retry attempts (default: 3)
	MaxRetries int

	// InitialBackoff is the initial backoff duration (default: 100ms)
	InitialBackoff time.Duration

	// MaxBackoff is the maximum backoff duration (default: 5s)
	MaxBackoff time.Duration

	// BackoffMultiplier is the multiplier for exponential backoff (default: 2.0)
	BackoffMultiplier float64

	// RetryableStatusCodes are gRPC status codes that should be retried
	RetryableStatusCodes []uint32
}

// TLSConfig holds TLS configuration
type TLSConfig struct {
	// CertFile is the path to the client certificate file
	CertFile string

	// KeyFile is the path to the client key file
	KeyFile string

	// CAFile is the path to the CA certificate file
	CAFile string

	// ServerName is the server name for certificate verification
	ServerName string

	// InsecureSkipVerify skips certificate verification (not recommended for production)
	InsecureSkipVerify bool
}

// KeepAliveConfig holds keepalive configuration
type KeepAliveConfig struct {
	// Time is the keepalive time interval
	Time time.Duration

	// Timeout is the keepalive timeout
	Timeout time.Duration

	// PermitWithoutStream allows keepalive pings even when there are no active streams
	PermitWithoutStream bool
}

// NewClient creates a new gRPC client with the provided configuration
func NewClient(config *GRPCClientConfig) *Client {
	if config == nil {
		config = &GRPCClientConfig{}
	}

	// Set defaults
	if config.Timeout == 0 {
		config.Timeout = 10 * time.Second
	}
	if config.CallTimeout == 0 {
		config.CallTimeout = 30 * time.Second
	}
	if config.MaxMsgSize == 0 {
		config.MaxMsgSize = 4 * 1024 * 1024 // 4MB default
	}
	if config.RetryConfig == nil {
		config.RetryConfig = &RetryConfig{
			MaxRetries:        3,
			InitialBackoff:    100 * time.Millisecond,
			MaxBackoff:        5 * time.Second,
			BackoffMultiplier: 2.0,
			RetryableStatusCodes: []uint32{
				uint32(codes.Unavailable),
				uint32(codes.DeadlineExceeded),
				uint32(codes.ResourceExhausted),
			},
		}
	}

	return &Client{
		config: config,
	}
}

// Connect establishes a connection to the gRPC server
func (c *Client) Connect(ctx context.Context) error {
	c.connMu.Lock()
	defer c.connMu.Unlock()

	if c.conn != nil {
		// Connection already exists, check if it's still valid
		if c.conn.GetState().String() != "SHUTDOWN" {
			return nil
		}
		// Close the old connection if it's in a bad state
		_ = c.conn.Close()
	}

	// Build dial options
	opts := c.buildDialOptions()

	// Add custom dial options
	opts = append(opts, c.config.CustomDialOptions...)

	conn, err := grpc.NewClient(
		c.config.Address,
		opts...,
	)
	if err != nil {
		return fmt.Errorf("failed to create gRPC client for %s: %w", c.config.Address, err)
	}

	c.conn = conn
	c.healthClient = grpc_health_v1.NewHealthClient(conn)

	log.InfoWithContext(ctx, fmt.Sprintf("gRPC client connected to %s", c.config.Address))

	return nil
}

// buildDialOptions builds the dial options for the gRPC connection
func (c *Client) buildDialOptions() []grpc.DialOption {
	var opts []grpc.DialOption

	// Transport credentials
	if c.config.UseTLS {
		creds, err := c.buildTLSCredentials()
		if err != nil {
			log.ErrorWithContext(context.Background(), fmt.Sprintf("Failed to build TLS credentials: %v, falling back to insecure", err))
			opts = append(opts, grpc.WithTransportCredentials(insecure.NewCredentials()))
		} else {
			opts = append(opts, grpc.WithTransportCredentials(creds))
		}
	} else {
		opts = append(opts, grpc.WithTransportCredentials(insecure.NewCredentials()))
	}

	// Keepalive configuration
	if c.config.KeepAlive != nil {
		kaParams := keepalive.ClientParameters{
			Time:                c.config.KeepAlive.Time,
			Timeout:             c.config.KeepAlive.Timeout,
			PermitWithoutStream: c.config.KeepAlive.PermitWithoutStream,
		}
		opts = append(opts, grpc.WithKeepaliveParams(kaParams))
	}

	// Max message size
	opts = append(opts, grpc.WithDefaultCallOptions(
		grpc.MaxCallRecvMsgSize(c.config.MaxMsgSize),
		grpc.MaxCallSendMsgSize(c.config.MaxMsgSize),
	))

	// Chain interceptors: Metadata -> OpenTelemetry -> retry -> logging
	var interceptors []grpc.UnaryClientInterceptor

	// Metadata interceptor (extracts tenant ID from context and injects into metadata)
	interceptors = append(interceptors, MetadataClientInterceptor())

	// OpenTelemetry interceptor for distributed tracing
	interceptors = append(interceptors, metrics.OpenTelemetryGRPCClientInterceptor())

	// Retry interceptor
	if c.config.RetryConfig != nil && c.config.RetryConfig.MaxRetries > 0 {
		interceptors = append(interceptors, c.retryUnaryInterceptor)
	}

	// Metadata interceptor (for default headers)
	if len(c.config.DefaultHeaders) > 0 {
		interceptors = append(interceptors, c.metadataUnaryInterceptor)
	}

	// Logging interceptor
	if c.config.EnableLogging {
		interceptors = append(interceptors, c.unaryClientInterceptor)
	}

	if len(interceptors) > 0 {
		opts = append(opts, grpc.WithChainUnaryInterceptor(interceptors...))
	}

	return opts
}

// buildTLSCredentials builds TLS credentials from the configuration
func (c *Client) buildTLSCredentials() (credentials.TransportCredentials, error) {
	if c.config.TLSConfig == nil {
		return credentials.NewTLS(&tls.Config{}), nil
	}

	// Build TLS config
	tlsConfig := &tls.Config{
		ServerName: c.config.TLSConfig.ServerName,
	}

	if c.config.TLSConfig.InsecureSkipVerify {
		tlsConfig.InsecureSkipVerify = true
	}

	// Load CA certificate if provided
	if c.config.TLSConfig.CAFile != "" {
		caCert, err := os.ReadFile(c.config.TLSConfig.CAFile)
		if err != nil {
			return nil, fmt.Errorf("failed to read CA certificate: %w", err)
		}

		caCertPool := x509.NewCertPool()
		if !caCertPool.AppendCertsFromPEM(caCert) {
			return nil, fmt.Errorf("failed to parse CA certificate")
		}

		tlsConfig.RootCAs = caCertPool
	}

	// Load client certificate and key if provided
	if c.config.TLSConfig.CertFile != "" && c.config.TLSConfig.KeyFile != "" {
		cert, err := tls.LoadX509KeyPair(c.config.TLSConfig.CertFile, c.config.TLSConfig.KeyFile)
		if err != nil {
			return nil, fmt.Errorf("failed to load client certificate: %w", err)
		}
		tlsConfig.Certificates = []tls.Certificate{cert}
	}

	return credentials.NewTLS(tlsConfig), nil
}

// metadataUnaryInterceptor adds default headers to requests
// It merges with existing metadata to preserve tenant ID and other headers set by previous interceptors
func (c *Client) metadataUnaryInterceptor(
	ctx context.Context,
	method string,
	req, reply interface{},
	cc *grpc.ClientConn,
	invoker grpc.UnaryInvoker,
	opts ...grpc.CallOption,
) error {
	if len(c.config.DefaultHeaders) > 0 {
		// Get existing metadata or create new one
		// FromOutgoingContext returns a copy, so we can modify it safely
		md, ok := metadata.FromOutgoingContext(ctx)
		if !ok {
			md = metadata.New(nil)
		}

		// Add default headers (only if not already present to preserve tenant ID from MetadataClientInterceptor)
		for key, value := range c.config.DefaultHeaders {
			// Only set if not already present (to preserve tenant ID and other headers from previous interceptors)
			if len(md.Get(key)) == 0 {
				md.Set(key, value)
			}
		}
		ctx = metadata.NewOutgoingContext(ctx, md)
	}
	return invoker(ctx, method, req, reply, cc, opts...)
}

// retryUnaryInterceptor implements retry logic with exponential backoff
func (c *Client) retryUnaryInterceptor(
	ctx context.Context,
	method string,
	req, reply interface{},
	cc *grpc.ClientConn,
	invoker grpc.UnaryInvoker,
	opts ...grpc.CallOption,
) error {
	retryConfig := c.config.RetryConfig
	if retryConfig == nil || retryConfig.MaxRetries <= 0 {
		return invoker(ctx, method, req, reply, cc, opts...)
	}

	var lastErr error
	backoff := retryConfig.InitialBackoff

	for attempt := 0; attempt <= retryConfig.MaxRetries; attempt++ {
		if attempt > 0 {
			// Apply backoff before retry
			if backoff > retryConfig.MaxBackoff {
				backoff = retryConfig.MaxBackoff
			}

			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(backoff):
			}

			backoff = time.Duration(float64(backoff) * retryConfig.BackoffMultiplier)
		}

		err := invoker(ctx, method, req, reply, cc, opts...)
		if err == nil {
			return nil
		}

		lastErr = err

		// Check if error is retryable
		if st, ok := status.FromError(err); ok {
			retryable := false
			for _, code := range retryConfig.RetryableStatusCodes {
				if uint32(st.Code()) == code {
					retryable = true
					break
				}
			}
			if !retryable {
				return err
			}
		}

		// If this was the last attempt, return the error
		if attempt == retryConfig.MaxRetries {
			return err
		}
	}

	return lastErr
}

// unaryClientInterceptor is a client interceptor for logging requests and responses
func (c *Client) unaryClientInterceptor(
	ctx context.Context,
	method string,
	req, reply interface{},
	cc *grpc.ClientConn,
	invoker grpc.UnaryInvoker,
	opts ...grpc.CallOption,
) error {
	startTime := time.Now()

	// Serialize request for logging
	var requestJSON string
	if reqJSON, err := json.Marshal(req); err == nil {
		requestJSON = string(reqJSON)
	} else {
		requestJSON = fmt.Sprintf("<failed to serialize: %v>", err)
	}

	// Log outgoing request
	log.InfoWithContext(ctx, "gRPC client call started",
		zap.String("method", method),
		zap.String("target", cc.Target()),
		zap.String("request", requestJSON),
	)

	// Call the invoker
	err := invoker(ctx, method, req, reply, cc, opts...)

	// Calculate duration
	duration := time.Since(startTime)

	// Serialize response for logging
	var responseJSON string
	if reply != nil {
		if replyJSON, marshalErr := json.Marshal(reply); marshalErr == nil {
			responseJSON = string(replyJSON)
		} else {
			responseJSON = fmt.Sprintf("<failed to serialize: %v>", marshalErr)
		}
	}

	// Prepare log fields
	logFields := []zap.Field{
		zap.String("method", method),
		zap.String("target", cc.Target()),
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
		log.ErrorWithContext(ctx, "gRPC client call failed", logFields...)
	} else {
		// Add response to log fields for successful requests
		if responseJSON != "" {
			logFields = append(logFields, zap.String("response", responseJSON))
		}
		// Log success
		log.InfoWithContext(ctx, "gRPC client call completed", logFields...)
	}

	return err
}

// GetConnection returns the underlying gRPC connection
func (c *Client) GetConnection() (*grpc.ClientConn, error) {
	c.connMu.RLock()
	defer c.connMu.RUnlock()

	if c.conn == nil {
		return nil, fmt.Errorf("gRPC client not connected, call Connect() first")
	}

	return c.conn, nil
}

// GetServiceClient is a generic method to get a service client
// This is a helper that can be used with generated proto clients
// Example: client := client.GetServiceClient().(morpheusv1.CatalogServiceClient)
func (c *Client) GetServiceClient() (*grpc.ClientConn, error) {
	return c.GetConnection()
}

// HealthCheck performs a health check on the gRPC server
func (c *Client) HealthCheck(ctx context.Context) error {
	c.connMu.RLock()
	healthClient := c.healthClient
	c.connMu.RUnlock()

	if healthClient == nil {
		return fmt.Errorf("health client not available, ensure Connect() was called")
	}

	req := &grpc_health_v1.HealthCheckRequest{
		Service: "", // Empty service name checks overall server health
	}

	resp, err := healthClient.Check(ctx, req)
	if err != nil {
		return fmt.Errorf("health check failed: %w", err)
	}

	if resp.Status != grpc_health_v1.HealthCheckResponse_SERVING {
		return fmt.Errorf("server health status: %v", resp.Status)
	}

	return nil
}

// Close closes the gRPC connection
func (c *Client) Close() error {
	c.connMu.Lock()
	defer c.connMu.Unlock()

	if c.conn == nil {
		return nil
	}

	err := c.conn.Close()
	if err != nil {
		return fmt.Errorf("failed to close gRPC connection: %w", err)
	}

	c.conn = nil
	c.healthClient = nil

	log.InfoWithContext(context.Background(), fmt.Sprintf("gRPC client disconnected from %s", c.config.Address))

	return nil
}

// IsConnected checks if the client is connected
func (c *Client) IsConnected() bool {
	c.connMu.RLock()
	defer c.connMu.RUnlock()

	if c.conn == nil {
		return false
	}

	state := c.conn.GetState()
	return state == connectivity.Ready || state == connectivity.Idle
}

// GetState returns the current connection state
func (c *Client) GetState() connectivity.State {
	c.connMu.RLock()
	defer c.connMu.RUnlock()

	if c.conn == nil {
		return connectivity.Shutdown
	}

	return c.conn.GetState()
}

// WaitForReady waits for the connection to become ready
func (c *Client) WaitForReady(ctx context.Context) error {
	c.connMu.RLock()
	conn := c.conn
	c.connMu.RUnlock()

	if conn == nil {
		return fmt.Errorf("gRPC client not connected, call Connect() first")
	}

	currentState := conn.GetState()
	if currentState == connectivity.Ready {
		return nil
	}

	conn.WaitForStateChange(ctx, currentState)
	return nil
}

// WithTimeout creates a context with the configured call timeout
func (c *Client) WithTimeout(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(ctx, c.config.CallTimeout)
}

// WithMetadata adds metadata to the context
func (c *Client) WithMetadata(ctx context.Context, headers map[string]string) context.Context {
	md := metadata.New(nil)
	for key, value := range headers {
		md.Set(key, value)
	}
	return metadata.NewOutgoingContext(ctx, md)
}

// Reconnect closes the existing connection and establishes a new one
func (c *Client) Reconnect(ctx context.Context) error {
	if err := c.Close(); err != nil {
		log.ErrorWithContext(ctx, fmt.Sprintf("Error closing connection during reconnect: %v", err))
	}
	return c.Connect(ctx)
}
