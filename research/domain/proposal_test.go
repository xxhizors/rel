package domain

import (
	"strings"
	"testing"
)

func validProposal() *Proposal {
	return &Proposal{
		ID: "p1", SpecVersion: "0.1", Model: "m",
		Sources: []*Source{{ID: "docs", Kind: SourceURL, Title: "Docs", URI: "https://example.com"}},
		Tags:    []*ProposedTag{{Slug: "react", Name: "React", Status: ItemPending}},
		Cards: []*ProposedCard{
			{Key: "a", Status: ItemPending, Items: []*ProposedMedia{{Text: "## A"}}, Citations: []*Citation{{SourceID: "docs", Locator: "§1"}}},
			{Key: "b", Status: ItemPending, Items: []*ProposedMedia{{Diagram: &ProposedDiagram{Syntax: "mermaid", Source: "graph LR; A-->B", Alt: "A to B"}}}, Citations: []*Citation{{SourceID: "docs", Locator: "§2"}}},
		},
		Decks: []*ProposedDeck{
			{Key: "d1", Status: ItemPending, Title: "One", Cards: []string{"a"}},
			{Key: "d2", Status: ItemPending, Title: "Two", Cards: []string{"a", "b"}, Checks: []*Check{{ID: "k1", Prompt: "Q?", Answer: "A."}}},
		},
		Relations: []*ProposedRelation{
			{Key: "r1", Status: ItemPending, Type: "requires", From: NodeRef{Kind: NodeCard, Key: "b"}, To: NodeRef{Kind: NodeCard, Key: "a"}},
			{Key: "r2", Status: ItemPending, Type: "requires", From: NodeRef{Kind: NodeDeck, Key: "d2"}, To: NodeRef{Kind: NodeDeck, Key: "d1"}},
			{Key: "r3", Status: ItemPending, Type: "requires", From: NodeRef{Kind: NodeCard, Key: "a"}, To: NodeRef{Kind: NodeCard, ExistingID: "c-in-knowledge"}},
		},
		Tracks: []*ProposedTrack{
			{Key: "t1", Status: ItemPending, Title: "Path", Steps: []*ProposedStep{{Deck: "d1"}, {Track: "series"}}},
			{Key: "series", Status: ItemPending, Title: "Series", Steps: []*ProposedStep{{Deck: "d2"}}},
		},
	}
}

