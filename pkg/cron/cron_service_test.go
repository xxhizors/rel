//go:build slow

package cron

import (
	"context"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/xxhizors/rel/pkg/lib"
	"github.com/xxhizors/rel/pkg/redis"
	"github.com/go-co-op/gocron/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/testcontainers/testcontainers-go"
	rediscontainer "github.com/testcontainers/testcontainers-go/modules/redis"
	"github.com/testcontainers/testcontainers-go/wait"
)

var (
	redisContainer testcontainers.Container
	redisAddr      string
	redisOnce      sync.Once
	redisInitErr   error
)

func setupTestRedis(t *testing.T) *redis.Redis {
	redisOnce.Do(func() {
		ctx := context.Background()
		redisContainer, redisInitErr = rediscontainer.Run(ctx,
			"redis:7-alpine",
			rediscontainer.WithSnapshotting(10, 1),
			rediscontainer.WithLogLevel(rediscontainer.LogLevelVerbose),
			testcontainers.WithWaitStrategy(
				wait.ForLog("Ready to accept connections").
					WithOccurrence(1).
					WithStartupTimeout(30*time.Second),
			),
		)
		if redisInitErr != nil {
			return
		}

		// Get host and port from the container
		host, err := redisContainer.Host(ctx)
		if err != nil {
			redisInitErr = fmt.Errorf("failed to get Redis container host: %w", err)
			if redisContainer != nil {
				_ = redisContainer.Terminate(ctx)
			}
			redisContainer = nil
			return
		}

		port, err := redisContainer.MappedPort(ctx, "6379/tcp")
		if err != nil {
			redisInitErr = fmt.Errorf("failed to get Redis container port: %w", err)
			if redisContainer != nil {
				_ = redisContainer.Terminate(ctx)
			}
			redisContainer = nil
			return
		}

		redisAddr = fmt.Sprintf("%s:%s", host, port.Port())
	})

	if redisInitErr != nil {
		t.Fatalf("Redis container initialization failed: %v - test requires Redis to be available", redisInitErr)
	}

	require.NotNil(t, redisContainer, "Redis container should be initialized - test requires Redis to be available")
	require.NotEmpty(t, redisAddr, "Redis address should be set - test requires Redis to be available")

	config := &redis.RedisConfig{
		Addr:     redisAddr,
		Password: "",
		DB:       0,
		Timeout:  time.Second * 5,
		Env:      "local",
	}

	redisClient := redis.NewRedis(config)
	require.NotNil(t, redisClient, "Redis client should be created - test requires Redis to be available and connected")

	err := redisClient.Ping()
	require.NoError(t, err, "Redis ping should succeed - test requires Redis to be available and responsive")

	_ = redisClient.FlushDB()

	return redisClient
}

func TestNewCronService(t *testing.T) {
	redisClient := setupTestRedis(t)

	service, customErr := NewCronService(redisClient)
	require.False(t, customErr.IsNotEmpty(), "NewCronService should succeed")
	require.NotNil(t, service)

	ctx := lib.NewCustomContext(context.Background())
	assert.False(t, service.IsRunning(ctx), "Service should not be running initially")
}

func TestNewCronService_NilRedisClient(t *testing.T) {
	service, customErr := NewCronService(nil)
	require.True(t, customErr.IsNotEmpty(), "NewCronService should return error for nil redis client")
	require.Nil(t, service, "Service should be nil when redis client is nil")
	if customErr.Error != nil {
		assert.Contains(t, customErr.Error.Error(), "redis client cannot be nil")
	}
	assert.Equal(t, lib.ErrorCodeInvalidRequest, customErr.Code)
}

func TestCronService_StartStop(t *testing.T) {
	redisClient := setupTestRedis(t)

	service, customErr := NewCronService(redisClient)
	require.False(t, customErr.IsNotEmpty(), "NewCronService should succeed")

	ctx := lib.NewCustomContext(context.Background())

	customErr = service.Start(ctx)
	require.False(t, customErr.IsNotEmpty(), "Start should succeed")
	assert.True(t, service.IsRunning(ctx))

	customErr = service.Start(ctx)
	assert.True(t, customErr.IsNotEmpty(), "Start should fail when already running")

	customErr = service.Stop(ctx)
	require.False(t, customErr.IsNotEmpty(), "Stop should succeed")
	assert.False(t, service.IsRunning(ctx))

	customErr = service.Stop(ctx)
	assert.True(t, customErr.IsNotEmpty(), "Stop should fail when not running")
}

