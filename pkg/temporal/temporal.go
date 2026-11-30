package temporal

import (
	"context"
	"errors"
	"fmt"
	"sync"

	workflowservice "go.temporal.io/api/workflowservice/v1"
	temporalClient "go.temporal.io/sdk/client"
	"go.temporal.io/sdk/worker"
)

// TemporalAdapter implements BaseTemporal using the Temporal Go SDK
// It manages the client and worker lifecycle
type TemporalAdapter struct {
	config   *TemporalConfig
	client   temporalClient.Client
	worker   worker.Worker
	workerMu sync.Mutex
}

// NewTemporalAdapter creates a new TemporalAdapter with the given config
func NewTemporalAdapter(config *TemporalConfig) *TemporalAdapter {
	return &TemporalAdapter{config: config}
}

// Connect establishes a connection to the Temporal server
func (t *TemporalAdapter) Connect(ctx context.Context) error {
	if t.client != nil {
		return nil // already connected
	}
	c, err := temporalClient.Dial(temporalClient.Options{
		HostPort:  t.config.HostPort,
		Namespace: t.config.Namespace,
	})
	if err != nil {
		return fmt.Errorf("failed to connect to Temporal: %w", err)
	}
	t.client = c
	return nil
}

// Close closes the Temporal client and stops the worker if running
func (t *TemporalAdapter) Close() error {
	t.workerMu.Lock()
	defer t.workerMu.Unlock()
	if t.worker != nil {
		t.worker.Stop()
		t.worker = nil
	}
	if t.client != nil {
		t.client.Close()
		t.client = nil
		return nil
	}
	return nil
}

// Ping checks the connection to the Temporal server
func (t *TemporalAdapter) Ping(ctx context.Context) error {
	if t.client == nil {
		return errors.New("temporal client not connected")
	}
	// List namespaces as a simple ping
	_, err := t.client.WorkflowService().ListNamespaces(ctx, &workflowservice.ListNamespacesRequest{PageSize: 1})
	return err
}

// StartWorker starts a Temporal worker for the given task queue, registering workflows and activities
func (t *TemporalAdapter) StartWorker(taskQueue string, workflows []interface{}, activities []interface{}) error {
	t.workerMu.Lock()
	defer t.workerMu.Unlock()
	if t.client == nil {
		return errors.New("temporal client not connected")
	}
	if t.worker != nil {
		return errors.New("temporal worker already running")
	}
	w := worker.New(t.client, taskQueue, worker.Options{})
	for _, wf := range workflows {
		w.RegisterWorkflow(wf)
	}
	for _, act := range activities {
		w.RegisterActivity(act)
	}
	t.worker = w
	// Start worker in a goroutine
	go func() {
		_ = w.Run(nil) // blocks until Stop is called
	}()
	return nil
}

// StopWorker stops the running Temporal worker
func (t *TemporalAdapter) StopWorker() error {
	t.workerMu.Lock()
	defer t.workerMu.Unlock()
	if t.worker != nil {
		t.worker.Stop()
		t.worker = nil
	}
	return nil
}

// RegisterWorkflow registers a workflow with the worker (must be called before StartWorker)
func (t *TemporalAdapter) RegisterWorkflow(workflow interface{}) error {
	t.workerMu.Lock()
	defer t.workerMu.Unlock()
	if t.worker == nil {
		return errors.New("temporal worker not started")
	}
	t.worker.RegisterWorkflow(workflow)
	return nil
}

// RegisterActivity registers an activity with the worker (must be called before StartWorker)
func (t *TemporalAdapter) RegisterActivity(activity interface{}) error {
	t.workerMu.Lock()
	defer t.workerMu.Unlock()
	if t.worker == nil {
		return errors.New("temporal worker not started")
	}
	t.worker.RegisterActivity(activity)
	return nil
}

// ExecuteWorkflow starts a workflow execution and returns a WorkflowRun
func (t *TemporalAdapter) ExecuteWorkflow(ctx context.Context, options *WorkflowOptions, workflow interface{}, args ...interface{}) (WorkflowRun, error) {
	if t.client == nil {
		return nil, errors.New("temporal client not connected")
	}
	startOpts := temporalClient.StartWorkflowOptions{
		ID:                       options.ID,
		TaskQueue:                options.TaskQueue,
		WorkflowExecutionTimeout: options.Timeout,
	}
	we, err := t.client.ExecuteWorkflow(ctx, startOpts, workflow, args...)
	if err != nil {
		return nil, err
	}
	return &temporalWorkflowRun{we}, nil
}

// temporalWorkflowRun implements WorkflowRun for the Temporal Go SDK
type temporalWorkflowRun struct {
	we temporalClient.WorkflowRun
}

func (t *temporalWorkflowRun) GetID() string {
	return t.we.GetID()
}

func (t *temporalWorkflowRun) GetRunID() string {
	return t.we.GetRunID()
}

func (t *temporalWorkflowRun) Get(ctx context.Context, valuePtr interface{}) error {
	return t.we.Get(ctx, valuePtr)
}
