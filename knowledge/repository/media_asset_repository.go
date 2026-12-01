package repository

import (
	"go.mongodb.org/mongo-driver/bson"

	"rel/knowledge/domain"
	"rel/pkg/lib"
	"rel/pkg/mongo"
)

//go:generate go run github.com/petergtz/pegomock/v4/pegomock generate --output=mock_base_media_asset_repository.go --package=repository --self_package=rel/knowledge/repository BaseMediaAssetRepository

// BaseMediaAssetRepository stores media asset records. The files themselves
// live in object storage.
type BaseMediaAssetRepository interface {
	// Create returns AlreadyExists if the id is taken.
	Create(ctx lib.CustomContext, asset *domain.MediaAsset) lib.CustomError
	// Get returns NotFound if the asset does not exist.
	Get(ctx lib.CustomContext, id string) (*domain.MediaAsset, lib.CustomError)
	// GetMany returns the assets that exist among ids, keyed by id.
	GetMany(ctx lib.CustomContext, ids []string) (map[string]*domain.MediaAsset, lib.CustomError)
}

type MongoMediaAssetRepository struct {
	db mongo.BaseMongoDB
}

func NewMongoMediaAssetRepository(db mongo.BaseMongoDB) *MongoMediaAssetRepository {
	return &MongoMediaAssetRepository{db: db}
}

func (r *MongoMediaAssetRepository) Create(ctx lib.CustomContext, asset *domain.MediaAsset) lib.CustomError {
	_, err := r.db.Create(ctx.Ctx, CollectionMediaAssets, asset)
	return mapErr(ctx, err, "media asset "+asset.ID)
}

func (r *MongoMediaAssetRepository) Get(ctx lib.CustomContext, id string) (*domain.MediaAsset, lib.CustomError) {
	var asset domain.MediaAsset
	if err := r.db.Read(ctx.Ctx, CollectionMediaAssets, id, &asset); err != nil {
		return nil, mapErr(ctx, err, "media asset "+id)
	}
	return &asset, lib.EmptyCustomError()
}

func (r *MongoMediaAssetRepository) GetMany(ctx lib.CustomContext, ids []string) (map[string]*domain.MediaAsset, lib.CustomError) {
	out := make(map[string]*domain.MediaAsset, len(ids))
	if len(ids) == 0 {
		return out, lib.EmptyCustomError()
	}
	var assets []domain.MediaAsset
	if err := r.db.List(ctx.Ctx, CollectionMediaAssets, bson.M{"id": bson.M{"$in": ids}}, &assets); err != nil {
		return nil, mapErr(ctx, err, "media assets")
	}
	for i := range assets {
		out[assets[i].ID] = &assets[i]
	}
	return out, lib.EmptyCustomError()
}