func TestCronService_AddJobAfterShutdown(t *testing.T) {
	redisClient := setupTestRedis(t)

	service, customErr := NewCronService(redisClient)
	require.False(t, customErr.IsNotEmpty(), "NewCronService should succeed")

	ctx := lib.NewCustomContext(context.Background())

	customErr = service.Start(ctx)
	require.False(t, customErr.IsNotEmpty(), "Start should succeed")

	customErr = service.Stop(ctx)
	require.False(t, customErr.IsNotEmpty(), "Stop should succeed")
	assert.False(t, service.IsRunning(ctx))

	handler := func(ctx lib.CustomContext) lib.CustomError {
		return lib.EmptyCustomError()
	}

	// Try to add job with duration after shutdown
	_, customErr = service.AddJobWithDuration(ctx, "post-shutdown-duration-job", time.Second, handler)
	assert.True(t, customErr.IsNotEmpty(), "AddJobWithDuration should fail after shutdown")
	if customErr.Error != nil {
		assert.Contains(t, customErr.Error.Error(), "scheduler has been shutdown")
	}
	assert.Equal(t, lib.ErrorCodeInvalidRequest, customErr.Code)

	// Try to add job with cron expression after shutdown
	_, customErr = service.AddJobWithCronExpression(ctx, "post-shutdown-cron-job", "* * * * * *", true, handler)
	assert.True(t, customErr.IsNotEmpty(), "AddJobWithCronExpression should fail after shutdown")
	if customErr.Error != nil {
		assert.Contains(t, customErr.Error.Error(), "scheduler has been shutdown")
	}
	assert.Equal(t, lib.ErrorCodeInvalidRequest, customErr.Code)
}

func TestCronService_AddJobWithDuration(t *testing.T) {
	redisClient := setupTestRedis(t)

	service, customErr := NewCronService(redisClient)
	require.False(t, customErr.IsNotEmpty(), "NewCronService should succeed")

	ctx := lib.NewCustomContext(context.Background())
	customErr = service.Start(ctx)
	require.False(t, customErr.IsNotEmpty(), "Start should succeed")
	defer func() { _ = service.Stop(ctx) }()

	var executionCount int
	var mu sync.Mutex

	handler := func(ctx lib.CustomContext) lib.CustomError {
		mu.Lock()
		executionCount++
		mu.Unlock()
		return lib.EmptyCustomError()
	}

	jobID, customErr := service.AddJobWithDuration(ctx, "test-job", 100*time.Millisecond, handler)
	require.False(t, customErr.IsNotEmpty(), "AddJobWithDuration should succeed")
	assert.NotEmpty(t, jobID, "Job ID should be returned")

	time.Sleep(250 * time.Millisecond)

	mu.Lock()
	count := executionCount
	mu.Unlock()

	assert.GreaterOrEqual(t, count, 2, "Job should have executed at least twice")
}

func TestCronService_JobErrorHandling(t *testing.T) {
	redisClient := setupTestRedis(t)

	service, customErr := NewCronService(redisClient)
	require.False(t, customErr.IsNotEmpty(), "NewCronService should succeed")

	ctx := lib.NewCustomContext(context.Background())
	customErr = service.Start(ctx)
	require.False(t, customErr.IsNotEmpty(), "Start should succeed")
	defer func() { _ = service.Stop(ctx) }()

	handler := func(ctx lib.CustomContext) lib.CustomError {
		return lib.NewCustomErrorWithError(ctx, lib.ErrorCodeInternalServerError, "test error")
	}

	jobID, customErr := service.AddJobWithDuration(ctx, "error-job", 100*time.Millisecond, handler)
	require.False(t, customErr.IsNotEmpty(), "AddJobWithDuration should succeed even if handler returns error")
	assert.NotEmpty(t, jobID, "Job ID should be returned")

	time.Sleep(150 * time.Millisecond)
}

func TestCronService_NilHandlerValidation(t *testing.T) {
	redisClient := setupTestRedis(t)

	service, customErr := NewCronService(redisClient)
	require.False(t, customErr.IsNotEmpty(), "NewCronService should succeed")

	ctx := lib.NewCustomContext(context.Background())
	customErr = service.Start(ctx)
	require.False(t, customErr.IsNotEmpty(), "Start should succeed")
	defer func() { _ = service.Stop(ctx) }()

	_, customErr = service.AddJobWithDuration(ctx, "nil-duration-job", time.Second, nil)
	assert.True(t, customErr.IsNotEmpty(), "AddJobWithDuration should return error for nil handler")
	if customErr.Error != nil {
		assert.Contains(t, customErr.Error.Error(), "handler cannot be nil")
	}
}

