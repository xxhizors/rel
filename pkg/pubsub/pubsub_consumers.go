package pubsub

import (
	"context"
	"fmt"
	"time"

	"github.com/xxhizors/rel/pkg/lib"
	"github.com/xxhizors/rel/pkg/log"
)

// PubSubConsumerConfig configures a single Pub/Sub consumer
type PubSubConsumerConfig struct {
	// ID is a unique identifier for this consumer
	ID string
	// TopicName is the name of the Pub/Sub topic
	TopicName string
	// SubscriptionName is the name of the Pub/Sub subscription
	SubscriptionName string
	// Handler processes the messages received from the subscription
	Handler MessageHandler
	// AckDeadline is the acknowledgment deadline for messages
	AckDeadline time.Duration
	// EnableMessageOrdering enables message ordering for the subscription
	EnableMessageOrdering bool
}

// PubSubConsumerManager manages multiple Pub/Sub consumers
type PubSubConsumerManager struct {
	pubsubClient BasePubSub
	consumers    map[string]PubSubConsumerConfig
}

// NewPubSubConsumerManager creates a new Pub/Sub consumer manager
func NewPubSubConsumerManager(pubsubClient BasePubSub, consumerConfig []PubSubConsumerConfig) (*PubSubConsumerManager, error) {
	consumers, err := registerConsumers(consumerConfig)
	if err != nil {
		return nil, err
	}

	return &PubSubConsumerManager{
		pubsubClient: pubsubClient,
		consumers:    consumers,
	}, nil
}

// RegisterConsumer registers a new consumer with the manager
func registerConsumers(consumerConfig []PubSubConsumerConfig) (map[string]PubSubConsumerConfig, error) {
	consumers := make(map[string]PubSubConsumerConfig)
	for _, config := range consumerConfig {
		if config.ID == "" {
			return nil, fmt.Errorf("consumer ID is required")
		}
		if config.TopicName == "" {
			return nil, fmt.Errorf("topic name is required for consumer %s", config.ID)
		}
		if config.SubscriptionName == "" {
			return nil, fmt.Errorf("subscription name is required for consumer %s", config.ID)
		}
		if config.Handler == nil {
			return nil, fmt.Errorf("handler is required for consumer %s", config.ID)
		}
		if config.AckDeadline <= 0 {
			config.AckDeadline = 30 * time.Second
		}

		consumers[config.ID] = config
	}

	return consumers, nil
}

// StartAll starts all registered consumers
func (m *PubSubConsumerManager) StartAll() {
	for id, config := range m.consumers {
		log.InfoWithContext(context.Background(), fmt.Sprintf("Starting Pub/Sub consumer: %s", id))
		m.startConsumer(config)
	}
}

// StartConsumer starts a specific consumer by ID
func (m *PubSubConsumerManager) StartConsumer(id string) error {
	config, exists := m.consumers[id]
	if !exists {
		return fmt.Errorf("consumer %s not found", id)
	}
	m.startConsumer(config)
	return nil
}

