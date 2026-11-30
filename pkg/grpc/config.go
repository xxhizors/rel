package grpc

import (
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
)

// DefaultGRPCClientConfig returns a default gRPC client configuration
func DefaultGRPCClientConfig(address string) *GRPCClientConfig {
	return &GRPCClientConfig{
		Address:       address,
		Timeout:       10 * time.Second,
		UseTLS:        false,
		MaxMsgSize:    4 * 1024 * 1024, // 4MB
		EnableLogging: true,
		KeepAlive: &KeepAliveConfig{
			Time:                30 * time.Second,
			Timeout:             5 * time.Second,
			PermitWithoutStream: true,
		},
	}
}

// WithTLS returns a new config with TLS enabled
func (c *GRPCClientConfig) WithTLS(tlsConfig *TLSConfig) *GRPCClientConfig {
	c.UseTLS = true
	c.TLSConfig = tlsConfig
	return c
}

// WithTimeout sets the connection timeout
func (c *GRPCClientConfig) WithTimeout(timeout time.Duration) *GRPCClientConfig {
	c.Timeout = timeout
	return c
}

// WithKeepAlive sets the keepalive configuration
func (c *GRPCClientConfig) WithKeepAlive(keepAlive *KeepAliveConfig) *GRPCClientConfig {
	c.KeepAlive = keepAlive
	return c
}

// WithMaxMsgSize sets the maximum message size
func (c *GRPCClientConfig) WithMaxMsgSize(size int) *GRPCClientConfig {
	c.MaxMsgSize = size
	return c
}

// WithLogging enables or disables logging
func (c *GRPCClientConfig) WithLogging(enabled bool) *GRPCClientConfig {
	c.EnableLogging = enabled
	return c
}

// WithCustomDialOptions adds custom dial options
func (c *GRPCClientConfig) WithCustomDialOptions(opts ...grpc.DialOption) *GRPCClientConfig {
	c.CustomDialOptions = append(c.CustomDialOptions, opts...)
	return c
}

// WithCallTimeout sets the default timeout for RPC calls
func (c *GRPCClientConfig) WithCallTimeout(timeout time.Duration) *GRPCClientConfig {
	c.CallTimeout = timeout
	return c
}

// WithRetryConfig sets the retry configuration
func (c *GRPCClientConfig) WithRetryConfig(retryConfig *RetryConfig) *GRPCClientConfig {
	c.RetryConfig = retryConfig
	return c
}

// WithDefaultHeaders sets default metadata headers for all requests
func (c *GRPCClientConfig) WithDefaultHeaders(headers map[string]string) *GRPCClientConfig {
	c.DefaultHeaders = headers
	return c
}

// DefaultRetryConfig returns a default retry configuration
func DefaultRetryConfig() *RetryConfig {
	return &RetryConfig{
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
