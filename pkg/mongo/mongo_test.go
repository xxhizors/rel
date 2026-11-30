//go:build slow

package mongo

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"gopkg.in/yaml.v3"

	"github.com/xxhizors/rel/pkg/log"
	"github.com/stretchr/testify/assert"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo/options"
)

type TestDocument struct {
	ID       string `bson:"id"`
	Name     string `bson:"name"`
	Value    int    `bson:"value"`
	Category string `bson:"category"`
}

type TestConfig struct {
	MongoDB struct {
		URI string `yaml:"uri"`
	} `yaml:"mongodb"`
}

func setupTestDB() *MongoDB {
	// Connect to the MongoDB instance
	uri := "mongodb://127.0.0.1:27017/?directConnection=true&serverSelectionTimeoutMS=2000&appName=mongosh+2.4.0"

	if uri == "" {
		data, err := os.ReadFile("../../config/test.yml")
		if err != nil {
			uri = "mongodb://127.0.0.1:27017/?directConnection=true&serverSelectionTimeoutMS=2000&appName=mongosh+2.4.0"
		} else {
			var config TestConfig
			if err := yaml.Unmarshal(data, &config); err != nil {
				// Fallback to default if parsing fails
				uri = "mongodb://127.0.0.1:27017/?directConnection=true&serverSelectionTimeoutMS=2000&appName=mongosh+2.4.0"
			} else {
				uri = config.MongoDB.URI
			}
		}
	}

	config := MongoConfig{
		URI:      uri,
		Database: "test_db_mongo",
		Timeout:  time.Second * 10,
	}

	db, err := InitialiseMongoDB(context.Background(), config)
	if err != nil {
		log.ErrorWithContext(context.Background(), fmt.Sprintf("Error initialising MongoDB: %v", err.Error()))
	}

	err = db.DropCollections(context.Background())
	if err != nil {
		log.ErrorWithContext(context.Background(), fmt.Sprintf("Error dropping collections: %v", err.Error()))
	}
	return db
}

func TestMongoDB_Create(t *testing.T) {
	db := setupTestDB()
	ctx := context.Background()

	// Test case 1: Create valid document
	doc := &TestDocument{
		ID:    "test123",
		Name:  "Test Document",
		Value: 42,
	}

	id, err := db.Create(ctx, "test_collection", doc)
	assert.NoError(t, err)
	assert.NotEmpty(t, id)
}

func TestMongoDB_CreateMany(t *testing.T) {
	db := setupTestDB()
	ctx := context.Background()

	// Test case 1: Create multiple documents
	docs := []interface{}{
		&TestDocument{ID: "test1", Name: "Test 1", Value: 1},
		&TestDocument{ID: "test2", Name: "Test 2", Value: 2},
		&TestDocument{ID: "test3", Name: "Test 3", Value: 3},
	}

	ids, err := db.CreateMany(ctx, "test_collection", docs)
	assert.NoError(t, err)
	assert.Len(t, ids, 3)
	assert.NotEmpty(t, ids[0])
	assert.NotEmpty(t, ids[1])
	assert.NotEmpty(t, ids[2])
}

func TestMongoDB_ReadUsingMongoID(t *testing.T) {
	db := setupTestDB()
	ctx := context.Background()

	// Create a document first
	doc := &TestDocument{
		ID:    "test123",
		Name:  "Test Document",
		Value: 42,
	}

	id, err := db.Create(ctx, "test_collection", doc)
	assert.NoError(t, err)

	// Test case 1: Read existing document
	var result TestDocument
	err = db.ReadUsingMongoID(ctx, "test_collection", id, &result)
	assert.NoError(t, err)
	assert.Equal(t, doc.ID, result.ID)
	assert.Equal(t, doc.Name, result.Name)
	assert.Equal(t, doc.Value, result.Value)

	// Test case 2: Read non-existent document
	err = db.ReadUsingMongoID(ctx, "test_collection", "507f1f77bcf86cd799439011", &result)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "no documents in result")

	// Test case 3: Invalid ObjectID format
	err = db.ReadUsingMongoID(ctx, "test_collection", "invalid-id", &result)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "invalid ObjectID format")
}

