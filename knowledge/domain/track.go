package domain

import (
	"errors"
	"fmt"
	"strings"
)

// Track is the identity of a named sequence of decks. Its content lives in
// track versions, which are reviewed like decks.
type Track struct {
	ID        string `json:"id" bson:"id"`
	AuthorID  string `json:"authorId" bson:"authorId"`
	CreatedAt int64  `json:"createdAt" bson:"createdAt"`
}

func (t *Track) Validate() error {
	if t.ID == "" {
		return errors.New("track: id is required")
	}
	if t.AuthorID == "" {
		return fmt.Errorf("track %s: author id is required", t.ID)
	}
	return nil
}

// TrackVersion is one snapshot of a track: its title and its decks in order.
// Decks are referenced by id, not pinned: each deck version is itself reviewed,
// and learners always start the latest published version of a deck.
type TrackVersion struct {
	TrackID     string        `json:"trackId" bson:"trackId"`
	Version     int           `json:"version" bson:"version"`
	Status      VersionStatus `json:"status" bson:"status"`
	ContentHash string        `json:"contentHash,omitempty" bson:"contentHash,omitempty"`
	Title       string        `json:"title" bson:"title"`
	DeckIDs     []string      `json:"deckIds" bson:"deckIds"`
	CreatedBy   string        `json:"createdBy" bson:"createdBy"`
	CreatedAt   int64         `json:"createdAt" bson:"createdAt"`
	PublishedAt int64         `json:"publishedAt,omitempty" bson:"publishedAt,omitempty"`
}

// ValidateDraft checks what every saved draft must satisfy: identity, a
// version >= 1, a known status, and no empty deck ids. The title and decks may
// be missing.
func (v *TrackVersion) ValidateDraft() error {
	if v.TrackID == "" {
		return errors.New("track version: track id is required")
	}
	if v.Version < 1 {
		return fmt.Errorf("track %s: version must be >= 1", v.TrackID)
	}
	if !v.Status.IsValid() {
		return fmt.Errorf("track %s v%d: unknown status %q", v.TrackID, v.Version, v.Status)
	}
	if v.Status != StatusDraft && v.ContentHash == "" {
		return fmt.Errorf("track %s v%d: a %s version needs a content hash", v.TrackID, v.Version, v.Status)
	}
	for _, id := range v.DeckIDs {
		if id == "" {
			return fmt.Errorf("track %s v%d: deck id is required", v.TrackID, v.Version)
		}
	}
	return nil
}

// Validate checks that the version is ready for review: everything
// ValidateDraft checks, plus a title, at least one deck and no repeated
// decks. That each step follows a deck relation is checked separately with
// ValidateTrackSteps.
func (v *TrackVersion) Validate() error {
	if err := v.ValidateDraft(); err != nil {
		return err
	}
	if strings.TrimSpace(v.Title) == "" {
		return fmt.Errorf("track %s v%d: title is required", v.TrackID, v.Version)
	}
	if len(v.DeckIDs) == 0 {
		return fmt.Errorf("track %s v%d: at least one deck is required", v.TrackID, v.Version)
	}
	seen := make(map[string]bool, len(v.DeckIDs))
	for _, id := range v.DeckIDs {
		if seen[id] {
			return fmt.Errorf("track %s v%d: deck %s appears more than once", v.TrackID, v.Version, id)
		}
		seen[id] = true
	}
	return nil
}
