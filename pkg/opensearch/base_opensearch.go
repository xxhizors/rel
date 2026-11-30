package opensearch

import (
	"time"

	"github.com/xxhizors/rel/pkg/lib"
)

// BaseOpenSearch defines the interface for OpenSearch operations
type BaseOpenSearch interface {
	// Connection Management
	Close() error
	Ping(ctx lib.CustomContext) lib.CustomError

	// Index Operations
	CreateIndex(ctx lib.CustomContext, indexName string, mapping map[string]interface{}) lib.CustomError
	DeleteIndex(ctx lib.CustomContext, indexName string) lib.CustomError
	IndexExists(ctx lib.CustomContext, indexName string) (bool, lib.CustomError)

	// Document Operations
	IndexDocument(ctx lib.CustomContext, indexName string, documentID string, document interface{}) lib.CustomError
	GetDocument(ctx lib.CustomContext, indexName string, documentID string, dest interface{}) lib.CustomError
	UpdateDocument(ctx lib.CustomContext, indexName string, documentID string, updateData map[string]interface{}) lib.CustomError
	DeleteDocument(ctx lib.CustomContext, indexName string, documentID string) lib.CustomError
	DocumentExists(ctx lib.CustomContext, indexName string, documentID string) (bool, lib.CustomError)

	// Bulk Operations
	BulkIndex(ctx lib.CustomContext, indexName string, documents []map[string]interface{}) lib.CustomError
	BulkDelete(ctx lib.CustomContext, indexName string, documentIDs []string) lib.CustomError
	BulkUpdate(ctx lib.CustomContext, indexName string, updates map[string]map[string]interface{}) lib.CustomError

	// Search Operations
	Search(ctx lib.CustomContext, indexName string, query map[string]interface{}) (*SearchResult, lib.CustomError)
	SearchWithPagination(ctx lib.CustomContext, indexName string, query map[string]interface{}, from, size int) (*SearchResult, lib.CustomError)
	RawSearch(ctx lib.CustomContext, indexName string, query map[string]interface{}) (map[string]interface{}, lib.CustomError)
	RawExplain(ctx lib.CustomContext, indexName string, documentID string, query map[string]interface{}) (map[string]interface{}, lib.CustomError)
	Count(ctx lib.CustomContext, indexName string, query map[string]interface{}) (int64, lib.CustomError)

	// Alias Operations
	CreateAlias(ctx lib.CustomContext, indexName string, aliasName string) lib.CustomError
	DeleteAlias(ctx lib.CustomContext, indexName string, aliasName string) lib.CustomError
	GetAliases(ctx lib.CustomContext, indexName string) (map[string]interface{}, lib.CustomError)

	// Utility Operations
	RefreshIndex(ctx lib.CustomContext, indexName string) lib.CustomError
	FlushIndex(ctx lib.CustomContext, indexName string) lib.CustomError
	GetClusterHealth(ctx lib.CustomContext) (map[string]interface{}, lib.CustomError)
	GetIndexStats(ctx lib.CustomContext, indexName string) (map[string]interface{}, lib.CustomError)
}

// SearchResult represents a generic search result
type SearchResult struct {
	Total        int64                  `json:"total"`
	Hits         []interface{}          `json:"hits"`
	Aggregations map[string]interface{} `json:"aggregations,omitempty"`
}

// OpenSearchConfig holds configuration for OpenSearch connection
type OpenSearchConfig struct {
	Addresses []string
	Username  string
	Password  string
	Timeout   time.Duration
	Retries   int
	Insecure  bool
}
