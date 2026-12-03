// Package repository stores Learning's data in MongoDB.
package repository

import (
	"context"
	"fmt"

	"go.mongodb.org/mongo-driver/bson"

	"rel/learning/domain"
	"rel/pkg/mongo"
)

// CollectionDeckSessions holds deck sessions, one document per reading.
const CollectionDeckSessions = "deck_sessions"

// BaseDeckSessionRepository stores deck sessions.
type BaseDeckSessionRepository interface {
	// Save creates or replaces a session by id.
	Save(ctx context.Context, s *domain.DeckSession) error
	// List returns a learner's sessions on the given decks, or on every deck
	// when deckIDs is empty. Order is not defined.
	List(ctx context.Context, learnerID string, deckIDs []string) ([]*domain.DeckSession, error)
}

type MongoDeckSessionRepository struct {
	db mongo.BaseMongoDB
}

func NewMongoDeckSessionRepository(db mongo.BaseMongoDB) *MongoDeckSessionRepository {
	return &MongoDeckSessionRepository{db: db}
}

// EnsureIndexes creates the indexes sessions rely on. Safe on every start.
func EnsureIndexes(ctx context.Context, db mongo.BaseMongoDB) error {
	if err := db.EnsureUniqueIndex(ctx, CollectionDeckSessions, "id"); err != nil {
		return fmt.Errorf("deck sessions index: %w", err)
	}
	return nil
}

func (r *MongoDeckSessionRepository) Save(ctx context.Context, s *domain.DeckSession) error {
	if err := r.db.Upsert(ctx, CollectionDeckSessions, s.ID, s); err != nil {
		return fmt.Errorf("save deck session %s: %w", s.ID, err)
	}
	return nil
}

func (r *MongoDeckSessionRepository) List(ctx context.Context, learnerID string, deckIDs []string) ([]*domain.DeckSession, error) {
	filter := bson.M{"learnerId": learnerID}
	if len(deckIDs) > 0 {
		filter["deckId"] = bson.M{"$in": deckIDs}
	}
	var out []*domain.DeckSession
	if err := r.db.List(ctx, CollectionDeckSessions, filter, &out); err != nil {
		return nil, fmt.Errorf("list deck sessions: %w", err)
	}
	return out, nil
}
