package pubsub

import (
	"context"
	"fmt"
	"sync"
	"time"

	"cloud.google.com/go/pubsub"
	"github.com/xxhizors/rel/pkg/lib"
	"github.com/xxhizors/rel/pkg/log"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"
	"google.golang.org/api/option"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

// PubSubAPI defines the subset of pubsub.Client methods used by the adapter
// This allows for mocking in tests
type PubSubAPI interface {
	Topic(name string) *pubsub.Topic
	Subscription(name string) *pubsub.Subscription
	Topics(ctx context.Context) *pubsub.TopicIterator
	Subscriptions(ctx context.Context) *pubsub.SubscriptionIterator
	CreateTopic(ctx context.Context, topicID string) (*pubsub.Topic, error)
	CreateSubscription(ctx context.Context, id string, cfg pubsub.SubscriptionConfig) (*pubsub.Subscription, error)
	Close() error
}

// PubSub implements the BasePubSub interface
type PubSub struct {
	client PubSubAPI
	Config *PubSubConfig

	topicMu sync.Mutex
	// Separate handles for ordered vs unordered publishing: EnableMessageOrdering must be set on
	// *pubsub.Topic at creation and must not be toggled on shared refs (race + sticky side effects).
	publishTopicRefs        map[string]*pubsub.Topic // PublishMessage, no ordering key
	publishOrderedTopicRefs map[string]*pubsub.Topic // PublishMessage, with ordering key
	batchTopicRefs          map[string]*pubsub.Topic // PublishMessageBatch, no ordering keys
	batchOrderedTopicRefs   map[string]*pubsub.Topic // PublishMessageBatch, any message has ordering key
}

// Ensure PubSub implements BasePubSub interface
var _ BasePubSub = (*PubSub)(nil)

var (
	pubsubClient *PubSub
	tracer       = otel.Tracer("pubsub")
)

// NewPubSub creates a new Pub/Sub client
func NewPubSub(config *PubSubConfig) *PubSub {
	pubsubClient = &PubSub{
		Config: config,
	}

	return pubsubClient
}

// GetPubSubClient returns the singleton Pub/Sub client
func GetPubSubClient() *PubSub {
	return pubsubClient
}

// EnsureTopicExists creates a topic if it doesn't exist
func (p *PubSub) EnsureTopicExists(ctx context.Context, topicName string) error {
	return p.CreateTopic(ctx, topicName)
}

// EnsureSubscriptionExists creates a subscription if it doesn't exist
func (p *PubSub) EnsureSubscriptionExists(ctx context.Context, subscriptionName, topicName string, config SubscriptionConfig) error {
	return p.CreateSubscription(ctx, subscriptionName, topicName, config)
}

// Connect establishes connection to Google Cloud Pub/Sub
func (p *PubSub) Connect(ctx context.Context) error {
	ctx, span := tracer.Start(ctx, "PubSub.Connect",
		trace.WithSpanKind(trace.SpanKindClient),
		trace.WithAttributes(
			attribute.String("messaging.system", "google_pubsub"),
			attribute.String("messaging.operation", "connect"),
			attribute.String("google.region", p.Config.Region),
		))
	defer span.End()

	var opts []option.ClientOption

	if p.Config.Endpoint != "" {
		// Manual emulator configuration
		opts = append(opts, option.WithEndpoint(p.Config.Endpoint))
		opts = append(opts, option.WithGRPCDialOption(grpc.WithTransportCredentials(insecure.NewCredentials())))
		opts = append(opts, option.WithoutAuthentication())
	} else if len(p.Config.Credentials) > 0 {
		// Use service account key file
		opts = append(opts, option.WithCredentialsJSON(p.Config.Credentials))
	}
	// If no credentials specified, use default credentials (ADC)

	// Set project ID - this is handled automatically by the client

	client, err := pubsub.NewClient(ctx, pubsub.DetectProjectID, opts...)
	if err != nil {
		span.RecordError(err)
		return err
	}

	p.client = client

	// Test connection
	if err := p.Ping(ctx); err != nil {
		span.RecordError(err)
		return err
	}

	log.InfoWithContext(ctx, fmt.Sprintf("Pub/Sub connected successfully to project: %s", client.Project()))
	return nil
}

// Close closes the Pub/Sub connection
func (p *PubSub) Close() error {
	p.topicMu.Lock()
	p.stopCachedTopicsLocked()
	p.topicMu.Unlock()

	if p.client != nil {
		return p.client.Close()
	}
	return nil
}

// stopCachedTopicsLocked stops and clears all cached topic publishers. p.topicMu must be held.
func (p *PubSub) stopCachedTopicsLocked() {
	for _, t := range p.publishTopicRefs {
		t.Stop()
	}
	for _, t := range p.publishOrderedTopicRefs {
		t.Stop()
	}
	for _, t := range p.batchTopicRefs {
		t.Stop()
	}
	for _, t := range p.batchOrderedTopicRefs {
		t.Stop()
	}
	p.publishTopicRefs = nil
	p.publishOrderedTopicRefs = nil
	p.batchTopicRefs = nil
	p.batchOrderedTopicRefs = nil
}

func (p *PubSub) cachedPublishTopic(topicName string) *pubsub.Topic {
	p.topicMu.Lock()
	defer p.topicMu.Unlock()
	if p.publishTopicRefs == nil {
		p.publishTopicRefs = make(map[string]*pubsub.Topic)
	}
	if t, ok := p.publishTopicRefs[topicName]; ok {
		return t
	}
	t := p.client.Topic(topicName)
	p.publishTopicRefs[topicName] = t
	return t
}

func (p *PubSub) cachedPublishOrderedTopic(topicName string) *pubsub.Topic {
	p.topicMu.Lock()
	defer p.topicMu.Unlock()
	if p.publishOrderedTopicRefs == nil {
		p.publishOrderedTopicRefs = make(map[string]*pubsub.Topic)
	}
	if t, ok := p.publishOrderedTopicRefs[topicName]; ok {
		return t
	}
	t := p.client.Topic(topicName)
	t.EnableMessageOrdering = true
	p.publishOrderedTopicRefs[topicName] = t
	return t
}

func (p *PubSub) cachedBatchTopic(topicName string) *pubsub.Topic {
	p.topicMu.Lock()
	defer p.topicMu.Unlock()
	if p.batchTopicRefs == nil {
		p.batchTopicRefs = make(map[string]*pubsub.Topic)
	}
	if t, ok := p.batchTopicRefs[topicName]; ok {
		return t
	}
	t := p.client.Topic(topicName)
	t.PublishSettings.CountThreshold = p.Config.MaxBatchSize
	t.PublishSettings.ByteThreshold = 1000000 // 1MB
	t.PublishSettings.DelayThreshold = 100 * time.Millisecond
	p.batchTopicRefs[topicName] = t
	return t
}

func (p *PubSub) cachedBatchOrderedTopic(topicName string) *pubsub.Topic {
	p.topicMu.Lock()
	defer p.topicMu.Unlock()
	if p.batchOrderedTopicRefs == nil {
		p.batchOrderedTopicRefs = make(map[string]*pubsub.Topic)
	}
	if t, ok := p.batchOrderedTopicRefs[topicName]; ok {
		return t
	}
	t := p.client.Topic(topicName)
	t.EnableMessageOrdering = true
	t.PublishSettings.CountThreshold = p.Config.MaxBatchSize
	t.PublishSettings.ByteThreshold = 1000000 // 1MB
	t.PublishSettings.DelayThreshold = 100 * time.Millisecond
	p.batchOrderedTopicRefs[topicName] = t
	return t
}

func (p *PubSub) evictCachedTopics(topicName string) {
	p.topicMu.Lock()
	defer p.topicMu.Unlock()
	if t, ok := p.publishTopicRefs[topicName]; ok {
		t.Stop()
		delete(p.publishTopicRefs, topicName)
	}
	if t, ok := p.publishOrderedTopicRefs[topicName]; ok {
		t.Stop()
		delete(p.publishOrderedTopicRefs, topicName)
	}
	if t, ok := p.batchTopicRefs[topicName]; ok {
		t.Stop()
		delete(p.batchTopicRefs, topicName)
	}
	if t, ok := p.batchOrderedTopicRefs[topicName]; ok {
		t.Stop()
		delete(p.batchOrderedTopicRefs, topicName)
	}
}

// Ping tests the connection to Pub/Sub
func (p *PubSub) Ping(ctx context.Context) error {
	ctx, span := tracer.Start(ctx, "PubSub.Ping",
		trace.WithSpanKind(trace.SpanKindClient),
		trace.WithAttributes(
			attribute.String("messaging.system", "google_pubsub"),
			attribute.String("messaging.operation", "ping"),
		))
	defer span.End()

	// List topics with a small limit to test connection
	iter := p.client.Topics(ctx)
	_, err := iter.Next()
	if err != nil {
		span.RecordError(err)
		return err
	}

	// create topic cache here
	topics, err := p.ListTopics(ctx)
	if err != nil {
		span.RecordError(err)
		return err
	}
	for _, topic := range topics {
		_ = p.cachedPublishTopic(topic)
		_ = p.cachedPublishOrderedTopic(topic)
		_ = p.cachedBatchTopic(topic)
		_ = p.cachedBatchOrderedTopic(topic)
	}

	return nil
}

// Subscribe creates a subscription handler for continuous message processing
func (p *PubSub) Subscribe(ctx context.Context, subscriptionName string, handler MessageHandler) error {
	ctx, span := tracer.Start(ctx, "PubSub.Subscribe",
		trace.WithSpanKind(trace.SpanKindConsumer),
		trace.WithAttributes(
			attribute.String("messaging.system", "google_pubsub"),
			attribute.String("messaging.operation", "subscribe"),
			attribute.String("messaging.subscription", subscriptionName),
		))
	defer span.End()

	subscription := p.client.Subscription(subscriptionName)

	// Set receive settings
	subscription.ReceiveSettings.NumGoroutines = 5

	// Start receiving messages
	err := subscription.Receive(ctx, func(receiveCtx context.Context, msg *pubsub.Message) {
		// One root span per message so logs/metrics see a distinct trace_id per delivery
		// (child spans would still share the long-lived Subscribe trace's trace ID).
		msgCtx, msgSpan := tracer.Start(receiveCtx, "PubSub.ProcessMessage",
			trace.WithNewRoot(),
			trace.WithSpanKind(trace.SpanKindConsumer),
			trace.WithAttributes(
				attribute.String("messaging.system", "google_pubsub"),
				attribute.String("messaging.operation", "process"),
				attribute.String("messaging.subscription", subscriptionName),
				attribute.String("messaging.message_id", msg.ID),
			))
		defer msgSpan.End()

		// Create our PubSubMessage wrapper
		message := &PubSubMessage{
			ID:          msg.ID,
			Data:        msg.Data,
			PublishTime: msg.PublishTime,
		}

		// Copy message attributes (including tenant_id for multi-tenant support)
		if len(msg.Attributes) > 0 {
			message.Attributes = msg.Attributes
		}

		if msg.OrderingKey != "" {
			message.OrderingKey = msg.OrderingKey
		}

		// Set up acknowledgment functions
		message.ackFunc = func() {
			msg.Ack()
		}
		message.nackFunc = func() {
			msg.Nack()
		}

		// Call the handler
		if err := handler.HandleMessage(lib.NewCustomContext(msgCtx), message); err.IsNotEmpty() {
			log.ErrorWithContext(msgCtx, fmt.Sprintf("Error handling message %s: %v", message.ID, err))
			// Negative acknowledge on error to allow retry
			message.Nack()
		} else {
			// Acknowledge successful processing
			message.Acknowledge()
		}
	})

	if err != nil {
		span.RecordError(err)
		return err
	}

	return nil
}

// PublishMessage publishes a single message to a topic
func (p *PubSub) PublishMessage(ctx context.Context, topicName string, messageRequest MessageRequest) (string, error) {
	ctx, span := tracer.Start(ctx, "PubSub.PublishMessage",
		trace.WithSpanKind(trace.SpanKindProducer),
		trace.WithAttributes(
			attribute.String("messaging.system", "google_pubsub"),
			attribute.String("messaging.operation", "publish"),
			attribute.String("messaging.destination", topicName),
			attribute.Int("messaging.message_payload_size_bytes", len(messageRequest.Data)),
		))
	defer span.End()

	var topic *pubsub.Topic
	if messageRequest.OrderingKey != "" {
		topic = p.cachedPublishOrderedTopic(topicName)
	} else {
		topic = p.cachedPublishTopic(topicName)
	}

	msg := &pubsub.Message{
		Data: messageRequest.Data,
	}

	// Add attributes if provided (e.g. tenant_id for multi-tenant support)
	if len(messageRequest.Attributes) > 0 {
		msg.Attributes = messageRequest.Attributes
		span.SetAttributes(attribute.Int("messaging.message_attributes_count", len(messageRequest.Attributes)))
	}

	// Add ordering key if provided
	if messageRequest.OrderingKey != "" {
		msg.OrderingKey = messageRequest.OrderingKey
		span.SetAttributes(attribute.String("messaging.message_ordering_key", messageRequest.OrderingKey))
	}

	result := topic.Publish(ctx, msg)
	messageID, err := result.Get(ctx)
	if err != nil {
		if messageRequest.OrderingKey != "" {
			topic.ResumePublish(messageRequest.OrderingKey)
		}
		span.RecordError(err)
		return "", err
	}

	span.SetAttributes(attribute.String("messaging.message_id", messageID))
	return messageID, nil
}

// publishFuture resolves a single asynchronous publish from the Google client.
type publishFuture struct {
	r           *pubsub.PublishResult
	topic       *pubsub.Topic
	orderingKey string
}

func (f *publishFuture) Get(ctx context.Context) (string, error) {
	ctx, span := tracer.Start(ctx, "PubSub.PublishFuture.Get",
		trace.WithSpanKind(trace.SpanKindClient),
		trace.WithAttributes(
			attribute.String("messaging.system", "google_pubsub"),
			attribute.String("messaging.operation", "publish_resolve"),
		))
	defer span.End()

	messageID, err := f.r.Get(ctx)
	if err != nil {
		if f.orderingKey != "" {
			f.topic.ResumePublish(f.orderingKey)
		}
		span.RecordError(err)
		return "", err
	}
	span.SetAttributes(attribute.String("messaging.message_id", messageID))
	return messageID, nil
}

// PublishMessageAsync queues a message on the topic publisher and returns immediately.
// Latency-sensitive callers should await completion via PublishFuture.Get only when
// needed (e.g. for the message ID or strict error handling); otherwise omit Get.
func (p *PubSub) PublishMessageAsync(ctx context.Context, topicName string, messageRequest MessageRequest) (PublishFuture, error) {
	ctx, span := tracer.Start(ctx, "PubSub.PublishMessageAsync",
		trace.WithSpanKind(trace.SpanKindProducer),
		trace.WithAttributes(
			attribute.String("messaging.system", "google_pubsub"),
			attribute.String("messaging.operation", "publish_async"),
			attribute.String("messaging.destination", topicName),
			attribute.Int("messaging.message_payload_size_bytes", len(messageRequest.Data)),
		))
	defer span.End()

	var topic *pubsub.Topic
	if messageRequest.OrderingKey != "" {
		topic = p.cachedPublishOrderedTopic(topicName)
	} else {
		topic = p.cachedPublishTopic(topicName)
	}

	msg := &pubsub.Message{
		Data: messageRequest.Data,
	}

	if len(messageRequest.Attributes) > 0 {
		msg.Attributes = messageRequest.Attributes
		span.SetAttributes(attribute.Int("messaging.message_attributes_count", len(messageRequest.Attributes)))
	}

	if messageRequest.OrderingKey != "" {
		msg.OrderingKey = messageRequest.OrderingKey
		span.SetAttributes(attribute.String("messaging.message_ordering_key", messageRequest.OrderingKey))
	}

	result := topic.Publish(ctx, msg)
	return &publishFuture{r: result, topic: topic, orderingKey: messageRequest.OrderingKey}, nil
}

// PublishMessageBatch publishes multiple messages to a topic
func (p *PubSub) PublishMessageBatch(ctx context.Context, topicName string, messages []MessageRequest) ([]MessageResult, error) {
	ctx, span := tracer.Start(ctx, "PubSub.PublishMessageBatch",
		trace.WithSpanKind(trace.SpanKindProducer),
		trace.WithAttributes(
			attribute.String("messaging.system", "google_pubsub"),
			attribute.String("messaging.operation", "publish_batch"),
			attribute.String("messaging.destination", topicName),
			attribute.Int("messaging.batch_size", len(messages)),
		))
	defer span.End()

	if len(messages) == 0 {
		return []MessageResult{}, nil
	}

	needsOrdering := false
	for _, msg := range messages {
		if msg.OrderingKey != "" {
			needsOrdering = true
			break
		}
	}
	var topic *pubsub.Topic
	if needsOrdering {
		topic = p.cachedBatchOrderedTopic(topicName)
	} else {
		topic = p.cachedBatchTopic(topicName)
	}

	var results []*pubsub.PublishResult
	var allResults []MessageResult

	// Publish all messages
	for i, msg := range messages {
		pubsubMsg := &pubsub.Message{
			Data: msg.Data,
		}

		// Add attributes (e.g. tenant_id for multi-tenant support)
		if len(msg.Attributes) > 0 {
			pubsubMsg.Attributes = msg.Attributes
		}

		if msg.OrderingKey != "" {
			pubsubMsg.OrderingKey = msg.OrderingKey
		}

		result := topic.Publish(ctx, pubsubMsg)
		results = append(results, result)

		// Create result entry
		allResults = append(allResults, MessageResult{
			ID:      fmt.Sprintf("msg_%d", i),
			Success: false, // Will be updated after publish
		})
	}

	// Wait for all results
	for i, result := range results {
		messageID, err := result.Get(ctx)
		if err != nil {
			if messages[i].OrderingKey != "" {
				topic.ResumePublish(messages[i].OrderingKey)
			}
			allResults[i].Success = false
			allResults[i].ErrorCode = "PUBLISH_ERROR"
			allResults[i].ErrorMessage = err.Error()
		} else {
			allResults[i].Success = true
			allResults[i].MessageID = messageID
		}
	}

	span.SetAttributes(attribute.Int("messaging.successful_messages", len(allResults)))
	return allResults, nil
}

// PublishMessageBatchAsync queues all messages and returns futures without waiting for
// Pub/Sub acknowledgements. Call each PublishFuture.Get when you need per-message IDs
// or errors; ordering keys get ResumePublish on Get error, matching PublishMessageBatch.
func (p *PubSub) PublishMessageBatchAsync(ctx context.Context, topicName string, messages []MessageRequest) ([]PublishFuture, error) {
	ctx, span := tracer.Start(ctx, "PubSub.PublishMessageBatchAsync",
		trace.WithSpanKind(trace.SpanKindProducer),
		trace.WithAttributes(
			attribute.String("messaging.system", "google_pubsub"),
			attribute.String("messaging.operation", "publish_batch_async"),
			attribute.String("messaging.destination", topicName),
			attribute.Int("messaging.batch_size", len(messages)),
		))
	defer span.End()

	if len(messages) == 0 {
		return nil, nil
	}

	needsOrdering := false
	for _, msg := range messages {
		if msg.OrderingKey != "" {
			needsOrdering = true
			break
		}
	}
	var topic *pubsub.Topic
	if needsOrdering {
		topic = p.cachedBatchOrderedTopic(topicName)
	} else {
		topic = p.cachedBatchTopic(topicName)
	}

	futures := make([]PublishFuture, 0, len(messages))
	for _, msg := range messages {
		pubsubMsg := &pubsub.Message{
			Data: msg.Data,
		}
		if len(msg.Attributes) > 0 {
			pubsubMsg.Attributes = msg.Attributes
		}
		if msg.OrderingKey != "" {
			pubsubMsg.OrderingKey = msg.OrderingKey
		}
		result := topic.Publish(ctx, pubsubMsg)
		futures = append(futures, &publishFuture{r: result, topic: topic, orderingKey: msg.OrderingKey})
	}

	return futures, nil
}

// CreateTopic creates a new topic
func (p *PubSub) CreateTopic(ctx context.Context, topicName string) error {
	ctx, span := tracer.Start(ctx, "PubSub.CreateTopic",
		trace.WithSpanKind(trace.SpanKindClient),
		trace.WithAttributes(
			attribute.String("messaging.system", "google_pubsub"),
			attribute.String("messaging.operation", "create_topic"),
			attribute.String("messaging.topic", topicName),
		))
	defer span.End()

	topic := p.client.Topic(topicName)
	exists, err := topic.Exists(ctx)
	if err != nil {
		span.RecordError(err)
		return fmt.Errorf("failed to check if topic %s exists: %w", topicName, err)
	}

	if exists {
		log.InfoWithContext(ctx, fmt.Sprintf("Topic %s already exists", topicName))
		return nil
	}

	_, err = p.client.CreateTopic(ctx, topicName)
	if err != nil {
		span.RecordError(err)
		return fmt.Errorf("failed to create topic %s: %w", topicName, err)
	}

	log.InfoWithContext(ctx, fmt.Sprintf("Successfully created topic: %s", topicName))
	return nil
}

// DeleteTopic deletes a topic
func (p *PubSub) DeleteTopic(ctx context.Context, topicName string) error {
	ctx, span := tracer.Start(ctx, "PubSub.DeleteTopic",
		trace.WithSpanKind(trace.SpanKindClient),
		trace.WithAttributes(
			attribute.String("messaging.system", "google_pubsub"),
			attribute.String("messaging.operation", "delete_topic"),
			attribute.String("messaging.topic", topicName),
		))
	defer span.End()

	topic := p.client.Topic(topicName)
	err := topic.Delete(ctx)
	if err != nil {
		span.RecordError(err)
		return fmt.Errorf("failed to delete topic %s: %w", topicName, err)
	}

	p.evictCachedTopics(topicName)

	log.InfoWithContext(ctx, fmt.Sprintf("Successfully deleted topic: %s", topicName))
	return nil
}

// CreateSubscription creates a new subscription
func (p *PubSub) CreateSubscription(ctx context.Context, subscriptionName, topicName string, config SubscriptionConfig) error {
	ctx, span := tracer.Start(ctx, "PubSub.CreateSubscription",
		trace.WithSpanKind(trace.SpanKindClient),
		trace.WithAttributes(
			attribute.String("messaging.system", "google_pubsub"),
			attribute.String("messaging.operation", "create_subscription"),
			attribute.String("messaging.subscription", subscriptionName),
			attribute.String("messaging.topic", topicName),
		))
	defer span.End()

	subscription := p.client.Subscription(subscriptionName)
	exists, err := subscription.Exists(ctx)
	if err != nil {
		span.RecordError(err)
		return fmt.Errorf("failed to check if subscription %s exists: %w", subscriptionName, err)
	}

	if exists {
		log.InfoWithContext(ctx, fmt.Sprintf("Subscription %s already exists", subscriptionName))
		return nil
	}

	topic := p.client.Topic(topicName)

	ackDeadline := config.AckDeadline
	if ackDeadline <= 0 {
		ackDeadline = 30 * time.Second
	}
	minBackoff := config.MinBackoff
	if minBackoff <= 0 {
		minBackoff = 10 * time.Second
	}
	maxBackoff := config.MaxBackoff
	if maxBackoff <= 0 {
		maxBackoff = 600 * time.Second
	}

	subConfig := pubsub.SubscriptionConfig{
		Topic:       topic,
		AckDeadline: ackDeadline,
		RetryPolicy: &pubsub.RetryPolicy{
			MinimumBackoff: minBackoff,
			MaximumBackoff: maxBackoff,
		},
	}

	if config.EnableMessageOrdering {
		subConfig.EnableMessageOrdering = true
	}

	if config.Filter != "" {
		subConfig.Filter = config.Filter
	}

	if config.DeadLetterTopic != "" {
		deadLetterTopic := p.client.Topic(config.DeadLetterTopic)
		subConfig.DeadLetterPolicy = &pubsub.DeadLetterPolicy{
			DeadLetterTopic:     deadLetterTopic.String(),
			MaxDeliveryAttempts: config.MaxDeliveryAttempts,
		}
	}

	_, err = p.client.CreateSubscription(ctx, subscriptionName, subConfig)
	if err != nil {
		span.RecordError(err)
		return fmt.Errorf("failed to create subscription %s: %w", subscriptionName, err)
	}

	log.InfoWithContext(ctx, fmt.Sprintf("Successfully created subscription %s for topic %s", subscriptionName, topicName))
	return nil
}

// DeleteSubscription deletes a subscription
func (p *PubSub) DeleteSubscription(ctx context.Context, subscriptionName string) error {
	ctx, span := tracer.Start(ctx, "PubSub.DeleteSubscription",
		trace.WithSpanKind(trace.SpanKindClient),
		trace.WithAttributes(
			attribute.String("messaging.system", "google_pubsub"),
			attribute.String("messaging.operation", "delete_subscription"),
			attribute.String("messaging.subscription", subscriptionName),
		))
	defer span.End()

	subscription := p.client.Subscription(subscriptionName)
	err := subscription.Delete(ctx)
	if err != nil {
		span.RecordError(err)
		return fmt.Errorf("failed to delete subscription %s: %w", subscriptionName, err)
	}

	log.InfoWithContext(ctx, fmt.Sprintf("Successfully deleted subscription: %s", subscriptionName))
	return nil
}

// ListTopics lists all topics
func (p *PubSub) ListTopics(ctx context.Context) ([]string, error) {
	ctx, span := tracer.Start(ctx, "PubSub.ListTopics",
		trace.WithSpanKind(trace.SpanKindClient),
		trace.WithAttributes(
			attribute.String("messaging.system", "google_pubsub"),
			attribute.String("messaging.operation", "list_topics"),
		))
	defer span.End()

	var topics []string
	iter := p.client.Topics(ctx)
	for {
		topic, err := iter.Next()
		if err != nil {
			break
		}
		topics = append(topics, topic.ID())
	}

	span.SetAttributes(attribute.Int("messaging.topic_count", len(topics)))
	return topics, nil
}

// ListSubscriptions lists all subscriptions
func (p *PubSub) ListSubscriptions(ctx context.Context) ([]string, error) {
	ctx, span := tracer.Start(ctx, "PubSub.ListSubscriptions",
		trace.WithSpanKind(trace.SpanKindClient),
		trace.WithAttributes(
			attribute.String("messaging.system", "google_pubsub"),
			attribute.String("messaging.operation", "list_subscriptions"),
		))
	defer span.End()

	var subscriptions []string
	iter := p.client.Subscriptions(ctx)
	for {
		subscription, err := iter.Next()
		if err != nil {
			break
		}
		subscriptions = append(subscriptions, subscription.ID())
	}

	span.SetAttributes(attribute.Int("messaging.subscription_count", len(subscriptions)))
	return subscriptions, nil
}