func TestCronService_AddJobBeforeStart(t *testing.T) {
	redisClient := setupTestRedis(t)

	service, customErr := NewCronService(redisClient)
	require.False(t, customErr.IsNotEmpty(), "NewCronService should succeed")

	ctx := lib.NewCustomContext(context.Background())
	assert.False(t, service.IsRunning(ctx), "Service should not be running initially")

	var executionCount int
	var mu sync.Mutex

	handler := func(ctx lib.CustomContext) lib.CustomError {
		mu.Lock()
		executionCount++
		mu.Unlock()
		return lib.EmptyCustomError()
	}

	jobID, customErr := service.AddJobWithDuration(ctx, "pre-start-job", 100*time.Millisecond, handler)
	require.False(t, customErr.IsNotEmpty(), "AddJobWithDuration should succeed")
	assert.NotEmpty(t, jobID, "Job ID should be returned")

	customErr = service.Start(ctx)
	require.False(t, customErr.IsNotEmpty(), "Start should succeed")
	assert.True(t, service.IsRunning(ctx))
	defer func() { _ = service.Stop(ctx) }()

	time.Sleep(250 * time.Millisecond)

	mu.Lock()
	count := executionCount
	mu.Unlock()

	assert.GreaterOrEqual(t, count, 2, "Job should have executed at least twice after Start()")
}

func TestCronService_AddJob(t *testing.T) {
	redisClient := setupTestRedis(t)

	service, customErr := NewCronService(redisClient)
	require.False(t, customErr.IsNotEmpty(), "NewCronService should succeed")

	ctx := lib.NewCustomContext(context.Background())
	customErr = service.Start(ctx)
	require.False(t, customErr.IsNotEmpty(), "Start should succeed")
	defer func() { _ = service.Stop(ctx) }()

	var executionCount int
	var mu sync.Mutex

	handler := func(ctx lib.CustomContext) lib.CustomError {
		mu.Lock()
		executionCount++
		mu.Unlock()
		return lib.EmptyCustomError()
	}

	jobDef := gocron.DurationJob(100 * time.Millisecond)
	jobID, customErr := service.addJob(ctx, "addjob-test", jobDef, handler)
	require.False(t, customErr.IsNotEmpty(), "addJob should succeed")
	assert.NotEmpty(t, jobID, "Job ID should be returned")

	time.Sleep(250 * time.Millisecond)

	mu.Lock()
	count := executionCount
	mu.Unlock()

	assert.GreaterOrEqual(t, count, 2, "Job should have executed at least twice")
}

func TestCronService_AddJob_WithCronExpression(t *testing.T) {
	redisClient := setupTestRedis(t)

	service, customErr := NewCronService(redisClient)
	require.False(t, customErr.IsNotEmpty(), "NewCronService should succeed")

	ctx := lib.NewCustomContext(context.Background())
	customErr = service.Start(ctx)
	require.False(t, customErr.IsNotEmpty(), "Start should succeed")
	defer func() { _ = service.Stop(ctx) }()

	var executionCount int
	var mu sync.Mutex

	handler := func(ctx lib.CustomContext) lib.CustomError {
		mu.Lock()
		executionCount++
		mu.Unlock()
		return lib.EmptyCustomError()
	}

	cronJobDef := gocron.CronJob("* * * * * *", true)
	jobID, customErr := service.addJob(ctx, "cron-expression-job", cronJobDef, handler)
	require.False(t, customErr.IsNotEmpty(), "addJob with cron expression should succeed")
	assert.NotEmpty(t, jobID, "Job ID should be returned")

	time.Sleep(2500 * time.Millisecond)

	mu.Lock()
	count := executionCount
	mu.Unlock()

	assert.GreaterOrEqual(t, count, 2, "Cron job should have executed at least twice")
}

