package repository

import (
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo/options"

	"rel/knowledge/domain"
	"rel/pkg/lib"
	"rel/pkg/mongo"
)

//go:generate go run github.com/petergtz/pegomock/v4/pegomock generate --output=mock_base_deck_repository.go --package=repository --self_package=rel/knowledge/repository BaseDeckRepository

// PublishedDeckFilter narrows ListLatestPublishedDeckVersions. Empty fields
// do not filter.
type PublishedDeckFilter struct {
	// Tag keeps only versions carrying this tag.
	Tag string
	// DeckIDs keeps only these decks.
	DeckIDs []string
}

// BaseDeckRepository stores decks and their versions.
type BaseDeckRepository interface {
	CreateDeck(ctx lib.CustomContext, deck *domain.Deck) lib.CustomError
	// GetDeck returns NotFound if the deck does not exist.
	GetDeck(ctx lib.CustomContext, deckID string) (*domain.Deck, lib.CustomError)
	// SaveDeckVersion creates or overwrites the version (deckId, version).
	SaveDeckVersion(ctx lib.CustomContext, v *domain.DeckVersion) lib.CustomError
	// GetDeckVersion returns NotFound if the version does not exist.
	GetDeckVersion(ctx lib.CustomContext, deckID string, version int) (*domain.DeckVersion, lib.CustomError)
	// ListDeckVersions returns every version of a deck, oldest first.
	ListDeckVersions(ctx lib.CustomContext, deckID string) ([]*domain.DeckVersion, lib.CustomError)
	// ListLatestPublishedDeckVersions returns, for each deck matching filter,
	// its highest published version, ordered by deck id.
	ListLatestPublishedDeckVersions(ctx lib.CustomContext, filter *PublishedDeckFilter) ([]*domain.DeckVersion, lib.CustomError)
}

type deckVersionDoc struct {
	ID                 string `bson:"id"`
	domain.DeckVersion `bson:",inline"`
}

type MongoDeckRepository struct {
	db mongo.BaseMongoDB
}

func NewMongoDeckRepository(db mongo.BaseMongoDB) *MongoDeckRepository {
	return &MongoDeckRepository{db: db}
}

func (r *MongoDeckRepository) CreateDeck(ctx lib.CustomContext, deck *domain.Deck) lib.CustomError {
	_, err := r.db.Create(ctx.Ctx, CollectionDecks, deck)
	return mapErr(ctx, err, "deck "+deck.ID)
}

func (r *MongoDeckRepository) GetDeck(ctx lib.CustomContext, deckID string) (*domain.Deck, lib.CustomError) {
	var deck domain.Deck
	if err := r.db.Read(ctx.Ctx, CollectionDecks, deckID, &deck); err != nil {
		return nil, mapErr(ctx, err, "deck "+deckID)
	}
	return &deck, lib.EmptyCustomError()
}

func (r *MongoDeckRepository) SaveDeckVersion(ctx lib.CustomContext, v *domain.DeckVersion) lib.CustomError {
	id := versionDocID(v.DeckID, v.Version)
	err := r.db.Upsert(ctx.Ctx, CollectionDeckVersions, id, deckVersionDoc{ID: id, DeckVersion: *v})
	return mapErr(ctx, err, "deck version "+id)
}

func (r *MongoDeckRepository) GetDeckVersion(ctx lib.CustomContext, deckID string, version int) (*domain.DeckVersion, lib.CustomError) {
	id := versionDocID(deckID, version)
	var doc deckVersionDoc
	if err := r.db.Read(ctx.Ctx, CollectionDeckVersions, id, &doc); err != nil {
		return nil, mapErr(ctx, err, "deck version "+id)
	}
	return &doc.DeckVersion, lib.EmptyCustomError()
}

func (r *MongoDeckRepository) ListDeckVersions(ctx lib.CustomContext, deckID string) ([]*domain.DeckVersion, lib.CustomError) {
	var docs []deckVersionDoc
	opts := options.Find().SetSort(bson.D{{Key: "version", Value: 1}})
	if err := r.db.List(ctx.Ctx, CollectionDeckVersions, bson.M{"deckId": deckID}, &docs, opts); err != nil {
		return nil, mapErr(ctx, err, "versions of deck "+deckID)
	}
	return deckVersionsFromDocs(docs), lib.EmptyCustomError()
}

func (r *MongoDeckRepository) ListLatestPublishedDeckVersions(ctx lib.CustomContext, filter *PublishedDeckFilter) ([]*domain.DeckVersion, lib.CustomError) {
	query := bson.M{"status": domain.StatusPublished}
	if filter == nil {
		filter = &PublishedDeckFilter{}
	}
	if filter.Tag != "" {
		query["tags"] = filter.Tag
	}
	if filter.DeckIDs != nil {
		query["deckId"] = bson.M{"$in": filter.DeckIDs}
	}
	// Sorted by deck, newest version first, so the first document seen for
	// each deck is its latest published version.
	opts := options.Find().SetSort(bson.D{{Key: "deckId", Value: 1}, {Key: "version", Value: -1}})
	var docs []deckVersionDoc
	if err := r.db.List(ctx.Ctx, CollectionDeckVersions, query, &docs, opts); err != nil {
		return nil, mapErr(ctx, err, "published deck versions")
	}
	out := make([]*domain.DeckVersion, 0, len(docs))
	seen := make(map[string]bool, len(docs))
	for i := range docs {
		if seen[docs[i].DeckID] {
			continue
		}
		seen[docs[i].DeckID] = true
		out = append(out, &docs[i].DeckVersion)
	}
	return out, lib.EmptyCustomError()
}

func deckVersionsFromDocs(docs []deckVersionDoc) []*domain.DeckVersion {
	out := make([]*domain.DeckVersion, len(docs))
	for i := range docs {
		out[i] = &docs[i].DeckVersion
	}
	return out
}
