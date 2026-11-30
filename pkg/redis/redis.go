package redis

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/xxhizors/rel/pkg/log"
	"github.com/redis/go-redis/v9"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"
)

var (
	ErrKeyNotFound = errors.New("key not found")
	ErrInvalidType = errors.New("invalid type for operation")
	tracer         = otel.Tracer("redis")
)

type RedisConfig struct {
	Addr     string
	Password string
	DB       int
	Env      string
	Timeout  time.Duration
}

type Redis struct {
	Client *redis.Client
	Config *RedisConfig
}

func NewRedis(ctx context.Context, config *RedisConfig) *Redis {
	if config.Timeout == 0 {
		config.Timeout = time.Second * 10
	}

	options := &redis.Options{
		Addr:         config.Addr,
		Password:     config.Password,
		DB:           config.DB,
		DialTimeout:  config.Timeout,
		ReadTimeout:  config.Timeout,
		WriteTimeout: config.Timeout,
		PoolSize:     10,
		MinIdleConns: 5,
	}

	if config.Env != "local" {
		log.InfoWithContext(ctx, "Using TLS for Redis connection")
		options.TLSConfig = &tls.Config{
			MinVersion: tls.VersionTLS12,
		}
	}

	client := redis.NewClient(options)

	// Test connection with a longer timeout for initial connection
	ctx, cancel := context.WithTimeout(ctx, config.Timeout)
	defer cancel()

	if err := client.Ping(ctx).Err(); err != nil {
		log.ErrorWithContext(ctx, fmt.Sprintf("Failed to connect to Redis: %v at address %s", err, config.Addr))
		return nil
	}

	log.InfoWithContext(ctx, fmt.Sprintf("Redis connected successfully to %s", config.Addr))

	return &Redis{
		Client: client,
		Config: config,
	}
}

// Basic Operations
func (r *Redis) Get(ctx context.Context, key string) (string, error) {
	ctx, span := tracer.Start(ctx, "Redis.Get",
		trace.WithSpanKind(trace.SpanKindClient),
		trace.WithAttributes(
			attribute.String("db.system", "redis"),
			attribute.String("db.operation", "get"),
			attribute.String("db.key", key),
		))
	defer span.End()

	newCtx, cancel := context.WithTimeout(ctx, r.Config.Timeout)
	defer cancel()

	result, err := r.Client.Get(newCtx, key).Result()
	if err != nil {
		if err == redis.Nil {
			span.RecordError(ErrKeyNotFound)
			return "", ErrKeyNotFound
		}
		span.RecordError(err)
		return "", err
	}
	return result, nil
}

func (r *Redis) Set(ctx context.Context, key string, value interface{}, expiration time.Duration) error {
	ctx, span := tracer.Start(ctx, "Redis.Set",
		trace.WithSpanKind(trace.SpanKindClient),
		trace.WithAttributes(
			attribute.String("db.system", "redis"),
			attribute.String("db.operation", "set"),
			attribute.String("db.key", key),
			attribute.Int64("db.expiration_seconds", int64(expiration.Seconds())),
		))
	defer span.End()

	newCtx, cancel := context.WithTimeout(ctx, r.Config.Timeout)
	defer cancel()

	err := r.Client.Set(newCtx, key, value, expiration).Err()
	if err != nil {
		span.RecordError(err)
	}
	return err
}

func (r *Redis) SetWithNX(ctx context.Context, key string, value interface{}, expiration time.Duration) (bool, error) {
	ctx, span := tracer.Start(ctx, "Redis.SetWithNX",
		trace.WithSpanKind(trace.SpanKindClient),
		trace.WithAttributes(
			attribute.String("db.system", "redis"),
			attribute.String("db.operation", "setnx"),
			attribute.String("db.key", key),
		))
	defer span.End()

	newCtx, cancel := context.WithTimeout(ctx, r.Config.Timeout)
	defer cancel()

	result, err := r.Client.SetNX(newCtx, key, value, expiration).Result()
	if err != nil {
		span.RecordError(err)
	}
	return result, err
}

func (r *Redis) Delete(ctx context.Context, key string) error {
	ctx, span := tracer.Start(ctx, "Redis.Delete",
		trace.WithSpanKind(trace.SpanKindClient),
		trace.WithAttributes(
			attribute.String("db.system", "redis"),
			attribute.String("db.operation", "del"),
			attribute.String("db.key", key),
		))
	defer span.End()

	newCtx, cancel := context.WithTimeout(ctx, r.Config.Timeout)
	defer cancel()

	err := r.Client.Del(newCtx, key).Err()
	if err != nil {
		span.RecordError(err)
	}
	return err
}

