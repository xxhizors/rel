package tenant

import (
	"fmt"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/xxhizors/rel/pkg/lib"
	"github.com/xxhizors/rel/pkg/mongo"
)

// TenantMiddlewareConfig configures the tenant middleware behavior
type TenantMiddlewareConfig struct {
	// PublicPaths are paths that don't require tenant ID
	PublicPaths []string
	// DefaultTenantID is the fallback tenant ID when header is missing (empty means required)
	DefaultTenantID string
	// RequireTenantID if true, returns error when tenant ID is missing and no default is set
	RequireTenantID bool
	// ValidateTenant if true, validates tenant exists in the database manager
	ValidateTenant bool
	// TenantHeader is the header name for tenant ID (default: X-Tenant-ID)
	TenantHeader string
}

// DefaultTenantMiddlewareConfig returns a default configuration
func DefaultTenantMiddlewareConfig() TenantMiddlewareConfig {
	return TenantMiddlewareConfig{
		PublicPaths: []string{
			"/health",
			"/tenants",
			"/tenants/",
		},
		DefaultTenantID: "",
		RequireTenantID: true,
		ValidateTenant:  true,
		TenantHeader:    "X-Tenant-ID",
	}
}

// TenantMiddleware extracts tenant information from request headers
// Tenant ID must be provided in the configured header (default: X-Tenant-ID)
// Public paths are excluded from this requirement
func TenantMiddleware(cfg TenantMiddlewareConfig) gin.HandlerFunc {
	if cfg.TenantHeader == "" {
		cfg.TenantHeader = "X-Tenant-ID"
	}

	isPublicPath := func(path string) bool {
		// Normalize path (remove trailing slash for comparison)
		normalizedPath := path
		if len(normalizedPath) > 1 && normalizedPath[len(normalizedPath)-1] == '/' {
			normalizedPath = normalizedPath[:len(normalizedPath)-1]
		}

		for _, publicPath := range cfg.PublicPaths {
			if path == publicPath || normalizedPath == publicPath {
				return true
			}
		}
		return false
	}

	return func(c *gin.Context) {
		// Skip tenant requirement for public paths
		if isPublicPath(c.Request.URL.Path) || c.Request.Method == "OPTIONS" {
			c.Next()
			return
		}

		// Extract tenant ID from request header
		tenantId := c.GetHeader(cfg.TenantHeader)
		if tenantId == "" {
			if cfg.DefaultTenantID != "" {
				tenantId = cfg.DefaultTenantID
			} else if cfg.RequireTenantID {
				c.JSON(http.StatusBadRequest, gin.H{
					"error": fmt.Sprintf("%s header is required", cfg.TenantHeader),
					"code":  lib.ErrorCodeInvalidRequest,
				})
				c.Abort()
				return
			}
		}

		// Validate that the tenant exists in the system (if configured)
		if cfg.ValidateTenant && tenantId != "" {
			manager := mongo.GetMultiTenantDBManager()
			if !manager.TenantExists(tenantId) {
				c.JSON(http.StatusBadRequest, gin.H{
					"error": fmt.Sprintf("Invalid tenant ID: %s. Tenant does not exist or is not configured.", tenantId),
					"code":  lib.ErrorCodeInvalidRequest,
				})
				c.Abort()
				return
			}
		}

		// Set tenant ID directly in gin context for use by handlers
		// This makes it accessible both via c.Get("tenant_id") and when gin.Context is used as context.Context
		if tenantId != "" {
			c.Set("tenant_id", tenantId)
		}
		c.Next()
	}
}
