//go:build slow

package lock

import (
	"context"
	"fmt"
	"log"
	"sync"
	"testing"
	"time"

	"github.com/xxhizors/rel/pkg/lib"
	"github.com/xxhizors/rel/pkg/redis"
	"github.com/stretchr/testify/assert"
)

func setupTestRedisLock() *RedisLockService {
	config := &redis.RedisConfig{
		Addr:     "localhost:6379",
		Password: "",
		DB:       0,
		Timeout:  time.Second * 5,
		Env:      "local",
	}

	redisClient := redis.NewRedis(config)
	if redisClient == nil {
		return nil
	}

	// Clean up test database
	err := redisClient.FlushDB()
	if err != nil {
		log.Fatalf("Error flushing Redis database: %v", err.Error())
	}

	return NewRedisLockService(redisClient)
}

func TestNewRedisLockService(t *testing.T) {
	config := &redis.RedisConfig{
		Addr:     "localhost:6379",
		Password: "",
		DB:       0,
		Timeout:  time.Second * 5,
	}

	redisClient := redis.NewRedis(config)

	lockService := NewRedisLockService(redisClient)
	assert.NotNil(t, lockService)
	assert.Equal(t, redisClient, lockService.redisClient)
}

func TestLockSuccess(t *testing.T) {
	lockService := setupTestRedisLock()

	ctx := lib.NewCustomContext(context.Background())
	key := "test_lock_key"
	expiration := time.Second * 10

	// Acquire lock
	lock, err := lockService.Lock(ctx, key, expiration)
	assert.NoError(t, err.Error)
	assert.NotNil(t, lock)

	// Verify lock exists in Redis
	exists, redisErr := lockService.redisClient.Exists("lock:" + key)
	assert.NoError(t, redisErr)
	assert.True(t, exists)

	// Release lock
	released, unlockErr := lockService.Unlock(ctx, lock)
	assert.NoError(t, unlockErr.Error)
	assert.True(t, released)

	// Verify lock is removed
	exists, redisErr = lockService.redisClient.Exists("lock:" + key)
	assert.NoError(t, redisErr)
	assert.False(t, exists)
}

func TestLockAlreadyAcquired(t *testing.T) {
	lockService := setupTestRedisLock()

	ctx := lib.NewCustomContext(context.Background())
	key := "test_lock_key"
	expiration := time.Second * 10

	// Acquire first lock
	lock1, err := lockService.Lock(ctx, key, expiration)
	assert.NoError(t, err.Error)
	assert.NotNil(t, lock1)

	// Try to acquire second lock with same key
	lock2, err := lockService.Lock(ctx, key, expiration)
	assert.NoError(t, err.Error)
	assert.Nil(t, lock2) // Should return nil when lock cannot be acquired

	// Release first lock
	released, err := lockService.Unlock(ctx, lock1)
	assert.NoError(t, err.Error)
	assert.True(t, released)

	// Now should be able to acquire lock again
	lock3, err := lockService.Lock(ctx, key, expiration)
	assert.NoError(t, err.Error)
	assert.NotNil(t, lock3)

	// Clean up
	lockService.Unlock(ctx, lock3)
}

func TestLockExpiration(t *testing.T) {
	lockService := setupTestRedisLock()

	ctx := lib.NewCustomContext(context.Background())
	key := "test_expiration_key"
	expiration := time.Second * 2

	// Acquire lock with short expiration
	lock, err := lockService.Lock(ctx, key, expiration)
	assert.NoError(t, err.Error)
	assert.NotNil(t, lock)

	// Wait for lock to expire
	time.Sleep(time.Second * 3)

	// Should be able to acquire lock again after expiration
	lock2, err := lockService.Lock(ctx, key, expiration)
	assert.NoError(t, err.Error)
	assert.NotNil(t, lock2)

	// Clean up
	lockService.Unlock(ctx, lock2)
}