func TestMongoDB_Read(t *testing.T) {
	db := setupTestDB()
	ctx := context.Background()

	// Create a document first
	doc := &TestDocument{
		ID:    "test123",
		Name:  "Test Document",
		Value: 42,
	}

	_, err := db.Create(ctx, "test_collection", doc)
	assert.NoError(t, err)

	// Test case 1: Read existing document
	var result TestDocument
	err = db.Read(ctx, "test_collection", "test123", &result)
	assert.NoError(t, err)
	assert.Equal(t, doc.ID, result.ID)
	assert.Equal(t, doc.Name, result.Name)
	assert.Equal(t, doc.Value, result.Value)

	// Test case 2: Read non-existent document
	err = db.Read(ctx, "test_collection", "nonexistent", &result)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "no documents in result")
}

func TestMongoDB_Update(t *testing.T) {
	db := setupTestDB()
	ctx := context.Background()

	// Create a document first
	doc := &TestDocument{
		ID:    "test123",
		Name:  "Test Document",
		Value: 42,
	}

	id, err := db.Create(ctx, "test_collection", doc)
	assert.NoError(t, err)

	// Test case 1: Update existing document
	update := bson.M{"name": "Updated Document", "value": 100}
	err = db.Update(ctx, "test_collection", id, update)
	assert.NoError(t, err)

	// Verify the update
	var result TestDocument
	err = db.ReadUsingMongoID(ctx, "test_collection", id, &result)
	assert.NoError(t, err)
	assert.Equal(t, "Updated Document", result.Name)
	assert.Equal(t, 100, result.Value)

	// Test case 2: Update non-existent document
	err = db.Update(ctx, "test_collection", "507f1f77bcf86cd799439011", update)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "no documents in result")

	// Test case 3: Invalid ObjectID format
	err = db.Update(ctx, "test_collection", "invalid-id", update)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "invalid ObjectID format")
}

func TestMongoDB_Upsert(t *testing.T) {
	db := setupTestDB()
	ctx := context.Background()

	// Test case 1: Upsert a not-yet-existing id creates exactly one document
	doc := &TestDocument{
		ID:    "test123",
		Name:  "Test Document",
		Value: 42,
	}
	err := db.Upsert(ctx, "test_collection", "test123", doc)
	assert.NoError(t, err)

	var results []TestDocument
	err = db.List(ctx, "test_collection", bson.M{"id": "test123"}, &results)
	assert.NoError(t, err)
	assert.Len(t, results, 1)
	assert.Equal(t, "Test Document", results[0].Name)
	assert.Equal(t, 42, results[0].Value)

	// Test case 2: Upsert an existing id updates it in place, no duplicate created
	updatedDoc := &TestDocument{
		ID:    "test123",
		Name:  "Updated Document",
		Value: 100,
	}
	err = db.Upsert(ctx, "test_collection", "test123", updatedDoc)
	assert.NoError(t, err)

	var updatedResults []TestDocument
	err = db.List(ctx, "test_collection", bson.M{"id": "test123"}, &updatedResults)
	assert.NoError(t, err)
	assert.Len(t, updatedResults, 1)
	assert.Equal(t, "Updated Document", updatedResults[0].Name)
	assert.Equal(t, 100, updatedResults[0].Value)
}

func TestMongoDB_Delete(t *testing.T) {
	db := setupTestDB()
	ctx := context.Background()

	// Create a document first
	doc := &TestDocument{
		ID:    "test123",
		Name:  "Test Document",
		Value: 42,
	}

	id, err := db.Create(ctx, "test_collection", doc)
	assert.NoError(t, err)

	// Test case 1: Delete existing document
	err = db.Delete(ctx, "test_collection", id)
	assert.NoError(t, err)

	// Verify the document is deleted
	var result TestDocument
	err = db.ReadUsingMongoID(ctx, "test_collection", id, &result)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "no documents in result")

	// Test case 2: Delete non-existent document
	err = db.Delete(ctx, "test_collection", "507f1f77bcf86cd799439011")
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "no documents in result")

	// Test case 3: Invalid ObjectID format
	err = db.Delete(ctx, "test_collection", "invalid-id")
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "invalid ObjectID format")
}

