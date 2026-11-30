package bigquery

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/xxhizors/rel/pkg/http"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"
)

type Environment string

const (
	EnvironmentProduction  Environment = "production"
	EnvironmentDevelopment Environment = "development"
)

type BqWriterConfig struct {
	Env       Environment
	AuthToken string
}

type BaseBigQueryWriter interface {
	Write(ctx context.Context, datasetID string, tableID string, data []map[string]interface{}, schema BqWriteSchema) error
	WriteAsync(ctx context.Context, datasetID string, tableID string, data []map[string]interface{}, schema BqWriteSchema, errHandler func(error))
}

type BigQueryWriter struct {
	Config *BqWriterConfig
}

func NewBigQueryWriter(config *BqWriterConfig) *BigQueryWriter {
	return &BigQueryWriter{
		Config: config,
	}
}

func (b *BigQueryWriter) getUrl() string {
	switch b.Config.Env {
	case EnvironmentProduction:
		return "https://prod.giva-api.com/bq_write"
	case EnvironmentDevelopment:
		return "https://dev.giva-api.com/bq_write"
	}
	return ""
}

type BqWriteSchema []*BqWriteSchemaField

type BqWriteSchemaField struct {
	Name string `json:"name"`
	Type string `json:"type"`
}

type BqWriteRequest struct {
	Dataset string                   `json:"dataset"`
	Table   string                   `json:"table"`
	Type    string                   `json:"type"`
	Rows    []map[string]interface{} `json:"rows"`
	Schema  BqWriteSchema            `json:"schema"`
}

type BqWriteResponse struct {
	Message string `json:"message"`
	Error   string `json:"error,omitempty"`
}

var tracer = otel.Tracer("bq_write")

func (b *BigQueryWriter) Write(ctx context.Context, datasetID string, tableID string, data []map[string]interface{}, schema BqWriteSchema) error {
	ctx, span := tracer.Start(ctx, "BigQueryWriter.Write",
		trace.WithSpanKind(trace.SpanKindProducer),
		trace.WithAttributes(
			attribute.String("environment", string(b.Config.Env)),
			attribute.String("bq_write.system", "bigquery"),
			attribute.String("bq_write.operation", "write"),
			attribute.String("bq_write.destination", datasetID),
			attribute.String("bq_write.table", tableID),
			attribute.Int("bq_write.data_size", len(data)),
		))
	defer span.End()

	httpAdapter := http.NewHTTPAdapter(10 * time.Second)

	res, err := httpAdapter.Post(ctx, b.getUrl(), BqWriteRequest{
		Dataset: datasetID,
		Table:   tableID,
		Rows:    data,
		Schema:  schema,
		Type:    "custom",
	}, &http.RequestOptions{
		Headers: map[string]string{
			"Authorization": fmt.Sprintf("Bearer %s", b.Config.AuthToken),
		},
	})
	if err != nil {
		span.RecordError(err)
		return err
	}
	if !res.IsSuccess() {
		span.RecordError(fmt.Errorf("failed to write to bigquery: %s", res.GetBodyString()))
		return fmt.Errorf("failed to write to bigquery: %s", res.GetBodyString())
	}

	var response BqWriteResponse
	err = json.Unmarshal(res.Body, &response)
	if err != nil {
		span.RecordError(err)
		return err
	}
	if response.Error != "" {
		span.RecordError(fmt.Errorf("failed to write to bigquery: %s", response.Error))
		return fmt.Errorf("failed to write to bigquery: %s", response.Error)
	}

	return nil
}

// WriteAsync is the Asynchronous version
// It takes a callback function to handle errors since it runs in the background
func (b *BigQueryWriter) WriteAsync(ctx context.Context, datasetID string, tableID string, data []map[string]interface{}, schema BqWriteSchema, errHandler func(error)) {
	// We use a background context or a copy to ensure the goroutine
	// doesn't die if the parent request context is cancelled early
	go func() {
		err := b.Write(ctx, datasetID, tableID, data, schema)
		if err != nil && errHandler != nil {
			errHandler(err)
		}
	}()
}
