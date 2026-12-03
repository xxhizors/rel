package service

import (
	"rel/knowledge/domain"
	"rel/pkg/lib"
)

//go:generate go run github.com/petergtz/pegomock/v4/pegomock generate --output=mock_base_card_service.go --package=service --self_package=rel/knowledge/service BaseCardService

// CardDraftContent is the editable content of a card draft.
type CardDraftContent struct {
	MediaItems []*domain.MediaItem
	Tags       []string
	// Provenance: citations and how the content was created; may be nil.
	// Generation.Auto is sticky (see mergeGeneration).
	Provenance *domain.Provenance
	// TimeOverrideSeconds is the creator's own estimate of the card's time; 0
	// clears it, so the time is estimated from the media items.
	TimeOverrideSeconds int
	// Checks recall this card's idea (see domain.Check).
	Checks []*domain.Check
	// Narration is the card written to be heard; empty clears it.
	Narration string
}

// CardWithVersion is a card and one of its versions.
type CardWithVersion struct {
	Card    *domain.Card
	Version *domain.CardVersion
}

// CardWithVersions is a card and all its versions, oldest first.
type CardWithVersions struct {
	Card     *domain.Card
	Versions []*domain.CardVersion
}

// BaseCardService manages cards and their drafts.
type BaseCardService interface {
	// CreateCardDraft creates an empty card owned by the caller, with draft
	// version 1.
	CreateCardDraft(ctx lib.CustomContext) (*CardWithVersion, lib.CustomError)
	// UpdateCardDraft saves content: it updates the latest version if it is a
	// draft, starts a new draft version if the latest is published, and is
	// refused while the latest is in review. Only the author may update.
	UpdateCardDraft(ctx lib.CustomContext, cardID string, content *CardDraftContent) (*CardWithVersion, lib.CustomError)
	GetCard(ctx lib.CustomContext, cardID string) (*CardWithVersions, lib.CustomError)
	// ValidateCard runs the automated readiness checks Submit runs. version 0
	// means the latest version.
	ValidateCard(ctx lib.CustomContext, cardID string, version int) (*ValidationResult, lib.CustomError)
}

type CardService struct {
	d *Deps
	v validator
}

func NewCardService(d *Deps) *CardService {
	return &CardService{d: d, v: validator{d: d}}
}

func (s *CardService) CreateCardDraft(ctx lib.CustomContext) (*CardWithVersion, lib.CustomError) {
	actorID, cerr := actor(ctx)
	if cerr.IsNotEmpty() {
		return nil, cerr
	}
	now := s.d.Now().Unix()
	card := &domain.Card{ID: s.d.NewID(), AuthorID: actorID, CreatedAt: now}
	version := &domain.CardVersion{CardID: card.ID, Version: 1, Status: domain.StatusDraft, CreatedBy: actorID, CreatedAt: now}
	cerr = s.d.Tx.WithTransaction(ctx, func(tx lib.CustomContext) lib.CustomError {
		if cerr := s.d.Cards.CreateCard(tx, card); cerr.IsNotEmpty() {
			return cerr
		}
		return s.d.Cards.SaveCardVersion(tx, version)
	})
	if cerr.IsNotEmpty() {
		return nil, cerr
	}
	return &CardWithVersion{Card: card, Version: version}, lib.EmptyCustomError()
}

func (s *CardService) UpdateCardDraft(ctx lib.CustomContext, cardID string, content *CardDraftContent) (*CardWithVersion, lib.CustomError) {
	actorID, cerr := actor(ctx)
	if cerr.IsNotEmpty() {
		return nil, cerr
	}
	if content == nil {
		return nil, invalid(ctx, "content is required")
	}
	card, cerr := s.d.Cards.GetCard(ctx, cardID)
	if cerr.IsNotEmpty() {
		return nil, cerr
	}
	if card.AuthorID != actorID {
		return nil, forbidden(ctx, "only the author can edit card "+cardID)
	}
	latest, cerr := latestCardVersion(ctx, s.d, cardID)
	if cerr.IsNotEmpty() {
		return nil, cerr
	}
	draft, cerr := nextDraft(ctx, "card "+cardID, latest.Status, latest.Version)
	if cerr.IsNotEmpty() {
		return nil, cerr
	}
	// Work on a copy: what the repository returned is never modified.
	var v *domain.CardVersion
	if draft == latest.Version {
		c := *latest
		v = &c
	} else {
		v = &domain.CardVersion{CardID: cardID, Version: draft, Status: domain.StatusDraft, CreatedBy: actorID, CreatedAt: s.d.Now().Unix()}
	}
	v.MediaItems = content.MediaItems
	v.Tags = content.Tags
	v.Provenance = mergeProvenance(latest.Provenance, content.Provenance)
	v.TimeOverrideSeconds = content.TimeOverrideSeconds
	v.Checks = content.Checks
	v.Narration = content.Narration
	if err := v.ValidateDraft(); err != nil {
		return nil, invalid(ctx, err.Error())
	}
	if cerr := s.d.Cards.SaveCardVersion(ctx, v); cerr.IsNotEmpty() {
		return nil, cerr
	}
	return &CardWithVersion{Card: card, Version: v}, lib.EmptyCustomError()
}

