package opa

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/xxhizors/rel/pkg/log"
	"go.uber.org/zap"

	"github.com/gin-gonic/gin"
	"github.com/xxhizors/rel/pkg/auth"
	"github.com/xxhizors/rel/pkg/filter"
)

type OpaClient struct {
	httpClient *http.Client
	Config     OpaConfig
}

type OpaConfig struct {
	URL string
}

type OpaRequest struct {
	Input *auth.OpaAuthorizationInput `json:"input"`
}

type OpaResponse struct {
	Result *auth.OpaResult `json:"result"`
}

func NewOpaClient(cfg OpaConfig) *OpaClient {
	return &OpaClient{
		httpClient: &http.Client{
			Timeout: 10 * time.Second,
		},
		Config: cfg,
	}
}

// GetOpaConditions extracts OPA authorization conditions from Gin context
// Handlers can use these conditions to apply additional filters to their queries
func GetOpaConditions(c *gin.Context) []filter.Filter {
	if conditions, exists := c.Get("opa_conditions"); exists {
		if filters, ok := conditions.([]filter.Filter); ok {
			return filters
		}
	}
	return nil
}

// MergeOpaFilters merges OPA authorization conditions with existing filters
// This is useful for handlers that need to apply both user-requested filters and OPA conditions
func MergeOpaFilters(c *gin.Context, existingFilters filter.Filters) filter.Filters {
	opaConditions := GetOpaConditions(c)
	if len(opaConditions) == 0 {
		return existingFilters
	}

	// Combine existing filters with OPA conditions
	merged := make(filter.Filters, len(existingFilters)+len(opaConditions))
	copy(merged, existingFilters)
	copy(merged[len(existingFilters):], opaConditions)

	return merged
}

func (c *OpaClient) CheckAllowedAndGetConditions(input *auth.OpaAuthorizationInput) (*auth.OpaResult, error) {
	if c.Config.URL == "" {
		return nil, fmt.Errorf("OPA URL not configured")
	}

	jsonData, err := json.Marshal(OpaRequest{Input: input})
	if err != nil {
		return nil, fmt.Errorf("failed to marshal OPA request: %w", err)
	}

	// Build the URL for the policy
	url := c.Config.URL

	// Create HTTP request
	req, err := http.NewRequestWithContext(context.Background(), "POST", url, bytes.NewBuffer(jsonData))
	if err != nil {
		return nil, fmt.Errorf("failed to create HTTP request: %w", err)
	}

	req.Header.Set("Content-Type", "application/json")

	// Execute the request
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("failed to execute OPA request: %w", err)
	}
	defer func() {
		if closeErr := resp.Body.Close(); closeErr != nil {
			log.ErrorWithContext(context.Background(), "failed to close response body", zap.Error(closeErr))
		}
	}()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("OPA server returned status %d", resp.StatusCode)
	}

	// Parse the response directly into OpaResponse since operators match
	opaResponse := &OpaResponse{}
	if err := json.NewDecoder(resp.Body).Decode(&opaResponse); err != nil {
		return nil, fmt.Errorf("failed to decode OPA response: %w", err)
	}

	if opaResponse.Result == nil {
		return nil, fmt.Errorf("OPA response does not contain result")
	}

	return opaResponse.Result, nil
}
