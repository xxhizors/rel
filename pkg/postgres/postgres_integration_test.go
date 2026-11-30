//go:build slow

package postgres

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/xxhizors/rel/pkg/lib"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/wait"
	"gorm.io/gorm"
)

type TestUser struct {
	ID        uint   `gorm:"primaryKey"`
	Name      string `gorm:"size:100;not null"`
	Email     string `gorm:"size:150;uniqueIndex"`
	Age       int
	CreatedAt time.Time
	UpdatedAt time.Time
}

func setupPostgresContainer(t *testing.T) (*PostgresDB, func()) {
	t.Helper()
	ctx := context.Background()

	req := testcontainers.ContainerRequest{
		Image:        "postgres:16-alpine",
		ExposedPorts: []string{"5432/tcp"},
		Env: map[string]string{
			"POSTGRES_USER":     "test",
			"POSTGRES_PASSWORD": "test",
			"POSTGRES_DB":       "testdb",
		},
		WaitingFor: wait.ForListeningPort("5432/tcp").WithStartupTimeout(60 * time.Second),
	}

	container, err := testcontainers.GenericContainer(ctx, testcontainers.GenericContainerRequest{
		ContainerRequest: req,
		Started:          true,
	})
	require.NoError(t, err)

	host, err := container.Host(ctx)
	require.NoError(t, err)
	port, err := container.MappedPort(ctx, "5432")
	require.NoError(t, err)

	config := PostgresConfig{
		Host:     host,
		Port:     port.Port(),
		Name:     "testdb",
		User:     "test",
		Password: "test",
		Logging:  false,
		SSL:      false,
		Timeout:  time.Second * 10,
	}

	// Retry briefly while Postgres finishes accepting connections
	var db *PostgresDB
	for i := 0; i < 10; i++ {
		db, err = InitialisePostgresDB(ctx, config)
		if err == nil {
			break
		}
		time.Sleep(500 * time.Millisecond)
	}
	require.NoError(t, err)

	err = db.AutoMigrate(ctx, &TestUser{})
	require.NoError(t, err)

	cleanup := func() {
		_ = db.Close()
		_ = container.Terminate(ctx)
	}
	return db, cleanup
}

func TestPostgresDB_CRUD(t *testing.T) {
	db, cleanup := setupPostgresContainer(t)
	defer cleanup()
	ctx := context.Background()

	user := &TestUser{Name: "Alice", Email: "alice@example.com", Age: 30}
	err := db.Create(ctx, user)
	require.NoError(t, err)
	assert.NotZero(t, user.ID)

	var found TestUser
	err = db.FindByID(ctx, &found, user.ID)
	require.NoError(t, err)
	assert.Equal(t, "Alice", found.Name)

	err = db.FindOne(ctx, &found, "email = ?", "alice@example.com")
	require.NoError(t, err)
	assert.Equal(t, user.ID, found.ID)

	found.Age = 31
	err = db.Update(ctx, &found)
	require.NoError(t, err)

	var updated TestUser
	err = db.FindByID(ctx, &updated, user.ID)
	require.NoError(t, err)
	assert.Equal(t, 31, updated.Age)

	err = db.Updates(ctx, &TestUser{}, map[string]interface{}{"name": "Alicia"}, "id = ?", user.ID)
	require.NoError(t, err)

	var users []TestUser
	err = db.Find(ctx, &users)
	require.NoError(t, err)
	assert.Len(t, users, 1)
	assert.Equal(t, "Alicia", users[0].Name)

	err = db.Delete(ctx, &TestUser{}, user.ID)
	require.NoError(t, err)

	err = db.FindByID(ctx, &found, user.ID)
	assert.ErrorIs(t, err, ErrRecordNotFound)
}

func TestPostgresDB_CreateManyAndPagination(t *testing.T) {
	db, cleanup := setupPostgresContainer(t)
	defer cleanup()
	ctx := context.Background()

	users := make([]TestUser, 0, 15)
	for i := 0; i < 15; i++ {
		users = append(users, TestUser{
			Name:  fmt.Sprintf("User%d", i),
			Email: fmt.Sprintf("user%d@example.com", i),
			Age:   20 + i,
		})
	}
	err := db.CreateMany(ctx, &users)
	require.NoError(t, err)

	var page []TestUser
	total, totalPages, err := db.ListWithPagination(ctx, &TestUser{}, &page, 1, 5)
	require.NoError(t, err)
	assert.Equal(t, int64(15), total)
	assert.Equal(t, int64(3), totalPages)
	assert.Len(t, page, 5)

	total, totalPages, err = db.ListWithPagination(ctx, &TestUser{}, &page, 2, 5, "age >= ?", 25)
	require.NoError(t, err)
	assert.True(t, total >= 5)
	assert.True(t, totalPages >= 1)
}

