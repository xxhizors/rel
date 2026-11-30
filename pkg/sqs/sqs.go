package sqs

import (
	"context"
	"fmt"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/sqs"
	"github.com/aws/aws-sdk-go-v2/service/sqs/types"
	"github.com/xxhizors/rel/pkg/log"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"
)

// SQSAPI defines the subset of sqs.Client methods used by the adapter
// This allows for mocking in tests
type SQSAPI interface {
	SendMessage(ctx context.Context, params *sqs.SendMessageInput, optFns ...func(*sqs.Options)) (*sqs.SendMessageOutput, error)
	SendMessageBatch(ctx context.Context, params *sqs.SendMessageBatchInput, optFns ...func(*sqs.Options)) (*sqs.SendMessageBatchOutput, error)
	ReceiveMessage(ctx context.Context, params *sqs.ReceiveMessageInput, optFns ...func(*sqs.Options)) (*sqs.ReceiveMessageOutput, error)
	DeleteMessage(ctx context.Context, params *sqs.DeleteMessageInput, optFns ...func(*sqs.Options)) (*sqs.DeleteMessageOutput, error)
	DeleteMessageBatch(ctx context.Context, params *sqs.DeleteMessageBatchInput, optFns ...func(*sqs.Options)) (*sqs.DeleteMessageBatchOutput, error)
	ChangeMessageVisibility(ctx context.Context, params *sqs.ChangeMessageVisibilityInput, optFns ...func(*sqs.Options)) (*sqs.ChangeMessageVisibilityOutput, error)
	ListQueues(ctx context.Context, params *sqs.ListQueuesInput, optFns ...func(*sqs.Options)) (*sqs.ListQueuesOutput, error)
}

// SQS implements the BaseSQS interface
type SQS struct {
	client SQSAPI
	Config *SQSConfig
}

// Ensure SQS implements BaseSQS interface
var _ BaseSQS = (*SQS)(nil)

var (
	sqsClient *SQS
	tracer    = otel.Tracer("sqs")
)

// NewSQS creates a new SQS client
func NewSQS(config *SQSConfig) *SQS {
	sqsClient = &SQS{
		Config: config,
	}

	return sqsClient
}

func GetSQSClient() *SQS {
	return sqsClient
}

// Connect establishes connection to SQS
func (s *SQS) Connect(ctx context.Context) error {
	ctx, span := tracer.Start(ctx, "SQS.Connect",
		trace.WithSpanKind(trace.SpanKindClient),
		trace.WithAttributes(
			attribute.String("messaging.system", "aws_sqs"),
			attribute.String("messaging.operation", "connect"),
			attribute.String("aws.region", s.Config.Region),
		))
	defer span.End()

	var cfg aws.Config
	var err error

	// Check if we're using LocalStack (endpoint is provided)
	if s.Config.Endpoint != "" {
		// Configure for LocalStack
		//nolint:staticcheck // SA1019: Using deprecated endpoint resolver for LocalStack compatibility
		customResolver := aws.EndpointResolverWithOptionsFunc(func(service, region string, options ...interface{}) (aws.Endpoint, error) {
			//nolint:staticcheck // SA1019: Using deprecated aws.Endpoint for LocalStack compatibility
			return aws.Endpoint{
				PartitionID:   "aws",
				URL:           s.Config.Endpoint,
				SigningRegion: s.Config.Region,
			}, nil
		})

		cfg, err = config.LoadDefaultConfig(ctx,
			//nolint:staticcheck // SA1019: Using deprecated endpoint resolver for LocalStack compatibility
			config.WithEndpointResolverWithOptions(customResolver),
			config.WithRegion(s.Config.Region),
			config.WithCredentialsProvider(credentials.NewStaticCredentialsProvider("test", "test", "")),
		)
	} else {
		// For AWS cloud
		cfg, err = config.LoadDefaultConfig(ctx,
			config.WithRegion(s.Config.Region),
		)
	}

	if err != nil {
		span.RecordError(err)
		return err
	}

	s.client = sqs.NewFromConfig(cfg)

	// Test connection
	if err := s.Ping(ctx); err != nil {
		span.RecordError(err)
		return err
	}

	log.InfoWithContext(ctx, fmt.Sprintf("SQS connected successfully to region: %s", s.Config.Region))
	return nil
}

// Close closes the SQS connection
func (s *SQS) Close() error {
	// SQS client doesn't have a Close method, but we can clean up resources
	return nil
}