func (r *Redis) Exists(ctx context.Context, key string) (bool, error) {
	ctx, span := tracer.Start(ctx, "Redis.Exists",
		trace.WithSpanKind(trace.SpanKindClient),
		trace.WithAttributes(
			attribute.String("db.system", "redis"),
			attribute.String("db.operation", "exists"),
			attribute.String("db.key", key),
		))
	defer span.End()

	newCtx, cancel := context.WithTimeout(ctx, r.Config.Timeout)
	defer cancel()

	result, err := r.Client.Exists(newCtx, key).Result()
	if err != nil {
		span.RecordError(err)
		return false, err
	}
	return result > 0, nil
}

func (r *Redis) MGet(ctx context.Context, keys ...string) (map[string]string, error) {
	ctx, span := tracer.Start(ctx, "Redis.MGet",
		trace.WithSpanKind(trace.SpanKindClient),
		trace.WithAttributes(
			attribute.String("db.system", "redis"),
			attribute.String("db.operation", "mget"),
			attribute.Int("db.keys_count", len(keys)),
		))
	defer span.End()

	result := make(map[string]string, len(keys))
	if len(keys) == 0 {
		return result, nil
	}

	newCtx, cancel := context.WithTimeout(ctx, r.Config.Timeout)
	defer cancel()

	pipe := r.Client.Pipeline()
	cmds := make([]*redis.StringCmd, len(keys))
	for i, key := range keys {
		cmds[i] = pipe.Get(newCtx, key)
	}

	// Exec returns the first failed command's error, which is redis.Nil
	// whenever any key is missing, so errors are checked per command.
	if _, err := pipe.Exec(newCtx); err != nil && err != redis.Nil {
		span.RecordError(err)
		return nil, err
	}

	for i, cmd := range cmds {
		value, err := cmd.Result()
		if err != nil {
			if err == redis.Nil {
				continue
			}
			span.RecordError(err)
			return nil, err
		}
		result[keys[i]] = value
	}
	return result, nil
}

func (r *Redis) MSet(ctx context.Context, values map[string]interface{}, expiration time.Duration) error {
	ctx, span := tracer.Start(ctx, "Redis.MSet",
		trace.WithSpanKind(trace.SpanKindClient),
		trace.WithAttributes(
			attribute.String("db.system", "redis"),
			attribute.String("db.operation", "mset"),
			attribute.Int("db.keys_count", len(values)),
			attribute.Int64("db.expiration_seconds", int64(expiration.Seconds())),
		))
	defer span.End()

	if len(values) == 0 {
		return nil
	}

	newCtx, cancel := context.WithTimeout(ctx, r.Config.Timeout)
	defer cancel()

	_, err := r.Client.Pipelined(newCtx, func(pipe redis.Pipeliner) error {
		for key, value := range values {
			pipe.Set(newCtx, key, value, expiration)
		}
		return nil
	})
	if err != nil {
		span.RecordError(err)
	}
	return err
}

// Hash Operations
func (r *Redis) HGet(ctx context.Context, key, field string) (string, error) {
	ctx, span := tracer.Start(ctx, "Redis.HGet",
		trace.WithSpanKind(trace.SpanKindClient),
		trace.WithAttributes(
			attribute.String("db.system", "redis"),
			attribute.String("db.operation", "hget"),
			attribute.String("db.key", key),
			attribute.String("db.field", field),
		))
	defer span.End()

	newCtx, cancel := context.WithTimeout(ctx, r.Config.Timeout)
	defer cancel()

	result, err := r.Client.HGet(newCtx, key, field).Result()
	if err != nil {
		if err == redis.Nil {
			span.RecordError(ErrKeyNotFound)
			return "", ErrKeyNotFound
		}
		span.RecordError(err)
		return "", err
	}
	return result, nil
}

func (r *Redis) HSet(ctx context.Context, key string, field string, value interface{}) error {
	ctx, span := tracer.Start(ctx, "Redis.HSet",
		trace.WithSpanKind(trace.SpanKindClient),
		trace.WithAttributes(
			attribute.String("db.system", "redis"),
			attribute.String("db.operation", "hset"),
			attribute.String("db.key", key),
			attribute.String("db.field", field),
		))
	defer span.End()

	newCtx, cancel := context.WithTimeout(ctx, r.Config.Timeout)
	defer cancel()

	err := r.Client.HSet(newCtx, key, field, value).Err()
	if err != nil {
		span.RecordError(err)
	}
	return err
}

