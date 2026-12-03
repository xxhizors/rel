package repository

import (
	"errors"
	"fmt"

	"rel/pkg/lib"
	"rel/pkg/mongo"
)

// MongoDB collections owned by the knowledge service. MongoDB is the source of
// truth for all knowledge data.
const (
	CollectionCards         = "cards"
	CollectionCardVersions  = "card_versions"
	CollectionDecks         = "decks"
	CollectionDeckVersions  = "deck_versions"
	CollectionTracks        = "tracks"
	CollectionTrackVersions = "track_versions"
	CollectionRelations     = "relations"
	CollectionTags          = "tags"
	CollectionMediaAssets   = "media_assets"
	CollectionCardAudio     = "card_audio"
)

// Error codes specific to the knowledge repositories. Standard codes
// (NotFound, InvalidRequest, ...) come from pkg/lib.
const (
	ErrCodeAlreadyExists lib.ErrorCode = "AlreadyExists"
	ErrCodeMongoError    lib.ErrorCode = "MongoError"
)

// EnsureIndexes creates the unique indexes every collection relies on. Safe to
// call on every start.
func EnsureIndexes(ctx lib.CustomContext, db mongo.BaseMongoDB) lib.CustomError {
	indexes := []struct {
		collection string
		fields     []string
	}{
		{CollectionCards, []string{"id"}},
		{CollectionCardVersions, []string{"id"}},
		{CollectionCardVersions, []string{"cardId", "version"}},
		{CollectionDecks, []string{"id"}},
		{CollectionDeckVersions, []string{"id"}},
		{CollectionDeckVersions, []string{"deckId", "version"}},
		{CollectionTracks, []string{"id"}},
		{CollectionTrackVersions, []string{"id"}},
		{CollectionTrackVersions, []string{"trackId", "version"}},
		{CollectionRelations, []string{"id"}},
		{CollectionTags, []string{"id"}},
		{CollectionMediaAssets, []string{"id"}},
		{CollectionCardAudio, []string{"id"}},
	}
	for _, ix := range indexes {
		if err := db.EnsureUniqueIndex(ctx.Ctx, ix.collection, ix.fields...); err != nil {
			return lib.NewCustomError(ctx, ErrCodeMongoError, fmt.Errorf("ensure index on %s %v: %w", ix.collection, ix.fields, err))
		}
	}
	return lib.EmptyCustomError()
}

// versionDocID is the id stored on a version document: one id field lets the
// generic Read/Upsert helpers address a version, while the unique (parent id,
// version) index guards the same identity.
func versionDocID(parentID string, version int) string {
	return fmt.Sprintf("%s:v%d", parentID, version)
}

// mapErr turns a MongoDB error into a CustomError. what names the thing being
// read or written, for the message.
func mapErr(ctx lib.CustomContext, err error, what string) lib.CustomError {
	switch {
	case err == nil:
		return lib.EmptyCustomError()
	case errors.Is(err, mongo.ErrNoDocuments):
		return lib.NewCustomErrorWithError(ctx, lib.ErrorCodeNotFound, what+" not found")
	case err.Error() == mongo.DUPLICATE_KEY_ERROR:
		return lib.NewCustomErrorWithError(ctx, ErrCodeAlreadyExists, what+" already exists")
	default:
		return lib.NewCustomError(ctx, ErrCodeMongoError, fmt.Errorf("%s: %w", what, err))
	}
}