func (s *CardService) GetCard(ctx lib.CustomContext, cardID string) (*CardWithVersions, lib.CustomError) {
	card, cerr := s.d.Cards.GetCard(ctx, cardID)
	if cerr.IsNotEmpty() {
		return nil, cerr
	}
	versions, cerr := s.d.Cards.ListCardVersions(ctx, cardID)
	if cerr.IsNotEmpty() {
		return nil, cerr
	}
	return &CardWithVersions{Card: card, Versions: versions}, lib.EmptyCustomError()
}

func (s *CardService) ValidateCard(ctx lib.CustomContext, cardID string, version int) (*ValidationResult, lib.CustomError) {
	actorID, cerr := actor(ctx)
	if cerr.IsNotEmpty() {
		return nil, cerr
	}
	cv, cerr := s.cardVersion(ctx, cardID, version)
	if cerr.IsNotEmpty() {
		return nil, cerr
	}
	pending, cerr := s.v.pendingDrafts(ctx, actorID, []domain.NodeRef{domain.CardNode(cardID)})
	if cerr.IsNotEmpty() {
		return nil, cerr
	}
	return s.v.card(ctx, cv, pending)
}

// cardVersion returns the given version, or the latest when version is 0.
func (s *CardService) cardVersion(ctx lib.CustomContext, cardID string, version int) (*domain.CardVersion, lib.CustomError) {
	if version > 0 {
		return s.d.Cards.GetCardVersion(ctx, cardID, version)
	}
	return latestCardVersion(ctx, s.d, cardID)
}

// latestCardVersion returns a card's highest version, or NotFound.
func latestCardVersion(ctx lib.CustomContext, d *Deps, cardID string) (*domain.CardVersion, lib.CustomError) {
	versions, cerr := d.Cards.ListCardVersions(ctx, cardID)
	if cerr.IsNotEmpty() {
		return nil, cerr
	}
	if len(versions) == 0 {
		return nil, lib.NewCustomErrorWithError(ctx, lib.ErrorCodeNotFound, "card "+cardID+" has no versions")
	}
	return versions[len(versions)-1], lib.EmptyCustomError()
}

// mergeProvenance takes the update's citations and merges generation (see
// mergeGeneration). It returns nil when nothing is recorded, and never
// modifies its inputs.
func mergeProvenance(prev, next *domain.Provenance) *domain.Provenance {
	var prevGen, nextGen *domain.Generation
	var citations []*domain.Citation
	if prev != nil {
		prevGen = prev.Generation
	}
	if next != nil {
		nextGen = next.Generation
		citations = next.Citations
	}
	gen := mergeGeneration(prevGen, nextGen)
	if gen == nil && len(citations) == 0 {
		return nil
	}
	return &domain.Provenance{Citations: citations, Generation: gen}
}

// mergeGeneration keeps "created by AI" sticky: once a card or deck's content
// was created by AI, editing it (or starting a new version from it) keeps
// Auto true. Metadata from the update replaces the old metadata when given.
// It returns nil when neither side recorded anything, and a new value
// otherwise.
func mergeGeneration(prev, next *domain.Generation) *domain.Generation {
	if prev == nil && next == nil {
		return nil
	}
	out := &domain.Generation{}
	if next != nil {
		out.Auto = next.Auto
		out.Metadata = next.Metadata
	}
	if prev != nil {
		out.Auto = out.Auto || prev.Auto
		if len(out.Metadata) == 0 {
			out.Metadata = prev.Metadata
		}
	}
	return out
}

// nextDraft decides which version an update writes to, given the latest
// version's status: the latest itself if it is a draft, a new version after a
// published one, and none while it is in review.
func nextDraft(ctx lib.CustomContext, what string, latestStatus domain.VersionStatus, latestVersion int) (int, lib.CustomError) {
	switch latestStatus {
	case domain.StatusDraft:
		return latestVersion, lib.EmptyCustomError()
	case domain.StatusPublished:
		return latestVersion + 1, lib.EmptyCustomError()
	case domain.StatusInReview:
		return 0, conflict(ctx, what+" is in review and cannot be edited until the review is decided")
	default:
		return 0, lib.NewCustomErrorWithError(ctx, lib.ErrorCodeInternalServerError, what+" has an unknown status")
	}
}