func (r *Redis) HGetAll(ctx context.Context, key string) (map[string]string, error) {
	ctx, span := tracer.Start(ctx, "Redis.HGetAll",
		trace.WithSpanKind(trace.SpanKindClient),
		trace.WithAttributes(
			attribute.String("db.system", "redis"),
			attribute.String("db.operation", "hgetall"),
			attribute.String("db.key", key),
		))
	defer span.End()

	newCtx, cancel := context.WithTimeout(ctx, r.Config.Timeout)
	defer cancel()

	result, err := r.Client.HGetAll(newCtx, key).Result()
	if err != nil {
		span.RecordError(err)
		return nil, err
	}
	return result, nil
}

func (r *Redis) HDel(ctx context.Context, key string, fields ...string) error {
	ctx, span := tracer.Start(ctx, "Redis.HDel",
		trace.WithSpanKind(trace.SpanKindClient),
		trace.WithAttributes(
			attribute.String("db.system", "redis"),
			attribute.String("db.operation", "hdel"),
			attribute.String("db.key", key),
			attribute.Int("db.fields_count", len(fields)),
		))
	defer span.End()

	newCtx, cancel := context.WithTimeout(ctx, r.Config.Timeout)
	defer cancel()

	err := r.Client.HDel(newCtx, key, fields...).Err()
	if err != nil {
		span.RecordError(err)
	}
	return err
}

// List Operations
func (r *Redis) LPush(ctx context.Context, key string, values ...interface{}) error {
	ctx, span := tracer.Start(ctx, "Redis.LPush",
		trace.WithSpanKind(trace.SpanKindClient),
		trace.WithAttributes(
			attribute.String("db.system", "redis"),
			attribute.String("db.operation", "lpush"),
			attribute.String("db.key", key),
			attribute.Int("db.values_count", len(values)),
		))
	defer span.End()

	newCtx, cancel := context.WithTimeout(ctx, r.Config.Timeout)
	defer cancel()

	err := r.Client.LPush(newCtx, key, values...).Err()
	if err != nil {
		span.RecordError(err)
	}
	return err
}

func (r *Redis) RPush(ctx context.Context, key string, values ...interface{}) error {
	ctx, span := tracer.Start(ctx, "Redis.RPush",
		trace.WithSpanKind(trace.SpanKindClient),
		trace.WithAttributes(
			attribute.String("db.system", "redis"),
			attribute.String("db.operation", "rpush"),
			attribute.String("db.key", key),
			attribute.Int("db.values_count", len(values)),
		))
	defer span.End()

	newCtx, cancel := context.WithTimeout(ctx, r.Config.Timeout)
	defer cancel()

	err := r.Client.RPush(newCtx, key, values...).Err()
	if err != nil {
		span.RecordError(err)
	}
	return err
}

func (r *Redis) LPop(ctx context.Context, key string) (string, error) {
	ctx, span := tracer.Start(ctx, "Redis.LPop",
		trace.WithSpanKind(trace.SpanKindClient),
		trace.WithAttributes(
			attribute.String("db.system", "redis"),
			attribute.String("db.operation", "lpop"),
			attribute.String("db.key", key),
		))
	defer span.End()

	newCtx, cancel := context.WithTimeout(ctx, r.Config.Timeout)
	defer cancel()

	result, err := r.Client.LPop(newCtx, key).Result()
	if err != nil {
		if err == redis.Nil {
			span.RecordError(ErrKeyNotFound)
			return "", ErrKeyNotFound
		}
		span.RecordError(err)
		return "", err
	}
	return result, nil
}

func (r *Redis) RPop(ctx context.Context, key string) (string, error) {
	ctx, span := tracer.Start(ctx, "Redis.RPop",
		trace.WithSpanKind(trace.SpanKindClient),
		trace.WithAttributes(
			attribute.String("db.system", "redis"),
			attribute.String("db.operation", "rpop"),
			attribute.String("db.key", key),
		))
	defer span.End()

	newCtx, cancel := context.WithTimeout(ctx, r.Config.Timeout)
	defer cancel()

	result, err := r.Client.RPop(newCtx, key).Result()
	if err != nil {
		if err == redis.Nil {
			span.RecordError(ErrKeyNotFound)
			return "", ErrKeyNotFound
		}
		span.RecordError(err)
		return "", err
	}
	return result, nil
}

