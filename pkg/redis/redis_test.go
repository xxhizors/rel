//go:build slow

package redis

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func setupTestRedis() *Redis {
	config := &RedisConfig{
		Addr:     "localhost:6379",
		Password: "",
		DB:       0,
		Timeout:  time.Second * 5,
	}

	redis := NewRedis(config)
	if redis == nil {
		// Skip test if Redis is not available
		return nil
	}

	// Clean up test database
	redis.FlushDB()
	return redis
}

func TestNewRedis(t *testing.T) {
	config := &RedisConfig{
		Addr:     "localhost:6379",
		Password: "",
		DB:       0,
		Timeout:  time.Second * 5,
	}

	redis := NewRedis(config)

	assert.NotNil(t, redis)
	assert.NotNil(t, redis.Client)
	assert.Equal(t, config, redis.Config)
}

func TestBasicOperations(t *testing.T) {
	redis := setupTestRedis()

	// Test Set and Get
	err := redis.Set("test_key", "test_value", time.Minute)
	assert.NoError(t, err)

	value, err := redis.Get("test_key")
	assert.NoError(t, err)
	assert.Equal(t, "test_value", value)

	// Test Exists
	exists, err := redis.Exists("test_key")
	assert.NoError(t, err)
	assert.True(t, exists)

	// Test Delete
	err = redis.Delete("test_key")
	assert.NoError(t, err)

	// Test Get non-existent key
	_, err = redis.Get("test_key")
	assert.Equal(t, ErrKeyNotFound, err)

	// Test Exists for non-existent key
	exists, err = redis.Exists("test_key")
	assert.NoError(t, err)
	assert.False(t, exists)
}

func TestHashOperations(t *testing.T) {
	redis := setupTestRedis()

	// Test HSet and HGet
	err := redis.HSet("test_hash", "field1", "value1")
	assert.NoError(t, err)

	value, err := redis.HGet("test_hash", "field1")
	assert.NoError(t, err)
	assert.Equal(t, "value1", value)

	// Test HGetAll
	err = redis.HSet("test_hash", "field2", "value2")
	assert.NoError(t, err)

	all, err := redis.HGetAll("test_hash")
	assert.NoError(t, err)
	assert.Equal(t, "value1", all["field1"])
	assert.Equal(t, "value2", all["field2"])

	// Test HDel
	err = redis.HDel("test_hash", "field1")
	assert.NoError(t, err)

	_, err = redis.HGet("test_hash", "field1")
	assert.Equal(t, ErrKeyNotFound, err)
}

func TestListOperations(t *testing.T) {
	redis := setupTestRedis()

	// Test LPush and LPop
	err := redis.LPush("test_list", "item1", "item2", "item3")
	assert.NoError(t, err)

	value, err := redis.LPop("test_list")
	assert.NoError(t, err)
	assert.Equal(t, "item3", value) // LIFO order

	// Test RPush and RPop
	err = redis.RPush("test_list2", "item1", "item2", "item3")
	assert.NoError(t, err)

	value, err = redis.RPop("test_list2")
	assert.NoError(t, err)
	assert.Equal(t, "item3", value) // FIFO order

	// Test LRange
	err = redis.LPush("test_list3", "item1", "item2", "item3")
	assert.NoError(t, err)

	rangeValues, err := redis.LRange("test_list3", 0, -1)
	assert.NoError(t, err)
	assert.Len(t, rangeValues, 3)
}

func TestSetOperations(t *testing.T) {
	redis := setupTestRedis()

	// Test SAdd and SMembers
	err := redis.SAdd("test_set", "member1", "member2", "member3")
	assert.NoError(t, err)

	members, err := redis.SMembers("test_set")
	assert.NoError(t, err)
	assert.Len(t, members, 3)
	assert.Contains(t, members, "member1")
	assert.Contains(t, members, "member2")
	assert.Contains(t, members, "member3")

	// Test SIsMember
	isMember, err := redis.SIsMember("test_set", "member1")
	assert.NoError(t, err)
	assert.True(t, isMember)

	isMember, err = redis.SIsMember("test_set", "member4")
	assert.NoError(t, err)
	assert.False(t, isMember)

	// Test SRem
	err = redis.SRem("test_set", "member1")
	assert.NoError(t, err)

	isMember, err = redis.SIsMember("test_set", "member1")
	assert.NoError(t, err)
	assert.False(t, isMember)
}

func TestExpirationOperations(t *testing.T) {
	redis := setupTestRedis()

	// Test Set with expiration
	err := redis.Set("expire_key", "expire_value", time.Second*2)
	assert.NoError(t, err)

	// Check TTL
	ttl, err := redis.TTL("expire_key")
	assert.NoError(t, err)
	assert.True(t, ttl > 0)

	// Wait for expiration
	time.Sleep(time.Second * 3)

	// Key should be expired
	_, err = redis.Get("expire_key")
	assert.Equal(t, ErrKeyNotFound, err)

	// Test Expire
	err = redis.Set("manual_expire", "value", 0)
	assert.NoError(t, err)

	err = redis.Expire("manual_expire", time.Second*1)
	assert.NoError(t, err)

	time.Sleep(time.Second * 2)

	_, err = redis.Get("manual_expire")
	assert.Equal(t, ErrKeyNotFound, err)
}

