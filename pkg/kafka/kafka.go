package kafka

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"time"

	"github.com/IBM/sarama"
)

// Message represents a Kafka message
type Message struct {
	Topic     string
	Key       []byte
	Value     []byte
	Headers   []sarama.RecordHeader
	Timestamp time.Time
}

// ProducerMessage represents a message to be produced
type ProducerMessage struct {
	Topic   string
	Key     []byte
	Value   []byte
	Headers map[string]string
}

// ConsumerMessage represents a message received from Kafka
type ConsumerMessage struct {
	Topic     string
	Partition int32
	Offset    int64
	Key       []byte
	Value     []byte
	Headers   map[string]string
	Timestamp time.Time
}

// Producer interface for Kafka producer operations
type Producer interface {
	SendMessage(ctx context.Context, msg *ProducerMessage) error
	SendMessages(ctx context.Context, messages []*ProducerMessage) error
	Close() error
}

// Consumer interface for Kafka consumer operations
type Consumer interface {
	Subscribe(topics []string) error
	Unsubscribe() error
	Consume(ctx context.Context, handler func(*ConsumerMessage) error) error
	Close() error
}

// Config holds Kafka configuration
type Config struct {
	Brokers          []string
	Version          string
	ClientID         string
	SecurityProtocol string
	SASLMechanism    string
	SASLUsername     string
	SASLPassword     string
	SSLEnabled       bool
	SSLCertFile      string
	SSLKeyFile       string
	SSLCAFile        string
	ProducerConfig   ProducerConfig
	ConsumerConfig   ConsumerConfig
}

// ProducerConfig holds producer-specific configuration
type ProducerConfig struct {
	RequiredAcks    sarama.RequiredAcks
	MaxMessageBytes int
	Compression     string
	RetryMax        int
	RetryBackoff    time.Duration
	FlushFrequency  time.Duration
	FlushMessages   int
	FlushBytes      int
}

// ConsumerConfig holds consumer-specific configuration
type ConsumerConfig struct {
	GroupID           string
	AutoOffsetReset   string
	SessionTimeout    time.Duration
	HeartbeatInterval time.Duration
	MaxWaitTime       time.Duration
	MaxProcessingTime time.Duration
	FetchMin          int32
	FetchDefault      int32
	FetchMax          int32
}

// DefaultConfig returns a default configuration for MSK
func DefaultConfig() *Config {
	return &Config{
		Version:          "2.8.1",
		ClientID:         "go-commons-kafka-client",
		SecurityProtocol: "PLAINTEXT",
		ProducerConfig: ProducerConfig{
			RequiredAcks:    sarama.WaitForAll,
			MaxMessageBytes: 1000000,
			Compression:     "snappy",
			RetryMax:        3,
			RetryBackoff:    100 * time.Millisecond,
			FlushFrequency:  100 * time.Millisecond,
			FlushMessages:   100,
			FlushBytes:      1000000,
		},
		ConsumerConfig: ConsumerConfig{
			AutoOffsetReset:   "latest",
			SessionTimeout:    30 * time.Second,
			HeartbeatInterval: 3 * time.Second,
			MaxWaitTime:       250 * time.Millisecond,
			MaxProcessingTime: 100 * time.Millisecond,
			FetchMin:          1,
			FetchDefault:      1024 * 1024,
			FetchMax:          0,
		},
	}
}

// KafkaProducer implements the Producer interface for MSK
type KafkaProducer struct {
	producer sarama.SyncProducer
	config   *Config
}

// KafkaConsumer implements the Consumer interface for MSK
type KafkaConsumer struct {
	consumer sarama.ConsumerGroup
	config   *Config
	topics   []string
	handler  func(*ConsumerMessage) error
}

// NewKafkaProducer creates a new MSK producer
func NewKafkaProducer(config *Config) (Producer, error) {
	saramaConfig, err := createProducerConfig(config)
	if err != nil {
		return nil, fmt.Errorf("failed to create producer config: %w", err)
	}

	producer, err := sarama.NewSyncProducer(config.Brokers, saramaConfig)
	if err != nil {
		return nil, fmt.Errorf("failed to create producer: %w", err)
	}

	return &KafkaProducer{
		producer: producer,
		config:   config,
	}, nil
}

// NewKafkaConsumer creates a new MSK consumer
func NewKafkaConsumer(config *Config) (Consumer, error) {
	saramaConfig, err := createConsumerConfig(config)
	if err != nil {
		return nil, fmt.Errorf("failed to create consumer config: %w", err)
	}

	consumer, err := sarama.NewConsumerGroup(config.Brokers, config.ConsumerConfig.GroupID, saramaConfig)
	if err != nil {
		return nil, fmt.Errorf("failed to create consumer: %w", err)
	}

	return &KafkaConsumer{
		consumer: consumer,
		config:   config,
	}, nil
}

