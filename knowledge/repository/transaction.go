package repository

import (
	"context"
	"errors"

	"rel/pkg/lib"
	"rel/pkg/mongo"
)

//go:generate go run github.com/petergtz/pegomock/v4/pegomock generate --output=mock_base_transaction_manager.go --package=repository --self_package=rel/knowledge/repository BaseTransactionManager

// BaseTransactionManager runs several repository writes as one all-or-nothing
// unit. Repositories called with the ctx passed to fn take part in the
// transaction.
type BaseTransactionManager interface {
	WithTransaction(ctx lib.CustomContext, fn func(ctx lib.CustomContext) lib.CustomError) lib.CustomError
}

type MongoTransactionManager struct {
	db mongo.BaseMongoDB
}

func NewMongoTransactionManager(db mongo.BaseMongoDB) *MongoTransactionManager {
	return &MongoTransactionManager{db: db}
}

// errAborted marks a transaction rolled back because fn returned a
// CustomError; that error is returned to the caller unchanged.
var errAborted = errors.New("transaction aborted")

func (m *MongoTransactionManager) WithTransaction(ctx lib.CustomContext, fn func(ctx lib.CustomContext) lib.CustomError) lib.CustomError {
	var fnErr lib.CustomError
	_, err := m.db.PerformTransaction(ctx.Ctx, func(txCtx context.Context) (string, error) {
		fnErr = fn(lib.CustomContext{Ctx: txCtx})
		if fnErr.IsNotEmpty() {
			return "", errAborted
		}
		return "", nil
	})
	if fnErr.IsNotEmpty() {
		return fnErr
	}
	if err != nil {
		return lib.NewCustomError(ctx, ErrCodeMongoError, err)
	}
	return lib.EmptyCustomError()
}
