package postgres

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/xxhizors/rel/pkg/lib"
	"github.com/xxhizors/rel/pkg/log"
	"gorm.io/gorm"
)

// MultiTenantDBManager manages multiple PostgreSQL connections for multi-tenancy.
type MultiTenantDBManager struct {
	mu                 sync.RWMutex
	tenantDatabases    map[string]*PostgresDB
	tenantModuleLevels map[string]map[lib.Module]lib.DatabaseLevel
	defaultDatabase    *PostgresDB
	ConnectionTimeout  time.Duration
}

var multiTenantManager *MultiTenantDBManager
var multiTenantManagerOnce sync.Once

var _ BasePostgresDB = (*MultiTenantPostgresDB)(nil)

// GetMultiTenantDBManager returns the singleton multi-tenant database manager.
func GetMultiTenantDBManager() *MultiTenantDBManager {
	multiTenantManagerOnce.Do(func() {
		multiTenantManager = &MultiTenantDBManager{
			tenantDatabases:    make(map[string]*PostgresDB),
			tenantModuleLevels: make(map[string]map[lib.Module]lib.DatabaseLevel),
			ConnectionTimeout:  time.Second * 10,
		}
	})
	return multiTenantManager
}

// InitializeTenantDatabase initializes a database connection for a tenant.
func (m *MultiTenantDBManager) InitializeTenantDatabase(ctx context.Context, tenantId string, config PostgresConfig) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if _, exists := m.tenantDatabases[tenantId]; exists {
		log.InfoWithContext(ctx, fmt.Sprintf("Tenant postgres database %s already initialized", tenantId))
		return nil
	}

	if config.Timeout == 0 {
		config.Timeout = m.ConnectionTimeout
	}

	db, err := InitialisePostgresDB(ctx, config)
	if err != nil {
		return fmt.Errorf("failed to connect to PostgreSQL for tenant %s: %w", tenantId, err)
	}

	m.tenantDatabases[tenantId] = db
	log.InfoWithContext(ctx, fmt.Sprintf("Tenant postgres database %s initialized successfully", tenantId))
	return nil
}

// SetDefaultDatabase sets the default database (for org-level data).
func (m *MultiTenantDBManager) SetDefaultDatabase(db *PostgresDB) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.defaultDatabase = db
}

// SetTenantModuleLevels caches a tenant's module database level configuration.
func (m *MultiTenantDBManager) SetTenantModuleLevels(tenantId string, moduleLevels map[lib.Module]lib.DatabaseLevel) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.tenantModuleLevels[tenantId] = moduleLevels
}

// GetDefaultDatabase returns the default database.
func (m *MultiTenantDBManager) GetDefaultDatabase() *PostgresDB {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.defaultDatabase
}

// GetDatabaseForModule returns the appropriate database for a module based on context and tenant config.
// Default behavior: if module level is not explicitly defined, defaults to tenant database.
func (m *MultiTenantDBManager) GetDatabaseForModule(ctx context.Context, module lib.Module) (*PostgresDB, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	tenantId, hasTenant := lib.GetTenantID(ctx)
	if !hasTenant {
		return nil, fmt.Errorf("tenant ID not found in context")
	}

	moduleLevels, hasConfig := m.tenantModuleLevels[tenantId]
	if hasConfig {
		if databaseLevel, exists := moduleLevels[module]; exists {
			switch databaseLevel {
			case lib.DatabaseLevelOrg:
				if m.defaultDatabase != nil {
					return m.defaultDatabase, nil
				}
				return nil, fmt.Errorf("default database not initialized")
			case lib.DatabaseLevelTenant:
				if db, exists := m.tenantDatabases[tenantId]; exists {
					return db, nil
				}
				return nil, fmt.Errorf("tenant database not found for tenant %s", tenantId)
			default:
				return nil, fmt.Errorf("invalid database level: %s", databaseLevel)
			}
		}
	}

	if db, exists := m.tenantDatabases[tenantId]; exists {
		return db, nil
	}
	return nil, fmt.Errorf("tenant database not found for tenant %s. Each tenant must have a dedicated database configured", tenantId)
}

// GetTenantDatabase returns the tenant database.
func (m *MultiTenantDBManager) GetTenantDatabase(tenantId string) (*PostgresDB, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	if db, exists := m.tenantDatabases[tenantId]; exists {
		return db, nil
	}
	return nil, fmt.Errorf("tenant database not found for tenant %s", tenantId)
}

// TenantExists checks if a tenant ID exists in the system.
func (m *MultiTenantDBManager) TenantExists(tenantId string) bool {
	m.mu.RLock()
	defer m.mu.RUnlock()
	_, exists := m.tenantModuleLevels[tenantId]
	return exists
}

