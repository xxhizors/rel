package sqs

import (
	"context"
	"fmt"
	"strings"

	"github.com/google/uuid"

	"github.com/xxhizors/rel/pkg/lib"
	"github.com/xxhizors/rel/pkg/log"
)

// SQSMessageHandler defines the interface for handling SQS messages.
// Implement this interface to create custom message handlers.
type SQSMessageHandler interface {
	HandleMessages(ctx lib.CustomContext, messages []Message) (successMessages []Message, err lib.CustomError)
}

// SQSConsumerConfig configures a single SQS consumer
type SQSConsumerConfig struct {
	// ID is a unique identifier for this consumer
	ID string
	// QueueURL is the URL of the SQS queue to consume from
	QueueURL string
	// Handler processes the messages received from the queue
	Handler SQSMessageHandler
	// MaxMessages is the maximum number of messages to receive in a single poll (1-10)
	MaxMessages int
	// WaitTimeSeconds is the long polling wait time in seconds (0-20)
	WaitTimeSeconds int
	// Instances is the number of instances of the consumer to run concurrently (1-10)
	Instances int
}

// SQSConsumerManager manages multiple SQS consumers
type SQSConsumerManager struct {
	sqsClient BaseSQS
	consumers map[string]SQSConsumerConfig
}

// NewSQSConsumerManager creates a new SQS consumer manager
func NewSQSConsumerManager(sqsClient BaseSQS, consumerConfig []SQSConsumerConfig) (*SQSConsumerManager, error) {
	consumers, err := registerConsumers(consumerConfig)
	if err != nil {
		return nil, err
	}

	return &SQSConsumerManager{
		sqsClient: sqsClient,
		consumers: consumers,
	}, nil
}

func registerConsumers(consumerConfig []SQSConsumerConfig) (map[string]SQSConsumerConfig, error) {
	consumers := make(map[string]SQSConsumerConfig)
	for _, config := range consumerConfig {
		if config.ID == "" {
			return nil, fmt.Errorf("consumer ID is required")
		}
		if config.QueueURL == "" {
			return nil, fmt.Errorf("queue URL is required for consumer %s", config.ID)
		}
		if config.Handler == nil {
			return nil, fmt.Errorf("handler is required for consumer %s", config.ID)
		}
		if config.MaxMessages <= 0 || config.MaxMessages > 10 {
			config.MaxMessages = 10
		}
		if config.WaitTimeSeconds < 0 || config.WaitTimeSeconds > 20 {
			config.WaitTimeSeconds = 10
		}
		if config.Instances <= 0 {
			config.Instances = 1
		}
		if config.Instances > 10 {
			config.Instances = 10
		}

		consumers[config.ID] = config
	}

	return consumers, nil
}

// StartAll starts all registered consumers
func (m *SQSConsumerManager) StartAll() {
	for id, config := range m.consumers {
		log.InfoWithContext(context.Background(), fmt.Sprintf("Starting consumer: %s", id))
		m.startConsumer(config)
	}
}

// StartConsumer starts a specific consumer by ID
func (m *SQSConsumerManager) StartConsumer(id string) error {
	config, exists := m.consumers[id]
	if !exists {
		return fmt.Errorf("consumer %s not found", id)
	}
	m.startConsumer(config)
	return nil
}

