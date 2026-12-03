package domain

import (
	"strings"
	"testing"
)

func validAudio(v *CardVersion) *CardAudio {
	return &CardAudio{
		ID: CardAudioID(v.CardID, v.Version, "macos-say:Samantha"), CardID: v.CardID, Version: v.Version,
		Voice: "macos-say:Samantha", NarrationHash: NarrationHash(v.Narration), AssetID: "a1", DurationMs: 42000, CreatedBy: "u1",
	}
}

func TestCardAudioRecordsOnlyItsOwnWords(t *testing.T) {
	v := &CardVersion{CardID: "c1", Version: 2, Narration: "A model on its own only writes text."}
	a := validAudio(v)
	if err := a.Validate(); err != nil {
		t.Fatalf("valid audio: %v", err)
	}
	if !v.Records(a) {
		t.Error("a recording of the version's narration should match it")
	}
	if !v.Records(&CardAudio{CardID: "c1", Version: 2, NarrationHash: NarrationHash("  " + v.Narration + "\n")}) {
		t.Error("surrounding whitespace is not part of the words")
	}
	edited := &CardVersion{CardID: "c1", Version: 2, Narration: v.Narration + " It cannot act."}
	if edited.Records(a) {
		t.Error("a recording of other words must not match")
	}
	if (&CardVersion{CardID: "c1", Version: 3, Narration: v.Narration}).Records(a) {
		t.Error("a recording of another version must not match")
	}
	if (&CardVersion{CardID: "c1", Version: 2}).Records(a) {
		t.Error("a version without narration has no recording")
	}
}

func TestCardAudioValidate(t *testing.T) {
	v := &CardVersion{CardID: "c1", Version: 1, Narration: "Words."}
	for name, change := range map[string]func(a *CardAudio){
		"no voice":    func(a *CardAudio) { a.Voice = ""; a.ID = CardAudioID("c1", 1, "") },
		"wrong id":    func(a *CardAudio) { a.ID = "other" },
		"no asset":    func(a *CardAudio) { a.AssetID = "" },
		"no duration": func(a *CardAudio) { a.DurationMs = 0 },
		"no hash":     func(a *CardAudio) { a.NarrationHash = "" },
		"no creator":  func(a *CardAudio) { a.CreatedBy = "" },
	} {
		a := validAudio(v)
		change(a)
		if a.Validate() == nil {
			t.Errorf("%s: expected an error", name)
		}
	}
}

func TestNarrationIsContent(t *testing.T) {
	base := &CardVersion{CardID: "c1", Version: 1, MediaItems: []*MediaItem{{ID: "t1", Type: MediaText, Text: &TextContent{Markdown: "## Q?"}}}}
	without, err := CardContentHash(base, nil)
	if err != nil {
		t.Fatal(err)
	}
	with := *base
	with.Narration = "Spoken words."
	h, err := CardContentHash(&with, nil)
	if err != nil {
		t.Fatal(err)
	}
	if h == without {
		t.Error("narration must change the content hash")
	}
	long := *base
	long.Narration = strings.Repeat("a", maxNarrationRunes+1)
	if long.ValidateDraft() == nil {
		t.Error("over-long narration must be refused")
	}
}