func TestMongoDB_List(t *testing.T) {
	db := setupTestDB()
	ctx := context.Background()

	// Create multiple documents
	docs := []interface{}{
		&TestDocument{ID: "test1", Name: "Test 1", Value: 1, Category: "A"},
		&TestDocument{ID: "test2", Name: "Test 2", Value: 2, Category: "A"},
		&TestDocument{ID: "test3", Name: "Test 3", Value: 3, Category: "B"},
		&TestDocument{ID: "test4", Name: "Test 4", Value: 4, Category: "B"},
	}

	_, err := db.CreateMany(ctx, "test_collection", docs)
	assert.NoError(t, err)

	// Test case 1: List all documents
	var results []TestDocument
	err = db.List(ctx, "test_collection", bson.M{}, &results)
	assert.NoError(t, err)
	assert.Len(t, results, 4)

	// Test case 2: List documents with filter
	var filteredResults []TestDocument
	err = db.List(ctx, "test_collection", bson.M{"category": "A"}, &filteredResults)
	assert.NoError(t, err)
	assert.Len(t, filteredResults, 2)
	assert.Equal(t, "A", filteredResults[0].Category)
	assert.Equal(t, "A", filteredResults[1].Category)

	// Test case 3: List documents with sorting
	var sortedResults []TestDocument
	sortOpts := options.Find().SetSort(bson.M{"value": -1})
	err = db.List(ctx, "test_collection", bson.M{}, &sortedResults, sortOpts)
	assert.NoError(t, err)
	assert.Len(t, sortedResults, 4)
	assert.Equal(t, 4, sortedResults[0].Value) // Should be sorted descending
}

