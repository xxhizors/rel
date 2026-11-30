package opensearch

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/xxhizors/rel/pkg/lib"
	"github.com/xxhizors/rel/pkg/log"
	"github.com/opensearch-project/opensearch-go/v2"
	"github.com/opensearch-project/opensearch-go/v2/opensearchapi"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"
	"go.uber.org/zap"
)

// OpenSearch implements the BaseOpenSearch interface
type OpenSearch struct {
	Client *opensearch.Client
	Config *OpenSearchConfig
}

var tracer = otel.Tracer("opensearch")

// Ensure OpenSearch implements BaseOpenSearch interface
var _ BaseOpenSearch = (*OpenSearch)(nil)

// NewOpenSearch creates a new OpenSearch client
func NewOpenSearch(config *OpenSearchConfig) *OpenSearch {
	os := &OpenSearch{
		Config: config,
	}

	err := os.connect(lib.NewCustomContext(context.Background()))
	if err.IsNotEmpty() {
		log.ErrorWithContext(context.Background(), fmt.Sprintf("Error connecting to OpenSearch: %v", err))
	}
	return os
}

// Connect establishes connection to OpenSearch
func (es *OpenSearch) connect(ctx lib.CustomContext) lib.CustomError {
	spanCtx, span := tracer.Start(ctx.Ctx, "OpenSearch.connect",
		trace.WithSpanKind(trace.SpanKindClient),
		trace.WithAttributes(
			attribute.String("db.system", "opensearch"),
			attribute.StringSlice("db.opensearch.addresses", es.Config.Addresses),
		))
	defer span.End()
	ctx = lib.NewCustomContext(spanCtx)

	cfg := opensearch.Config{
		Addresses:  es.Config.Addresses,
		Username:   es.Config.Username,
		Password:   es.Config.Password,
		MaxRetries: es.Config.Retries,
	}

	client, err := opensearch.NewClient(cfg)
	if err != nil {
		span.RecordError(err)
		return lib.NewCustomError(ctx, lib.ErrorCodeSearchError, err)
	}

	es.Client = client

	// Test connection
	if err := es.Ping(ctx); err.IsNotEmpty() {
		if err.Error != nil {
			span.RecordError(err.Error)
		}
		return err
	}

	log.InfoWithContext(ctx.Ctx, fmt.Sprintf("OpenSearch connected successfully to %v", es.Config.Addresses))
	return lib.EmptyCustomError()
}

// Close closes the OpenSearch connection
func (es *OpenSearch) Close() error {
	// OpenSearch client doesn't have a Close method, but we can clean up resources
	return nil
}

// Ping tests the connection to OpenSearch
func (es *OpenSearch) Ping(ctx lib.CustomContext) lib.CustomError {
	spanCtx, span := tracer.Start(ctx.Ctx, "OpenSearch.Ping",
		trace.WithSpanKind(trace.SpanKindClient),
		trace.WithAttributes(
			attribute.String("db.system", "opensearch"),
			attribute.StringSlice("db.opensearch.addresses", es.Config.Addresses),
		))
	defer span.End()
	ctx = lib.NewCustomContext(spanCtx)

	pingRequest := opensearchapi.PingRequest{}
	pingResponse, err := pingRequest.Do(ctx.Ctx, es.Client)
	if err != nil {
		span.RecordError(err)
		return lib.NewCustomError(ctx, lib.ErrorCodeSearchError, err)
	}
	defer func() {
		if closeErr := pingResponse.Body.Close(); closeErr != nil {
			span.RecordError(closeErr)
			log.ErrorWithContext(ctx.Ctx, "failed to close ping response body", zap.Error(closeErr))
		}
	}()

	if pingResponse.StatusCode != 200 {
		statusErr := fmt.Errorf("ping failed with status: %d", pingResponse.StatusCode)
		span.RecordError(statusErr)
		return lib.NewCustomErrorWithError(ctx, lib.ErrorCodeSearchError, statusErr.Error())
	}

	return lib.EmptyCustomError()
}

// CreateIndex creates a new index with optional mapping
func (es *OpenSearch) CreateIndex(ctx lib.CustomContext, indexName string, mapping map[string]interface{}) lib.CustomError {
	spanCtx, span := tracer.Start(ctx.Ctx, "OpenSearch.CreateIndex",
		trace.WithSpanKind(trace.SpanKindClient),
		trace.WithAttributes(
			attribute.String("db.system", "opensearch"),
			attribute.String("db.operation", "indices.create"),
			attribute.String("db.opensearch.index", indexName),
		))
	defer span.End()
	ctx = lib.NewCustomContext(spanCtx)

	body := map[string]interface{}{
		"settings": map[string]interface{}{
			"number_of_shards":   1,
			"number_of_replicas": 1,
		},
	}

	if mapping != nil {
		body["mappings"] = mapping
	}

	bodyBytes, err := json.Marshal(body)
	if err != nil {
		span.RecordError(err)
		return lib.NewCustomError(ctx, lib.ErrorCodeSearchError, err)
	}

	createIndexRequest := opensearchapi.IndicesCreateRequest{
		Index: indexName,
		Body:  bytes.NewReader(bodyBytes),
	}

	response, err := createIndexRequest.Do(ctx.Ctx, es.Client)
	if err != nil {
		span.RecordError(err)
		return lib.NewCustomError(ctx, lib.ErrorCodeSearchError, err)
	}
	defer func() {
		if closeErr := response.Body.Close(); closeErr != nil {
			span.RecordError(closeErr)
			log.ErrorWithContext(ctx.Ctx, "failed to close create index response body", zap.Error(closeErr))
		}
	}()

	if response.StatusCode != 200 && response.StatusCode != 201 {
		statusErr := fmt.Errorf("failed to create index: %d", response.StatusCode)
		span.RecordError(statusErr)
		return lib.NewCustomErrorWithError(ctx, lib.ErrorCodeSearchError, statusErr.Error())
	}

	return lib.EmptyCustomError()
}

