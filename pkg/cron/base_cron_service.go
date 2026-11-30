package cron

import (
	"time"

	"github.com/xxhizors/rel/pkg/lib"
)

// This is a user-defined job name to identify jobs in the application.
type JobName string

// JobID represents the unique identifier returned by the scheduler for a job.
type JobID string

// JobHandler defines the function signature for a cron job handler.
type JobHandler func(ctx lib.CustomContext) lib.CustomError

// BaseCronService defines the interface for cron job scheduling.
type BaseCronService interface {
	// Start starts the cron scheduler.
	Start(ctx lib.CustomContext) lib.CustomError

	// Stop gracefully stops the cron scheduler.
	Stop(ctx lib.CustomContext) lib.CustomError

	// AddJobWithDuration adds a job that runs at a fixed interval.
	AddJobWithDuration(ctx lib.CustomContext, name JobName, duration time.Duration, handler JobHandler) (JobID, lib.CustomError)

	// AddJobWithCronExpression adds a job using a cron expression.
	AddJobWithCronExpression(ctx lib.CustomContext, name JobName, cronExpr string, withSeconds bool, handler JobHandler) (JobID, lib.CustomError)

	// IsRunning returns whether the scheduler is currently running.
	IsRunning(ctx lib.CustomContext) bool
}
