package repository

import (
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo/options"

	"rel/knowledge/domain"
	"rel/pkg/lib"
	"rel/pkg/mongo"
)

//go:generate go run github.com/petergtz/pegomock/v4/pegomock generate --output=mock_base_tag_repository.go --package=repository --self_package=rel/knowledge/repository BaseTagRepository

// BaseTagRepository stores the fixed tag list.
type BaseTagRepository interface {
	// Create returns AlreadyExists if the slug is taken.
	Create(ctx lib.CustomContext, tag *domain.Tag) lib.CustomError
	// Get returns NotFound if the tag does not exist.
	Get(ctx lib.CustomContext, slug string) (*domain.Tag, lib.CustomError)
	// List returns every tag, ordered by slug.
	List(ctx lib.CustomContext) ([]*domain.Tag, lib.CustomError)
}

// tagDoc stores the slug as the document id so the generic helpers can
// address a tag by slug.
type tagDoc struct {
	ID         string `bson:"id"`
	domain.Tag `bson:",inline"`
}

type MongoTagRepository struct {
	db mongo.BaseMongoDB
}

func NewMongoTagRepository(db mongo.BaseMongoDB) *MongoTagRepository {
	return &MongoTagRepository{db: db}
}

func (r *MongoTagRepository) Create(ctx lib.CustomContext, tag *domain.Tag) lib.CustomError {
	_, err := r.db.Create(ctx.Ctx, CollectionTags, tagDoc{ID: tag.Slug, Tag: *tag})
	return mapErr(ctx, err, "tag "+tag.Slug)
}

func (r *MongoTagRepository) Get(ctx lib.CustomContext, slug string) (*domain.Tag, lib.CustomError) {
	var doc tagDoc
	if err := r.db.Read(ctx.Ctx, CollectionTags, slug, &doc); err != nil {
		return nil, mapErr(ctx, err, "tag "+slug)
	}
	return &doc.Tag, lib.EmptyCustomError()
}

func (r *MongoTagRepository) List(ctx lib.CustomContext) ([]*domain.Tag, lib.CustomError) {
	var docs []tagDoc
	opts := options.Find().SetSort(bson.D{{Key: "slug", Value: 1}})
	if err := r.db.List(ctx.Ctx, CollectionTags, bson.M{}, &docs, opts); err != nil {
		return nil, mapErr(ctx, err, "tags")
	}
	out := make([]*domain.Tag, len(docs))
	for i := range docs {
		out[i] = &docs[i].Tag
	}
	return out, lib.EmptyCustomError()
}
