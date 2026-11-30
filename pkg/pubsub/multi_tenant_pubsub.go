package pubsub

import (
	"context"
	"errors"

	"github.com/xxhizors/rel/pkg/lib"
)

// MultiTenantPubSub wraps PubSub to provide multi-tenant support by automatically
// adding tenant_id to message attributes when publishing.
// Message attributes (including tenant_id) are always delivered by Pub/Sub on receive.
var _ BasePubSub = (*MultiTenantPubSub)(nil)

type MultiTenantPubSub struct {
	pubsub *PubSub
}

func NewMultiTenantPubSub(pubsub *PubSub) *MultiTenantPubSub {
	return &MultiTenantPubSub{pubsub: pubsub}
}

// Connect establishes connection to Pub/Sub
func (p *MultiTenantPubSub) Connect(ctx context.Context) error {
	return p.pubsub.Connect(ctx)
}

// Close closes the Pub/Sub connection
func (p *MultiTenantPubSub) Close() error {
	return p.pubsub.Close()
}

// Ping tests the connection to Pub/Sub
func (p *MultiTenantPubSub) Ping(ctx context.Context) error {
	return p.pubsub.Ping(ctx)
}

// PublishMessage publishes a single message with tenant_id from context
func (p *MultiTenantPubSub) PublishMessage(ctx context.Context, topicName string, messageRequest MessageRequest) (string, error) {
	tenantID, ok := lib.GetTenantID(ctx)
	if !ok {
		return "", errors.New("tenant ID not found in context")
	}

	requestCopy := MessageRequest{
		Data:        messageRequest.Data,
		OrderingKey: messageRequest.OrderingKey,
		Attributes:  make(map[string]string),
	}
	if len(messageRequest.Attributes) > 0 {
		for k, v := range messageRequest.Attributes {
			requestCopy.Attributes[k] = v
		}
	}
	requestCopy.Attributes["tenant_id"] = tenantID

	return p.pubsub.PublishMessage(ctx, topicName, requestCopy)
}

// PublishMessageAsync queues a message with tenant_id from context; see PubSub.PublishMessageAsync.
func (p *MultiTenantPubSub) PublishMessageAsync(ctx context.Context, topicName string, messageRequest MessageRequest) (PublishFuture, error) {
	tenantID, ok := lib.GetTenantID(ctx)
	if !ok {
		return nil, errors.New("tenant ID not found in context")
	}

	requestCopy := MessageRequest{
		Data:        messageRequest.Data,
		OrderingKey: messageRequest.OrderingKey,
		Attributes:  make(map[string]string),
	}
	if len(messageRequest.Attributes) > 0 {
		for k, v := range messageRequest.Attributes {
			requestCopy.Attributes[k] = v
		}
	}
	requestCopy.Attributes["tenant_id"] = tenantID

	return p.pubsub.PublishMessageAsync(ctx, topicName, requestCopy)
}

// PublishMessageBatch publishes multiple messages with tenant_id from context
func (p *MultiTenantPubSub) PublishMessageBatch(ctx context.Context, topicName string, messages []MessageRequest) ([]MessageResult, error) {
	tenantID, ok := lib.GetTenantID(ctx)
	if !ok {
		return nil, errors.New("tenant ID not found in context")
	}

	messagesCopy := make([]MessageRequest, len(messages))
	for i, msg := range messages {
		messagesCopy[i] = MessageRequest{
			Data:        msg.Data,
			OrderingKey: msg.OrderingKey,
			Attributes:  make(map[string]string),
		}
		if len(msg.Attributes) > 0 {
			for k, v := range msg.Attributes {
				messagesCopy[i].Attributes[k] = v
			}
		}
		messagesCopy[i].Attributes["tenant_id"] = tenantID
	}

	return p.pubsub.PublishMessageBatch(ctx, topicName, messagesCopy)
}

// PublishMessageBatchAsync queues messages with tenant_id from context; see PubSub.PublishMessageBatchAsync.
func (p *MultiTenantPubSub) PublishMessageBatchAsync(ctx context.Context, topicName string, messages []MessageRequest) ([]PublishFuture, error) {
	tenantID, ok := lib.GetTenantID(ctx)
	if !ok {
		return nil, errors.New("tenant ID not found in context")
	}

	messagesCopy := make([]MessageRequest, len(messages))
	for i, msg := range messages {
		messagesCopy[i] = MessageRequest{
			Data:        msg.Data,
			OrderingKey: msg.OrderingKey,
			Attributes:  make(map[string]string),
		}
		if len(msg.Attributes) > 0 {
			for k, v := range msg.Attributes {
				messagesCopy[i].Attributes[k] = v
			}
		}
		messagesCopy[i].Attributes["tenant_id"] = tenantID
	}

	return p.pubsub.PublishMessageBatchAsync(ctx, topicName, messagesCopy)
}

// Subscribe subscribes to a subscription; message attributes (including tenant_id) are always delivered
func (p *MultiTenantPubSub) Subscribe(ctx context.Context, subscriptionName string, handler MessageHandler) error {
	return p.pubsub.Subscribe(ctx, subscriptionName, handler)
}

// CreateTopic creates a new topic
func (p *MultiTenantPubSub) CreateTopic(ctx context.Context, topicName string) error {
	return p.pubsub.CreateTopic(ctx, topicName)
}

// DeleteTopic deletes a topic
func (p *MultiTenantPubSub) DeleteTopic(ctx context.Context, topicName string) error {
	return p.pubsub.DeleteTopic(ctx, topicName)
}

// CreateSubscription creates a subscription
func (p *MultiTenantPubSub) CreateSubscription(ctx context.Context, subscriptionName, topicName string, config SubscriptionConfig) error {
	return p.pubsub.CreateSubscription(ctx, subscriptionName, topicName, config)
}

// DeleteSubscription deletes a subscription
func (p *MultiTenantPubSub) DeleteSubscription(ctx context.Context, subscriptionName string) error {
	return p.pubsub.DeleteSubscription(ctx, subscriptionName)
}

// ListTopics lists all topics
func (p *MultiTenantPubSub) ListTopics(ctx context.Context) ([]string, error) {
	return p.pubsub.ListTopics(ctx)
}

// ListSubscriptions lists all subscriptions
func (p *MultiTenantPubSub) ListSubscriptions(ctx context.Context) ([]string, error) {
	return p.pubsub.ListSubscriptions(ctx)
}
