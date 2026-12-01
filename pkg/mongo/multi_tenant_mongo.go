package mongo

import (
	"context"
	"fmt"
	"sync"
	"time"

	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"

	"rel/pkg/lib"
	"rel/pkg/log"
)

// MultiTenantDBManager manages multiple database connections for multi-tenancy
type MultiTenantDBManager struct {
	mu                 sync.RWMutex
	tenantDatabases    map[string]*MongoDB                         // tenantId -> MongoDB instance
	tenantModuleLevels map[string]map[lib.Module]lib.DatabaseLevel // tenantId -> module -> database level (cached)
	defaultDatabase    *MongoDB                                    // Default database (used for org-level data)
	ConnectionTimeout  time.Duration                               // Made public for access
}

// TenantModuleConfig represents module database level configuration for a tenant
type TenantModuleConfig struct {
	Module        string // Module name
	DatabaseLevel string // "org" or "tenant"
}

var multiTenantManager *MultiTenantDBManager
var multiTenantManagerOnce sync.Once

// GetMultiTenantDBManager returns the singleton multi-tenant database manager
func GetMultiTenantDBManager() *MultiTenantDBManager {
	multiTenantManagerOnce.Do(func() {
		multiTenantManager = &MultiTenantDBManager{
			tenantDatabases:    make(map[string]*MongoDB),
			tenantModuleLevels: make(map[string]map[lib.Module]lib.DatabaseLevel),
			ConnectionTimeout:  time.Second * 10,
		}
	})
	return multiTenantManager
}

// InitializeTenantDatabase initializes a database connection for a tenant
func (m *MultiTenantDBManager) InitializeTenantDatabase(ctx context.Context, tenantId string, config MongoConfig) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if _, exists := m.tenantDatabases[tenantId]; exists {
		log.InfoWithContext(ctx, fmt.Sprintf("Tenant database %s already initialized", tenantId))
		return nil
	}

	client, err := mongo.Connect(ctx, options.Client().ApplyURI(config.URI))
	if err != nil {
		return fmt.Errorf("failed to connect to MongoDB for tenant %s: %w", tenantId, err)
	}

	// Ping the database
	err = client.Ping(ctx, nil)
	if err != nil {
		return fmt.Errorf("failed to ping MongoDB for tenant %s: %w", tenantId, err)
	}

	db := client.Database(config.Database)
	mongoDB := &MongoDB{
		client:   client,
		database: db,
		timeout:  config.Timeout,
	}

	m.tenantDatabases[tenantId] = mongoDB
	log.InfoWithContext(ctx, fmt.Sprintf("Tenant database %s initialized successfully", tenantId))
	return nil
}

// SetDefaultDatabase sets the default database (for backward compatibility)
func (m *MultiTenantDBManager) SetDefaultDatabase(db *MongoDB) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.defaultDatabase = db
}

// SetTenantModuleLevels caches a tenant's module database level configuration
// This allows quick lookup of which database (org/tenant) to use for each module
func (m *MultiTenantDBManager) SetTenantModuleLevels(tenantId string, moduleLevels map[lib.Module]lib.DatabaseLevel) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.tenantModuleLevels[tenantId] = moduleLevels
}

// GetDefaultDatabase returns the default database
func (m *MultiTenantDBManager) GetDefaultDatabase() *MongoDB {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.defaultDatabase
}

