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

// BqReaderConfig configures the BigQuery reader. It targets the same Giva API gateway as
// the writer; Env selects the host and AuthToken authenticates the request.
type BqReaderConfig struct {
	Env       Environment
	AuthToken string
}

// BaseBigQueryReader runs a read query through the Giva API gateway and returns the
// result rows, one map per row keyed by column name.
type BaseBigQueryReader interface {
	Query(ctx context.Context, req BqQueryRequest) ([]map[string]interface{}, error)
}

type BigQueryReader struct {
	Config *BqReaderConfig
}

func NewBigQueryReader(config *BqReaderConfig) *BigQueryReader {
	return &BigQueryReader{
		Config: config,
	}
}

func (b *BigQueryReader) getUrl() string {
	switch b.Config.Env {
	case EnvironmentProduction:
		return "https://prod.giva-api.com/bq_query"
	case EnvironmentDevelopment:
		return "https://dev.giva-api.com/bq_query"
	}
	return ""
}

// BqQueryRequest is a read against the gateway's /bq_query endpoint. Supply either a raw
// Query or the name of a PreWritten query (one is required); Params binds named query
// parameters and Location optionally pins the BigQuery job location.
type BqQueryRequest struct {
	Query      string                 `json:"query,omitempty"`
	Params     map[string]interface{} `json:"params,omitempty"`
	Location   string                 `json:"location,omitempty"`
	PreWritten string                 `json:"preWritten,omitempty"`
}

// BqQueryResponse is the gateway's response envelope; Data holds one map per result row.
type BqQueryResponse struct {
	Success bool                     `json:"success"`
	Data    []map[string]interface{} `json:"data"`
	Error   string                   `json:"error,omitempty"`
}

var queryTracer = otel.Tracer("bq_query")

// Query executes a read against BigQuery through the gateway and returns the result rows.
func (b *BigQueryReader) Query(ctx context.Context, req BqQueryRequest) ([]map[string]interface{}, error) {
	ctx, span := queryTracer.Start(ctx, "BigQueryReader.Query",
		trace.WithSpanKind(trace.SpanKindClient),
		trace.WithAttributes(
			attribute.String("environment", string(b.Config.Env)),
			attribute.String("bq_query.system", "bigquery"),
			attribute.String("bq_query.operation", "query"),
			attribute.Bool("bq_query.pre_written", req.PreWritten != ""),
		))
	defer span.End()

	httpAdapter := http.NewHTTPAdapter(600 * time.Second)

	res, err := httpAdapter.Post(ctx, b.getUrl(), req, &http.RequestOptions{
		Headers: map[string]string{
			"Authorization": fmt.Sprintf("Bearer %s", b.Config.AuthToken),
		},
	})
	if err != nil {
		span.RecordError(err)
		return nil, err
	}
	if !res.IsSuccess() {
		err := fmt.Errorf("failed to query bigquery: %s", res.GetBodyString())
		span.RecordError(err)
		return nil, err
	}

	var response BqQueryResponse
	if err := json.Unmarshal(res.Body, &response); err != nil {
		span.RecordError(err)
		return nil, err
	}
	if !response.Success {
		err := fmt.Errorf("failed to query bigquery: %s", response.Error)
		span.RecordError(err)
		return nil, err
	}

	return response.Data, nil
}
