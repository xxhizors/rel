package service

import (
	"testing"
	"time"

	. "github.com/petergtz/pegomock/v4"

	"rel/knowledge/domain"
	"rel/knowledge/repository"
	"rel/pkg/lib"
)

func TestCreateCardDraft(t *testing.T) {
	e := newEnv(t)
	got, cerr := NewCardService(e.deps).CreateCardDraft(e.ctx)
	requireOK(t, cerr)
	if got.Card.ID != "id1" || got.Card.AuthorID != "u1" || got.Card.CreatedAt != now {
		t.Fatalf("card = %+v", got.Card)
	}
	if got.Version.CardID != "id1" || got.Version.Version != 1 || got.Version.Status != domain.StatusDraft || got.Version.CreatedBy != "u1" {
		t.Fatalf("version = %+v", got.Version)
	}
	if e.tx.calls != 1 {
		t.Fatalf("card and version must be created in one transaction, got %d", e.tx.calls)
	}
	e.cards.VerifyWasCalledOnce().CreateCard(anyCtx(), Eq(got.Card))
	e.cards.VerifyWasCalledOnce().SaveCardVersion(anyCtx(), Eq(got.Version))
}

func TestCreateDraftNeedsAUser(t *testing.T) {
	e := newEnv(t)
	_, cerr := NewCardService(e.deps).CreateCardDraft(lib.NewCustomContext(t.Context()))
	requireCode(t, cerr, lib.ErrorCodeInvalidUser)
}

func TestUpdateCardDraft(t *testing.T) {
	content := &CardDraftContent{MediaItems: []*domain.MediaItem{{ID: "t1", Type: domain.MediaText, Text: &domain.TextContent{Markdown: "new"}}}, Tags: []string{"raft"}}
	tests := []struct {
		name        string
		user        string
		versions    []*domain.CardVersion
		content     *CardDraftContent
		wantCode    lib.ErrorCode
		wantVersion int
	}{
		{"updates the latest draft in place", "u1", []*domain.CardVersion{textCard("c1", 1, domain.StatusDraft, "u1")}, content, "", 1},
		{"starts a new version after a published one", "u1", []*domain.CardVersion{textCard("c1", 1, domain.StatusPublished, "u1")}, content, "", 2},
		{"incomplete content is fine in a draft", "u1", []*domain.CardVersion{textCard("c1", 1, domain.StatusDraft, "u1")},
			&CardDraftContent{MediaItems: []*domain.MediaItem{{ID: "i1", Type: domain.MediaImage, Image: &domain.ImageContent{}}}}, "", 1},
		{"refused while in review", "u1", []*domain.CardVersion{textCard("c1", 1, domain.StatusInReview, "u1")}, content, lib.ErrorCodeUnprocessableEntity, 0},
		{"only the author", "u2", []*domain.CardVersion{textCard("c1", 1, domain.StatusDraft, "u1")}, content, lib.ErrorCodeForbidden, 0},
		{"broken structure is refused", "u1", []*domain.CardVersion{textCard("c1", 1, domain.StatusDraft, "u1")},
			&CardDraftContent{MediaItems: []*domain.MediaItem{{Type: "gif"}}}, lib.ErrorCodeInvalidRequest, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := newEnv(t)
			e.stubCard("c1", "u1", tt.versions...)
			got, cerr := NewCardService(e.deps).UpdateCardDraft(e.as(tt.user), "c1", tt.content)
			requireCode(t, cerr, tt.wantCode)
			if tt.wantCode != "" {
				if n := len(e.savedCardVersions()); n != 0 {
					t.Fatalf("nothing should be saved, saved %d", n)
				}
				return
			}
			saved := e.savedCardVersions()
			if len(saved) != 1 || saved[0].Version != tt.wantVersion || saved[0].Status != domain.StatusDraft {
				t.Fatalf("saved = %+v", saved)
			}
			if got.Version.Version != tt.wantVersion || len(got.Version.MediaItems) != len(tt.content.MediaItems) {
				t.Fatalf("returned version = %+v", got.Version)
			}
		})
	}
}