func TestMongoDB_ListWithPagination(t *testing.T) {
	db := setupTestDB()
	ctx := context.Background()

	// Create multiple documents
	docs := []interface{}{
		&TestDocument{ID: "test1", Name: "Test 1", Value: 1, Category: "A"},
		&TestDocument{ID: "test2", Name: "Test 2", Value: 2, Category: "A"},
		&TestDocument{ID: "test3", Name: "Test 3", Value: 3, Category: "B"},
		&TestDocument{ID: "test4", Name: "Test 4", Value: 4, Category: "B"},
		&TestDocument{ID: "test5", Name: "Test 5", Value: 5, Category: "A"},
		&TestDocument{ID: "test6", Name: "Test 6", Value: 6, Category: "B"},
	}

	_, err := db.CreateMany(ctx, "test_collection", docs)
	assert.NoError(t, err)

	// Test case 1: First page (pageNumber=1, pageSize=2)
	var results []TestDocument
	_, _, err = db.ListWithPagination(ctx, "test_collection", bson.M{}, &results, 1, 2, "")
	assert.NoError(t, err)
	assert.Len(t, results, 2)

	// Test case 2: Second page (pageNumber=2, pageSize=2)
	var secondPage []TestDocument
	_, _, err = db.ListWithPagination(ctx, "test_collection", bson.M{}, &secondPage, 2, 2, "")
	assert.NoError(t, err)
	assert.Len(t, secondPage, 2)

	// Test case 3: Third page (pageNumber=3, pageSize=2)
	var thirdPage []TestDocument
	_, _, err = db.ListWithPagination(ctx, "test_collection", bson.M{}, &thirdPage, 3, 2, "")
	assert.NoError(t, err)
	assert.Len(t, thirdPage, 2)

	// Test case 4: Page beyond available data (pageNumber=4, pageSize=2)
	var emptyPage []TestDocument
	_, _, err = db.ListWithPagination(ctx, "test_collection", bson.M{}, &emptyPage, 4, 2, "")
	assert.NoError(t, err)
	assert.Len(t, emptyPage, 0)

	// Test case 5: Pagination with filter
	var filteredResults []TestDocument
	_, _, err = db.ListWithPagination(ctx, "test_collection", bson.M{"category": "A"}, &filteredResults, 1, 2, "")
	assert.NoError(t, err)
	assert.Len(t, filteredResults, 2)
	assert.Equal(t, "A", filteredResults[0].Category)
	assert.Equal(t, "A", filteredResults[1].Category)

	// Test case 6: Pagination with sorting
	var sortedResults []TestDocument
	sortOpts := options.Find().SetSort(bson.M{"value": -1})
	_, _, err = db.ListWithPagination(ctx, "test_collection", bson.M{}, &sortedResults, 1, 3, "", sortOpts)
	assert.NoError(t, err)
	assert.Len(t, sortedResults, 3)
	assert.Equal(t, 6, sortedResults[0].Value) // Should be sorted descending
	assert.Equal(t, 5, sortedResults[1].Value)
	assert.Equal(t, 4, sortedResults[2].Value)

	// Test case 7: Group by functionality
	var groupedResults []bson.M
	total, totalPages, err := db.ListWithPagination(ctx, "test_collection", bson.M{}, &groupedResults, 1, 10, "category")
	assert.NoError(t, err)
	assert.Len(t, groupedResults, 2) // Should have 2 unique categories: A and B
	assert.Equal(t, int64(2), total)
	assert.Equal(t, int64(1), totalPages)

	// Verify the unique categories are returned with original field name preserved
	categories := make(map[string]bool)
	for _, result := range groupedResults {
		if category, ok := result["category"].(string); ok {
			categories[category] = true
		}
		// Verify that only the grouped field is present (no _id or other fields)
		assert.Contains(t, result, "category")
		assert.NotContains(t, result, "_id")
	}
	assert.True(t, categories["A"])
	assert.True(t, categories["B"])
	assert.Len(t, categories, 2)
}

func TestMongoDB_IncrementAndGet(t *testing.T) {
	db := setupTestDB()
	ctx := context.Background()

	// Test case 1: First increment
	value, err := db.IncrementAndGet(ctx, "counters", "test_counter")
	assert.NoError(t, err)
	assert.Equal(t, int64(1), value)

	// Test case 2: Second increment
	value, err = db.IncrementAndGet(ctx, "counters", "test_counter")
	assert.NoError(t, err)
	assert.Equal(t, int64(2), value)

	// Test case 3: Third increment
	value, err = db.IncrementAndGet(ctx, "counters", "test_counter")
	assert.NoError(t, err)
	assert.Equal(t, int64(3), value)

	// Test case 4: Different counter
	value, err = db.IncrementAndGet(ctx, "counters", "another_counter")
	assert.NoError(t, err)
	assert.Equal(t, int64(1), value)
}

func TestMongoDB_PerformTransaction(t *testing.T) {
	db := setupTestDB()
	ctx := context.Background()

	type TestDocumentV2 struct {
		DbId  string `bson:"_id,omitempty"`
		ID    string `bson:"id"`
		Name  string `bson:"name"`
		Value int    `bson:"value"`
	}

	// Test case 1: Successful transaction
	id, err := db.PerformTransaction(ctx, func(ctx context.Context) (string, error) {
		doc := &TestDocumentV2{
			ID:    "trans_test",
			Name:  "Transaction Test",
			Value: 100,
		}
		return db.Create(ctx, "test_collection", doc)
	})
	assert.NoError(t, err)
	assert.NotEmpty(t, id)

	// Verify the document was created
	var result TestDocument
	err = db.Read(ctx, "test_collection", "trans_test", &result)
	assert.NoError(t, err)
	assert.Equal(t, "Transaction Test", result.Name)

	// Test case 2: Failed transaction (should rollback)
	_, err = db.PerformTransaction(ctx, func(ctx context.Context) (string, error) {
		doc1 := &TestDocumentV2{
			ID:    "trans_test2",
			Name:  "Transaction Test 2",
			Value: 200,
		}
		_, err := db.Create(ctx, "test_collection", doc1)
		if err != nil {
			return "", err
		}

		// This should fail and cause rollback
		doc2 := &TestDocumentV2{
			DbId:  id,
			ID:    "trans_test2", // Duplicate ID
			Name:  "Transaction Test 3",
			Value: 300,
		}
		return db.Create(ctx, "test_collection", doc2)
	})
	assert.Error(t, err)

	// Verify the document was not created (rolled back)
	err = db.Read(ctx, "test_collection", "trans_test2", &result)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "no documents in result")
}

