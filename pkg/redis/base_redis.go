package redis

import (
	"context"
	"time"

	"github.com/redis/go-redis/v9"
)

// BaseRedis defines the interface for Redis operations
type BaseRedis interface {
	// Basic Operations
	Get(ctx context.Context, key string) (string, error)
	Set(ctx context.Context, key string, value interface{}, expiration time.Duration) error
	SetWithNX(ctx context.Context, key string, value interface{}, expiration time.Duration) (bool, error)
	Delete(ctx context.Context, key string) error
	Exists(ctx context.Context, key string) (bool, error)

	// Batch Operations
	MGet(ctx context.Context, keys ...string) (map[string]string, error)
	MSet(ctx context.Context, values map[string]interface{}, expiration time.Duration) error

	// Hash Operations
	HGet(ctx context.Context, key, field string) (string, error)
	HSet(ctx context.Context, key string, field string, value interface{}) error
	HGetAll(ctx context.Context, key string) (map[string]string, error)
	HDel(ctx context.Context, key string, fields ...string) error

	// List Operations
	LPush(ctx context.Context, key string, values ...interface{}) error
	RPush(ctx context.Context, key string, values ...interface{}) error
	LPop(ctx context.Context, key string) (string, error)
	RPop(ctx context.Context, key string) (string, error)
	LRange(ctx context.Context, key string, start, stop int64) ([]string, error)

	// Set Operations
	SAdd(ctx context.Context, key string, members ...interface{}) error
	SMembers(ctx context.Context, key string) ([]string, error)
	SRem(ctx context.Context, key string, members ...interface{}) error
	SIsMember(ctx context.Context, key string, member interface{}) (bool, error)

	// Expiration Operations
	Expire(ctx context.Context, key string, expiration time.Duration) error
	TTL(ctx context.Context, key string) (time.Duration, error)

	// JSON Operations
	SetJSON(ctx context.Context, key string, value interface{}, expiration time.Duration) error
	GetJSON(ctx context.Context, key string, dest interface{}) error

	// Atomic Operations
	Incr(ctx context.Context, key string) (int64, error)
	IncrBy(ctx context.Context, key string, value int64) (int64, error)
	Decr(ctx context.Context, key string) (int64, error)
	DecrBy(ctx context.Context, key string, value int64) (int64, error)

	// Pattern Operations
	Keys(ctx context.Context, pattern string) ([]string, error)
	Scan(ctx context.Context, cursor uint64, match string, count int64) ([]string, uint64, error)

	// Pipeline Operations
	Pipeline() redis.Pipeliner
	TxPipeline() redis.Pipeliner

	// Connection Management
	Close() error
	Ping(ctx context.Context) error

	// Utility Methods
	FlushDB(ctx context.Context) error
	FlushAll(ctx context.Context) error
	DBSize(ctx context.Context) (int64, error)
}