func TestUpdateDeckAndTrackDraftsFollowTheSameRules(t *testing.T) {
	t.Run("deck: new version after published", func(t *testing.T) {
		e := newEnv(t)
		e.stubDeck("d1", "u1", &domain.DeckVersion{DeckID: "d1", Version: 3, Status: domain.StatusPublished, ContentHash: "h"})
		got, cerr := NewDeckService(e.deps).UpdateDeckDraft(e.ctx, "d1", &DeckDraftContent{Title: "T", Cards: []domain.CardRef{{CardID: "c1", Version: 1}}})
		requireOK(t, cerr)
		if got.Version.Version != 4 || got.Version.Status != domain.StatusDraft || got.Version.Title != "T" {
			t.Fatalf("version = %+v", got.Version)
		}
	})
	t.Run("deck: unpinned card ref refused", func(t *testing.T) {
		e := newEnv(t)
		e.stubDeck("d1", "u1", &domain.DeckVersion{DeckID: "d1", Version: 1, Status: domain.StatusDraft})
		_, cerr := NewDeckService(e.deps).UpdateDeckDraft(e.ctx, "d1", &DeckDraftContent{Cards: []domain.CardRef{{CardID: "c1"}}})
		requireCode(t, cerr, lib.ErrorCodeInvalidRequest)
	})
	t.Run("track: refused while in review", func(t *testing.T) {
		e := newEnv(t)
		e.stubTrack("t1", "u1", &domain.TrackVersion{TrackID: "t1", Version: 1, Status: domain.StatusInReview, ContentHash: "h"})
		_, cerr := NewTrackService(e.deps).UpdateTrackDraft(e.ctx, "t1", &TrackDraftContent{Title: "T"})
		requireCode(t, cerr, lib.ErrorCodeUnprocessableEntity)
	})
	t.Run("track: only the author", func(t *testing.T) {
		e := newEnv(t)
		e.stubTrack("t1", "u1", &domain.TrackVersion{TrackID: "t1", Version: 1, Status: domain.StatusDraft})
		_, cerr := NewTrackService(e.deps).UpdateTrackDraft(e.as("u2"), "t1", &TrackDraftContent{Title: "T"})
		requireCode(t, cerr, lib.ErrorCodeForbidden)
	})
}

func TestCreateAssetUpload(t *testing.T) {
	sha := "0000000000000000000000000000000000000000000000000000000000000000"
	t.Run("records the asset and returns the upload", func(t *testing.T) {
		e := newEnv(t)
		target := &repository.UploadTarget{URL: "https://s3/put", Headers: map[string]string{"Content-Type": "image/png"}, ExpiresAt: now + 900}
		When(e.files.CreateUpload(anyCtx(), Eq("assets/id1"), Any[*repository.UploadSpec](), Eq(UploadTTL))).ThenReturn(target, ok())
		got, cerr := NewAssetService(e.deps).CreateAssetUpload(e.ctx, &CreateAssetUploadRequest{Type: domain.MediaImage, MimeType: "image/png", SizeBytes: 10, SHA256Hex: sha})
		requireOK(t, cerr)
		if got.Asset.ID != "id1" || got.Asset.StorageKey != "assets/id1" || got.Asset.UploadedBy != "u1" || got.Upload.URL != target.URL {
			t.Fatalf("got %+v", got)
		}
		_, _, spec, _ := e.files.VerifyWasCalledOnce().CreateUpload(anyCtx(), Any[string](), Any[*repository.UploadSpec](), Any[time.Duration]()).GetCapturedArguments()
		if *spec != (repository.UploadSpec{ContentType: "image/png", SizeBytes: 10, SHA256Hex: sha}) {
			t.Fatalf("upload not bound to the declared file: %+v", spec)
		}
		e.assets.VerifyWasCalledOnce().Create(anyCtx(), Eq(got.Asset))
	})
	t.Run("invalid request records nothing", func(t *testing.T) {
		e := newEnv(t)
		_, cerr := NewAssetService(e.deps).CreateAssetUpload(e.ctx, &CreateAssetUploadRequest{Type: domain.MediaText, MimeType: "text/plain", SizeBytes: 10, SHA256Hex: sha})
		requireCode(t, cerr, lib.ErrorCodeInvalidRequest)
		e.assets.VerifyWasCalled(Never()).Create(anyCtx(), Any[*domain.MediaAsset]())
	})
}

