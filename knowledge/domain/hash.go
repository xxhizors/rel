package domain

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"slices"
)

// Content hashes fingerprint what a version says, so Review can record the
// hash it approved and readers can check they got exactly that. A hash covers
// content only, never status or timestamps, so publishing does not change it.
//
// Each hash is "sha256:" followed by the hex digest of a canonical JSON
// encoding: struct fields in a fixed order, tags sorted (their order carries no
// meaning), everything else in its given order.
//
// A card hash includes its citations (what the content is based on was
// verified too), but not a citation's display title. Generation (Auto and its
// metadata) is never hashed: it describes how content was made, not what it
// says.

const hashPrefix = "sha256:"

type citationHashInput struct {
	SourceID  string `json:"sourceId,omitempty"`
	SourceURL string `json:"sourceUrl,omitempty"`
	Locator   string `json:"locator,omitempty"`
	Excerpt   string `json:"excerpt,omitempty"`
}

// CardContentHash fingerprints a card version's media items, tags,
// citations, time override, checks and narration. Each non-text item is represented by its asset's SHA-256 (looked
// up in assetSHA by asset id), so the hash also covers the media files
// themselves.
func CardContentHash(v *CardVersion, assetSHA map[string]string) (string, error) {
	// Each media item is hashed through its template: its content fields, with
	// assets replaced by their SHA-256. Item ids are not hashed (they identify,
	// they are not content).
	media := make([]any, len(v.MediaItems))
	for i, m := range v.MediaItems {
		if m == nil {
			return "", fmt.Errorf("card %s v%d: media item %d is missing", v.CardID, v.Version, i)
		}
		in, err := m.hashInput(assetSHA)
		if err != nil {
			return "", fmt.Errorf("card %s v%d: %w", v.CardID, v.Version, err)
		}
		media[i] = in
	}
	citations := []citationHashInput{}
	if v.Provenance != nil {
		for _, c := range v.Provenance.Citations {
			if c == nil {
				continue
			}
			citations = append(citations, citationHashInput{SourceID: c.SourceID, SourceURL: c.SourceURL, Locator: c.Locator, Excerpt: c.Excerpt})
		}
	}
	// The time override, checks and narration reach readers, so they are
	// content.
	// omitempty keeps the hash of cards without them unchanged.
	return hashJSON(struct {
		Media        []any               `json:"media"`
		Tags         []string            `json:"tags"`
		Citations    []citationHashInput `json:"citations"`
		TimeOverride int                 `json:"timeOverrideSeconds,omitempty"`
		Checks       []*Check            `json:"checks,omitempty"`
		Narration    string              `json:"narration,omitempty"`
	}{media, sortedCopy(v.Tags), citations, v.TimeOverrideSeconds, v.Checks, v.Narration})
}

type cardHashInput struct {
	CardID      string `json:"cardId"`
	Version     int    `json:"version"`
	ContentHash string `json:"contentHash"`
}

// DeckContentHash fingerprints a deck version's title, tags, checks, cards
// and cover. The cover is represented by its file's SHA-256 (looked up in
// assetSHA), like card media; omitted when there is none, so hashes of decks
// without a cover are unchanged.
// Each pinned card is represented together with that card version's content
// hash (looked up in cardHashes), so the deck hash covers every card in it.
func DeckContentHash(v *DeckVersion, cardHashes map[CardRef]string, assetSHA map[string]string) (string, error) {
	cards := make([]cardHashInput, len(v.Cards))
	for i, c := range v.Cards {
		h, ok := cardHashes[c]
		if !ok || h == "" {
			return "", fmt.Errorf("deck %s v%d: no content hash for card %s v%d", v.DeckID, v.Version, c.CardID, c.Version)
		}
		cards[i] = cardHashInput{CardID: c.CardID, Version: c.Version, ContentHash: h}
	}
	checks := v.Checks
	if checks == nil {
		checks = []*Check{}
	}
	var cover string
	if v.CoverAssetID != "" {
		var err error
		if cover, err = sha(assetSHA, v.CoverAssetID); err != nil {
			return "", fmt.Errorf("deck %s v%d cover: %w", v.DeckID, v.Version, err)
		}
	}
	return hashJSON(struct {
		Title  string          `json:"title"`
		Tags   []string        `json:"tags"`
		Checks []*Check        `json:"checks"`
		Cards  []cardHashInput `json:"cards"`
		Cover  string          `json:"coverSha256,omitempty"`
	}{v.Title, sortedCopy(v.Tags), checks, cards, cover})
}

// TrackContentHash fingerprints a track version's title and steps in order.
func TrackContentHash(v *TrackVersion) (string, error) {
	steps := v.Steps
	if steps == nil {
		steps = []TrackStep{}
	}
	return hashJSON(struct {
		Title string      `json:"title"`
		Steps []TrackStep `json:"steps"`
	}{v.Title, steps})
}

func sortedCopy(s []string) []string {
	out := slices.Clone(s)
	if out == nil {
		out = []string{}
	}
	slices.Sort(out)
	return out
}

func hashJSON(v any) (string, error) {
	b, err := json.Marshal(v)
	if err != nil {
		return "", fmt.Errorf("hash: %w", err)
	}
	sum := sha256.Sum256(b)
	return hashPrefix + hex.EncodeToString(sum[:]), nil
}