// Ping tests the connection to SQS
func (s *SQS) Ping(ctx context.Context) error {
	ctx, span := tracer.Start(ctx, "SQS.Ping",
		trace.WithSpanKind(trace.SpanKindClient),
		trace.WithAttributes(
			attribute.String("messaging.system", "aws_sqs"),
			attribute.String("messaging.operation", "ping"),
			attribute.String("aws.region", s.Config.Region),
		))
	defer span.End()

	// List queues with a small limit to test connection
	_, err := s.client.ListQueues(ctx, &sqs.ListQueuesInput{
		MaxResults: aws.Int32(1),
	})
	if err != nil {
		span.RecordError(err)
		return err
	}

	return nil
}

// SendMessage sends a single message to SQS
func (s *SQS) SendMessage(ctx context.Context, queueURL string, messageRequest MessageRequest) (string, error) {
	ctx, span := tracer.Start(ctx, "SQS.SendMessage",
		trace.WithSpanKind(trace.SpanKindProducer),
		trace.WithAttributes(
			attribute.String("messaging.system", "aws_sqs"),
			attribute.String("messaging.operation", "send"),
			attribute.String("messaging.destination", queueURL),
			attribute.String("aws.region", s.Config.Region),
			attribute.Int("messaging.message_payload_size_bytes", len(messageRequest.MessageBody)),
		))
	defer span.End()

	input := &sqs.SendMessageInput{
		QueueUrl:    aws.String(queueURL),
		MessageBody: aws.String(messageRequest.MessageBody),
	}

	messageAttributes := make(map[string]types.MessageAttributeValue)
	// Add message attributes if provided
	if len(messageRequest.Attributes) > 0 {
		for key, value := range messageRequest.Attributes {
			messageAttributes[key] = types.MessageAttributeValue{
				DataType:    aws.String("String"),
				StringValue: aws.String(value),
			}
		}
	}

	input.MessageAttributes = messageAttributes
	span.SetAttributes(attribute.Int("messaging.message_attributes_count", len(messageRequest.Attributes)))

	if messageRequest.GroupId != "" {
		input.MessageGroupId = aws.String(messageRequest.GroupId)
		span.SetAttributes(attribute.String("messaging.message_group_id", messageRequest.GroupId))
	}

	log.InfoWithContext(ctx, fmt.Sprintf("SQS enqueue: queue=%s, payload=%s, attributes=%v",
		queueURL, messageRequest.MessageBody, messageRequest.Attributes))

	result, err := s.client.SendMessage(ctx, input)
	if err != nil {
		span.RecordError(err)
		return "", err
	}

	span.SetAttributes(attribute.String("messaging.message_id", *result.MessageId))
	return *result.MessageId, nil
}

// SendMessageBatch sends multiple messages to SQS
func (s *SQS) SendMessageBatch(ctx context.Context, queueURL string, messages []MessageRequest) ([]MessageResult, error) {
	ctx, span := tracer.Start(ctx, "SQS.SendMessageBatch",
		trace.WithSpanKind(trace.SpanKindProducer),
		trace.WithAttributes(
			attribute.String("messaging.system", "aws_sqs"),
			attribute.String("messaging.operation", "send_batch"),
			attribute.String("messaging.destination", queueURL),
			attribute.String("aws.region", s.Config.Region),
			attribute.Int("messaging.batch_size", len(messages)),
		))
	defer span.End()

	if len(messages) == 0 {
		return []MessageResult{}, nil
	}

	// SQS batch limit is 10 messages
	const maxBatchSize = 10
	var allResults []MessageResult

	for i := 0; i < len(messages); i += maxBatchSize {
		end := i + maxBatchSize
		if end > len(messages) {
			end = len(messages)
		}

		batch := messages[i:end]
		entries := make([]types.SendMessageBatchRequestEntry, len(batch))

		for j, msg := range batch {
			entries[j] = types.SendMessageBatchRequestEntry{
				Id:          aws.String(fmt.Sprintf("msg_%d", j)),
				MessageBody: aws.String(msg.MessageBody),
			}

			messageAttributes := make(map[string]types.MessageAttributeValue)
			// Add message attributes if provided
			if len(msg.Attributes) > 0 {
				for key, value := range msg.Attributes {
					messageAttributes[key] = types.MessageAttributeValue{
						DataType:    aws.String("String"),
						StringValue: aws.String(value),
					}
				}
			}
			entries[j].MessageAttributes = messageAttributes

			if msg.GroupId != "" {
				entries[j].MessageGroupId = aws.String(msg.GroupId)
			}

			log.InfoWithContext(ctx, fmt.Sprintf("SQS enqueue: queue=%s, payload=%s, attributes=%v",
				queueURL, msg.MessageBody, msg.Attributes))
		}

		input := &sqs.SendMessageBatchInput{
			QueueUrl: aws.String(queueURL),
			Entries:  entries,
		}

		result, err := s.client.SendMessageBatch(ctx, input)
		if err != nil {
			span.RecordError(err)
			return nil, err
		}

		// Process successful messages
		for _, success := range result.Successful {
			allResults = append(allResults, MessageResult{
				ID:        *success.Id,
				MessageID: *success.MessageId,
				Success:   true,
			})
		}

		// Process failed messages
		for _, failed := range result.Failed {
			allResults = append(allResults, MessageResult{
				ID:           *failed.Id,
				Success:      false,
				ErrorCode:    *failed.Code,
				ErrorMessage: *failed.Message,
			})
		}
	}

	span.SetAttributes(attribute.Int("messaging.successful_messages", len(allResults)))
	return allResults, nil
}

