package firebase

import (
	"context"
	"fmt"
	"time"

	"github.com/xxhizors/rel/pkg/http"
)

type BaseFirebaseService interface {
	AddDocument(ctx context.Context, collectionPath string, data map[string]interface{}, addTime bool, timeKey string) (string, error)
	AddDocumentWithRetry(ctx context.Context, collectionPath string, data map[string]interface{}, addTime bool, timeKey string, maxRetries int) (string, error)
	AddDocumentBatch(ctx context.Context, collectionPath string, documents []map[string]interface{}, addTime bool, timeKey string) ([]string, error)
	QueryCollection(ctx context.Context, path string, filters []map[string]interface{}, limit int, orderBy map[string]interface{}, orCondition bool) ([]map[string]interface{}, error)
	QueryCollectionSimple(ctx context.Context, path string, filters []map[string]interface{}) ([]map[string]interface{}, error)
}

// FirebaseService provides methods for interacting with Firebase
type FirebaseService struct {
	httpAdapter http.HTTPClient
	baseURL     string
	apiKey      string
}

// DocumentRequest represents the request payload for adding a document
type DocumentRequest struct {
	Data    map[string]interface{} `json:"data"`
	AddTime bool                   `json:"addTime,omitempty"`
	TimeKey string                 `json:"timekey,omitempty"`
}

// DocumentResponse represents the response from adding a document
type DocumentResponse struct {
	Success bool `json:"success"`
	Data    struct {
		DocumentID string `json:"documentId"`
	} `json:"data"`
	Message string `json:"message"`
}

// ApiResponse represents the general API response structure
type ApiResponse struct {
	Success bool        `json:"success"`
	Data    interface{} `json:"data,omitempty"`
	Message string      `json:"message"`
	Error   string      `json:"error,omitempty"`
	Code    int         `json:"code,omitempty"`
}

// QueryRequest represents the request payload for querying a collection
type QueryRequest struct {
	Path        string                   `json:"path"`
	Filters     []map[string]interface{} `json:"filters,omitempty"`
	Limit       int                      `json:"limit,omitempty"`
	OrderBy     map[string]interface{}   `json:"orderBy,omitempty"`
	OrCondition bool                     `json:"orCondition,omitempty"`
}

// QueryResponse represents the response from querying a collection
type QueryResponse struct {
	Success bool                     `json:"success"`
	Data    []map[string]interface{} `json:"data"`
	Message string                   `json:"message"`
	Error   string                   `json:"error,omitempty"`
	Code    int                      `json:"code,omitempty"`
}

// NewFirebaseService creates a new Firebase service instance
func NewFirebaseService(baseURL, apiKey string, timeout time.Duration) *FirebaseService {
	return &FirebaseService{
		httpAdapter: http.NewHTTPAdapter(timeout),
		baseURL:     baseURL,
		apiKey:      apiKey,
	}
}

// NewFirebaseServiceWithClient creates a new Firebase service with custom HTTP client
func NewFirebaseServiceWithClient(baseURL, apiKey string, httpAdapter http.HTTPClient) *FirebaseService {
	return &FirebaseService{
		httpAdapter: httpAdapter,
		baseURL:     baseURL,
		apiKey:      apiKey,
	}
}

// AddDocument adds a document to the specified collection path
func (f *FirebaseService) AddDocument(ctx context.Context, collectionPath string, data map[string]interface{}, addTime bool, timeKey string) (string, error) {
	// Validate inputs
	if collectionPath == "" {
		return "", fmt.Errorf("collection path is required")
	}

	if data == nil {
		return "", fmt.Errorf("data object is required")
	}

	// Prepare request payload
	requestBody := DocumentRequest{
		Data:    data,
		AddTime: addTime,
		TimeKey: timeKey,
	}

	// Build URL
	url := fmt.Sprintf("%s/api/firebase/documents/%s", f.baseURL, collectionPath)

	// Prepare request options with authentication
	options := &http.RequestOptions{
		Headers: map[string]string{
			"Authorization": fmt.Sprintf("Bearer %s", f.apiKey),
			"Content-Type":  "application/json",
		},
	}

	// Make the request
	var response DocumentResponse
	err := f.httpAdapter.PostJSON(ctx, url, requestBody, &response, options)
	if err != nil {
		return "", fmt.Errorf("failed to add document: %w", err)
	}

	// Check if the request was successful
	if !response.Success {
		return "", fmt.Errorf("firebase service returned error: %s", response.Message)
	}

	return response.Data.DocumentID, nil
}

