package sqs

import (
	"time"

	"context"
)

// BaseSQS defines the interface for SQS operations
type BaseSQS interface {
	// Connection Management
	Connect(ctx context.Context) error
	Close() error
	Ping(ctx context.Context) error

	// Message Production
	SendMessage(ctx context.Context, queueURL string, messageRequest MessageRequest) (string, error)
	SendMessageBatch(ctx context.Context, queueURL string, messages []MessageRequest) ([]MessageResult, error)
	// Message Consumption
	ReceiveMessage(ctx context.Context, queueURL string, maxMessages int, waitTimeSeconds int) ([]Message, error)
	ReceiveMessageWithAttributes(ctx context.Context, queueURL string, maxMessages int, waitTimeSeconds int, attributeNames []string, messageAttributeNames []string) ([]Message, error)

	// Message Management (for consumption workflow)
	DeleteMessage(ctx context.Context, queueURL string, receiptHandle string) error
	DeleteMessageBatch(ctx context.Context, queueURL string, receiptHandles []string) ([]MessageResult, error)
	ChangeMessageVisibility(ctx context.Context, queueURL string, receiptHandle string, visibilityTimeout int) error

	// List Queues
	ListQueues(ctx context.Context) ([]string, error)
}

// Message represents an SQS message
type Message struct {
	MessageID              string            `json:"message_id"`
	ReceiptHandle          string            `json:"receipt_handle"`
	Body                   string            `json:"body"`
	Attributes             map[string]string `json:"attributes,omitempty"`
	MessageAttributes      map[string]string `json:"message_attributes,omitempty"`
	MD5OfBody              string            `json:"md5_of_body"`
	MD5OfMessageAttributes string            `json:"md5_of_message_attributes,omitempty"`
}

type MessageRequest struct {
	MessageBody string
	Attributes  map[string]string
	GroupId     string
}

// MessageResult represents the result of a batch operation
type MessageResult struct {
	ID            string `json:"id"`
	MessageID     string `json:"message_id,omitempty"`
	ReceiptHandle string `json:"receipt_handle,omitempty"`
	Success       bool   `json:"success"`
	ErrorCode     string `json:"error_code,omitempty"`
	ErrorMessage  string `json:"error_message,omitempty"`
}

// SQSConfig holds configuration for SQS connection
type SQSConfig struct {
	Region          string
	AccessKeyID     string
	SecretAccessKey string
	SessionToken    string
	Endpoint        string // For local development with LocalStack
	MaxRetries      int
	Timeout         time.Duration
}
