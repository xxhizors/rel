//go:build integration

// Integration tests against a real MongoDB (docker compose up -d mongo).
// Run with: go test -tags integration ./repository/...
// Override the server with REL_MONGO_URI.

package repository

import (
	"context"
	"fmt"
	"os"
	"slices"
	"testing"
	"time"

	"rel/knowledge/domain"
	"rel/pkg/lib"
	"rel/pkg/mongo"
)

const defaultMongoURI = "mongodb://localhost:27017/?replicaSet=rs0&directConnection=true"

// newTestDB connects to a fresh, uniquely named database and drops it when the
// test ends.
func newTestDB(t *testing.T) (*mongo.MongoDB, lib.CustomContext) {
	t.Helper()
	uri := os.Getenv("REL_MONGO_URI")
	if uri == "" {
		uri = defaultMongoURI
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	t.Cleanup(cancel)
	name := fmt.Sprintf("rel_test_%d", time.Now().UnixNano())
	db, err := mongo.InitialiseMongoDB(ctx, mongo.MongoConfig{URI: uri, Database: name, Timeout: 10 * time.Second})
	if err != nil {
		t.Fatalf("connect to MongoDB at %s (is docker compose up?): %v", uri, err)
	}
	t.Cleanup(func() {
		_ = db.DropCollections(context.Background())
		_ = db.Close(context.Background())
	})
	cctx := lib.NewCustomContext(ctx)
	if cerr := EnsureIndexes(cctx, db); cerr.IsNotEmpty() {
		t.Fatalf("ensure indexes: %v", cerr.Error)
	}
	return db, cctx
}

func requireOK(t *testing.T, cerr lib.CustomError) {
	t.Helper()
	if cerr.IsNotEmpty() {
		t.Fatalf("unexpected error: %s %v", cerr.Code, cerr.Error)
	}
}

func requireCode(t *testing.T, cerr lib.CustomError, code lib.ErrorCode) {
	t.Helper()
	if cerr.Code != code {
		t.Fatalf("error code = %q (%v), want %q", cerr.Code, cerr.Error, code)
	}
}

func cardVersion(cardID string, version int, status domain.VersionStatus, text string) *domain.CardVersion {
	return &domain.CardVersion{
		CardID: cardID, Version: version, Status: status, ContentHash: "sha256:" + text,
		MediaItems: []*domain.MediaItem{{ID: "t1", Type: domain.MediaText, Text: &domain.TextContent{Markdown: text}}},
		Tags:       []string{"raft"}, CreatedBy: "u1", CreatedAt: 100,
	}
}

func TestCardRepository(t *testing.T) {
	db, ctx := newTestDB(t)
	repo := NewMongoCardRepository(db)

	requireOK(t, repo.CreateCard(ctx, &domain.Card{ID: "c1", AuthorID: "u1", CreatedAt: 100}))
	requireCode(t, repo.CreateCard(ctx, &domain.Card{ID: "c1", AuthorID: "u2"}), ErrCodeAlreadyExists)

	card, cerr := repo.GetCard(ctx, "c1")
	requireOK(t, cerr)
	if card.AuthorID != "u1" {
		t.Fatalf("author = %q", card.AuthorID)
	}
	_, cerr = repo.GetCard(ctx, "missing")
	requireCode(t, cerr, lib.ErrorCodeNotFound)

	// Versions: save, overwrite a draft, list in order.
	requireOK(t, repo.SaveCardVersion(ctx, cardVersion("c1", 2, domain.StatusDraft, "second draft")))
	requireOK(t, repo.SaveCardVersion(ctx, cardVersion("c1", 1, domain.StatusPublished, "first")))
	edited := cardVersion("c1", 2, domain.StatusDraft, "second, edited")
	edited.MediaItems = append(edited.MediaItems, &domain.MediaItem{ID: "i1", Type: domain.MediaImage, Image: &domain.ImageContent{AssetID: "a1", Alt: "diagram"}})
	requireOK(t, repo.SaveCardVersion(ctx, edited))

	got, cerr := repo.GetCardVersion(ctx, "c1", 2)
	requireOK(t, cerr)
	if got.MediaItems[0].Text.Markdown != "second, edited" || len(got.MediaItems) != 2 ||
		got.MediaItems[1].Image == nil || got.MediaItems[1].Image.AssetID != "a1" || got.MediaItems[1].Text != nil {
		t.Fatalf("draft not overwritten: %+v", got)
	}
	_, cerr = repo.GetCardVersion(ctx, "c1", 9)
	requireCode(t, cerr, lib.ErrorCodeNotFound)

	versions, cerr := repo.ListCardVersions(ctx, "c1")
	requireOK(t, cerr)
	if len(versions) != 2 || versions[0].Version != 1 || versions[1].Version != 2 {
		t.Fatalf("versions not oldest first: %+v", versions)
	}

	// Batch lookup keeps the requested order and skips missing refs.
	batch, cerr := repo.GetCardVersions(ctx, []domain.CardRef{{CardID: "c1", Version: 2}, {CardID: "zz", Version: 1}, {CardID: "c1", Version: 1}})
	requireOK(t, cerr)
	if len(batch) != 2 || batch[0].Version != 2 || batch[1].Version != 1 {
		t.Fatalf("batch order wrong: %+v", batch)
	}
}

func TestDeckRepository(t *testing.T) {
	db, ctx := newTestDB(t)
	repo := NewMongoDeckRepository(db)

	requireOK(t, repo.CreateDeck(ctx, &domain.Deck{ID: "d1", AuthorID: "u1", CreatedAt: 1}))
	requireCode(t, repo.CreateDeck(ctx, &domain.Deck{ID: "d1", AuthorID: "u1"}), ErrCodeAlreadyExists)
	_, cerr := repo.GetDeck(ctx, "d1")
	requireOK(t, cerr)

	deck := func(id string, v int, status domain.VersionStatus, tags ...string) *domain.DeckVersion {
		return &domain.DeckVersion{
			DeckID: id, Version: v, Status: status, ContentHash: "sha256:x", Title: fmt.Sprintf("%s v%d", id, v),
			Cards: []domain.CardRef{{CardID: "c1", Version: 1}}, Tags: tags,
			Checks: []*domain.Check{{ID: "k1", Prompt: "Why?", Answer: "Because"}},
		}
	}
	for _, v := range []*domain.DeckVersion{
		deck("d1", 1, domain.StatusPublished, "raft"),
		deck("d1", 2, domain.StatusPublished, "raft", "cap"),
		deck("d1", 3, domain.StatusDraft, "raft"),
		deck("d2", 1, domain.StatusPublished, "cap"),
		deck("d3", 1, domain.StatusInReview, "raft"),
	} {
		requireOK(t, repo.SaveDeckVersion(ctx, v))
	}

	got, cerr := repo.GetDeckVersion(ctx, "d1", 2)
	requireOK(t, cerr)
	if got.Title != "d1 v2" || got.Checks[0].Answer != "Because" {
		t.Fatalf("unexpected deck version: %+v", got)
	}
	versions, cerr := repo.ListDeckVersions(ctx, "d1")
	requireOK(t, cerr)
	if len(versions) != 3 || versions[2].Version != 3 {
		t.Fatalf("versions: %+v", versions)
	}

	tests := []struct {
		name   string
		filter *PublishedDeckFilter
		want   []string // "deck:version"
	}{
		{"all published, latest each", &PublishedDeckFilter{}, []string{"d1:2", "d2:1"}},
		{"by tag", &PublishedDeckFilter{Tag: "cap"}, []string{"d1:2", "d2:1"}},
		{"tag only on an older version", &PublishedDeckFilter{Tag: "raft"}, []string{"d1:2"}},
		{"by deck ids", &PublishedDeckFilter{DeckIDs: []string{"d2", "d3"}}, []string{"d2:1"}},
		{"empty deck id list", &PublishedDeckFilter{DeckIDs: []string{}}, []string{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			list, cerr := repo.ListLatestPublishedDeckVersions(ctx, tt.filter)
			requireOK(t, cerr)
			got := make([]string, len(list))
			for i, v := range list {
				got[i] = fmt.Sprintf("%s:%d", v.DeckID, v.Version)
			}
			if !slices.Equal(got, tt.want) {
				t.Fatalf("got %v, want %v", got, tt.want)
			}
		})
	}
}

func TestTrackRepository(t *testing.T) {
	db, ctx := newTestDB(t)
	repo := NewMongoTrackRepository(db)

	requireOK(t, repo.CreateTrack(ctx, &domain.Track{ID: "t1", AuthorID: "u1", CreatedAt: 1}))
	requireCode(t, repo.CreateTrack(ctx, &domain.Track{ID: "t1"}), ErrCodeAlreadyExists)
	steps := []domain.TrackStep{domain.DeckStep("d1"), domain.TrackStepOf("t2")}
	requireOK(t, repo.SaveTrackVersion(ctx, &domain.TrackVersion{TrackID: "t1", Version: 1, Status: domain.StatusDraft, Title: "DS", Steps: steps}))

	got, cerr := repo.GetTrackVersion(ctx, "t1", 1)
	requireOK(t, cerr)
	if !slices.Equal(got.Steps, steps) {
		t.Fatalf("steps = %v", got.Steps)
	}
	versions, cerr := repo.ListTrackVersions(ctx, "t1")
	requireOK(t, cerr)
	if len(versions) != 1 {
		t.Fatalf("versions: %+v", versions)
	}
	_, cerr = repo.GetTrack(ctx, "nope")
	requireCode(t, cerr, lib.ErrorCodeNotFound)

	// Latest published version per track, in publishing order.
	requireOK(t, repo.SaveTrackVersion(ctx, &domain.TrackVersion{TrackID: "t1", Version: 2, Status: domain.StatusPublished, Title: "DS", Steps: steps, PublishedAt: 20}))
	requireOK(t, repo.SaveTrackVersion(ctx, &domain.TrackVersion{TrackID: "t1", Version: 3, Status: domain.StatusDraft, Title: "DS v3"}))
	requireOK(t, repo.SaveTrackVersion(ctx, &domain.TrackVersion{TrackID: "t2", Version: 1, Status: domain.StatusPublished, Title: "Series", PublishedAt: 10}))
	published, cerr := repo.ListLatestPublishedTrackVersions(ctx)
	requireOK(t, cerr)
	if len(published) != 2 || published[0].TrackID != "t2" || published[1].TrackID != "t1" || published[1].Version != 2 {
		t.Fatalf("published = %+v", published)
	}
}

func TestTrackVersionsSavedBeforeStepsReadAsDeckSteps(t *testing.T) {
	db, ctx := newTestDB(t)
	repo := NewMongoTrackRepository(db)
	// A document in the shape used before tracks could nest.
	_, err := db.Create(ctx.Ctx, CollectionTrackVersions, map[string]any{
		"id": "old:v1", "trackId": "old", "version": 1, "status": "published", "title": "Old", "deckIds": []string{"d1", "d2"},
	})
	if err != nil {
		t.Fatal(err)
	}
	got, cerr := repo.GetTrackVersion(ctx, "old", 1)
	requireOK(t, cerr)
	if !slices.Equal(got.Steps, []domain.TrackStep{domain.DeckStep("d1"), domain.DeckStep("d2")}) {
		t.Fatalf("legacy deck ids become deck steps: %v", got.Steps)
	}
}

func TestRelationRepository(t *testing.T) {
	db, ctx := newTestDB(t)
	repo := NewMongoRelationRepository(db)

	rels := []*domain.Relation{
		{ID: "r1", From: domain.CardNode("b"), To: domain.CardNode("a"), Type: domain.RelationRequires, Status: domain.StatusPublished},
		{ID: "r2", From: domain.CardNode("c"), To: domain.CardNode("b"), Type: domain.RelationRequires, Status: domain.StatusDraft},
		{ID: "r3", From: domain.CardNode("b"), To: domain.CardNode("x"), Type: domain.RelationUpdates, Status: domain.StatusDraft, Data: map[string]string{"reason": "new release"}},
		{ID: "r4", From: domain.DeckNode("b"), To: domain.DeckNode("a"), Type: domain.RelationRequires, Status: domain.StatusPublished},
	}
	for _, r := range rels {
		requireOK(t, repo.Save(ctx, r))
	}

	got, cerr := repo.Get(ctx, "r3")
	requireOK(t, cerr)
	if got.Data["reason"] != "new release" || got.From != domain.CardNode("b") {
		t.Fatalf("relation not stored intact: %+v", got)
	}

	ids := func(list []*domain.Relation) []string {
		out := make([]string, len(list))
		for i, r := range list {
			out[i] = r.ID
		}
		return out
	}

	from, cerr := repo.ListFrom(ctx, []domain.NodeRef{domain.CardNode("b")})
	requireOK(t, cerr)
	if !slices.Equal(ids(from), []string{"r1", "r3"}) {
		t.Fatalf("ListFrom card b = %v (deck b must not match)", ids(from))
	}
	byIDs, cerr := repo.ListByIDs(ctx, []string{"r4", "nope", "r2"})
	requireOK(t, cerr)
	if !slices.Equal(ids(byIDs), []string{"r2", "r4"}) {
		t.Fatalf("ListByIDs = %v", ids(byIDs))
	}
	byType, cerr := repo.ListByTypes(ctx, []domain.RelationType{domain.RelationRequires})
	requireOK(t, cerr)
	if !slices.Equal(ids(byType), []string{"r1", "r2", "r4"}) {
		t.Fatalf("ListByTypes = %v", ids(byType))
	}

	requireOK(t, repo.Delete(ctx, "r2"))
	requireCode(t, repo.Delete(ctx, "r2"), lib.ErrorCodeNotFound)
	_, cerr = repo.Get(ctx, "r2")
	requireCode(t, cerr, lib.ErrorCodeNotFound)
}

func TestTagRepository(t *testing.T) {
	db, ctx := newTestDB(t)
	repo := NewMongoTagRepository(db)

	requireOK(t, repo.Create(ctx, &domain.Tag{Slug: "raft", Name: "Raft"}))
	requireOK(t, repo.Create(ctx, &domain.Tag{Slug: "cap", Name: "CAP theorem"}))
	requireCode(t, repo.Create(ctx, &domain.Tag{Slug: "raft", Name: "Again"}), ErrCodeAlreadyExists)

	tag, cerr := repo.Get(ctx, "cap")
	requireOK(t, cerr)
	if tag.Name != "CAP theorem" {
		t.Fatalf("tag = %+v", tag)
	}
	list, cerr := repo.List(ctx)
	requireOK(t, cerr)
	if len(list) != 2 || list[0].Slug != "cap" || list[1].Slug != "raft" {
		t.Fatalf("list not ordered by slug: %+v", list)
	}
}

func TestMediaAssetRepository(t *testing.T) {
	db, ctx := newTestDB(t)
	repo := NewMongoMediaAssetRepository(db)

	asset := &domain.MediaAsset{ID: "a1", Type: domain.MediaImage, StorageKey: "assets/a1", MimeType: "image/png", SizeBytes: 10, SHA256: "ab", UploadedBy: "u1", CreatedAt: 1}
	requireOK(t, repo.Create(ctx, asset))
	requireCode(t, repo.Create(ctx, asset), ErrCodeAlreadyExists)

	got, cerr := repo.Get(ctx, "a1")
	requireOK(t, cerr)
	if *got != *asset {
		t.Fatalf("got %+v", got)
	}
	many, cerr := repo.GetMany(ctx, []string{"a1", "a2"})
	requireOK(t, cerr)
	if len(many) != 1 || many["a1"] == nil {
		t.Fatalf("GetMany = %+v", many)
	}
}

func TestTransactionManager(t *testing.T) {
	db, ctx := newTestDB(t)
	tx := NewMongoTransactionManager(db)
	cards := NewMongoCardRepository(db)

	t.Run("commit", func(t *testing.T) {
		requireOK(t, tx.WithTransaction(ctx, func(txCtx lib.CustomContext) lib.CustomError {
			if cerr := cards.CreateCard(txCtx, &domain.Card{ID: "ok1", AuthorID: "u1"}); cerr.IsNotEmpty() {
				return cerr
			}
			return cards.SaveCardVersion(txCtx, cardVersion("ok1", 1, domain.StatusDraft, "x"))
		}))
		_, cerr := cards.GetCardVersion(ctx, "ok1", 1)
		requireOK(t, cerr)
	})

	t.Run("rollback returns the callback's error", func(t *testing.T) {
		cerr := tx.WithTransaction(ctx, func(txCtx lib.CustomContext) lib.CustomError {
			if cerr := cards.CreateCard(txCtx, &domain.Card{ID: "rb1", AuthorID: "u1"}); cerr.IsNotEmpty() {
				return cerr
			}
			return lib.NewCustomErrorWithError(txCtx, lib.ErrorCodeInvalidRequest, "validation failed")
		})
		requireCode(t, cerr, lib.ErrorCodeInvalidRequest)
		_, cerr = cards.GetCard(ctx, "rb1")
		requireCode(t, cerr, lib.ErrorCodeNotFound)
	})
}