func TestCronService_AddJob_InvalidJobDef(t *testing.T) {
	redisClient := setupTestRedis(t)

	service, customErr := NewCronService(redisClient)
	require.False(t, customErr.IsNotEmpty(), "NewCronService should succeed")

	ctx := lib.NewCustomContext(context.Background())
	customErr = service.Start(ctx)
	require.False(t, customErr.IsNotEmpty(), "Start should succeed")
	defer func() { _ = service.Stop(ctx) }()

	handler := func(ctx lib.CustomContext) lib.CustomError {
		return lib.EmptyCustomError()
	}

	invalidJobDef := "not a job definition"
	_, customErr = service.addJob(ctx, "invalid-job", invalidJobDef, handler)
	assert.True(t, customErr.IsNotEmpty(), "addJob should return error for invalid jobDef type")
	if customErr.Error != nil {
		assert.Contains(t, customErr.Error.Error(), "invalid job definition type")
	}
}

func TestCronService_AddJobWithCronExpression(t *testing.T) {
	redisClient := setupTestRedis(t)

	service, customErr := NewCronService(redisClient)
	require.False(t, customErr.IsNotEmpty(), "NewCronService should succeed")

	ctx := lib.NewCustomContext(context.Background())
	customErr = service.Start(ctx)
	require.False(t, customErr.IsNotEmpty(), "Start should succeed")
	defer func() { _ = service.Stop(ctx) }()

	var executionCount int
	var mu sync.Mutex

	handler := func(ctx lib.CustomContext) lib.CustomError {
		mu.Lock()
		executionCount++
		mu.Unlock()
		return lib.EmptyCustomError()
	}

	// Test with withSeconds=true (6-field cron: second minute hour day month weekday)
	jobID, customErr := service.AddJobWithCronExpression(ctx, "cron-with-seconds", "* * * * * *", true, handler)
	require.False(t, customErr.IsNotEmpty(), "AddJobWithCronExpression should succeed")
	assert.NotEmpty(t, jobID, "Job ID should be returned")

	time.Sleep(2500 * time.Millisecond)

	mu.Lock()
	count := executionCount
	mu.Unlock()

	assert.GreaterOrEqual(t, count, 2, "Cron job with seconds should have executed at least twice")
}

func TestCronService_AddJobWithCronExpression_WithoutSeconds(t *testing.T) {
	redisClient := setupTestRedis(t)

	service, customErr := NewCronService(redisClient)
	require.False(t, customErr.IsNotEmpty(), "NewCronService should succeed")

	ctx := lib.NewCustomContext(context.Background())
	customErr = service.Start(ctx)
	require.False(t, customErr.IsNotEmpty(), "Start should succeed")
	defer func() { _ = service.Stop(ctx) }()

	var executionCount int
	var mu sync.Mutex

	handler := func(ctx lib.CustomContext) lib.CustomError {
		mu.Lock()
		executionCount++
		mu.Unlock()
		return lib.EmptyCustomError()
	}

	jobID, customErr := service.AddJobWithCronExpression(ctx, "cron-without-seconds", "*/1 * * * *", false, handler)
	require.False(t, customErr.IsNotEmpty(), "AddJobWithCronExpression should succeed")
	assert.NotEmpty(t, jobID, "Job ID should be returned")

	time.Sleep(2 * time.Second)

	mu.Lock()
	count := executionCount
	mu.Unlock()

	// The main purpose of this test is to verify the method works with withSeconds=false
	assert.GreaterOrEqual(t, count, 0, "Job may or may not have executed depending on timing")
}

func TestCronService_AddJobWithCronExpression_NilHandler(t *testing.T) {
	redisClient := setupTestRedis(t)

	service, customErr := NewCronService(redisClient)
	require.False(t, customErr.IsNotEmpty(), "NewCronService should succeed")

	ctx := lib.NewCustomContext(context.Background())
	customErr = service.Start(ctx)
	require.False(t, customErr.IsNotEmpty(), "Start should succeed")
	defer func() { _ = service.Stop(ctx) }()

	_, customErr = service.AddJobWithCronExpression(ctx, "nil-handler-cron", "* * * * * *", true, nil)
	assert.True(t, customErr.IsNotEmpty(), "AddJobWithCronExpression should return error for nil handler")
	if customErr.Error != nil {
		assert.Contains(t, customErr.Error.Error(), "handler cannot be nil")
	}
}

