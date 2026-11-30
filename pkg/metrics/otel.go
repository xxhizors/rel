package metrics

import (
	"context"
	"log"
	"os"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/exporters/otlp/otlpmetric/otlpmetricgrpc"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracegrpc"
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/propagation"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
)

// MetricsConfig configures the metrics/tracing setup
type MetricsConfig struct {
	// ServiceName is the name of the service for tracing
	ServiceName string
	// CollectorURL is the OTLP collector endpoint
	CollectorURL string
}

type MetricsAdapter struct {
	meter       metric.Meter
	serviceName string
}

var globalMetricsAdapter *MetricsAdapter

// InitTracer initializes tracing with service name from SERVICE_NAME env var
func InitTracer() func(context.Context) error {
	serviceName := os.Getenv("SERVICE_NAME")
	if serviceName == "" {
		serviceName = "go-commons"
	}
	return InitTracerWithConfig(MetricsConfig{ServiceName: serviceName})
}

// InitTracerWithConfig initializes tracing with custom config
func InitTracerWithConfig(config MetricsConfig) func(context.Context) error {
	var secureOption otlptracegrpc.Option

	collectorURL := config.CollectorURL
	if collectorURL == "" {
		collectorURL = os.Getenv("OTEL_EXPORTER_OTLP_ENDPOINT")
	}
	if collectorURL == "" {
		collectorURL = "localhost:4317"
	}

	secureOption = otlptracegrpc.WithInsecure()

	exporter, err := otlptrace.New(
		context.Background(),
		otlptracegrpc.NewClient(
			secureOption,
			otlptracegrpc.WithEndpoint(collectorURL),
		),
	)

	if err != nil {
		log.Fatalf("Failed to create exporter: %v", err)
	}

	env := os.Getenv("ENV")
	serviceName := config.ServiceName
	if env != "" {
		serviceName = serviceName + "-" + env
	}

	resources, err := resource.New(
		context.Background(),
		resource.WithAttributes(
			attribute.String("service.name", serviceName),
			attribute.String("library.language", "go"),
		),
	)
	if err != nil {
		log.Fatalf("Could not set resources: %v", err)
	}

	otel.SetTracerProvider(
		sdktrace.NewTracerProvider(
			sdktrace.WithSampler(sdktrace.AlwaysSample()),
			sdktrace.WithBatcher(exporter),
			sdktrace.WithResource(resources),
		),
	)

	otel.SetTextMapPropagator(propagation.NewCompositeTextMapPropagator(propagation.TraceContext{}))

	metricExporter, err := otlpmetricgrpc.New(context.Background(), otlpmetricgrpc.WithInsecure(), otlpmetricgrpc.WithEndpoint(collectorURL))
	if err != nil {
		log.Fatalf("Failed to create metric exporter: %v", err)
	}

	meterProvider := sdkmetric.NewMeterProvider(
		sdkmetric.WithResource(resources),
		sdkmetric.WithReader(sdkmetric.NewPeriodicReader(metricExporter)),
	)

	otel.SetMeterProvider(meterProvider)

	meterName := serviceName + "-metrics"
	globalMetricsAdapter = &MetricsAdapter{
		meter:       meterProvider.Meter(meterName),
		serviceName: serviceName,
	}

	return exporter.Shutdown
}

func GetMetricsAdapter() *MetricsAdapter {
	if globalMetricsAdapter == nil {
		log.Printf("Metrics adapter not initialized. Call InitTracer() first.")
		return nil
	}
	return globalMetricsAdapter
}

func (ma *MetricsAdapter) metricName(name string) string {
	return ma.serviceName + "-" + name
}

func (ma *MetricsAdapter) IncrementCounter(name string, value int64, attributes ...attribute.KeyValue) {
	if ma == nil {
		return
	}

	counter, err := ma.meter.Int64Counter(ma.metricName(name))
	if err != nil {
		log.Printf("Failed to create counter: %v", err)
		return
	}

	counter.Add(context.Background(), value, metric.WithAttributes(attributes...))
}

func (ma *MetricsAdapter) IncrementFloatCounter(name string, value float64, attributes ...attribute.KeyValue) {
	if ma == nil {
		return
	}

	counter, err := ma.meter.Float64Counter(ma.metricName(name))
	if err != nil {
		log.Printf("Failed to create counter: %v", err)
		return
	}

	counter.Add(context.Background(), value, metric.WithAttributes(attributes...))
}

func (ma *MetricsAdapter) SetInt64Gauge(name string, value int64, attributes ...attribute.KeyValue) {
	if ma == nil {
		return
	}

	counter, err := ma.meter.Int64Gauge(ma.metricName(name))
	if err != nil {
		log.Printf("Failed to create gauge: %v", err)
		return
	}

	counter.Record(context.Background(), value, metric.WithAttributes(attributes...))
}

func (ma *MetricsAdapter) SetFloatGauge(name string, value float64, attributes ...attribute.KeyValue) {
	if ma == nil {
		return
	}

	counter, err := ma.meter.Float64Gauge(ma.metricName(name))
	if err != nil {
		log.Printf("Failed to create gauge: %v", err)
		return
	}

	counter.Record(context.Background(), value, metric.WithAttributes(attributes...))
}

func (ma *MetricsAdapter) RecordHistogram(name string, value float64, attributes ...attribute.KeyValue) {
	if ma == nil {
		return
	}

	histogram, err := ma.meter.Float64Histogram(ma.metricName(name))
	if err != nil {
		log.Printf("Failed to create histogram: %v", err)
		return
	}

	histogram.Record(context.Background(), value, metric.WithAttributes(attributes...))
}