func (r *Redis) LRange(ctx context.Context, key string, start, stop int64) ([]string, error) {
	ctx, span := tracer.Start(ctx, "Redis.LRange",
		trace.WithSpanKind(trace.SpanKindClient),
		trace.WithAttributes(
			attribute.String("db.system", "redis"),
			attribute.String("db.operation", "lrange"),
			attribute.String("db.key", key),
			attribute.Int64("db.start", start),
			attribute.Int64("db.stop", stop),
		))
	defer span.End()

	newCtx, cancel := context.WithTimeout(ctx, r.Config.Timeout)
	defer cancel()

	result, err := r.Client.LRange(newCtx, key, start, stop).Result()
	if err != nil {
		span.RecordError(err)
		return nil, err
	}
	return result, nil
}

// Set Operations
func (r *Redis) SAdd(ctx context.Context, key string, members ...interface{}) error {
	ctx, span := tracer.Start(ctx, "Redis.SAdd",
		trace.WithSpanKind(trace.SpanKindClient),
		trace.WithAttributes(
			attribute.String("db.system", "redis"),
			attribute.String("db.operation", "sadd"),
			attribute.String("db.key", key),
			attribute.Int("db.members_count", len(members)),
		))
	defer span.End()

	newCtx, cancel := context.WithTimeout(ctx, r.Config.Timeout)
	defer cancel()

	err := r.Client.SAdd(newCtx, key, members...).Err()
	if err != nil {
		span.RecordError(err)
	}
	return err
}

func (r *Redis) SMembers(ctx context.Context, key string) ([]string, error) {
	ctx, span := tracer.Start(ctx, "Redis.SMembers",
		trace.WithSpanKind(trace.SpanKindClient),
		trace.WithAttributes(
			attribute.String("db.system", "redis"),
			attribute.String("db.operation", "smembers"),
			attribute.String("db.key", key),
		))
	defer span.End()

	newCtx, cancel := context.WithTimeout(ctx, r.Config.Timeout)
	defer cancel()

	result, err := r.Client.SMembers(newCtx, key).Result()
	if err != nil {
		span.RecordError(err)
		return nil, err
	}
	return result, nil
}

func (r *Redis) SRem(ctx context.Context, key string, members ...interface{}) error {
	ctx, span := tracer.Start(ctx, "Redis.SRem",
		trace.WithSpanKind(trace.SpanKindClient),
		trace.WithAttributes(
			attribute.String("db.system", "redis"),
			attribute.String("db.operation", "srem"),
			attribute.String("db.key", key),
			attribute.Int("db.members_count", len(members)),
		))
	defer span.End()

	newCtx, cancel := context.WithTimeout(ctx, r.Config.Timeout)
	defer cancel()

	err := r.Client.SRem(newCtx, key, members...).Err()
	if err != nil {
		span.RecordError(err)
	}
	return err
}

func (r *Redis) SIsMember(ctx context.Context, key string, member interface{}) (bool, error) {
	ctx, span := tracer.Start(ctx, "Redis.SIsMember",
		trace.WithSpanKind(trace.SpanKindClient),
		trace.WithAttributes(
			attribute.String("db.system", "redis"),
			attribute.String("db.operation", "sismember"),
			attribute.String("db.key", key),
		))
	defer span.End()

	newCtx, cancel := context.WithTimeout(ctx, r.Config.Timeout)
	defer cancel()

	result, err := r.Client.SIsMember(newCtx, key, member).Result()
	if err != nil {
		span.RecordError(err)
		return false, err
	}
	return result, nil
}

// Expiration Operations
func (r *Redis) Expire(ctx context.Context, key string, expiration time.Duration) error {
	ctx, span := tracer.Start(ctx, "Redis.Expire",
		trace.WithSpanKind(trace.SpanKindClient),
		trace.WithAttributes(
			attribute.String("db.system", "redis"),
			attribute.String("db.operation", "expire"),
			attribute.String("db.key", key),
			attribute.Int64("db.expiration_seconds", int64(expiration.Seconds())),
		))
	defer span.End()

	newCtx, cancel := context.WithTimeout(ctx, r.Config.Timeout)
	defer cancel()

	err := r.Client.Expire(newCtx, key, expiration).Err()
	if err != nil {
		span.RecordError(err)
	}
	return err
}

