package service

import (
	"rel/knowledge/domain"
	"rel/pkg/lib"
)

//go:generate go run github.com/petergtz/pegomock/v4/pegomock generate --output=mock_base_track_service.go --package=service --self_package=rel/knowledge/service BaseTrackService

// TrackDraftContent is the editable content of a track draft.
type TrackDraftContent struct {
	Title string
	// Steps in reading order: decks and nested tracks.
	Steps []domain.TrackStep
}

// TrackWithVersion is a track and one of its versions.
type TrackWithVersion struct {
	Track   *domain.Track
	Version *domain.TrackVersion
}

// TrackWithVersions is a track and all its versions, oldest first.
type TrackWithVersions struct {
	Track    *domain.Track
	Versions []*domain.TrackVersion
}

// BaseTrackService manages tracks and their drafts.
type BaseTrackService interface {
	// CreateTrackDraft creates an empty track owned by the caller, with draft
	// version 1.
	CreateTrackDraft(ctx lib.CustomContext) (*TrackWithVersion, lib.CustomError)
	// UpdateTrackDraft follows the same rules as UpdateCardDraft.
	UpdateTrackDraft(ctx lib.CustomContext, trackID string, content *TrackDraftContent) (*TrackWithVersion, lib.CustomError)
	GetTrack(ctx lib.CustomContext, trackID string) (*TrackWithVersions, lib.CustomError)
	// ValidateTrack runs the automated readiness checks Submit runs. version 0
	// means the latest version.
	ValidateTrack(ctx lib.CustomContext, trackID string, version int) (*ValidationResult, lib.CustomError)
}

type TrackService struct {
	d *Deps
	v validator
}

func NewTrackService(d *Deps) *TrackService {
	return &TrackService{d: d, v: validator{d: d}}
}

func (s *TrackService) CreateTrackDraft(ctx lib.CustomContext) (*TrackWithVersion, lib.CustomError) {
	actorID, cerr := actor(ctx)
	if cerr.IsNotEmpty() {
		return nil, cerr
	}
	now := s.d.Now().Unix()
	track := &domain.Track{ID: s.d.NewID(), AuthorID: actorID, CreatedAt: now}
	version := &domain.TrackVersion{TrackID: track.ID, Version: 1, Status: domain.StatusDraft, CreatedBy: actorID, CreatedAt: now}
	cerr = s.d.Tx.WithTransaction(ctx, func(tx lib.CustomContext) lib.CustomError {
		if cerr := s.d.Tracks.CreateTrack(tx, track); cerr.IsNotEmpty() {
			return cerr
		}
		return s.d.Tracks.SaveTrackVersion(tx, version)
	})
	if cerr.IsNotEmpty() {
		return nil, cerr
	}
	return &TrackWithVersion{Track: track, Version: version}, lib.EmptyCustomError()
}

func (s *TrackService) UpdateTrackDraft(ctx lib.CustomContext, trackID string, content *TrackDraftContent) (*TrackWithVersion, lib.CustomError) {
	actorID, cerr := actor(ctx)
	if cerr.IsNotEmpty() {
		return nil, cerr
	}
	if content == nil {
		return nil, invalid(ctx, "content is required")
	}
	track, cerr := s.d.Tracks.GetTrack(ctx, trackID)
	if cerr.IsNotEmpty() {
		return nil, cerr
	}
	if track.AuthorID != actorID {
		return nil, forbidden(ctx, "only the author can edit track "+trackID)
	}
	latest, cerr := latestTrackVersion(ctx, s.d, trackID)
	if cerr.IsNotEmpty() {
		return nil, cerr
	}
	draft, cerr := nextDraft(ctx, "track "+trackID, latest.Status, latest.Version)
	if cerr.IsNotEmpty() {
		return nil, cerr
	}
	var v *domain.TrackVersion
	if draft == latest.Version {
		c := *latest
		v = &c
	} else {
		v = &domain.TrackVersion{TrackID: trackID, Version: draft, Status: domain.StatusDraft, CreatedBy: actorID, CreatedAt: s.d.Now().Unix()}
	}
	v.Title, v.Steps = content.Title, content.Steps
	if err := v.ValidateDraft(); err != nil {
		return nil, invalid(ctx, err.Error())
	}
	if cerr := s.d.Tracks.SaveTrackVersion(ctx, v); cerr.IsNotEmpty() {
		return nil, cerr
	}
	return &TrackWithVersion{Track: track, Version: v}, lib.EmptyCustomError()
}

func (s *TrackService) GetTrack(ctx lib.CustomContext, trackID string) (*TrackWithVersions, lib.CustomError) {
	track, cerr := s.d.Tracks.GetTrack(ctx, trackID)
	if cerr.IsNotEmpty() {
		return nil, cerr
	}
	versions, cerr := s.d.Tracks.ListTrackVersions(ctx, trackID)
	if cerr.IsNotEmpty() {
		return nil, cerr
	}
	return &TrackWithVersions{Track: track, Versions: versions}, lib.EmptyCustomError()
}

func (s *TrackService) ValidateTrack(ctx lib.CustomContext, trackID string, version int) (*ValidationResult, lib.CustomError) {
	actorID, cerr := actor(ctx)
	if cerr.IsNotEmpty() {
		return nil, cerr
	}
	tv, cerr := s.trackVersion(ctx, trackID, version)
	if cerr.IsNotEmpty() {
		return nil, cerr
	}
	pending, cerr := s.v.pendingDrafts(ctx, actorID, trackNodes(tv))
	if cerr.IsNotEmpty() {
		return nil, cerr
	}
	return s.v.track(ctx, tv, pending)
}

// trackVersion returns the given version, or the latest when version is 0.
func (s *TrackService) trackVersion(ctx lib.CustomContext, trackID string, version int) (*domain.TrackVersion, lib.CustomError) {
	if version > 0 {
		return s.d.Tracks.GetTrackVersion(ctx, trackID, version)
	}
	return latestTrackVersion(ctx, s.d, trackID)
}

// latestTrackVersion returns a track's highest version, or NotFound.
func latestTrackVersion(ctx lib.CustomContext, d *Deps, trackID string) (*domain.TrackVersion, lib.CustomError) {
	versions, cerr := d.Tracks.ListTrackVersions(ctx, trackID)
	if cerr.IsNotEmpty() {
		return nil, cerr
	}
	if len(versions) == 0 {
		return nil, lib.NewCustomErrorWithError(ctx, lib.ErrorCodeNotFound, "track "+trackID+" has no versions")
	}
	return versions[len(versions)-1], lib.EmptyCustomError()
}

// trackNodes is every deck step of the track: the nodes whose draft relations
// the author may preview with the track. Decks of nested tracks are already
// published with their relations.
func trackNodes(tv *domain.TrackVersion) []domain.NodeRef {
	var nodes []domain.NodeRef
	for _, s := range tv.Steps {
		if s.Kind == domain.StepDeck {
			nodes = append(nodes, domain.DeckNode(s.ID))
		}
	}
	return nodes
}
