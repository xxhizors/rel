package domain

import (
	"encoding/json"
	"strings"
	"testing"
)

const shaA = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"

func TestMediaAssetValidate(t *testing.T) {
	valid := func() MediaAsset {
		return MediaAsset{ID: "a1", Type: MediaImage, StorageKey: "assets/a1", MimeType: "image/png", SizeBytes: 10, SHA256: shaA, UploadedBy: "u1", CreatedAt: 1}
	}
	tests := []struct {
		name    string
		mutate  func(*MediaAsset)
		wantErr bool
	}{
		{"valid", func(*MediaAsset) {}, false},
		{"text is not an asset type", func(a *MediaAsset) { a.Type = MediaText }, true},
		{"unknown type", func(a *MediaAsset) { a.Type = "gif" }, true},
		{"missing storage key", func(a *MediaAsset) { a.StorageKey = "" }, true},
		{"missing mime type", func(a *MediaAsset) { a.MimeType = " " }, true},
		{"zero size", func(a *MediaAsset) { a.SizeBytes = 0 }, true},
		{"short sha", func(a *MediaAsset) { a.SHA256 = "abc" }, true},
		{"uppercase sha", func(a *MediaAsset) { a.SHA256 = strings.ToUpper(shaA) }, true},
		{"missing uploader", func(a *MediaAsset) { a.UploadedBy = "" }, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			a := valid()
			tt.mutate(&a)
			if err := a.Validate(); (err != nil) != tt.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func hashCard() *CardVersion {
	return &CardVersion{
		CardID: "c1", Version: 1, Status: StatusDraft, Tags: []string{"raft", "cap"},
		MediaItems: []*MediaItem{
			{ID: "t1", Type: MediaText, Text: &TextContent{Markdown: "an idea"}},
			{ID: "i1", Type: MediaImage, Image: &ImageContent{AssetID: "a1", Alt: "a diagram"}},
		},
	}
}

// mustHash returns a function that fails the test on a hashing error and checks
// the hash format, so it can wrap a two-value call: mustHash(t)(CardContentHash(...)).
func mustHash(t *testing.T) func(string, error) string {
	t.Helper()
	return func(h string, err error) string {
		t.Helper()
		if err != nil {
			t.Fatalf("hash: %v", err)
		}
		if !strings.HasPrefix(h, "sha256:") || len(h) != len("sha256:")+64 {
			t.Fatalf("unexpected hash format %q", h)
		}
		return h
	}
}

func TestCardContentHash(t *testing.T) {
	assets := map[string]string{"a1": shaA}
	base := mustHash(t)(CardContentHash(hashCard(), assets))

	same := hashCard()
	same.Status, same.Version, same.CreatedAt, same.PublishedAt = StatusPublished, 7, 99, 100
	if got := mustHash(t)(CardContentHash(same, assets)); got != base {
		t.Fatal("status, version and timestamps must not change the hash")
	}

	reordered := hashCard()
	reordered.Tags = []string{"cap", "raft"}
	if got := mustHash(t)(CardContentHash(reordered, assets)); got != base {
		t.Fatal("tag order must not change the hash")
	}

	changes := map[string]func(*CardVersion, map[string]string){
		"text":     func(v *CardVersion, _ map[string]string) { v.MediaItems[0].Text.Markdown = "another idea" },
		"alt text": func(v *CardVersion, _ map[string]string) { v.MediaItems[1].Image.Alt = "a chart" },
		"media order": func(v *CardVersion, _ map[string]string) {
			v.MediaItems[0], v.MediaItems[1] = v.MediaItems[1], v.MediaItems[0]
		},
		"asset file": func(_ *CardVersion, a map[string]string) { a["a1"] = strings.Repeat("b", 64) },
		"tags":       func(v *CardVersion, _ map[string]string) { v.Tags = []string{"raft"} },
	}
	for name, change := range changes {
		t.Run(name, func(t *testing.T) {
			v, a := hashCard(), map[string]string{"a1": shaA}
			change(v, a)
			if got := mustHash(t)(CardContentHash(v, a)); got == base {
				t.Fatalf("changing %s must change the hash", name)
			}
		})
	}

	if _, err := CardContentHash(hashCard(), map[string]string{}); err == nil {
		t.Fatal("missing asset sha must be an error")
	}
}

func hashDeck() (*DeckVersion, map[CardRef]string) {
	v := &DeckVersion{
		DeckID: "d1", Version: 1, Status: StatusDraft, Title: "Replication", Tags: []string{"raft"},
		Cards:  []CardRef{{CardID: "c1", Version: 1}, {CardID: "c2", Version: 2}},
		Checks: []*Check{{ID: "k1", Prompt: "Why?", Answer: "Because"}},
	}
	return v, map[CardRef]string{{CardID: "c1", Version: 1}: "sha256:one", {CardID: "c2", Version: 2}: "sha256:two"}
}

func TestDeckContentHash(t *testing.T) {
	v, cards := hashDeck()
	base := mustHash(t)(DeckContentHash(v, cards, nil))

	published, _ := hashDeck()
	published.Status, published.PublishedAt = StatusPublished, 50
	if got := mustHash(t)(DeckContentHash(published, cards, nil)); got != base {
		t.Fatal("status and timestamps must not change the hash")
	}

	changes := map[string]func(*DeckVersion, map[CardRef]string){
		"title":        func(v *DeckVersion, _ map[CardRef]string) { v.Title = "Consensus" },
		"card order":   func(v *DeckVersion, _ map[CardRef]string) { v.Cards[0], v.Cards[1] = v.Cards[1], v.Cards[0] },
		"pinned card":  func(_ *DeckVersion, c map[CardRef]string) { c[CardRef{CardID: "c1", Version: 1}] = "sha256:changed" },
		"check answer": func(v *DeckVersion, _ map[CardRef]string) { v.Checks[0].Answer = "Other" },
	}
	for name, change := range changes {
		t.Run(name, func(t *testing.T) {
			v, c := hashDeck()
			change(v, c)
			if got := mustHash(t)(DeckContentHash(v, c, nil)); got == base {
				t.Fatalf("changing %s must change the hash", name)
			}
		})
	}

	if _, err := DeckContentHash(v, map[CardRef]string{}, nil); err == nil {
		t.Fatal("missing card hash must be an error")
	}
}

func TestTrackContentHash(t *testing.T) {
	v := &TrackVersion{TrackID: "t1", Version: 1, Status: StatusDraft, Title: "Distributed systems", Steps: []TrackStep{DeckStep("d1"), DeckStep("d2")}}
	base := mustHash(t)(TrackContentHash(v))
	v.Status = StatusPublished
	if got := mustHash(t)(TrackContentHash(v)); got != base {
		t.Fatal("status must not change the hash")
	}
	v.Steps = []TrackStep{DeckStep("d2"), DeckStep("d1")}
	if got := mustHash(t)(TrackContentHash(v)); got == base {
		t.Fatal("deck order must change the hash")
	}
}

func TestDeckCoverIsContent(t *testing.T) {
	cards := map[CardRef]string{{CardID: "c1", Version: 1}: "sha256:c1"}
	v := &DeckVersion{DeckID: "d1", Version: 1, Title: "T", Cards: []CardRef{{CardID: "c1", Version: 1}}}
	without := mustHash(t)(DeckContentHash(v, cards, nil))
	v.CoverAssetID = "a1"
	if _, err := DeckContentHash(v, cards, nil); err == nil {
		t.Fatal("a cover without its file's SHA-256 cannot be hashed")
	}
	a := mustHash(t)(DeckContentHash(v, cards, map[string]string{"a1": "aaa"}))
	b := mustHash(t)(DeckContentHash(v, cards, map[string]string{"a1": "bbb"}))
	if a == without || a == b {
		t.Fatal("the cover's file is part of the deck's content")
	}
	if got := v.Assets(); len(got) != 1 || got[0] != (AssetUse{AssetID: "a1", Type: MediaImage}) {
		t.Fatalf("the cover must be an image: %v", got)
	}
}

func TestMediaCreditIsContent(t *testing.T) {
	assets := map[string]string{"a1": shaA}
	card := func(credit string) *CardVersion {
		return &CardVersion{CardID: "c1", Version: 1, MediaItems: []*MediaItem{
			{ID: "i1", Type: MediaImage, Image: &ImageContent{AssetID: "a1", Alt: "A portrait", Credit: credit}},
		}}
	}
	none := mustHash(t)(CardContentHash(card(""), assets))
	if got := mustHash(t)(CardContentHash(card("Wikimedia Commons, public domain"), assets)); got == none {
		t.Fatal("a credit is part of the content: changing it must change the hash")
	}
	// Hash input for an image without a credit is unchanged, so cards
	// published before credits existed keep their hashes.
	in, err := (&ImageContent{AssetID: "a1", Alt: "A portrait"}).hashInput(assets)
	if err != nil {
		t.Fatal(err)
	}
	if b, _ := json.Marshal(in); strings.Contains(string(b), "credit") {
		t.Fatalf("an empty credit is left out of the hash input: %s", b)
	}
}
