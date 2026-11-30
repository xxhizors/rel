package lock

import (
	"time"

	"github.com/xxhizors/rel/pkg/lib"
)

type Lock interface {
	Release(ctx lib.CustomContext) (bool, lib.CustomError)
}

type BaseLockService interface {
	Lock(ctx lib.CustomContext, key string, expiration time.Duration) (Lock, lib.CustomError)
	GlobalLock(ctx lib.CustomContext, key string, expiration time.Duration) (bool, lib.CustomError)
	GlobalUnlock(ctx lib.CustomContext, key string) (bool, lib.CustomError)
	BatchLock(ctx lib.CustomContext, keys []string, expiration time.Duration) ([]Lock, lib.CustomError)
	Unlock(ctx lib.CustomContext, lock Lock) (bool, lib.CustomError)
	BatchUnlock(ctx lib.CustomContext, locks []Lock) (bool, lib.CustomError)
}
