package domain

import (
	"errors"
	"fmt"
	"strings"
)

// MinDeckCards is the smallest number of cards in a deck. Single-card decks
// are allowed.
const MinDeckCards = 1

// CardRef pins one exact card version.
type CardRef struct {
	CardID  string `json:"cardId" bson:"cardId"`
	Version int    `json:"version" bson:"version"`
}

func (r CardRef) Validate() error {
	if r.CardID == "" {
		return errors.New("card ref: card id is required")
	}
	if r.Version < 1 {
		return fmt.Errorf("card ref %s: must pin a version >= 1", r.CardID)
	}
	return nil
}

// Check is one optional question offered at the end of a deck. A card's checks
// recall that card's idea and travel with it into every deck that reuses it; a
// deck's own checks are for synthesis across its cards. Its answer format
// (and how recall is graded) is not decided yet, so it holds only a prompt and
// an answer.
type Check struct {
	ID     string `json:"id" bson:"id"`
	Prompt string `json:"prompt" bson:"prompt"`
	Answer string `json:"answer" bson:"answer"`
}

func (c *Check) Validate() error {
	if c.ID == "" {
		return errors.New("check: id is required")
	}
	if strings.TrimSpace(c.Prompt) == "" {
		return fmt.Errorf("check %s: prompt is required", c.ID)
	}
	if strings.TrimSpace(c.Answer) == "" {
		return fmt.Errorf("check %s: answer is required", c.ID)
	}
	return nil
}

// Deck is the identity of an ordered set of cards. Its content lives in deck
// versions.
type Deck struct {
	ID        string `json:"id" bson:"id"`
	AuthorID  string `json:"authorId" bson:"authorId"`
	CreatedAt int64  `json:"createdAt" bson:"createdAt"`
}

func (d *Deck) Validate() error {
	if d.ID == "" {
		return errors.New("deck: id is required")
	}
	if d.AuthorID == "" {
		return fmt.Errorf("deck %s: author id is required", d.ID)
	}
	return nil
}

// DeckVersion is one snapshot of a deck: its title, its cards in reading order
// (each pinned to an exact version), its tags and its checks. Versions start at
// 1 and are immutable once published.
type DeckVersion struct {
	DeckID      string        `json:"deckId" bson:"deckId"`
	Version     int           `json:"version" bson:"version"`
	Status      VersionStatus `json:"status" bson:"status"`
	ContentHash string        `json:"contentHash,omitempty" bson:"contentHash,omitempty"`
	Title       string        `json:"title" bson:"title"`
	Cards       []CardRef     `json:"cards" bson:"cards"`
	Tags        []string      `json:"tags" bson:"tags"`
	Checks      []*Check      `json:"checks" bson:"checks"`
	// CoverAssetID is the deck's cover image (an image asset), shown on its
	// thumbnail; empty means a generated cover.
	CoverAssetID string `json:"coverAssetId,omitempty" bson:"coverAssetId,omitempty"`
	// Generation says whether a person or AI created the deck; nil means
	// nothing is recorded (treated as created by a person).
	Generation  *Generation `json:"generation,omitempty" bson:"generation,omitempty"`
	CreatedBy   string      `json:"createdBy" bson:"createdBy"`
	CreatedAt   int64       `json:"createdAt" bson:"createdAt"`
	PublishedAt int64       `json:"publishedAt,omitempty" bson:"publishedAt,omitempty"`
}

// Assets lists the stored files the deck itself references (its cover), with
// the type each must be. Its cards' media are checked with the cards.
func (v *DeckVersion) Assets() []AssetUse {
	if v.CoverAssetID == "" {
		return nil
	}
	return []AssetUse{{AssetID: v.CoverAssetID, Type: MediaImage}}
}

// CardIDs returns the deck's card ids in reading order.
func (v *DeckVersion) CardIDs() []string {
	ids := make([]string, len(v.Cards))
	for i, c := range v.Cards {
		ids[i] = c.CardID
	}
	return ids
}

// ValidateDraft checks what every saved draft must satisfy: identity, a
// version >= 1, a known status, and well-formed card references. The title,
// cards and checks may be missing or incomplete.
func (v *DeckVersion) ValidateDraft() error {
	if v.DeckID == "" {
		return errors.New("deck version: deck id is required")
	}
	if v.Version < 1 {
		return fmt.Errorf("deck %s: version must be >= 1", v.DeckID)
	}
	if !v.Status.IsValid() {
		return fmt.Errorf("deck %s v%d: unknown status %q", v.DeckID, v.Version, v.Status)
	}
	if v.Status != StatusDraft && v.ContentHash == "" {
		return fmt.Errorf("deck %s v%d: a %s version needs a content hash", v.DeckID, v.Version, v.Status)
	}
	for _, c := range v.Cards {
		if err := c.Validate(); err != nil {
			return fmt.Errorf("deck %s v%d: %w", v.DeckID, v.Version, err)
		}
	}
	if err := v.Generation.Validate(); err != nil {
		return fmt.Errorf("deck %s v%d: %w", v.DeckID, v.Version, err)
	}
	return nil
}

// Validate checks that the version is ready for review: everything
// ValidateDraft checks, plus a title, enough cards, no repeated cards and
// valid checks. Card order against requires relations is checked separately
// with ValidateDeckOrder; tags with ValidateTags.
func (v *DeckVersion) Validate() error {
	if err := v.ValidateDraft(); err != nil {
		return err
	}
	if strings.TrimSpace(v.Title) == "" {
		return fmt.Errorf("deck %s v%d: title is required", v.DeckID, v.Version)
	}
	if len(v.Cards) < MinDeckCards {
		return fmt.Errorf("deck %s v%d: needs at least %d cards, has %d", v.DeckID, v.Version, MinDeckCards, len(v.Cards))
	}
	seenCards := make(map[string]bool, len(v.Cards))
	for _, c := range v.Cards {
		if seenCards[c.CardID] {
			return fmt.Errorf("deck %s v%d: card %s appears more than once", v.DeckID, v.Version, c.CardID)
		}
		seenCards[c.CardID] = true
	}
	if err := validateChecks(v.Checks); err != nil {
		return fmt.Errorf("deck %s v%d: %w", v.DeckID, v.Version, err)
	}
	return nil
}

// validateChecks checks each check is complete and ids are unique.
func validateChecks(checks []*Check) error {
	seen := make(map[string]bool, len(checks))
	for i, ch := range checks {
		if ch == nil {
			return fmt.Errorf("check %d is missing", i)
		}
		if err := ch.Validate(); err != nil {
			return err
		}
		if seen[ch.ID] {
			return fmt.Errorf("check %s appears more than once", ch.ID)
		}
		seen[ch.ID] = true
	}
	return nil
}