// DeleteIndex deletes an index
func (es *OpenSearch) DeleteIndex(ctx lib.CustomContext, indexName string) lib.CustomError {
	spanCtx, span := tracer.Start(ctx.Ctx, "OpenSearch.DeleteIndex",
		trace.WithSpanKind(trace.SpanKindClient),
		trace.WithAttributes(
			attribute.String("db.system", "opensearch"),
			attribute.String("db.operation", "indices.delete"),
			attribute.String("db.opensearch.index", indexName),
		))
	defer span.End()
	ctx = lib.NewCustomContext(spanCtx)

	deleteIndexRequest := opensearchapi.IndicesDeleteRequest{
		Index: []string{indexName},
	}

	response, err := deleteIndexRequest.Do(ctx.Ctx, es.Client)
	if err != nil {
		span.RecordError(err)
		return lib.NewCustomError(ctx, lib.ErrorCodeSearchError, err)
	}
	defer func() {
		if closeErr := response.Body.Close(); closeErr != nil {
			span.RecordError(closeErr)
			log.ErrorWithContext(ctx.Ctx, "failed to close delete index response body", zap.Error(closeErr))
		}
	}()

	if response.StatusCode != 200 && response.StatusCode != 404 {
		statusErr := fmt.Errorf("failed to delete index: %d", response.StatusCode)
		span.RecordError(statusErr)
		return lib.NewCustomErrorWithError(ctx, lib.ErrorCodeSearchError, statusErr.Error())
	}

	return lib.EmptyCustomError()
}

// IndexExists checks if an index exists
func (es *OpenSearch) IndexExists(ctx lib.CustomContext, indexName string) (bool, lib.CustomError) {
	spanCtx, span := tracer.Start(ctx.Ctx, "OpenSearch.IndexExists",
		trace.WithSpanKind(trace.SpanKindClient),
		trace.WithAttributes(
			attribute.String("db.system", "opensearch"),
			attribute.String("db.operation", "indices.exists"),
			attribute.String("db.opensearch.index", indexName),
		))
	defer span.End()
	ctx = lib.NewCustomContext(spanCtx)

	existsRequest := opensearchapi.IndicesExistsRequest{
		Index: []string{indexName},
	}

	response, err := existsRequest.Do(ctx.Ctx, es.Client)
	if err != nil {
		span.RecordError(err)
		return false, lib.NewCustomError(ctx, lib.ErrorCodeSearchError, err)
	}
	defer func() {
		if closeErr := response.Body.Close(); closeErr != nil {
			span.RecordError(closeErr)
			log.ErrorWithContext(ctx.Ctx, "failed to close index response body", zap.Error(closeErr))
		}
	}()

	return response.StatusCode == 200, lib.EmptyCustomError()
}

// IndexDocument indexes a document
func (es *OpenSearch) IndexDocument(ctx lib.CustomContext, indexName string, documentID string, document interface{}) lib.CustomError {
	spanCtx, span := tracer.Start(ctx.Ctx, "OpenSearch.IndexDocument",
		trace.WithSpanKind(trace.SpanKindClient),
		trace.WithAttributes(
			attribute.String("db.system", "opensearch"),
			attribute.String("db.operation", "index"),
			attribute.String("db.opensearch.index", indexName),
			attribute.String("db.opensearch.id", documentID),
		))
	defer span.End()
	ctx = lib.NewCustomContext(spanCtx)

	bodyBytes, err := json.Marshal(document)
	if err != nil {
		span.RecordError(err)
		return lib.NewCustomError(ctx, lib.ErrorCodeSearchError, err)
	}

	indexRequest := opensearchapi.IndexRequest{
		Index:      indexName,
		DocumentID: documentID,
		Body:       bytes.NewReader(bodyBytes),
	}

	response, err := indexRequest.Do(ctx.Ctx, es.Client)
	if err != nil {
		span.RecordError(err)
		return lib.NewCustomError(ctx, lib.ErrorCodeSearchError, err)
	}
	defer func() {
		if closeErr := response.Body.Close(); closeErr != nil {
			span.RecordError(closeErr)
			log.ErrorWithContext(ctx.Ctx, "failed to close index document response body", zap.Error(closeErr))
		}
	}()

	if response.StatusCode != 200 && response.StatusCode != 201 {
		statusErr := fmt.Errorf("failed to index document: %d", response.StatusCode)
		span.RecordError(statusErr)
		return lib.NewCustomErrorWithError(ctx, lib.ErrorCodeSearchError, statusErr.Error())
	}

	return lib.EmptyCustomError()
}

// GetDocument retrieves a document by ID
func (es *OpenSearch) GetDocument(ctx lib.CustomContext, indexName string, documentID string, dest interface{}) lib.CustomError {
	spanCtx, span := tracer.Start(ctx.Ctx, "OpenSearch.GetDocument",
		trace.WithSpanKind(trace.SpanKindClient),
		trace.WithAttributes(
			attribute.String("db.system", "opensearch"),
			attribute.String("db.operation", "get"),
			attribute.String("db.opensearch.index", indexName),
			attribute.String("db.opensearch.id", documentID),
		))
	defer span.End()
	ctx = lib.NewCustomContext(spanCtx)

	getRequest := opensearchapi.GetRequest{
		Index:      indexName,
		DocumentID: documentID,
	}

	response, err := getRequest.Do(ctx.Ctx, es.Client)
	if err != nil {
		span.RecordError(err)
		return lib.NewCustomError(ctx, lib.ErrorCodeSearchError, err)
	}
	defer func() {
		if closeErr := response.Body.Close(); closeErr != nil {
			span.RecordError(closeErr)
			log.ErrorWithContext(ctx.Ctx, "failed to close get document response body", zap.Error(closeErr))
		}
	}()

	if response.StatusCode == 404 {
		statusErr := fmt.Errorf("document not found")
		span.RecordError(statusErr)
		return lib.NewCustomError(ctx, lib.ErrorCodeNotFound, fmt.Errorf("document not found"))
	}

	if response.StatusCode != 200 {
		statusErr := fmt.Errorf("failed to get document: %d", response.StatusCode)
		span.RecordError(statusErr)
		return lib.NewCustomErrorWithError(ctx, lib.ErrorCodeSearchError, statusErr.Error())
	}

	var data map[string]interface{}
	if decodeErr := json.NewDecoder(response.Body).Decode(&data); decodeErr != nil {
		span.RecordError(decodeErr)
		return lib.NewCustomError(ctx, lib.ErrorCodeSearchError, decodeErr)
	}

	sourceBytes, marshalErr := json.Marshal(data["_source"])
	if marshalErr != nil {
		span.RecordError(marshalErr)
		return lib.NewCustomError(ctx, lib.ErrorCodeSearchError, marshalErr)
	}

	if decodeErr := json.NewDecoder(bytes.NewReader(sourceBytes)).Decode(dest); decodeErr != nil {
		span.RecordError(decodeErr)
		return lib.NewCustomError(ctx, lib.ErrorCodeSearchError, decodeErr)
	}

	return lib.EmptyCustomError()
}

