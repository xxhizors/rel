package firebase

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	httppkg "github.com/xxhizors/rel/pkg/http"
	"github.com/stretchr/testify/assert"
)

func TestNewFirebaseService(t *testing.T) {
	baseURL := "https://api.firebase.com"
	apiKey := "test-api-key"
	timeout := 30 * time.Second

	service := NewFirebaseService(baseURL, apiKey, timeout)

	assert.NotNil(t, service)
	assert.Equal(t, baseURL, service.baseURL)
	assert.Equal(t, apiKey, service.apiKey)
	assert.NotNil(t, service.httpAdapter)
}

func TestNewFirebaseServiceWithClient(t *testing.T) {
	baseURL := "https://api.firebase.com"
	apiKey := "test-api-key"
	httpAdapter := httppkg.NewHTTPAdapter(30 * time.Second)

	service := NewFirebaseServiceWithClient(baseURL, apiKey, httpAdapter)

	assert.NotNil(t, service)
	assert.Equal(t, baseURL, service.baseURL)
	assert.Equal(t, apiKey, service.apiKey)
	assert.Equal(t, httpAdapter, service.httpAdapter)
}

func TestFirebaseService_AddDocument_Success(t *testing.T) {
	// Create test server
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Verify request method and path
		assert.Equal(t, "POST", r.Method)
		assert.Equal(t, "/api/firebase/documents/users", r.URL.Path)

		// Verify headers
		assert.Equal(t, "Bearer test-api-key", r.Header.Get("Authorization"))
		assert.Equal(t, "application/json", r.Header.Get("Content-Type"))

		// Verify request body
		var requestBody DocumentRequest
		err := json.NewDecoder(r.Body).Decode(&requestBody)
		assert.NoError(t, err)
		assert.Equal(t, "John Doe", requestBody.Data["name"])
		assert.Equal(t, "john@example.com", requestBody.Data["email"])
		assert.True(t, requestBody.AddTime)
		assert.Equal(t, "timestamp", requestBody.TimeKey)

		// Return success response
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		err = json.NewEncoder(w).Encode(DocumentResponse{
			Success: true,
			Data: struct {
				DocumentID string `json:"documentId"`
			}{
				DocumentID: "doc123",
			},
			Message: "Document added successfully",
		})
		assert.NoError(t, err)
	}))
	defer server.Close()

	// Create service
	service := NewFirebaseService(server.URL, "test-api-key", 30*time.Second)
	ctx := context.Background()

	// Test data
	data := map[string]interface{}{
		"name":  "John Doe",
		"email": "john@example.com",
	}

	// Add document
	documentID, err := service.AddDocument(ctx, "users", data, true, "timestamp")

	// Verify results
	assert.NoError(t, err)
	assert.Equal(t, "doc123", documentID)
}

func TestFirebaseService_AddDocument_ValidationErrors(t *testing.T) {
	service := NewFirebaseService("https://api.firebase.com", "test-api-key", 30*time.Second)
	ctx := context.Background()

	// Test empty collection path
	_, err := service.AddDocument(ctx, "", map[string]interface{}{"name": "test"}, false, "")
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "collection path is required")

	// Test nil data
	_, err = service.AddDocument(ctx, "users", nil, false, "")
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "data object is required")
}

func TestFirebaseService_AddDocument_ServerError(t *testing.T) {
	// Create test server that returns error
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		err := json.NewEncoder(w).Encode(DocumentResponse{
			Success: false,
			Message: "Invalid data format",
		})
		assert.NoError(t, err)
	}))
	defer server.Close()

	service := NewFirebaseService(server.URL, "test-api-key", 30*time.Second)
	ctx := context.Background()

	data := map[string]interface{}{
		"name": "John Doe",
	}

	_, err := service.AddDocument(ctx, "users", data, false, "")
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "firebase service returned error")
}

func TestFirebaseService_AddDocumentWithRetry_Success(t *testing.T) {
	attempts := 0
	// Create test server that fails first, then succeeds
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		attempts++
		if attempts == 1 {
			// First attempt fails
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusInternalServerError)
			err := json.NewEncoder(w).Encode(DocumentResponse{
				Success: false,
				Message: "Internal server error",
			})
			assert.NoError(t, err)
		} else {
			// Second attempt succeeds
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusCreated)
			err := json.NewEncoder(w).Encode(DocumentResponse{
				Success: true,
				Data: struct {
					DocumentID string `json:"documentId"`
				}{
					DocumentID: "doc123",
				},
				Message: "Document added successfully",
			})
			assert.NoError(t, err)
		}
	}))
	defer server.Close()

	service := NewFirebaseService(server.URL, "test-api-key", 30*time.Second)
	ctx := context.Background()

	data := map[string]interface{}{
		"name": "John Doe",
	}

	documentID, err := service.AddDocumentWithRetry(ctx, "users", data, false, "", 3)

	assert.NoError(t, err)
	assert.Equal(t, "doc123", documentID)
	assert.Equal(t, 2, attempts) // Should have made 2 attempts
}