// CloseAll closes all database connections.
func (m *MultiTenantDBManager) CloseAll(_ context.Context) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	var errs []error

	for tenantId, db := range m.tenantDatabases {
		if err := db.Close(); err != nil {
			errs = append(errs, fmt.Errorf("error closing tenant database %s: %w", tenantId, err))
		}
	}

	if m.defaultDatabase != nil {
		if err := m.defaultDatabase.Close(); err != nil {
			errs = append(errs, fmt.Errorf("error closing default database: %w", err))
		}
	}

	if len(errs) > 0 {
		return fmt.Errorf("errors closing databases: %v", errs)
	}

	return nil
}

// MultiTenantPostgresDB is a wrapper around PostgresDB that routes to the appropriate
// database based on tenant context. It implements BasePostgresDB.
type MultiTenantPostgresDB struct {
	module lib.Module
}

// NewMultiTenantPostgresDB creates a new multi-tenant PostgreSQL wrapper for a specific module.
func NewMultiTenantPostgresDB(module lib.Module) BasePostgresDB {
	return &MultiTenantPostgresDB{
		module: module,
	}
}

func (m *MultiTenantPostgresDB) getDB(ctx context.Context) (*PostgresDB, error) {
	manager := GetMultiTenantDBManager()
	return manager.GetDatabaseForModule(ctx, m.module)
}

func (m *MultiTenantPostgresDB) GetDB(ctx context.Context) (*gorm.DB, error) {
	db, err := m.getDB(ctx)
	if err != nil {
		return nil, err
	}
	return db.WithContext(ctx), nil
}

func (m *MultiTenantPostgresDB) PerformTransaction(ctx context.Context, callback func(tx *gorm.DB) error) error {
	db, err := m.getDB(ctx)
	if err != nil {
		return err
	}
	return db.PerformTransaction(ctx, callback)
}

func (m *MultiTenantPostgresDB) Create(ctx context.Context, value interface{}) error {
	db, err := m.getDB(ctx)
	if err != nil {
		return err
	}
	return db.Create(ctx, value)
}

func (m *MultiTenantPostgresDB) CreateMany(ctx context.Context, values interface{}) error {
	db, err := m.getDB(ctx)
	if err != nil {
		return err
	}
	return db.CreateMany(ctx, values)
}

func (m *MultiTenantPostgresDB) FindByID(ctx context.Context, dest interface{}, id interface{}) error {
	db, err := m.getDB(ctx)
	if err != nil {
		return err
	}
	return db.FindByID(ctx, dest, id)
}

func (m *MultiTenantPostgresDB) FindOne(ctx context.Context, dest interface{}, conds ...interface{}) error {
	db, err := m.getDB(ctx)
	if err != nil {
		return err
	}
	return db.FindOne(ctx, dest, conds...)
}

func (m *MultiTenantPostgresDB) Find(ctx context.Context, dest interface{}, conds ...interface{}) error {
	db, err := m.getDB(ctx)
	if err != nil {
		return err
	}
	return db.Find(ctx, dest, conds...)
}

func (m *MultiTenantPostgresDB) Update(ctx context.Context, value interface{}) error {
	db, err := m.getDB(ctx)
	if err != nil {
		return err
	}
	return db.Update(ctx, value)
}

func (m *MultiTenantPostgresDB) Updates(ctx context.Context, model interface{}, updates interface{}, conds ...interface{}) error {
	db, err := m.getDB(ctx)
	if err != nil {
		return err
	}
	return db.Updates(ctx, model, updates, conds...)
}

func (m *MultiTenantPostgresDB) Delete(ctx context.Context, value interface{}, conds ...interface{}) error {
	db, err := m.getDB(ctx)
	if err != nil {
		return err
	}
	return db.Delete(ctx, value, conds...)
}

func (m *MultiTenantPostgresDB) ListWithPagination(ctx context.Context, model interface{}, dest interface{}, pageNumber, pageSize int, conds ...interface{}) (total int64, totalPages int64, err error) {
	db, err := m.getDB(ctx)
	if err != nil {
		return 0, 0, err
	}
	return db.ListWithPagination(ctx, model, dest, pageNumber, pageSize, conds...)
}

func (m *MultiTenantPostgresDB) AutoMigrate(ctx context.Context, dst ...interface{}) error {
	db, err := m.getDB(ctx)
	if err != nil {
		return err
	}
	return db.AutoMigrate(ctx, dst...)
}

func (m *MultiTenantPostgresDB) Exec(ctx context.Context, sql string, values ...interface{}) error {
	db, err := m.getDB(ctx)
	if err != nil {
		return err
	}
	return db.Exec(ctx, sql, values...)
}

func (m *MultiTenantPostgresDB) Raw(ctx context.Context, dest interface{}, sql string, values ...interface{}) error {
	db, err := m.getDB(ctx)
	if err != nil {
		return err
	}
	return db.Raw(ctx, dest, sql, values...)
}

// Close is a no-op for the multi-tenant wrapper; connections are owned by MultiTenantDBManager.
func (m *MultiTenantPostgresDB) Close() error {
	return nil
}

func (m *MultiTenantPostgresDB) Ping(ctx context.Context) error {
	db, err := m.getDB(ctx)
	if err != nil {
		return err
	}
	return db.Ping(ctx)
}
