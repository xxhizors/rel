package repository

import (
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo/options"

	"rel/knowledge/domain"
	"rel/pkg/lib"
	"rel/pkg/mongo"
)

//go:generate go run github.com/petergtz/pegomock/v4/pegomock generate --output=mock_base_relation_repository.go --package=repository --self_package=rel/knowledge/repository BaseRelationRepository

// BaseRelationRepository stores relations between cards or decks.
type BaseRelationRepository interface {
	// Save creates or overwrites a relation by id.
	Save(ctx lib.CustomContext, rel domain.Relation) lib.CustomError
	// Get returns NotFound if the relation does not exist.
	Get(ctx lib.CustomContext, id string) (*domain.Relation, lib.CustomError)
	// Delete returns NotFound if the relation does not exist.
	Delete(ctx lib.CustomContext, id string) lib.CustomError
	// ListByIDs returns the relations that exist among ids, ordered by id.
	ListByIDs(ctx lib.CustomContext, ids []string) ([]*domain.Relation, lib.CustomError)
	// ListFrom returns every relation starting at any of nodes, ordered by id.
	ListFrom(ctx lib.CustomContext, nodes []domain.NodeRef) ([]*domain.Relation, lib.CustomError)
	// ListByTypes returns every relation of the given types, ordered by id.
	ListByTypes(ctx lib.CustomContext, types []domain.RelationType) ([]*domain.Relation, lib.CustomError)
}

type MongoRelationRepository struct {
	db mongo.BaseMongoDB
}

func NewMongoRelationRepository(db mongo.BaseMongoDB) *MongoRelationRepository {
	return &MongoRelationRepository{db: db}
}

func (r *MongoRelationRepository) Save(ctx lib.CustomContext, rel domain.Relation) lib.CustomError {
	err := r.db.Upsert(ctx.Ctx, CollectionRelations, rel.ID, rel)
	return mapErr(ctx, err, "relation "+rel.ID)
}

func (r *MongoRelationRepository) Get(ctx lib.CustomContext, id string) (*domain.Relation, lib.CustomError) {
	var rel domain.Relation
	if err := r.db.Read(ctx.Ctx, CollectionRelations, id, &rel); err != nil {
		return nil, mapErr(ctx, err, "relation "+id)
	}
	return &rel, lib.EmptyCustomError()
}

func (r *MongoRelationRepository) Delete(ctx lib.CustomContext, id string) lib.CustomError {
	return mapErr(ctx, r.db.DeleteByID(ctx.Ctx, CollectionRelations, id), "relation "+id)
}

func (r *MongoRelationRepository) ListByIDs(ctx lib.CustomContext, ids []string) ([]*domain.Relation, lib.CustomError) {
	if len(ids) == 0 {
		return []*domain.Relation{}, lib.EmptyCustomError()
	}
	return r.list(ctx, bson.M{"id": bson.M{"$in": ids}})
}

func (r *MongoRelationRepository) ListFrom(ctx lib.CustomContext, nodes []domain.NodeRef) ([]*domain.Relation, lib.CustomError) {
	if len(nodes) == 0 {
		return []*domain.Relation{}, lib.EmptyCustomError()
	}
	or := make(bson.A, len(nodes))
	for i, n := range nodes {
		or[i] = bson.M{"from.kind": n.Kind, "from.id": n.ID}
	}
	return r.list(ctx, bson.M{"$or": or})
}

func (r *MongoRelationRepository) ListByTypes(ctx lib.CustomContext, types []domain.RelationType) ([]*domain.Relation, lib.CustomError) {
	if len(types) == 0 {
		return []*domain.Relation{}, lib.EmptyCustomError()
	}
	return r.list(ctx, bson.M{"type": bson.M{"$in": types}})
}

func (r *MongoRelationRepository) list(ctx lib.CustomContext, filter bson.M) ([]*domain.Relation, lib.CustomError) {
	var rels []domain.Relation
	opts := options.Find().SetSort(bson.D{{Key: "id", Value: 1}})
	if err := r.db.List(ctx.Ctx, CollectionRelations, filter, &rels, opts); err != nil {
		return nil, mapErr(ctx, err, "relations")
	}
	out := make([]*domain.Relation, len(rels))
	for i := range rels {
		out[i] = &rels[i]
	}
	return out, lib.EmptyCustomError()
}