func (m *PubSubConsumerManager) startConsumer(config PubSubConsumerConfig) {
	go func() {
		defer func() {
			if r := recover(); r != nil {
				log.ErrorWithContext(context.Background(), fmt.Sprintf("Panic recovered in Pub/Sub consumer %s: %v", config.ID, r))
				log.InfoWithContext(context.Background(), fmt.Sprintf("Restarting Pub/Sub consumer: %s", config.ID))
				m.startConsumer(config)
			}
		}()

		ctx := lib.NewCustomContext(context.Background())

		// Ensure topic and subscription exist before starting
		err := m.ensureTopicAndSubscriptionExist(ctx.Ctx, config)
		if err != nil {
			log.ErrorWithContext(ctx.Ctx, fmt.Sprintf("Failed to ensure topic/subscription exist for %s: %v", config.ID, err))
			return
		}

		// Multi-tenant support: inject tenant context from message attributes (same structure as SQS consumer)
		handler := func(ctx lib.CustomContext, message *PubSubMessage) lib.CustomError {
			tenantId := ""
			if message.Attributes != nil {
				if tid, ok := message.Attributes["tenant_id"]; ok && tid != "" {
					tenantId = tid
				}
			}

			tenantCtx := ctx
			if tenantId != "" {
				tenantCtx = lib.NewCustomContext(lib.WithTenantID(ctx.Ctx, tenantId))
			}

			var handlerErr lib.CustomError
			defer func() {
				if r := recover(); r != nil {
					log.ErrorWithContext(tenantCtx.Ctx, fmt.Sprintf("Panic recovered in message handler for consumer %s (tenant: %s): %v", config.ID, tenantId, r))
					handlerErr = lib.NewCustomErrorWithError(tenantCtx, lib.ErrorCodeInvalidRequest, fmt.Sprintf("panic recovered: %v", r))
				}
			}()
			log.InfoWithContext(tenantCtx.Ctx, fmt.Sprintf("Consumer %s (tenant: %s): Processing message ID=%s from subscription", config.ID, tenantId, message.ID))
			handlerErr = config.Handler.HandleMessage(tenantCtx, message)

			if handlerErr.IsNotEmpty() {
				log.ErrorWithContext(tenantCtx.Ctx, fmt.Sprintf("Consumer %s (tenant: %s): Error handling message: %v", config.ID, tenantId, handlerErr))
				return handlerErr
			}
			log.InfoWithContext(tenantCtx.Ctx, fmt.Sprintf("Consumer %s (tenant: %s): Successfully processed message ID=%s", config.ID, tenantId, message.ID))
			return lib.EmptyCustomError()
		}
		err = m.pubsubClient.Subscribe(ctx.Ctx, config.SubscriptionName, messageHandlerFunc(handler))
		if err != nil {
			log.ErrorWithContext(ctx.Ctx, fmt.Sprintf("Failed to start subscription %s: %v", config.SubscriptionName, err))
		}
	}()
}

// messageHandlerFunc adapts a function to the MessageHandler interface
type messageHandlerFunc func(lib.CustomContext, *PubSubMessage) lib.CustomError

func (f messageHandlerFunc) HandleMessage(ctx lib.CustomContext, message *PubSubMessage) lib.CustomError {
	return f(ctx, message)
}

// ensureTopicAndSubscriptionExist creates topic and subscription if they don't exist
func (m *PubSubConsumerManager) ensureTopicAndSubscriptionExist(ctx context.Context, config PubSubConsumerConfig) error {
	// Create topic if it doesn't exist
	err := m.pubsubClient.CreateTopic(ctx, config.TopicName)
	if err != nil {
		return fmt.Errorf("failed to create topic %s: %w", config.TopicName, err)
	}

	// Create subscription if it doesn't exist
	subscriptionConfig := SubscriptionConfig{
		AckDeadline:           config.AckDeadline,
		EnableMessageOrdering: config.EnableMessageOrdering,
	}

	err = m.pubsubClient.CreateSubscription(ctx, config.SubscriptionName, config.TopicName, subscriptionConfig)
	if err != nil {
		return fmt.Errorf("failed to create subscription %s: %w", config.SubscriptionName, err)
	}

	log.InfoWithContext(ctx, fmt.Sprintf("Ensured topic %s and subscription %s exist", config.TopicName, config.SubscriptionName))
	return nil
}

// LogMessageHandler is a simple handler that logs all received messages.
// Useful for debugging and testing.
type LogMessageHandler struct{}

// NewLogMessageHandler creates a new LogMessageHandler
func NewLogMessageHandler() *LogMessageHandler {
	return &LogMessageHandler{}
}

// HandleMessage logs the received message
func (h *LogMessageHandler) HandleMessage(ctx context.Context, message *PubSubMessage) error {
	log.InfoWithContext(ctx, fmt.Sprintf("Received Pub/Sub message: ID=%s, Data=%s, Attributes=%v",
		message.ID, string(message.Data), message.Attributes))
	return nil
}
