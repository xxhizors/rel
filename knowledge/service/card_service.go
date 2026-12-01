package service

import (
	"rel/knowledge/domain"
	"rel/pkg/lib"
)

//go:generate go run github.com/petergtz/pegomock/v4/pegomock generate --output=mock_base_card_service.go --package=service --self_package=rel/knowledge/service BaseCardService

// CardDraftContent is the editable content of a card draft.
type CardDraftContent struct {
	MediaItems []domain.MediaItem
	Tags       []string
}

// CardWithVersion is a card and one of its versions.
type CardWithVersion struct {
	Card    domain.Card
	Version domain.CardVersion
}

// CardWithVersions is a card and all its versions, oldest first.
type CardWithVersions struct {
	Card     domain.Card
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
	UpdateCardDraft(ctx lib.CustomContext, cardID string, content CardDraftContent) (*CardWithVersion, lib.CustomError)
	GetCard(ctx lib.CustomContext, cardID string) (*CardWithVersions, lib.CustomError)
	// ValidateCard runs the automated readiness checks Submit runs. version 0
	// means the latest version.
	ValidateCard(ctx lib.CustomContext, cardID string, version int) (*ValidationResult, lib.CustomError)
}

type CardService struct {
	d Deps
	v validator
}

func NewCardService(d Deps) *CardService {
	return &CardService{d: d, v: validator{d: d}}
}

func (s *CardService) CreateCardDraft(ctx lib.CustomContext) (*CardWithVersion, lib.CustomError) {
	actorID, cerr := actor(ctx)
	if cerr.IsNotEmpty() {
		return nil, cerr
	}
	now := s.d.Now().Unix()
	card := domain.Card{ID: s.d.NewID(), AuthorID: actorID, CreatedAt: now}
	version := domain.CardVersion{CardID: card.ID, Version: 1, Status: domain.StatusDraft, CreatedBy: actorID, CreatedAt: now}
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

func (s *CardService) UpdateCardDraft(ctx lib.CustomContext, cardID string, content CardDraftContent) (*CardWithVersion, lib.CustomError) {
	actorID, cerr := actor(ctx)
	if cerr.IsNotEmpty() {
		return nil, cerr
	}
	card, cerr := s.d.Cards.GetCard(ctx, cardID)
	if cerr.IsNotEmpty() {
		return nil, cerr
	}
	if card.AuthorID != actorID {
		return nil, forbidden(ctx, "only the author can edit card "+cardID)
	}
	versions, cerr := s.d.Cards.ListCardVersions(ctx, cardID)
	if cerr.IsNotEmpty() {
		return nil, cerr
	}
	if len(versions) == 0 {
		return nil, lib.NewCustomErrorWithError(ctx, lib.ErrorCodeInternalServerError, "card "+cardID+" has no versions")
	}
	latest := *versions[len(versions)-1]
	draft, cerr := nextDraft(ctx, "card "+cardID, latest.Status, latest.Version)
	if cerr.IsNotEmpty() {
		return nil, cerr
	}
	v := latest
	if draft != latest.Version {
		v = domain.CardVersion{CardID: cardID, Version: draft, Status: domain.StatusDraft, CreatedBy: actorID, CreatedAt: s.d.Now().Unix()}
	}
	v.MediaItems = content.MediaItems
	v.Tags = content.Tags
	if err := v.ValidateDraft(); err != nil {
		return nil, invalid(ctx, err.Error())
	}
	if cerr := s.d.Cards.SaveCardVersion(ctx, v); cerr.IsNotEmpty() {
		return nil, cerr
	}
	return &CardWithVersion{Card: *card, Version: v}, lib.EmptyCustomError()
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
	return &CardWithVersions{Card: *card, Versions: versions}, lib.EmptyCustomError()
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
	res, cerr := s.v.card(ctx, *cv, pending)
	if cerr.IsNotEmpty() {
		return nil, cerr
	}
	return &res, lib.EmptyCustomError()
}

// cardVersion returns the given version, or the latest when version is 0.
func (s *CardService) cardVersion(ctx lib.CustomContext, cardID string, version int) (*domain.CardVersion, lib.CustomError) {
	if version > 0 {
		return s.d.Cards.GetCardVersion(ctx, cardID, version)
	}
	versions, cerr := s.d.Cards.ListCardVersions(ctx, cardID)
	if cerr.IsNotEmpty() {
		return nil, cerr
	}
	if len(versions) == 0 {
		return nil, lib.NewCustomErrorWithError(ctx, lib.ErrorCodeNotFound, "card "+cardID+" not found")
	}
	return versions[len(versions)-1], lib.EmptyCustomError()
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