func (r *Redis) TTL(ctx context.Context, key string) (time.Duration, error) {
	ctx, span := tracer.Start(ctx, "Redis.TTL",
		trace.WithSpanKind(trace.SpanKindClient),
		trace.WithAttributes(
			attribute.String("db.system", "redis"),
			attribute.String("db.operation", "ttl"),
			attribute.String("db.key", key),
		))
	defer span.End()

	newCtx, cancel := context.WithTimeout(ctx, r.Config.Timeout)
	defer cancel()

	result, err := r.Client.TTL(newCtx, key).Result()
	if err != nil {
		span.RecordError(err)
		return 0, err
	}
	return result, nil
}

// JSON Operations
func (r *Redis) SetJSON(ctx context.Context, key string, value interface{}, expiration time.Duration) error {
	_, span := tracer.Start(ctx, "Redis.SetJSON",
		trace.WithSpanKind(trace.SpanKindClient),
		trace.WithAttributes(
			attribute.String("db.system", "redis"),
			attribute.String("db.operation", "set_json"),
			attribute.String("db.key", key),
			attribute.Int64("db.expiration_seconds", int64(expiration.Seconds())),
		))
	defer span.End()

	jsonData, err := json.Marshal(value)
	if err != nil {
		span.RecordError(err)
		return err
	}
	return r.Set(ctx, key, jsonData, expiration)
}

func (r *Redis) GetJSON(ctx context.Context, key string, dest interface{}) error {
	_, span := tracer.Start(ctx, "Redis.GetJSON",
		trace.WithSpanKind(trace.SpanKindClient),
		trace.WithAttributes(
			attribute.String("db.system", "redis"),
			attribute.String("db.operation", "get_json"),
			attribute.String("db.key", key),
		))
	defer span.End()

	data, err := r.Get(ctx, key)
	if err != nil {
		span.RecordError(err)
		return err
	}
	err = json.Unmarshal([]byte(data), dest)
	if err != nil {
		span.RecordError(err)
	}
	return err
}

// Atomic Operations
func (r *Redis) Incr(ctx context.Context, key string) (int64, error) {
	ctx, span := tracer.Start(ctx, "Redis.Incr",
		trace.WithSpanKind(trace.SpanKindClient),
		trace.WithAttributes(
			attribute.String("db.system", "redis"),
			attribute.String("db.operation", "incr"),
			attribute.String("db.key", key),
		))
	defer span.End()

	newCtx, cancel := context.WithTimeout(ctx, r.Config.Timeout)
	defer cancel()

	result, err := r.Client.Incr(newCtx, key).Result()
	if err != nil {
		span.RecordError(err)
		return 0, err
	}
	return result, nil
}

func (r *Redis) IncrBy(ctx context.Context, key string, value int64) (int64, error) {
	ctx, span := tracer.Start(ctx, "Redis.IncrBy",
		trace.WithSpanKind(trace.SpanKindClient),
		trace.WithAttributes(
			attribute.String("db.system", "redis"),
			attribute.String("db.operation", "incrby"),
			attribute.String("db.key", key),
			attribute.Int64("db.increment_value", value),
		))
	defer span.End()

	newCtx, cancel := context.WithTimeout(ctx, r.Config.Timeout)
	defer cancel()

	result, err := r.Client.IncrBy(newCtx, key, value).Result()
	if err != nil {
		span.RecordError(err)
		return 0, err
	}
	return result, nil
}

func (r *Redis) Decr(ctx context.Context, key string) (int64, error) {
	ctx, span := tracer.Start(ctx, "Redis.Decr",
		trace.WithSpanKind(trace.SpanKindClient),
		trace.WithAttributes(
			attribute.String("db.system", "redis"),
			attribute.String("db.operation", "decr"),
			attribute.String("db.key", key),
		))
	defer span.End()

	newCtx, cancel := context.WithTimeout(ctx, r.Config.Timeout)
	defer cancel()

	result, err := r.Client.Decr(newCtx, key).Result()
	if err != nil {
		span.RecordError(err)
		return 0, err
	}
	return result, nil
}

func (r *Redis) DecrBy(ctx context.Context, key string, value int64) (int64, error) {
	ctx, span := tracer.Start(ctx, "Redis.DecrBy",
		trace.WithSpanKind(trace.SpanKindClient),
		trace.WithAttributes(
			attribute.String("db.system", "redis"),
			attribute.String("db.operation", "decrby"),
			attribute.String("db.key", key),
			attribute.Int64("db.decrement_value", value),
		))
	defer span.End()

	newCtx, cancel := context.WithTimeout(ctx, r.Config.Timeout)
	defer cancel()

	result, err := r.Client.DecrBy(newCtx, key, value).Result()
	if err != nil {
		span.RecordError(err)
		return 0, err
	}
	return result, nil
}