func TestMongoDB_EnsureUniqueIndex(t *testing.T) {
	db := setupTestDB()
	ctx := context.Background()

	type LedgerLikeDocument struct {
		SubscriptionID string `bson:"subscription_id"`
		StepID         string `bson:"step_id"`
		Event          string `bson:"event"`
	}

	err := db.EnsureUniqueIndex(ctx, "unique_index_test", "subscription_id", "step_id", "event")
	assert.NoError(t, err)

	// Calling it again with the same key spec must be a no-op, not an error -
	// callers rely on this to call EnsureUniqueIndex on every startup.
	err = db.EnsureUniqueIndex(ctx, "unique_index_test", "subscription_id", "step_id", "event")
	assert.NoError(t, err)

	doc := &LedgerLikeDocument{SubscriptionID: "sub-1", StepID: "step-1", Event: "payment_overdue_alert"}
	_, err = db.Create(ctx, "unique_index_test", doc)
	assert.NoError(t, err)

	// A second insert with the same (subscription_id, step_id, event) triple
	// must be rejected by the index - this is what closes the race window
	// a check-then-insert (e.g. notification ledger's HasSent-then-Create)
	// leaves open under overlapping/concurrent callers.
	_, err = db.Create(ctx, "unique_index_test", doc)
	assert.Error(t, err)
	assert.Equal(t, DUPLICATE_KEY_ERROR, err.Error())

	// A different event for the same subscription/step is a distinct key
	// and must be allowed.
	otherEvent := &LedgerLikeDocument{SubscriptionID: "sub-1", StepID: "step-1", Event: "risk_delay_count_1"}
	_, err = db.Create(ctx, "unique_index_test", otherEvent)
	assert.NoError(t, err)
}

func TestMongoDB_Close(t *testing.T) {
	db := setupTestDB()
	ctx := context.Background()

	// Test case: Close connection
	err := db.Close(ctx)
	assert.NoError(t, err)
}

func TestMongoDB_DropCollections(t *testing.T) {
	db := setupTestDB()
	ctx := context.Background()

	// Create some documents first
	doc := &TestDocument{
		ID:    "test123",
		Name:  "Test Document",
		Value: 42,
	}

	_, err := db.Create(ctx, "test_collection", doc)
	assert.NoError(t, err)

	// Test case: Drop all collections
	err = db.DropCollections(ctx)
	assert.NoError(t, err)

	// Verify collections are dropped
	var results []TestDocument
	err = db.List(ctx, "test_collection", bson.M{}, &results)
	assert.NoError(t, err)
	assert.Len(t, results, 0)
}