// UpdateDocument updates a document with new fields or changes existing fields
func (es *OpenSearch) UpdateDocument(ctx lib.CustomContext, indexName string, documentID string, updateData map[string]interface{}) lib.CustomError {
	spanCtx, span := tracer.Start(ctx.Ctx, "OpenSearch.UpdateDocument",
		trace.WithSpanKind(trace.SpanKindClient),
		trace.WithAttributes(
			attribute.String("db.system", "opensearch"),
			attribute.String("db.operation", "update"),
			attribute.String("db.opensearch.index", indexName),
			attribute.String("db.opensearch.id", documentID),
		))
	defer span.End()
	ctx = lib.NewCustomContext(spanCtx)
	bodyBytes, err := json.Marshal(map[string]interface{}{
		"doc": updateData,
	})
	if err != nil {
		span.RecordError(err)
		return lib.NewCustomError(ctx, lib.ErrorCodeSearchError, err)
	}

	updateRequest := opensearchapi.UpdateRequest{
		Index:      indexName,
		DocumentID: documentID,
		Body:       bytes.NewReader(bodyBytes),
	}

	response, err := updateRequest.Do(ctx.Ctx, es.Client)
	if err != nil {
		span.RecordError(err)
		return lib.NewCustomError(ctx, lib.ErrorCodeSearchError, err)
	}
	defer func() {
		if closeErr := response.Body.Close(); closeErr != nil {
			span.RecordError(closeErr)
			log.ErrorWithContext(ctx.Ctx, "failed to close response body", zap.Error(closeErr))
		}
	}()

	if response.StatusCode != 200 && response.StatusCode != 201 {
		statusErr := fmt.Errorf("failed to update document: %d", response.StatusCode)
		span.RecordError(statusErr)
		return lib.NewCustomError(ctx, lib.ErrorCodeSearchError, statusErr)
	}

	return lib.EmptyCustomError()
}

// DeleteDocument deletes a document
func (es *OpenSearch) DeleteDocument(ctx lib.CustomContext, indexName string, documentID string) lib.CustomError {
	spanCtx, span := tracer.Start(ctx.Ctx, "OpenSearch.DeleteDocument",
		trace.WithSpanKind(trace.SpanKindClient),
		trace.WithAttributes(
			attribute.String("db.system", "opensearch"),
			attribute.String("db.operation", "delete"),
			attribute.String("db.opensearch.index", indexName),
			attribute.String("db.opensearch.id", documentID),
		))
	defer span.End()
	ctx = lib.NewCustomContext(spanCtx)

	deleteRequest := opensearchapi.DeleteRequest{
		Index:      indexName,
		DocumentID: documentID,
	}

	response, err := deleteRequest.Do(ctx.Ctx, es.Client)
	if err != nil {
		span.RecordError(err)
		return lib.NewCustomError(ctx, lib.ErrorCodeSearchError, err)
	}
	defer func() {
		if closeErr := response.Body.Close(); closeErr != nil {
			span.RecordError(closeErr)
			log.ErrorWithContext(ctx.Ctx, "failed to close response body", zap.Error(closeErr))
		}
	}()

	if response.StatusCode != 200 && response.StatusCode != 404 {
		statusErr := fmt.Errorf("failed to delete document: %d", response.StatusCode)
		span.RecordError(statusErr)
		return lib.NewCustomError(ctx, lib.ErrorCodeSearchError, statusErr)
	}

	return lib.EmptyCustomError()
}

// DocumentExists checks if a document exists
func (es *OpenSearch) DocumentExists(ctx lib.CustomContext, indexName string, documentID string) (bool, lib.CustomError) {
	spanCtx, span := tracer.Start(ctx.Ctx, "OpenSearch.DocumentExists",
		trace.WithSpanKind(trace.SpanKindClient),
		trace.WithAttributes(
			attribute.String("db.system", "opensearch"),
			attribute.String("db.operation", "exists"),
			attribute.String("db.opensearch.index", indexName),
			attribute.String("db.opensearch.id", documentID),
		))
	defer span.End()
	ctx = lib.NewCustomContext(spanCtx)

	existsRequest := opensearchapi.ExistsRequest{
		Index:      indexName,
		DocumentID: documentID,
	}

	response, err := existsRequest.Do(ctx.Ctx, es.Client)
	if err != nil {
		span.RecordError(err)
		return false, lib.NewCustomError(ctx, lib.ErrorCodeSearchError, err)
	}
	defer func() {
		if closeErr := response.Body.Close(); closeErr != nil {
			span.RecordError(closeErr)
			log.ErrorWithContext(ctx.Ctx, "failed to close response body", zap.Error(closeErr))
		}
	}()

	if response.StatusCode != 200 && response.StatusCode != 404 {
		statusErr := fmt.Errorf("failed to check document existence: %d", response.StatusCode)
		span.RecordError(statusErr)
		return false, lib.NewCustomError(ctx, lib.ErrorCodeSearchError, statusErr)
	}

	return response.StatusCode == 200, lib.EmptyCustomError()
}