// GetDatabaseForModule returns the appropriate database for a module based on context and tenant config
// Checks tenant's module config to determine if module should use org-level or tenant-level database
// Default behavior: If module level is not explicitly defined, defaults to tenant database (not org)
func (m *MultiTenantDBManager) GetDatabaseForModule(ctx context.Context, module lib.Module) (*MongoDB, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	// Try to get tenant ID from context
	tenantId, hasTenant := lib.GetTenantID(ctx)
	if !hasTenant {
		return nil, fmt.Errorf("tenant ID not found in context")
	}

	// If we have a tenant, check their module config
	moduleLevels, hasConfig := m.tenantModuleLevels[tenantId]
	if hasConfig {
		if databaseLevel, exists := moduleLevels[module]; exists {
			// Use the database level explicitly specified in tenant config

			switch databaseLevel {
			case lib.DatabaseLevelOrg:
				// Use default database for org-level data
				if m.defaultDatabase != nil {
					return m.defaultDatabase, nil
				}
				return nil, fmt.Errorf("default database not initialized")
			case lib.DatabaseLevelTenant:
				// Use tenant database
				if db, exists := m.tenantDatabases[tenantId]; exists {
					return db, nil
				}
				return nil, fmt.Errorf("tenant database not found for tenant %s", tenantId)
			default:
				return nil, fmt.Errorf("invalid database level: %s", databaseLevel)
			}
		}
	}

	// DEFAULT BEHAVIOR: If module level is NOT explicitly defined for this tenant,
	// default to tenant database (not org database) to ensure tenant isolation
	if db, exists := m.tenantDatabases[tenantId]; exists {
		return db, nil
	}
	// Each tenant MUST have a dedicated database configured
	// If tenant database doesn't exist, return an error (no fallback to default)
	return nil, fmt.Errorf("tenant database not found for tenant %s. Each tenant must have a dedicated database configured", tenantId)
}

// GetTenantDatabase returns the tenant database
func (m *MultiTenantDBManager) GetTenantDatabase(tenantId string) (*MongoDB, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	if db, exists := m.tenantDatabases[tenantId]; exists {
		return db, nil
	}
	return nil, fmt.Errorf("tenant database not found for tenant %s", tenantId)
}

// TenantExists checks if a tenant ID exists in the system
// A tenant exists if it has module levels cached (was loaded at startup)
func (m *MultiTenantDBManager) TenantExists(tenantId string) bool {
	m.mu.RLock()
	defer m.mu.RUnlock()

	// Check if tenant has module levels cached (means it was loaded at startup)
	_, exists := m.tenantModuleLevels[tenantId]
	return exists
}

// CloseAll closes all database connections
func (m *MultiTenantDBManager) CloseAll(ctx context.Context) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	var errs []error

	for tenantId, db := range m.tenantDatabases {
		if err := db.Close(ctx); err != nil {
			errs = append(errs, fmt.Errorf("error closing tenant database %s: %w", tenantId, err))
		}
	}

	if m.defaultDatabase != nil {
		if err := m.defaultDatabase.Close(ctx); err != nil {
			errs = append(errs, fmt.Errorf("error closing default database: %w", err))
		}
	}

	if len(errs) > 0 {
		return fmt.Errorf("errors closing databases: %v", errs)
	}

	return nil
}

// MultiTenantMongoDB is a wrapper around MongoDB that routes to the appropriate
// database based on tenant context. It implements BaseMongoDB interface.
type MultiTenantMongoDB struct {
	module lib.Module // The module this wrapper is for (catalog, inventory, etc.)
}

// NewMultiTenantMongoDB creates a new multi-tenant MongoDB wrapper for a specific module.
// This wrapper will automatically route database operations to the correct database
// (org-level or tenant-specific) based on the tenant context in the request.
func NewMultiTenantMongoDB(module lib.Module) BaseMongoDB {
	return &MultiTenantMongoDB{
		module: module,
	}
}

// getDB returns the appropriate database instance for the current context and module.
// It extracts tenant_id from context and routes to the correct database based on
// tenant configuration.
func (m *MultiTenantMongoDB) getDB(ctx context.Context) (*MongoDB, error) {
	manager := GetMultiTenantDBManager()
	return manager.GetDatabaseForModule(ctx, m.module)
}

// PerformTransaction executes a transaction on the appropriate database
func (m *MultiTenantMongoDB) PerformTransaction(ctx context.Context, callback func(ctx context.Context) (string, error)) (string, error) {
	db, err := m.getDB(ctx)
	if err != nil {
		return "", err
	}
	return db.PerformTransaction(ctx, callback)
}

// Create inserts a new document
func (m *MultiTenantMongoDB) Create(ctx context.Context, collection string, document interface{}) (string, error) {
	db, err := m.getDB(ctx)
	if err != nil {
		return "", err
	}
	return db.Create(ctx, collection, document)
}

