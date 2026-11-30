//go:build slow

package mongo

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"gopkg.in/yaml.v3"

	"github.com/xxhizors/rel/pkg/lib"
	"github.com/xxhizors/rel/pkg/log"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type MultiTenantTestConfig struct {
	MongoDB struct {
		URI string `yaml:"uri"`
	} `yaml:"mongodb"`
}

func getTestMongoURI() string {
	uri := "mongodb://127.0.0.1:27017/?directConnection=true&serverSelectionTimeoutMS=2000&appName=mongosh+2.4.0"

	if uri == "" {
		data, err := os.ReadFile("../../../config/test.yml")
		if err != nil {
			uri = "mongodb://127.0.0.1:27017/?directConnection=true&serverSelectionTimeoutMS=2000&appName=mongosh+2.4.0"
		} else {
			var testConfig MultiTenantTestConfig
			if err := yaml.Unmarshal(data, &testConfig); err != nil {
				uri = "mongodb://127.0.0.1:27017/?directConnection=true&serverSelectionTimeoutMS=2000&appName=mongosh+2.4.0"
			} else {
				uri = testConfig.MongoDB.URI
			}
		}
	}

	return uri
}

func setupTestDBWithName(dbName string) *MongoDB {
	uri := getTestMongoURI()

	config := MongoConfig{
		URI:      uri,
		Database: dbName,
		Timeout:  time.Second * 10,
	}

	db, err := InitialiseMongoDB(context.Background(), config)
	if err != nil {
		log.FatalWithContext(context.Background(), fmt.Sprintf("Error initialising MongoDB: %v", err.Error()))
	}

	err = db.DropCollections(context.Background())
	if err != nil {
		log.ErrorWithContext(context.Background(), fmt.Sprintf("Error dropping collections: %v", err.Error()))
	}
	return db
}

// Static test database names - cleanup will drop them after each test
const (
	testDefaultDBName = "golib_test_default_db"
	testTenantDBName  = "golib_test_tenant_db"
)

// Test module constants for testing multi-tenant database functionality
const (
	ModuleCatalog    lib.Module = "catalog"
	ModuleInventory  lib.Module = "inventory"
	ModuleProduction lib.Module = "production"
)

func cleanupMultiTenantManager(ctx context.Context) {
	// Clean up all databases and clear state
	manager := GetMultiTenantDBManager()

	// Drop collections from all tenant databases before closing
	manager.mu.RLock()
	for tenantId, db := range manager.tenantDatabases {
		if db != nil {
			_ = db.DropCollections(ctx)
			log.InfoWithContext(ctx, fmt.Sprintf("Dropped collections for tenant %s", tenantId))
		}
	}
	if manager.defaultDatabase != nil {
		_ = manager.defaultDatabase.DropCollections(ctx)
		log.InfoWithContext(ctx, "Dropped collections from default database")
	}
	manager.mu.RUnlock()

	err := manager.CloseAll(ctx)
	if err != nil {
		log.ErrorWithContext(ctx, fmt.Sprintf("Error closing multi-tenant manager: %v", err.Error()))
	}
	// Clear tenant databases and module levels
	manager.mu.Lock()
	manager.tenantDatabases = make(map[string]*MongoDB)
	manager.tenantModuleLevels = make(map[string]map[lib.Module]lib.DatabaseLevel)
	manager.defaultDatabase = nil
	manager.mu.Unlock()
}

// Test GetMultiTenantDBManager
func TestGetMultiTenantDBManager(t *testing.T) {
	ctx := context.Background()
	defer cleanupMultiTenantManager(ctx)

	// Test singleton behavior
	manager1 := GetMultiTenantDBManager()
	manager2 := GetMultiTenantDBManager()

	assert.NotNil(t, manager1)
	assert.NotNil(t, manager2)
	assert.Equal(t, manager1, manager2) // Should be the same instance

	// Test initial state
	manager1.mu.RLock()
	assert.NotNil(t, manager1.tenantDatabases)
	assert.NotNil(t, manager1.tenantModuleLevels)
	manager1.mu.RUnlock()
	assert.Equal(t, time.Second*10, manager1.ConnectionTimeout)
}