// BulkIndex performs bulk indexing operations
func (es *OpenSearch) BulkIndex(ctx lib.CustomContext, indexName string, documents []map[string]interface{}) lib.CustomError {
	spanCtx, span := tracer.Start(ctx.Ctx, "OpenSearch.BulkIndex",
		trace.WithSpanKind(trace.SpanKindClient),
		trace.WithAttributes(
			attribute.String("db.system", "opensearch"),
			attribute.String("db.operation", "bulk"),
			attribute.String("db.opensearch.index", indexName),
		))
	defer span.End()
	ctx = lib.NewCustomContext(spanCtx)

	var bulkBody strings.Builder

	for _, doc := range documents {
		// Add action line
		action := map[string]interface{}{
			"index": map[string]interface{}{
				"_index": indexName,
			},
		}
		actionBytes, _ := json.Marshal(action)
		bulkBody.Write(actionBytes)
		bulkBody.WriteString("\n")

		// Add document line
		docBytes, _ := json.Marshal(doc)
		bulkBody.Write(docBytes)
		bulkBody.WriteString("\n")
	}

	bulkRequest := opensearchapi.BulkRequest{
		Body: strings.NewReader(bulkBody.String()),
	}

	response, err := bulkRequest.Do(ctx.Ctx, es.Client)
	if err != nil {
		span.RecordError(err)
		return lib.NewCustomError(ctx, lib.ErrorCodeSearchError, err)
	}
	defer func() {
		if closeErr := response.Body.Close(); closeErr != nil {
			span.RecordError(closeErr)
			log.ErrorWithContext(ctx.Ctx, "failed to close response body", zap.Error(closeErr))
		}
	}()

	if response.StatusCode != 200 {
		statusErr := fmt.Errorf("bulk index failed: %d", response.StatusCode)
		span.RecordError(statusErr)
		return lib.NewCustomError(ctx, lib.ErrorCodeSearchError, statusErr)
	}

	return lib.EmptyCustomError()
}

// BulkDelete performs bulk delete operations
func (es *OpenSearch) BulkDelete(ctx lib.CustomContext, indexName string, documentIDs []string) lib.CustomError {
	spanCtx, span := tracer.Start(ctx.Ctx, "OpenSearch.BulkDelete",
		trace.WithSpanKind(trace.SpanKindClient),
		trace.WithAttributes(
			attribute.String("db.system", "opensearch"),
			attribute.String("db.operation", "bulk"),
			attribute.String("db.opensearch.index", indexName),
		))
	defer span.End()
	ctx = lib.NewCustomContext(spanCtx)

	var bulkBody strings.Builder

	for _, docID := range documentIDs {
		// Add action line
		action := map[string]interface{}{
			"delete": map[string]interface{}{
				"_index": indexName,
				"_id":    docID,
			},
		}
		actionBytes, _ := json.Marshal(action)
		bulkBody.Write(actionBytes)
		bulkBody.WriteString("\n")
	}

	bulkRequest := opensearchapi.BulkRequest{
		Body: strings.NewReader(bulkBody.String()),
	}

	response, err := bulkRequest.Do(ctx.Ctx, es.Client)
	if err != nil {
		span.RecordError(err)
		return lib.NewCustomError(ctx, lib.ErrorCodeSearchError, err)
	}
	defer func() {
		if closeErr := response.Body.Close(); closeErr != nil {
			span.RecordError(closeErr)
			log.ErrorWithContext(ctx.Ctx, "Failed to close response body", zap.Error(closeErr))
		}
	}()

	if response.StatusCode != 200 {
		statusErr := fmt.Errorf("bulk delete failed: %d", response.StatusCode)
		span.RecordError(statusErr)
		return lib.NewCustomErrorWithError(ctx, lib.ErrorCodeSearchError, statusErr.Error())
	}

	return lib.EmptyCustomError()
}

// BulkUpdate performs bulk update operations.
func (es *OpenSearch) BulkUpdate(ctx lib.CustomContext, indexName string, updates map[string]map[string]interface{}) lib.CustomError {
	spanCtx, span := tracer.Start(ctx.Ctx, "OpenSearch.BulkUpdate",
		trace.WithSpanKind(trace.SpanKindClient),
		trace.WithAttributes(
			attribute.String("db.system", "opensearch"),
			attribute.String("db.operation", "bulk"),
			attribute.String("db.opensearch.index", indexName),
		))
	defer span.End()
	ctx = lib.NewCustomContext(spanCtx)

	if len(updates) == 0 {
		return lib.EmptyCustomError()
	}
	var bulkBody strings.Builder
	for docID, update := range updates {
		action := map[string]interface{}{
			"update": map[string]interface{}{
				"_index": indexName,
				"_id":    docID,
			},
		}
		actionBytes, _ := json.Marshal(action)
		bulkBody.Write(actionBytes)
		bulkBody.WriteString("\n")
		payload := update
		if payload == nil {
			payload = map[string]interface{}{}
		}
		if _, hasDoc := payload["doc"]; !hasDoc {
			if _, hasScript := payload["script"]; !hasScript {
				payload = map[string]interface{}{"doc": payload}
			}
		}
		payloadBytes, _ := json.Marshal(payload)
		bulkBody.Write(payloadBytes)
		bulkBody.WriteString("\n")
	}
	bulkRequest := opensearchapi.BulkRequest{
		Body: strings.NewReader(bulkBody.String()),
	}
	response, doErr := bulkRequest.Do(ctx.Ctx, es.Client)
	if doErr != nil {
		span.RecordError(doErr)
		return lib.NewCustomError(ctx, lib.ErrorCodeSearchError, doErr)
	}
	defer func() {
		if closeErr := response.Body.Close(); closeErr != nil {
			span.RecordError(closeErr)
			log.ErrorWithContext(ctx.Ctx, "failed to close response body", zap.Error(closeErr))
		}
	}()
	if response.StatusCode != 200 {
		statusErr := fmt.Errorf("bulk update failed: %d", response.StatusCode)
		span.RecordError(statusErr)
		return lib.NewCustomErrorWithError(ctx, lib.ErrorCodeSearchError, statusErr.Error())
	}
	var bulkResponse struct {
		Errors bool `json:"errors"`
		Items  []map[string]struct {
			ID     string                 `json:"_id"`
			Status int                    `json:"status"`
			Error  map[string]interface{} `json:"error,omitempty"`
		} `json:"items"`
	}
	if err := json.NewDecoder(response.Body).Decode(&bulkResponse); err != nil {
		span.RecordError(err)
		return lib.NewCustomError(ctx, lib.ErrorCodeSearchError, err)
	}
	if bulkResponse.Errors {
		for _, item := range bulkResponse.Items {
			if updateItem, ok := item["update"]; ok && updateItem.Status >= 300 {
				if updateItem.Status == 404 {
					if updateItem.Error != nil {
						if errType, _ := updateItem.Error["type"].(string); errType == "document_missing_exception" {
							span.RecordError(fmt.Errorf("bulk update skipping missing document id %s", updateItem.ID))
							log.WarnWithContext(ctx.Ctx, fmt.Sprintf("BulkUpdate: skipping missing document id %s", updateItem.ID))
							continue
						}
					}
				}
				if len(updateItem.Error) > 0 {
					statusErr := fmt.Errorf("bulk update item failed for id %s with status %d: %v", updateItem.ID, updateItem.Status, updateItem.Error)
					span.RecordError(statusErr)
					return lib.NewCustomErrorWithError(ctx, lib.ErrorCodeSearchError, statusErr.Error())
				}
				statusErr := fmt.Errorf("bulk update item failed for id %s with status %d", updateItem.ID, updateItem.Status)
				span.RecordError(statusErr)
				return lib.NewCustomErrorWithError(ctx, lib.ErrorCodeSearchError, statusErr.Error())
			}
		}
	}
	return lib.EmptyCustomError()
}

