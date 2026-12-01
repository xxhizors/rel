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

type mediaHashInput struct {
	Type           MediaType `json:"type"`
	Text           string    `json:"text,omitempty"`
	AssetSHA256    string    `json:"assetSha256,omitempty"`
	TextEquivalent string    `json:"textEquivalent,omitempty"`
}

type citationHashInput struct {
	SourceID  string `json:"sourceId,omitempty"`
	SourceURL string `json:"sourceUrl,omitempty"`
	Locator   string `json:"locator,omitempty"`
	Excerpt   string `json:"excerpt,omitempty"`
}

// CardContentHash fingerprints a card version's media items, tags and
// citations. Each non-text item is represented by its asset's SHA-256 (looked
// up in assetSHA by asset id), so the hash also covers the media files
// themselves.
func CardContentHash(v *CardVersion, assetSHA map[string]string) (string, error) {
	media := make([]mediaHashInput, len(v.MediaItems))
	for i, m := range v.MediaItems {
		if m == nil {
			return "", fmt.Errorf("card %s v%d: media item %d is missing", v.CardID, v.Version, i)
		}
		in := mediaHashInput{Type: m.Type, Text: m.Text, TextEquivalent: m.TextEquivalent}
		if m.Type != MediaText {
			sha, ok := assetSHA[m.AssetID]
			if !ok || sha == "" {
				return "", fmt.Errorf("card %s v%d: no sha256 for asset %q", v.CardID, v.Version, m.AssetID)
			}
			in.AssetSHA256 = sha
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
	return hashJSON(struct {
		Media     []mediaHashInput    `json:"media"`
		Tags      []string            `json:"tags"`
		Citations []citationHashInput `json:"citations"`
	}{media, sortedCopy(v.Tags), citations})
}

type cardHashInput struct {
	CardID      string `json:"cardId"`
	Version     int    `json:"version"`
	ContentHash string `json:"contentHash"`
}

// DeckContentHash fingerprints a deck version's title, tags, checks and cards.
// Each pinned card is represented together with that card version's content
// hash (looked up in cardHashes), so the deck hash covers every card in it.
func DeckContentHash(v *DeckVersion, cardHashes map[CardRef]string) (string, error) {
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
	return hashJSON(struct {
		Title  string          `json:"title"`
		Tags   []string        `json:"tags"`
		Checks []*Check        `json:"checks"`
		Cards  []cardHashInput `json:"cards"`
	}{v.Title, sortedCopy(v.Tags), checks, cards})
}

// TrackContentHash fingerprints a track version's title and decks in order.
func TrackContentHash(v *TrackVersion) (string, error) {
	decks := v.DeckIDs
	if decks == nil {
		decks = []string{}
	}
	return hashJSON(struct {
		Title   string   `json:"title"`
		DeckIDs []string `json:"deckIds"`
	}{v.Title, decks})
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
