//go:build slow

package consumers

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"github.com/xxhizors/rel/pkg/lib"
	sqsPkg "github.com/xxhizors/rel/pkg/sqs"
	"github.com/stretchr/testify/assert"
)

// TestMessage represents a test message structure
type TestMessage struct {
	ID      string `json:"id"`
	Content string `json:"content"`
	Type    string `json:"type"`
}

// MockMessageHandler implements SQSMessageHandler for testing
type MockMessageHandler struct {
	processedMessages []TestMessage
	shouldError       bool
	errorCount        int
}

func NewMockMessageHandler() *MockMessageHandler {
	return &MockMessageHandler{
		processedMessages: make([]TestMessage, 0),
		shouldError:       false,
		errorCount:        0,
	}
}

func (m *MockMessageHandler) HandleMessages(ctx lib.CustomContext, messages []sqsPkg.Message) ([]sqsPkg.Message, lib.CustomError) {
	if m.shouldError {
		m.errorCount++
		return nil, lib.NewCustomErrorWithError(ctx, lib.ErrorCode("TEST_ERROR"), "mock handler error")
	}

	var successMessages []sqsPkg.Message
	for _, msg := range messages {
		var testMsg TestMessage
		if err := json.Unmarshal([]byte(msg.Body), &testMsg); err != nil {
			return nil, lib.NewCustomError(ctx, lib.ErrorCode("UNMARSHAL_ERROR"), err)
		}
		m.processedMessages = append(m.processedMessages, testMsg)
		successMessages = append(successMessages, msg)
	}

	return successMessages, lib.EmptyCustomError()
}

func (m *MockMessageHandler) GetProcessedMessages() []TestMessage {
	return m.processedMessages
}

func (m *MockMessageHandler) Reset() {
	m.processedMessages = make([]TestMessage, 0)
	m.errorCount = 0
}

// setupLocalStackSQS creates a connection to LocalStack SQS
func setupLocalStackSQS(t *testing.T) sqsPkg.BaseSQS {
	sqsAdapter := &sqsPkg.SQS{
		Config: &sqsPkg.SQSConfig{
			Region:   "ap-south-1",
			Endpoint: "http://localhost:4566", // LocalStack endpoint
		},
	}

	return sqsAdapter
}

// createTestQueue creates a test queue in LocalStack
func createTestQueue(t *testing.T, sqsClient sqsPkg.BaseSQS, queueName string) string {
	// Create queue
	queueURL := fmt.Sprintf("http://localhost:4566/000000000000/%s", queueName)

	// For LocalStack, we'll assume the queue exists or create it via AWS CLI
	// In a real test, you might want to use AWS SDK to create the queue
	return queueURL
}

func TestSQSConsumerManager_Integration(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}

	// Setup SQS client
	sqsClient := setupLocalStackSQS(t)
	assert.NotNil(t, sqsClient)

	// Test connection
	ctx := context.Background()
	err := sqsClient.Connect(ctx)
	assert.NoError(t, err)

	// Create test queue
	queueName := "test-queue"
	queueURL := createTestQueue(t, sqsClient, queueName)

	// Create mock handler
	mockHandler := NewMockMessageHandler()

	// Create SQS consumer manager
	manager := NewSQSConsumerManager(sqsClient)

	// Register consumer
	err = manager.RegisterConsumer(SQSConsumerConfig{
		ID:              "test-consumer",
		QueueURL:        queueURL,
		Handler:         mockHandler,
		MaxMessages:     10,
		WaitTimeSeconds: 10,
	})
	assert.NoError(t, err)

	// Start the consumer
	err = manager.StartConsumer("test-consumer")
	assert.NoError(t, err)

	// Wait a bit for the worker to start
	time.Sleep(2 * time.Second)

	// Send test messages
	testMessages := []TestMessage{
		{ID: "1", Content: "Test message 1", Type: "test"},
		{ID: "2", Content: "Test message 2", Type: "test"},
		{ID: "3", Content: "Test message 3", Type: "test"},
	}

	for _, msg := range testMessages {
		msgBody, err := json.Marshal(msg)
		assert.NoError(t, err)

		_, err = sqsClient.SendMessage(ctx, queueURL, sqsPkg.MessageRequest{
			MessageBody: string(msgBody),
		})
		assert.NoError(t, err)
	}

	// Wait for messages to be processed
	time.Sleep(5 * time.Second)

	// Verify messages were processed
	processedMessages := mockHandler.GetProcessedMessages()
	assert.Len(t, processedMessages, 3, "Expected 3 messages to be processed")

	// Verify message content
	for i, processedMsg := range processedMessages {
		assert.Equal(t, testMessages[i].ID, processedMsg.ID)
		assert.Equal(t, testMessages[i].Content, processedMsg.Content)
		assert.Equal(t, testMessages[i].Type, processedMsg.Type)
	}
}

func TestSQSConsumerManager_ErrorHandling(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}

	// Setup SQS client
	sqsClient := setupLocalStackSQS(t)
	assert.NotNil(t, sqsClient)

	// Test connection
	ctx := context.Background()
	err := sqsClient.Connect(ctx)
	assert.NoError(t, err)

	// Create test queue
	queueName := "test-queue"
	queueURL := createTestQueue(t, sqsClient, queueName)

	// Create mock handler that will error
	mockHandler := NewMockMessageHandler()
	mockHandler.shouldError = true

	// Create SQS consumer manager
	manager := NewSQSConsumerManager(sqsClient)

	// Register consumer
	err = manager.RegisterConsumer(SQSConsumerConfig{
		ID:              "test-consumer",
		QueueURL:        queueURL,
		Handler:         mockHandler,
		MaxMessages:     10,
		WaitTimeSeconds: 10,
	})
	assert.NoError(t, err)

	// Start the consumer
	err = manager.StartConsumer("test-consumer")
	assert.NoError(t, err)

	// Wait a bit for the worker to start
	time.Sleep(2 * time.Second)

	// Send test message
	testMsg := TestMessage{ID: "1", Content: "Error test message", Type: "error"}
	msgBody, err := json.Marshal(testMsg)
	assert.NoError(t, err)

	_, err = sqsClient.SendMessage(ctx, queueURL, sqsPkg.MessageRequest{
		MessageBody: string(msgBody),
	})
	assert.NoError(t, err)

	// Wait for message to be processed (should error)
	time.Sleep(5 * time.Second)

	// Verify error was handled (handler should have been called and errored)
	assert.Greater(t, mockHandler.errorCount, 0, "Expected handler to be called and error")
}

func TestSQSConsumerManager_Registration(t *testing.T) {
	sqsClient := setupLocalStackSQS(t)
	manager := NewSQSConsumerManager(sqsClient)

	// Test missing ID
	err := manager.RegisterConsumer(SQSConsumerConfig{
		QueueURL: "http://example.com/queue",
		Handler:  NewLogMessageHandler(),
	})
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "consumer ID is required")

	// Test missing queue URL
	err = manager.RegisterConsumer(SQSConsumerConfig{
		ID:      "test",
		Handler: NewLogMessageHandler(),
	})
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "queue URL is required")

	// Test missing handler
	err = manager.RegisterConsumer(SQSConsumerConfig{
		ID:       "test",
		QueueURL: "http://example.com/queue",
	})
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "handler is required")

	// Test valid registration
	err = manager.RegisterConsumer(SQSConsumerConfig{
		ID:              "test",
		QueueURL:        "http://example.com/queue",
		Handler:         NewLogMessageHandler(),
		MaxMessages:     10,
		WaitTimeSeconds: 10,
	})
	assert.NoError(t, err)
}
