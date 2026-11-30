package pubsub

import (
	"context"
	"time"

	"github.com/xxhizors/rel/pkg/lib"
)

// PublishFuture is the completion handle for an asynchronous publish. The publish is
// queued when PublishMessageAsync / PublishMessageBatchAsync returns; call Get when you
// need the server-assigned message ID or must observe a publish error. Omitting Get
// avoids blocking on the Pub/Sub round trip and is appropriate when fire-and-forget is
// acceptable (still call Topic.Stop / client Close before exit so buffered publishes flush).
type PublishFuture interface {
	Get(ctx context.Context) (string, error)
}

// BasePubSub defines the interface for Google Cloud Pub/Sub operations
type BasePubSub interface {
	// Connection Management
	Connect(ctx context.Context) error
	Close() error
	Ping(ctx context.Context) error

	// Message Production
	PublishMessage(ctx context.Context, topicName string, messageRequest MessageRequest) (string, error)
	PublishMessageAsync(ctx context.Context, topicName string, messageRequest MessageRequest) (PublishFuture, error)
	PublishMessageBatch(ctx context.Context, topicName string, messages []MessageRequest) ([]MessageResult, error)
	PublishMessageBatchAsync(ctx context.Context, topicName string, messages []MessageRequest) ([]PublishFuture, error)

	// Message Consumption - Google Cloud Pub/Sub specific
	Subscribe(ctx context.Context, subscriptionName string, handler MessageHandler) error

	// Topic and Subscription Management
	CreateTopic(ctx context.Context, topicName string) error
	DeleteTopic(ctx context.Context, topicName string) error
	CreateSubscription(ctx context.Context, subscriptionName, topicName string, config SubscriptionConfig) error
	DeleteSubscription(ctx context.Context, subscriptionName string) error
	ListTopics(ctx context.Context) ([]string, error)
	ListSubscriptions(ctx context.Context) ([]string, error)
}

// MessageHandler defines the interface for handling received messages
// This is the core interface for Google Cloud Pub/Sub message processing
type MessageHandler interface {
	HandleMessage(ctx lib.CustomContext, message *PubSubMessage) lib.CustomError
}

// PubSubMessage represents a Google Cloud Pub/Sub message with proper acknowledgment handling
type PubSubMessage struct {
	ID          string            `json:"id"`
	Data        []byte            `json:"data"`
	Attributes  map[string]string `json:"attributes,omitempty"`
	PublishTime time.Time         `json:"publish_time"`
	OrderingKey string            `json:"ordering_key,omitempty"`

	// Internal fields for Google Cloud Pub/Sub acknowledgment
	ackFunc  func() // Function to acknowledge the message
	nackFunc func() // Function to negatively acknowledge the message
}

// Acknowledge acknowledges the message to Google Cloud Pub/Sub
func (m *PubSubMessage) Acknowledge() {
	if m.ackFunc != nil {
		m.ackFunc()
	}
}

// Nack negatively acknowledges the message to Google Cloud Pub/Sub
func (m *PubSubMessage) Nack() {
	if m.nackFunc != nil {
		m.nackFunc()
	}
}

// MessageRequest represents a message to be published
type MessageRequest struct {
	Data        []byte            `json:"data"`
	Attributes  map[string]string `json:"attributes,omitempty"`
	OrderingKey string            `json:"ordering_key,omitempty"`
}

// MessageResult represents the result of a batch operation
type MessageResult struct {
	ID           string `json:"id"`
	MessageID    string `json:"message_id,omitempty"`
	Success      bool   `json:"success"`
	ErrorCode    string `json:"error_code,omitempty"`
	ErrorMessage string `json:"error_message,omitempty"`
}

// SubscriptionConfig holds configuration for creating subscriptions
type SubscriptionConfig struct {
	// Message retention duration
	AckDeadline time.Duration `json:"ack_deadline"`

	// Enable message ordering
	EnableMessageOrdering bool `json:"enable_message_ordering"`

	// Filter for messages (optional)
	Filter string `json:"filter,omitempty"`

	// Dead letter topic for failed messages (optional)
	DeadLetterTopic string `json:"dead_letter_topic,omitempty"`

	// Maximum number of delivery attempts
	MaxDeliveryAttempts int `json:"max_delivery_attempts"`

	// Minimum backoff for retries
	MinBackoff time.Duration `json:"min_backoff"`

	// Maximum backoff for retries
	MaxBackoff time.Duration `json:"max_backoff"`
}

// PubSubConfig holds configuration for Pub/Sub connection
type PubSubConfig struct {
	Region       string        `json:"region"`
	Credentials  []byte        `json:"credentials,omitempty"` // credentials in json format
	Endpoint     string        `json:"endpoint,omitempty"`    // For local development with emulator
	MaxRetries   int           `json:"max_retries"`
	Timeout      time.Duration `json:"timeout"`
	MaxBatchSize int           `json:"max_batch_size"`
}
