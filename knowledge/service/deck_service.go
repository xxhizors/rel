package service

import (
	"rel/knowledge/domain"
	"rel/pkg/lib"
)

//go:generate go run github.com/petergtz/pegomock/v4/pegomock generate --output=mock_base_deck_service.go --package=service --self_package=rel/knowledge/service BaseDeckService

// DeckDraftContent is the editable content of a deck draft.
type DeckDraftContent struct {
	Title  string
	Cards  []domain.CardRef
	Tags   []string
	Checks []*domain.Check
	// CoverAssetID is an image asset for the deck's cover; empty for a
	// generated cover.
	CoverAssetID string
	// Generation: how the deck was created; may be nil. Auto is sticky (see
	// mergeGeneration).
	Generation *domain.Generation
}

// DeckWithVersion is a deck and one of its versions.
type DeckWithVersion struct {
	Deck    *domain.Deck
	Version *domain.DeckVersion
}

// DeckWithVersions is a deck and all its versions, oldest first.
type DeckWithVersions struct {
	Deck     *domain.Deck
	Versions []*domain.DeckVersion
}

// BaseDeckService manages decks and their drafts.
type BaseDeckService interface {
	// CreateDeckDraft creates an empty deck owned by the caller, with draft
	// version 1.
	CreateDeckDraft(ctx lib.CustomContext) (*DeckWithVersion, lib.CustomError)
	// UpdateDeckDraft follows the same rules as UpdateCardDraft.
	UpdateDeckDraft(ctx lib.CustomContext, deckID string, content *DeckDraftContent) (*DeckWithVersion, lib.CustomError)
	GetDeck(ctx lib.CustomContext, deckID string) (*DeckWithVersions, lib.CustomError)
	// ValidateDeck runs the automated readiness checks Submit runs, including
	// the draft cards the deck pins. version 0 means the latest version.
	ValidateDeck(ctx lib.CustomContext, deckID string, version int) (*ValidationResult, lib.CustomError)
}

type DeckService struct {
	d *Deps
	v validator
}

func NewDeckService(d *Deps) *DeckService {
	return &DeckService{d: d, v: validator{d: d}}
}

func (s *DeckService) CreateDeckDraft(ctx lib.CustomContext) (*DeckWithVersion, lib.CustomError) {
	actorID, cerr := actor(ctx)
	if cerr.IsNotEmpty() {
		return nil, cerr
	}
	now := s.d.Now().Unix()
	deck := &domain.Deck{ID: s.d.NewID(), AuthorID: actorID, CreatedAt: now}
	version := &domain.DeckVersion{DeckID: deck.ID, Version: 1, Status: domain.StatusDraft, CreatedBy: actorID, CreatedAt: now}
	cerr = s.d.Tx.WithTransaction(ctx, func(tx lib.CustomContext) lib.CustomError {
		if cerr := s.d.Decks.CreateDeck(tx, deck); cerr.IsNotEmpty() {
			return cerr
		}
		return s.d.Decks.SaveDeckVersion(tx, version)
	})
	if cerr.IsNotEmpty() {
		return nil, cerr
	}
	return &DeckWithVersion{Deck: deck, Version: version}, lib.EmptyCustomError()
}