// ReceiveMessage receives messages from SQS
func (s *SQS) ReceiveMessage(ctx context.Context, queueURL string, maxMessages int, waitTimeSeconds int) ([]Message, error) {
	// Always request tenant_id as a message attribute for multi-tenant support
	return s.ReceiveMessageWithAttributes(ctx, queueURL, maxMessages, waitTimeSeconds, nil, nil)
}

// ReceiveMessageWithAttributes receives messages with specific attributes
func (s *SQS) ReceiveMessageWithAttributes(ctx context.Context, queueURL string, maxMessages int, waitTimeSeconds int, attributeNames []string, messageAttributeNames []string) ([]Message, error) {
	ctx, span := tracer.Start(ctx, "SQS.ReceiveMessage",
		trace.WithSpanKind(trace.SpanKindConsumer),
		trace.WithAttributes(
			attribute.String("messaging.system", "aws_sqs"),
			attribute.String("messaging.operation", "receive"),
			attribute.String("messaging.source", queueURL),
			attribute.String("aws.region", s.Config.Region),
			attribute.Int("messaging.max_messages", maxMessages),
			attribute.Int("messaging.wait_time_seconds", waitTimeSeconds),
		))
	defer span.End()

	input := &sqs.ReceiveMessageInput{
		QueueUrl:            aws.String(queueURL),
		MaxNumberOfMessages: int32(maxMessages),
		WaitTimeSeconds:     int32(waitTimeSeconds),
	}

	// Add attribute names if provided
	if len(attributeNames) > 0 {
		var attrs []types.MessageSystemAttributeName
		for _, attr := range attributeNames {
			attrs = append(attrs, types.MessageSystemAttributeName(attr))
		}
		input.MessageSystemAttributeNames = attrs
		span.SetAttributes(attribute.Int("messaging.system_attributes_count", len(attributeNames)))
	}

	// Add message attribute names if provided
	if len(messageAttributeNames) > 0 {
		input.MessageAttributeNames = messageAttributeNames
		span.SetAttributes(attribute.Int("messaging.message_attributes_count", len(messageAttributeNames)))
	}

	result, err := s.client.ReceiveMessage(ctx, input)
	if err != nil {
		span.RecordError(err)
		return nil, err
	}

	var messages []Message
	for _, msg := range result.Messages {
		message := Message{
			MessageID:     *msg.MessageId,
			ReceiptHandle: *msg.ReceiptHandle,
			Body:          *msg.Body,
		}

		// Convert attributes (system attributes)
		if msg.Attributes != nil {
			message.Attributes = make(map[string]string)
			for key, value := range msg.Attributes {
				message.Attributes[key] = value
			}
		}

		// Convert message attributes and extract tenant_id for multi-tenant support
		if msg.MessageAttributes != nil {
			message.MessageAttributes = make(map[string]string)
			for key, value := range msg.MessageAttributes {
				if value.StringValue != nil {
					message.MessageAttributes[key] = *value.StringValue
				}
			}
		}

		// Add MD5 values
		if msg.MD5OfBody != nil {
			message.MD5OfBody = *msg.MD5OfBody
		}
		if msg.MD5OfMessageAttributes != nil {
			message.MD5OfMessageAttributes = *msg.MD5OfMessageAttributes
		}

		log.InfoWithContext(ctx, fmt.Sprintf("SQS dequeue: queue=%s, messageID=%s, payload=%s, attributes=%v",
			queueURL, message.MessageID, message.Body, message.MessageAttributes))

		messages = append(messages, message)
	}

	span.SetAttributes(attribute.Int("messaging.received_messages", len(messages)))
	return messages, nil
}