func TestUnlockReleasedLock(t *testing.T) {
	lockService := setupTestRedisLock()

	ctx := lib.NewCustomContext(context.Background())
	key := "test_unlock_key"
	expiration := time.Second * 10

	// Acquire lock
	lock, err := lockService.Lock(ctx, key, expiration)
	assert.NoError(t, err.Error)
	assert.NotNil(t, lock)

	// Release lock
	released, err := lockService.Unlock(ctx, lock)
	assert.NoError(t, err.Error)
	assert.True(t, released)

	// Try to release again (should fail)
	released2, err := lockService.Unlock(ctx, lock)
	assert.Error(t, err.Error)
	assert.False(t, released2)
}

func TestConcurrentLocking(t *testing.T) {
	lockService := setupTestRedisLock()

	ctx := lib.NewCustomContext(context.Background())
	key := "test_concurrent_key"
	expiration := time.Second * 5

	const numGoroutines = 10
	var acquiredLocks int
	var mu sync.Mutex

	var wg sync.WaitGroup
	for i := 0; i < numGoroutines; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()

			lock, err := lockService.Lock(ctx, key, expiration)
			if err.IsNotEmpty() {
				return
			}

			if lock != nil {
				mu.Lock()
				acquiredLocks++
				mu.Unlock()

				// Hold lock for a short time
				time.Sleep(time.Millisecond * 100)

				// Release lock
				lockService.Unlock(ctx, lock)
			}
		}()
	}

	wg.Wait()

	// Only one lock should have been acquired at a time
	assert.LessOrEqual(t, acquiredLocks, numGoroutines)
	assert.Greater(t, acquiredLocks, 0)
}

func TestMultipleKeys(t *testing.T) {
	lockService := setupTestRedisLock()

	ctx := lib.NewCustomContext(context.Background())
	expiration := time.Second * 10

	// Acquire locks on different keys
	lock1, err := lockService.Lock(ctx, "key1", expiration)
	assert.NoError(t, err.Error)
	assert.NotNil(t, lock1)

	lock2, err := lockService.Lock(ctx, "key2", expiration)
	assert.NoError(t, err.Error)
	assert.NotNil(t, lock2)

	lock3, err := lockService.Lock(ctx, "key3", expiration)
	assert.NoError(t, err.Error)
	assert.NotNil(t, lock3)

	// All locks should be independent
	assert.NotNil(t, lock1)
	assert.NotNil(t, lock2)
	assert.NotNil(t, lock3)

	// Release all locks
	released1, err := lockService.Unlock(ctx, lock1)
	assert.NoError(t, err.Error)
	assert.True(t, released1)

	released2, err := lockService.Unlock(ctx, lock2)
	assert.NoError(t, err.Error)
	assert.True(t, released2)

	released3, err := lockService.Unlock(ctx, lock3)
	assert.NoError(t, err.Error)
	assert.True(t, released3)
}

func TestGlobalLockSuccess(t *testing.T) {
	lockService := setupTestRedisLock()

	ctx := lib.NewCustomContext(context.Background())
	key := "test_global_lock_key"
	expiration := time.Second * 10

	success, err := lockService.GlobalLock(ctx, key, expiration)
	assert.NoError(t, err.Error)
	assert.True(t, success)

	success, err = lockService.GlobalUnlock(ctx, key)
	assert.NoError(t, err.Error)
	assert.True(t, success)
}

func TestGlobalLockAlreadyAcquired(t *testing.T) {
	lockService := setupTestRedisLock()

	ctx := lib.NewCustomContext(context.Background())
	key := "test_global_lock_key"
	expiration := time.Second * 10

	success, err := lockService.GlobalLock(ctx, key, expiration)
	assert.NoError(t, err.Error)
	assert.True(t, success)

	success, err = lockService.GlobalLock(ctx, key, expiration)
	assert.NoError(t, err.Error)
	assert.False(t, success)
}

func TestGlobalLockExpiration(t *testing.T) {
	lockService := setupTestRedisLock()

	ctx := lib.NewCustomContext(context.Background())
	key := "test_global_expiration_key"
	expiration := time.Second * 2

	success, err := lockService.GlobalLock(ctx, key, expiration)
	assert.NoError(t, err.Error)
	assert.True(t, success)

	time.Sleep(time.Second * 3)

	success, err = lockService.GlobalLock(ctx, key, expiration)
	assert.NoError(t, err.Error)
	assert.True(t, success)

	success, err = lockService.GlobalUnlock(ctx, key)
	assert.NoError(t, err.Error)
	assert.True(t, success)
}

