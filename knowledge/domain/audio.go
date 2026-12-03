package domain

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"
)

// maxNarrationRunes bounds a card's narration: a card is about a minute read,
// and spoken it rarely needs more than about 300 words.
const maxNarrationRunes = 4000

func validateNarration(s string) error {
	if utf8.RuneCountInString(s) > maxNarrationRunes {
		return fmt.Errorf("narration is longer than %d characters", maxNarrationRunes)
	}
	return nil
}

// NarrationHash fingerprints narration text, so a recording can say exactly
// which words it is of. Surrounding whitespace is not part of the words.
func NarrationHash(narration string) string {
	sum := sha256.Sum256([]byte(strings.TrimSpace(narration)))
	return hashPrefix + hex.EncodeToString(sum[:])
}

// CardAudio is one recording of a card version's narration, in one voice.
// It is derived, not authored: it only renders words that were reviewed with
// the card, so it is not reviewed itself and can be made again at any time
// (a better voice, a fixed recording) without a new card version.
type CardAudio struct {
	// ID is CardAudioID(CardID, Version, Voice): one recording per voice.
	ID      string `json:"id" bson:"id"`
	CardID  string `json:"cardId" bson:"cardId"`
	Version int    `json:"version" bson:"version"`
	// Voice names what spoke it, e.g. "macos-say:Samantha".
	Voice string `json:"voice" bson:"voice"`
	// NarrationHash is the NarrationHash of the words recorded. A recording
	// whose hash no longer matches its version's narration is never played.
	NarrationHash string `json:"narrationHash" bson:"narrationHash"`
	AssetID       string `json:"assetId" bson:"assetId"`
	DurationMs    int64  `json:"durationMs" bson:"durationMs"`
	CreatedBy     string `json:"createdBy" bson:"createdBy"`
	CreatedAt     int64  `json:"createdAt" bson:"createdAt"`
}

// CardAudioID is the id of a card version's recording in one voice.
func CardAudioID(cardID string, version int, voice string) string {
	return fmt.Sprintf("%s:v%d:%s", cardID, version, voice)
}

func (a *CardAudio) Validate() error {
	switch {
	case a.CardID == "":
		return errors.New("card audio: card id is required")
	case a.Version < 1:
		return fmt.Errorf("card audio %s: version must be >= 1", a.CardID)
	case strings.TrimSpace(a.Voice) == "":
		return fmt.Errorf("card audio %s v%d: voice is required", a.CardID, a.Version)
	case a.ID != CardAudioID(a.CardID, a.Version, a.Voice):
		return fmt.Errorf("card audio %s v%d: id must be %q", a.CardID, a.Version, CardAudioID(a.CardID, a.Version, a.Voice))
	case !strings.HasPrefix(a.NarrationHash, hashPrefix):
		return fmt.Errorf("card audio %s v%d: narration hash is required", a.CardID, a.Version)
	case a.AssetID == "":
		return fmt.Errorf("card audio %s v%d: asset id is required", a.CardID, a.Version)
	case a.DurationMs <= 0:
		return fmt.Errorf("card audio %s v%d: duration must be > 0", a.CardID, a.Version)
	case a.CreatedBy == "":
		return fmt.Errorf("card audio %s v%d: creator is required", a.CardID, a.Version)
	}
	return nil
}

// Records reports whether a is a recording of this version's current
// narration: same card, same version, same words.
func (v *CardVersion) Records(a *CardAudio) bool {
	return a != nil && v.Narration != "" && a.CardID == v.CardID && a.Version == v.Version &&
		a.NarrationHash == NarrationHash(v.Narration)
}