// DeleteMessage deletes a single message from SQS
func (s *SQS) DeleteMessage(ctx context.Context, queueURL string, receiptHandle string) error {
	ctx, span := tracer.Start(ctx, "SQS.DeleteMessage",
		trace.WithSpanKind(trace.SpanKindConsumer),
		trace.WithAttributes(
			attribute.String("messaging.system", "aws_sqs"),
			attribute.String("messaging.operation", "delete"),
			attribute.String("messaging.source", queueURL),
			attribute.String("aws.region", s.Config.Region),
		))
	defer span.End()

	input := &sqs.DeleteMessageInput{
		QueueUrl:      aws.String(queueURL),
		ReceiptHandle: aws.String(receiptHandle),
	}

	_, err := s.client.DeleteMessage(ctx, input)
	if err != nil {
		span.RecordError(err)
		return err
	}

	return nil
}

// DeleteMessageBatch deletes multiple messages from SQS
func (s *SQS) DeleteMessageBatch(ctx context.Context, queueURL string, receiptHandles []string) ([]MessageResult, error) {
	ctx, span := tracer.Start(ctx, "SQS.DeleteMessageBatch",
		trace.WithSpanKind(trace.SpanKindConsumer),
		trace.WithAttributes(
			attribute.String("messaging.system", "aws_sqs"),
			attribute.String("messaging.operation", "delete_batch"),
			attribute.String("messaging.source", queueURL),
			attribute.String("aws.region", s.Config.Region),
			attribute.Int("messaging.batch_size", len(receiptHandles)),
		))
	defer span.End()

	if len(receiptHandles) == 0 {
		return []MessageResult{}, nil
	}

	// SQS batch limit is 10 messages
	const maxBatchSize = 10
	var allResults []MessageResult

	for i := 0; i < len(receiptHandles); i += maxBatchSize {
		end := i + maxBatchSize
		if end > len(receiptHandles) {
			end = len(receiptHandles)
		}

		batch := receiptHandles[i:end]
		entries := make([]types.DeleteMessageBatchRequestEntry, len(batch))

		for j, receiptHandle := range batch {
			entries[j] = types.DeleteMessageBatchRequestEntry{
				Id:            aws.String(fmt.Sprintf("del_%d", j)),
				ReceiptHandle: aws.String(receiptHandle),
			}
		}

		input := &sqs.DeleteMessageBatchInput{
			QueueUrl: aws.String(queueURL),
			Entries:  entries,
		}

		result, err := s.client.DeleteMessageBatch(ctx, input)
		if err != nil {
			span.RecordError(err)
			return nil, err
		}

		// Process successful deletions
		for _, success := range result.Successful {
			allResults = append(allResults, MessageResult{
				ID:      *success.Id,
				Success: true,
			})
		}

		// Process failed deletions
		for _, failed := range result.Failed {
			allResults = append(allResults, MessageResult{
				ID:           *failed.Id,
				Success:      false,
				ErrorCode:    *failed.Code,
				ErrorMessage: *failed.Message,
			})
		}
	}

	span.SetAttributes(attribute.Int("messaging.successful_deletions", len(allResults)))
	return allResults, nil
}

// ChangeMessageVisibility changes the visibility timeout of a message
func (s *SQS) ChangeMessageVisibility(ctx context.Context, queueURL string, receiptHandle string, visibilityTimeout int) error {
	ctx, span := tracer.Start(ctx, "SQS.ChangeMessageVisibility",
		trace.WithSpanKind(trace.SpanKindConsumer),
		trace.WithAttributes(
			attribute.String("messaging.system", "aws_sqs"),
			attribute.String("messaging.operation", "change_visibility"),
			attribute.String("messaging.source", queueURL),
			attribute.String("aws.region", s.Config.Region),
			attribute.Int("messaging.visibility_timeout_seconds", visibilityTimeout),
		))
	defer span.End()

	input := &sqs.ChangeMessageVisibilityInput{
		QueueUrl:          aws.String(queueURL),
		ReceiptHandle:     aws.String(receiptHandle),
		VisibilityTimeout: int32(visibilityTimeout),
	}

	_, err := s.client.ChangeMessageVisibility(ctx, input)
	if err != nil {
		span.RecordError(err)
		return err
	}

	return nil
}

func (s *SQS) ListQueues(ctx context.Context) ([]string, error) {
	ctx, span := tracer.Start(ctx, "SQS.ListQueues",
		trace.WithSpanKind(trace.SpanKindClient),
		trace.WithAttributes(
			attribute.String("messaging.system", "aws_sqs"),
			attribute.String("messaging.operation", "list_queues"),
			attribute.String("aws.region", s.Config.Region),
		))
	defer span.End()

	result, err := s.client.ListQueues(ctx, &sqs.ListQueuesInput{})
	if err != nil {
		span.RecordError(err)
		return nil, err
	}

	span.SetAttributes(attribute.Int("messaging.queue_count", len(result.QueueUrls)))
	return result.QueueUrls, nil
}