func TestFirebaseService_AddDocumentWithRetry_ValidationError(t *testing.T) {
	service := NewFirebaseService("https://api.firebase.com", "test-api-key", 30*time.Second)
	ctx := context.Background()

	// Validation error should not retry
	_, err := service.AddDocumentWithRetry(ctx, "", map[string]interface{}{"name": "test"}, false, "", 3)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "collection path is required")
}

func TestFirebaseService_AddDocumentBatch_Success(t *testing.T) {
	requestCount := 0
	// Create test server
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requestCount++
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		err := json.NewEncoder(w).Encode(DocumentResponse{
			Success: true,
			Data: struct {
				DocumentID string `json:"documentId"`
			}{
				DocumentID: fmt.Sprintf("doc%d", requestCount),
			},
			Message: "Document added successfully",
		})
		assert.NoError(t, err)
	}))
	defer server.Close()

	service := NewFirebaseService(server.URL, "test-api-key", 30*time.Second)
	ctx := context.Background()

	documents := []map[string]interface{}{
		{"name": "John Doe", "email": "john@example.com"},
		{"name": "Jane Doe", "email": "jane@example.com"},
		{"name": "Bob Smith", "email": "bob@example.com"},
	}

	documentIDs, err := service.AddDocumentBatch(ctx, "users", documents, false, "")

	assert.NoError(t, err)
	assert.Len(t, documentIDs, 3)
	assert.Equal(t, 3, requestCount)
}

func TestFirebaseService_AddDocumentBatch_EmptyDocuments(t *testing.T) {
	service := NewFirebaseService("https://api.firebase.com", "test-api-key", 30*time.Second)
	ctx := context.Background()

	documentIDs, err := service.AddDocumentBatch(ctx, "users", []map[string]interface{}{}, false, "")

	assert.NoError(t, err)
	assert.Len(t, documentIDs, 0)
}

func TestFirebaseService_AddDocumentBatch_PartialFailure(t *testing.T) {
	requestCount := 0
	// Create test server that fails on second request
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requestCount++
		if requestCount == 2 {
			// Second request fails
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusBadRequest)
			err := json.NewEncoder(w).Encode(DocumentResponse{
				Success: false,
				Message: "Invalid data",
			})
			assert.NoError(t, err)
		} else {
			// Other requests succeed
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusCreated)
			err := json.NewEncoder(w).Encode(DocumentResponse{
				Success: true,
				Data: struct {
					DocumentID string `json:"documentId"`
				}{
					DocumentID: fmt.Sprintf("doc%d", requestCount),
				},
				Message: "Document added successfully",
			})
			assert.NoError(t, err)
		}
	}))
	defer server.Close()

	service := NewFirebaseService(server.URL, "test-api-key", 30*time.Second)
	ctx := context.Background()

	documents := []map[string]interface{}{
		{"name": "John Doe"},
		{"name": "Jane Doe"},
		{"name": "Bob Smith"},
	}

	documentIDs, err := service.AddDocumentBatch(ctx, "users", documents, false, "")

	assert.Error(t, err)
	assert.Contains(t, err.Error(), "batch operation failed")
	assert.Len(t, documentIDs, 3)
}

func TestFirebaseService_AddDocumentBatch_ContextCancellation(t *testing.T) {
	// Create test server that delays response
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(100 * time.Millisecond) // Simulate delay
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		err := json.NewEncoder(w).Encode(DocumentResponse{
			Success: true,
			Data: struct {
				DocumentID string `json:"documentId"`
			}{
				DocumentID: "doc123",
			},
			Message: "Document added successfully",
		})
		assert.NoError(t, err)
	}))
	defer server.Close()

	service := NewFirebaseService(server.URL, "test-api-key", 30*time.Second)
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()

	documents := []map[string]interface{}{
		{"name": "John Doe"},
		{"name": "Jane Doe"},
	}

	_, err := service.AddDocumentBatch(ctx, "users", documents, false, "")

	assert.Error(t, err)
	assert.Contains(t, err.Error(), "context deadline exceeded")
}