// Test InitializeTenantDatabase
func TestMultiTenantDBManager_InitializeTenantDatabase(t *testing.T) {
	ctx := context.Background()
	defer cleanupMultiTenantManager(ctx)
	manager := GetMultiTenantDBManager()

	uri := getTestMongoURI()
	config := MongoConfig{
		URI:      uri,
		Database: testTenantDBName,
		Timeout:  time.Second * 10,
	}

	// Test successful initialization
	err := manager.InitializeTenantDatabase(ctx, "tenant1", config)
	assert.NoError(t, err)

	// Test that tenant database is stored
	db, err := manager.GetTenantDatabase("tenant1")
	assert.NoError(t, err)
	assert.NotNil(t, db)

	// Test re-initialization (should not error)
	err = manager.InitializeTenantDatabase(ctx, "tenant1", config)
	assert.NoError(t, err)

}

// Test SetDefaultDatabase and GetDefaultDatabase
func TestMultiTenantDBManager_SetAndGetDefaultDatabase(t *testing.T) {
	ctx := context.Background()
	defer cleanupMultiTenantManager(ctx)
	manager := GetMultiTenantDBManager()

	defaultDB := setupTestDBWithName(testDefaultDBName)
	// Note: cleanupMultiTenantManager will handle closing connections

	// Test setting default database
	manager.SetDefaultDatabase(defaultDB)

	// Test getting default database
	retrievedDB := manager.GetDefaultDatabase()
	assert.NotNil(t, retrievedDB)
	assert.Equal(t, defaultDB, retrievedDB)
}

// Test SetTenantModuleLevels
func TestMultiTenantDBManager_SetTenantModuleLevels(t *testing.T) {
	ctx := context.Background()
	defer cleanupMultiTenantManager(ctx)
	manager := GetMultiTenantDBManager()

	moduleLevels := map[lib.Module]lib.DatabaseLevel{
		ModuleCatalog:    lib.DatabaseLevelTenant,
		ModuleInventory:  lib.DatabaseLevelOrg,
		ModuleProduction: lib.DatabaseLevelTenant,
	}

	manager.SetTenantModuleLevels("tenant1", moduleLevels)

	// Verify module levels are cached
	manager.mu.RLock()
	cachedLevels, exists := manager.tenantModuleLevels["tenant1"]
	manager.mu.RUnlock()

	assert.True(t, exists)
	assert.Equal(t, lib.DatabaseLevelTenant, cachedLevels[ModuleCatalog])
	assert.Equal(t, lib.DatabaseLevelOrg, cachedLevels[ModuleInventory])
	assert.Equal(t, lib.DatabaseLevelTenant, cachedLevels[ModuleProduction])
}

// Test GetDatabaseForModule - Tenant with explicit module config
func TestMultiTenantDBManager_GetDatabaseForModule_WithExplicitConfig(t *testing.T) {
	ctx := context.Background()
	defer cleanupMultiTenantManager(ctx)
	manager := GetMultiTenantDBManager()

	// Setup default database
	defaultDB := setupTestDBWithName(testDefaultDBName)
	// Note: cleanupMultiTenantManager will handle closing connections
	manager.SetDefaultDatabase(defaultDB)

	// Setup tenant database
	uri := getTestMongoURI()
	tenantConfig := MongoConfig{
		URI:      uri,
		Database: testTenantDBName,
		Timeout:  time.Second * 10,
	}
	err := manager.InitializeTenantDatabase(ctx, "tenant1", tenantConfig)
	require.NoError(t, err)

	// Set module levels: catalog uses tenant DB, inventory uses org DB
	moduleLevels := map[lib.Module]lib.DatabaseLevel{
		ModuleCatalog:   lib.DatabaseLevelTenant,
		ModuleInventory: lib.DatabaseLevelOrg,
	}
	manager.SetTenantModuleLevels("tenant1", moduleLevels)

	// Test with tenant context
	tenantCtx := lib.WithTenantID(ctx, "tenant1")

	// Catalog module should use tenant database
	catalogDB, err := manager.GetDatabaseForModule(tenantCtx, ModuleCatalog)
	assert.NoError(t, err)
	assert.NotNil(t, catalogDB)
	tenantDB, _ := manager.GetTenantDatabase("tenant1")
	assert.Equal(t, tenantDB, catalogDB)

	// Inventory module should use org database
	inventoryDB, err := manager.GetDatabaseForModule(tenantCtx, ModuleInventory)
	assert.NoError(t, err)
	assert.NotNil(t, inventoryDB)
	assert.Equal(t, defaultDB, inventoryDB)
}

