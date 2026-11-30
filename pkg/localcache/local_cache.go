package localcache

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"time"

	gocache "github.com/patrickmn/go-cache"
	"go.uber.org/zap"

	"github.com/xxhizors/rel/pkg/log"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

var (
	ErrKeyNotFound            = errors.New("key not found")
	tracer                    = otel.Tracer("localcache")
	wildcardStarRegex         = regexp.MustCompile(`\\\*`)
	wildcardQuestionMarkRegex = regexp.MustCompile(`\\\?`)
)

var localCache *LocalCache = nil

type LocalCache struct {
	cache *gocache.Cache
}

// Ensure LocalCache implements BaseLocalCache interface
var _ BaseLocalCache = (*LocalCache)(nil)

// InitialiseLocalCache creates a new LocalCache instance
func InitialiseLocalCache(ctx context.Context) error {
	// Default expiration: 5 minutes, cleanup interval: 10 minutes
	localCache = &LocalCache{
		cache: gocache.New(5*time.Minute, 10*time.Minute),
	}

	log.InfoWithContext(ctx, "LocalCache successfully initialized")
	return nil
}

// GetLocalCache returns the singleton local cache instance
func GetLocalCache(ctx context.Context) *LocalCache {
	if localCache == nil {
		log.FatalWithContext(ctx, "LocalCache not initialised")
	}
	return localCache
}

// Cleanup removes expired items from the cache
func (lc *LocalCache) Cleanup(ctx context.Context) {
	_, span := tracer.Start(ctx, "LocalCache.Cleanup",
		trace.WithSpanKind(trace.SpanKindInternal),
		trace.WithAttributes(
			attribute.String("cache.system", "localcache"),
			attribute.String("cache.operation", "cleanup"),
		))
	defer span.End()

	before := lc.cache.ItemCount()
	lc.cache.DeleteExpired()
	after := lc.cache.ItemCount()

	span.SetAttributes(
		attribute.Int("cache.items_before", before),
		attribute.Int("cache.items_after", after),
		attribute.Int("cache.removed", before-after),
	)
}

// Basic Operations

// Get retrieves a value from the cache
func (lc *LocalCache) Get(ctx context.Context, key string) (interface{}, error) {
	_, span := tracer.Start(ctx, "LocalCache.Get",
		trace.WithSpanKind(trace.SpanKindInternal),
		trace.WithAttributes(
			attribute.String("cache.system", "localcache"),
			attribute.String("cache.operation", "get"),
			attribute.String("cache.key", key),
		))
	defer span.End()

	value, found := lc.cache.Get(key)
	if !found {
		span.SetAttributes(attribute.Bool("cache.hit", false))
		span.AddEvent("cache miss")
		return nil, ErrKeyNotFound
	}

	span.SetAttributes(attribute.Bool("cache.hit", true))
	span.SetStatus(codes.Ok, "")
	return value, nil
}

// Set stores a value in the cache with an optional expiration
func (lc *LocalCache) Set(ctx context.Context, key string, value interface{}, expiration time.Duration) error {
	_, span := tracer.Start(ctx, "LocalCache.Set",
		trace.WithSpanKind(trace.SpanKindInternal),
		trace.WithAttributes(
			attribute.String("cache.system", "localcache"),
			attribute.String("cache.operation", "set"),
			attribute.String("cache.key", key),
			attribute.Int64("cache.expiration_seconds", int64(expiration.Seconds())),
		))
	defer span.End()

	if expiration == 0 {
		lc.cache.Set(key, value, gocache.NoExpiration)
	} else {
		lc.cache.Set(key, value, expiration)
	}

	span.SetStatus(codes.Ok, "")
	return nil
}

// Delete removes a key from the cache
func (lc *LocalCache) Delete(ctx context.Context, key string) error {
	_, span := tracer.Start(ctx, "LocalCache.Delete",
		trace.WithSpanKind(trace.SpanKindInternal),
		trace.WithAttributes(
			attribute.String("cache.system", "localcache"),
			attribute.String("cache.operation", "delete"),
			attribute.String("cache.key", key),
		))
	defer span.End()

	lc.cache.Delete(key)
	span.SetStatus(codes.Ok, "")
	return nil
}

// Exists checks if a key exists in the cache and is not expired
func (lc *LocalCache) Exists(ctx context.Context, key string) bool {
	_, span := tracer.Start(ctx, "LocalCache.Exists",
		trace.WithSpanKind(trace.SpanKindInternal),
		trace.WithAttributes(
			attribute.String("cache.system", "localcache"),
			attribute.String("cache.operation", "exists"),
			attribute.String("cache.key", key),
		))
	defer span.End()

	_, found := lc.cache.Get(key)
	span.SetAttributes(attribute.Bool("cache.exists", found))
	span.SetStatus(codes.Ok, "")
	return found
}