// Search performs a search query
func (es *OpenSearch) Search(ctx lib.CustomContext, indexName string, query map[string]interface{}) (*SearchResult, lib.CustomError) {
	return es.SearchWithPagination(ctx, indexName, query, 0, 10)
}

// SearchWithPagination performs a search query with pagination
func (es *OpenSearch) SearchWithPagination(ctx lib.CustomContext, indexName string, query map[string]interface{}, from, size int) (*SearchResult, lib.CustomError) {
	spanCtx, span := tracer.Start(ctx.Ctx, "OpenSearch.SearchWithPagination",
		trace.WithSpanKind(trace.SpanKindClient),
		trace.WithAttributes(
			attribute.String("db.system", "opensearch"),
			attribute.String("db.operation", "search"),
			attribute.String("db.opensearch.index", indexName),
			attribute.Int("db.opensearch.from", from),
			attribute.Int("db.opensearch.size", size),
		))
	defer span.End()
	ctx = lib.NewCustomContext(spanCtx)
	if query["query"] == nil {
		statusErr := fmt.Errorf("query is required")
		span.RecordError(statusErr)
		return nil, lib.NewCustomError(ctx, lib.ErrorCodeSearchError, statusErr)
	}
	queryCopy := make(map[string]interface{}, len(query)+2)
	for key, val := range query {
		queryCopy[key] = val
	}
	queryCopy["from"] = from
	queryCopy["size"] = size
	bodyBytes, err := json.Marshal(queryCopy)
	if err != nil {
		span.RecordError(err)
		log.ErrorWithContext(ctx.Ctx, fmt.Sprintf("Error marshalling query: %v", err))
		return nil, lib.NewCustomError(ctx, lib.ErrorCodeSearchError, err)
	}
	searchRequest := opensearchapi.SearchRequest{
		Index: []string{indexName},
		Body:  bytes.NewReader(bodyBytes),
	}

	response, err := searchRequest.Do(ctx.Ctx, es.Client)
	if err != nil {
		span.RecordError(err)
		log.ErrorWithContext(ctx.Ctx, "Search failed", zap.Any("response", response), zap.Error(err))
		return nil, lib.NewCustomError(ctx, lib.ErrorCodeSearchError, err)
	}
	defer func() {
		if closeErr := response.Body.Close(); closeErr != nil {
			span.RecordError(closeErr)
			log.ErrorWithContext(ctx.Ctx, "Failed to close response body", zap.Error(closeErr))
		}
	}()

	if response.StatusCode != 200 {
		statusErr := fmt.Errorf("search failed: %d", response.StatusCode)
		// log whole response
		log.ErrorWithContext(ctx.Ctx, "Search failed", zap.Any("response", response))
		span.RecordError(statusErr)
		return nil, lib.NewCustomErrorWithError(ctx, lib.ErrorCodeSearchError, statusErr.Error())
	}

	var result map[string]interface{}
	if err := json.NewDecoder(response.Body).Decode(&result); err != nil {
		span.RecordError(err)
		return nil, lib.NewCustomError(ctx, lib.ErrorCodeSearchError, err)
	}

	hitsTop, ok := result["hits"].(map[string]interface{})
	if !ok {
		statusErr := fmt.Errorf("invalid search response: missing or invalid hits")
		span.RecordError(statusErr)
		return nil, lib.NewCustomErrorWithError(ctx, lib.ErrorCodeSearchError, statusErr.Error())
	}

	hits, ok := hitsTop["hits"].([]interface{})
	if !ok {
		statusErr := fmt.Errorf("invalid search response: hits is not an array")
		span.RecordError(statusErr)
		return nil, lib.NewCustomErrorWithError(ctx, lib.ErrorCodeSearchError, statusErr.Error())
	}

	var results []interface{}
	for _, hit := range hits {
		hitMap, ok := hit.(map[string]interface{})
		if !ok {
			statusErr := fmt.Errorf("invalid search response: hit is not an object")
			span.RecordError(statusErr)
			return nil, lib.NewCustomErrorWithError(ctx, lib.ErrorCodeSearchError, statusErr.Error())
		}
		source := hitMap["_source"]
		results = append(results, source)
	}

	totalVal, ok := hitsTop["total"]
	if !ok {
		statusErr := fmt.Errorf("invalid search response: missing total")
		span.RecordError(statusErr)
		return nil, lib.NewCustomErrorWithError(ctx, lib.ErrorCodeSearchError, statusErr.Error())
	}
	var total float64
	switch v := totalVal.(type) {
	case float64:
		total = v
	case map[string]interface{}:
		val, ok := v["value"].(float64)
		if !ok {
			statusErr := fmt.Errorf("invalid search response: total.value is not a number")
			span.RecordError(statusErr)
			return nil, lib.NewCustomErrorWithError(ctx, lib.ErrorCodeSearchError, statusErr.Error())
		}
		total = val
	default:
		statusErr := fmt.Errorf("invalid search response: total has unexpected type")
		span.RecordError(statusErr)
		return nil, lib.NewCustomErrorWithError(ctx, lib.ErrorCodeSearchError, statusErr.Error())
	}

	var aggregations map[string]interface{}
	updatedAggregations, ok := result["aggregations"].(map[string]interface{})
	if ok {
		aggregations = updatedAggregations
	}

	return &SearchResult{
		Total:        int64(total),
		Hits:         results,
		Aggregations: aggregations,
	}, lib.EmptyCustomError()
}