func TestPostgresDB_Transaction(t *testing.T) {
	db, cleanup := setupPostgresContainer(t)
	defer cleanup()
	ctx := context.Background()

	err := db.PerformTransaction(ctx, func(tx *gorm.DB) error {
		return tx.Create(&TestUser{Name: "Bob", Email: "bob@example.com", Age: 25}).Error
	})
	require.NoError(t, err)

	var found TestUser
	err = db.FindOne(ctx, &found, "email = ?", "bob@example.com")
	require.NoError(t, err)

	err = db.PerformTransaction(ctx, func(tx *gorm.DB) error {
		if err := tx.Create(&TestUser{Name: "Carol", Email: "carol@example.com", Age: 28}).Error; err != nil {
			return err
		}
		return fmt.Errorf("force rollback")
	})
	require.Error(t, err)

	err = db.FindOne(ctx, &found, "email = ?", "carol@example.com")
	assert.ErrorIs(t, err, ErrRecordNotFound)
}

func TestPostgresDB_RawAndExec(t *testing.T) {
	db, cleanup := setupPostgresContainer(t)
	defer cleanup()
	ctx := context.Background()

	err := db.Create(ctx, &TestUser{Name: "Dave", Email: "dave@example.com", Age: 40})
	require.NoError(t, err)

	var count int64
	err = db.Raw(ctx, &count, "SELECT COUNT(*) FROM test_users WHERE name = ?", "Dave")
	require.NoError(t, err)
	assert.Equal(t, int64(1), count)

	err = db.Exec(ctx, "UPDATE test_users SET age = ? WHERE email = ?", 41, "dave@example.com")
	require.NoError(t, err)

	var user TestUser
	err = db.FindOne(ctx, &user, "email = ?", "dave@example.com")
	require.NoError(t, err)
	assert.Equal(t, 41, user.Age)
}

func TestPostgresDB_PingAndClose(t *testing.T) {
	db, cleanup := setupPostgresContainer(t)
	defer cleanup()
	ctx := context.Background()

	err := db.Ping(ctx)
	require.NoError(t, err)

	gormDB, err := db.GetDB(ctx)
	require.NoError(t, err)
	assert.NotNil(t, gormDB)
}

func TestMultiTenantPostgresDB_Routing(t *testing.T) {
	defaultDB, cleanupDefault := setupPostgresContainer(t)
	defer cleanupDefault()

	tenantDB, cleanupTenant := setupPostgresContainer(t)
	defer cleanupTenant()

	ctx := context.Background()
	const module lib.Module = "catalog"
	const tenantID = "tenant-a"

	manager := GetMultiTenantDBManager()
	manager.SetDefaultDatabase(defaultDB)
	manager.SetTenantModuleLevels(tenantID, map[lib.Module]lib.DatabaseLevel{
		module: lib.DatabaseLevelTenant,
	})

	// Manually register tenant DB (bypass InitializeTenantDatabase which would open a new connection)
	manager.mu.Lock()
	manager.tenantDatabases[tenantID] = tenantDB
	manager.mu.Unlock()

	mt := NewMultiTenantPostgresDB(module)
	tenantCtx := lib.WithTenantID(ctx, tenantID)

	err := mt.Create(tenantCtx, &TestUser{Name: "TenantUser", Email: "tenant@example.com", Age: 22})
	require.NoError(t, err)

	var fromTenant TestUser
	err = tenantDB.FindOne(ctx, &fromTenant, "email = ?", "tenant@example.com")
	require.NoError(t, err)

	var fromDefault TestUser
	err = defaultDB.FindOne(ctx, &fromDefault, "email = ?", "tenant@example.com")
	assert.ErrorIs(t, err, ErrRecordNotFound)

	// Org-level routing
	manager.SetTenantModuleLevels(tenantID, map[lib.Module]lib.DatabaseLevel{
		module: lib.DatabaseLevelOrg,
	})
	err = mt.Create(tenantCtx, &TestUser{Name: "OrgUser", Email: "org@example.com", Age: 33})
	require.NoError(t, err)

	err = defaultDB.FindOne(ctx, &fromDefault, "email = ?", "org@example.com")
	require.NoError(t, err)
}
