package localcache

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"go.opentelemetry.io/otel"
	otelcodes "go.opentelemetry.io/otel/codes"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
)

func setupTestCache(t *testing.T) *LocalCache {
	err := InitialiseLocalCache(context.Background())
	assert.NoError(t, err)
	cache := GetLocalCache(context.Background())
	err = cache.Clear(context.Background())
	assert.NoError(t, err)
	return cache
}

func TestLocalCache_SetAndGet(t *testing.T) {
	cache := setupTestCache(t)
	ctx := context.Background()

	// Test basic set and get
	err := cache.Set(ctx, "test_key", "test_value", 0)
	assert.NoError(t, err)

	value, err := cache.Get(ctx, "test_key")
	assert.NoError(t, err)
	assert.Equal(t, "test_value", value)
}

func TestLocalCache_GetNonExistent(t *testing.T) {
	cache := setupTestCache(t)
	ctx := context.Background()

	_, err := cache.Get(ctx, "non_existent_key")
	assert.Error(t, err)
	assert.Equal(t, ErrKeyNotFound, err)
}

func TestLocalCache_Delete(t *testing.T) {
	cache := setupTestCache(t)
	ctx := context.Background()

	// Set a value
	err := cache.Set(ctx, "test_key", "test_value", 0)
	assert.NoError(t, err)

	// Verify it exists
	assert.True(t, cache.Exists(ctx, "test_key"))

	// Delete it
	err = cache.Delete(ctx, "test_key")
	assert.NoError(t, err)

	// Verify it's gone
	assert.False(t, cache.Exists(ctx, "test_key"))
}

func TestLocalCache_Expiration(t *testing.T) {
	cache := setupTestCache(t)
	ctx := context.Background()

	// Set a value with short expiration
	err := cache.Set(ctx, "expiring_key", "test_value", 100*time.Millisecond)
	assert.NoError(t, err)

	// Should exist immediately
	assert.True(t, cache.Exists(ctx, "expiring_key"))

	// Wait for expiration
	time.Sleep(150 * time.Millisecond)

	// Should not exist anymore (go-cache removes expired items)
	assert.False(t, cache.Exists(ctx, "expiring_key"))

	// Get should return key not found error
	_, err = cache.Get(ctx, "expiring_key")
	assert.Error(t, err)
	assert.Equal(t, ErrKeyNotFound, err)
}

func TestLocalCache_TTL(t *testing.T) {
	cache := setupTestCache(t)
	ctx := context.Background()

	// Set a value with expiration
	err := cache.Set(ctx, "ttl_key", "test_value", 5*time.Second)
	assert.NoError(t, err)

	ttl, err := cache.TTL(ctx, "ttl_key")
	assert.NoError(t, err)
	assert.True(t, ttl > 4*time.Second && ttl <= 5*time.Second)

	// Test key without expiration
	err = cache.Set(ctx, "no_ttl_key", "test_value", 0)
	assert.NoError(t, err)
	ttl, err = cache.TTL(ctx, "no_ttl_key")
	assert.NoError(t, err)
	assert.Equal(t, time.Duration(-1), ttl)

	// Test non-existent key
	_, err = cache.TTL(ctx, "non_existent")
	assert.Error(t, err)
	assert.Equal(t, ErrKeyNotFound, err)
}

func TestLocalCache_JSON(t *testing.T) {
	cache := setupTestCache(t)
	ctx := context.Background()

	type TestStruct struct {
		Name  string
		Count int
	}

	original := TestStruct{Name: "test", Count: 42}

	// Set JSON
	err := cache.SetJSON(ctx, "json_key", original, 0)
	assert.NoError(t, err)

	// Get JSON
	var retrieved TestStruct
	err = cache.GetJSON(ctx, "json_key", &retrieved)
	assert.NoError(t, err)
	assert.Equal(t, original, retrieved)
}

