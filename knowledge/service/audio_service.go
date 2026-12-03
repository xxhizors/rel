package service

import (
	"rel/knowledge/domain"
	"rel/pkg/lib"
)

//go:generate go run github.com/petergtz/pegomock/v4/pegomock generate --output=mock_base_audio_service.go --package=service --self_package=rel/knowledge/service BaseAudioService

// SetCardAudioRequest records a recording of a card version's narration.
type SetCardAudioRequest struct {
	CardID     string
	Version    int
	Voice      string
	AssetID    string
	DurationMs int64
}

// BaseAudioService records recordings of card narration (domain.CardAudio).
type BaseAudioService interface {
	// SetCardAudio records a recording of a published card version's
	// narration, replacing any earlier one in the same voice. Only the card's
	// author may record it, with an audio asset they uploaded.
	SetCardAudio(ctx lib.CustomContext, req *SetCardAudioRequest) (*domain.CardAudio, lib.CustomError)
}

type AudioService struct {
	d *Deps
}

func NewAudioService(d *Deps) *AudioService {
	return &AudioService{d: d}
}

func (s *AudioService) SetCardAudio(ctx lib.CustomContext, req *SetCardAudioRequest) (*domain.CardAudio, lib.CustomError) {
	actorID, cerr := actor(ctx)
	if cerr.IsNotEmpty() {
		return nil, cerr
	}
	if req == nil {
		return nil, invalid(ctx, "request is required")
	}
	card, cerr := s.d.Cards.GetCard(ctx, req.CardID)
	if cerr.IsNotEmpty() {
		return nil, cerr
	}
	if card.AuthorID != actorID {
		return nil, forbidden(ctx, "card "+req.CardID+" belongs to another author")
	}
	v, cerr := s.d.Cards.GetCardVersion(ctx, req.CardID, req.Version)
	if cerr.IsNotEmpty() {
		return nil, cerr
	}
	// Audio renders reviewed words only, so only a published version's
	// narration is recorded.
	if v.Status != domain.StatusPublished {
		return nil, invalid(ctx, "card "+req.CardID+": only a published version's narration is recorded")
	}
	if v.Narration == "" {
		return nil, invalid(ctx, "card "+req.CardID+": this version has no narration to record")
	}
	asset, cerr := s.d.Assets.Get(ctx, req.AssetID)
	if cerr.IsNotEmpty() {
		return nil, cerr
	}
	if asset.Type != domain.MediaAudio {
		return nil, invalid(ctx, "asset "+req.AssetID+" is not audio")
	}
	if asset.UploadedBy != actorID {
		return nil, forbidden(ctx, "asset "+req.AssetID+" was uploaded by someone else")
	}
	audio := &domain.CardAudio{
		ID: domain.CardAudioID(v.CardID, v.Version, req.Voice), CardID: v.CardID, Version: v.Version, Voice: req.Voice,
		NarrationHash: domain.NarrationHash(v.Narration), AssetID: asset.ID, DurationMs: req.DurationMs,
		CreatedBy: actorID, CreatedAt: s.d.Now().Unix(),
	}
	if err := audio.Validate(); err != nil {
		return nil, invalid(ctx, err.Error())
	}
	if cerr := s.d.Audio.Save(ctx, audio); cerr.IsNotEmpty() {
		return nil, cerr
	}
	return audio, lib.EmptyCustomError()
}