// SendMessage sends a single message to Kafka
func (p *KafkaProducer) SendMessage(ctx context.Context, msg *ProducerMessage) error {
	saramaMsg := &sarama.ProducerMessage{
		Topic: msg.Topic,
		Key:   sarama.ByteEncoder(msg.Key),
		Value: sarama.ByteEncoder(msg.Value),
	}

	// Add headers if provided
	if msg.Headers != nil {
		saramaMsg.Headers = make([]sarama.RecordHeader, 0, len(msg.Headers))
		for key, value := range msg.Headers {
			saramaMsg.Headers = append(saramaMsg.Headers, sarama.RecordHeader{
				Key:   []byte(key),
				Value: []byte(value),
			})
		}
	}

	partition, offset, err := p.producer.SendMessage(saramaMsg)
	if err != nil {
		return fmt.Errorf("failed to send message to topic %s: %w", msg.Topic, err)
	}

	// Log success (you might want to use a proper logger here)
	fmt.Printf("Message sent to topic %s, partition %d, offset %d\n", msg.Topic, partition, offset)
	return nil
}

// SendMessages sends multiple messages to Kafka
func (p *KafkaProducer) SendMessages(ctx context.Context, messages []*ProducerMessage) error {
	saramaMessages := make([]*sarama.ProducerMessage, len(messages))

	for i, msg := range messages {
		saramaMsg := &sarama.ProducerMessage{
			Topic: msg.Topic,
			Key:   sarama.ByteEncoder(msg.Key),
			Value: sarama.ByteEncoder(msg.Value),
		}

		// Add headers if provided
		if msg.Headers != nil {
			saramaMsg.Headers = make([]sarama.RecordHeader, 0, len(msg.Headers))
			for key, value := range msg.Headers {
				saramaMsg.Headers = append(saramaMsg.Headers, sarama.RecordHeader{
					Key:   []byte(key),
					Value: []byte(value),
				})
			}
		}

		saramaMessages[i] = saramaMsg
	}

	err := p.producer.SendMessages(saramaMessages)
	if err != nil {
		return fmt.Errorf("failed to send messages: %w", err)
	}

	fmt.Printf("Successfully sent %d messages\n", len(messages))
	return nil
}

// Close closes the producer
func (p *KafkaProducer) Close() error {
	return p.producer.Close()
}

// Subscribe subscribes to topics
func (c *KafkaConsumer) Subscribe(topics []string) error {
	c.topics = topics
	return nil
}

// Unsubscribe unsubscribes from topics
func (c *KafkaConsumer) Unsubscribe() error {
	c.topics = nil
	return nil
}

// Consume starts consuming messages from subscribed topics
func (c *KafkaConsumer) Consume(ctx context.Context, handler func(*ConsumerMessage) error) error {
	c.handler = handler

	consumerGroup := &consumerGroupHandler{
		handler: handler,
	}

	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
			err := c.consumer.Consume(ctx, c.topics, consumerGroup)
			if err != nil {
				return fmt.Errorf("error from consumer: %w", err)
			}
		}
	}
}

// Close closes the consumer
func (c *KafkaConsumer) Close() error {
	return c.consumer.Close()
}

// consumerGroupHandler implements sarama.ConsumerGroupHandler
type consumerGroupHandler struct {
	handler func(*ConsumerMessage) error
}

// Setup is called at the beginning of a new session
func (h *consumerGroupHandler) Setup(sarama.ConsumerGroupSession) error {
	return nil
}

// Cleanup is called at the end of a session
func (h *consumerGroupHandler) Cleanup(sarama.ConsumerGroupSession) error {
	return nil
}

// ConsumeClaim handles messages from a claim
func (h *consumerGroupHandler) ConsumeClaim(session sarama.ConsumerGroupSession, claim sarama.ConsumerGroupClaim) error {
	for message := range claim.Messages() {
		consumerMsg := &ConsumerMessage{
			Topic:     message.Topic,
			Partition: message.Partition,
			Offset:    message.Offset,
			Key:       message.Key,
			Value:     message.Value,
			Headers:   make(map[string]string),
			Timestamp: message.Timestamp,
		}

		// Convert headers
		for _, header := range message.Headers {
			consumerMsg.Headers[string(header.Key)] = string(header.Value)
		}

		// Process message
		if err := h.handler(consumerMsg); err != nil {
			fmt.Printf("Error processing message: %v\n", err)
			// You might want to implement dead letter queue logic here
			continue
		}

		// Mark message as processed
		session.MarkMessage(message, "")
	}

	return nil
}

