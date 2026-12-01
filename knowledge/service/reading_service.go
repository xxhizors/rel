package service

import (
	"rel/knowledge/domain"
	"rel/knowledge/repository"
	"rel/pkg/lib"
)

//go:generate go run github.com/petergtz/pegomock/v4/pegomock generate --output=mock_base_reading_service.go --package=service --self_package=rel/knowledge/service BaseReadingService

// DeckStats are facts derived from a published deck's content.
type DeckStats struct {
	CardCount        int
	EstimatedMinutes int
}

func deckStats(cards []*domain.CardVersion) DeckStats {
	return DeckStats{CardCount: len(cards), EstimatedMinutes: domain.EstimatedMinutes(cards)}
}

// PublishedDeck is the latest published version of a deck with its cards, in
// reading order.
type PublishedDeck struct {
	Deck  *domain.DeckVersion
	Cards []*domain.CardVersion
	Stats DeckStats
}

// PublishedDeckSummary is what lists of decks show: the latest published
// version (cards as references only) and its stats.
type PublishedDeckSummary struct {
	Deck  *domain.DeckVersion
	Stats DeckStats
}

// PublishedTrack is the latest published version of a track with a summary of
// the latest published version of each of its decks, in track order.
type PublishedTrack struct {
	Track *domain.TrackVersion
	Decks []*PublishedDeckSummary
}

// BaseReadingService serves published content to readers. It never returns
// drafts or content in review, and it hides how content was created
// (Generation): readers are not shown whether AI created it, for now.
type BaseReadingService interface {
	GetPublishedDeck(ctx lib.CustomContext, deckID string) (*PublishedDeck, lib.CustomError)
	GetPublishedTrack(ctx lib.CustomContext, trackID string) (*PublishedTrack, lib.CustomError)
	// ListPublishedDecks returns the latest published version of every deck,
	// optionally only those carrying tag.
	ListPublishedDecks(ctx lib.CustomContext, tag string) ([]*PublishedDeckSummary, lib.CustomError)
}

type ReadingService struct {
	d *Deps
}

func NewReadingService(d *Deps) *ReadingService {
	return &ReadingService{d: d}
}

func (s *ReadingService) GetPublishedDeck(ctx lib.CustomContext, deckID string) (*PublishedDeck, lib.CustomError) {
	decks, cerr := s.d.Decks.ListLatestPublishedDeckVersions(ctx, &repository.PublishedDeckFilter{DeckIDs: []string{deckID}})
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
	return &PublishedDeck{Deck: forReaderDeck(dv), Cards: forReaderCards(cards), Stats: deckStats(cards)}, lib.EmptyCustomError()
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
	decks, cerr := s.d.Decks.ListLatestPublishedDeckVersions(ctx, &repository.PublishedDeckFilter{DeckIDs: latest.DeckIDs})
	if cerr.IsNotEmpty() {
		return nil, cerr
	}
	summaries, cerr := s.summaries(ctx, decks)
	if cerr.IsNotEmpty() {
		return nil, cerr
	}
	byID := make(map[string]*PublishedDeckSummary, len(summaries))
	for _, d := range summaries {
		byID[d.Deck.DeckID] = d
	}
	ordered := make([]*PublishedDeckSummary, 0, len(latest.DeckIDs))
	for _, id := range latest.DeckIDs {
		if d, ok := byID[id]; ok {
			ordered = append(ordered, d)
		}
	}
	return &PublishedTrack{Track: latest, Decks: ordered}, lib.EmptyCustomError()
}

func (s *ReadingService) ListPublishedDecks(ctx lib.CustomContext, tag string) ([]*PublishedDeckSummary, lib.CustomError) {
	decks, cerr := s.d.Decks.ListLatestPublishedDeckVersions(ctx, &repository.PublishedDeckFilter{Tag: tag})
	if cerr.IsNotEmpty() {
		return nil, cerr
	}
	return s.summaries(ctx, decks)
}

// summaries builds reader summaries for decks, loading all their cards in one
// query to compute their stats.
func (s *ReadingService) summaries(ctx lib.CustomContext, decks []*domain.DeckVersion) ([]*PublishedDeckSummary, lib.CustomError) {
	var refs []domain.CardRef
	for _, d := range decks {
		refs = append(refs, d.Cards...)
	}
	cards, cerr := s.d.Cards.GetCardVersions(ctx, refs)
	if cerr.IsNotEmpty() {
		return nil, cerr
	}
	byRef := make(map[domain.CardRef]*domain.CardVersion, len(cards))
	for _, c := range cards {
		byRef[c.Ref()] = c
	}
	out := make([]*PublishedDeckSummary, len(decks))
	for i, d := range decks {
		deckCards := make([]*domain.CardVersion, 0, len(d.Cards))
		for _, ref := range d.Cards {
			if c, ok := byRef[ref]; ok {
				deckCards = append(deckCards, c)
			}
		}
		out[i] = &PublishedDeckSummary{Deck: forReaderDeck(d), Stats: deckStats(deckCards)}
	}
	return out, lib.EmptyCustomError()
}

// forReaderDeck and forReaderCards return copies without how content was
// created; the stored versions are never modified. Citations stay visible.
func forReaderDeck(d *domain.DeckVersion) *domain.DeckVersion {
	c := *d
	c.Generation = nil
	return &c
}

func forReaderCards(cards []*domain.CardVersion) []*domain.CardVersion {
	out := make([]*domain.CardVersion, len(cards))
	for i, card := range cards {
		c := *card
		if card.Provenance != nil {
			p := *card.Provenance
			p.Generation = nil
			c.Provenance = &p
		}
		out[i] = &c
	}
	return out
}
