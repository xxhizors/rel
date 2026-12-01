package domain

import (
	"slices"
	"testing"
)

func TestMediaItemStructure(t *testing.T) {
	tests := []struct {
		name    string
		item    *MediaItem
		wantErr bool
	}{
		{"text", &MediaItem{ID: "m1", Type: MediaText, Text: &TextContent{Markdown: "x"}}, false},
		{"missing id", &MediaItem{Type: MediaText, Text: &TextContent{Markdown: "x"}}, true},
		{"unknown type", &MediaItem{ID: "m1", Type: "gif", Text: &TextContent{Markdown: "x"}}, true},
		{"no template", &MediaItem{ID: "m1", Type: MediaText}, true},
		{"two templates", &MediaItem{ID: "m1", Type: MediaText, Text: &TextContent{}, Image: &ImageContent{}}, true},
		{"template of another type", &MediaItem{ID: "m1", Type: MediaImage, Text: &TextContent{Markdown: "x"}}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := tt.item.ValidateDraft(); (err != nil) != tt.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestTemplates(t *testing.T) {
	tests := []struct {
		name      string
		item      *MediaItem
		wantDraft bool // ValidateDraft fails
		wantReady bool // Validate fails
	}{
		{"text", &MediaItem{ID: "m", Type: MediaText, Text: &TextContent{Markdown: "## Idea\nSome **bold** text."}}, false, false},
		{"empty text is fine while drafting", &MediaItem{ID: "m", Type: MediaText, Text: &TextContent{}}, false, true},
		{"text with HTML is refused even in a draft", &MediaItem{ID: "m", Type: MediaText, Text: &TextContent{Markdown: "<b>hi</b>"}}, true, true},
		{"image", &MediaItem{ID: "m", Type: MediaImage, Image: &ImageContent{AssetID: "a1", Alt: "a diagram"}}, false, false},
		{"image without alt", &MediaItem{ID: "m", Type: MediaImage, Image: &ImageContent{AssetID: "a1"}}, false, true},
		{"video", &MediaItem{ID: "m", Type: MediaVideo, Video: &VideoContent{AssetID: "a1", Transcript: "words", DurationSeconds: 90}}, false, false},
		{"video without transcript", &MediaItem{ID: "m", Type: MediaVideo, Video: &VideoContent{AssetID: "a1"}}, false, true},
		{"video with negative duration", &MediaItem{ID: "m", Type: MediaVideo, Video: &VideoContent{AssetID: "a1", Transcript: "w", DurationSeconds: -1}}, true, true},
		{"audio", &MediaItem{ID: "m", Type: MediaAudio, Audio: &AudioContent{AssetID: "a1", Transcript: "words"}}, false, false},
		{"audio without asset", &MediaItem{ID: "m", Type: MediaAudio, Audio: &AudioContent{Transcript: "words"}}, false, true},
		{"interactive", &MediaItem{ID: "m", Type: MediaInteractive, Interactive: &InteractiveContent{AssetID: "a1", Description: "a quiz"}}, false, false},
		{"interactive without description", &MediaItem{ID: "m", Type: MediaInteractive, Interactive: &InteractiveContent{AssetID: "a1"}}, false, true},
		{"diagram", &MediaItem{ID: "m", Type: MediaDiagram, Diagram: &DiagramContent{Syntax: DiagramMermaid, Source: "graph LR; A-->B", Alt: "A leads to B"}}, false, false},
		{"diagram without syntax is fine while drafting", &MediaItem{ID: "m", Type: MediaDiagram, Diagram: &DiagramContent{Source: "graph LR; A-->B"}}, false, true},
		{"diagram with unknown syntax", &MediaItem{ID: "m", Type: MediaDiagram, Diagram: &DiagramContent{Syntax: "plantuml", Source: "x", Alt: "y"}}, true, true},
		{"diagram without alt", &MediaItem{ID: "m", Type: MediaDiagram, Diagram: &DiagramContent{Syntax: DiagramMermaid, Source: "graph LR; A-->B"}}, false, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := tt.item.ValidateDraft(); (err != nil) != tt.wantDraft {
				t.Fatalf("ValidateDraft err = %v, want failure %v", err, tt.wantDraft)
			}
			if err := tt.item.Validate(); (err != nil) != tt.wantReady {
				t.Fatalf("Validate err = %v, want failure %v", err, tt.wantReady)
			}
		})
	}
}

func TestValidateMarkdown(t *testing.T) {
	tests := []struct {
		name    string
		src     string
		wantErr bool
	}{
		{"empty", "", false},
		{"paragraphs and line breaks", "First line\nstill first.\n\nSecond paragraph.", false},
		{"subheadings", "## Why\n\n### Detail", false},
		{"emphasis", "*italic* and **bold**", false},
		{"inline code", "Use `SELECT 1`.", false},
		{"fenced code", "```sql\nSELECT 1;\n```", false},
		{"lists nested twice", "- a\n  - b\n1. one\n2. two", false},
		{"blockquote", "> a quote", false},
		{"http link", "[docs](https://example.com)", false},
		{"autolink", "<https://example.com>", false},
		{"top-level heading", "# Title", true},
		{"level four heading", "#### Too deep", true},
		{"raw html inline", "a <span>b</span>", true},
		{"html block", "<div>\nx\n</div>", true},
		{"image", "![alt](https://example.com/a.png)", true},
		{"indented code", "    code", true},
		{"horizontal rule", "a\n\n---\n\nb", true},
		{"lists nested three deep", "- a\n  - b\n    - c", true},
		{"javascript link", "[x](javascript:alert(1))", true},
		{"relative link", "[x](/docs)", true},
		{"email autolink", "<someone@example.com>", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := ValidateMarkdown(tt.src); (err != nil) != tt.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestPlainTextAndAssets(t *testing.T) {
	text := &MediaItem{ID: "m1", Type: MediaText, Text: &TextContent{Markdown: "## Why\nKeep **copies** of `data`."}}
	if got := text.PlainText(); got != "Why\nKeep copies of data." {
		t.Fatalf("plain text = %q", got)
	}
	video := &MediaItem{ID: "m2", Type: MediaVideo, Video: &VideoContent{AssetID: "v1", PosterAssetID: "p1", Transcript: "hello", Caption: "Intro"}}
	if got := video.PlainText(); got != "Intro\nhello" {
		t.Fatalf("plain text = %q", got)
	}
	want := []AssetUse{{AssetID: "v1", Type: MediaVideo}, {AssetID: "p1", Type: MediaImage}}
	if got := video.Assets(); !slices.Equal(got, want) {
		t.Fatalf("assets = %v, want %v", got, want)
	}
	if got := text.Assets(); len(got) != 0 {
		t.Fatalf("text has no assets, got %v", got)
	}
}

func TestMediaItemIDIsNotHashed(t *testing.T) {
	card := func(id string) *CardVersion {
		return &CardVersion{CardID: "c1", Version: 1, MediaItems: []*MediaItem{{ID: id, Type: MediaText, Text: &TextContent{Markdown: "x"}}}}
	}
	a, _ := CardContentHash(card("m1"), nil)
	b, _ := CardContentHash(card("m2"), nil)
	if a != b {
		t.Fatal("media item ids identify items; they must not change the content hash")
	}
}

func TestCardRejectsRepeatedMediaItemIDs(t *testing.T) {
	v := &CardVersion{CardID: "c1", Version: 1, Status: StatusDraft, MediaItems: []*MediaItem{
		{ID: "m1", Type: MediaText, Text: &TextContent{Markdown: "a"}},
		{ID: "m1", Type: MediaText, Text: &TextContent{Markdown: "b"}},
	}}
	if v.ValidateDraft() == nil {
		t.Fatal("media item ids must be unique within a card")
	}
}
