package domain

import (
	"strings"
	"testing"
)

func words(n int) string { return strings.Repeat("word ", n) }

func TestMediaItemEstimatedSeconds(t *testing.T) {
	tests := []struct {
		name string
		item *MediaItem
		want int
	}{
		{"text at 200 words a minute", &MediaItem{ID: "m", Type: MediaText, Text: &TextContent{Markdown: words(100)}}, 30},
		{"text rounds up to the second", &MediaItem{ID: "m", Type: MediaText, Text: &TextContent{Markdown: words(1)}}, 1},
		{"empty text", &MediaItem{ID: "m", Type: MediaText, Text: &TextContent{}}, 0},
		{"image: a look, alt text not counted", &MediaItem{ID: "m", Type: MediaImage, Image: &ImageContent{AssetID: "a", Alt: words(50)}}, ImageLookSeconds},
		{"image caption is read", &MediaItem{ID: "m", Type: MediaImage, Image: &ImageContent{AssetID: "a", Caption: words(20)}}, ImageLookSeconds + 6},
		{"diagram", &MediaItem{ID: "m", Type: MediaDiagram, Diagram: &DiagramContent{Syntax: DiagramMermaid, Source: "graph LR; A-->B", Alt: words(30)}}, DiagramStudySeconds},
		{"video plays for its duration", &MediaItem{ID: "m", Type: MediaVideo, Video: &VideoContent{AssetID: "a", Transcript: words(10), DurationSeconds: 300}}, 300},
		{"video without duration: transcript spoken", &MediaItem{ID: "m", Type: MediaVideo, Video: &VideoContent{AssetID: "a", Transcript: words(150)}}, 60},
		{"video caption is read too", &MediaItem{ID: "m", Type: MediaVideo, Video: &VideoContent{AssetID: "a", DurationSeconds: 90, Caption: words(10)}}, 93},
		{"audio", &MediaItem{ID: "m", Type: MediaAudio, Audio: &AudioContent{AssetID: "a", Transcript: words(75)}}, 30},
		{"interactive", &MediaItem{ID: "m", Type: MediaInteractive, Interactive: &InteractiveContent{AssetID: "a", Description: words(200)}}, InteractiveSeconds},
		{"malformed item", &MediaItem{ID: "m", Type: MediaText}, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.item.EstimatedSeconds(); got != tt.want {
				t.Fatalf("EstimatedSeconds = %d, want %d", got, tt.want)
			}
		})
	}
}

func TestCardEstimatedSeconds(t *testing.T) {
	card := &CardVersion{MediaItems: []*MediaItem{
		{ID: "t", Type: MediaText, Text: &TextContent{Markdown: words(200)}},
		{ID: "d", Type: MediaDiagram, Diagram: &DiagramContent{Source: "x"}},
		nil,
	}}
	if got := card.EstimatedSeconds(); got != 60+DiagramStudySeconds {
		t.Fatalf("sum of media items: got %d", got)
	}
	card.TimeOverrideSeconds = 45
	if got := card.EstimatedSeconds(); got != 45 {
		t.Fatalf("the creator's override wins: got %d", got)
	}
}

func TestEstimatedMinutes(t *testing.T) {
	text := func(n int) *CardVersion {
		return &CardVersion{MediaItems: []*MediaItem{{ID: "t", Type: MediaText, Text: &TextContent{Markdown: words(n)}}}}
	}
	overridden := text(10)
	overridden.TimeOverrideSeconds = 150
	tests := []struct {
		name  string
		cards []*CardVersion
		want  int
	}{
		{"no cards", nil, 0},
		{"a few seconds is still a minute", []*CardVersion{text(10)}, 1},
		{"seconds add up across cards, then round up", []*CardVersion{text(100), text(100), text(100)}, 2},
		{"exactly two minutes", []*CardVersion{text(400)}, 2},
		{"override counts in the deck", []*CardVersion{overridden, text(100)}, 3},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := EstimatedMinutes(tt.cards); got != tt.want {
				t.Fatalf("EstimatedMinutes = %d, want %d", got, tt.want)
			}
		})
	}
}

func TestTimeOverrideValidation(t *testing.T) {
	for _, tt := range []struct {
		seconds int
		wantErr bool
	}{{0, false}, {90, false}, {MaxTimeOverrideSeconds, false}, {-1, true}, {MaxTimeOverrideSeconds + 1, true}} {
		v := &CardVersion{CardID: "c1", Version: 1, Status: StatusDraft, TimeOverrideSeconds: tt.seconds}
		if err := v.ValidateDraft(); (err != nil) != tt.wantErr {
			t.Errorf("override %d: err = %v, wantErr %v", tt.seconds, err, tt.wantErr)
		}
	}
}

func TestTimeOverrideIsContent(t *testing.T) {
	card := &CardVersion{CardID: "c1", Version: 1, MediaItems: []*MediaItem{{ID: "t", Type: MediaText, Text: &TextContent{Markdown: "x"}}}}
	without, _ := CardContentHash(card, nil)
	withOverride := *card
	withOverride.TimeOverrideSeconds = 90
	with, _ := CardContentHash(&withOverride, nil)
	if without == with {
		t.Fatal("readers see the override, so it changes the content hash")
	}
}

func TestCardChecks(t *testing.T) {
	ready := func(checks ...*Check) *CardVersion {
		return &CardVersion{CardID: "c1", Version: 1, Status: StatusDraft, Checks: checks,
			MediaItems: []*MediaItem{{ID: "t", Type: MediaText, Text: &TextContent{Markdown: "x"}}}}
	}
	if err := ready(&Check{ID: "k1", Prompt: "Why?", Answer: "Because."}).Validate(); err != nil {
		t.Fatalf("a complete check is fine: %v", err)
	}
	if ready(&Check{ID: "k1", Prompt: "Why?"}).Validate() == nil {
		t.Fatal("a check needs an answer before review")
	}
	if ready(&Check{ID: "k1", Prompt: "Why?"}).ValidateDraft() != nil {
		t.Fatal("drafts may hold incomplete checks")
	}
	if ready(&Check{ID: "k1", Prompt: "A?", Answer: "a"}, &Check{ID: "k1", Prompt: "B?", Answer: "b"}).Validate() == nil {
		t.Fatal("check ids are unique within a card")
	}

	without, _ := CardContentHash(ready(), nil)
	with, _ := CardContentHash(ready(&Check{ID: "k1", Prompt: "Why?", Answer: "Because."}), nil)
	if without == with {
		t.Fatal("readers see checks, so they change the content hash")
	}
}

func TestSeeAlsoLinksACardToADeck(t *testing.T) {
	rel := func(from, to NodeRef) *Relation {
		return &Relation{ID: "r1", From: from, To: to, Type: RelationSeeAlso, Status: StatusDraft}
	}
	if err := rel(CardNode("c1"), DeckNode("d1")).Validate(); err != nil {
		t.Fatalf("card see_also deck is allowed: %v", err)
	}
	if rel(CardNode("c1"), CardNode("c2")).Validate() == nil || rel(DeckNode("d1"), DeckNode("d2")).Validate() == nil {
		t.Fatal("see_also goes from a card to a deck only")
	}
	def, _ := RelationSeeAlso.Def()
	if def.OrdersReading || def.Acyclic {
		t.Fatal("further reading neither orders reading nor forbids cycles")
	}
}
