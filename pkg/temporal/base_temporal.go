package temporal

import (
	"context"
	"time"
)

type BaseTemporal interface {
	// Connection Management
	Connect(ctx context.Context) error
	Close() error
	Ping(ctx context.Context) error

	// Worker Management
	StartWorker(taskQueue string, workflows []interface{}, activities []interface{}) error
	StopWorker() error

	// Workflow/Activity Registration
	RegisterWorkflow(workflow interface{}) error
	RegisterActivity(activity interface{}) error

	// Workflow Execution
	ExecuteWorkflow(ctx context.Context, options *WorkflowOptions, workflow interface{}, args ...interface{}) (WorkflowRun, error)
}

// WorkflowOptions holds options for starting a workflow
// This is a simplified version; expand as needed
// (e.g., add CronSchedule, RetryPolicy, etc.)
type WorkflowOptions struct {
	ID        string
	TaskQueue string
	Timeout   time.Duration
}

// WorkflowRun represents a running workflow instance
// This is a simplified version; expand as needed
type WorkflowRun interface {
	GetID() string
	GetRunID() string
	Get(ctx context.Context, valuePtr interface{}) error
}

// TemporalConfig holds configuration for Temporal connection
type TemporalConfig struct {
	HostPort  string
	Namespace string
	Timeout   time.Duration
}
