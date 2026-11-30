package postgres

import (
	"context"

	"gorm.io/gorm"
)

// BasePostgresDB defines the interface for PostgreSQL operations.
type BasePostgresDB interface {
	GetDB(ctx context.Context) (*gorm.DB, error)
	PerformTransaction(ctx context.Context, callback func(tx *gorm.DB) error) error
	Create(ctx context.Context, value interface{}) error
	CreateMany(ctx context.Context, values interface{}) error
	FindByID(ctx context.Context, dest interface{}, id interface{}) error
	FindOne(ctx context.Context, dest interface{}, conds ...interface{}) error
	Find(ctx context.Context, dest interface{}, conds ...interface{}) error
	Update(ctx context.Context, value interface{}) error
	Updates(ctx context.Context, model interface{}, updates interface{}, conds ...interface{}) error
	Delete(ctx context.Context, value interface{}, conds ...interface{}) error
	ListWithPagination(ctx context.Context, model interface{}, dest interface{}, pageNumber, pageSize int, conds ...interface{}) (total int64, totalPages int64, err error)
	AutoMigrate(ctx context.Context, dst ...interface{}) error
	Exec(ctx context.Context, sql string, values ...interface{}) error
	Raw(ctx context.Context, dest interface{}, sql string, values ...interface{}) error
	Close() error
	Ping(ctx context.Context) error
}
