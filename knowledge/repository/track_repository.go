package repository

import (
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo/options"

	"rel/knowledge/domain"
	"rel/pkg/lib"
	"rel/pkg/mongo"
)

//go:generate go run github.com/petergtz/pegomock/v4/pegomock generate --output=mock_base_track_repository.go --package=repository --self_package=rel/knowledge/repository BaseTrackRepository

// BaseTrackRepository stores tracks and their versions.
type BaseTrackRepository interface {
	CreateTrack(ctx lib.CustomContext, track *domain.Track) lib.CustomError
	// GetTrack returns NotFound if the track does not exist.
	GetTrack(ctx lib.CustomContext, trackID string) (*domain.Track, lib.CustomError)
	// SaveTrackVersion creates or overwrites the version (trackId, version).
	SaveTrackVersion(ctx lib.CustomContext, v *domain.TrackVersion) lib.CustomError
	// GetTrackVersion returns NotFound if the version does not exist.
	GetTrackVersion(ctx lib.CustomContext, trackID string, version int) (*domain.TrackVersion, lib.CustomError)
	// ListTrackVersions returns every version of a track, oldest first.
	ListTrackVersions(ctx lib.CustomContext, trackID string) ([]*domain.TrackVersion, lib.CustomError)
}

type trackVersionDoc struct {
	ID                  string `bson:"id"`
	domain.TrackVersion `bson:",inline"`
}

type MongoTrackRepository struct {
	db mongo.BaseMongoDB
}

func NewMongoTrackRepository(db mongo.BaseMongoDB) *MongoTrackRepository {
	return &MongoTrackRepository{db: db}
}

func (r *MongoTrackRepository) CreateTrack(ctx lib.CustomContext, track *domain.Track) lib.CustomError {
	_, err := r.db.Create(ctx.Ctx, CollectionTracks, track)
	return mapErr(ctx, err, "track "+track.ID)
}

func (r *MongoTrackRepository) GetTrack(ctx lib.CustomContext, trackID string) (*domain.Track, lib.CustomError) {
	var track domain.Track
	if err := r.db.Read(ctx.Ctx, CollectionTracks, trackID, &track); err != nil {
		return nil, mapErr(ctx, err, "track "+trackID)
	}
	return &track, lib.EmptyCustomError()
}

func (r *MongoTrackRepository) SaveTrackVersion(ctx lib.CustomContext, v *domain.TrackVersion) lib.CustomError {
	id := versionDocID(v.TrackID, v.Version)
	err := r.db.Upsert(ctx.Ctx, CollectionTrackVersions, id, trackVersionDoc{ID: id, TrackVersion: *v})
	return mapErr(ctx, err, "track version "+id)
}

func (r *MongoTrackRepository) GetTrackVersion(ctx lib.CustomContext, trackID string, version int) (*domain.TrackVersion, lib.CustomError) {
	id := versionDocID(trackID, version)
	var doc trackVersionDoc
	if err := r.db.Read(ctx.Ctx, CollectionTrackVersions, id, &doc); err != nil {
		return nil, mapErr(ctx, err, "track version "+id)
	}
	return &doc.TrackVersion, lib.EmptyCustomError()
}

func (r *MongoTrackRepository) ListTrackVersions(ctx lib.CustomContext, trackID string) ([]*domain.TrackVersion, lib.CustomError) {
	var docs []trackVersionDoc
	opts := options.Find().SetSort(bson.D{{Key: "version", Value: 1}})
	if err := r.db.List(ctx.Ctx, CollectionTrackVersions, bson.M{"trackId": trackID}, &docs, opts); err != nil {
		return nil, mapErr(ctx, err, "versions of track "+trackID)
	}
	out := make([]*domain.TrackVersion, len(docs))
	for i := range docs {
		out[i] = &docs[i].TrackVersion
	}
	return out, lib.EmptyCustomError()
}