// CreateMany inserts multiple documents
func (m *MultiTenantMongoDB) CreateMany(ctx context.Context, collection string, documents []interface{}) ([]string, error) {
	db, err := m.getDB(ctx)
	if err != nil {
		return nil, err
	}
	return db.CreateMany(ctx, collection, documents)
}

// ReadUsingMongoID retrieves a document by MongoDB ObjectID
func (m *MultiTenantMongoDB) ReadUsingMongoID(ctx context.Context, collection string, id string, result interface{}) error {
	db, err := m.getDB(ctx)
	if err != nil {
		return err
	}
	return db.ReadUsingMongoID(ctx, collection, id, result)
}

// Read retrieves a document by user-defined ID
func (m *MultiTenantMongoDB) Read(ctx context.Context, collection string, id string, result interface{}) error {
	db, err := m.getDB(ctx)
	if err != nil {
		return err
	}
	return db.Read(ctx, collection, id, result)
}

// Update modifies an existing document
func (m *MultiTenantMongoDB) Update(ctx context.Context, collection string, id string, update interface{}) error {
	db, err := m.getDB(ctx)
	if err != nil {
		return err
	}
	return db.Update(ctx, collection, id, update)
}

// Upsert creates or updates a document by user defined ID in a single round trip
func (m *MultiTenantMongoDB) Upsert(ctx context.Context, collection string, id string, document interface{}) error {
	db, err := m.getDB(ctx)
	if err != nil {
		return err
	}
	return db.Upsert(ctx, collection, id, document)
}

// Delete removes a document
func (m *MultiTenantMongoDB) Delete(ctx context.Context, collection string, id string) error {
	db, err := m.getDB(ctx)
	if err != nil {
		return err
	}
	return db.Delete(ctx, collection, id)
}

// DeleteByID removes a document by user defined ID
func (m *MultiTenantMongoDB) DeleteByID(ctx context.Context, collection string, id string) error {
	db, err := m.getDB(ctx)
	if err != nil {
		return err
	}
	return db.DeleteByID(ctx, collection, id)
}

// List retrieves multiple documents based on a filter
func (m *MultiTenantMongoDB) List(ctx context.Context, collection string, filter interface{}, results interface{}, opts ...*options.FindOptions) error {
	db, err := m.getDB(ctx)
	if err != nil {
		return err
	}
	return db.List(ctx, collection, filter, results, opts...)
}

// ListWithPagination retrieves multiple documents with pagination support
func (m *MultiTenantMongoDB) ListWithPagination(ctx context.Context, collection string, filter interface{}, results interface{}, pageNumber, pageSize int64, groupByField string, opts ...*options.FindOptions) (total int64, totalPages int64, err error) {
	db, err := m.getDB(ctx)
	if err != nil {
		return 0, 0, err
	}
	return db.ListWithPagination(ctx, collection, filter, results, pageNumber, pageSize, groupByField, opts...)
}

// IncrementAndGet atomically increments a counter and returns the new value
func (m *MultiTenantMongoDB) IncrementAndGet(ctx context.Context, collection string, key string) (int64, error) {
	db, err := m.getDB(ctx)
	if err != nil {
		return 0, err
	}
	return db.IncrementAndGet(ctx, collection, key)
}

// Close disconnects from MongoDB
// Note: For multi-tenant wrapper, this is a no-op as we don't own the connections
func (m *MultiTenantMongoDB) Close(ctx context.Context) error {
	// Multi-tenant wrapper doesn't own connections, so this is a no-op
	// Individual database connections are managed by MultiTenantDBManager
	return nil
}

// Aggregate executes an aggregation pipeline on a collection
func (m *MultiTenantMongoDB) Aggregate(ctx context.Context, collection string, pipeline []any) ([]map[string]any, error) {
	db, err := m.getDB(ctx)
	if err != nil {
		return nil, err
	}
	return db.Aggregate(ctx, collection, pipeline)
}

func (m *MultiTenantMongoDB) EnsureUniqueIndex(ctx context.Context, collection string, fields ...string) error {
	db, err := m.getDB(ctx)
	if err != nil {
		return err
	}
	return db.EnsureUniqueIndex(ctx, collection, fields...)
}