// Helper functions to create Sarama configurations
func createProducerConfig(config *Config) (*sarama.Config, error) {
	saramaConfig := sarama.NewConfig()

	// Set Kafka version
	version, err := sarama.ParseKafkaVersion(config.Version)
	if err != nil {
		return nil, fmt.Errorf("invalid kafka version: %w", err)
	}
	saramaConfig.Version = version

	// Set client ID
	saramaConfig.ClientID = config.ClientID

	// Configure producer settings
	saramaConfig.Producer.RequiredAcks = config.ProducerConfig.RequiredAcks
	saramaConfig.Producer.MaxMessageBytes = config.ProducerConfig.MaxMessageBytes
	saramaConfig.Producer.Retry.Max = config.ProducerConfig.RetryMax
	saramaConfig.Producer.Retry.Backoff = config.ProducerConfig.RetryBackoff
	saramaConfig.Producer.Flush.Frequency = config.ProducerConfig.FlushFrequency
	saramaConfig.Producer.Flush.Messages = config.ProducerConfig.FlushMessages
	saramaConfig.Producer.Flush.Bytes = config.ProducerConfig.FlushBytes

	// Set compression
	switch config.ProducerConfig.Compression {
	case "gzip":
		saramaConfig.Producer.Compression = sarama.CompressionGZIP
	case "snappy":
		saramaConfig.Producer.Compression = sarama.CompressionSnappy
	case "lz4":
		saramaConfig.Producer.Compression = sarama.CompressionLZ4
	case "zstd":
		saramaConfig.Producer.Compression = sarama.CompressionZSTD
	default:
		saramaConfig.Producer.Compression = sarama.CompressionNone
	}

	// Configure security settings
	if err := configureSecurity(saramaConfig, config); err != nil {
		return nil, err
	}

	return saramaConfig, nil
}

func createConsumerConfig(config *Config) (*sarama.Config, error) {
	saramaConfig := sarama.NewConfig()

	// Set Kafka version
	version, err := sarama.ParseKafkaVersion(config.Version)
	if err != nil {
		return nil, fmt.Errorf("invalid kafka version: %w", err)
	}
	saramaConfig.Version = version

	// Set client ID
	saramaConfig.ClientID = config.ClientID

	// Configure consumer settings
	saramaConfig.Consumer.Group.Session.Timeout = config.ConsumerConfig.SessionTimeout
	saramaConfig.Consumer.Group.Heartbeat.Interval = config.ConsumerConfig.HeartbeatInterval
	saramaConfig.Consumer.MaxWaitTime = config.ConsumerConfig.MaxWaitTime
	saramaConfig.Consumer.MaxProcessingTime = config.ConsumerConfig.MaxProcessingTime
	saramaConfig.Consumer.Fetch.Min = config.ConsumerConfig.FetchMin
	saramaConfig.Consumer.Fetch.Default = config.ConsumerConfig.FetchDefault
	saramaConfig.Consumer.Fetch.Max = config.ConsumerConfig.FetchMax

	// Set auto offset reset
	switch config.ConsumerConfig.AutoOffsetReset {
	case "earliest":
		saramaConfig.Consumer.Offsets.Initial = sarama.OffsetOldest
	case "latest":
		saramaConfig.Consumer.Offsets.Initial = sarama.OffsetNewest
	default:
		saramaConfig.Consumer.Offsets.Initial = sarama.OffsetNewest
	}

	// Configure security settings
	if err := configureSecurity(saramaConfig, config); err != nil {
		return nil, err
	}

	return saramaConfig, nil
}

func configureSecurity(saramaConfig *sarama.Config, config *Config) error {
	switch config.SecurityProtocol {
	case "PLAINTEXT":
		// No additional configuration needed
	case "SASL_PLAINTEXT", "SASL_SSL":
		saramaConfig.Net.SASL.Enable = true
		saramaConfig.Net.SASL.Mechanism = sarama.SASLTypePlaintext
		saramaConfig.Net.SASL.User = config.SASLUsername
		saramaConfig.Net.SASL.Password = config.SASLPassword

		if config.SecurityProtocol == "SASL_SSL" {
			saramaConfig.Net.TLS.Enable = true
		}
	case "SSL":
		saramaConfig.Net.TLS.Enable = true
		if config.SSLCertFile != "" && config.SSLKeyFile != "" {
			saramaConfig.Net.TLS.Config = &tls.Config{
				Certificates: []tls.Certificate{},
			}
		}
	}

	return nil
}

// Utility functions for common operations
func (p *KafkaProducer) SendJSON(ctx context.Context, topic string, key []byte, data interface{}) error {
	jsonData, err := json.Marshal(data)
	if err != nil {
		return fmt.Errorf("failed to marshal JSON: %w", err)
	}

	msg := &ProducerMessage{
		Topic: topic,
		Key:   key,
		Value: jsonData,
	}

	return p.SendMessage(ctx, msg)
}

func (p *KafkaProducer) SendJSONWithHeaders(ctx context.Context, topic string, key []byte, data interface{}, headers map[string]string) error {
	jsonData, err := json.Marshal(data)
	if err != nil {
		return fmt.Errorf("failed to marshal JSON: %w", err)
	}

	msg := &ProducerMessage{
		Topic:   topic,
		Key:     key,
		Value:   jsonData,
		Headers: headers,
	}

	return p.SendMessage(ctx, msg)
}