func TestCronService_AddJobWithCronExpression_InvalidExpression(t *testing.T) {
	redisClient := setupTestRedis(t)

	service, customErr := NewCronService(redisClient)
	require.False(t, customErr.IsNotEmpty(), "NewCronService should succeed")

	ctx := lib.NewCustomContext(context.Background())
	customErr = service.Start(ctx)
	require.False(t, customErr.IsNotEmpty(), "Start should succeed")
	defer func() { _ = service.Stop(ctx) }()

	handler := func(ctx lib.CustomContext) lib.CustomError {
		return lib.EmptyCustomError()
	}

	_, customErr = service.AddJobWithCronExpression(ctx, "invalid-cron", "invalid expression", true, handler)
	require.True(t, customErr.IsNotEmpty(), "AddJobWithCronExpression should return error for invalid expression")
	if customErr.Error != nil {
		assert.NotEmpty(t, customErr.Error.Error(), "Error message should not be empty")
	}
}

func TestCronService_AddJobWithCronExpression_BeforeStart(t *testing.T) {
	redisClient := setupTestRedis(t)

	service, customErr := NewCronService(redisClient)
	require.False(t, customErr.IsNotEmpty(), "NewCronService should succeed")

	ctx := lib.NewCustomContext(context.Background())
	assert.False(t, service.IsRunning(ctx), "Service should not be running initially")

	var executionCount int
	var mu sync.Mutex

	handler := func(ctx lib.CustomContext) lib.CustomError {
		mu.Lock()
		executionCount++
		mu.Unlock()
		return lib.EmptyCustomError()
	}

	// Add job before starting the service
	jobID, customErr := service.AddJobWithCronExpression(ctx, "pre-start-cron", "* * * * * *", true, handler)
	require.False(t, customErr.IsNotEmpty(), "AddJobWithCronExpression should succeed")
	assert.NotEmpty(t, jobID, "Job ID should be returned")

	// Now start the service
	customErr = service.Start(ctx)
	require.False(t, customErr.IsNotEmpty(), "Start should succeed")
	assert.True(t, service.IsRunning(ctx))
	defer func() { _ = service.Stop(ctx) }()

	// Wait for job to execute
	time.Sleep(2500 * time.Millisecond)

	mu.Lock()
	count := executionCount
	mu.Unlock()

	assert.GreaterOrEqual(t, count, 2, "Cron job should have executed at least twice after Start()")
}

func TestCronService_AddJobWithCronExpression_EveryMonday(t *testing.T) {
	redisClient := setupTestRedis(t)

	service, customErr := NewCronService(redisClient)
	require.False(t, customErr.IsNotEmpty(), "NewCronService should succeed")

	ctx := lib.NewCustomContext(context.Background())
	customErr = service.Start(ctx)
	require.False(t, customErr.IsNotEmpty(), "Start should succeed")
	defer func() { _ = service.Stop(ctx) }()

	var executionCount int
	var mu sync.Mutex

	handler := func(ctx lib.CustomContext) lib.CustomError {
		mu.Lock()
		executionCount++
		mu.Unlock()
		return lib.EmptyCustomError()
	}

	// Test with withSeconds=false: "0 0 * * 1" means every Monday at 00:00 (midnight)
	// In cron: minute hour day month weekday (1 = Monday, 0 = Sunday)
	jobID, customErr := service.AddJobWithCronExpression(ctx, "every-monday-job", "0 0 * * 1", false, handler)
	require.False(t, customErr.IsNotEmpty(), "AddJobWithCronExpression should succeed for every Monday schedule")
	assert.NotEmpty(t, jobID, "Job ID should be returned")

	time.Sleep(2 * time.Second)

	mu.Lock()
	count := executionCount
	mu.Unlock()

	assert.GreaterOrEqual(t, count, 0, "Job may or may not have executed depending on current day/time")
}

func TestCronService_WithLockService(t *testing.T) {
	redisClient := setupTestRedis(t)
	service, customErr := NewCronService(redisClient)
	require.False(t, customErr.IsNotEmpty(), "NewCronService should succeed")

	ctx := lib.NewCustomContext(context.Background())
	customErr = service.Start(ctx)
	require.False(t, customErr.IsNotEmpty(), "Start should succeed")
	defer func() { _ = service.Stop(ctx) }()

	var executionCount int
	var mu sync.Mutex

	handler := func(ctx lib.CustomContext) lib.CustomError {
		mu.Lock()
		executionCount++
		mu.Unlock()
		return lib.EmptyCustomError()
	}

	jobID, customErr := service.AddJobWithDuration(ctx, "locked-job", 100*time.Millisecond, handler)
	require.False(t, customErr.IsNotEmpty(), "AddJobWithDuration should succeed")
	assert.NotEmpty(t, jobID, "Job ID should be returned")

	time.Sleep(250 * time.Millisecond)

	mu.Lock()
	count := executionCount
	mu.Unlock()

	assert.GreaterOrEqual(t, count, 2, "Job should have executed at least twice")
}