// AddDocumentWithRetry adds a document with retry mechanism
func (f *FirebaseService) AddDocumentWithRetry(ctx context.Context, collectionPath string, data map[string]interface{}, addTime bool, timeKey string, maxRetries int) (string, error) {
	var lastErr error

	for i := 0; i < maxRetries; i++ {
		documentID, err := f.AddDocument(ctx, collectionPath, data, addTime, timeKey)
		if err == nil {
			return documentID, nil
		}

		lastErr = err

		// Don't retry on validation errors
		if isValidationError(err) {
			break
		}

		// Wait before retry (exponential backoff)
		if i < maxRetries-1 {
			select {
			case <-ctx.Done():
				return "", ctx.Err()
			case <-time.After(time.Duration(i+1) * time.Second):
				continue
			}
		}
	}

	return "", fmt.Errorf("failed to add document after %d retries: %w", maxRetries, lastErr)
}

// AddDocumentBatch adds multiple documents in a batch
func (f *FirebaseService) AddDocumentBatch(ctx context.Context, collectionPath string, documents []map[string]interface{}, addTime bool, timeKey string) ([]string, error) {
	if len(documents) == 0 {
		return []string{}, nil
	}

	documentIDs := make([]string, len(documents))
	errors := make([]error, 0)

	// Process documents concurrently with a limit
	semaphore := make(chan struct{}, 5) // Limit concurrent requests
	results := make(chan struct {
		index int
		id    string
		err   error
	}, len(documents))

	// Start goroutines for each document
	for i, doc := range documents {
		go func(index int, document map[string]interface{}) {
			semaphore <- struct{}{} // Acquire semaphore
			defer func() {
				<-semaphore // Release semaphore
			}()

			documentID, err := f.AddDocument(ctx, collectionPath, document, addTime, timeKey)
			results <- struct {
				index int
				id    string
				err   error
			}{index, documentID, err}
		}(i, doc)
	}

	// Collect results
	for i := 0; i < len(documents); i++ {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case result := <-results:
			if result.err != nil {
				errors = append(errors, fmt.Errorf("document %d: %w", result.index, result.err))
			} else {
				documentIDs[result.index] = result.id
			}
		}
	}

	// Return error if any documents failed
	if len(errors) > 0 {
		return documentIDs, fmt.Errorf("batch operation failed: %v", errors)
	}

	return documentIDs, nil
}

// QueryCollection queries a collection with optional filters, limit, and ordering
func (f *FirebaseService) QueryCollection(ctx context.Context, path string, filters []map[string]interface{}, limit int, orderBy map[string]interface{}, orCondition bool) ([]map[string]interface{}, error) {
	if path == "" {
		return nil, fmt.Errorf("collection path is required for query")
	}

	requestBody := QueryRequest{
		Path:        path,
		Filters:     filters,
		Limit:       limit,
		OrderBy:     orderBy,
		OrCondition: orCondition,
	}

	url := fmt.Sprintf("%s/api/firebase/collections/query", f.baseURL)

	options := &http.RequestOptions{
		Headers: map[string]string{
			"Authorization": fmt.Sprintf("Bearer %s", f.apiKey),
			"Content-Type":  "application/json",
		},
	}

	var response QueryResponse
	err := f.httpAdapter.PostJSON(ctx, url, requestBody, &response, options)
	if err != nil {
		return nil, fmt.Errorf("failed to query collection: %w", err)
	}

	if !response.Success {
		return nil, fmt.Errorf("firebase service returned error for query: %s", response.Message)
	}

	return response.Data, nil
}

// QueryCollectionSimple queries a collection with default limit and no ordering
func (f *FirebaseService) QueryCollectionSimple(ctx context.Context, path string, filters []map[string]interface{}) ([]map[string]interface{}, error) {
	return f.QueryCollection(ctx, path, filters, 10, map[string]interface{}{}, false)
}

// isValidationError checks if the error is a validation error (should not retry)
func isValidationError(err error) bool {
	if err == nil {
		return false
	}

	errorMsg := err.Error()
	validationErrors := []string{
		"collection path is required",
		"data object is required",
		"collection path is required for query",
		"invalid collection path",
		"invalid data format",
	}

	for _, validationErr := range validationErrors {
		if errorMsg == validationErr {
			return true
		}
	}

	return false
}

// GetBaseURL returns the base URL of the Firebase service
func (f *FirebaseService) GetBaseURL() string {
	return f.baseURL
}
