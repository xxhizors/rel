package cron

import (
	"context"
	"fmt"
	"runtime"
	"time"

	"github.com/xxhizors/rel/pkg/lib"
	"github.com/xxhizors/rel/pkg/log"
	"github.com/xxhizors/rel/pkg/redis"
	redislock "github.com/go-co-op/gocron-redis-lock/v2"
	"github.com/go-co-op/gocron/v2"
	"github.com/google/uuid"
	"go.uber.org/zap"
)

// CronService implements BaseCronService using gocron/v2
type CronService struct {
	scheduler gocron.Scheduler
	running   bool
	shutdown  bool
}

// NewCronService creates a new cron service instance with distributed locking with redis client
func NewCronService(redisClient *redis.Redis) (*CronService, lib.CustomError) {
	if redisClient == nil {
		return nil, lib.NewCustomError(lib.NewCustomContext(context.Background()), lib.ErrorCodeInvalidRequest, fmt.Errorf("redis client cannot be nil"))
	}
	locker, err := redislock.NewRedisLocker(redisClient.Client, redislock.WithTries(1))
	if err != nil {
		return nil, lib.NewCustomError(lib.NewCustomContext(context.Background()), lib.ErrorCodeInternalServerError, fmt.Errorf("failed to create Redis locker: %w", err))
	}
	scheduler, err := gocron.NewScheduler(gocron.WithDistributedLocker(locker))
	if err != nil {
		return nil, lib.NewCustomError(lib.NewCustomContext(context.Background()), lib.ErrorCodeInternalServerError, fmt.Errorf("failed to create scheduler: %w", err))
	}

	return &CronService{
		scheduler: scheduler,
		running:   false,
		shutdown:  false,
	}, lib.EmptyCustomError()
}

// Start starts the cron scheduler
func (c *CronService) Start(ctx lib.CustomContext) lib.CustomError {
	if c.shutdown {
		return lib.NewCustomErrorWithError(ctx, lib.ErrorCodeInvalidRequest, "scheduler has been shutdown and cannot be restarted")
	}
	if c.running {
		return lib.NewCustomErrorWithError(ctx, lib.ErrorCodeInvalidRequest, "scheduler is already running")
	}

	log.InfoWithContext(ctx.Ctx, "Starting cron scheduler")
	c.scheduler.Start()
	c.running = true
	log.InfoWithContext(ctx.Ctx, "Cron scheduler started successfully")
	return lib.EmptyCustomError()
}

// Stop gracefully stops the cron scheduler
func (c *CronService) Stop(ctx lib.CustomContext) lib.CustomError {
	if !c.running {
		return lib.NewCustomErrorWithError(ctx, lib.ErrorCodeInvalidRequest, "scheduler is not running")
	}

	log.InfoWithContext(ctx.Ctx, "Stopping cron scheduler")
	err := c.scheduler.Shutdown()
	if err != nil {
		return lib.NewCustomError(ctx, lib.ErrorCodeInternalServerError, fmt.Errorf("failed to stop scheduler: %w", err))
	}

	c.running = false
	c.shutdown = true
	log.InfoWithContext(ctx.Ctx, "Cron scheduler stopped successfully")
	return lib.EmptyCustomError()
}

// addJob adds a job to the cron scheduler.
func (c *CronService) addJob(ctx lib.CustomContext, name JobName, jobDef interface{}, handler JobHandler) (JobID, lib.CustomError) {
	if c.shutdown {
		return "", lib.NewCustomErrorWithError(ctx, lib.ErrorCodeInvalidRequest, "scheduler has been shutdown and cannot accept new jobs")
	}
	if handler == nil {
		return "", lib.NewCustomErrorWithError(ctx, lib.ErrorCodeInvalidRequest, fmt.Sprintf("handler cannot be nil for job %s", name))
	}

	gocronJobDef, ok := jobDef.(gocron.JobDefinition)
	if !ok {
		return "", lib.NewCustomErrorWithError(ctx, lib.ErrorCodeInvalidRequest, fmt.Sprintf("invalid job definition type for job %s", name))
	}

	jobName := string(name)

	job, err := c.scheduler.NewJob(
		gocronJobDef,
		gocron.NewTask(func(ctx context.Context) {
			customCtx := lib.NewCustomContext(ctx)
			customCtx = customCtx.WithTraceID(uuid.New().String())
			defer func() {
				if r := recover(); r != nil {
					stack := make([]byte, 4096)
					stackSize := runtime.Stack(stack, false)
					log.ErrorWithContext(customCtx.Ctx, "Cron job panic recovered",
						zap.String("job_name", jobName),
						zap.Any("panic", r),
						zap.String("stack", string(stack[:stackSize])),
					)
				}
			}()
			handlerErr := handler(customCtx)
			if handlerErr.IsNotEmpty() {
				log.ErrorWithContext(customCtx.Ctx, fmt.Sprintf("Cron job execution failed for job_name=%s: %s", jobName, handlerErr.Error.Error()))
			}
		}),
		gocron.WithName(jobName),
		gocron.WithContext(context.Background()),
	)
	if err != nil {
		return "", lib.NewCustomError(ctx, lib.ErrorCodeInternalServerError, fmt.Errorf("failed to add job %s: %w", name, err))
	}

	jobID := JobID(job.ID().String())
	log.InfoWithContext(ctx.Ctx, fmt.Sprintf("Cron job added: job_name=%s, job_id=%s", jobName, string(jobID)))

	return jobID, lib.EmptyCustomError()
}

// AddJobWithDuration adds a job that runs at a fixed interval
func (c *CronService) AddJobWithDuration(ctx lib.CustomContext, name JobName, duration time.Duration, handler JobHandler) (JobID, lib.CustomError) {
	jobDef := gocron.DurationJob(duration)
	return c.addJob(ctx, name, jobDef, handler)
}

// AddJobWithCronExpression adds a job using a cron expression
func (c *CronService) AddJobWithCronExpression(ctx lib.CustomContext, name JobName, cronExpr string, withSeconds bool, handler JobHandler) (JobID, lib.CustomError) {
	jobDef := gocron.CronJob(cronExpr, withSeconds)
	return c.addJob(ctx, name, jobDef, handler)
}

// IsRunning returns whether the scheduler is currently running
func (c *CronService) IsRunning(ctx lib.CustomContext) bool {
	return c.running
}
