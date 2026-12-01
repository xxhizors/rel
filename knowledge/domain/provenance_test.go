package domain

import (
	"fmt"
	"strings"
	"testing"
)

func TestCitationValidate(t *testing.T) {
	tests := []struct {
		name    string
		c       Citation
		wantErr bool
	}{
		{"by source id", Citation{SourceID: "s1", Locator: "§2"}, false},
		{"by url only", Citation{SourceURL: "https://x", Locator: "#intro"}, false},
		{"no source", Citation{Locator: "§2"}, true},
		{"no locator", Citation{SourceID: "s1"}, true},
		{"excerpt at the limit", Citation{SourceID: "s1", Locator: "§2", Excerpt: strings.Repeat("é", MaxCitationExcerpt)}, false},
		{"excerpt too long", Citation{SourceID: "s1", Locator: "§2", Excerpt: strings.Repeat("a", MaxCitationExcerpt+1)}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := tt.c.Validate(); (err != nil) != tt.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestGenerationValidate(t *testing.T) {
	many := map[string]string{}
	for i := 0; i <= MaxGenerationKeys; i++ {
		many[fmt.Sprintf("k%d", i)] = "v"
	}
	tests := []struct {
		name    string
		g       *Generation
		wantErr bool
	}{
		{"nil", nil, false},
		{"manual, no metadata", &Generation{}, false},
		{"auto, no metadata", &Generation{Auto: true}, false},
		{"usual keys", &Generation{Metadata: map[string]string{"model": "claude", "specVersion": "3", "proposalId": "p1"}}, false},
		{"too many keys", &Generation{Metadata: many}, true},
		{"empty key", &Generation{Metadata: map[string]string{" ": "v"}}, true},
		{"key too long", &Generation{Metadata: map[string]string{strings.Repeat("k", MaxGenerationKeyLen+1): "v"}}, true},
		{"value too long", &Generation{Metadata: map[string]string{"notes": strings.Repeat("v", MaxGenerationValueLen+1)}}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := tt.g.Validate(); (err != nil) != tt.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestProvenanceInValidation(t *testing.T) {
	card := func(p *Provenance) CardVersion {
		return CardVersion{CardID: "c1", Version: 1, Status: StatusDraft, Provenance: p,
			MediaItems: []*MediaItem{{ID: "t1", Type: MediaText, Text: &TextContent{Markdown: "idea"}}}}
	}
	badMeta := &Generation{Auto: true, Metadata: map[string]string{"": "x"}}
	tests := []struct {
		name      string
		v         CardVersion
		wantDraft bool // ValidateDraft fails
		wantReady bool // Validate fails
	}{
		{"no provenance", card(nil), false, false},
		{"empty provenance", card(&Provenance{}), false, false},
		{"AI-generated without citations is fine", card(&Provenance{Generation: &Generation{Auto: true, Metadata: map[string]string{"model": "m"}}}), false, false},
		{"incomplete citation is fine while drafting", card(&Provenance{Citations: []*Citation{{SourceID: "s1"}}}), false, true},
		{"bad generation metadata fails even as a draft", card(&Provenance{Generation: badMeta}), true, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := tt.v.ValidateDraft(); (err != nil) != tt.wantDraft {
				t.Fatalf("ValidateDraft err = %v, want failure %v", err, tt.wantDraft)
			}
			if err := tt.v.Validate(); (err != nil) != tt.wantReady {
				t.Fatalf("Validate err = %v, want failure %v", err, tt.wantReady)
			}
		})
	}

	deck := DeckVersion{DeckID: "d1", Version: 1, Status: StatusDraft, Generation: badMeta}
	if deck.ValidateDraft() == nil {
		t.Fatal("deck generation metadata must be validated")
	}
}

func TestCardHashCoversCitationsButNotGeneration(t *testing.T) {
	base := CardVersion{CardID: "c1", Version: 1, MediaItems: []*MediaItem{{ID: "t1", Type: MediaText, Text: &TextContent{Markdown: "idea"}}},
		Provenance: &Provenance{Citations: []*Citation{{SourceID: "s1", SourceTitle: "Raft paper", Locator: "§5"}}}}
	h := func(v CardVersion) string {
		t.Helper()
		out, err := CardContentHash(&v, nil)
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	want := h(base)

	withGen := base
	withGen.Provenance = &Provenance{Citations: base.Provenance.Citations, Generation: &Generation{Auto: true, Metadata: map[string]string{"model": "m"}}}
	if h(withGen) != want {
		t.Fatal("generation must not change the hash")
	}
	retitled := base
	retitled.Provenance = &Provenance{Citations: []*Citation{{SourceID: "s1", SourceTitle: "In Search of an Understandable Consensus Algorithm", Locator: "§5"}}}
	if h(retitled) != want {
		t.Fatal("a citation's display title must not change the hash")
	}
	moved := base
	moved.Provenance = &Provenance{Citations: []*Citation{{SourceID: "s1", SourceTitle: "Raft paper", Locator: "§6"}}}
	if h(moved) == want {
		t.Fatal("changing what a citation points to must change the hash")
	}
	uncited := base
	uncited.Provenance = nil
	if h(uncited) == want {
		t.Fatal("removing a citation must change the hash")
	}
	emptyProv := base
	emptyProv.Provenance = &Provenance{}
	if h(emptyProv) != h(uncited) {
		t.Fatal("nil and empty provenance must hash the same")
	}

	deck := DeckVersion{DeckID: "d1", Version: 1, Title: "T", Cards: []CardRef{{CardID: "c1", Version: 1}}}
	refs := map[CardRef]string{{CardID: "c1", Version: 1}: "sha256:x"}
	d1, _ := DeckContentHash(&deck, refs, nil)
	deck.Generation = &Generation{Auto: true, Metadata: map[string]string{"model": "m"}}
	d2, _ := DeckContentHash(&deck, refs, nil)
	if d1 != d2 {
		t.Fatal("deck generation must not change the hash")
	}
}

func TestNilEntriesAreRejected(t *testing.T) {
	card := &CardVersion{CardID: "c1", Version: 1, Status: StatusDraft, MediaItems: []*MediaItem{{ID: "t1", Type: MediaText, Text: &TextContent{Markdown: "x"}}, nil}}
	if card.ValidateDraft() == nil {
		t.Fatal("a nil media item must be rejected, even in a draft")
	}
	deck := &DeckVersion{DeckID: "d1", Version: 1, Status: StatusDraft, Title: "T",
		Cards: []CardRef{{CardID: "c1", Version: 1}}, Checks: []*Check{nil}}
	if deck.Validate() == nil {
		t.Fatal("a nil check must be rejected")
	}
	cited := &CardVersion{CardID: "c1", Version: 1, Status: StatusDraft, MediaItems: []*MediaItem{{ID: "t1", Type: MediaText, Text: &TextContent{Markdown: "x"}}},
		Provenance: &Provenance{Citations: []*Citation{nil}}}
	if cited.Validate() == nil {
		t.Fatal("a nil citation must be rejected when ready for review")
	}
}