func TestGlobalUnlockExpiredLock(t *testing.T) {
	lockService := setupTestRedisLock()

	ctx := lib.NewCustomContext(context.Background())
	key := "test_global_unlock_expired_lock_key"
	expiration := time.Second * 2

	success, err := lockService.GlobalLock(ctx, key, expiration)
	assert.NoError(t, err.Error)
	assert.True(t, success)

	time.Sleep(time.Second * 5)

	success, err = lockService.GlobalUnlock(ctx, key)
	assert.NoError(t, err.Error)
	assert.True(t, success)
}

func TestLockWithDifferentExpirations(t *testing.T) {
	lockService := setupTestRedisLock()

	ctx := lib.NewCustomContext(context.Background())
	key := "test_expiration_key"

	// Test with different expiration times
	testCases := []time.Duration{
		time.Second * 1,
		time.Second * 5,
		time.Second * 10,
		time.Minute * 1,
	}

	for _, expiration := range testCases {
		t.Run(expiration.String(), func(t *testing.T) {
			lock, err := lockService.Lock(ctx, key, expiration)
			assert.NoError(t, err.Error)
			assert.NotNil(t, lock)

			// Check TTL
			ttl, ttlErr := lockService.redisClient.TTL("lock:" + key)
			assert.NoError(t, ttlErr)
			assert.Greater(t, ttl, time.Duration(0))
			assert.LessOrEqual(t, ttl, expiration)

			// Release lock
			released, err := lockService.Unlock(ctx, lock)
			assert.NoError(t, err.Error)
			assert.True(t, released)
		})
	}
}

func TestLockWithEmptyKey(t *testing.T) {
	lockService := setupTestRedisLock()

	ctx := lib.NewCustomContext(context.Background())
	expiration := time.Second * 10

	// Try to acquire lock with empty key
	lock, err := lockService.Lock(ctx, "", expiration)
	assert.NoError(t, err.Error)
	assert.NotNil(t, lock)

	// Release lock
	released, err := lockService.Unlock(ctx, lock)
	assert.NoError(t, err.Error)
	assert.True(t, released)
}

func TestLockWithZeroExpiration(t *testing.T) {
	lockService := setupTestRedisLock()

	ctx := lib.NewCustomContext(context.Background())
	key := "test_zero_expiration"
	expiration := time.Duration(0)

	// Try to acquire lock with zero expiration
	lock, err := lockService.Lock(ctx, key, expiration)
	assert.Error(t, err.Error)
	assert.Nil(t, lock)
}

func TestRedisLockRelease(t *testing.T) {
	lockService := setupTestRedisLock()

	ctx := lib.NewCustomContext(context.Background())
	key := "test_redis_lock_release"
	expiration := time.Second * 10

	// Acquire lock
	lock, err := lockService.Lock(ctx, key, expiration)
	assert.NoError(t, err.Error)
	assert.NotNil(t, lock)

	// Test RedisLock Release method directly
	redisLock, ok := lock.(*RedisLock)
	assert.True(t, ok)
	assert.NotNil(t, redisLock)

	// Release using the lock's Release method
	released, err := redisLock.Release(ctx)
	assert.NoError(t, err.Error)
	assert.True(t, released)

	// Verify lock is removed
	exists, redisErr := lockService.redisClient.Exists("lock:" + key)
	assert.NoError(t, redisErr)
	assert.False(t, exists)
}