func (m *SQSConsumerManager) startConsumer(config SQSConsumerConfig) {
	if config.QueueURL == "" {
		log.ErrorWithContext(context.Background(), fmt.Sprintf("SQS consumer %s not started: queue URL is empty", config.ID))
		return
	}

	log.InfoWithContext(context.Background(), fmt.Sprintf("Starting SQS consumer %s with queue URL: %s", config.ID, config.QueueURL))
	for i := 0; i < config.Instances; i++ {
		go func() {
			defer func() {
				if r := recover(); r != nil {
					log.ErrorWithContext(context.Background(), fmt.Sprintf("Panic recovered in SQS consumer %s: %v", config.ID, r))
					// Restart the consumer after panic recovery
					log.InfoWithContext(context.Background(), fmt.Sprintf("Restarting SQS consumer: %s", config.ID))
					m.startConsumer(config)
				}
			}()

			for {
				ctx := lib.NewCustomContext(context.Background())
				ctx = ctx.WithTraceID(uuid.New().String())
				messages, err := m.sqsClient.ReceiveMessage(ctx.Ctx, config.QueueURL, config.MaxMessages, config.WaitTimeSeconds)
				if err != nil {
					if strings.Contains(err.Error(), "queue does not exist") || strings.Contains(err.Error(), "404") {
						log.ErrorWithContext(ctx.Ctx, fmt.Sprintf("Queue does not exist or not accessible for url: %s. Error: %v", config.QueueURL, err))
						return
					}
					log.ErrorWithContext(ctx.Ctx, fmt.Sprintf("Error receiving message from queue %s: %v", config.QueueURL, err))
					continue
				}

				if len(messages) == 0 {
					continue
				}

				// Segregate messages by tenant_id for multi-tenant support
				messagesByTenant := make(map[string][]Message)
				for _, message := range messages {
					tenantId := ""
					if message.MessageAttributes != nil {
						if tid, ok := message.MessageAttributes["tenant_id"]; ok && tid != "" {
							tenantId = tid
						}
					}
					messagesByTenant[tenantId] = append(messagesByTenant[tenantId], message)
				}

				// Process messages grouped by tenant
				var allSuccessMessages []Message
				var allErrors []lib.CustomError

				for tenantId, tenantMessages := range messagesByTenant {
					tenantCtx := ctx
					if tenantId != "" {
						// Create tenant-specific context
						tenantCtx = lib.NewCustomContext(lib.WithTenantID(ctx.Ctx, tenantId))
					}

					// Wrap handler call with panic recovery
					var successMessages []Message
					var handlerErr lib.CustomError
					func() {
						defer func() {
							if r := recover(); r != nil {
								log.ErrorWithContext(tenantCtx.Ctx, fmt.Sprintf("Panic recovered in message handler for consumer %s (tenant: %s): %v", config.ID, tenantId, r))
								handlerErr = lib.NewCustomErrorWithError(tenantCtx, lib.ErrorCodeInvalidRequest, fmt.Sprintf("panic recovered: %v", r))
							}
						}()
						log.InfoWithContext(tenantCtx.Ctx, fmt.Sprintf("Consumer %s (tenant: %s): Processing %d message(s) from queue %s", config.ID, tenantId, len(tenantMessages), config.QueueURL))
						successMessages, handlerErr = config.Handler.HandleMessages(tenantCtx, tenantMessages)
					}()

					if handlerErr.IsNotEmpty() {
						log.ErrorWithContext(tenantCtx.Ctx, fmt.Sprintf("Consumer %s (tenant: %s): Error handling messages: %v", config.ID, tenantId, handlerErr))
						allErrors = append(allErrors, handlerErr)
					} else if len(successMessages) > 0 {
						log.InfoWithContext(tenantCtx.Ctx, fmt.Sprintf("Consumer %s (tenant: %s): Successfully processed %d message(s)", config.ID, tenantId, len(successMessages)))
						allSuccessMessages = append(allSuccessMessages, successMessages...)
					}
				}

				// Delete successfully processed messages
				for _, message := range allSuccessMessages {
					err = m.sqsClient.DeleteMessage(ctx.Ctx, config.QueueURL, message.ReceiptHandle)
					if err != nil {
						log.ErrorWithContext(ctx.Ctx, fmt.Sprintf("Error deleting message: %v", err))
					}
				}

				// Log summary if there were errors
				if len(allErrors) > 0 {
					log.ErrorWithContext(ctx.Ctx, fmt.Sprintf("Consumer %s: Completed processing with %d error(s) across %d tenant(s)", config.ID, len(allErrors), len(messagesByTenant)))
				}
			}
		}()
	}
}

// LogMessageHandler is a simple handler that logs all received messages.
// Useful for debugging and testing.
type LogMessageHandler struct{}

// NewLogMessageHandler creates a new LogMessageHandler
func NewLogMessageHandler() *LogMessageHandler {
	return &LogMessageHandler{}
}

// HandleMessages logs all received messages and returns them as successfully processed
func (h *LogMessageHandler) HandleMessages(ctx lib.CustomContext, messages []Message) (successMessages []Message, err lib.CustomError) {
	for _, message := range messages {
		log.InfoWithContext(ctx.Ctx, fmt.Sprintf("Received message: %v", message))
	}
	return messages, lib.EmptyCustomError()
}
