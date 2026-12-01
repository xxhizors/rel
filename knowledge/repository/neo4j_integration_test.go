//go:build integration

// Integration tests against a real Neo4j (docker compose up -d neo4j).
// Neo4j Community has a single database, so each test uses its own id prefix
// and deletes only its own nodes. Override with REL_NEO4J_URI and
// REL_NEO4J_PASSWORD.

package repository

import (
	"context"
	"fmt"
	"os"
	"reflect"
	"slices"
	"testing"
	"time"

	"rel/knowledge/domain"
	"rel/pkg/lib"
	"rel/pkg/neo4j"
)

type graphTest struct {
	t    *testing.T
	db   *neo4j.Neo4j
	repo *Neo4jGraphRepository
	ctx  lib.CustomContext
	p    string // id prefix for this test
}

func newGraphTest(t *testing.T) *graphTest {
	t.Helper()
	uri := os.Getenv("REL_NEO4J_URI")
	if uri == "" {
		uri = "bolt://localhost:7687"
	}
	password := os.Getenv("REL_NEO4J_PASSWORD")
	if password == "" {
		password = "relpassword"
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	t.Cleanup(cancel)
	db, err := neo4j.InitialiseNeo4j(ctx, &neo4j.Neo4jConfig{URI: uri, Username: "neo4j", Password: password})
	if err != nil {
		t.Fatalf("connect to Neo4j at %s (is docker compose up?): %v", uri, err)
	}
	g := &graphTest{t: t, db: db, repo: NewNeo4jGraphRepository(db), ctx: lib.NewCustomContext(ctx), p: fmt.Sprintf("t%d_", time.Now().UnixNano())}
	requireOK(t, g.repo.EnsureSchema(g.ctx))
	t.Cleanup(func() {
		_, _ = db.Write(context.Background(), `
			MATCH (n)
			WHERE n.id STARTS WITH $p OR n.cardId STARTS WITH $p OR n.deckId STARTS WITH $p
			   OR n.trackId STARTS WITH $p OR n.slug STARTS WITH $p
			DETACH DELETE n`, map[string]any{"p": g.p})
		_ = db.Close(context.Background())
	})
	return g
}

// id returns a test-scoped id.
func (g *graphTest) id(s string) string { return g.p + s }

// strings runs a read query and returns column col of every row.
func (g *graphTest) strings(query, col string, params map[string]any) []string {
	g.t.Helper()
	records, err := g.db.Read(context.Background(), query, params)
	if err != nil {
		g.t.Fatalf("query: %v", err)
	}
	out := make([]string, len(records))
	for i, r := range records {
		v, _ := r.Get(col)
		out[i] = fmt.Sprint(v)
	}
	return out
}

func TestGraphSchemaIsRepeatable(t *testing.T) {
	g := newGraphTest(t)
	requireOK(t, g.repo.EnsureSchema(g.ctx))
}

func TestGraphCardVersionTags(t *testing.T) {
	g := newGraphTest(t)
	card := g.id("c1")
	requireOK(t, g.repo.UpsertCard(g.ctx, &domain.Card{ID: card, AuthorID: "u1"}))
	v := &domain.CardVersion{CardID: card, Version: 1, Status: domain.StatusPublished, ContentHash: "sha256:a", Tags: []string{g.id("raft"), g.id("cap")}}
	requireOK(t, g.repo.UpsertCardVersion(g.ctx, v))

	tags := func() []string {
		return g.strings(`MATCH (:CardVersion {cardId: $c, version: 1})-[:TAGGED]->(t:Tag) RETURN t.slug AS slug ORDER BY slug`, "slug", map[string]any{"c": card})
	}
	if got := tags(); !slices.Equal(got, []string{g.id("cap"), g.id("raft")}) {
		t.Fatalf("tags = %v", got)
	}

	// Re-upsert: hash and tags are replaced, nothing is duplicated.
	v.ContentHash, v.Tags = "sha256:x", []string{g.id("raft")}
	requireOK(t, g.repo.UpsertCardVersion(g.ctx, v))
	requireOK(t, g.repo.UpsertCardVersion(g.ctx, v))
	if got := tags(); !slices.Equal(got, []string{g.id("raft")}) {
		t.Fatalf("tags after update = %v", got)
	}
	if got := g.strings(`MATCH (:Card {id: $c})-[:HAS_VERSION]->(v:CardVersion) RETURN v.contentHash AS h`, "h", map[string]any{"c": card}); !slices.Equal(got, []string{"sha256:x"}) {
		t.Fatalf("versions = %v (expected exactly one, with the new hash)", got)
	}
}

func TestGraphDeckVersionPinsAndPinningLookup(t *testing.T) {
	g := newGraphTest(t)
	c1, c2, deck := g.id("c1"), g.id("c2"), g.id("d1")
	requireOK(t, g.repo.UpsertDeck(g.ctx, &domain.Deck{ID: deck, AuthorID: "u1"}))
	v1 := &domain.DeckVersion{DeckID: deck, Version: 1, Status: domain.StatusPublished, Title: "Replication",
		Cards: []domain.CardRef{{CardID: c2, Version: 1}, {CardID: c1, Version: 3}}}
	requireOK(t, g.repo.UpsertDeckVersion(g.ctx, v1))

	order := g.strings(`MATCH (:DeckVersion {deckId: $d, version: 1})-[r:CONTAINS]->(cv:CardVersion)
		RETURN cv.cardId + ':' + toString(cv.version) AS ref ORDER BY r.position`, "ref", map[string]any{"d": deck})
	if !slices.Equal(order, []string{c2 + ":1", c1 + ":3"}) {
		t.Fatalf("pinned order = %v", order)
	}

	// Re-upsert with different cards replaces the pins.
	v1.Cards = []domain.CardRef{{CardID: c1, Version: 4}}
	requireOK(t, g.repo.UpsertDeckVersion(g.ctx, v1))
	v2 := &domain.DeckVersion{DeckID: deck, Version: 2, Status: domain.StatusPublished, Title: "Replication",
		Cards: []domain.CardRef{{CardID: c1, Version: 5}}}
	requireOK(t, g.repo.UpsertDeckVersion(g.ctx, v2))

	pins, cerr := g.repo.ListDeckVersionsPinningCard(g.ctx, c1)
	requireOK(t, cerr)
	want := []*PinningDeckVersion{
		{DeckID: deck, DeckVersion: 1, CardVersion: 4},
		{DeckID: deck, DeckVersion: 2, CardVersion: 5},
	}
	if !reflect.DeepEqual(pins, want) {
		t.Fatalf("pins = %s, want %s", fmtPins(pins), fmtPins(want))
	}
	if pins, _ := g.repo.ListDeckVersionsPinningCard(g.ctx, c2); len(pins) != 0 {
		t.Fatalf("c2 should no longer be pinned: %+v", pins)
	}
}

func TestGraphTrackVersionDecks(t *testing.T) {
	g := newGraphTest(t)
	track, d1, d2, nested := g.id("t1"), g.id("d1"), g.id("d2"), g.id("t2")
	requireOK(t, g.repo.UpsertTrack(g.ctx, &domain.Track{ID: track, AuthorID: "u1"}))
	requireOK(t, g.repo.UpsertTrackVersion(g.ctx, &domain.TrackVersion{TrackID: track, Version: 1, Status: domain.StatusPublished, Title: "DS",
		Steps: []domain.TrackStep{domain.DeckStep(d2), domain.TrackStepOf(nested), domain.DeckStep(d1)}}))
	got := g.strings(`MATCH (:TrackVersion {trackId: $t, version: 1})-[r:INCLUDES]->(n) RETURN n.id AS id ORDER BY r.position`, "id", map[string]any{"t": track})
	if !slices.Equal(got, []string{d2, nested, d1}) {
		t.Fatalf("track steps = %v", got)
	}
	if kinds := g.strings(`MATCH (:TrackVersion {trackId: $t, version: 1})-[:INCLUDES]->(n:Track) RETURN n.id AS id`, "id", map[string]any{"t": track}); !slices.Equal(kinds, []string{nested}) {
		t.Fatalf("nested track is a Track node: %v", kinds)
	}
}

func TestGraphRelations(t *testing.T) {
	g := newGraphTest(t)
	a, b, c, x := domain.CardNode(g.id("a")), domain.CardNode(g.id("b")), domain.CardNode(g.id("c")), domain.CardNode(g.id("x"))
	rel := func(id string, from, to domain.NodeRef, typ domain.RelationType) *domain.Relation {
		return &domain.Relation{ID: g.id(id), From: from, To: to, Type: typ, Status: domain.StatusPublished}
	}
	ids := func(rels []*domain.Relation) []string {
		out := make([]string, len(rels))
		for i, r := range rels {
			out[i] = r.ID
		}
		return out
	}

	// c requires b, b requires a; x requires a (a branch not reachable from c).
	requireOK(t, g.repo.UpsertRelation(g.ctx, rel("r1", b, a, domain.RelationRequires)))
	requireOK(t, g.repo.UpsertRelation(g.ctx, rel("r2", c, b, domain.RelationRequires)))
	requireOK(t, g.repo.UpsertRelation(g.ctx, rel("r5", x, a, domain.RelationRequires)))
	requireOK(t, g.repo.UpsertRelation(g.ctx, rel("r6", c, x, domain.RelationFollows)))

	reach := []struct {
		name string
		from domain.NodeRef
		want []string
	}{
		{"whole chain from c", c, []string{g.id("r1"), g.id("r2")}},
		{"one step from b", b, []string{g.id("r1")}},
		{"nothing from a", a, []string{}},
		{"deck with the same id is a different node", domain.DeckNode(g.id("c")), []string{}},
	}
	for _, tt := range reach {
		t.Run(tt.name, func(t *testing.T) {
			got, cerr := g.repo.ReachableFrom(g.ctx, tt.from, domain.RelationRequires)
			requireOK(t, cerr)
			if !slices.Equal(ids(got), tt.want) {
				t.Fatalf("ReachableFrom = %v, want %v", ids(got), tt.want)
			}
		})
	}

	t.Run("returned relations carry their ends", func(t *testing.T) {
		got, cerr := g.repo.ReachableFrom(g.ctx, b, domain.RelationRequires)
		requireOK(t, cerr)
		want := rel("r1", b, a, domain.RelationRequires)
		if len(got) != 1 || got[0].ID != want.ID || got[0].From != want.From || got[0].To != want.To || got[0].Type != want.Type {
			t.Fatalf("got %+v, want %+v", got, want)
		}
	})

	t.Run("re-upsert does not duplicate", func(t *testing.T) {
		requireOK(t, g.repo.UpsertRelation(g.ctx, rel("r2", c, b, domain.RelationRequires)))
		got := g.strings(`MATCH ()-[r:REQUIRES {id: $id}]->() RETURN r.id AS id`, "id", map[string]any{"id": g.id("r2")})
		if len(got) != 1 {
			t.Fatalf("relation r2 appears %d times", len(got))
		}
	})

	t.Run("data is stored with a prefix and replaced", func(t *testing.T) {
		r := rel("r3", b, a, domain.RelationContradicts)
		r.Data = map[string]string{"reason": "wrong figure", "source": "https://x"}
		requireOK(t, g.repo.UpsertRelation(g.ctx, r))
		r.Data = map[string]string{"reason": "corrected figure"}
		requireOK(t, g.repo.UpsertRelation(g.ctx, r))
		got := g.strings(`MATCH ()-[r:CONTRADICTS {id: $id}]->() RETURN coalesce(r.data_reason, '') + '|' + coalesce(r.data_source, '') AS d`, "d", map[string]any{"id": g.id("r3")})
		if !slices.Equal(got, []string{"corrected figure|"}) {
			t.Fatalf("relation data = %v", got)
		}
	})

	t.Run("delete is idempotent", func(t *testing.T) {
		requireOK(t, g.repo.DeleteRelation(g.ctx, g.id("r1")))
		requireOK(t, g.repo.DeleteRelation(g.ctx, g.id("r1")))
		got, cerr := g.repo.ReachableFrom(g.ctx, b, domain.RelationRequires)
		requireOK(t, cerr)
		if len(got) != 0 {
			t.Fatalf("deleted relation still reachable: %v", ids(got))
		}
	})

	t.Run("deck to deck", func(t *testing.T) {
		d1, d2 := domain.DeckNode(g.id("d1")), domain.DeckNode(g.id("d2"))
		requireOK(t, g.repo.UpsertRelation(g.ctx, rel("r4", d2, d1, domain.RelationRequires)))
		got, cerr := g.repo.ReachableFrom(g.ctx, d2, domain.RelationRequires)
		requireOK(t, cerr)
		if !slices.Equal(ids(got), []string{g.id("r4")}) || got[0].To != d1 {
			t.Fatalf("deck reach = %+v", got)
		}
	})
}

func TestGraphTag(t *testing.T) {
	g := newGraphTest(t)
	slug := g.id("raft")
	requireOK(t, g.repo.UpsertTag(g.ctx, &domain.Tag{Slug: slug, Name: "Raft"}))
	requireOK(t, g.repo.UpsertTag(g.ctx, &domain.Tag{Slug: slug, Name: "Raft consensus"}))
	if got := g.strings(`MATCH (t:Tag {slug: $s}) RETURN t.name AS n`, "n", map[string]any{"s": slug}); !slices.Equal(got, []string{"Raft consensus"}) {
		t.Fatalf("tag = %v", got)
	}
}

func fmtPins(pins []*PinningDeckVersion) string {
	out := make([]string, len(pins))
	for i, p := range pins {
		out[i] = fmt.Sprintf("%+v", *p)
	}
	return fmt.Sprint(out)
}