// raw search query as input and complete raw JSON response
func (es *OpenSearch) RawSearch(ctx lib.CustomContext, indexName string, query map[string]interface{}) (map[string]interface{}, lib.CustomError) {
	spanCtx, span := tracer.Start(ctx.Ctx, "OpenSearch.RawSearch",
		trace.WithSpanKind(trace.SpanKindClient),
		trace.WithAttributes(
			attribute.String("db.system", "opensearch"),
			attribute.String("db.operation", "search"),
			attribute.String("db.opensearch.index", indexName),
		))
	defer span.End()
	ctx = lib.NewCustomContext(spanCtx)
	if query["query"] == nil {
		statusErr := fmt.Errorf("query is required")
		span.RecordError(statusErr)
		return nil, lib.NewCustomError(ctx, lib.ErrorCodeSearchError, statusErr)
	}

	bodyBytes, err := json.Marshal(query)
	if err != nil {
		span.RecordError(err)
		return nil, lib.NewCustomError(ctx, lib.ErrorCodeSearchError, err)
	}
	searchRequest := opensearchapi.SearchRequest{
		Index: []string{indexName},
		Body:  bytes.NewReader(bodyBytes),
	}

	response, err := searchRequest.Do(ctx.Ctx, es.Client)
	if err != nil {
		span.RecordError(err)
		return nil, lib.NewCustomError(ctx, lib.ErrorCodeSearchError, err)
	}
	defer func() {
		if closeErr := response.Body.Close(); closeErr != nil {
			span.RecordError(closeErr)
			log.ErrorWithContext(ctx.Ctx, "failed to close response body", zap.Error(closeErr))
		}
	}()

	if response.StatusCode != 200 {
		statusErr := fmt.Errorf("search failed: %d", response.StatusCode)
		span.RecordError(statusErr)
		return nil, lib.NewCustomErrorWithError(ctx, lib.ErrorCodeSearchError, statusErr.Error())
	}

	var result map[string]interface{}
	if err := json.NewDecoder(response.Body).Decode(&result); err != nil {
		span.RecordError(err)
		return nil, lib.NewCustomError(ctx, lib.ErrorCodeSearchError, err)
	}

	return result, lib.EmptyCustomError()
}

// RawExplain explains why a document matches (or doesn't match) a query
func (es *OpenSearch) RawExplain(ctx lib.CustomContext, indexName string, documentID string, query map[string]interface{}) (map[string]interface{}, lib.CustomError) {
	spanCtx, span := tracer.Start(ctx.Ctx, "OpenSearch.RawExplain",
		trace.WithSpanKind(trace.SpanKindClient),
		trace.WithAttributes(
			attribute.String("db.system", "opensearch"),
			attribute.String("db.operation", "explain"),
			attribute.String("db.opensearch.index", indexName),
			attribute.String("db.opensearch.id", documentID),
		))
	defer span.End()
	ctx = lib.NewCustomContext(spanCtx)
	bodyBytes, err := json.Marshal(query)
	if err != nil {
		span.RecordError(err)
		return nil, lib.NewCustomError(ctx, lib.ErrorCodeSearchError, err)
	}

	explainRequest := opensearchapi.ExplainRequest{
		Index:      indexName,
		DocumentID: documentID,
		Body:       bytes.NewReader(bodyBytes),
	}

	response, err := explainRequest.Do(ctx.Ctx, es.Client)
	if err != nil {
		span.RecordError(err)
		return nil, lib.NewCustomError(ctx, lib.ErrorCodeSearchError, err)
	}
	defer func() {
		if closeErr := response.Body.Close(); closeErr != nil {
			span.RecordError(closeErr)
			log.ErrorWithContext(ctx.Ctx, "failed to close response body", zap.Error(closeErr))
		}
	}()

	if response.StatusCode != 200 {
		statusErr := fmt.Errorf("explain failed: %d", response.StatusCode)
		span.RecordError(statusErr)
		return nil, lib.NewCustomErrorWithError(ctx, lib.ErrorCodeSearchError, statusErr.Error())
	}

	var result map[string]interface{}
	if err := json.NewDecoder(response.Body).Decode(&result); err != nil {
		span.RecordError(err)
		return nil, lib.NewCustomError(ctx, lib.ErrorCodeSearchError, err)
	}

	return result, lib.EmptyCustomError()
}

// Count counts documents matching a query
func (es *OpenSearch) Count(ctx lib.CustomContext, indexName string, query map[string]interface{}) (int64, lib.CustomError) {
	spanCtx, span := tracer.Start(ctx.Ctx, "OpenSearch.Count",
		trace.WithSpanKind(trace.SpanKindClient),
		trace.WithAttributes(
			attribute.String("db.system", "opensearch"),
			attribute.String("db.operation", "count"),
			attribute.String("db.opensearch.index", indexName),
		))
	defer span.End()
	ctx = lib.NewCustomContext(spanCtx)
	if query["query"] == nil {
		statusErr := fmt.Errorf("query is required")
		span.RecordError(statusErr)
		return 0, lib.NewCustomErrorWithError(ctx, lib.ErrorCodeSearchError, statusErr.Error())
	}
	bodyBytes, err := json.Marshal(query)
	if err != nil {
		span.RecordError(err)
		return 0, lib.NewCustomErrorWithError(ctx, lib.ErrorCodeSearchError, err.Error())
	}

	countRequest := opensearchapi.CountRequest{
		Index: []string{indexName},
		Body:  bytes.NewReader(bodyBytes),
	}

	response, err := countRequest.Do(ctx.Ctx, es.Client)
	if err != nil {
		span.RecordError(err)
		return 0, lib.NewCustomError(ctx, lib.ErrorCodeSearchError, err)
	}
	defer func() {
		if closeErr := response.Body.Close(); closeErr != nil {
			span.RecordError(closeErr)
			log.ErrorWithContext(ctx.Ctx, "failed to close response body", zap.Error(closeErr))
		}
	}()

	if response.StatusCode != 200 {
		statusErr := fmt.Errorf("count failed: %d", response.StatusCode)
		span.RecordError(statusErr)
		return 0, lib.NewCustomErrorWithError(ctx, lib.ErrorCodeSearchError, statusErr.Error())
	}

	var result map[string]interface{}
	if err := json.NewDecoder(response.Body).Decode(&result); err != nil {
		span.RecordError(err)
		return 0, lib.NewCustomError(ctx, lib.ErrorCodeSearchError, err)
	}

	count, ok := result["count"].(float64)
	if !ok {
		statusErr := fmt.Errorf("invalid count response")
		span.RecordError(statusErr)
		return 0, lib.NewCustomErrorWithError(ctx, lib.ErrorCodeSearchError, statusErr.Error())
	}

	return int64(count), lib.EmptyCustomError()
}