func TestIsValidationError(t *testing.T) {
	tests := []struct {
		name     string
		errorMsg string
		expected bool
	}{
		{"collection path required", "collection path is required", true},
		{"data object required", "data object is required", true},
		{"invalid collection path", "invalid collection path", true},
		{"invalid data format", "invalid data format", true},
		{"network error", "connection refused", false},
		{"server error", "internal server error", false},
		{"timeout error", "request timeout", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := fmt.Errorf("%s", tt.errorMsg)
			result := isValidationError(err)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestFirebaseService_GetBaseURL(t *testing.T) {
	baseURL := "https://api.firebase.com"
	service := NewFirebaseService(baseURL, "test-api-key", 30*time.Second)

	assert.Equal(t, baseURL, service.GetBaseURL())
}

func TestFirebaseService_QueryCollection_Success(t *testing.T) {
	// Create test server
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Verify request method and path
		assert.Equal(t, "POST", r.Method)
		assert.Equal(t, "/api/firebase/collections/query", r.URL.Path)

		// Verify headers
		assert.Equal(t, "Bearer test-api-key", r.Header.Get("Authorization"))
		assert.Equal(t, "application/json", r.Header.Get("Content-Type"))

		// Verify request body
		var requestBody QueryRequest
		err := json.NewDecoder(r.Body).Decode(&requestBody)
		assert.NoError(t, err)
		assert.Equal(t, "users", requestBody.Path)
		assert.Equal(t, 10, requestBody.Limit)
		assert.Equal(t, 1, len(requestBody.Filters))
		assert.Equal(t, "name", requestBody.Filters[0]["field"])
		assert.Equal(t, "==", requestBody.Filters[0]["operator"])
		assert.Equal(t, "John", requestBody.Filters[0]["value"])

		// Return success response
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		err = json.NewEncoder(w).Encode(QueryResponse{
			Success: true,
			Data: []map[string]interface{}{
				{
					"id":    "user1",
					"name":  "John Doe",
					"email": "john@example.com",
				},
				{
					"id":    "user2",
					"name":  "John Smith",
					"email": "johnsmith@example.com",
				},
			},
			Message: "Query executed successfully",
		})
		assert.NoError(t, err)
	}))
	defer server.Close()

	// Create service
	service := NewFirebaseService(server.URL, "test-api-key", 30*time.Second)
	ctx := context.Background()

	// Test filters
	filters := []map[string]interface{}{
		{
			"field":    "name",
			"operator": "==",
			"value":    "John",
		},
	}

	// Query collection
	results, err := service.QueryCollection(ctx, "users", filters, 10, map[string]interface{}{}, false)

	// Verify results
	assert.NoError(t, err)
	assert.Len(t, results, 2)
	assert.Equal(t, "user1", results[0]["id"])
	assert.Equal(t, "John Doe", results[0]["name"])
	assert.Equal(t, "user2", results[1]["id"])
	assert.Equal(t, "John Smith", results[1]["name"])
}

func TestFirebaseService_QueryCollection_ValidationError(t *testing.T) {
	service := NewFirebaseService("https://api.firebase.com", "test-api-key", 30*time.Second)
	ctx := context.Background()

	// Test empty path
	_, err := service.QueryCollection(ctx, "", []map[string]interface{}{}, 10, map[string]interface{}{}, false)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "collection path is required for query")
}

func TestFirebaseService_QueryCollection_ServerError(t *testing.T) {
	// Create test server that returns error
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		err := json.NewEncoder(w).Encode(QueryResponse{
			Success: false,
			Message: "Invalid query parameters",
		})
		assert.NoError(t, err)
	}))
	defer server.Close()

	service := NewFirebaseService(server.URL, "test-api-key", 30*time.Second)
	ctx := context.Background()

	filters := []map[string]interface{}{
		{
			"field":    "name",
			"operator": "==",
			"value":    "John",
		},
	}

	_, err := service.QueryCollection(ctx, "users", filters, 10, map[string]interface{}{}, false)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "firebase service returned error for query")
}

func TestFirebaseService_QueryCollectionSimple_Success(t *testing.T) {
	// Create test server
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Verify request body has default values
		var requestBody QueryRequest
		err := json.NewDecoder(r.Body).Decode(&requestBody)
		assert.NoError(t, err)
		assert.Equal(t, "users", requestBody.Path)
		assert.Equal(t, 10, requestBody.Limit)       // Default limit
		assert.Equal(t, 0, len(requestBody.OrderBy)) // Empty orderBy
		assert.False(t, requestBody.OrCondition)     // Default false

		// Return success response
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		err = json.NewEncoder(w).Encode(QueryResponse{
			Success: true,
			Data: []map[string]interface{}{
				{
					"id":   "user1",
					"name": "John Doe",
				},
			},
			Message: "Query executed successfully",
		})
		assert.NoError(t, err)
	}))
	defer server.Close()

	// Create service
	service := NewFirebaseService(server.URL, "test-api-key", 30*time.Second)
	ctx := context.Background()

	// Query collection with simple method
	results, err := service.QueryCollectionSimple(ctx, "users", []map[string]interface{}{})

	// Verify results
	assert.NoError(t, err)
	assert.Len(t, results, 1)
	assert.Equal(t, "user1", results[0]["id"])
	assert.Equal(t, "John Doe", results[0]["name"])
}