// Pattern Operations
func (r *Redis) Keys(ctx context.Context, pattern string) ([]string, error) {
	ctx, span := tracer.Start(ctx, "Redis.Keys",
		trace.WithSpanKind(trace.SpanKindClient),
		trace.WithAttributes(
			attribute.String("db.system", "redis"),
			attribute.String("db.operation", "keys"),
			attribute.String("db.pattern", pattern),
		))
	defer span.End()

	newCtx, cancel := context.WithTimeout(ctx, r.Config.Timeout)
	defer cancel()

	result, err := r.Client.Keys(newCtx, pattern).Result()
	if err != nil {
		span.RecordError(err)
		return nil, err
	}
	return result, nil
}

func (r *Redis) Scan(ctx context.Context, cursor uint64, match string, count int64) ([]string, uint64, error) {
	ctx, span := tracer.Start(ctx, "Redis.Scan",
		trace.WithSpanKind(trace.SpanKindClient),
		trace.WithAttributes(
			attribute.String("db.system", "redis"),
			attribute.String("db.operation", "scan"),
			attribute.String("db.match", match),
			attribute.Int64("db.count", count),
		))
	defer span.End()

	newCtx, cancel := context.WithTimeout(ctx, r.Config.Timeout)
	defer cancel()

	result, newCursor, err := r.Client.Scan(newCtx, cursor, match, count).Result()
	if err != nil {
		span.RecordError(err)
		return nil, 0, err
	}
	return result, newCursor, nil
}

// Pipeline Operations
func (r *Redis) Pipeline() redis.Pipeliner {
	return r.Client.Pipeline()
}

// Transaction Operations
func (r *Redis) TxPipeline() redis.Pipeliner {
	return r.Client.TxPipeline()
}

// Connection Management
func (r *Redis) Close() error {
	return r.Client.Close()
}

func (r *Redis) Ping(ctx context.Context) error {
	ctx, span := tracer.Start(ctx, "Redis.Ping",
		trace.WithSpanKind(trace.SpanKindClient),
		trace.WithAttributes(
			attribute.String("db.system", "redis"),
			attribute.String("db.operation", "ping"),
		))
	defer span.End()

	newCtx, cancel := context.WithTimeout(ctx, r.Config.Timeout)
	defer cancel()

	err := r.Client.Ping(newCtx).Err()
	if err != nil {
		span.RecordError(err)
	}
	return err
}

// Utility Methods
func (r *Redis) FlushDB(ctx context.Context) error {
	ctx, span := tracer.Start(ctx, "Redis.FlushDB",
		trace.WithSpanKind(trace.SpanKindClient),
		trace.WithAttributes(
			attribute.String("db.system", "redis"),
			attribute.String("db.operation", "flushdb"),
		))
	defer span.End()

	newCtx, cancel := context.WithTimeout(ctx, r.Config.Timeout)
	defer cancel()

	err := r.Client.FlushDB(newCtx).Err()
	if err != nil {
		span.RecordError(err)
	}
	return err
}

func (r *Redis) FlushAll(ctx context.Context) error {
	ctx, span := tracer.Start(ctx, "Redis.FlushAll",
		trace.WithSpanKind(trace.SpanKindClient),
		trace.WithAttributes(
			attribute.String("db.system", "redis"),
			attribute.String("db.operation", "flushall"),
		))
	defer span.End()

	newCtx, cancel := context.WithTimeout(ctx, r.Config.Timeout)
	defer cancel()

	err := r.Client.FlushAll(newCtx).Err()
	if err != nil {
		span.RecordError(err)
	}
	return err
}

func (r *Redis) DBSize(ctx context.Context) (int64, error) {
	ctx, span := tracer.Start(ctx, "Redis.DBSize",
		trace.WithSpanKind(trace.SpanKindClient),
		trace.WithAttributes(
			attribute.String("db.system", "redis"),
			attribute.String("db.operation", "dbsize"),
		))
	defer span.End()

	newCtx, cancel := context.WithTimeout(ctx, r.Config.Timeout)
	defer cancel()

	result, err := r.Client.DBSize(newCtx).Result()
	if err != nil {
		span.RecordError(err)
		return 0, err
	}
	return result, nil
}