// Test GetDatabaseForModule - Tenant without explicit module config (defaults to tenant)
func TestMultiTenantDBManager_GetDatabaseForModule_DefaultToTenant(t *testing.T) {
	ctx := context.Background()
	defer cleanupMultiTenantManager(ctx)
	manager := GetMultiTenantDBManager()

	// Setup default database
	defaultDB := setupTestDBWithName(testDefaultDBName)
	// Note: cleanupMultiTenantManager will handle closing connections
	manager.SetDefaultDatabase(defaultDB)

	// Setup tenant database
	uri := getTestMongoURI()
	tenantConfig := MongoConfig{
		URI:      uri,
		Database: testTenantDBName,
		Timeout:  time.Second * 10,
	}
	err := manager.InitializeTenantDatabase(ctx, "tenant1", tenantConfig)
	require.NoError(t, err)

	// Set empty module levels (no explicit config)
	manager.SetTenantModuleLevels("tenant1", map[lib.Module]lib.DatabaseLevel{})

	// Test with tenant context - should default to tenant database
	tenantCtx := lib.WithTenantID(ctx, "tenant1")
	productionDB, err := manager.GetDatabaseForModule(tenantCtx, ModuleProduction)
	assert.NoError(t, err)
	assert.NotNil(t, productionDB)
	tenantDB, _ := manager.GetTenantDatabase("tenant1")
	assert.Equal(t, tenantDB, productionDB) // Should use tenant DB, not org DB
}

// Test GetDatabaseForModule - Tenant without database (should error)
func TestMultiTenantDBManager_GetDatabaseForModule_TenantWithoutDatabase(t *testing.T) {
	ctx := context.Background()
	defer cleanupMultiTenantManager(ctx)
	manager := GetMultiTenantDBManager()

	// Setup default database
	defaultDB := setupTestDBWithName(testDefaultDBName)
	// Note: cleanupMultiTenantManager will handle closing connections
	manager.SetDefaultDatabase(defaultDB)

	// Set module levels but don't initialize tenant database
	manager.SetTenantModuleLevels("tenant1", map[lib.Module]lib.DatabaseLevel{
		ModuleCatalog: lib.DatabaseLevelTenant,
	})

	// Test with tenant context - should error because tenant database doesn't exist
	tenantCtx := lib.WithTenantID(ctx, "tenant1")
	_, err := manager.GetDatabaseForModule(tenantCtx, ModuleCatalog)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "tenant database not found for tenant tenant1")
}

// Test GetDatabaseForModule - No tenant context (uses default)
func TestMultiTenantDBManager_GetDatabaseForModule_NoTenantContext(t *testing.T) {
	ctx := context.Background()
	defer cleanupMultiTenantManager(ctx)
	manager := GetMultiTenantDBManager()

	// Setup default database
	defaultDB := setupTestDBWithName(testDefaultDBName)
	// Note: cleanupMultiTenantManager will handle closing connections
	manager.SetDefaultDatabase(defaultDB)

	// Test without tenant context - should error because no tenant ID
	db, err := manager.GetDatabaseForModule(ctx, ModuleCatalog)
	assert.Nil(t, db)
	assert.Equal(t, err.Error(), "tenant ID not found in context")
}

