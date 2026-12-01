package repository

import (
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo/options"

	"rel/knowledge/domain"
	"rel/pkg/lib"
	"rel/pkg/mongo"
)

//go:generate go run github.com/petergtz/pegomock/v4/pegomock generate --output=mock_base_card_repository.go --package=repository --self_package=rel/knowledge/repository BaseCardRepository

// BaseCardRepository stores cards and their versions.
type BaseCardRepository interface {
	CreateCard(ctx lib.CustomContext, card *domain.Card) lib.CustomError
	// GetCard returns NotFound if the card does not exist.
	GetCard(ctx lib.CustomContext, cardID string) (*domain.Card, lib.CustomError)
	// SaveCardVersion creates or overwrites the version (cardId, version).
	SaveCardVersion(ctx lib.CustomContext, v *domain.CardVersion) lib.CustomError
	// GetCardVersion returns NotFound if the version does not exist.
	GetCardVersion(ctx lib.CustomContext, cardID string, version int) (*domain.CardVersion, lib.CustomError)
	// ListCardVersions returns every version of a card, oldest first.
	ListCardVersions(ctx lib.CustomContext, cardID string) ([]*domain.CardVersion, lib.CustomError)
	// GetCardVersions returns the versions for refs, in the order of refs.
	// Refs that do not exist are left out.
	GetCardVersions(ctx lib.CustomContext, refs []domain.CardRef) ([]*domain.CardVersion, lib.CustomError)
}

type cardVersionDoc struct {
	ID                 string `bson:"id"`
	domain.CardVersion `bson:",inline"`
}

type MongoCardRepository struct {
	db mongo.BaseMongoDB
}

func NewMongoCardRepository(db mongo.BaseMongoDB) *MongoCardRepository {
	return &MongoCardRepository{db: db}
}

func (r *MongoCardRepository) CreateCard(ctx lib.CustomContext, card *domain.Card) lib.CustomError {
	_, err := r.db.Create(ctx.Ctx, CollectionCards, card)
	return mapErr(ctx, err, "card "+card.ID)
}

func (r *MongoCardRepository) GetCard(ctx lib.CustomContext, cardID string) (*domain.Card, lib.CustomError) {
	var card domain.Card
	if err := r.db.Read(ctx.Ctx, CollectionCards, cardID, &card); err != nil {
		return nil, mapErr(ctx, err, "card "+cardID)
	}
	return &card, lib.EmptyCustomError()
}

func (r *MongoCardRepository) SaveCardVersion(ctx lib.CustomContext, v *domain.CardVersion) lib.CustomError {
	id := versionDocID(v.CardID, v.Version)
	err := r.db.Upsert(ctx.Ctx, CollectionCardVersions, id, cardVersionDoc{ID: id, CardVersion: *v})
	return mapErr(ctx, err, "card version "+id)
}

func (r *MongoCardRepository) GetCardVersion(ctx lib.CustomContext, cardID string, version int) (*domain.CardVersion, lib.CustomError) {
	id := versionDocID(cardID, version)
	var doc cardVersionDoc
	if err := r.db.Read(ctx.Ctx, CollectionCardVersions, id, &doc); err != nil {
		return nil, mapErr(ctx, err, "card version "+id)
	}
	return &doc.CardVersion, lib.EmptyCustomError()
}

func (r *MongoCardRepository) ListCardVersions(ctx lib.CustomContext, cardID string) ([]*domain.CardVersion, lib.CustomError) {
	var docs []cardVersionDoc
	opts := options.Find().SetSort(bson.D{{Key: "version", Value: 1}})
	if err := r.db.List(ctx.Ctx, CollectionCardVersions, bson.M{"cardId": cardID}, &docs, opts); err != nil {
		return nil, mapErr(ctx, err, "versions of card "+cardID)
	}
	out := make([]*domain.CardVersion, len(docs))
	for i := range docs {
		out[i] = &docs[i].CardVersion
	}
	return out, lib.EmptyCustomError()
}

func (r *MongoCardRepository) GetCardVersions(ctx lib.CustomContext, refs []domain.CardRef) ([]*domain.CardVersion, lib.CustomError) {
	if len(refs) == 0 {
		return []*domain.CardVersion{}, lib.EmptyCustomError()
	}
	ids := make([]string, len(refs))
	for i, ref := range refs {
		ids[i] = versionDocID(ref.CardID, ref.Version)
	}
	var docs []cardVersionDoc
	if err := r.db.List(ctx.Ctx, CollectionCardVersions, bson.M{"id": bson.M{"$in": ids}}, &docs); err != nil {
		return nil, mapErr(ctx, err, "card versions")
	}
	byID := make(map[string]*domain.CardVersion, len(docs))
	for i := range docs {
		byID[docs[i].ID] = &docs[i].CardVersion
	}
	out := make([]*domain.CardVersion, 0, len(refs))
	for _, id := range ids {
		if v, ok := byID[id]; ok {
			out = append(out, v)
		}
	}
	return out, lib.EmptyCustomError()
}
