package auth

import (
	"fmt"
	"net/http"
	"os"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/xxhizors/rel/pkg/lib"
	"github.com/xxhizors/rel/pkg/log"
)

const (
	AuthorizationHeader = "Authorization"
	BearerPrefix        = "Bearer "
)

// AuthMiddlewareConfig configures the auth middleware behavior
type AuthMiddlewareConfig struct {
	// PublicPaths are paths that don't require authentication
	PublicPaths []string
	// SkipLocalAuth if true, skips auth in local environment
	SkipLocalAuth bool
}

// DefaultAuthMiddlewareConfig returns a default auth middleware config
func DefaultAuthMiddlewareConfig() AuthMiddlewareConfig {
	return AuthMiddlewareConfig{
		PublicPaths: []string{
			"/health",
		},
		SkipLocalAuth: true,
	}
}

func isPublicPath(path string, publicPaths []string) bool {
	for _, publicPath := range publicPaths {
		if path == publicPath {
			return true
		}
	}
	return false
}

// getRoutePermission retrieves the permission for a route, handling wildcard patterns.
// It first tries an exact match, then tries to match against wildcard patterns (routes ending with /*).
// Example: requestPath "/production/workOrder/123" will match pattern "/production/workOrder/*"
// func getRoutePermission(requestPath, method string) string {
// 	// First try exact match
// 	if routePerms, exists := RoutePermissions[requestPath]; exists {
// 		if permission, exists := routePerms[method]; exists {
// 			return permission
// 		}
// 	}

// 	// Try wildcard pattern matching
// 	// Replace segments from the end with /* to match wildcard patterns
// 	pathSegments := strings.Split(requestPath, "/")

// 	// Try replacing the last segment(s) with /* to match wildcard patterns
// 	// For "/production/workOrder/123", try:
// 	// - "/production/workOrder/*"
// 	// - "/production/*"
// 	for i := len(pathSegments) - 1; i > 0; i-- {
// 		// Build path up to segment i, then append /*
// 		wildcardPath := strings.Join(pathSegments[:i], "/") + "/*"

// 		if routePerms, exists := RoutePermissions[wildcardPath]; exists {
// 			if permission, exists := routePerms[method]; exists {
// 				return permission
// 			}
// 		}
// 	}

// 	return ""
// }

// AuthMiddleware creates an authentication middleware with default config
func AuthMiddleware(authService BaseAuthService) gin.HandlerFunc {
	return AuthMiddlewareWithConfig(authService, DefaultAuthMiddlewareConfig())
}

// AuthMiddlewareWithConfig creates an authentication middleware with custom config
func AuthMiddlewareWithConfig(authService BaseAuthService, config AuthMiddlewareConfig) gin.HandlerFunc {
	return func(c *gin.Context) {
		// Skip auth for public paths
		if isPublicPath(c.Request.URL.Path, config.PublicPaths) || c.Request.Method == "OPTIONS" {
			c.Next()
			return
		}

		if config.SkipLocalAuth && os.Getenv("ENV") == "local" {
			c.Set("user_id", "0")
			c.Next()
			return
		}

		authHeader := c.GetHeader(AuthorizationHeader)
		if authHeader == "" {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "Authorization header is required", "code": lib.ErrorCodeUnauthorized})
			c.Abort()
			return
		}

		if !strings.HasPrefix(authHeader, BearerPrefix) {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "Invalid authorization header format", "code": lib.ErrorCodeUnauthorized})
			c.Abort()
			return
		}

		token := strings.TrimPrefix(authHeader, BearerPrefix)
		if token == "" {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "Token is required", "code": lib.ErrorCodeUnauthorized})
			c.Abort()
			return
		}

		// Validate JWT token
		claims, err := authService.ValidateToken(token)
		if err != nil {
			log.ErrorWithContext(c.Request.Context(), fmt.Sprintf("Token validation failed: %v", err))
			c.JSON(http.StatusUnauthorized, gin.H{"error": "Invalid token", "code": lib.ErrorCodeUnauthorized})
			c.Abort()
			return
		}

		// OPA - check if user has permission to access the resource
		// Prepare OPA authorization input

		// requestPath := strings.TrimPrefix(c.Request.URL.Path, "/")
		// method := c.Request.Method

		// // Try to get permission for this route
		// // First try exact match, then try wildcard pattern matching
		// permission := getRoutePermission(requestPath, method)

		// // If no permission is defined for this route, treat it as public and allow access
		// if permission != "" {

		// 	resourceType := strings.Split(permission, ":")[0]
		// 	action := strings.Split(permission, ":")[1]

		// 	authInput := &OpaAuthorizationInput{
		// 		AccessToken: token,
		// 		Resource: &Resource{
		// 			Type:    resourceType,
		// 			Action:  action,
		// 			Account: c.GetHeader("X-Tenant-ID"),
		// 		},
		// 	}

		// 	// Check authorization with OPA
		// 	result, err := authService.CheckAllowedAndGetConditions(authInput)
		// 	if err != nil {
		// 		log.ErrorWithContext(c.Request.Context(), fmt.Sprintf("OPA authorization check failed: %v", err))
		// 		c.JSON(http.StatusInternalServerError, gin.H{"error": "Authorization check failed"})
		// 		c.Abort()
		// 		return
		// 	}

		// 	if !result.Allow {
		// 		log.InfoWithContext(c.Request.Context(), fmt.Sprintf("Access denied for user %s to resource %s", claims.UserID, authInput.Resource.Type))
		// 		c.JSON(http.StatusForbidden, gin.H{"error": "Access denied", "code": lib.ErrCodeForbidden})
		// 		c.Abort()
		// 		return
		// 	}

		// 	// Set any conditions returned by OPA in the context for use by handlers
		// 	if len(result.Conditions) > 0 {
		// 		c.Set("opa_conditions", result.Conditions)
		// 		log.InfoWithContext(c.Request.Context(), fmt.Sprintf("Applied %d OPA conditions for user %s", len(result.Conditions), claims.UserID))
		// 	}
		// }

		// Set user information in context
		c.Set("user_id", claims.UserID)
		c.Set("user_email", claims.Email)

		c.Next()
	}
}
