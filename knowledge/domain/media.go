package domain

import (
	"errors"
	"fmt"
	"strings"
)

// MediaType is the kind of content a media item holds.
type MediaType string

const (
	MediaText        MediaType = "text"
	MediaImage       MediaType = "image"
	MediaVideo       MediaType = "video"
	MediaAudio       MediaType = "audio"
	MediaInteractive MediaType = "interactive"
)

func (t MediaType) IsValid() bool {
	switch t {
	case MediaText, MediaImage, MediaVideo, MediaAudio, MediaInteractive:
		return true
	default:
		return false
	}
}

// MediaItem is one piece of content inside a card. A text item carries its
// text inline; every other type references a media asset by id and must carry a
// short text equivalent (transcript, caption or alt text).
type MediaItem struct {
	Type           MediaType `json:"type" bson:"type"`
	Text           string    `json:"text,omitempty" bson:"text,omitempty"`
	AssetID        string    `json:"assetId,omitempty" bson:"assetId,omitempty"`
	TextEquivalent string    `json:"textEquivalent,omitempty" bson:"textEquivalent,omitempty"`
}

func (m *MediaItem) Validate() error {
	if !m.Type.IsValid() {
		return fmt.Errorf("media item: unknown type %q", m.Type)
	}
	if m.Type == MediaText {
		if strings.TrimSpace(m.Text) == "" {
			return errors.New("text media item: text is required")
		}
		return nil
	}
	if strings.TrimSpace(m.AssetID) == "" {
		return fmt.Errorf("%s media item: asset id is required", m.Type)
	}
	if strings.TrimSpace(m.TextEquivalent) == "" {
		return fmt.Errorf("%s media item: text equivalent is required", m.Type)
	}
	return nil
}
