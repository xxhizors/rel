package repository

import (
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo/options"
	"sort"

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
	// ListLatestPublishedTrackVersions returns the latest published version of
	// every track, in the order those versions were published.
	ListLatestPublishedTrackVersions(ctx lib.CustomContext) ([]*domain.TrackVersion, lib.CustomError)
}

type trackVersionDoc struct {
	ID                  string `bson:"id"`
	domain.TrackVersion `bson:",inline"`
	// LegacyDeckIDs is how versions saved before tracks could nest stored
	// their decks. Read only; turned into deck steps.
	LegacyDeckIDs []string `bson:"deckIds,omitempty"`
}

func (d *trackVersionDoc) version() *domain.TrackVersion {
	v := d.TrackVersion
	if len(v.Steps) == 0 && len(d.LegacyDeckIDs) > 0 {
		v.Steps = make([]domain.TrackStep, len(d.LegacyDeckIDs))
		for i, id := range d.LegacyDeckIDs {
			v.Steps[i] = domain.DeckStep(id)
		}
	}
	return &v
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
	return doc.version(), lib.EmptyCustomError()
}

func (r *MongoTrackRepository) ListTrackVersions(ctx lib.CustomContext, trackID string) ([]*domain.TrackVersion, lib.CustomError) {
	var docs []trackVersionDoc
	opts := options.Find().SetSort(bson.D{{Key: "version", Value: 1}})
	if err := r.db.List(ctx.Ctx, CollectionTrackVersions, bson.M{"trackId": trackID}, &docs, opts); err != nil {
		return nil, mapErr(ctx, err, "versions of track "+trackID)
	}
	out := make([]*domain.TrackVersion, len(docs))
	for i := range docs {
		out[i] = docs[i].version()
	}
	return out, lib.EmptyCustomError()
}

func (r *MongoTrackRepository) ListLatestPublishedTrackVersions(ctx lib.CustomContext) ([]*domain.TrackVersion, lib.CustomError) {
	// Newest version first within each track, so the first document seen for
	// a track is its latest published version.
	opts := options.Find().SetSort(bson.D{{Key: "trackId", Value: 1}, {Key: "version", Value: -1}})
	var docs []trackVersionDoc
	if err := r.db.List(ctx.Ctx, CollectionTrackVersions, bson.M{"status": domain.StatusPublished}, &docs, opts); err != nil {
		return nil, mapErr(ctx, err, "published track versions")
	}
	out := make([]*domain.TrackVersion, 0, len(docs))
	seen := make(map[string]bool, len(docs))
	for i := range docs {
		if seen[docs[i].TrackID] {
			continue
		}
		seen[docs[i].TrackID] = true
		out = append(out, docs[i].version())
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].PublishedAt < out[j].PublishedAt })
	return out, lib.EmptyCustomError()
}