// Test GetTenantDatabase
func TestMultiTenantDBManager_GetTenantDatabase(t *testing.T) {
	ctx := context.Background()
	defer cleanupMultiTenantManager(ctx)
	manager := GetMultiTenantDBManager()

	uri := getTestMongoURI()
	config := MongoConfig{
		URI:      uri,
		Database: testTenantDBName,
		Timeout:  time.Second * 10,
	}

	// Test getting non-existent tenant
	_, err := manager.GetTenantDatabase("nonexistent")
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "tenant database not found")

	// Initialize tenant database
	err = manager.InitializeTenantDatabase(ctx, "tenant1", config)
	require.NoError(t, err)

	// Test getting existing tenant
	db, err := manager.GetTenantDatabase("tenant1")
	assert.NoError(t, err)
	assert.NotNil(t, db)
}

// Test TenantExists
func TestMultiTenantDBManager_TenantExists(t *testing.T) {
	ctx := context.Background()
	defer cleanupMultiTenantManager(ctx)
	manager := GetMultiTenantDBManager()

	// Test non-existent tenant
	exists := manager.TenantExists("nonexistent")
	assert.False(t, exists)

	// Set module levels (this is what makes a tenant "exist")
	manager.SetTenantModuleLevels("tenant1", map[lib.Module]lib.DatabaseLevel{
		ModuleCatalog: lib.DatabaseLevelTenant,
	})

	// Test existing tenant
	exists = manager.TenantExists("tenant1")
	assert.True(t, exists)
}

// Test CloseAll
func TestMultiTenantDBManager_CloseAll(t *testing.T) {
	ctx := context.Background()
	defer cleanupMultiTenantManager(ctx)
	manager := GetMultiTenantDBManager()

	// Setup default database
	defaultDB := setupTestDBWithName(testDefaultDBName)
	manager.SetDefaultDatabase(defaultDB)

	// Setup tenant databases
	uri := getTestMongoURI()
	config := MongoConfig{
		URI:      uri,
		Database: testTenantDBName,
		Timeout:  time.Second * 10,
	}
	err := manager.InitializeTenantDatabase(ctx, "tenant1", config)
	require.NoError(t, err)

	err = manager.InitializeTenantDatabase(ctx, "tenant2", MongoConfig{
		URI:      uri,
		Database: testTenantDBName,
		Timeout:  time.Second * 10,
	})
	require.NoError(t, err)

	// Close all databases
	err = manager.CloseAll(ctx)
	assert.NoError(t, err)
}

// Test MultiTenantMongoDB - NewMultiTenantMongoDB
func TestNewMultiTenantMongoDB(t *testing.T) {
	wrapper := NewMultiTenantMongoDB(ModuleCatalog)
	assert.NotNil(t, wrapper)

	mtWrapper, ok := wrapper.(*MultiTenantMongoDB)
	assert.True(t, ok)
	assert.Equal(t, ModuleCatalog, mtWrapper.module)
}

// Test MultiTenantMongoDB - Create
func TestMultiTenantMongoDB_Create(t *testing.T) {
	ctx := context.Background()
	defer cleanupMultiTenantManager(ctx)
	manager := GetMultiTenantDBManager()

	// Setup default database
	defaultDB := setupTestDBWithName(testDefaultDBName)
	// Note: cleanupMultiTenantManager will handle closing connections
	manager.SetDefaultDatabase(defaultDB)

	// Setup tenant database
	uri := getTestMongoURI()
	tenantConfig := MongoConfig{
		URI:      uri,
		Database: testTenantDBName,
		Timeout:  time.Second * 10,
	}
	err := manager.InitializeTenantDatabase(ctx, "tenant1", tenantConfig)
	require.NoError(t, err)

	// Set module to use tenant database
	manager.SetTenantModuleLevels("tenant1", map[lib.Module]lib.DatabaseLevel{
		ModuleCatalog: lib.DatabaseLevelTenant,
	})

	// Create wrapper
	wrapper := NewMultiTenantMongoDB(ModuleCatalog)

	// Test Create with tenant context
	tenantCtx := lib.WithTenantID(ctx, "tenant1")
	doc := map[string]interface{}{
		"id":   "test123",
		"name": "Test Document",
	}

	id, err := wrapper.Create(tenantCtx, "test_collection", doc)
	assert.NoError(t, err)
	assert.NotEmpty(t, id)

	// Verify document was created in tenant database
	tenantDB, _ := manager.GetTenantDatabase("tenant1")
	var result map[string]interface{}
	err = tenantDB.Read(tenantCtx, "test_collection", "test123", &result)
	assert.NoError(t, err)
	assert.Equal(t, "Test Document", result["name"])
}

