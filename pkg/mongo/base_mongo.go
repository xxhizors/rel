package mongo

import (
	"context"

	"go.mongodb.org/mongo-driver/mongo/options"
)

type BaseMongoDB interface {
	PerformTransaction(ctx context.Context, callback func(ctx context.Context) (string, error)) (string, error)
	Create(ctx context.Context, collection string, document interface{}) (string, error)
	CreateMany(ctx context.Context, collection string, documents []interface{}) ([]string, error)
	ReadUsingMongoID(ctx context.Context, collection string, id string, result interface{}) error
	Read(ctx context.Context, collection string, id string, result interface{}) error
	Update(ctx context.Context, collection string, id string, update interface{}) error
	Upsert(ctx context.Context, collection string, id string, document interface{}) error
	Delete(ctx context.Context, collection string, id string) error
	DeleteByID(ctx context.Context, collection string, id string) error
	List(ctx context.Context, collection string, filter interface{}, results interface{}, opts ...*options.FindOptions) error
	ListWithPagination(ctx context.Context, collection string, filter interface{}, results interface{}, pageNumber, pageSize int64, groupByField string, opts ...*options.FindOptions) (total int64, totalPages int64, err error)
	IncrementAndGet(ctx context.Context, collection string, key string) (int64, error)
	Close(ctx context.Context) error
	Aggregate(ctx context.Context, collection string, pipeline []any) ([]map[string]any, error)
	EnsureUniqueIndex(ctx context.Context, collection string, fields ...string) error
}
