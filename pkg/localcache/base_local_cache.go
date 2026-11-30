package localcache

import (
	"context"
	"time"
)

// BaseLocalCache defines the interface for local cache operations
type BaseLocalCache interface {
	// Basic Operations
	Get(ctx context.Context, key string) (interface{}, error)
	Set(ctx context.Context, key string, value interface{}, expiration time.Duration) error
	Delete(ctx context.Context, key string) error
	Exists(ctx context.Context, key string) bool

	// JSON Operations
	SetJSON(ctx context.Context, key string, value interface{}, expiration time.Duration) error
	GetJSON(ctx context.Context, key string, dest interface{}) error
	// Expiration Operations
	TTL(ctx context.Context, key string) (time.Duration, error)

	// Pattern Operations
	Keys(ctx context.Context, pattern string) []string

	// Utility Methods
	Clear(ctx context.Context) error
	Size(ctx context.Context) int64
	Cleanup(ctx context.Context)
}
