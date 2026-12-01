package service

import (
	"rel/knowledge/domain"
	"rel/knowledge/repository"
	"rel/pkg/lib"
)

//go:generate go run github.com/petergtz/pegomock/v4/pegomock generate --output=mock_base_reading_service.go --package=service --self_package=rel/knowledge/service BaseReadingService

// PublishedDeck is the latest published version of a deck with its cards, in
// reading order.
type PublishedDeck struct {
	Deck  domain.DeckVersion
	Cards []*domain.CardVersion
}

// PublishedTrack is the latest published version of a track with the latest
// published version of each of its decks, in track order.
type PublishedTrack struct {
	Track domain.TrackVersion
	Decks []*domain.DeckVersion
}

// BaseReadingService serves published content to readers. It never returns
// drafts or content in review.
type BaseReadingService interface {
	GetPublishedDeck(ctx lib.CustomContext, deckID string) (*PublishedDeck, lib.CustomError)
	GetPublishedTrack(ctx lib.CustomContext, trackID string) (*PublishedTrack, lib.CustomError)
	// ListPublishedDecks returns the latest published version of every deck,
	// optionally only those carrying tag.
	ListPublishedDecks(ctx lib.CustomContext, tag string) ([]*domain.DeckVersion, lib.CustomError)
}

type ReadingService struct {
	d Deps
}

func NewReadingService(d Deps) *ReadingService {
	return &ReadingService{d: d}
}

func (s *ReadingService) GetPublishedDeck(ctx lib.CustomContext, deckID string) (*PublishedDeck, lib.CustomError) {
	decks, cerr := s.d.Decks.ListLatestPublishedDeckVersions(ctx, repository.PublishedDeckFilter{DeckIDs: []string{deckID}})
	if cerr.IsNotEmpty() {
		return nil, cerr
	}
	if len(decks) == 0 {
		return nil, lib.NewCustomErrorWithError(ctx, lib.ErrorCodeNotFound, "deck "+deckID+" has no published version")
	}
	dv := decks[0]
	cards, cerr := s.d.Cards.GetCardVersions(ctx, dv.Cards)
	if cerr.IsNotEmpty() {
		return nil, cerr
	}
	if len(cards) != len(dv.Cards) {
		return nil, lib.NewCustomErrorWithError(ctx, lib.ErrorCodeInternalServerError, "deck "+deckID+" pins cards that do not exist")
	}
	return &PublishedDeck{Deck: *dv, Cards: cards}, lib.EmptyCustomError()
}

func (s *ReadingService) GetPublishedTrack(ctx lib.CustomContext, trackID string) (*PublishedTrack, lib.CustomError) {
	versions, cerr := s.d.Tracks.ListTrackVersions(ctx, trackID)
	if cerr.IsNotEmpty() {
		return nil, cerr
	}
	var latest *domain.TrackVersion
	for _, v := range versions {
		if v.Status == domain.StatusPublished {
			latest = v
		}
	}
	if latest == nil {
		return nil, lib.NewCustomErrorWithError(ctx, lib.ErrorCodeNotFound, "track "+trackID+" has no published version")
	}
	decks, cerr := s.d.Decks.ListLatestPublishedDeckVersions(ctx, repository.PublishedDeckFilter{DeckIDs: latest.DeckIDs})
	if cerr.IsNotEmpty() {
		return nil, cerr
	}
	byID := make(map[string]*domain.DeckVersion, len(decks))
	for _, d := range decks {
		byID[d.DeckID] = d
	}
	ordered := make([]*domain.DeckVersion, 0, len(latest.DeckIDs))
	for _, id := range latest.DeckIDs {
		if d, ok := byID[id]; ok {
			ordered = append(ordered, d)
		}
	}
	return &PublishedTrack{Track: *latest, Decks: ordered}, lib.EmptyCustomError()
}

func (s *ReadingService) ListPublishedDecks(ctx lib.CustomContext, tag string) ([]*domain.DeckVersion, lib.CustomError) {
	return s.d.Decks.ListLatestPublishedDeckVersions(ctx, repository.PublishedDeckFilter{Tag: tag})
}