func TestAddRelation(t *testing.T) {
	b, a := domain.CardNode("b"), domain.CardNode("a")
	t.Run("adds a draft relation owned by the caller", func(t *testing.T) {
		e := newEnv(t)
		e.stubCard("a", "u9")
		e.stubCard("b", "u1")
		got, cerr := NewRelationService(e.deps).AddRelation(e.ctx, &AddRelationRequest{From: b, To: a, Type: domain.RelationRequires})
		requireOK(t, cerr)
		if got.Status != domain.StatusDraft || got.CreatedBy != "u1" || got.ID != "id1" {
			t.Fatalf("relation = %+v", got)
		}
		e.relations.VerifyWasCalledOnce().Save(anyCtx(), Eq(got))
	})
	t.Run("retry returns the existing relation", func(t *testing.T) {
		e := newEnv(t)
		e.stubCard("a", "u9")
		e.stubCard("b", "u1")
		existing := requires("r1", b, a, domain.StatusDraft, "u1")
		When(e.relations.ListFrom(anyCtx(), Eq([]domain.NodeRef{b}))).ThenReturn([]*domain.Relation{existing}, ok())
		got, cerr := NewRelationService(e.deps).AddRelation(e.ctx, &AddRelationRequest{From: b, To: a, Type: domain.RelationRequires})
		requireOK(t, cerr)
		if got.ID != "r1" {
			t.Fatalf("expected existing relation r1, got %+v", got)
		}
		e.relations.VerifyWasCalled(Never()).Save(anyCtx(), Any[*domain.Relation]())
	})
	t.Run("another author's identical draft does not count", func(t *testing.T) {
		e := newEnv(t)
		e.stubCard("a", "u9")
		e.stubCard("b", "u1")
		When(e.relations.ListFrom(anyCtx(), Eq([]domain.NodeRef{b}))).ThenReturn([]*domain.Relation{requires("r1", b, a, domain.StatusDraft, "u2")}, ok())
		got, cerr := NewRelationService(e.deps).AddRelation(e.ctx, &AddRelationRequest{From: b, To: a, Type: domain.RelationRequires})
		requireOK(t, cerr)
		if got.ID == "r1" {
			t.Fatal("must not reuse another author's relation")
		}
	})
	t.Run("missing node", func(t *testing.T) {
		e := newEnv(t)
		e.stubCard("b", "u1")
		When(e.cards.GetCard(anyCtx(), Eq("a"))).ThenReturn(nil, notFound())
		_, cerr := NewRelationService(e.deps).AddRelation(e.ctx, &AddRelationRequest{From: b, To: a, Type: domain.RelationRequires})
		requireCode(t, cerr, lib.ErrorCodeNotFound)
	})
	t.Run("invalid relation", func(t *testing.T) {
		e := newEnv(t)
		_, cerr := NewRelationService(e.deps).AddRelation(e.ctx, &AddRelationRequest{From: b, To: domain.DeckNode("d1"), Type: domain.RelationRequires})
		requireCode(t, cerr, lib.ErrorCodeInvalidRequest)
	})
}

