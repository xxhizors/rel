// Package handler exposes the knowledge services over gRPC. Handlers only map
// proto to domain and back, and service errors to gRPC status codes; every
// rule lives in the domain and service layers.
package handler

import (
	"context"

	pb "rel/contracts/gen/go/rel/knowledge/v1"
	"rel/knowledge/domain"
	"rel/knowledge/service"
)

// Services groups the knowledge services the handler calls.
type Services struct {
	Tags       service.BaseTagService
	Assets     service.BaseAssetService
	Cards      service.BaseCardService
	Decks      service.BaseDeckService
	Tracks     service.BaseTrackService
	Relations  service.BaseRelationService
	Publishing service.BasePublishingService
	Reading    service.BaseReadingService
	Audio      service.BaseAudioService
}

// KnowledgeHandler implements pb.KnowledgeServiceServer.
type KnowledgeHandler struct {
	pb.UnimplementedKnowledgeServiceServer
	s *Services
}

func NewKnowledgeHandler(s *Services) *KnowledgeHandler {
	return &KnowledgeHandler{s: s}
}

var _ pb.KnowledgeServiceServer = (*KnowledgeHandler)(nil)

// ---------------------------------------------------------------------------
// Tags
// ---------------------------------------------------------------------------

func (h *KnowledgeHandler) ListTags(ctx context.Context, _ *pb.ListTagsRequest) (*pb.ListTagsResponse, error) {
	tags, cerr := h.s.Tags.ListTags(requestContext(ctx))
	if cerr.IsNotEmpty() {
		return nil, toStatus(cerr)
	}
	return &pb.ListTagsResponse{Tags: tagsToPB(tags)}, nil
}

func (h *KnowledgeHandler) CreateTag(ctx context.Context, req *pb.CreateTagRequest) (*pb.CreateTagResponse, error) {
	t := req.GetTag()
	tag, cerr := h.s.Tags.CreateTag(requestContext(ctx), &domain.Tag{Slug: t.GetSlug(), Name: t.GetName()})
	if cerr.IsNotEmpty() {
		return nil, toStatus(cerr)
	}
	return &pb.CreateTagResponse{Tag: tagToPB(tag)}, nil
}

// ---------------------------------------------------------------------------
// Media
// ---------------------------------------------------------------------------

func (h *KnowledgeHandler) CreateAssetUpload(ctx context.Context, req *pb.CreateAssetUploadRequest) (*pb.CreateAssetUploadResponse, error) {
	up, cerr := h.s.Assets.CreateAssetUpload(requestContext(ctx), &service.CreateAssetUploadRequest{
		Type: mediaTypeFromPB[req.GetType()], MimeType: req.GetMimeType(), SizeBytes: req.GetSizeBytes(), SHA256Hex: req.GetSha256(),
	})
	if cerr.IsNotEmpty() {
		return nil, toStatus(cerr)
	}
	return &pb.CreateAssetUploadResponse{
		Asset: assetToPB(up.Asset), UploadUrl: up.Upload.URL, UploadHeaders: up.Upload.Headers, ExpiresAt: up.Upload.ExpiresAt,
	}, nil
}

// ---------------------------------------------------------------------------
// Cards
// ---------------------------------------------------------------------------

func (h *KnowledgeHandler) CreateCardDraft(ctx context.Context, _ *pb.CreateCardDraftRequest) (*pb.CreateCardDraftResponse, error) {
	res, cerr := h.s.Cards.CreateCardDraft(requestContext(ctx))
	if cerr.IsNotEmpty() {
		return nil, toStatus(cerr)
	}
	return &pb.CreateCardDraftResponse{Card: cardToPB(res.Card), Version: cardVersionToPB(res.Version)}, nil
}

func (h *KnowledgeHandler) UpdateCardDraft(ctx context.Context, req *pb.UpdateCardDraftRequest) (*pb.UpdateCardDraftResponse, error) {
	res, cerr := h.s.Cards.UpdateCardDraft(requestContext(ctx), req.GetCardId(), &service.CardDraftContent{
		MediaItems: mediaItemsFromPB(req.GetMediaItems()), Tags: req.GetTags(), Provenance: provenanceFromPB(req.GetProvenance()),
		TimeOverrideSeconds: int(req.GetTimeOverrideSeconds()),
		Checks:              checksFromPB(req.GetChecks()),
		Narration:           req.GetNarration(),
	})
	if cerr.IsNotEmpty() {
		return nil, toStatus(cerr)
	}
	return &pb.UpdateCardDraftResponse{Card: cardToPB(res.Card), Version: cardVersionToPB(res.Version)}, nil
}

