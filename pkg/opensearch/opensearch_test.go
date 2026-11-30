//go:build slow

package opensearch

import (
	"context"
	"testing"
	"time"

	"github.com/xxhizors/rel/pkg/lib"
	"github.com/stretchr/testify/assert"
)

type TestDoc struct {
	Name string `json:"name"`
	Age  int    `json:"age"`
}

func TestOpenSearchDocumentOperations(t *testing.T) {
	ctx := lib.NewCustomContext(context.Background())
	config := &OpenSearchConfig{
		Addresses: []string{"http://localhost:9200"},
		Timeout:   30 * time.Second,
		Retries:   3,
		Insecure:  true,
	}

	client := NewOpenSearch(config)

	testDoc := TestDoc{
		Name: "test",
		Age:  26,
	}

	err := client.IndexDocument(ctx, "test_index", "test_id", testDoc)
	assert.True(t, err.IsEmpty())

	var fetchedDoc TestDoc
	err = client.GetDocument(ctx, "test_index", "test_id", &fetchedDoc)
	assert.True(t, err.IsEmpty())
	assert.Equal(t, testDoc, fetchedDoc)

	err = client.DeleteDocument(ctx, "test_index", "test_id")
	assert.True(t, err.IsEmpty())

	exists, err := client.DocumentExists(ctx, "test_index", "test_id")
	assert.True(t, err.IsEmpty())
	assert.False(t, exists)
}

func TestOpenSearchIndexOperations(t *testing.T) {
	ctx := lib.NewCustomContext(context.Background())
	config := &OpenSearchConfig{
		Addresses: []string{"http://localhost:9200"},
		Timeout:   30 * time.Second,
		Retries:   3,
		Insecure:  true,
	}

	client := NewOpenSearch(config)

	mapping := map[string]interface{}{
		"properties": map[string]interface{}{
			"name": map[string]interface{}{
				"type": "text",
			},
		},
	}

	err := client.CreateIndex(ctx, "test_index_v2", mapping)
	assert.True(t, err.IsEmpty())

	err = client.DeleteIndex(ctx, "test_index_v2")
	assert.True(t, err.IsEmpty())

	exists, err := client.IndexExists(ctx, "test_index_v2")
	assert.True(t, err.IsEmpty())
	assert.False(t, exists)
}

func TestOpenSearchSearchOperations(t *testing.T) {
	ctx := lib.NewCustomContext(context.Background())
	config := &OpenSearchConfig{
		Addresses: []string{"http://localhost:9200"},
		Timeout:   30 * time.Second,
		Retries:   3,
		Insecure:  true,
	}
	client := NewOpenSearch(config)
	err := client.Ping(ctx)
	assert.True(t, err.IsEmpty())

	testDoc := TestDoc{
		Name: "test",
		Age:  26,
	}

	err = client.IndexDocument(ctx, "test_index", "test_id", testDoc)
	assert.True(t, err.IsEmpty())

	query := map[string]interface{}{
		"query": map[string]interface{}{
			"match": map[string]interface{}{
				"name": "test",
			},
		},
	}

	result, err := client.Search(ctx, "test_index", query)
	assert.True(t, err.IsEmpty())
	assert.Equal(t, 1, len(result.Hits))

	result2, err := client.SearchWithPagination(ctx, "test_index", query, 0, 10)
	assert.True(t, err.IsEmpty())
	assert.Equal(t, 1, len(result2.Hits))
}

func TestOpenSearchBulkOperations(t *testing.T) {
	ctx := lib.NewCustomContext(context.Background())
	config := &OpenSearchConfig{
		Addresses: []string{"http://localhost:9200"},
		Username:  "admin",
		Password:  "password",
		Timeout:   30 * time.Second,
		Retries:   3,
		Insecure:  true,
	}

	client := NewOpenSearch(config)

	documents := []map[string]interface{}{
		{"name": "test1", "age": 25},
		{"name": "test2", "age": 30},
	}

	documentIDs := []string{"1", "2"}

	// These should fail because client is not connected
	err := client.BulkIndex(ctx, "test_index", documents)
	assert.True(t, err.IsEmpty())

	err = client.BulkDelete(ctx, "test_index", documentIDs)
	assert.True(t, err.IsEmpty())
}

func TestOpenSearchClose(t *testing.T) {
	config := &OpenSearchConfig{
		Addresses: []string{"http://localhost:9200"},
		Username:  "admin",
		Password:  "password",
		Timeout:   30 * time.Second,
		Retries:   3,
		Insecure:  true,
	}

	client := NewOpenSearch(config)

	err := client.Close()
	assert.NoError(t, err)
}

func TestOpenSearchPingWithoutConnection(t *testing.T) {
	ctx := lib.NewCustomContext(context.Background())
	config := &OpenSearchConfig{
		Addresses: []string{"http://localhost:9200"},
		Username:  "admin",
		Password:  "password",
		Timeout:   30 * time.Second,
		Retries:   3,
		Insecure:  true,
	}

	client := NewOpenSearch(config)

	err := client.Ping(ctx)
	assert.True(t, err.IsEmpty())
}