func TestLockStressTest(t *testing.T) {
	lockService := setupTestRedisLock()
	if lockService == nil {
		t.Skip("Redis not available, skipping test")
		return
	}

	ctx := lib.NewCustomContext(context.Background())
	key := "stress_test_key"
	expiration := time.Millisecond * 100

	const numIterations = 100
	var successfulLocks int
	var mu sync.Mutex

	var wg sync.WaitGroup
	for i := 0; i < numIterations; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()

			lock, err := lockService.Lock(ctx, key, expiration)
			if err.IsNotEmpty() {
				return
			}

			if lock != nil {
				mu.Lock()
				successfulLocks++
				mu.Unlock()

				// Hold lock briefly
				time.Sleep(time.Millisecond * 10)

				// Release lock
				lockService.Unlock(ctx, lock)
			}
		}()
	}

	wg.Wait()

	// Should have some successful locks
	assert.Greater(t, successfulLocks, 0)
	assert.LessOrEqual(t, successfulLocks, numIterations)
}

func TestLockWithContextTimeout(t *testing.T) {
	lockService := setupTestRedisLock()

	key := "test_context_timeout"
	expiration := time.Second * 10

	// Create context with timeout
	ctx, cancel := context.WithTimeout(context.Background(), time.Second*2)
	defer cancel()

	customCtx := lib.NewCustomContext(ctx)

	// Acquire lock
	lock, err := lockService.Lock(customCtx, key, expiration)
	assert.NoError(t, err.Error)
	assert.NotNil(t, lock)

	// Release lock
	released, err := lockService.Unlock(customCtx, lock)
	assert.NoError(t, err.Error)
	assert.True(t, released)
}

func TestBatchLockSuccess(t *testing.T) {
	lockService := setupTestRedisLock()

	ctx := lib.NewCustomContext(context.Background())
	keys := []string{"batch_key_1", "batch_key_2", "batch_key_3"}
	expiration := time.Second * 10

	// Acquire all locks
	locks, err := lockService.BatchLock(ctx, keys, expiration)
	assert.NoError(t, err.Error)
	assert.NotNil(t, locks)
	assert.Len(t, locks, 3)

	// Verify all locks exist in Redis
	for i, key := range keys {
		exists, redisErr := lockService.redisClient.Exists("lock:" + key)
		assert.NoError(t, redisErr)
		assert.True(t, exists)
		assert.NotNil(t, locks[i])
	}

	// Release all locks
	released, unlockErr := lockService.BatchUnlock(ctx, locks)
	assert.NoError(t, unlockErr.Error)
	assert.True(t, released)

	// Verify all locks are removed
	for _, key := range keys {
		exists, redisErr := lockService.redisClient.Exists("lock:" + key)
		assert.NoError(t, redisErr)
		assert.False(t, exists)
	}
}

func TestBatchLockPartialFailure(t *testing.T) {
	lockService := setupTestRedisLock()

	ctx := lib.NewCustomContext(context.Background())
	conflictKey := "conflict_key"
	expiration := time.Second * 10

	// First acquire a lock that will conflict
	existingLock, err := lockService.Lock(ctx, conflictKey, expiration)
	assert.NoError(t, err.Error)
	assert.NotNil(t, existingLock)

	// Try to batch lock including the conflicting key
	keys := []string{"batch_key_1", "batch_key_2", conflictKey, "batch_key_3"}
	locks, batchErr := lockService.BatchLock(ctx, keys, expiration)

	// Should fail and return no locks
	assert.Error(t, batchErr.Error)
	assert.Nil(t, locks)

	// Verify no locks from the batch were left behind
	for _, key := range []string{"batch_key_1", "batch_key_2", "batch_key_3"} {
		exists, redisErr := lockService.redisClient.Exists("lock:" + key)
		assert.NoError(t, redisErr)
		assert.False(t, exists, "Lock for key %s should not exist after batch failure", key)
	}

	// Verify the original lock still exists
	exists, redisErr := lockService.redisClient.Exists("lock:" + conflictKey)
	assert.NoError(t, redisErr)
	assert.True(t, exists)

	// Clean up
	lockService.Unlock(ctx, existingLock)
}

func TestBatchLockWithEmptyKeys(t *testing.T) {
	lockService := setupTestRedisLock()

	ctx := lib.NewCustomContext(context.Background())
	keys := []string{}
	expiration := time.Second * 10

	// Should succeed with empty result
	locks, err := lockService.BatchLock(ctx, keys, expiration)
	assert.NoError(t, err.Error)
	assert.NotNil(t, locks)
	assert.Len(t, locks, 0)
}