func (h *KnowledgeHandler) GetCard(ctx context.Context, req *pb.GetCardRequest) (*pb.GetCardResponse, error) {
	res, cerr := h.s.Cards.GetCard(requestContext(ctx), req.GetCardId())
	if cerr.IsNotEmpty() {
		return nil, toStatus(cerr)
	}
	return &pb.GetCardResponse{Card: cardToPB(res.Card), Versions: cardVersionsToPB(res.Versions)}, nil
}

func (h *KnowledgeHandler) ValidateCard(ctx context.Context, req *pb.ValidateCardRequest) (*pb.ValidateCardResponse, error) {
	res, cerr := h.s.Cards.ValidateCard(requestContext(ctx), req.GetCardId(), int(req.GetVersion()))
	if cerr.IsNotEmpty() {
		return nil, toStatus(cerr)
	}
	return &pb.ValidateCardResponse{Errors: res.Errors}, nil
}

// ---------------------------------------------------------------------------
// Decks
// ---------------------------------------------------------------------------

func (h *KnowledgeHandler) CreateDeckDraft(ctx context.Context, _ *pb.CreateDeckDraftRequest) (*pb.CreateDeckDraftResponse, error) {
	res, cerr := h.s.Decks.CreateDeckDraft(requestContext(ctx))
	if cerr.IsNotEmpty() {
		return nil, toStatus(cerr)
	}
	return &pb.CreateDeckDraftResponse{Deck: deckToPB(res.Deck), Version: deckVersionToPB(res.Version)}, nil
}

func (h *KnowledgeHandler) UpdateDeckDraft(ctx context.Context, req *pb.UpdateDeckDraftRequest) (*pb.UpdateDeckDraftResponse, error) {
	res, cerr := h.s.Decks.UpdateDeckDraft(requestContext(ctx), req.GetDeckId(), &service.DeckDraftContent{
		Title: req.GetTitle(), Cards: cardRefsFromPB(req.GetCards()), Tags: req.GetTags(),
		Checks: checksFromPB(req.GetChecks()), Generation: generationFromPB(req.GetGeneration()),
		CoverAssetID: req.GetCoverAssetId(),
	})
	if cerr.IsNotEmpty() {
		return nil, toStatus(cerr)
	}
	return &pb.UpdateDeckDraftResponse{Deck: deckToPB(res.Deck), Version: deckVersionToPB(res.Version)}, nil
}

func (h *KnowledgeHandler) GetDeck(ctx context.Context, req *pb.GetDeckRequest) (*pb.GetDeckResponse, error) {
	res, cerr := h.s.Decks.GetDeck(requestContext(ctx), req.GetDeckId())
	if cerr.IsNotEmpty() {
		return nil, toStatus(cerr)
	}
	return &pb.GetDeckResponse{Deck: deckToPB(res.Deck), Versions: deckVersionsToPB(res.Versions)}, nil
}

func (h *KnowledgeHandler) ValidateDeck(ctx context.Context, req *pb.ValidateDeckRequest) (*pb.ValidateDeckResponse, error) {
	res, cerr := h.s.Decks.ValidateDeck(requestContext(ctx), req.GetDeckId(), int(req.GetVersion()))
	if cerr.IsNotEmpty() {
		return nil, toStatus(cerr)
	}
	return &pb.ValidateDeckResponse{Errors: res.Errors, ClosureGaps: closureGapsToPB(res.ClosureGaps)}, nil
}

// ---------------------------------------------------------------------------
// Tracks
// ---------------------------------------------------------------------------

func (h *KnowledgeHandler) CreateTrackDraft(ctx context.Context, _ *pb.CreateTrackDraftRequest) (*pb.CreateTrackDraftResponse, error) {
	res, cerr := h.s.Tracks.CreateTrackDraft(requestContext(ctx))
	if cerr.IsNotEmpty() {
		return nil, toStatus(cerr)
	}
	return &pb.CreateTrackDraftResponse{Track: trackToPB(res.Track), Version: trackVersionToPB(res.Version)}, nil
}