func TestRemoveRelation(t *testing.T) {
	b, a := domain.CardNode("b"), domain.CardNode("a")
	tests := []struct {
		name     string
		rel      *domain.Relation
		user     string
		wantCode lib.ErrorCode
	}{
		{"own draft", requires("r1", b, a, domain.StatusDraft, "u1"), "u1", ""},
		{"someone else's", requires("r1", b, a, domain.StatusDraft, "u1"), "u2", lib.ErrorCodeForbidden},
		{"in review", requires("r1", b, a, domain.StatusInReview, "u1"), "u1", lib.ErrorCodeUnprocessableEntity},
		{"published", requires("r1", b, a, domain.StatusPublished, "u1"), "u1", lib.ErrorCodeUnprocessableEntity},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := newEnv(t)
			When(e.relations.Get(anyCtx(), Eq("r1"))).ThenReturn(tt.rel, ok())
			requireCode(t, NewRelationService(e.deps).RemoveRelation(e.as(tt.user), "r1"), tt.wantCode)
			want := Never()
			if tt.wantCode == "" {
				want = Once()
			}
			e.relations.VerifyWasCalled(want).Delete(anyCtx(), Eq("r1"))
		})
	}
}

func TestCreateTag(t *testing.T) {
	e := newEnv(t)
	_, cerr := NewTagService(e.deps).CreateTag(e.ctx, &domain.Tag{Slug: "raft"})
	requireCode(t, cerr, lib.ErrorCodeInvalidRequest)
	got, cerr := NewTagService(e.deps).CreateTag(e.ctx, &domain.Tag{Slug: "raft", Name: "Raft"})
	requireOK(t, cerr)
	e.tags.VerifyWasCalledOnce().Create(anyCtx(), Eq(got))
}

func TestGenerationIsSticky(t *testing.T) {
	ai := func() *domain.Generation {
		return &domain.Generation{Auto: true, Metadata: map[string]string{"model": "m1", "proposalId": "p1"}}
	}
	tests := []struct {
		name   string
		latest *domain.CardVersion
		update *domain.Generation
		want   *domain.Generation // nil: nothing recorded
	}{
		{"person writes from scratch", textCard("c1", 1, domain.StatusDraft, "u1"), nil, nil},
		{"person marks it manual", textCard("c1", 1, domain.StatusDraft, "u1"), &domain.Generation{}, &domain.Generation{}},
		{"AI creates the draft", textCard("c1", 1, domain.StatusDraft, "u1"), ai(), ai()},
		{"editing an AI draft keeps Auto and its metadata", withGeneration(textCard("c1", 1, domain.StatusDraft, "u1"), ai()), nil, ai()},
		{"marking an AI draft manual is ignored", withGeneration(textCard("c1", 1, domain.StatusDraft, "u1"), ai()), &domain.Generation{}, ai()},
		{"a new version after a published AI card stays AI-created", withGeneration(textCard("c1", 1, domain.StatusPublished, "u1"), ai()), nil, ai()},
		{"new metadata replaces the old", withGeneration(textCard("c1", 1, domain.StatusDraft, "u1"), ai()),
			&domain.Generation{Metadata: map[string]string{"model": "m2"}}, &domain.Generation{Auto: true, Metadata: map[string]string{"model": "m2"}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := newEnv(t)
			e.stubCard("c1", "u1", tt.latest)
			content := &CardDraftContent{
				MediaItems: []*domain.MediaItem{{ID: "t1", Type: domain.MediaText, Text: &domain.TextContent{Markdown: "x"}}},
				Provenance: &domain.Provenance{Generation: tt.update, Citations: []*domain.Citation{{SourceID: "s1", Locator: "§1"}}},
			}
			got, cerr := NewCardService(e.deps).UpdateCardDraft(e.ctx, "c1", content)
			requireOK(t, cerr)
			if got.Version.Provenance == nil || len(got.Version.Provenance.Citations) != 1 {
				t.Fatalf("citations not saved: %+v", got.Version.Provenance)
			}
			g := got.Version.Provenance.Generation
			if (g == nil) != (tt.want == nil) {
				t.Fatalf("generation = %+v, want %+v", g, tt.want)
			}
			if g != nil && (g.Auto != tt.want.Auto || len(g.Metadata) != len(tt.want.Metadata) || g.Metadata["model"] != tt.want.Metadata["model"]) {
				t.Fatalf("generation = %+v, want %+v", g, tt.want)
			}
		})
	}
}

