package service

import (
	"rel/knowledge/domain"
	"rel/knowledge/repository"
	"rel/pkg/lib"
	"sort"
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
// reading order, and the decks its cards point to as further reading.
type PublishedDeck struct {
	Deck           *domain.DeckVersion
	Cards          []*domain.CardVersion
	Stats          DeckStats
	FurtherReading []*FurtherReading
	// Audio is a recording of each card's current narration, where one
	// exists: at most one per card.
	Audio []*domain.CardAudio
}

// FurtherReading is a card's published see_also link to a published deck.
type FurtherReading struct {
	CardID    string
	DeckID    string
	DeckTitle string
}

// PublishedDeckSummary is what lists of decks show: the latest published
// version (cards as references only) and its stats.
type PublishedDeckSummary struct {
	Deck  *domain.DeckVersion
	Stats DeckStats
}

// TrackStats are computed over every deck in a track, nested tracks included.
type TrackStats struct {
	DeckCount        int
	EstimatedMinutes int
}

// PublishedTrackSummary is the latest published version of a track (steps by
// id) and its stats.
type PublishedTrackSummary struct {
	Track *domain.TrackVersion
	Stats TrackStats
}

// PublishedTrackStep is one step of a published track, resolved: exactly one
// of Deck and Track is set.
type PublishedTrackStep struct {
	Deck  *PublishedDeckSummary
	Track *PublishedTrackSummary
}

// PublishedTrack is the latest published version of a track with each step
// resolved, in reading order.
type PublishedTrack struct {
	Track *domain.TrackVersion
	Stats TrackStats
	Steps []*PublishedTrackStep
}

// BaseReadingService serves published content to readers. It never returns
// drafts or content in review, and it hides how content was created
// (Generation): readers are not shown whether AI created it, for now.
type BaseReadingService interface {
	GetPublishedDeck(ctx lib.CustomContext, deckID string) (*PublishedDeck, lib.CustomError)
	GetPublishedTrack(ctx lib.CustomContext, trackID string) (*PublishedTrack, lib.CustomError)
	// ListPublishedTracks returns the latest published version of every track
	// with its stats, in the order those versions were published.
	ListPublishedTracks(ctx lib.CustomContext) ([]*PublishedTrackSummary, lib.CustomError)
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
	further, cerr := s.furtherReading(ctx, dv)
	if cerr.IsNotEmpty() {
		return nil, cerr
	}
	audio, cerr := s.currentAudio(ctx, cards)
	if cerr.IsNotEmpty() {
		return nil, cerr
	}
	return &PublishedDeck{Deck: forReaderDeck(dv), Cards: forReaderCards(cards), Stats: deckStats(cards), FurtherReading: further, Audio: audio}, lib.EmptyCustomError()
}

// currentAudio picks, for each card, a recording of its current narration;
// recordings of other words (stale) are left out. When a card has recordings
// in several voices, the most recent wins.
func (s *ReadingService) currentAudio(ctx lib.CustomContext, cards []*domain.CardVersion) ([]*domain.CardAudio, lib.CustomError) {
	if s.d.Audio == nil {
		return nil, lib.EmptyCustomError()
	}
	refs := make([]domain.CardRef, 0, len(cards))
	byRef := make(map[domain.CardRef]*domain.CardVersion, len(cards))
	for _, c := range cards {
		if c.Narration != "" {
			refs = append(refs, c.Ref())
			byRef[c.Ref()] = c
		}
	}
	found, cerr := s.d.Audio.ListForCards(ctx, refs)
	if cerr.IsNotEmpty() {
		return nil, cerr
	}
	best := map[domain.CardRef]*domain.CardAudio{}
	for _, a := range found {
		ref := domain.CardRef{CardID: a.CardID, Version: a.Version}
		v := byRef[ref]
		if v == nil || !v.Records(a) {
			continue
		}
		if cur := best[ref]; cur == nil || a.CreatedAt > cur.CreatedAt {
			best[ref] = a
		}
	}
	out := make([]*domain.CardAudio, 0, len(best))
	for _, c := range cards {
		if a := best[c.Ref()]; a != nil {
			out = append(out, a)
		}
	}
	return out, lib.EmptyCustomError()
}

func (s *ReadingService) GetPublishedTrack(ctx lib.CustomContext, trackID string) (*PublishedTrack, lib.CustomError) {
	cat, cerr := s.trackCatalogue(ctx)
	if cerr.IsNotEmpty() {
		return nil, cerr
	}
	t, ok := cat.tracks[trackID]
	if !ok {
		return nil, lib.NewCustomErrorWithError(ctx, lib.ErrorCodeNotFound, "track "+trackID+" has no published version")
	}
	out := &PublishedTrack{Track: t.Track, Stats: t.Stats}
	for _, step := range t.Track.Steps {
		switch step.Kind {
		case domain.StepDeck:
			if d, ok := cat.decks[step.ID]; ok {
				out.Steps = append(out.Steps, &PublishedTrackStep{Deck: d})
			}
		case domain.StepTrack:
			if nested, ok := cat.tracks[step.ID]; ok {
				out.Steps = append(out.Steps, &PublishedTrackStep{Track: nested})
			}
		}
	}
	return out, lib.EmptyCustomError()
}

func (s *ReadingService) ListPublishedTracks(ctx lib.CustomContext) ([]*PublishedTrackSummary, lib.CustomError) {
	cat, cerr := s.trackCatalogue(ctx)
	if cerr.IsNotEmpty() {
		return nil, cerr
	}
	return cat.ordered, lib.EmptyCustomError()
}

// trackCatalogue is every published track with its stats, and a summary of
// every deck the tracks name. Loaded in three queries (tracks, decks, cards);
// fine while the catalogue is small, and the place to cache when it is not.
type trackCatalogue struct {
	ordered []*PublishedTrackSummary
	tracks  map[string]*PublishedTrackSummary
	decks   map[string]*PublishedDeckSummary
}

func (s *ReadingService) trackCatalogue(ctx lib.CustomContext) (*trackCatalogue, lib.CustomError) {
	versions, cerr := s.d.Tracks.ListLatestPublishedTrackVersions(ctx)
	if cerr.IsNotEmpty() {
		return nil, cerr
	}
	steps := make(map[string][]domain.TrackStep, len(versions))
	var deckIDs []string
	for _, v := range versions {
		steps[v.TrackID] = v.Steps
		for _, st := range v.Steps {
			if st.Kind == domain.StepDeck {
				deckIDs = append(deckIDs, st.ID)
			}
		}
	}
	cat := &trackCatalogue{tracks: map[string]*PublishedTrackSummary{}, decks: map[string]*PublishedDeckSummary{}}
	if len(deckIDs) > 0 {
		decks, cerr := s.d.Decks.ListLatestPublishedDeckVersions(ctx, &repository.PublishedDeckFilter{DeckIDs: deckIDs})
		if cerr.IsNotEmpty() {
			return nil, cerr
		}
		summaries, cerr := s.summaries(ctx, decks)
		if cerr.IsNotEmpty() {
			return nil, cerr
		}
		for _, d := range summaries {
			cat.decks[d.Deck.DeckID] = d
		}
	}
	for _, v := range versions {
		var stats TrackStats
		// Published tracks passed the same expansion in review. An error here
		// means a nested track changed since; the stats stay zero rather than
		// fail every reader's request.
		decks, _ := domain.ExpandTrack(v.TrackID, v.Steps, func(id string) ([]domain.TrackStep, bool) {
			st, ok := steps[id]
			return st, ok
		})
		for _, id := range decks {
			if d, ok := cat.decks[id]; ok {
				stats.DeckCount++
				stats.EstimatedMinutes += d.Stats.EstimatedMinutes
			}
		}
		summary := &PublishedTrackSummary{Track: v, Stats: stats}
		cat.ordered = append(cat.ordered, summary)
		cat.tracks[v.TrackID] = summary
	}
	return cat, lib.EmptyCustomError()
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

// furtherReading returns the published see_also links from the deck's cards
// to other published decks, in card order. Drafts, links to unpublished decks
// and links back to this deck are left out.
func (s *ReadingService) furtherReading(ctx lib.CustomContext, dv *domain.DeckVersion) ([]*FurtherReading, lib.CustomError) {
	nodes := make([]domain.NodeRef, len(dv.Cards))
	for i, c := range dv.Cards {
		nodes[i] = domain.CardNode(c.CardID)
	}
	if len(nodes) == 0 {
		return nil, lib.EmptyCustomError()
	}
	rels, cerr := s.d.Relations.ListFrom(ctx, nodes)
	if cerr.IsNotEmpty() {
		return nil, cerr
	}
	var links []*domain.Relation
	var targets []string
	for _, r := range rels {
		if r.Type == domain.RelationSeeAlso && r.Status == domain.StatusPublished && r.To.Kind == domain.NodeDeck && r.To.ID != dv.DeckID {
			links = append(links, r)
			targets = append(targets, r.To.ID)
		}
	}
	if len(links) == 0 {
		return nil, lib.EmptyCustomError()
	}
	decks, cerr := s.d.Decks.ListLatestPublishedDeckVersions(ctx, &repository.PublishedDeckFilter{DeckIDs: targets})
	if cerr.IsNotEmpty() {
		return nil, cerr
	}
	titles := make(map[string]string, len(decks))
	for _, d := range decks {
		titles[d.DeckID] = d.Title
	}
	order := make(map[string]int, len(dv.Cards))
	for i, c := range dv.Cards {
		order[c.CardID] = i
	}
	sort.SliceStable(links, func(i, j int) bool { return order[links[i].From.ID] < order[links[j].From.ID] })
	var out []*FurtherReading
	for _, r := range links {
		if title, ok := titles[r.To.ID]; ok {
			out = append(out, &FurtherReading{CardID: r.From.ID, DeckID: r.To.ID, DeckTitle: title})
		}
	}
	return out, lib.EmptyCustomError()
}