// Test MultiTenantMongoDB - Read
func TestMultiTenantMongoDB_Read(t *testing.T) {
	ctx := context.Background()
	defer cleanupMultiTenantManager(ctx)
	manager := GetMultiTenantDBManager()

	// Setup tenant database
	uri := getTestMongoURI()
	tenantConfig := MongoConfig{
		URI:      uri,
		Database: testTenantDBName,
		Timeout:  time.Second * 10,
	}
	err := manager.InitializeTenantDatabase(ctx, "tenant1", tenantConfig)
	require.NoError(t, err)

	// Set module to use tenant database
	manager.SetTenantModuleLevels("tenant1", map[lib.Module]lib.DatabaseLevel{
		ModuleCatalog: lib.DatabaseLevelTenant,
	})

	// Create document directly in tenant database
	tenantDB, _ := manager.GetTenantDatabase("tenant1")
	doc := map[string]interface{}{
		"id":   "test123",
		"name": "Test Document",
	}
	_, err = tenantDB.Create(ctx, "test_collection", doc)
	require.NoError(t, err)

	// Test Read with wrapper
	wrapper := NewMultiTenantMongoDB(ModuleCatalog)
	tenantCtx := lib.WithTenantID(ctx, "tenant1")

	var result map[string]interface{}
	err = wrapper.Read(tenantCtx, "test_collection", "test123", &result)
	assert.NoError(t, err)
	assert.Equal(t, "Test Document", result["name"])
}

// Test MultiTenantMongoDB - Update
func TestMultiTenantMongoDB_Update(t *testing.T) {
	ctx := context.Background()
	defer cleanupMultiTenantManager(ctx)
	manager := GetMultiTenantDBManager()

	// Setup tenant database
	uri := getTestMongoURI()
	tenantConfig := MongoConfig{
		URI:      uri,
		Database: testTenantDBName,
		Timeout:  time.Second * 10,
	}
	err := manager.InitializeTenantDatabase(ctx, "tenant1", tenantConfig)
	require.NoError(t, err)

	// Set module to use tenant database
	manager.SetTenantModuleLevels("tenant1", map[lib.Module]lib.DatabaseLevel{
		ModuleCatalog: lib.DatabaseLevelTenant,
	})

	// Create document using wrapper to get MongoDB ObjectID
	wrapper := NewMultiTenantMongoDB(ModuleCatalog)
	tenantCtx := lib.WithTenantID(ctx, "tenant1")

	doc := map[string]interface{}{
		"id":   "test_update_123",
		"name": "Original Name",
	}
	mongoID, err := wrapper.Create(tenantCtx, "test_collection_update", doc)
	require.NoError(t, err)
	require.NotEmpty(t, mongoID)

	// Test Update with wrapper using MongoDB ObjectID
	update := map[string]interface{}{
		"name": "Updated Name",
	}
	err = wrapper.Update(tenantCtx, "test_collection_update", mongoID, update)
	assert.NoError(t, err)

	// Verify update using Read (by user-defined id)
	tenantDB, _ := manager.GetTenantDatabase("tenant1")
	var result map[string]interface{}
	err = tenantDB.Read(ctx, "test_collection_update", "test_update_123", &result)
	assert.NoError(t, err)
	assert.Equal(t, "Updated Name", result["name"])
}