func (h *KnowledgeHandler) UpdateTrackDraft(ctx context.Context, req *pb.UpdateTrackDraftRequest) (*pb.UpdateTrackDraftResponse, error) {
	res, cerr := h.s.Tracks.UpdateTrackDraft(requestContext(ctx), req.GetTrackId(), &service.TrackDraftContent{
		Title: req.GetTitle(), Steps: trackStepsFromPB(req.GetSteps()),
	})
	if cerr.IsNotEmpty() {
		return nil, toStatus(cerr)
	}
	return &pb.UpdateTrackDraftResponse{Track: trackToPB(res.Track), Version: trackVersionToPB(res.Version)}, nil
}

func (h *KnowledgeHandler) GetTrack(ctx context.Context, req *pb.GetTrackRequest) (*pb.GetTrackResponse, error) {
	res, cerr := h.s.Tracks.GetTrack(requestContext(ctx), req.GetTrackId())
	if cerr.IsNotEmpty() {
		return nil, toStatus(cerr)
	}
	return &pb.GetTrackResponse{Track: trackToPB(res.Track), Versions: trackVersionsToPB(res.Versions)}, nil
}

func (h *KnowledgeHandler) ValidateTrack(ctx context.Context, req *pb.ValidateTrackRequest) (*pb.ValidateTrackResponse, error) {
	res, cerr := h.s.Tracks.ValidateTrack(requestContext(ctx), req.GetTrackId(), int(req.GetVersion()))
	if cerr.IsNotEmpty() {
		return nil, toStatus(cerr)
	}
	return &pb.ValidateTrackResponse{Errors: res.Errors}, nil
}

// ---------------------------------------------------------------------------
// Relations
// ---------------------------------------------------------------------------

func (h *KnowledgeHandler) AddRelation(ctx context.Context, req *pb.AddRelationRequest) (*pb.AddRelationResponse, error) {
	rel, cerr := h.s.Relations.AddRelation(requestContext(ctx), &service.AddRelationRequest{
		From: nodeFromPB(req.GetFrom()), To: nodeFromPB(req.GetTo()), Type: relationTypeFromPB[req.GetType()], Data: req.GetData(),
	})
	if cerr.IsNotEmpty() {
		return nil, toStatus(cerr)
	}
	return &pb.AddRelationResponse{Relation: relationToPB(rel)}, nil
}

func (h *KnowledgeHandler) RemoveRelation(ctx context.Context, req *pb.RemoveRelationRequest) (*pb.RemoveRelationResponse, error) {
	if cerr := h.s.Relations.RemoveRelation(requestContext(ctx), req.GetRelationId()); cerr.IsNotEmpty() {
		return nil, toStatus(cerr)
	}
	return &pb.RemoveRelationResponse{}, nil
}

// ---------------------------------------------------------------------------
// Publishing
// ---------------------------------------------------------------------------

func (h *KnowledgeHandler) Submit(ctx context.Context, req *pb.SubmitRequest) (*pb.SubmitResponse, error) {
	res, cerr := h.s.Publishing.Submit(requestContext(ctx), &service.SubmitRequest{
		Kind: subjectKindFromPB[req.GetKind()], ID: req.GetId(), RelationIDs: req.GetRelationIds(),
	})
	if cerr.IsNotEmpty() {
		return nil, toStatus(cerr)
	}
	return &pb.SubmitResponse{Versions: versionRefsToPB(res.Versions), RelationIds: res.RelationIDs, ClosureGaps: closureGapsToPB(res.ClosureGaps)}, nil
}

// ApplyDecision is called by the Review service. The gateway must never expose
// it to creators.
func (h *KnowledgeHandler) ApplyDecision(ctx context.Context, req *pb.ApplyDecisionRequest) (*pb.ApplyDecisionResponse, error) {
	cerr := h.s.Publishing.ApplyDecision(requestContext(ctx), &service.ApplyDecisionRequest{
		Outcome: outcomeFromPB[req.GetOutcome()], Versions: versionRefsFromPB(req.GetVersions()),
		RelationIDs: req.GetRelationIds(), DecidedAt: req.GetDecidedAt(),
	})
	if cerr.IsNotEmpty() {
		return nil, toStatus(cerr)
	}
	return &pb.ApplyDecisionResponse{}, nil
}

