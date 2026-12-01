package repository

import (
	"context"
	"fmt"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo/options"

	"rel/pkg/mongo"
	"rel/research/domain"
)

// CollectionQuestions holds readers' questions.
const CollectionQuestions = "questions"

// BaseQuestionRepository stores readers' questions.
type BaseQuestionRepository interface {
	Create(ctx context.Context, q *domain.Question) error
	// List returns questions, newest first, optionally only those asked in
	// deckID.
	List(ctx context.Context, deckID string) ([]*domain.Question, error)
}

type MongoQuestionRepository struct {
	db mongo.BaseMongoDB
}

func NewMongoQuestionRepository(db mongo.BaseMongoDB) *MongoQuestionRepository {
	return &MongoQuestionRepository{db: db}
}

// EnsureIndexes creates the indexes questions rely on. Safe on every start.
func EnsureIndexes(ctx context.Context, db mongo.BaseMongoDB) error {
	if err := db.EnsureUniqueIndex(ctx, CollectionQuestions, "id"); err != nil {
		return fmt.Errorf("questions index: %w", err)
	}
	return nil
}

func (r *MongoQuestionRepository) Create(ctx context.Context, q *domain.Question) error {
	if _, err := r.db.Create(ctx, CollectionQuestions, q); err != nil {
		return fmt.Errorf("save question %s: %w", q.ID, err)
	}
	return nil
}

func (r *MongoQuestionRepository) List(ctx context.Context, deckID string) ([]*domain.Question, error) {
	filter := bson.M{}
	if deckID != "" {
		filter["deckId"] = deckID
	}
	var out []*domain.Question
	opts := options.Find().SetSort(bson.D{{Key: "createdAt", Value: -1}})
	if err := r.db.List(ctx, CollectionQuestions, filter, &out, opts); err != nil {
		return nil, fmt.Errorf("list questions: %w", err)
	}
	return out, nil
}