// JSON Operations

// SetJSON stores a JSON-encoded value in the cache
func (lc *LocalCache) SetJSON(ctx context.Context, key string, value interface{}, expiration time.Duration) error {
	_, span := tracer.Start(context.Background(), "LocalCache.SetJSON",
		trace.WithSpanKind(trace.SpanKindClient),
		trace.WithAttributes(
			attribute.String("cache.system", "localcache"),
			attribute.String("cache.operation", "set_json"),
			attribute.String("cache.key", key),
			attribute.Int64("cache.expiration_seconds", int64(expiration.Seconds())),
		))
	defer span.End()

	jsonData, err := json.Marshal(value)
	if err != nil {
		span.RecordError(err)
		return err
	}

	return lc.Set(ctx, key, jsonData, expiration)
}

// GetJSON retrieves and decodes a JSON value from the cache
func (lc *LocalCache) GetJSON(ctx context.Context, key string, dest interface{}) error {
	_, span := tracer.Start(context.Background(), "LocalCache.GetJSON",
		trace.WithSpanKind(trace.SpanKindClient),
		trace.WithAttributes(
			attribute.String("cache.system", "localcache"),
			attribute.String("cache.operation", "get_json"),
			attribute.String("cache.key", key),
		))
	defer span.End()

	data, err := lc.Get(ctx, key)
	if err != nil {
		span.RecordError(err)
		return err
	}

	var jsonBytes []byte
	switch v := data.(type) {
	case []byte:
		jsonBytes = v
	case string:
		jsonBytes = []byte(v)
	default:
		// If it's already structured data, try to marshal and unmarshal
		jsonBytes, err = json.Marshal(data)
		if err != nil {
			span.RecordError(err)
			return err
		}
	}

	err = json.Unmarshal(jsonBytes, dest)
	if err != nil {
		span.RecordError(err)
	}
	return err
}

// Expiration Operations

// TTL returns the time remaining before a key expires
func (lc *LocalCache) TTL(ctx context.Context, key string) (time.Duration, error) {
	_, span := tracer.Start(ctx, "LocalCache.TTL",
		trace.WithSpanKind(trace.SpanKindInternal),
		trace.WithAttributes(
			attribute.String("cache.system", "localcache"),
			attribute.String("cache.operation", "ttl"),
			attribute.String("cache.key", key),
		))
	defer span.End()

	_, expiration, found := lc.cache.GetWithExpiration(key)
	if !found {
		span.AddEvent("cache miss")
		return 0, ErrKeyNotFound
	}

	if expiration.IsZero() {
		span.SetAttributes(attribute.Int64("cache.ttl_ms", -1))
		span.SetStatus(codes.Ok, "")
		return -1, nil // No expiration
	}

	remaining := time.Until(expiration)
	if remaining < 0 {
		span.SetAttributes(attribute.Int64("cache.ttl_ms", 0))
		span.SetStatus(codes.Ok, "")
		return 0, nil // Expired
	}

	span.SetAttributes(attribute.Int64("cache.ttl_ms", remaining.Milliseconds()))
	span.SetStatus(codes.Ok, "")
	return remaining, nil
}

// Pattern Operations

// Keys returns all keys matching the pattern (supports wildcards: * and ?)
func (lc *LocalCache) Keys(ctx context.Context, pattern string) []string {
	_, span := tracer.Start(ctx, "LocalCache.Keys",
		trace.WithSpanKind(trace.SpanKindInternal),
		trace.WithAttributes(
			attribute.String("cache.system", "localcache"),
			attribute.String("cache.operation", "keys"),
			attribute.String("cache.pattern", pattern),
		))
	defer span.End()

	// Convert pattern to regex
	regexPattern := "^" + regexp.QuoteMeta(pattern) + "$"
	regexPattern = wildcardStarRegex.ReplaceAllString(regexPattern, ".*")
	regexPattern = wildcardQuestionMarkRegex.ReplaceAllString(regexPattern, ".")

	re, err := regexp.Compile(regexPattern)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, err.Error())
		return []string{}
	}

	var keys []string
	items := lc.cache.Items()
	for key := range items {
		if re.MatchString(key) {
			keys = append(keys, key)
		}
	}

	span.SetAttributes(attribute.Int("cache.keys_count", len(keys)))
	span.SetStatus(codes.Ok, "")
	return keys
}

