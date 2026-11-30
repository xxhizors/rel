package postgres

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPostgresConfig_DSN(t *testing.T) {
	t.Parallel()

	cfg := PostgresConfig{
		Host:     "localhost",
		Port:     "5432",
		Name:     "testdb",
		User:     "user",
		Password: "secret",
		SSL:      false,
	}

	dsn := cfg.DSN()
	assert.Contains(t, dsn, "host=localhost")
	assert.Contains(t, dsn, "user=user")
	assert.Contains(t, dsn, "password=secret")
	assert.Contains(t, dsn, "dbname=testdb")
	assert.Contains(t, dsn, "port=5432")
	assert.Contains(t, dsn, "sslmode=disable")
	assert.Contains(t, dsn, "TimeZone=UTC")
}

func TestPostgresConfig_DSN_EscapesSpecialCharacters(t *testing.T) {
	t.Parallel()

	cfg := PostgresConfig{
		Host:     "db host",
		Port:     "5432",
		Name:     "my db",
		User:     "user name",
		Password: `p@ss'word\here`,
		SSL:      false,
	}

	dsn := cfg.DSN()
	assert.Contains(t, dsn, `host='db host'`)
	assert.Contains(t, dsn, `user='user name'`)
	assert.Contains(t, dsn, `password='p@ss\'word\\here'`)
	assert.Contains(t, dsn, `dbname='my db'`)
}

func TestQuoteLibpqValue(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "simple", quoteLibpqValue("simple"))
	assert.Equal(t, "''", quoteLibpqValue(""))
	assert.Equal(t, `'has space'`, quoteLibpqValue("has space"))
	assert.Equal(t, `'o\'reilly'`, quoteLibpqValue("o'reilly"))
	assert.Equal(t, `'a\\b'`, quoteLibpqValue(`a\b`))
	assert.Equal(t, `'a=b'`, quoteLibpqValue("a=b"))
}

func TestPostgresConfig_DSN_SSL(t *testing.T) {
	t.Parallel()

	cfg := PostgresConfig{
		Host: "db.example.com",
		Name: "prod",
		User: "admin",
		SSL:  true,
	}

	dsn := cfg.DSN()
	assert.Contains(t, dsn, "sslmode=require")
	assert.Contains(t, dsn, "port=5432") // default port
}

func TestPostgresConfig_DSN_DefaultPort(t *testing.T) {
	t.Parallel()

	cfg := PostgresConfig{
		Host: "localhost",
		Name: "db",
		User: "u",
	}
	assert.True(t, strings.Contains(cfg.DSN(), "port=5432"))
}

func TestInitialisePostgresDB_Validation(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	_, err := InitialisePostgresDB(ctx, PostgresConfig{})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "host is required")

	_, err = InitialisePostgresDB(ctx, PostgresConfig{Host: "localhost"})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "database name is required")

	_, err = InitialisePostgresDB(ctx, PostgresConfig{Host: "localhost", Name: "db"})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "user is required")
}

func TestListWithPagination_InvalidPages(t *testing.T) {
	t.Parallel()

	db := &PostgresDB{timeout: time.Second}
	ctx := context.Background()

	_, _, err := db.ListWithPagination(ctx, nil, nil, 0, 10)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "page number")

	_, _, err = db.ListWithPagination(ctx, nil, nil, 1, 0)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "page size")
}