func (s *DeckService) UpdateDeckDraft(ctx lib.CustomContext, deckID string, content *DeckDraftContent) (*DeckWithVersion, lib.CustomError) {
	actorID, cerr := actor(ctx)
	if cerr.IsNotEmpty() {
		return nil, cerr
	}
	if content == nil {
		return nil, invalid(ctx, "content is required")
	}
	deck, cerr := s.d.Decks.GetDeck(ctx, deckID)
	if cerr.IsNotEmpty() {
		return nil, cerr
	}
	if deck.AuthorID != actorID {
		return nil, forbidden(ctx, "only the author can edit deck "+deckID)
	}
	latest, cerr := latestDeckVersion(ctx, s.d, deckID)
	if cerr.IsNotEmpty() {
		return nil, cerr
	}
	draft, cerr := nextDraft(ctx, "deck "+deckID, latest.Status, latest.Version)
	if cerr.IsNotEmpty() {
		return nil, cerr
	}
	var v *domain.DeckVersion
	if draft == latest.Version {
		c := *latest
		v = &c
	} else {
		v = &domain.DeckVersion{DeckID: deckID, Version: draft, Status: domain.StatusDraft, CreatedBy: actorID, CreatedAt: s.d.Now().Unix()}
	}
	v.Title, v.Cards, v.Tags, v.Checks = content.Title, content.Cards, content.Tags, content.Checks
	v.CoverAssetID = content.CoverAssetID
	v.Generation = mergeGeneration(latest.Generation, content.Generation)
	if err := v.ValidateDraft(); err != nil {
		return nil, invalid(ctx, err.Error())
	}
	if cerr := s.d.Decks.SaveDeckVersion(ctx, v); cerr.IsNotEmpty() {
		return nil, cerr
	}
	return &DeckWithVersion{Deck: deck, Version: v}, lib.EmptyCustomError()
}

func (s *DeckService) GetDeck(ctx lib.CustomContext, deckID string) (*DeckWithVersions, lib.CustomError) {
	deck, cerr := s.d.Decks.GetDeck(ctx, deckID)
	if cerr.IsNotEmpty() {
		return nil, cerr
	}
	versions, cerr := s.d.Decks.ListDeckVersions(ctx, deckID)
	if cerr.IsNotEmpty() {
		return nil, cerr
	}
	return &DeckWithVersions{Deck: deck, Versions: versions}, lib.EmptyCustomError()
}

func (s *DeckService) ValidateDeck(ctx lib.CustomContext, deckID string, version int) (*ValidationResult, lib.CustomError) {
	actorID, cerr := actor(ctx)
	if cerr.IsNotEmpty() {
		return nil, cerr
	}
	dv, cerr := s.deckVersion(ctx, deckID, version)
	if cerr.IsNotEmpty() {
		return nil, cerr
	}
	pending, cerr := s.v.pendingDrafts(ctx, actorID, deckNodes(dv))
	if cerr.IsNotEmpty() {
		return nil, cerr
	}
	check, cerr := s.v.deck(ctx, actorID, dv, pending)
	if cerr.IsNotEmpty() {
		return nil, cerr
	}
	return &check.ValidationResult, lib.EmptyCustomError()
}

// deckVersion returns the given version, or the latest when version is 0.
func (s *DeckService) deckVersion(ctx lib.CustomContext, deckID string, version int) (*domain.DeckVersion, lib.CustomError) {
	if version > 0 {
		return s.d.Decks.GetDeckVersion(ctx, deckID, version)
	}
	return latestDeckVersion(ctx, s.d, deckID)
}

// latestDeckVersion returns a deck's highest version, or NotFound.
func latestDeckVersion(ctx lib.CustomContext, d *Deps, deckID string) (*domain.DeckVersion, lib.CustomError) {
	versions, cerr := d.Decks.ListDeckVersions(ctx, deckID)
	if cerr.IsNotEmpty() {
		return nil, cerr
	}
	if len(versions) == 0 {
		return nil, lib.NewCustomErrorWithError(ctx, lib.ErrorCodeNotFound, "deck "+deckID+" has no versions")
	}
	return versions[len(versions)-1], lib.EmptyCustomError()
}

// deckNodes is the deck itself plus every card it pins: the nodes whose
// relations matter when checking the deck.
func deckNodes(dv *domain.DeckVersion) []domain.NodeRef {
	nodes := []domain.NodeRef{domain.DeckNode(dv.DeckID)}
	for _, c := range dv.Cards {
		nodes = append(nodes, domain.CardNode(c.CardID))
	}
	return nodes
}
