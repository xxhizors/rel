package repository

import (
	"go.mongodb.org/mongo-driver/bson"

	"rel/knowledge/domain"
	"rel/pkg/lib"
	"rel/pkg/mongo"
)

//go:generate go run github.com/petergtz/pegomock/v4/pegomock generate --output=mock_base_card_audio_repository.go --package=repository --self_package=rel/knowledge/repository BaseCardAudioRepository

// BaseCardAudioRepository stores recordings of card narration (domain.CardAudio).
// The audio files themselves are media assets in object storage.
type BaseCardAudioRepository interface {
	// Save creates or replaces the recording with the same id (one per card
	// version and voice).
	Save(ctx lib.CustomContext, audio *domain.CardAudio) lib.CustomError
	// ListForCards returns every recording of the given card versions.
	ListForCards(ctx lib.CustomContext, refs []domain.CardRef) ([]*domain.CardAudio, lib.CustomError)
}

type MongoCardAudioRepository struct {
	db mongo.BaseMongoDB
}

func NewMongoCardAudioRepository(db mongo.BaseMongoDB) *MongoCardAudioRepository {
	return &MongoCardAudioRepository{db: db}
}

func (r *MongoCardAudioRepository) Save(ctx lib.CustomContext, audio *domain.CardAudio) lib.CustomError {
	return mapErr(ctx, r.db.Upsert(ctx.Ctx, CollectionCardAudio, audio.ID, audio), "card audio "+audio.ID)
}

func (r *MongoCardAudioRepository) ListForCards(ctx lib.CustomContext, refs []domain.CardRef) ([]*domain.CardAudio, lib.CustomError) {
	if len(refs) == 0 {
		return nil, lib.EmptyCustomError()
	}
	or := make([]bson.M, len(refs))
	for i, ref := range refs {
		or[i] = bson.M{"cardId": ref.CardID, "version": ref.Version}
	}
	var found []*domain.CardAudio
	if err := r.db.List(ctx.Ctx, CollectionCardAudio, bson.M{"$or": or}, &found); err != nil {
		return nil, mapErr(ctx, err, "card audio")
	}
	return found, lib.EmptyCustomError()
}
