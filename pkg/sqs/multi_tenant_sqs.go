package sqs

import (
	"context"
	"errors"

	"github.com/xxhizors/rel/pkg/lib"
)

// MultiTenantSQS wraps SQS to provide multi-tenant support by automatically
// adding tenant_id to message attributes and ensuring it's requested when receiving messages.
// Ensure MultiTenantSQS implements BaseSQS interface
var _ BaseSQS = (*MultiTenantSQS)(nil)

type MultiTenantSQS struct {
	sqs *SQS
}

func NewMultiTenantSQS(sqs *SQS) *MultiTenantSQS {
	return &MultiTenantSQS{sqs: sqs}
}

// Connect establishes connection to SQS
func (s *MultiTenantSQS) Connect(ctx context.Context) error {
	return s.sqs.Connect(ctx)
}

// Close closes the SQS connection
func (s *MultiTenantSQS) Close() error {
	return s.sqs.Close()
}

// Ping tests the connection to SQS
func (s *MultiTenantSQS) Ping(ctx context.Context) error {
	return s.sqs.Ping(ctx)
}

// SendMessage sends a single message to SQS
func (s *MultiTenantSQS) SendMessage(ctx context.Context, queueURL string, messageRequest MessageRequest) (string, error) {
	tenantId, ok := lib.GetTenantID(ctx)
	if !ok {
		return "", errors.New("tenant ID not found in context")
	}

	// Create a copy of the message request to avoid modifying the original
	requestCopy := MessageRequest{
		MessageBody: messageRequest.MessageBody,
		GroupId:     messageRequest.GroupId,
		Attributes:  make(map[string]string),
	}

	// Copy existing attributes
	if len(messageRequest.Attributes) > 0 {
		for key, value := range messageRequest.Attributes {
			requestCopy.Attributes[key] = value
		}
	}
	// Add tenant_id attribute
	requestCopy.Attributes["tenant_id"] = tenantId

	return s.sqs.SendMessage(ctx, queueURL, requestCopy)
}

// SendMessageBatch sends multiple messages to SQS
func (s *MultiTenantSQS) SendMessageBatch(ctx context.Context, queueURL string, messages []MessageRequest) ([]MessageResult, error) {
	tenantId, ok := lib.GetTenantID(ctx)
	if !ok {
		return nil, errors.New("tenant ID not found in context")
	}

	// Create copies of messages to avoid modifying the original slice
	messagesCopy := make([]MessageRequest, len(messages))
	for i, msg := range messages {
		messagesCopy[i] = MessageRequest{
			MessageBody: msg.MessageBody,
			GroupId:     msg.GroupId,
			Attributes:  make(map[string]string),
		}
		// Copy existing attributes
		if len(msg.Attributes) > 0 {
			for key, value := range msg.Attributes {
				messagesCopy[i].Attributes[key] = value
			}
		}
		// Add tenant_id attribute
		messagesCopy[i].Attributes["tenant_id"] = tenantId
	}

	return s.sqs.SendMessageBatch(ctx, queueURL, messagesCopy)
}

// ReceiveMessage receives messages from SQS
func (s *MultiTenantSQS) ReceiveMessage(ctx context.Context, queueURL string, maxMessages int, waitTimeSeconds int) ([]Message, error) {
	// Always request tenant_id as a message attribute for multi-tenant support
	return s.ReceiveMessageWithAttributes(ctx, queueURL, maxMessages, waitTimeSeconds, nil, []string{"tenant_id"})
}

// ReceiveMessageWithAttributes receives messages with specific attributes
func (s *MultiTenantSQS) ReceiveMessageWithAttributes(ctx context.Context, queueURL string, maxMessages int, waitTimeSeconds int, attributeNames []string, messageAttributeNames []string) ([]Message, error) {
	// Ensure messageAttributeNames is not nil to avoid panic when appending
	if messageAttributeNames == nil {
		messageAttributeNames = []string{}
	}

	// Check if tenant_id is already in the list
	hasTenantID := false
	for _, name := range messageAttributeNames {
		if name == "tenant_id" {
			hasTenantID = true
			break
		}
	}
	// Add tenant_id if not present
	if !hasTenantID {
		messageAttributeNames = append(messageAttributeNames, "tenant_id")
	}

	return s.sqs.ReceiveMessageWithAttributes(ctx, queueURL, maxMessages, waitTimeSeconds, attributeNames, messageAttributeNames)
}

// DeleteMessage deletes a single message from SQS
func (s *MultiTenantSQS) DeleteMessage(ctx context.Context, queueURL string, receiptHandle string) error {
	return s.sqs.DeleteMessage(ctx, queueURL, receiptHandle)
}

// DeleteMessageBatch deletes multiple messages from SQS
func (s *MultiTenantSQS) DeleteMessageBatch(ctx context.Context, queueURL string, receiptHandles []string) ([]MessageResult, error) {
	return s.sqs.DeleteMessageBatch(ctx, queueURL, receiptHandles)
}

// ChangeMessageVisibility changes the visibility timeout of a message
func (s *MultiTenantSQS) ChangeMessageVisibility(ctx context.Context, queueURL string, receiptHandle string, visibilityTimeout int) error {
	return s.sqs.ChangeMessageVisibility(ctx, queueURL, receiptHandle, visibilityTimeout)
}

// ListQueues lists all queues
func (s *MultiTenantSQS) ListQueues(ctx context.Context) ([]string, error) {
	return s.sqs.ListQueues(ctx)
}