func TestLocalCache_Keys(t *testing.T) {
	cache := setupTestCache(t)
	ctx := context.Background()

	// Set multiple keys
	err := cache.Set(ctx, "user:1", "value1", 0)
	assert.NoError(t, err)
	err = cache.Set(ctx, "user:2", "value2", 0)
	assert.NoError(t, err)
	err = cache.Set(ctx, "admin:1", "value3", 0)
	assert.NoError(t, err)

	// Test pattern matching
	keys := cache.Keys(ctx, "user:*")
	assert.Len(t, keys, 2)

	// Test all keys
	keys = cache.Keys(ctx, "*")
	assert.Len(t, keys, 3)
}

func TestLocalCache_Clear(t *testing.T) {
	cache := setupTestCache(t)
	ctx := context.Background()

	// Set multiple keys
	err := cache.Set(ctx, "key1", "value1", 0)
	assert.NoError(t, err)
	err = cache.Set(ctx, "key2", "value2", 0)
	assert.NoError(t, err)
	err = cache.Set(ctx, "key3", "value3", 0)
	assert.NoError(t, err)

	// Verify size
	assert.Equal(t, int64(3), cache.Size(ctx))

	// Clear
	err = cache.Clear(ctx)
	assert.NoError(t, err)

	// Verify empty
	assert.Equal(t, int64(0), cache.Size(ctx))
}

func TestLocalCache_Size(t *testing.T) {
	cache := setupTestCache(t)
	ctx := context.Background()

	assert.Equal(t, int64(0), cache.Size(ctx))

	err := cache.Set(ctx, "key1", "value1", 0)
	assert.NoError(t, err)
	assert.Equal(t, int64(1), cache.Size(ctx))

	err = cache.Set(ctx, "key2", "value2", 0)
	assert.NoError(t, err)
	assert.Equal(t, int64(2), cache.Size(ctx))

	err = cache.Delete(ctx, "key1")
	assert.NoError(t, err)
	assert.Equal(t, int64(1), cache.Size(ctx))
}

func TestLocalCache_SetIfNotExists(t *testing.T) {
	cache := setupTestCache(t)
	ctx := context.Background()

	// First set should succeed
	ok, err := cache.SetIfNotExists(ctx, "key", "value1", 0)
	assert.NoError(t, err)
	assert.True(t, ok)

	// Second set should fail
	ok, err = cache.SetIfNotExists(ctx, "key", "value2", 0)
	assert.Error(t, err)
	assert.False(t, ok)

	// Value should still be the first one
	value, _ := cache.Get(ctx, "key")
	assert.Equal(t, "value1", value)
}

func TestLocalCache_SetIfNotExists_Atomic(t *testing.T) {
	cache := setupTestCache(t)
	ctx := context.Background()

	const workers = 20
	results := make(chan bool, workers)

	for i := 0; i < workers; i++ {
		go func(i int) {
			ok, _ := cache.SetIfNotExists(ctx, "atomic_key", i, 0)
			results <- ok
		}(i)
	}

	successCount := 0
	for i := 0; i < workers; i++ {
		if <-results {
			successCount++
		}
	}

	// Exactly ONE goroutine should succeed
	assert.Equal(t, 1, successCount)
}

func TestLocalCache_GetWithDefault(t *testing.T) {
	cache := setupTestCache(t)
	ctx := context.Background()

	// Non-existent key should return default
	value := cache.GetWithDefault(ctx, "non_existent", "default_value")
	assert.Equal(t, "default_value", value)

	// Existing key should return its value
	err := cache.Set(ctx, "existing", "actual_value", 0)
	assert.NoError(t, err)
	value = cache.GetWithDefault(ctx, "existing", "default_value")
	assert.Equal(t, "actual_value", value)
}

func TestLocalCache_GetStats(t *testing.T) {
	cache := setupTestCache(t)
	ctx := context.Background()

	// Set some keys
	err := cache.Set(ctx, "key1", "value1", 0)
	assert.NoError(t, err)
	err = cache.Set(ctx, "key2", "value2", 100*time.Millisecond)
	assert.NoError(t, err)

	stats := cache.GetStats(ctx)
	assert.Equal(t, int64(2), stats["total_items"])
	assert.Equal(t, int64(2), stats["active_items"])
	assert.Equal(t, int64(0), stats["expired_items"])

	// Wait for expiration
	time.Sleep(150 * time.Millisecond)

	// Force cleanup to remove expired items
	cache.Cleanup(ctx)

	// After cleanup, expired items are removed
	stats = cache.GetStats(ctx)
	assert.Equal(t, int64(1), stats["total_items"])
	assert.Equal(t, int64(1), stats["active_items"])
	assert.Equal(t, int64(0), stats["expired_items"]) // go-cache removes expired items automatically
}