func TestJSONOperations(t *testing.T) {
	redis := setupTestRedis()

	type TestStruct struct {
		Name  string `json:"name"`
		Age   int    `json:"age"`
		Email string `json:"email"`
	}

	testData := TestStruct{
		Name:  "John Doe",
		Age:   30,
		Email: "john@example.com",
	}

	// Test SetJSON
	err := redis.SetJSON("json_key", testData, time.Minute)
	assert.NoError(t, err)

	// Test GetJSON
	var retrieved TestStruct
	err = redis.GetJSON("json_key", &retrieved)
	assert.NoError(t, err)
	assert.Equal(t, testData.Name, retrieved.Name)
	assert.Equal(t, testData.Age, retrieved.Age)
	assert.Equal(t, testData.Email, retrieved.Email)
}

func TestAtomicOperations(t *testing.T) {
	redis := setupTestRedis()

	// Test Incr
	value, err := redis.Incr("counter")
	assert.NoError(t, err)
	assert.Equal(t, int64(1), value)

	value, err = redis.Incr("counter")
	assert.NoError(t, err)
	assert.Equal(t, int64(2), value)

	// Test IncrBy
	value, err = redis.IncrBy("counter", 5)
	assert.NoError(t, err)
	assert.Equal(t, int64(7), value)

	// Test Decr
	value, err = redis.Decr("counter")
	assert.NoError(t, err)
	assert.Equal(t, int64(6), value)

	// Test DecrBy
	value, err = redis.DecrBy("counter", 3)
	assert.NoError(t, err)
	assert.Equal(t, int64(3), value)
}

func TestPatternOperations(t *testing.T) {
	redis := setupTestRedis()

	// Set some test keys
	redis.Set("user:1", "value1", time.Minute)
	redis.Set("user:2", "value2", time.Minute)
	redis.Set("order:1", "value3", time.Minute)

	// Test Keys pattern
	keys, err := redis.Keys("user:*")
	assert.NoError(t, err)
	assert.Len(t, keys, 2)
	assert.Contains(t, keys, "user:1")
	assert.Contains(t, keys, "user:2")

	// Test Scan
	var allKeys []string
	var cursor uint64
	for {
		keys, cursor, err = redis.Scan(cursor, "*", 10)
		assert.NoError(t, err)
		allKeys = append(allKeys, keys...)
		if cursor == 0 {
			break
		}
	}
	assert.GreaterOrEqual(t, len(allKeys), 3)
}

func TestPipelineOperations(t *testing.T) {
	redis := setupTestRedis()

	pipe := redis.Pipeline()
	pipe.Set(context.Background(), "pipeline_key1", "value1", time.Minute)
	pipe.Set(context.Background(), "pipeline_key2", "value2", time.Minute)
	pipe.Get(context.Background(), "pipeline_key1")

	cmds, err := pipe.Exec(context.Background())
	assert.NoError(t, err)
	assert.Len(t, cmds, 3)

	// Verify results
	value, err := redis.Get("pipeline_key1")
	assert.NoError(t, err)
	assert.Equal(t, "value1", value)

	value, err = redis.Get("pipeline_key2")
	assert.NoError(t, err)
	assert.Equal(t, "value2", value)
}

func TestConnectionManagement(t *testing.T) {
	redis := setupTestRedis()

	// Test Ping
	err := redis.Ping()
	assert.NoError(t, err)

	// Test DBSize
	size, err := redis.DBSize()
	assert.NoError(t, err)
	assert.GreaterOrEqual(t, size, int64(0))

	// Test FlushDB
	err = redis.Set("flush_test", "value", time.Minute)
	assert.NoError(t, err)

	err = redis.FlushDB()
	assert.NoError(t, err)

	_, err = redis.Get("flush_test")
	assert.Equal(t, ErrKeyNotFound, err)
}

func TestErrorHandling(t *testing.T) {
	redis := setupTestRedis()

	// Test getting non-existent key
	_, err := redis.Get("non_existent_key")
	assert.Equal(t, ErrKeyNotFound, err)

	// Test getting non-existent hash field
	_, err = redis.HGet("non_existent_hash", "field")
	assert.Equal(t, ErrKeyNotFound, err)

	// Test popping from empty list
	_, err = redis.LPop("empty_list")
	assert.Equal(t, ErrKeyNotFound, err)

	_, err = redis.RPop("empty_list")
	assert.Equal(t, ErrKeyNotFound, err)
}

func TestConcurrentOperations(t *testing.T) {
	redis := setupTestRedis()
	if redis == nil {
		t.Skip("Redis not available, skipping test")
		return
	}

	// Test concurrent increments
	const numGoroutines = 10
	const incrementsPerGoroutine = 100

	done := make(chan bool, numGoroutines)

	for i := 0; i < numGoroutines; i++ {
		go func() {
			for j := 0; j < incrementsPerGoroutine; j++ {
				_, err := redis.Incr("concurrent_counter")
				require.NoError(t, err)
			}
			done <- true
		}()
	}

	// Wait for all goroutines to complete
	for i := 0; i < numGoroutines; i++ {
		<-done
	}

	// Verify final value
	finalValue, err := redis.Get("concurrent_counter")
	assert.NoError(t, err)
	assert.Equal(t, "1000", finalValue) // 10 * 100 = 1000
}