// ---------------------------------------------------------------------------
// Reading
// ---------------------------------------------------------------------------

func (h *KnowledgeHandler) GetPublishedDeck(ctx context.Context, req *pb.GetPublishedDeckRequest) (*pb.GetPublishedDeckResponse, error) {
	res, cerr := h.s.Reading.GetPublishedDeck(requestContext(ctx), req.GetDeckId())
	if cerr.IsNotEmpty() {
		return nil, toStatus(cerr)
	}
	further := make([]*pb.FurtherReading, len(res.FurtherReading))
	for i, f := range res.FurtherReading {
		further[i] = &pb.FurtherReading{CardId: f.CardID, DeckId: f.DeckID, DeckTitle: f.DeckTitle}
	}
	return &pb.GetPublishedDeckResponse{Deck: deckVersionToPB(res.Deck), Cards: cardVersionsToPB(res.Cards), Stats: deckStatsToPB(res.Stats), FurtherReading: further, Audio: cardAudiosToPB(res.Audio)}, nil
}

func (h *KnowledgeHandler) GetPublishedTrack(ctx context.Context, req *pb.GetPublishedTrackRequest) (*pb.GetPublishedTrackResponse, error) {
	res, cerr := h.s.Reading.GetPublishedTrack(requestContext(ctx), req.GetTrackId())
	if cerr.IsNotEmpty() {
		return nil, toStatus(cerr)
	}
	return &pb.GetPublishedTrackResponse{Track: trackVersionToPB(res.Track), Steps: publishedTrackStepsToPB(res.Steps), Stats: trackStatsToPB(res.Stats)}, nil
}

func (h *KnowledgeHandler) ListPublishedTracks(ctx context.Context, _ *pb.ListPublishedTracksRequest) (*pb.ListPublishedTracksResponse, error) {
	res, cerr := h.s.Reading.ListPublishedTracks(requestContext(ctx))
	if cerr.IsNotEmpty() {
		return nil, toStatus(cerr)
	}
	out := make([]*pb.PublishedTrackSummary, len(res))
	for i, t := range res {
		out[i] = trackSummaryToPB(t)
	}
	return &pb.ListPublishedTracksResponse{Tracks: out}, nil
}

func (h *KnowledgeHandler) ListPublishedDecks(ctx context.Context, req *pb.ListPublishedDecksRequest) (*pb.ListPublishedDecksResponse, error) {
	decks, cerr := h.s.Reading.ListPublishedDecks(requestContext(ctx), req.GetTag())
	if cerr.IsNotEmpty() {
		return nil, toStatus(cerr)
	}
	return &pb.ListPublishedDecksResponse{Decks: deckSummariesToPB(decks)}, nil
}

func (h *KnowledgeHandler) GetMediaURLs(ctx context.Context, req *pb.GetMediaURLsRequest) (*pb.GetMediaURLsResponse, error) {
	res, cerr := h.s.Assets.GetMediaURLs(requestContext(ctx), req.GetAssetIds())
	if cerr.IsNotEmpty() {
		return nil, toStatus(cerr)
	}
	return &pb.GetMediaURLsResponse{Urls: res.URLs, ExpiresAt: res.ExpiresAt}, nil
}

func (h *KnowledgeHandler) SetCardAudio(ctx context.Context, req *pb.SetCardAudioRequest) (*pb.SetCardAudioResponse, error) {
	res, cerr := h.s.Audio.SetCardAudio(requestContext(ctx), &service.SetCardAudioRequest{
		CardID: req.GetCardId(), Version: int(req.GetVersion()), Voice: req.GetVoice(), AssetID: req.GetAssetId(), DurationMs: req.GetDurationMs(),
	})
	if cerr.IsNotEmpty() {
		return nil, toStatus(cerr)
	}
	return &pb.SetCardAudioResponse{Audio: cardAudioToPB(res)}, nil
}