// CreateAlias creates an alias for an index
func (es *OpenSearch) CreateAlias(ctx lib.CustomContext, indexName string, aliasName string) lib.CustomError {
	spanCtx, span := tracer.Start(ctx.Ctx, "OpenSearch.CreateAlias",
		trace.WithSpanKind(trace.SpanKindClient),
		trace.WithAttributes(
			attribute.String("db.system", "opensearch"),
			attribute.String("db.operation", "create"),
			attribute.String("db.opensearch.index", indexName),
			attribute.String("db.opensearch.alias", aliasName),
		))
	defer span.End()
	ctx = lib.NewCustomContext(spanCtx)
	aliasRequest := opensearchapi.IndicesPutAliasRequest{
		Index: []string{indexName},
		Name:  aliasName,
	}

	response, err := aliasRequest.Do(ctx.Ctx, es.Client)
	if err != nil {
		span.RecordError(err)
		return lib.NewCustomError(ctx, lib.ErrorCodeSearchError, err)
	}
	defer func() {
		if closeErr := response.Body.Close(); closeErr != nil {
			span.RecordError(closeErr)
			log.ErrorWithContext(ctx.Ctx, "failed to close response body", zap.Error(closeErr))
		}
	}()

	if response.StatusCode != 200 {
		statusErr := fmt.Errorf("failed to create alias: %d", response.StatusCode)
		span.RecordError(statusErr)
		return lib.NewCustomErrorWithError(ctx, lib.ErrorCodeSearchError, statusErr.Error())
	}

	return lib.EmptyCustomError()
}

// DeleteAlias deletes an alias
func (es *OpenSearch) DeleteAlias(ctx lib.CustomContext, indexName string, aliasName string) lib.CustomError {
	spanCtx, span := tracer.Start(ctx.Ctx, "OpenSearch.DeleteAlias",
		trace.WithSpanKind(trace.SpanKindClient),
		trace.WithAttributes(
			attribute.String("db.system", "opensearch"),
			attribute.String("db.operation", "delete"),
			attribute.String("db.opensearch.index", indexName),
			attribute.String("db.opensearch.alias", aliasName),
		))
	defer span.End()
	ctx = lib.NewCustomContext(spanCtx)
	aliasRequest := opensearchapi.IndicesDeleteAliasRequest{
		Index: []string{indexName},
		Name:  []string{aliasName},
	}

	response, err := aliasRequest.Do(ctx.Ctx, es.Client)
	if err != nil {
		span.RecordError(err)
		return lib.NewCustomError(ctx, lib.ErrorCodeSearchError, err)
	}
	defer func() {
		if closeErr := response.Body.Close(); closeErr != nil {
			span.RecordError(closeErr)
			log.ErrorWithContext(ctx.Ctx, "Failed to close response body", zap.Error(closeErr))
		}
	}()

	if response.StatusCode != 200 {
		statusErr := fmt.Errorf("failed to delete alias: %d", response.StatusCode)
		span.RecordError(statusErr)
		return lib.NewCustomErrorWithError(ctx, lib.ErrorCodeSearchError, statusErr.Error())
	}

	return lib.EmptyCustomError()
}

// GetAliases gets aliases for an index
func (es *OpenSearch) GetAliases(ctx lib.CustomContext, indexName string) (map[string]interface{}, lib.CustomError) {
	spanCtx, span := tracer.Start(ctx.Ctx, "OpenSearch.GetAliases",
		trace.WithSpanKind(trace.SpanKindClient),
		trace.WithAttributes(
			attribute.String("db.system", "opensearch"),
			attribute.String("db.operation", "get"),
			attribute.String("db.opensearch.index", indexName),
		))
	defer span.End()
	ctx = lib.NewCustomContext(spanCtx)
	aliasRequest := opensearchapi.IndicesGetAliasRequest{
		Index: []string{indexName},
	}

	response, err := aliasRequest.Do(ctx.Ctx, es.Client)
	if err != nil {
		span.RecordError(err)
		return nil, lib.NewCustomError(ctx, lib.ErrorCodeSearchError, err)
	}
	defer func() {
		if closeErr := response.Body.Close(); closeErr != nil {
			span.RecordError(closeErr)
			log.ErrorWithContext(ctx.Ctx, "failed to close response body", zap.Error(closeErr))
		}
	}()

	if response.StatusCode != 200 {
		statusErr := fmt.Errorf("failed to get aliases: %d", response.StatusCode)
		span.RecordError(statusErr)
		return nil, lib.NewCustomErrorWithError(ctx, lib.ErrorCodeSearchError, statusErr.Error())
	}

	var result map[string]interface{}
	if err := json.NewDecoder(response.Body).Decode(&result); err != nil {
		span.RecordError(err)
		return nil, lib.NewCustomError(ctx, lib.ErrorCodeSearchError, err)
	}

	return result, lib.EmptyCustomError()
}