func TestNoProvenanceStaysNil(t *testing.T) {
	e := newEnv(t)
	e.stubCard("c1", "u1", textCard("c1", 1, domain.StatusDraft, "u1"))
	got, cerr := NewCardService(e.deps).UpdateCardDraft(e.ctx, "c1", &CardDraftContent{MediaItems: []*domain.MediaItem{{ID: "t1", Type: domain.MediaText, Text: &domain.TextContent{Markdown: "x"}}}})
	requireOK(t, cerr)
	if got.Version.Provenance != nil {
		t.Fatalf("provenance = %+v, want nil", got.Version.Provenance)
	}
}

func withGeneration(cv *domain.CardVersion, g *domain.Generation) *domain.CardVersion {
	cv.Provenance = &domain.Provenance{Generation: g}
	return cv
}

func TestUpdateCardDraftTimeOverride(t *testing.T) {
	tests := []struct {
		name     string
		seconds  int
		wantCode lib.ErrorCode
	}{
		{"set", 90, ""},
		{"cleared", 0, ""},
		{"negative", -5, lib.ErrorCodeInvalidRequest},
		{"too long", domain.MaxTimeOverrideSeconds + 1, lib.ErrorCodeInvalidRequest},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := newEnv(t)
			latest := textCard("c1", 1, domain.StatusDraft, "u1")
			latest.TimeOverrideSeconds = 30
			e.stubCard("c1", "u1", latest)
			got, cerr := NewCardService(e.deps).UpdateCardDraft(e.ctx, "c1", &CardDraftContent{
				MediaItems:          []*domain.MediaItem{{ID: "t1", Type: domain.MediaText, Text: &domain.TextContent{Markdown: "x"}}},
				TimeOverrideSeconds: tt.seconds,
			})
			requireCode(t, cerr, tt.wantCode)
			if tt.wantCode == "" && got.Version.TimeOverrideSeconds != tt.seconds {
				t.Fatalf("override = %d, want %d", got.Version.TimeOverrideSeconds, tt.seconds)
			}
		})
	}
}

func TestUpdateCardDraftSavesChecks(t *testing.T) {
	e := newEnv(t)
	e.stubCard("c1", "u1", textCard("c1", 1, domain.StatusDraft, "u1"))
	checks := []*domain.Check{{ID: "k1", Prompt: "Why?", Answer: "Because."}}
	got, cerr := NewCardService(e.deps).UpdateCardDraft(e.ctx, "c1", &CardDraftContent{
		MediaItems: []*domain.MediaItem{{ID: "t1", Type: domain.MediaText, Text: &domain.TextContent{Markdown: "x"}}},
		Checks:     checks,
	})
	requireOK(t, cerr)
	if len(got.Version.Checks) != 1 || got.Version.Checks[0].Answer != "Because." {
		t.Fatalf("checks = %+v", got.Version.Checks)
	}
}

func TestUpdateCardDraftRefusesDisallowedMarkdown(t *testing.T) {
	tests := []struct {
		name     string
		markdown string
		wantCode lib.ErrorCode
	}{
		{"allowed markdown", "## Why\nKeep **copies**.", ""},
		{"HTML", "<script>alert(1)</script>", lib.ErrorCodeInvalidRequest},
		{"inline image", "![x](https://example.com/x.png)", lib.ErrorCodeInvalidRequest},
		{"top-level heading", "# Title", lib.ErrorCodeInvalidRequest},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := newEnv(t)
			e.stubCard("c1", "u1", textCard("c1", 1, domain.StatusDraft, "u1"))
			_, cerr := NewCardService(e.deps).UpdateCardDraft(e.ctx, "c1", &CardDraftContent{MediaItems: []*domain.MediaItem{
				{ID: "t1", Type: domain.MediaText, Text: &domain.TextContent{Markdown: tt.markdown}},
			}})
			requireCode(t, cerr, tt.wantCode)
		})
	}
}