// Test MultiTenantMongoDB - Delete
func TestMultiTenantMongoDB_Delete(t *testing.T) {
	ctx := context.Background()
	defer cleanupMultiTenantManager(ctx)
	manager := GetMultiTenantDBManager()

	// Setup tenant database
	uri := getTestMongoURI()
	tenantConfig := MongoConfig{
		URI:      uri,
		Database: testTenantDBName,
		Timeout:  time.Second * 10,
	}
	err := manager.InitializeTenantDatabase(ctx, "tenant1", tenantConfig)
	require.NoError(t, err)

	// Set module to use tenant database
	manager.SetTenantModuleLevels("tenant1", map[lib.Module]lib.DatabaseLevel{
		ModuleCatalog: lib.DatabaseLevelTenant,
	})

	// Create document using wrapper to get MongoDB ObjectID
	wrapper := NewMultiTenantMongoDB(ModuleCatalog)
	tenantCtx := lib.WithTenantID(ctx, "tenant1")

	doc := map[string]interface{}{
		"id":   "test_delete_123",
		"name": "Test Document",
	}
	mongoID, err := wrapper.Create(tenantCtx, "test_collection_delete", doc)
	require.NoError(t, err)
	require.NotEmpty(t, mongoID)

	// Test Delete with wrapper using MongoDB ObjectID
	err = wrapper.Delete(tenantCtx, "test_collection_delete", mongoID)
	assert.NoError(t, err)

	// Verify deletion using Read (by user-defined id)
	tenantDB, _ := manager.GetTenantDatabase("tenant1")
	var result map[string]interface{}
	err = tenantDB.Read(ctx, "test_collection_delete", "test_delete_123", &result)
	assert.Error(t, err) // Should error because document doesn't exist
}

// Test MultiTenantMongoDB - IncrementAndGet (for ID generation)
func TestMultiTenantMongoDB_IncrementAndGet(t *testing.T) {
	ctx := context.Background()
	defer cleanupMultiTenantManager(ctx)
	manager := GetMultiTenantDBManager()

	// Setup tenant database
	uri := getTestMongoURI()
	tenantConfig := MongoConfig{
		URI:      uri,
		Database: testTenantDBName,
		Timeout:  time.Second * 10,
	}
	err := manager.InitializeTenantDatabase(ctx, "tenant1", tenantConfig)
	require.NoError(t, err)

	// Set module to use tenant database
	manager.SetTenantModuleLevels("tenant1", map[lib.Module]lib.DatabaseLevel{
		ModuleCatalog: lib.DatabaseLevelTenant,
	})

	// Test IncrementAndGet with wrapper
	wrapper := NewMultiTenantMongoDB(ModuleCatalog)
	tenantCtx := lib.WithTenantID(ctx, "tenant1")

	// Use unique counter key
	counterKey := fmt.Sprintf("test_counter_%d", time.Now().UnixNano())

	// First increment
	val1, err := wrapper.IncrementAndGet(tenantCtx, "counters", counterKey)
	assert.NoError(t, err)
	assert.Equal(t, int64(1), val1)

	// Second increment
	val2, err := wrapper.IncrementAndGet(tenantCtx, "counters", counterKey)
	assert.NoError(t, err)
	assert.Equal(t, int64(2), val2)

	// Verify counter is in tenant database
	// IncrementAndGet stores with _id as the key, so we need to read using _id
	tenantDB, _ := manager.GetTenantDatabase("tenant1")
	// Use List to find the counter document
	var results []struct {
		ID  string `bson:"_id"`
		Seq int64  `bson:"seq"`
	}
	filter := map[string]interface{}{"_id": counterKey}
	err = tenantDB.List(tenantCtx, "counters", filter, &results)
	assert.NoError(t, err)
	if assert.Len(t, results, 1, "Should have exactly one counter document") {
		assert.Equal(t, counterKey, results[0].ID)
		assert.Equal(t, int64(2), results[0].Seq)
	}
}