func TestLocalCache_Cleanup(t *testing.T) {
	cache := setupTestCache(t)
	ctx := context.Background()

	// Set keys with short expiration
	err := cache.Set(ctx, "exp1", "value1", 50*time.Millisecond)
	assert.NoError(t, err)
	err = cache.Set(ctx, "exp2", "value2", 50*time.Millisecond)
	assert.NoError(t, err)
	err = cache.Set(ctx, "permanent", "value3", 0)
	assert.NoError(t, err)

	// Wait for expiration
	time.Sleep(100 * time.Millisecond)

	// Manual cleanup
	cache.Cleanup(ctx)

	// Check that expired items are removed from internal storage
	stats := cache.GetStats(ctx)
	assert.Equal(t, int64(1), stats["total_items"])
	assert.Equal(t, int64(1), stats["active_items"])
}

func TestLocalCache_Size_ExcludesExpired(t *testing.T) {
	cache := setupTestCache(t)
	ctx := context.Background()

	err := cache.Set(ctx, "exp", "value", 50*time.Millisecond)
	assert.NoError(t, err)

	time.Sleep(100 * time.Millisecond)

	// Even if janitor hasn't cleaned yet
	assert.Equal(t, int64(0), cache.Size(ctx))
}

// The `tracer` package var in local_cache.go is bound to the otel global
// TracerProvider once, at package init; the otel SDK only honours the
// *first* otel.SetTracerProvider call for an already-resolved tracer, so
// the recorder below is installed exactly once (via sync.Once) and shared
// across tests, with each test inspecting only the spans it newly appended.
var (
	globalSpanRecorder     *tracetest.SpanRecorder
	globalSpanRecorderOnce sync.Once
)

func setupSpanRecorder(t *testing.T) *tracetest.SpanRecorder {
	t.Helper()
	globalSpanRecorderOnce.Do(func() {
		globalSpanRecorder = tracetest.NewSpanRecorder()
		tp := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(globalSpanRecorder))
		otel.SetTracerProvider(tp)
	})
	return globalSpanRecorder
}

// spansSince returns spans recorded by sr after the given count, i.e. the
// ones appended by the operation under test.
func spansSince(sr *tracetest.SpanRecorder, before int) []sdktrace.ReadOnlySpan {
	return sr.Ended()[before:]
}

func spanEventNames(span sdktrace.ReadOnlySpan) []string {
	var names []string
	for _, e := range span.Events() {
		names = append(names, e.Name)
	}
	return names
}

func TestLocalCache_GetNonExistent_DoesNotMarkSpanAsError(t *testing.T) {
	cache := setupTestCache(t)
	sr := setupSpanRecorder(t)
	ctx := context.Background()

	before := len(sr.Ended())
	_, err := cache.Get(ctx, "non_existent_key")
	assert.ErrorIs(t, err, ErrKeyNotFound)

	spans := spansSince(sr, before)
	assert.Len(t, spans, 1)
	span := spans[0]
	assert.NotEqual(t, otelcodes.Error, span.Status().Code, "cache miss must not be recorded as a span error")
	assert.Contains(t, spanEventNames(span), "cache miss")
}

func TestLocalCache_TTLNonExistent_DoesNotMarkSpanAsError(t *testing.T) {
	cache := setupTestCache(t)
	sr := setupSpanRecorder(t)
	ctx := context.Background()

	before := len(sr.Ended())
	_, err := cache.TTL(ctx, "non_existent_key")
	assert.ErrorIs(t, err, ErrKeyNotFound)

	spans := spansSince(sr, before)
	assert.Len(t, spans, 1)
	span := spans[0]
	assert.NotEqual(t, otelcodes.Error, span.Status().Code, "cache miss must not be recorded as a span error")
	assert.Contains(t, spanEventNames(span), "cache miss")
}