// RefreshIndex refreshes an index
func (es *OpenSearch) RefreshIndex(ctx lib.CustomContext, indexName string) lib.CustomError {
	spanCtx, span := tracer.Start(ctx.Ctx, "OpenSearch.RefreshIndex",
		trace.WithSpanKind(trace.SpanKindClient),
		trace.WithAttributes(
			attribute.String("db.system", "opensearch"),
			attribute.String("db.operation", "refresh"),
			attribute.String("db.opensearch.index", indexName),
		))
	defer span.End()
	ctx = lib.NewCustomContext(spanCtx)
	refreshRequest := opensearchapi.IndicesRefreshRequest{
		Index: []string{indexName},
	}

	response, err := refreshRequest.Do(ctx.Ctx, es.Client)
	if err != nil {
		span.RecordError(err)
		return lib.NewCustomError(ctx, lib.ErrorCodeSearchError, err)
	}
	defer func() {
		if closeErr := response.Body.Close(); closeErr != nil {
			span.RecordError(closeErr)
			log.ErrorWithContext(ctx.Ctx, "failed to close response body", zap.Error(closeErr))
		}
	}()

	if response.StatusCode != 200 {
		statusErr := fmt.Errorf("failed to refresh index: %d", response.StatusCode)
		span.RecordError(statusErr)
		return lib.NewCustomErrorWithError(ctx, lib.ErrorCodeSearchError, statusErr.Error())
	}

	return lib.EmptyCustomError()
}

// FlushIndex flushes an index
func (es *OpenSearch) FlushIndex(ctx lib.CustomContext, indexName string) lib.CustomError {
	spanCtx, span := tracer.Start(ctx.Ctx, "OpenSearch.FlushIndex",
		trace.WithSpanKind(trace.SpanKindClient),
		trace.WithAttributes(
			attribute.String("db.system", "opensearch"),
			attribute.String("db.operation", "flush"),
			attribute.String("db.opensearch.index", indexName),
		))
	defer span.End()
	ctx = lib.NewCustomContext(spanCtx)
	flushRequest := opensearchapi.IndicesFlushRequest{
		Index: []string{indexName},
	}

	response, err := flushRequest.Do(ctx.Ctx, es.Client)
	if err != nil {
		span.RecordError(err)
		return lib.NewCustomError(ctx, lib.ErrorCodeSearchError, err)
	}
	defer func() {
		if closeErr := response.Body.Close(); closeErr != nil {
			span.RecordError(closeErr)
			log.ErrorWithContext(ctx.Ctx, "failed to close response body", zap.Error(closeErr))
		}
	}()

	if response.StatusCode != 200 {
		statusErr := fmt.Errorf("failed to flush index: %d", response.StatusCode)
		span.RecordError(statusErr)
		return lib.NewCustomErrorWithError(ctx, lib.ErrorCodeSearchError, statusErr.Error())
	}

	return lib.EmptyCustomError()
}

// GetClusterHealth gets cluster health information
func (es *OpenSearch) GetClusterHealth(ctx lib.CustomContext) (map[string]interface{}, lib.CustomError) {
	spanCtx, span := tracer.Start(ctx.Ctx, "OpenSearch.GetClusterHealth",
		trace.WithSpanKind(trace.SpanKindClient),
		trace.WithAttributes(
			attribute.String("db.system", "opensearch"),
			attribute.String("db.operation", "get"),
			attribute.String("db.opensearch.cluster", "health"),
		))
	defer span.End()
	ctx = lib.NewCustomContext(spanCtx)
	healthRequest := opensearchapi.ClusterHealthRequest{}

	response, err := healthRequest.Do(ctx.Ctx, es.Client)
	if err != nil {
		span.RecordError(err)
		return nil, lib.NewCustomError(ctx, lib.ErrorCodeSearchError, err)
	}
	defer func() {
		if closeErr := response.Body.Close(); closeErr != nil {
			span.RecordError(closeErr)
			log.ErrorWithContext(ctx.Ctx, "Failed to close response body", zap.Error(closeErr))
		}
	}()

	if response.StatusCode != 200 {
		statusErr := fmt.Errorf("failed to get cluster health: %d", response.StatusCode)
		span.RecordError(statusErr)
		return nil, lib.NewCustomErrorWithError(ctx, lib.ErrorCodeSearchError, statusErr.Error())
	}

	var result map[string]interface{}
	if err := json.NewDecoder(response.Body).Decode(&result); err != nil {
		span.RecordError(err)
		return nil, lib.NewCustomError(ctx, lib.ErrorCodeSearchError, err)
	}

	return result, lib.EmptyCustomError()
}

// GetIndexStats gets index statistics
func (es *OpenSearch) GetIndexStats(ctx lib.CustomContext, indexName string) (map[string]interface{}, lib.CustomError) {
	spanCtx, span := tracer.Start(ctx.Ctx, "OpenSearch.GetIndexStats",
		trace.WithSpanKind(trace.SpanKindClient),
		trace.WithAttributes(
			attribute.String("db.system", "opensearch"),
			attribute.String("db.operation", "get"),
			attribute.String("db.opensearch.index", indexName),
		))
	defer span.End()
	ctx = lib.NewCustomContext(spanCtx)
	statsRequest := opensearchapi.IndicesStatsRequest{
		Index: []string{indexName},
	}

	response, err := statsRequest.Do(ctx.Ctx, es.Client)
	if err != nil {
		span.RecordError(err)
		return nil, lib.NewCustomError(ctx, lib.ErrorCodeSearchError, err)
	}
	defer func() {
		if closeErr := response.Body.Close(); closeErr != nil {
			span.RecordError(closeErr)
			log.ErrorWithContext(ctx.Ctx, "failed to close response body", zap.Error(closeErr))
		}
	}()

	if response.StatusCode != 200 {
		statusErr := fmt.Errorf("failed to get index stats: %d", response.StatusCode)
		span.RecordError(statusErr)
		return nil, lib.NewCustomError(ctx, lib.ErrorCodeSearchError, statusErr)
	}

	var result map[string]interface{}
	if err := json.NewDecoder(response.Body).Decode(&result); err != nil {
		span.RecordError(err)
		return nil, lib.NewCustomError(ctx, lib.ErrorCodeSearchError, err)
	}

	return result, lib.EmptyCustomError()
}