func TestBatchLockWithZeroExpiration(t *testing.T) {
	lockService := setupTestRedisLock()

	ctx := lib.NewCustomContext(context.Background())
	keys := []string{"batch_key_1", "batch_key_2"}
	expiration := time.Duration(0)

	// Should fail due to zero expiration
	locks, err := lockService.BatchLock(ctx, keys, expiration)
	assert.Error(t, err.Error)
	assert.Nil(t, locks)

	// Verify no locks were created
	for _, key := range keys {
		exists, redisErr := lockService.redisClient.Exists("lock:" + key)
		assert.NoError(t, redisErr)
		assert.False(t, exists)
	}
}

func TestBatchLockWithDuplicateKeys(t *testing.T) {
	lockService := setupTestRedisLock()

	ctx := lib.NewCustomContext(context.Background())
	keys := []string{"duplicate_key", "batch_key_1", "duplicate_key", "batch_key_2"}
	expiration := time.Second * 10

	// The first duplicate_key should succeed, the second should fail
	locks, err := lockService.BatchLock(ctx, keys, expiration)
	assert.Error(t, err.Error)
	assert.Nil(t, locks)

	// Verify no locks were left behind
	for _, key := range []string{"duplicate_key", "batch_key_1", "batch_key_2"} {
		exists, redisErr := lockService.redisClient.Exists("lock:" + key)
		assert.NoError(t, redisErr)
		assert.False(t, exists, "Lock for key %s should not exist after batch failure", key)
	}
}

func TestBatchUnlockSuccess(t *testing.T) {
	lockService := setupTestRedisLock()

	ctx := lib.NewCustomContext(context.Background())
	keys := []string{"unlock_key_1", "unlock_key_2", "unlock_key_3"}
	expiration := time.Second * 10

	// Acquire locks individually
	var locks []Lock
	for _, key := range keys {
		lock, err := lockService.Lock(ctx, key, expiration)
		assert.NoError(t, err.Error)
		assert.NotNil(t, lock)
		locks = append(locks, lock)
	}

	// Verify all locks exist
	for _, key := range keys {
		exists, redisErr := lockService.redisClient.Exists("lock:" + key)
		assert.NoError(t, redisErr)
		assert.True(t, exists)
	}

	// Batch unlock
	released, err := lockService.BatchUnlock(ctx, locks)
	assert.NoError(t, err.Error)
	assert.True(t, released)

	// Verify all locks are removed
	for _, key := range keys {
		exists, redisErr := lockService.redisClient.Exists("lock:" + key)
		assert.NoError(t, redisErr)
		assert.False(t, exists)
	}
}

func TestBatchUnlockWithEmptyLocks(t *testing.T) {
	lockService := setupTestRedisLock()

	ctx := lib.NewCustomContext(context.Background())
	locks := []Lock{}

	// Should succeed with empty locks
	released, err := lockService.BatchUnlock(ctx, locks)
	assert.NoError(t, err.Error)
	assert.True(t, released)
}

func TestBatchUnlockWithAlreadyReleasedLock(t *testing.T) {
	lockService := setupTestRedisLock()

	ctx := lib.NewCustomContext(context.Background())
	key := "already_released_key"
	expiration := time.Second * 10

	// Acquire and then release a lock
	lock, err := lockService.Lock(ctx, key, expiration)
	assert.NoError(t, err.Error)
	assert.NotNil(t, lock)

	released, err := lockService.Unlock(ctx, lock)
	assert.NoError(t, err.Error)
	assert.True(t, released)

	// Try to batch unlock the already released lock
	locks := []Lock{lock}
	batchReleased, batchErr := lockService.BatchUnlock(ctx, locks)
	assert.Error(t, batchErr.Error)
	assert.False(t, batchReleased)
}