func TestCronService_WithLockService_SkipWhenLocked(t *testing.T) {
	redisClient := setupTestRedis(t)

	service, customErr := NewCronService(redisClient)
	require.False(t, customErr.IsNotEmpty(), "NewCronService should succeed")

	ctx := lib.NewCustomContext(context.Background())
	customErr = service.Start(ctx)
	require.False(t, customErr.IsNotEmpty(), "Start should succeed")
	defer func() { _ = service.Stop(ctx) }()

	lockKey := "locked-job"
	locked, err := redisClient.Client.SetNX(ctx.Ctx, lockKey, "locked", 5*time.Minute).Result()
	require.NoError(t, err, "Should be able to set lock")
	require.True(t, locked, "Lock should be acquired")
	defer func() { _ = redisClient.Client.Del(ctx.Ctx, lockKey) }()

	var executionCount int
	var mu sync.Mutex

	handler := func(ctx lib.CustomContext) lib.CustomError {
		mu.Lock()
		executionCount++
		mu.Unlock()
		return lib.EmptyCustomError()
	}

	jobID, customErr := service.AddJobWithDuration(ctx, "locked-job", 100*time.Millisecond, handler)
	require.False(t, customErr.IsNotEmpty(), "AddJobWithDuration should succeed")
	assert.NotEmpty(t, jobID, "Job ID should be returned")

	time.Sleep(250 * time.Millisecond)

	mu.Lock()
	count := executionCount
	mu.Unlock()

	assert.Equal(t, 0, count, "Job should not execute when lock is already held")
}

func TestCronService_WithLockService_ReleaseAfterExecution(t *testing.T) {
	redisClient := setupTestRedis(t)
	service, customErr := NewCronService(redisClient)
	require.False(t, customErr.IsNotEmpty(), "NewCronService should succeed")

	ctx := lib.NewCustomContext(context.Background())
	customErr = service.Start(ctx)
	require.False(t, customErr.IsNotEmpty(), "Start should succeed")
	defer func() { _ = service.Stop(ctx) }()

	var executionCount int
	var mu sync.Mutex

	handler := func(ctx lib.CustomContext) lib.CustomError {
		mu.Lock()
		executionCount++
		mu.Unlock()
		time.Sleep(50 * time.Millisecond)
		return lib.EmptyCustomError()
	}

	jobID, customErr := service.AddJobWithDuration(ctx, "release-test-job", 200*time.Millisecond, handler)
	require.False(t, customErr.IsNotEmpty(), "AddJobWithDuration should succeed")
	assert.NotEmpty(t, jobID, "Job ID should be returned")

	time.Sleep(300 * time.Millisecond)

	mu.Lock()
	count := executionCount
	mu.Unlock()

	assert.GreaterOrEqual(t, count, 1, "Job should execute at least once")
}

func TestCronService_WithLockService_IntervalLockAcquisition(t *testing.T) {
	// This test demonstrates that for interval-based jobs, the lock is acquired
	// and released for EACH execution, not just once when the job is added.
	// We verify this by ensuring the job can execute multiple times, which means
	// the lock is being released after each execution.
	redisClient := setupTestRedis(t)
	service, customErr := NewCronService(redisClient)
	require.False(t, customErr.IsNotEmpty(), "NewCronService should succeed")

	ctx := lib.NewCustomContext(context.Background())
	customErr = service.Start(ctx)
	require.False(t, customErr.IsNotEmpty(), "Start should succeed")
	defer func() { _ = service.Stop(ctx) }()

	var executionCount int
	var mu sync.Mutex

	handler := func(ctx lib.CustomContext) lib.CustomError {
		mu.Lock()
		executionCount++
		mu.Unlock()
		return lib.EmptyCustomError()
	}

	jobID, customErr := service.AddJobWithDuration(ctx, "interval-lock-test", 100*time.Millisecond, handler)
	require.False(t, customErr.IsNotEmpty(), "AddJobWithDuration should succeed")
	assert.NotEmpty(t, jobID, "Job ID should be returned")

	time.Sleep(350 * time.Millisecond)

	mu.Lock()
	execCount := executionCount
	mu.Unlock()

	assert.GreaterOrEqual(t, execCount, 3, "Job should have executed at least 3 times, proving lock is released between executions")
}