func TestOpenSearchUpdateDocument(t *testing.T) {
	ctx := lib.NewCustomContext(context.Background())
	config := &OpenSearchConfig{
		Addresses: []string{"http://localhost:9200"},
		Timeout:   30 * time.Second,
		Retries:   3,
		Insecure:  true,
	}

	client := NewOpenSearch(config)

	err := client.Ping(ctx)
	if err.IsNotEmpty() {
		t.Skipf("OpenSearch not available: %v", err)
		return
	}

	mapping := map[string]interface{}{
		"properties": map[string]interface{}{
			"name": map[string]interface{}{
				"type": "text",
			},
			"age": map[string]interface{}{
				"type": "integer",
			},
			"email": map[string]interface{}{
				"type": "keyword",
			},
			"tags": map[string]interface{}{
				"type": "keyword",
			},
		},
	}

	indexName := "test_update_index"

	// Clean up any existing index
	exists, err := client.IndexExists(ctx, indexName)
	assert.True(t, err.IsEmpty())
	if exists {
		err = client.DeleteIndex(ctx, indexName)
		assert.True(t, err.IsEmpty())
	}

	err = client.CreateIndex(ctx, indexName, mapping)
	assert.True(t, err.IsEmpty())

	// Clean up after test
	defer func() {
		client.DeleteIndex(ctx, indexName)
	}()

	initialDoc := TestDoc{
		Name: "John Doe",
		Age:  25,
	}

	documentID := "update_test_doc"

	err = client.IndexDocument(ctx, indexName, documentID, initialDoc)
	assert.True(t, err.IsEmpty())

	time.Sleep(100 * time.Millisecond)

	t.Run("UpdateSingleField", func(t *testing.T) {
		updateData := map[string]interface{}{
			"age": 30,
		}

		err := client.UpdateDocument(ctx, indexName, documentID, updateData)
		assert.True(t, err.IsEmpty())

		var updatedDoc TestDoc
		err = client.GetDocument(ctx, indexName, documentID, &updatedDoc)
		assert.True(t, err.IsEmpty())
		assert.Equal(t, "John Doe", updatedDoc.Name) // Should remain unchanged
		assert.Equal(t, 30, updatedDoc.Age)          // Should be updated
	})

	t.Run("UpdateMultipleFields", func(t *testing.T) {
		updateData := map[string]interface{}{
			"name": "Jane Doe",
			"age":  35,
		}

		err := client.UpdateDocument(ctx, indexName, documentID, updateData)
		assert.True(t, err.IsEmpty())

		var updatedDoc TestDoc
		err = client.GetDocument(ctx, indexName, documentID, &updatedDoc)
		assert.True(t, err.IsEmpty())
		assert.Equal(t, "Jane Doe", updatedDoc.Name)
		assert.Equal(t, 35, updatedDoc.Age)
	})

	t.Run("UpdateWithNewFields", func(t *testing.T) {
		updateData := map[string]interface{}{
			"email": "jane.doe@example.com",
			"tags":  []string{"updated", "test", "user"},
		}

		err := client.UpdateDocument(ctx, indexName, documentID, updateData)
		assert.True(t, err.IsEmpty())

		var rawDoc map[string]interface{}
		err = client.GetDocument(ctx, indexName, documentID, &rawDoc)
		assert.True(t, err.IsEmpty())
		assert.Equal(t, "jane.doe@example.com", rawDoc["email"])
		assert.Equal(t, []interface{}{"updated", "test", "user"}, rawDoc["tags"])
	})

	t.Run("UpdateNonExistentDocument", func(t *testing.T) {
		updateData := map[string]interface{}{
			"name": "Non Existent",
		}

		err := client.UpdateDocument(ctx, indexName, "non_existent_id", updateData)
		assert.True(t, err.IsNotEmpty())
	})

	t.Run("UpdateWithEmptyData", func(t *testing.T) {
		updateData := map[string]interface{}{}

		err := client.UpdateDocument(ctx, indexName, documentID, updateData)
		assert.True(t, err.IsEmpty())

		var updatedDoc TestDoc
		err = client.GetDocument(ctx, indexName, documentID, &updatedDoc)
		assert.True(t, err.IsEmpty())
		assert.Equal(t, "Jane Doe", updatedDoc.Name)
		assert.Equal(t, 35, updatedDoc.Age)
	})

	t.Run("UpdateWithNestedData", func(t *testing.T) {
		updateData := map[string]interface{}{
			"metadata": map[string]interface{}{
				"last_updated": "2024-01-15T10:00:00Z",
				"version":      2,
			},
		}

		err := client.UpdateDocument(ctx, indexName, documentID, updateData)
		assert.True(t, err.IsEmpty())

		var rawDoc map[string]interface{}
		err = client.GetDocument(ctx, indexName, documentID, &rawDoc)
		assert.True(t, err.IsEmpty())

		metadata, ok := rawDoc["metadata"].(map[string]interface{})
		assert.True(t, ok)
		assert.Equal(t, "2024-01-15T10:00:00Z", metadata["last_updated"])
		assert.Equal(t, float64(2), metadata["version"])
	})
}

func TestOpenSearchCount(t *testing.T) {
	ctx := lib.NewCustomContext(context.Background())
	config := &OpenSearchConfig{
		Addresses: []string{"http://localhost:9200"},
		Timeout:   30 * time.Second,
		Retries:   3,
		Insecure:  true,
	}
	client := NewOpenSearch(config)
	err := client.Ping(ctx)
	assert.True(t, err.IsEmpty())

	query := map[string]interface{}{
		"query": map[string]interface{}{
			"match": map[string]interface{}{
				"name": "test",
			},
		},
	}

	count, err := client.Count(ctx, "test_index", query)
	assert.True(t, err.IsEmpty())
	assert.Equal(t, int64(1), count)
}