func TestProposalValidate(t *testing.T) {
	tests := []struct {
		name   string
		change func(p *Proposal)
		want   string // substring of the error; "" means valid
	}{
		{"valid", func(*Proposal) {}, ""},
		{"missing model", func(p *Proposal) { p.Model = "" }, "spec_version and model"},
		{"url source without http uri", func(p *Proposal) { p.Sources[0].URI = "example.com" }, "http(s) uri"},
		{"repeated card key", func(p *Proposal) { p.Cards[1].Key = "a" }, "key is missing or repeated"},
		{"card without citations", func(p *Proposal) { p.Cards[0].Citations = nil }, "cites at least one source"},
		{"citation of unknown source", func(p *Proposal) { p.Cards[0].Citations[0].SourceID = "blog" }, "unknown source"},
		{"citation without locator", func(p *Proposal) { p.Cards[0].Citations[0].Locator = "" }, "needs a locator"},
		{"media item with both text and diagram", func(p *Proposal) { p.Cards[1].Items[0].Text = "x" }, "exactly one of text, image"},
		{"image without credit", func(p *Proposal) {
			p.Cards[0].Items = append(p.Cards[0].Items, &ProposedMedia{Image: &ProposedImage{ProposedAsset: ProposedAsset{File: "a.png"}, Alt: "A"}})
		}, "credit is required"},
		{"image without alt text", func(p *Proposal) {
			p.Cards[0].Items = append(p.Cards[0].Items, &ProposedMedia{Image: &ProposedImage{ProposedAsset: ProposedAsset{File: "a.png"}, Credit: "REL"}})
		}, "alt text is required"},
		{"image without a file", func(p *Proposal) {
			p.Cards[0].Items = append(p.Cards[0].Items, &ProposedMedia{Image: &ProposedImage{Alt: "A", Credit: "REL"}})
		}, "a file (or the asset id"},
		{"video without transcript", func(p *Proposal) {
			p.Cards[0].Items = append(p.Cards[0].Items, &ProposedMedia{Video: &ProposedVideo{ProposedAsset: ProposedAsset{File: "v.mp4"}, Credit: "REL"}})
		}, "transcript is required"},
		{"items of every kind, in any order", func(p *Proposal) {
			p.Cards[0].Items = []*ProposedMedia{
				{Image: &ProposedImage{ProposedAsset: ProposedAsset{File: "a.png"}, Alt: "A", Credit: "REL"}},
				{Text: "Body"},
				{Audio: &ProposedAudio{ProposedAsset: ProposedAsset{AssetID: "as1"}, Transcript: "Hi", Credit: "REL"}},
				{Interactive: &ProposedInteractive{ProposedAsset: ProposedAsset{File: "sim.zip"}, Description: "A slider"}},
				{Text: "More"},
			}
		}, ""},
		{"diagram without alt", func(p *Proposal) { p.Cards[1].Items[0].Diagram.Alt = "" }, "alt text"},
		{"deck with unknown card", func(p *Proposal) { p.Decks[0].Cards = []string{"zzz"} }, "unknown card"},
		{"check without answer", func(p *Proposal) { p.Decks[1].Checks[0].Answer = "" }, "a prompt and an answer"},
		{"card checks with a repeated id", func(p *Proposal) {
			p.Cards[0].Checks = []*Check{{ID: "k", Prompt: "A?", Answer: "a"}, {ID: "k", Prompt: "B?", Answer: "b"}}
		}, "card a: check \"k\""},
		{"relation to unknown key", func(p *Proposal) { p.Relations[0].To.Key = "zzz" }, "unknown card"},
		{"relation endpoint with key and existing id", func(p *Proposal) { p.Relations[0].To.ExistingID = "x" }, "either key or existing_id"},
		{"steps need no relation to the step before", func(p *Proposal) { p.Relations = p.Relations[:1] }, ""},
		{"order against a deck requires relation", func(p *Proposal) {
			p.Tracks[0].Steps = []*ProposedStep{{Track: "series"}, {Deck: "d1"}}
		}, "d1 must come first"},
		{"track that contains itself", func(p *Proposal) { p.Tracks[1].Steps = []*ProposedStep{{Track: "t1"}} }, "contains itself"},
		{"deck reached twice through nesting", func(p *Proposal) {
			p.Tracks[0].Steps = []*ProposedStep{{Deck: "d2"}, {Track: "series"}}
		}, "deck d2 appears more than once"},
		{"step with deck and track", func(p *Proposal) { p.Tracks[0].Steps[0].Track = "series" }, "set exactly one of deck, track"},
		{"steps that are already in Knowledge", func(p *Proposal) {
			p.Tracks[0].Steps = append(p.Tracks[0].Steps, &ProposedStep{ExistingTrack: "t-old"}, &ProposedStep{ExistingDeck: "d-old"})
		}, ""},
		{"step with deck and existing track", func(p *Proposal) { p.Tracks[0].Steps[0].ExistingTrack = "t-old" }, "set exactly one of deck, track"},
		{"unknown nested track", func(p *Proposal) { p.Tracks[0].Steps[1].Track = "zzz" }, "unknown track"},
		{"unknown status", func(p *Proposal) { p.Cards[0].Status = "maybe" }, "unknown status"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := validProposal()
			tt.change(p)
			err := p.Validate()
			if tt.want == "" {
				if err != nil {
					t.Fatalf("want valid, got %v", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("err = %v, want it to mention %q", err, tt.want)
			}
		})
	}
}

func TestAcceptAllKeepsDecisionsAndOriginal(t *testing.T) {
	p := validProposal()
	p.Cards[1].Status = ItemDiscarded
	got := p.AcceptAll()
	if got.Cards[0].Status != ItemAccepted || got.Decks[0].Status != ItemAccepted || got.Tracks[0].Status != ItemAccepted {
		t.Fatal("pending items become accepted")
	}
	if got.Cards[1].Status != ItemDiscarded {
		t.Fatal("decisions already made stay")
	}
	if p.Cards[0].Status != ItemPending {
		t.Fatal("AcceptAll must not modify the original")
	}
}

func TestValidateApplyNeedsDependenciesAccepted(t *testing.T) {
	p := validProposal().AcceptAll()
	if err := p.ValidateApply(); err != nil {
		t.Fatalf("all accepted: %v", err)
	}
	p.Cards[1].Status = ItemDiscarded
	err := p.ValidateApply()
	if err == nil || !strings.Contains(err.Error(), "deck d2 uses card b") || !strings.Contains(err.Error(), "relation r1 uses card:b") {
		t.Fatalf("discarding a used card must fail: %v", err)
	}
	p.Cards[1].KnowledgeID = "c-123" // already applied earlier
	if err := p.ValidateApply(); err != nil {
		t.Fatalf("an item already in Knowledge counts as ready: %v", err)
	}
}

func TestTracksInDependencyOrder(t *testing.T) {
	p := validProposal()
	got := p.TracksInDependencyOrder()
	if len(got) != 2 || got[0].Key != "series" || got[1].Key != "t1" {
		t.Fatalf("nested tracks come first: %v %v", got[0].Key, got[1].Key)
	}
}

func TestValidateApplyNeedsNestedTracksAccepted(t *testing.T) {
	p := validProposal().AcceptAll()
	p.Tracks[1].Status = ItemDiscarded
	if err := p.ValidateApply(); err == nil || !strings.Contains(err.Error(), "track t1 uses track series") {
		t.Fatalf("err = %v", err)
	}
}

func TestUploadedFilesAreRecordedOnACopy(t *testing.T) {
	p := validProposal()
	p.Cards[0].Items = append(p.Cards[0].Items,
		&ProposedMedia{Image: &ProposedImage{ProposedAsset: ProposedAsset{File: "a.png"}, Alt: "A", Credit: "REL"}},
		&ProposedMedia{Video: &ProposedVideo{ProposedAsset: ProposedAsset{File: "v.mp4"}, Poster: &ProposedAsset{File: "a.png"}, Transcript: "T", Credit: "REL"}},
		&ProposedMedia{Image: &ProposedImage{ProposedAsset: ProposedAsset{File: "done.png", AssetID: "old"}, Alt: "B", Credit: "REL"}},
	)
	if got := p.PendingFiles(); strings.Join(got, ",") != "a.png,v.mp4" {
		t.Fatalf("pending files = %v (each once, uploaded ones left out)", got)
	}
	up := p.WithUploadedFiles(map[string]string{"a.png": "as1", "v.mp4": "as2", "done.png": "new"})
	n := len(up.Cards[0].Items)
	img, video, done := up.Cards[0].Items[n-3].Image, up.Cards[0].Items[n-2].Video, up.Cards[0].Items[n-1].Image
	if img.AssetID != "as1" || video.AssetID != "as2" || video.Poster.AssetID != "as1" || done.AssetID != "old" {
		t.Fatalf("ids = %q %q %q %q", img.AssetID, video.AssetID, video.Poster.AssetID, done.AssetID)
	}
	if len(up.PendingFiles()) != 0 {
		t.Fatal("nothing left to upload")
	}
	if p.Cards[0].Items[n-3].Image.AssetID != "" || p.Cards[0].Items[n-2].Video.Poster.AssetID != "" {
		t.Fatal("the original proposal is unchanged")
	}
}
