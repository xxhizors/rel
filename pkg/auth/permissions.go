package auth

// ResourceType represents a type of resource in the application
type ResourceType string

func (r ResourceType) String() string {
	return string(r)
}

// ResourceAction represents an action that can be performed on a resource
type ResourceAction string

func (a ResourceAction) String() string {
	return string(a)
}

// Common resource actions that applications can use
const (
	ActionView   ResourceAction = "view"
	ActionCreate ResourceAction = "create"
	ActionUpdate ResourceAction = "update"
	ActionDelete ResourceAction = "delete"
)

// GetPermissionName constructs a permission name from resource type and action
// Format: "resourceType:action" (e.g., "catalog:view")
func GetPermissionName(resource ResourceType, action ResourceAction) string {
	return string(resource) + ":" + string(action)
}

// RoutePermissions maps routes to their required permissions
// Applications should define their own route permissions using this type
// Example:
//
//	var MyRoutePermissions = auth.RoutePermissionMap{
//	    "catalog/item": {
//	        "GET":  auth.GetPermissionName("catalog", auth.ActionView),
//	        "POST": auth.GetPermissionName("catalog", auth.ActionCreate),
//	    },
//	}
type RoutePermissionMap map[string]map[string]string

// DefaultRoutePermissions is an empty map that applications can extend
// Applications should define their own route permissions in their codebase
var DefaultRoutePermissions = RoutePermissionMap{}
