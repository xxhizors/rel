package domain

import (
	"errors"
	"fmt"
)

// Card is the identity of one idea. Its content lives in card versions.
type Card struct {
	ID        string `json:"id" bson:"id"`
	AuthorID  string `json:"authorId" bson:"authorId"`
	CreatedAt int64  `json:"createdAt" bson:"createdAt"`
}

func (c *Card) Validate() error {
	if c.ID == "" {
		return errors.New("card: id is required")
	}
	if c.AuthorID == "" {
		return fmt.Errorf("card %s: author id is required", c.ID)
	}
	return nil
}

// CardVersion is one snapshot of a card's content. Versions start at 1 and are
// immutable once published.
type CardVersion struct {
	CardID      string        `json:"cardId" bson:"cardId"`
	Version     int           `json:"version" bson:"version"`
	Status      VersionStatus `json:"status" bson:"status"`
	ContentHash string        `json:"contentHash,omitempty" bson:"contentHash,omitempty"`
	MediaItems  []*MediaItem  `json:"mediaItems" bson:"mediaItems"`
	Tags        []string      `json:"tags" bson:"tags"`
	// Provenance is nil when nothing is recorded about where the content came
	// from.
	Provenance *Provenance `json:"provenance,omitempty" bson:"provenance,omitempty"`
	// TimeOverrideSeconds is the creator's own estimate of the card's time; 0
	// means not set, and the time is estimated from the media items.
	TimeOverrideSeconds int `json:"timeOverrideSeconds,omitempty" bson:"timeOverrideSeconds,omitempty"`
	// Checks recall this card's idea. They travel with the card into every
	// deck that reuses it and are offered at that deck's end.
	Checks []*Check `json:"checks,omitempty" bson:"checks,omitempty"`
	// Narration is the card written to be heard: plain text a voice reads
	// when the deck is listened to instead of read. It is content (reviewed,
	// hashed); the recordings of it are CardAudio. Empty means none yet.
	Narration   string `json:"narration,omitempty" bson:"narration,omitempty"`
	CreatedBy   string `json:"createdBy" bson:"createdBy"`
	CreatedAt   int64  `json:"createdAt" bson:"createdAt"`
	PublishedAt int64  `json:"publishedAt,omitempty" bson:"publishedAt,omitempty"`
}

// Ref returns the pinned reference to this version.
func (v *CardVersion) Ref() CardRef {
	return CardRef{CardID: v.CardID, Version: v.Version}
}

// ValidateDraft checks what every saved draft must satisfy: identity, a
// version >= 1, a known status, and well-formed structure. Content may be
// missing or incomplete (no media yet, missing text equivalents).
func (v *CardVersion) ValidateDraft() error {
	if v.CardID == "" {
		return errors.New("card version: card id is required")
	}
	if v.Version < 1 {
		return fmt.Errorf("card %s: version must be >= 1", v.CardID)
	}
	if !v.Status.IsValid() {
		return fmt.Errorf("card %s v%d: unknown status %q", v.CardID, v.Version, v.Status)
	}
	if v.Status != StatusDraft && v.ContentHash == "" {
		return fmt.Errorf("card %s v%d: a %s version needs a content hash", v.CardID, v.Version, v.Status)
	}
	ids := make(map[string]bool, len(v.MediaItems))
	for i, m := range v.MediaItems {
		if m == nil {
			return fmt.Errorf("card %s v%d: media item %d is missing", v.CardID, v.Version, i)
		}
		if err := m.ValidateDraft(); err != nil {
			return fmt.Errorf("card %s v%d: %w", v.CardID, v.Version, err)
		}
		if ids[m.ID] {
			return fmt.Errorf("card %s v%d: media item id %s appears more than once", v.CardID, v.Version, m.ID)
		}
		ids[m.ID] = true
	}
	if err := v.Provenance.validateDraft(); err != nil {
		return fmt.Errorf("card %s v%d: %w", v.CardID, v.Version, err)
	}
	if err := validateTimeOverride(v.TimeOverrideSeconds); err != nil {
		return fmt.Errorf("card %s v%d: %w", v.CardID, v.Version, err)
	}
	if err := validateNarration(v.Narration); err != nil {
		return fmt.Errorf("card %s v%d: %w", v.CardID, v.Version, err)
	}
	return nil
}

// Validate checks that the version is ready for review: everything
// ValidateDraft checks, plus complete content in every media item. Tags are checked against the
// tag list separately with ValidateTags.
func (v *CardVersion) Validate() error {
	if err := v.ValidateDraft(); err != nil {
		return err
	}
	if len(v.MediaItems) == 0 {
		return fmt.Errorf("card %s v%d: at least one media item is required", v.CardID, v.Version)
	}
	for _, m := range v.MediaItems {
		if err := m.Validate(); err != nil {
			return fmt.Errorf("card %s v%d: %w", v.CardID, v.Version, err)
		}
	}
	if err := v.Provenance.validate(); err != nil {
		return fmt.Errorf("card %s v%d: %w", v.CardID, v.Version, err)
	}
	if err := validateChecks(v.Checks); err != nil {
		return fmt.Errorf("card %s v%d: %w", v.CardID, v.Version, err)
	}
	return nil
}