func TestMultiTenantMongoDB_EnsureUniqueIndex(t *testing.T) {
	ctx := context.Background()
	defer cleanupMultiTenantManager(ctx)
	manager := GetMultiTenantDBManager()

	uri := getTestMongoURI()
	tenantConfig := MongoConfig{
		URI:      uri,
		Database: testTenantDBName,
		Timeout:  time.Second * 10,
	}
	err := manager.InitializeTenantDatabase(ctx, "tenant1", tenantConfig)
	require.NoError(t, err)

	manager.SetTenantModuleLevels("tenant1", map[lib.Module]lib.DatabaseLevel{
		ModuleCatalog: lib.DatabaseLevelTenant,
	})

	wrapper := NewMultiTenantMongoDB(ModuleCatalog)
	tenantCtx := lib.WithTenantID(ctx, "tenant1")

	err = wrapper.EnsureUniqueIndex(tenantCtx, "unique_index_test", "subscription_id", "step_id", "event")
	assert.NoError(t, err)

	type LedgerLikeDocument struct {
		SubscriptionID string `bson:"subscription_id"`
		StepID         string `bson:"step_id"`
		Event          string `bson:"event"`
	}
	doc := &LedgerLikeDocument{SubscriptionID: "sub-1", StepID: "step-1", Event: "payment_overdue_alert"}
	_, err = wrapper.Create(tenantCtx, "unique_index_test", doc)
	assert.NoError(t, err)

	_, err = wrapper.Create(tenantCtx, "unique_index_test", doc)
	assert.Error(t, err)
	assert.Equal(t, DUPLICATE_KEY_ERROR, err.Error())
}

// Test MultiTenantMongoDB - Routing to org database
func TestMultiTenantMongoDB_RoutingToOrgDatabase(t *testing.T) {
	ctx := context.Background()
	defer cleanupMultiTenantManager(ctx)
	manager := GetMultiTenantDBManager()

	// Setup default database
	defaultDB := setupTestDBWithName(testDefaultDBName)
	// Note: cleanupMultiTenantManager will handle closing connections
	manager.SetDefaultDatabase(defaultDB)

	// Setup tenant database
	uri := getTestMongoURI()
	tenantConfig := MongoConfig{
		URI:      uri,
		Database: testTenantDBName,
		Timeout:  time.Second * 10,
	}
	err := manager.InitializeTenantDatabase(ctx, "tenant1", tenantConfig)
	require.NoError(t, err)

	// Set module to use org database
	manager.SetTenantModuleLevels("tenant1", map[lib.Module]lib.DatabaseLevel{
		ModuleInventory: lib.DatabaseLevelOrg,
	})

	// Create wrapper for inventory module
	wrapper := NewMultiTenantMongoDB(ModuleInventory)
	tenantCtx := lib.WithTenantID(ctx, "tenant1")

	// Create document - should go to org database
	docID := fmt.Sprintf("test_routing_%d", time.Now().UnixNano())
	doc := map[string]interface{}{
		"id":   docID,
		"name": "Org Document",
	}
	id, err := wrapper.Create(tenantCtx, "test_collection_routing", doc)
	assert.NoError(t, err)
	assert.NotEmpty(t, id)

	// Verify document is in org database, not tenant database
	var result map[string]interface{}
	err = defaultDB.Read(ctx, "test_collection_routing", docID, &result)
	assert.NoError(t, err)
	assert.Equal(t, "Org Document", result["name"])

	// Verify document is NOT in tenant database
	// Use List to check if document exists in tenant DB
	tenantDB, _ := manager.GetTenantDatabase("tenant1")
	var tenantResults []map[string]interface{}
	tenantFilter := map[string]interface{}{"id": docID}
	err = tenantDB.List(ctx, "test_collection_routing", tenantFilter, &tenantResults)
	assert.NoError(t, err)
	assert.Len(t, tenantResults, 0) // Should be empty - document is in org DB, not tenant DB
}

// Test MultiTenantMongoDB - Close (should be no-op)
func TestMultiTenantMongoDB_Close(t *testing.T) {
	wrapper := NewMultiTenantMongoDB(ModuleCatalog)
	ctx := context.Background()

	// Close should be a no-op for multi-tenant wrapper
	err := wrapper.Close(ctx)
	assert.NoError(t, err)
}
