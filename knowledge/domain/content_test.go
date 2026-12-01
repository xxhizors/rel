package domain

import "testing"

func textItem() *MediaItem { return &MediaItem{Type: MediaText, Text: "an idea"} }

func TestMediaItemValidate(t *testing.T) {
	tests := []struct {
		name    string
		item    MediaItem
		wantErr bool
	}{
		{"text with text", *textItem(), false},
		{"text without text", MediaItem{Type: MediaText, Text: "  "}, true},
		{"image with uri and alt text", MediaItem{Type: MediaImage, AssetID: "a1", TextEquivalent: "a diagram"}, false},
		{"image without text equivalent", MediaItem{Type: MediaImage, AssetID: "a1"}, true},
		{"video without asset id", MediaItem{Type: MediaVideo, TextEquivalent: "transcript"}, true},
		{"audio with transcript", MediaItem{Type: MediaAudio, AssetID: "a2", TextEquivalent: "transcript"}, false},
		{"interactive without text equivalent", MediaItem{Type: MediaInteractive, AssetID: "a3"}, true},
		{"unknown type", MediaItem{Type: "gif", AssetID: "a4", TextEquivalent: "x"}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := tt.item.Validate(); (err != nil) != tt.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestValidateTags(t *testing.T) {
	list := map[string]*Tag{"cap": {Slug: "cap", Name: "CAP"}, "raft": {Slug: "raft", Name: "Raft"}}
	tests := []struct {
		name    string
		slugs   []string
		wantErr bool
	}{
		{"none", nil, false},
		{"all on list", []string{"cap", "raft"}, false},
		{"not on list", []string{"cap", "paxos"}, true},
		{"repeated", []string{"cap", "cap"}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := ValidateTags(tt.slugs, list); (err != nil) != tt.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestCardVersionValidate(t *testing.T) {
	valid := func() CardVersion {
		return CardVersion{CardID: "c1", Version: 1, Status: StatusDraft, MediaItems: []*MediaItem{textItem()}}
	}
	tests := []struct {
		name    string
		mutate  func(*CardVersion)
		wantErr bool
	}{
		{"valid", func(*CardVersion) {}, false},
		{"missing card id", func(v *CardVersion) { v.CardID = "" }, true},
		{"version zero", func(v *CardVersion) { v.Version = 0 }, true},
		{"unknown status", func(v *CardVersion) { v.Status = "archived" }, true},
		{"in review without hash", func(v *CardVersion) { v.Status = StatusInReview }, true},
		{"published with hash", func(v *CardVersion) { v.Status, v.ContentHash = StatusPublished, "sha256:x" }, false},
		{"no media items", func(v *CardVersion) { v.MediaItems = nil }, true},
		{"invalid media item", func(v *CardVersion) { v.MediaItems = append(v.MediaItems, &MediaItem{Type: MediaImage, AssetID: "x"}) }, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			v := valid()
			tt.mutate(&v)
			if err := v.Validate(); (err != nil) != tt.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestDeckVersionValidate(t *testing.T) {
	valid := func() DeckVersion {
		return DeckVersion{
			DeckID: "d1", Version: 1, Status: StatusDraft, Title: "Replication",
			Cards:  []CardRef{{CardID: "c1", Version: 1}, {CardID: "c2", Version: 3}},
			Checks: []*Check{{ID: "k1", Prompt: "Why?", Answer: "Because"}},
		}
	}
	tests := []struct {
		name    string
		mutate  func(*DeckVersion)
		wantErr bool
	}{
		{"valid", func(*DeckVersion) {}, false},
		{"no checks is fine", func(v *DeckVersion) { v.Checks = nil }, false},
		{"missing title", func(v *DeckVersion) { v.Title = " " }, true},
		{"single card deck is allowed", func(v *DeckVersion) { v.Cards = v.Cards[:1] }, false},
		{"no cards", func(v *DeckVersion) { v.Cards = nil }, true},
		{"unpinned card", func(v *DeckVersion) { v.Cards[1].Version = 0 }, true},
		{"duplicate card", func(v *DeckVersion) { v.Cards[1].CardID = "c1" }, true},
		{"invalid check", func(v *DeckVersion) { v.Checks[0].Answer = "" }, true},
		{"duplicate check", func(v *DeckVersion) { v.Checks = append(v.Checks, v.Checks[0]) }, true},
		{"unknown status", func(v *DeckVersion) { v.Status = "" }, true},
		{"published without hash", func(v *DeckVersion) { v.Status = StatusPublished }, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			v := valid()
			tt.mutate(&v)
			if err := v.Validate(); (err != nil) != tt.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestTrackVersionValidate(t *testing.T) {
	valid := func() TrackVersion {
		return TrackVersion{TrackID: "t1", Version: 1, Status: StatusDraft, Title: "Distributed systems", DeckIDs: []string{"d1", "d2"}}
	}
	tests := []struct {
		name    string
		mutate  func(*TrackVersion)
		wantErr bool
	}{
		{"valid", func(*TrackVersion) {}, false},
		{"no decks", func(v *TrackVersion) { v.DeckIDs = nil }, true},
		{"empty deck id", func(v *TrackVersion) { v.DeckIDs[0] = "" }, true},
		{"duplicate deck", func(v *TrackVersion) { v.DeckIDs[1] = "d1" }, true},
		{"missing title", func(v *TrackVersion) { v.Title = "" }, true},
		{"in review without hash", func(v *TrackVersion) { v.Status = StatusInReview }, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			v := valid()
			tt.mutate(&v)
			if err := v.Validate(); (err != nil) != tt.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestRelationValidate(t *testing.T) {
	valid := func() Relation {
		return Relation{ID: "r1", From: CardNode("b"), To: CardNode("a"), Type: RelationRequires, Status: StatusDraft}
	}
	tests := []struct {
		name    string
		mutate  func(*Relation)
		wantErr bool
	}{
		{"card requires card", func(*Relation) {}, false},
		{"deck requires deck", func(r *Relation) { r.From, r.To = DeckNode("d2"), DeckNode("d1") }, false},
		{"missing id", func(r *Relation) { r.ID = "" }, true},
		{"self relation", func(r *Relation) { r.To = r.From }, true},
		{"card and deck with same id are not self", func(r *Relation) { r.From, r.To = DeckNode("x"), DeckNode("y") }, false},
		{"missing node id", func(r *Relation) { r.To = CardNode("") }, true},
		{"unknown node kind", func(r *Relation) { r.To = NodeRef{Kind: "tag", ID: "cap"} }, true},
		{"unknown type", func(r *Relation) { r.Type = "about" }, true},
		{"endpoint pair not allowed: card requires deck", func(r *Relation) { r.To = DeckNode("d1") }, true},
		{"endpoint pair not allowed: deck follows deck", func(r *Relation) {
			r.From, r.To, r.Type = DeckNode("d2"), DeckNode("d1"), RelationFollows
		}, true},
		{"unexpected data key", func(r *Relation) { r.Data = map[string]string{"note": "x"} }, true},
		{"updates needs a reason", func(r *Relation) { r.Type = RelationUpdates }, true},
		{"updates with a reason", func(r *Relation) {
			r.Type, r.Data = RelationUpdates, map[string]string{"reason": "Postgres 18 changed this"}
		}, false},
		{"contradicts with optional source", func(r *Relation) {
			r.Type, r.Data = RelationContradicts, map[string]string{"reason": "wrong figure", "source": "https://x"}
		}, false},
		{"blank required data", func(r *Relation) {
			r.Type, r.Data = RelationContradicts, map[string]string{"reason": "  "}
		}, true},
		{"unknown status", func(r *Relation) { r.Status = "" }, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := valid()
			tt.mutate(&r)
			if err := r.Validate(); (err != nil) != tt.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestEveryRelationTypeIsUsable(t *testing.T) {
	for typ, def := range relationTypes {
		if len(def.Endpoints) == 0 {
			t.Errorf("%s: no endpoints defined", typ)
		}
		for _, e := range def.Endpoints {
			if !e.From.IsValid() || !e.To.IsValid() {
				t.Errorf("%s: invalid endpoint %v", typ, e)
			}
		}
	}
}

func TestValidateDraft(t *testing.T) {
	tests := []struct {
		name    string
		check   func() error
		wantErr bool
	}{
		// Cards: empty and incomplete drafts are fine.
		{"empty card draft", (&CardVersion{CardID: "c1", Version: 1, Status: StatusDraft}).ValidateDraft, false},
		{"card draft with image missing asset and alt text", (&CardVersion{CardID: "c1", Version: 1, Status: StatusDraft,
			MediaItems: []*MediaItem{{Type: MediaImage}}}).ValidateDraft, false},
		{"empty card draft is not ready", (&CardVersion{CardID: "c1", Version: 1, Status: StatusDraft}).Validate, true},
		{"card draft with unknown media type", (&CardVersion{CardID: "c1", Version: 1, Status: StatusDraft,
			MediaItems: []*MediaItem{{Type: "gif"}}}).ValidateDraft, true},
		{"card draft without id", (&CardVersion{Version: 1, Status: StatusDraft}).ValidateDraft, true},
		{"card draft version zero", (&CardVersion{CardID: "c1", Status: StatusDraft}).ValidateDraft, true},
		{"card draft unknown status", (&CardVersion{CardID: "c1", Version: 1, Status: "x"}).ValidateDraft, true},
		{"published card without hash", (&CardVersion{CardID: "c1", Version: 1, Status: StatusPublished}).ValidateDraft, true},

		// Decks.
		{"empty deck draft", (&DeckVersion{DeckID: "d1", Version: 1, Status: StatusDraft}).ValidateDraft, false},
		{"deck draft with repeated card and blank check", (&DeckVersion{DeckID: "d1", Version: 1, Status: StatusDraft,
			Cards:  []CardRef{{CardID: "c1", Version: 1}, {CardID: "c1", Version: 1}},
			Checks: []*Check{{ID: "k1"}}}).ValidateDraft, false},
		{"empty deck draft is not ready", (&DeckVersion{DeckID: "d1", Version: 1, Status: StatusDraft}).Validate, true},
		{"deck draft with unpinned card", (&DeckVersion{DeckID: "d1", Version: 1, Status: StatusDraft,
			Cards: []CardRef{{CardID: "c1"}}}).ValidateDraft, true},
		{"deck draft with card ref missing id", (&DeckVersion{DeckID: "d1", Version: 1, Status: StatusDraft,
			Cards: []CardRef{{Version: 1}}}).ValidateDraft, true},

		// Tracks.
		{"empty track draft", (&TrackVersion{TrackID: "t1", Version: 1, Status: StatusDraft}).ValidateDraft, false},
		{"track draft with repeated deck", (&TrackVersion{TrackID: "t1", Version: 1, Status: StatusDraft,
			DeckIDs: []string{"d1", "d1"}}).ValidateDraft, false},
		{"empty track draft is not ready", (&TrackVersion{TrackID: "t1", Version: 1, Status: StatusDraft}).Validate, true},
		{"track draft with empty deck id", (&TrackVersion{TrackID: "t1", Version: 1, Status: StatusDraft,
			DeckIDs: []string{""}}).ValidateDraft, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := tt.check(); (err != nil) != tt.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}