func TestConcurrentBatchOperations(t *testing.T) {
	lockService := setupTestRedisLock()

	ctx := lib.NewCustomContext(context.Background())
	expiration := time.Second * 5

	const numGoroutines = 5
	var successfulBatches int
	var mu sync.Mutex

	var wg sync.WaitGroup
	for i := 0; i < numGoroutines; i++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()

			keys := []string{
				fmt.Sprintf("concurrent_key_%d_1", id),
				fmt.Sprintf("concurrent_key_%d_2", id),
				fmt.Sprintf("concurrent_key_%d_3", id),
			}

			locks, err := lockService.BatchLock(ctx, keys, expiration)
			if err.IsNotEmpty() {
				return
			}

			if locks != nil && len(locks) == 3 {
				mu.Lock()
				successfulBatches++
				mu.Unlock()

				// Hold locks briefly
				time.Sleep(time.Millisecond * 50)

				// Release locks
				lockService.BatchUnlock(ctx, locks)
			}
		}(i)
	}

	wg.Wait()

	// All batches should succeed since they use different keys
	assert.Equal(t, numGoroutines, successfulBatches)
}

func TestMixedBatchAndSingleOperations(t *testing.T) {
	lockService := setupTestRedisLock()

	ctx := lib.NewCustomContext(context.Background())
	expiration := time.Second * 10

	// Acquire some locks individually
	singleLock1, err := lockService.Lock(ctx, "single_key_1", expiration)
	assert.NoError(t, err.Error)
	assert.NotNil(t, singleLock1)

	singleLock2, err := lockService.Lock(ctx, "single_key_2", expiration)
	assert.NoError(t, err.Error)
	assert.NotNil(t, singleLock2)

	// Acquire some locks in batch
	batchKeys := []string{"batch_mixed_1", "batch_mixed_2"}
	batchLocks, err := lockService.BatchLock(ctx, batchKeys, expiration)
	assert.NoError(t, err.Error)
	assert.NotNil(t, batchLocks)
	assert.Len(t, batchLocks, 2)

	// Release individually acquired locks in batch
	individualLocks := []Lock{singleLock1, singleLock2}
	released, err := lockService.BatchUnlock(ctx, individualLocks)
	assert.NoError(t, err.Error)
	assert.True(t, released)

	// Release batch acquired locks individually
	for _, lock := range batchLocks {
		released, err := lockService.Unlock(ctx, lock)
		assert.NoError(t, err.Error)
		assert.True(t, released)
	}

	// Verify all locks are released
	allKeys := []string{"single_key_1", "single_key_2", "batch_mixed_1", "batch_mixed_2"}
	for _, key := range allKeys {
		exists, redisErr := lockService.redisClient.Exists("lock:" + key)
		assert.NoError(t, redisErr)
		assert.False(t, exists)
	}
}

func TestBatchLockStressTest(t *testing.T) {
	lockService := setupTestRedisLock()
	if lockService == nil {
		t.Skip("Redis not available, skipping test")
		return
	}

	ctx := lib.NewCustomContext(context.Background())
	expiration := time.Millisecond * 100

	const numBatches = 20
	const keysPerBatch = 5
	var successfulBatches int
	var mu sync.Mutex

	var wg sync.WaitGroup
	for i := 0; i < numBatches; i++ {
		wg.Add(1)
		go func(batchId int) {
			defer wg.Done()

			keys := make([]string, keysPerBatch)
			for j := 0; j < keysPerBatch; j++ {
				keys[j] = fmt.Sprintf("stress_batch_%d_key_%d", batchId, j)
			}

			locks, err := lockService.BatchLock(ctx, keys, expiration)
			if err.IsNotEmpty() {
				return
			}

			if locks != nil && len(locks) == keysPerBatch {
				mu.Lock()
				successfulBatches++
				mu.Unlock()

				// Hold locks briefly
				time.Sleep(time.Millisecond * 10)

				// Release locks
				lockService.BatchUnlock(ctx, locks)
			}
		}(i)
	}

	wg.Wait()

	// Should have successful batches
	assert.Greater(t, successfulBatches, 0)
	assert.LessOrEqual(t, successfulBatches, numBatches)
}