// TestMongoDB_ListWithPagination_StableSort tests that pagination uses stable sorting
// to prevent duplicate items across pages. This test ensures:
// 1. _id is always added as a secondary sort for stability
// 2. bson.D (ordered) is used instead of bson.M to avoid MongoDB errors
// 3. No duplicate items appear across different pages
// 4. Sort order is preserved when provided
func TestMongoDB_ListWithPagination_StableSort(t *testing.T) {
	db := setupTestDB()
	ctx := context.Background()

	// Create multiple documents with same values to test stable sorting
	// Using same Value to ensure _id is needed for stable ordering
	docs := []interface{}{
		&TestDocument{ID: "doc1", Name: "Document 1", Value: 10, Category: "A"},
		&TestDocument{ID: "doc2", Name: "Document 2", Value: 10, Category: "A"},
		&TestDocument{ID: "doc3", Name: "Document 3", Value: 10, Category: "B"},
		&TestDocument{ID: "doc4", Name: "Document 4", Value: 20, Category: "B"},
		&TestDocument{ID: "doc5", Name: "Document 5", Value: 20, Category: "A"},
		&TestDocument{ID: "doc6", Name: "Document 6", Value: 20, Category: "B"},
		&TestDocument{ID: "doc7", Name: "Document 7", Value: 30, Category: "A"},
		&TestDocument{ID: "doc8", Name: "Document 8", Value: 30, Category: "B"},
	}

	_, err := db.CreateMany(ctx, "test_collection", docs)
	assert.NoError(t, err)

	t.Run("No sort provided - should use _id for stability", func(t *testing.T) {
		// Fetch first page
		var page1 []TestDocument
		_, _, err := db.ListWithPagination(ctx, "test_collection", bson.M{}, &page1, 1, 3, "")
		assert.NoError(t, err)
		assert.Len(t, page1, 3)

		// Fetch second page
		var page2 []TestDocument
		_, _, err = db.ListWithPagination(ctx, "test_collection", bson.M{}, &page2, 2, 3, "")
		assert.NoError(t, err)
		assert.Len(t, page2, 3)

		// Fetch third page
		var page3 []TestDocument
		_, _, err = db.ListWithPagination(ctx, "test_collection", bson.M{}, &page3, 3, 3, "")
		assert.NoError(t, err)
		assert.Len(t, page3, 2)

		// Verify no duplicates across pages
		allIDs := make(map[string]bool)
		for _, doc := range page1 {
			assert.False(t, allIDs[doc.ID], "Duplicate ID found in page 1: %s", doc.ID)
			allIDs[doc.ID] = true
		}
		for _, doc := range page2 {
			assert.False(t, allIDs[doc.ID], "Duplicate ID found in page 2: %s", doc.ID)
			allIDs[doc.ID] = true
		}
		for _, doc := range page3 {
			assert.False(t, allIDs[doc.ID], "Duplicate ID found in page 3: %s", doc.ID)
			allIDs[doc.ID] = true
		}
		assert.Equal(t, 8, len(allIDs), "Should have 8 unique documents across all pages")
	})

	t.Run("Sort provided without _id - should add _id as secondary sort", func(t *testing.T) {
		// Sort by value (multiple docs have same value, so _id needed for stability)
		sortOpts := options.Find().SetSort(bson.M{"value": 1})

		var page1 []TestDocument
		_, _, err := db.ListWithPagination(ctx, "test_collection", bson.M{}, &page1, 1, 3, "", sortOpts)
		assert.NoError(t, err)
		assert.Len(t, page1, 3)

		var page2 []TestDocument
		_, _, err = db.ListWithPagination(ctx, "test_collection", bson.M{}, &page2, 2, 3, "", sortOpts)
		assert.NoError(t, err)
		assert.Len(t, page2, 3)

		var page3 []TestDocument
		_, _, err = db.ListWithPagination(ctx, "test_collection", bson.M{}, &page3, 3, 3, "", sortOpts)
		assert.NoError(t, err)
		assert.Len(t, page3, 2)

		// Verify sorting by value (ascending)
		assert.Equal(t, 10, page1[0].Value)
		assert.Equal(t, 10, page1[1].Value)
		assert.Equal(t, 10, page1[2].Value)

		// Verify no duplicates
		allIDs := make(map[string]bool)
		for _, doc := range page1 {
			allIDs[doc.ID] = true
		}
		for _, doc := range page2 {
			assert.False(t, allIDs[doc.ID], "Duplicate ID found: %s", doc.ID)
			allIDs[doc.ID] = true
		}
		for _, doc := range page3 {
			assert.False(t, allIDs[doc.ID], "Duplicate ID found: %s", doc.ID)
			allIDs[doc.ID] = true
		}
	})

	t.Run("Sort provided with bson.D - should preserve order and add _id", func(t *testing.T) {
		// Test with bson.D (ordered) to ensure it works correctly
		sortOpts := options.Find().SetSort(bson.D{{Key: "value", Value: -1}, {Key: "category", Value: 1}})

		var page1 []TestDocument
		_, _, err := db.ListWithPagination(ctx, "test_collection", bson.M{}, &page1, 1, 4, "", sortOpts)
		assert.NoError(t, err)
		assert.Len(t, page1, 4)

		// Verify sorting: value descending, then category ascending
		// All should have value 30 or 20 (descending)
		for _, doc := range page1 {
			assert.True(t, doc.Value >= 20, "Documents should be sorted by value descending")
		}

		// Verify no duplicates across multiple page fetches
		var page1Again []TestDocument
		_, _, err = db.ListWithPagination(ctx, "test_collection", bson.M{}, &page1Again, 1, 4, "", sortOpts)
		assert.NoError(t, err)
		assert.Len(t, page1Again, 4)

		// Results should be identical (stable sort)
		assert.Equal(t, len(page1), len(page1Again))
		for i := range page1 {
			assert.Equal(t, page1[i].ID, page1Again[i].ID, "Results should be stable across multiple queries")
		}
	})

	t.Run("Sort with _id already present - should not duplicate _id", func(t *testing.T) {
		// Sort that already includes _id
		sortOpts := options.Find().SetSort(bson.D{{Key: "value", Value: 1}, {Key: "_id", Value: 1}})

		var results []TestDocument
		_, _, err := db.ListWithPagination(ctx, "test_collection", bson.M{}, &results, 1, 8, "", sortOpts)
		assert.NoError(t, err)
		assert.Len(t, results, 8)

		// Verify sorting works correctly
		for i := 0; i < len(results)-1; i++ {
			if results[i].Value == results[i+1].Value {
				// If values are equal, _id should be in ascending order
				assert.True(t, results[i].ID <= results[i+1].ID, "IDs should be sorted when values are equal")
			}
		}
	})

	t.Run("Multiple page fetches should return consistent results", func(t *testing.T) {
		// This test ensures that fetching the same page multiple times returns identical results
		// This is critical for preventing duplicate items across pages
		// Use bson.D (ordered) instead of bson.M to ensure deterministic sort order
		sortOpts := options.Find().SetSort(bson.D{{Key: "category", Value: 1}, {Key: "value", Value: -1}})

		// Fetch page 1 multiple times
		var page1First []TestDocument
		_, _, err := db.ListWithPagination(ctx, "test_collection", bson.M{}, &page1First, 1, 3, "", sortOpts)
		assert.NoError(t, err)

		var page1Second []TestDocument
		_, _, err = db.ListWithPagination(ctx, "test_collection", bson.M{}, &page1Second, 1, 3, "", sortOpts)
		assert.NoError(t, err)

		// Results should be identical
		assert.Equal(t, len(page1First), len(page1Second))
		for i := range page1First {
			assert.Equal(t, page1First[i].ID, page1Second[i].ID,
				"Page 1 should return identical results on multiple fetches")
		}

		// Fetch page 2
		var page2 []TestDocument
		_, _, err = db.ListWithPagination(ctx, "test_collection", bson.M{}, &page2, 2, 3, "", sortOpts)
		assert.NoError(t, err)

		// Verify no overlap between page 1 and page 2
		page1IDs := make(map[string]bool)
		for _, doc := range page1First {
			page1IDs[doc.ID] = true
		}
		for _, doc := range page2 {
			assert.False(t, page1IDs[doc.ID],
				"Document %s appears in both page 1 and page 2", doc.ID)
		}
	})
}