// Utility Methods

// Clear removes all items from the cache
func (lc *LocalCache) Clear(ctx context.Context) error {
	_, span := tracer.Start(ctx, "LocalCache.Clear",
		trace.WithSpanKind(trace.SpanKindInternal),
		trace.WithAttributes(
			attribute.String("cache.system", "localcache"),
			attribute.String("cache.operation", "clear"),
		))
	defer span.End()

	lc.cache.Flush()
	span.SetStatus(codes.Ok, "")
	return nil
}

// Size returns the number of items in the cache (excluding expired items)
func (lc *LocalCache) Size(ctx context.Context) int64 {
	ctx, span := tracer.Start(ctx, "LocalCache.Size",
		trace.WithSpanKind(trace.SpanKindInternal),
		trace.WithAttributes(
			attribute.String("cache.system", "localcache"),
			attribute.String("cache.operation", "size"),
		))
	defer span.End()

	count := lc.activeItemCount(ctx)
	span.SetAttributes(attribute.Int64("cache.size", count))
	span.SetStatus(codes.Ok, "")
	return count
}

// Close clears the cache (go-cache doesn't expose janitor stop method)
func (lc *LocalCache) Close(ctx context.Context) error {
	_, span := tracer.Start(ctx, "LocalCache.Close",
		trace.WithSpanKind(trace.SpanKindInternal),
		trace.WithAttributes(
			attribute.String("cache.system", "localcache"),
			attribute.String("cache.operation", "close"),
		))
	defer span.End()

	remaining := lc.cache.ItemCount()
	lc.cache.Flush()

	log.InfoWithContext(ctx, "LocalCache closed successfully", zap.Int("remaining_items", remaining))
	span.SetAttributes(attribute.Int("cache.items_before_close", remaining))
	span.SetStatus(codes.Ok, "")
	return nil
}

// StopCleanup is an alias for Close for consistency with other packages
func (lc *LocalCache) StopCleanup(ctx context.Context) error {
	return lc.Close(ctx)
}

// GetStats returns statistics about the cache
func (lc *LocalCache) GetStats(ctx context.Context) map[string]interface{} {
	_, span := tracer.Start(ctx, "LocalCache.GetStats",
		trace.WithSpanKind(trace.SpanKindInternal),
		trace.WithAttributes(
			attribute.String("cache.system", "localcache"),
			attribute.String("cache.operation", "stats"),
		))
	defer span.End()

	totalItems := int64(lc.cache.ItemCount())
	activeItems := lc.activeItemCount(ctx)
	expiredItems := totalItems - activeItems

	span.SetAttributes(
		attribute.Int64("cache.total_items", totalItems),
		attribute.Int64("cache.active_items", activeItems),
		attribute.Int64("cache.expired_items", expiredItems),
	)
	span.SetStatus(codes.Ok, "")

	return map[string]interface{}{
		"total_items":   totalItems,
		"active_items":  activeItems,
		"expired_items": expiredItems,
	}
}

// GetWithDefault retrieves a value from the cache or returns a default value if not found
func (lc *LocalCache) GetWithDefault(ctx context.Context, key string, defaultValue interface{}) interface{} {
	value, err := lc.Get(ctx, key)
	if err != nil {
		return defaultValue
	}
	return value
}

// SetIfNotExists sets a value only if the key doesn't exist (atomic operation)
func (lc *LocalCache) SetIfNotExists(ctx context.Context, key string, value interface{}, expiration time.Duration) (bool, error) {
	_, span := tracer.Start(ctx, "LocalCache.SetIfNotExists",
		trace.WithSpanKind(trace.SpanKindInternal),
		trace.WithAttributes(
			attribute.String("cache.system", "localcache"),
			attribute.String("cache.operation", "set_if_not_exists"),
			attribute.String("cache.key", key),
		))
	defer span.End()

	if expiration == 0 {
		expiration = gocache.NoExpiration
	}

	err := lc.cache.Add(key, value, expiration)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, err.Error())
		return false, err
	}

	span.SetAttributes(attribute.Bool("cache.inserted", true))
	span.SetStatus(codes.Ok, "")
	return true, nil
}

func (lc *LocalCache) activeItemCount(ctx context.Context) int64 {
	now := time.Now()
	count := int64(0)
	for _, item := range lc.cache.Items() {
		if item.Expiration == 0 || item.Expiration > now.UnixNano() {
			count++
		}
	}
	return count
}
