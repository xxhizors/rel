package service

import (
	"testing"

	. "github.com/petergtz/pegomock/v4"

	"rel/knowledge/domain"
	"rel/knowledge/repository"
)

func TestValidateCardMediaAndTags(t *testing.T) {
	image := func(asset string) *domain.MediaItem {
		return &domain.MediaItem{ID: "i1", Type: domain.MediaImage, Image: &domain.ImageContent{AssetID: asset, Alt: "a diagram"}}
	}
	asset := &domain.MediaAsset{ID: "a1", Type: domain.MediaImage, StorageKey: "assets/a1", SizeBytes: 10}
	tests := []struct {
		name     string
		items    []*domain.MediaItem
		tags     []string
		assets   map[string]*domain.MediaAsset
		file     *repository.StoredFile // nil: not uploaded
		wantErrs []string
	}{
		{"uploaded asset of the right type and size", []*domain.MediaItem{image("a1")}, nil, map[string]*domain.MediaAsset{"a1": asset}, &repository.StoredFile{SizeBytes: 10}, nil},
		{"asset not uploaded", []*domain.MediaItem{image("a1")}, nil, map[string]*domain.MediaAsset{"a1": asset}, nil, []string{"asset a1 has not been uploaded"}},
		{"uploaded file of a different size", []*domain.MediaItem{image("a1")}, nil, map[string]*domain.MediaAsset{"a1": asset}, &repository.StoredFile{SizeBytes: 11},
			[]string{"asset a1: uploaded file is 11 bytes, expected 10"}},
		{"unknown asset", []*domain.MediaItem{image("a9")}, nil, map[string]*domain.MediaAsset{}, nil, []string{"asset a9 does not exist"}},
		{"asset of another type", []*domain.MediaItem{{ID: "v1", Type: domain.MediaVideo, Video: &domain.VideoContent{AssetID: "a1", Transcript: "t"}}}, nil, map[string]*domain.MediaAsset{"a1": asset}, nil,
			[]string{"asset a1 is image, but it is used as video"}},
		{"tag not on the list", []*domain.MediaItem{{ID: "t1", Type: domain.MediaText, Text: &domain.TextContent{Markdown: "x"}}}, []string{"raft", "paxos"}, nil, nil, []string{`tag "paxos" is not on the tag list`}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := newEnv(t)
			cv := &domain.CardVersion{CardID: "c1", Version: 1, Status: domain.StatusDraft, CreatedBy: "u1", MediaItems: tt.items, Tags: tt.tags}
			e.stubCard("c1", "u1", cv)
			When(e.tags.List(anyCtx())).ThenReturn([]*domain.Tag{{Slug: "raft", Name: "Raft"}}, ok())
			When(e.assets.GetMany(anyCtx(), Any[[]string]())).ThenReturn(tt.assets, ok())
			if tt.file != nil {
				When(e.files.Stat(anyCtx(), Eq("assets/a1"))).ThenReturn(tt.file, ok())
			} else {
				When(e.files.Stat(anyCtx(), Any[string]())).ThenReturn(nil, notFound())
			}
			res, cerr := NewCardService(e.deps).ValidateCard(e.ctx, "c1", 0)
			requireOK(t, cerr)
			if len(res.Errors) != len(tt.wantErrs) {
				t.Fatalf("errors = %q, want %q", res.Errors, tt.wantErrs)
			}
			for i := range tt.wantErrs {
				if res.Errors[i] != tt.wantErrs[i] {
					t.Fatalf("errors = %q, want %q", res.Errors, tt.wantErrs)
				}
			}
		})
	}
}

func TestValidateCardPreviewsTheCallersDraftRelations(t *testing.T) {
	c1, c0 := domain.CardNode("c1"), domain.CardNode("c0")
	e := newEnv(t)
	e.stubCard("c1", "u1", textCard("c1", 1, domain.StatusDraft, "u1"))
	// The caller's draft "c1 requires c0" plus published "c0 requires c1" is a
	// cycle; another author's draft is ignored.
	When(e.relations.ListFrom(anyCtx(), Eq([]domain.NodeRef{c1}))).ThenReturn([]*domain.Relation{
		requires("r1", c1, c0, domain.StatusDraft, "u1"),
		requires("r2", c1, domain.CardNode("c7"), domain.StatusDraft, "u2"),
	}, ok())
	When(e.graph.ReachableFrom(anyCtx(), Eq(c0), Eq(domain.RelationRequires))).ThenReturn([]*domain.Relation{requires("p1", c0, c1, domain.StatusPublished, "u9")}, ok())
	res, cerr := NewCardService(e.deps).ValidateCard(e.ctx, "c1", 0)
	requireOK(t, cerr)
	if len(res.Errors) != 1 || res.Errors[0] != "relations would form a cycle: card:c0 -> card:c1 -> card:c0" {
		t.Fatalf("errors = %q", res.Errors)
	}
	e.graph.VerifyWasCalled(Never()).ReachableFrom(anyCtx(), Eq(domain.CardNode("c7")), Any[domain.RelationType]())
}

func TestClosureGapCoveredByARequiredDeck(t *testing.T) {
	e := newEnv(t)
	c1 := textCard("c1", 1, domain.StatusPublished, "u1")
	e.stubDeck("d1", "u1", deckWith(c1.Ref()))
	When(e.cards.GetCardVersions(anyCtx(), Any[[]domain.CardRef]())).ThenReturn([]*domain.CardVersion{c1}, ok())
	// c1 requires c9; deck d1 requires d0, whose latest published version teaches c9.
	When(e.relations.ListFrom(anyCtx(), Any[[]domain.NodeRef]())).ThenReturn([]*domain.Relation{
		requires("p1", domain.CardNode("c1"), domain.CardNode("c9"), domain.StatusPublished, "u1"),
		requires("p2", domain.DeckNode("d1"), domain.DeckNode("d0"), domain.StatusPublished, "u1"),
	}, ok())
	When(e.decks.ListLatestPublishedDeckVersions(anyCtx(), Eq(&repository.PublishedDeckFilter{DeckIDs: []string{"d0"}}))).ThenReturn([]*domain.DeckVersion{
		{DeckID: "d0", Version: 2, Status: domain.StatusPublished, Cards: []domain.CardRef{{CardID: "c9", Version: 1}}},
	}, ok())
	res, cerr := NewDeckService(e.deps).ValidateDeck(e.ctx, "d1", 0)
	requireOK(t, cerr)
	if !res.OK() || len(res.ClosureGaps) != 0 {
		t.Fatalf("c9 is taught by required deck d0, so there is no gap: %+v", res)
	}
}

func TestValidateTrackUsesTheLatestVersion(t *testing.T) {
	e := newEnv(t)
	e.stubTrack("t1", "u1",
		&domain.TrackVersion{TrackID: "t1", Version: 1, Status: domain.StatusPublished, ContentHash: "h", Title: "DS", Steps: []domain.TrackStep{domain.DeckStep("d1")}},
		&domain.TrackVersion{TrackID: "t1", Version: 2, Status: domain.StatusDraft},
	)
	res, cerr := NewTrackService(e.deps).ValidateTrack(e.ctx, "t1", 0)
	requireOK(t, cerr)
	if res.OK() {
		t.Fatal("the latest (empty) draft is not ready")
	}
	res, cerr = NewTrackService(e.deps).ValidateTrack(e.ctx, "t1", 1)
	requireOK(t, cerr)
	if len(res.Errors) != 1 || res.Errors[0] != "deck d1 has no published version" {
		t.Fatalf("version 1 errors = %q", res.Errors)
	}
}
