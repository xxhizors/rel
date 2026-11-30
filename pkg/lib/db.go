package lib

// DatabaseLevel represents whether data should be stored at org level or tenant level
type DatabaseLevel string

const (
	// DatabaseLevelOrg stores data at the organization level (shared across tenants)
	DatabaseLevelOrg DatabaseLevel = "org"
	// DatabaseLevelTenant stores data at the tenant level (isolated per tenant)
	DatabaseLevelTenant DatabaseLevel = "tenant"
)

// Module represents a module identifier for multi-tenant database routing.
// Applications should define their own module constants using this type.
//
// Example:
//
//	const (
//	    ModuleCatalog    lib.Module = "catalog"
//	    ModuleInventory  lib.Module = "inventory"
//	)
type Module string

// String returns the string representation of the module
func (m Module) String() string {
	return string(m)
}
