//go:build integration

package pubsub

import (
	"context"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/xxhizors/rel/pkg/lib"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// createTestClient creates a new PubSub client configured for the emulator
func createTestClient(t *testing.T) *PubSub {
	t.Helper()

	credentials := []byte(`{}`) // add credentials

	config := &PubSubConfig{
		MaxRetries:   3,
		Timeout:      30 * time.Second,
		MaxBatchSize: 100,
		Credentials:  credentials,
	}

	client := NewPubSub(config)
	err := client.Connect(context.Background())
	require.NoError(t, err, "Failed to connect to pubsub emulator")

	return client
}

// testMessageHandler for integration tests
type integrationMessageHandler struct {
	messages      []*PubSubMessage
	mu            sync.Mutex
	wg            *sync.WaitGroup
	errors        []error
	expectedCount int
	receivedCount int
}

func newIntegrationMessageHandler(expectedCount int) *integrationMessageHandler {
	return &integrationMessageHandler{
		messages:      make([]*PubSubMessage, 0),
		wg:            &sync.WaitGroup{},
		errors:        make([]error, 0),
		expectedCount: expectedCount,
	}
}

func (h *integrationMessageHandler) HandleMessage(ctx lib.CustomContext, message *PubSubMessage) lib.CustomError {
	h.mu.Lock()
	defer h.mu.Unlock()
	fmt.Println("Received message", message.ID)

	h.messages = append(h.messages, message)
	h.receivedCount++

	// Only call Done if we haven't exceeded expected count
	if h.receivedCount <= h.expectedCount {
		h.wg.Done()
	}

	return lib.EmptyCustomError()
}

func (h *integrationMessageHandler) HandleMessageWithError(ctx context.Context, message *PubSubMessage) error {
	h.mu.Lock()
	defer h.mu.Unlock()

	h.messages = append(h.messages, message)
	h.receivedCount++

	// Only call Done if we haven't exceeded expected count
	if h.receivedCount <= h.expectedCount {
		h.wg.Done()
	}

	err := fmt.Errorf("simulated processing error for message %s", message.ID)
	h.errors = append(h.errors, err)
	return err
}

func (h *integrationMessageHandler) Wait(timeout time.Duration) bool {
	// Add expected count to WaitGroup when we start waiting
	h.wg.Add(h.expectedCount)

	done := make(chan struct{})
	go func() {
		defer close(done)
		h.wg.Wait()
	}()

	select {
	case <-done:
		return true
	case <-time.After(timeout):
		return false
	}
}

func (h *integrationMessageHandler) GetMessages() []*PubSubMessage {
	h.mu.Lock()
	defer h.mu.Unlock()
	return append([]*PubSubMessage(nil), h.messages...)
}

func (h *integrationMessageHandler) GetErrors() []error {
	h.mu.Lock()
	defer h.mu.Unlock()
	return append([]error(nil), h.errors...)
}

func TestPubSubIntegration_BasicPublishSubscribe(t *testing.T) {
	client := createTestClient(t)
	defer client.Close()

	ctx := context.Background()
	topicName := "test-topic-basic"
	subscriptionName := "test-subscription-basic"

	//Create topic
	err := client.CreateTopic(ctx, topicName)
	assert.NoError(t, err)

	// Create subscription
	err = client.CreateSubscription(ctx, subscriptionName, topicName, SubscriptionConfig{
		AckDeadline: 30 * time.Second,
	})
	assert.NoError(t, err)

	// Publish a message
	messageReq := MessageRequest{
		Data:        []byte("Hello, PubSub!"),
		Attributes:  map[string]string{"test": "integration", "messageType": "greeting"},
		OrderingKey: "test-order-1",
	}

	messageID, err := client.PublishMessage(ctx, topicName, messageReq)
	assert.NoError(t, err)
	assert.NotEmpty(t, messageID)

	// Set up message handler
	handler := newIntegrationMessageHandler(1)

	// Start subscription in a goroutine
	go func() {
		err := client.Subscribe(ctx, subscriptionName, handler)
		if err != nil {
			t.Logf("Subscribe error: %v", err)
		}
	}()

	// Wait for message
	received := handler.Wait(10 * time.Second)
	assert.True(t, received, "Should receive message within timeout")

	messages := handler.GetMessages()
	assert.Len(t, messages, 1)

	receivedMessage := messages[0]
	assert.Equal(t, messageReq.Data, receivedMessage.Data)
	assert.Equal(t, messageReq.Attributes, receivedMessage.Attributes)
	assert.Equal(t, messageReq.OrderingKey, receivedMessage.OrderingKey)
	assert.NotEmpty(t, receivedMessage.ID)
	assert.False(t, receivedMessage.PublishTime.IsZero())
}

func TestPubSubIntegration_AsyncPublishSubscribe(t *testing.T) {
	client := createTestClient(t)
	defer client.Close()

	ctx := context.Background()
	topicName := "test-topic-async"
	subscriptionName := "test-subscription-async"

	err := client.CreateTopic(ctx, topicName)
	require.NoError(t, err)

	err = client.CreateSubscription(ctx, subscriptionName, topicName, SubscriptionConfig{
		AckDeadline: 30 * time.Second,
	})
	require.NoError(t, err)

	messageReq := MessageRequest{
		Data:        []byte("async hello"),
		Attributes:  map[string]string{"test": "async"},
		OrderingKey: "async-order-1",
	}

	fut, err := client.PublishMessageAsync(ctx, topicName, messageReq)
	require.NoError(t, err)
	require.NotNil(t, fut)

	messageID, err := fut.Get(ctx)
	require.NoError(t, err)
	require.NotEmpty(t, messageID)

	handler := newIntegrationMessageHandler(1)
	go func() {
		if subErr := client.Subscribe(ctx, subscriptionName, handler); subErr != nil {
			t.Logf("Subscribe error: %v", subErr)
		}
	}()

	assert.True(t, handler.Wait(10*time.Second), "should receive async-published message")
	msgs := handler.GetMessages()
	require.Len(t, msgs, 1)
	assert.Equal(t, messageReq.Data, msgs[0].Data)
	assert.Equal(t, messageReq.Attributes, msgs[0].Attributes)
	assert.Equal(t, messageReq.OrderingKey, msgs[0].OrderingKey)
}

func TestPubSubIntegration_BatchPublishing(t *testing.T) {
	client := createTestClient(t)
	defer client.Close()

	ctx := context.Background()
	topicName := "test-topic-batch"
	subscriptionName := "test-subscription-batch"

	// Create topic and subscription
	err := client.CreateTopic(ctx, topicName)
	assert.NoError(t, err)

	err = client.CreateSubscription(ctx, subscriptionName, topicName, SubscriptionConfig{
		AckDeadline: 30 * time.Second,
	})
	assert.NoError(t, err)

	// Prepare batch of messages
	messages := []MessageRequest{
		{Data: []byte("message 1"), Attributes: map[string]string{"seq": "1"}},
		{Data: []byte("message 2"), Attributes: map[string]string{"seq": "2"}},
		{Data: []byte("message 3"), Attributes: map[string]string{"seq": "3"}},
		{Data: []byte("message 4"), Attributes: map[string]string{"seq": "4"}},
		{Data: []byte("message 5"), Attributes: map[string]string{"seq": "5"}},
	}

	// Publish batch
	results, err := client.PublishMessageBatch(ctx, topicName, messages)
	assert.NoError(t, err)
	assert.Len(t, results, 5)

	for i, result := range results {
		assert.True(t, result.Success, "Message %d should be published successfully", i+1)
		assert.NotEmpty(t, result.MessageID, "Message %d should have an ID", i+1)
	}

	// Set up message handler for batch
	handler := newIntegrationMessageHandler(5)

	// Start subscription
	go func() {
		err := client.Subscribe(ctx, subscriptionName, handler)
		if err != nil {
			t.Logf("Subscribe error: %v", err)
		}
	}()

	// Wait for all messages
	received := handler.Wait(15 * time.Second)
	assert.True(t, received, "Should receive all messages within timeout")

	receivedMessages := handler.GetMessages()
	assert.Len(t, receivedMessages, 5)

	// Verify message content
	receivedSeqs := make(map[string]bool)
	for _, msg := range receivedMessages {
		seq := msg.Attributes["seq"]
		receivedSeqs[seq] = true
	}

	for i := 1; i <= 5; i++ {
		assert.True(t, receivedSeqs[fmt.Sprintf("%d", i)], "Should receive message with seq %d", i)
	}
}

// perfPublishCount is how many messages to publish in publisher performance analysis.
const perfPublishCount = 50

func TestPubSubIntegration_PublisherPerformance(t *testing.T) {
	client := createTestClient(t)
	defer client.Close()

	ctx := context.Background()

	buildMessages := func() []MessageRequest {
		out := make([]MessageRequest, 0, perfPublishCount)
		payload := []byte("perf-payload-fixed-size-for-comparable-timing")
		for i := 0; i < perfPublishCount; i++ {
			out = append(out, MessageRequest{
				Data:       payload,
				Attributes: map[string]string{"seq": fmt.Sprintf("%d", i)},
			})
		}
		return out
	}

	t.Run("SequentialPublishMessage", func(t *testing.T) {
		topicName := "test-topic-basic"
		//require.NoError(t, client.CreateTopic(ctx, topicName))

		msgs := buildMessages()
		start := time.Now()
		for i := range msgs {
			fmt.Println("publising message", i)
			_, err := client.PublishMessage(ctx, topicName, msgs[i])
			require.NoError(t, err, "publish seq %d", i)
		}
		elapsed := time.Since(start)
		sec := elapsed.Seconds()
		throughput := float64(perfPublishCount) / sec
		avg := elapsed / time.Duration(perfPublishCount)

		fmt.Printf("Sequential PublishMessage: n=%d total=%v throughput=%.1f msg/s avg_per_message=%v",
			perfPublishCount, elapsed, throughput, avg)
		assert.Greater(t, throughput, 0.0)
	})

	t.Run("PublishMessageBatch", func(t *testing.T) {
		topicName := "test-topic-perf-batch"
		require.NoError(t, client.CreateTopic(ctx, topicName))

		msgs := buildMessages()
		start := time.Now()
		results, err := client.PublishMessageBatch(ctx, topicName, msgs)
		elapsed := time.Since(start)
		require.NoError(t, err)
		require.Len(t, results, perfPublishCount)

		failures := 0
		for i, r := range results {
			if !r.Success {
				failures++
				t.Logf("batch index %d failed: %+v", i, r)
			}
		}
		require.Zero(t, failures, "all batch publishes should succeed")

		sec := elapsed.Seconds()
		throughput := float64(perfPublishCount) / sec
		avg := elapsed / time.Duration(perfPublishCount)

		t.Logf("PublishMessageBatch: n=%d total=%v throughput=%.1f msg/s avg_per_message=%v",
			perfPublishCount, elapsed, throughput, avg)
		assert.Greater(t, throughput, 0.0)
	})

	t.Run("PublishMessageAsyncEnqueueThenResolve", func(t *testing.T) {
		topicName := "test-topic-perf-async"
		require.NoError(t, client.CreateTopic(ctx, topicName))

		msgs := buildMessages()
		futures := make([]PublishFuture, 0, perfPublishCount)

		enqueueStart := time.Now()
		for i := range msgs {
			f, err := client.PublishMessageAsync(ctx, topicName, msgs[i])
			require.NoError(t, err, "async publish seq %d", i)
			futures = append(futures, f)
		}
		enqueueElapsed := time.Since(enqueueStart)

		resolveStart := time.Now()
		for i, f := range futures {
			_, err := f.Get(ctx)
			require.NoError(t, err, "resolve seq %d", i)
		}
		resolveElapsed := time.Since(resolveStart)

		t.Logf("PublishMessageAsync: enqueue n=%d wall=%v (avg %v/msg); resolve n=%d wall=%v (avg %v/msg)",
			perfPublishCount, enqueueElapsed, enqueueElapsed/time.Duration(perfPublishCount),
			perfPublishCount, resolveElapsed, resolveElapsed/time.Duration(perfPublishCount))
		assert.Less(t, enqueueElapsed, resolveElapsed,
			"queuing publishes should take less wall time than awaiting all server acks")
	})
}

func TestPubSubIntegration_ErrorHandling(t *testing.T) {
	client := createTestClient(t)
	defer client.Close()

	ctx := context.Background()
	topicName := "test-topic-basic"
	subscriptionName := "test-subscription-basic"

	// Create topic and subscription
	err := client.CreateTopic(ctx, topicName)
	assert.NoError(t, err)

	err = client.CreateSubscription(ctx, subscriptionName, topicName, SubscriptionConfig{
		AckDeadline: 10 * time.Second, // Shorter deadline for faster retry
	})
	assert.NoError(t, err)

	// Publish a message
	messageReq := MessageRequest{
		Data:       []byte("error test message"),
		Attributes: map[string]string{"test": "error"},
	}

	messageID, err := client.PublishMessage(ctx, topicName, messageReq)
	assert.NoError(t, err)
	assert.NotEmpty(t, messageID)

	// Set up handler that will fail processing
	handler := newIntegrationMessageHandler(2) // Expect message to be retried

	// Start subscription
	go func() {
		// Use a handler that returns errors
		errorHandler := &errorTestHandler{
			handler: handler,
		}
		err := client.Subscribe(ctx, subscriptionName, errorHandler)
		if err != nil {
			t.Logf("Subscribe error: %v", err)
		}
	}()

	// Wait for retries
	received := handler.Wait(20 * time.Second)
	assert.True(t, received, "Should receive message retries within timeout")

	messages := handler.GetMessages()
	errors := handler.GetErrors()

	// Should receive the message multiple times due to retries
	assert.GreaterOrEqual(t, len(messages), 1, "Should receive at least one message")
	assert.GreaterOrEqual(t, len(errors), 1, "Should have processing errors")
}

// errorTestHandler wraps the integration handler to simulate errors
type errorTestHandler struct {
	handler *integrationMessageHandler
}

func (h *errorTestHandler) HandleMessage(ctx lib.CustomContext, message *PubSubMessage) lib.CustomError {
	err := h.handler.HandleMessageWithError(ctx.Ctx, message)
	if err != nil {
		return lib.NewCustomError(ctx, lib.ErrorCodeInternalServerError, err)
	}
	return lib.EmptyCustomError()
}