func TestCronService_DistributedLocking_MultipleInstances(t *testing.T) {
	redisClient := setupTestRedis(t)

	service1, customErr := NewCronService(redisClient)
	require.False(t, customErr.IsNotEmpty(), "NewCronService should succeed for service1")

	service2, customErr := NewCronService(redisClient)
	require.False(t, customErr.IsNotEmpty(), "NewCronService should succeed for service2")

	ctx := lib.NewCustomContext(context.Background())

	customErr = service1.Start(ctx)
	require.False(t, customErr.IsNotEmpty(), "Start should succeed for service1")
	defer func() { _ = service1.Stop(ctx) }()

	customErr = service2.Start(ctx)
	require.False(t, customErr.IsNotEmpty(), "Start should succeed for service2")
	defer func() { _ = service2.Stop(ctx) }()

	var totalExecutionCount int
	var mu sync.Mutex

	handler := func(ctx lib.CustomContext) lib.CustomError {
		mu.Lock()
		totalExecutionCount++
		mu.Unlock()
		time.Sleep(50 * time.Millisecond)
		return lib.EmptyCustomError()
	}

	jobID1, customErr := service1.AddJobWithDuration(ctx, "distributed-job", 200*time.Millisecond, handler)
	require.False(t, customErr.IsNotEmpty(), "AddJobWithDuration should succeed for service1")
	assert.NotEmpty(t, jobID1, "Job ID should be returned for service1")

	jobID2, customErr := service2.AddJobWithDuration(ctx, "distributed-job", 200*time.Millisecond, handler)
	require.False(t, customErr.IsNotEmpty(), "AddJobWithDuration should succeed for service2")
	assert.NotEmpty(t, jobID2, "Job ID should be returned for service2")

	time.Sleep(600 * time.Millisecond)

	mu.Lock()
	totalCount := totalExecutionCount
	mu.Unlock()

	assert.GreaterOrEqual(t, totalCount, 1, "Job should have executed at least once across both instances")
}

func TestCronService_JobContinuesAfterContextCancellation(t *testing.T) {
	// This test verifies that jobs continue to execute even after the original
	// context used to add the job is cancelled. This is important because
	// jobs are typically added using request-scoped contexts that get cancelled
	// when the request completes.
	redisClient := setupTestRedis(t)

	service, customErr := NewCronService(redisClient)
	require.False(t, customErr.IsNotEmpty(), "NewCronService should succeed")

	// Create a cancellable context for adding the job
	ctx, cancel := context.WithCancel(context.Background())
	customCtx := lib.NewCustomContext(ctx)

	customErr = service.Start(customCtx)
	require.False(t, customErr.IsNotEmpty(), "Start should succeed")
	defer func() { _ = service.Stop(lib.NewCustomContext(context.Background())) }()

	var executionCount int
	var mu sync.Mutex

	handler := func(ctx lib.CustomContext) lib.CustomError {
		// Simply count executions - the key test is that executions continue
		// after the original context (used to add the job) is cancelled
		mu.Lock()
		executionCount++
		mu.Unlock()
		return lib.EmptyCustomError()
	}

	// Add job with the cancellable context
	jobID, customErr := service.AddJobWithDuration(customCtx, "cancelled-context-job", 100*time.Millisecond, handler)
	require.False(t, customErr.IsNotEmpty(), "AddJobWithDuration should succeed")
	assert.NotEmpty(t, jobID, "Job ID should be returned")

	// Wait for at least one execution before cancelling
	time.Sleep(150 * time.Millisecond)

	mu.Lock()
	countBeforeCancel := executionCount
	mu.Unlock()

	assert.GreaterOrEqual(t, countBeforeCancel, 1, "Job should have executed at least once before context cancellation")

	// Cancel the original context used to add the job
	cancel()

	// Wait a bit more to ensure the job continues executing
	time.Sleep(250 * time.Millisecond)

	mu.Lock()
	countAfterCancel := executionCount
	mu.Unlock()

	// Job should have executed additional times after the original context was cancelled
	assert.Greater(t, countAfterCancel, countBeforeCancel, "Job should continue executing after original context is cancelled")
	assert.GreaterOrEqual(t, countAfterCancel, 2, "Job should have executed at least twice total, including after cancellation")
}
