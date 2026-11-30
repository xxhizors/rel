package lock

import (
	"fmt"
	"time"

	"github.com/bsm/redislock"

	"github.com/xxhizors/rel/pkg/lib"
	"github.com/xxhizors/rel/pkg/redis"
)

type RedisLock struct {
	lock *redislock.Lock
}

func (l *RedisLock) Release(ctx lib.CustomContext) (bool, lib.CustomError) {
	err := l.lock.Release(ctx.Ctx)
	if err != nil {
		return false, lib.NewCustomError(ctx, lib.ErrorCodeRedisLockError, err)
	}

	return true, lib.EmptyCustomError()
}

type RedisLockService struct {
	redisClient *redis.Redis
}

func NewRedisLockService(redisClient *redis.Redis) *RedisLockService {
	return &RedisLockService{redisClient: redisClient}
}

func (s *RedisLockService) Lock(ctx lib.CustomContext, key string, expiration time.Duration) (Lock, lib.CustomError) {
	tenantId, ok := lib.GetTenantID(ctx.Ctx)
	if !ok {
		tenantId = "default"
	}
	lockKey := fmt.Sprintf("%s:lock:%s", tenantId, key)
	locker := redislock.New(s.redisClient.Client)

	if expiration.Seconds() == 0 {
		return nil, lib.NewCustomErrorWithError(ctx, lib.ErrorCodeRedisLockError, "expiration cannot be 0")
	}

	lock, err := locker.Obtain(ctx.Ctx, lockKey, expiration, nil)
	if err == redislock.ErrNotObtained {
		return nil, lib.NewCustomErrorWithError(ctx, lib.ErrorCodeRedisLockError, "lock could not be obtained for key: "+key)
	} else if err != nil {
		return nil, lib.NewCustomError(ctx, lib.ErrorCodeRedisLockError, err)
	}

	return &RedisLock{lock: lock}, lib.EmptyCustomError()
}

func (s *RedisLockService) BatchLock(ctx lib.CustomContext, keys []string, expiration time.Duration) ([]Lock, lib.CustomError) {
	locks := []Lock{}
	for _, key := range keys {
		lock, err := s.Lock(ctx, key, expiration)
		if err.IsNotEmpty() {
			// Release all previously acquired locks before returning error
			for _, acquiredLock := range locks {
				acquiredLock.Release(ctx) // Best effort release, ignore errors during cleanup
			}
			return nil, err
		}
		locks = append(locks, lock)
	}
	return locks, lib.EmptyCustomError()
}

func (s *RedisLockService) Unlock(ctx lib.CustomContext, lock Lock) (bool, lib.CustomError) {
	released, err := lock.Release(ctx)
	if err.IsNotEmpty() {
		return false, err
	}

	return released, lib.EmptyCustomError()
}

func (s *RedisLockService) BatchUnlock(ctx lib.CustomContext, locks []Lock) (bool, lib.CustomError) {
	for _, lock := range locks {
		if lock == nil {
			continue // Skip nil locks that couldn't be acquired
		}
		_, err := s.Unlock(ctx, lock)
		if err.IsNotEmpty() {
			return false, err
		}
	}
	return true, lib.EmptyCustomError()
}

func (s *RedisLockService) GlobalLock(ctx lib.CustomContext, key string, expiration time.Duration) (bool, lib.CustomError) {
	tenantId, ok := lib.GetTenantID(ctx.Ctx)
	if !ok {
		tenantId = "default"
	}
	lockKey := fmt.Sprintf("%s:lock:%s", tenantId, key)

	if expiration.Seconds() == 0 {
		return false, lib.NewCustomErrorWithError(ctx, lib.ErrorCodeRedisLockError, "expiration cannot be 0")
	}

	success, err := s.redisClient.SetWithNX(ctx.Ctx, lockKey, 1, expiration)
	if err != nil {
		return false, lib.NewCustomError(ctx, lib.ErrorCodeRedisLockError, err)
	}
	return success, lib.EmptyCustomError()
}

func (s *RedisLockService) GlobalUnlock(ctx lib.CustomContext, key string) (bool, lib.CustomError) {
	tenantId, ok := lib.GetTenantID(ctx.Ctx)
	if !ok {
		tenantId = "default"
	}
	lockKey := fmt.Sprintf("%s:lock:%s", tenantId, key)
	err := s.redisClient.Delete(ctx.Ctx, lockKey)
	if err != nil {
		return false, lib.NewCustomError(ctx, lib.ErrorCodeRedisLockError, err)
	}

	return true, lib.EmptyCustomError()
}
