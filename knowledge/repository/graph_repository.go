package repository

import (
	"fmt"
	"slices"
	"strings"

	"rel/knowledge/domain"
	"rel/pkg/lib"
	"rel/pkg/neo4j"
)

//go:generate go run github.com/petergtz/pegomock/v4/pegomock generate --output=mock_base_graph_repository.go --package=repository --self_package=rel/knowledge/repository BaseGraphRepository

// ErrCodeGraphError is returned when the graph database fails.
const ErrCodeGraphError lib.ErrorCode = "GraphError"

// PinningDeckVersion is a published deck version that pins some version of a
// card.
type PinningDeckVersion struct {
	DeckID      string
	DeckVersion int
	CardVersion int
}

// BaseGraphRepository keeps the Neo4j projection of the published knowledge
// graph and answers graph questions. Only published content is written here
// (on approval); drafts and in-review content live in MongoDB only, so every
// node and relationship in the graph is published. MongoDB stays the source of
// truth: every upsert copies only the fields the graph needs, and repeating
// one is harmless.
//
// Queries stay within the openCypher subset that AWS Neptune also supports
// (no APOC, no Neo4j-only syntax), so the projection can move later.
type BaseGraphRepository interface {
	// EnsureSchema creates uniqueness constraints and indexes. Safe to repeat.
	EnsureSchema(ctx lib.CustomContext) lib.CustomError

	UpsertCard(ctx lib.CustomContext, card *domain.Card) lib.CustomError
	// UpsertCardVersion sets the content hash and replaces its tags.
	UpsertCardVersion(ctx lib.CustomContext, v *domain.CardVersion) lib.CustomError
	UpsertDeck(ctx lib.CustomContext, deck *domain.Deck) lib.CustomError
	// UpsertDeckVersion sets hash and title and replaces its pinned cards and
	// tags.
	UpsertDeckVersion(ctx lib.CustomContext, v *domain.DeckVersion) lib.CustomError
	UpsertTrack(ctx lib.CustomContext, track *domain.Track) lib.CustomError
	// UpsertTrackVersion sets hash and title and replaces its steps (INCLUDES
	// edges to decks and nested tracks, with their position).
	UpsertTrackVersion(ctx lib.CustomContext, v *domain.TrackVersion) lib.CustomError
	UpsertTag(ctx lib.CustomContext, tag *domain.Tag) lib.CustomError
	// UpsertRelation creates or replaces the relation with this id.
	UpsertRelation(ctx lib.CustomContext, rel *domain.Relation) lib.CustomError
	// DeleteRelation removes the relation if present; deleting a missing
	// relation is not an error.
	DeleteRelation(ctx lib.CustomContext, id string) lib.CustomError

	// ReachableFrom returns every relation of relType on a path starting at
	// node, i.e. the part of the graph reachable from node along relType. Each
	// relation is returned once, ordered by id.
	ReachableFrom(ctx lib.CustomContext, node domain.NodeRef, relType domain.RelationType) ([]*domain.Relation, lib.CustomError)
	// ListDeckVersionsPinningCard returns every deck version that pins any
	// version of cardID, ordered by deck and version.
	ListDeckVersionsPinningCard(ctx lib.CustomContext, cardID string) ([]*PinningDeckVersion, lib.CustomError)
}

// Node labels and relationship types come from closed lists, never from user
// input, so they are safe to place into query text.
var nodeLabels = map[domain.NodeKind]string{
	domain.NodeCard: "Card",
	domain.NodeDeck: "Deck",
}

var relationshipTypes = map[domain.RelationType]string{
	domain.RelationRequires:    "REQUIRES",
	domain.RelationFollows:     "FOLLOWS",
	domain.RelationUpdates:     "UPDATES",
	domain.RelationContradicts: "CONTRADICTS",
	domain.RelationSeeAlso:     "SEE_ALSO",
}

// relationDataPrefix marks relation data stored as relationship properties.
const relationDataPrefix = "data_"

type Neo4jGraphRepository struct {
	db neo4j.BaseNeo4j
}

func NewNeo4jGraphRepository(db neo4j.BaseNeo4j) *Neo4jGraphRepository {
	return &Neo4jGraphRepository{db: db}
}

func (r *Neo4jGraphRepository) graphErr(ctx lib.CustomContext, err error, what string) lib.CustomError {
	if err == nil {
		return lib.EmptyCustomError()
	}
	return lib.NewCustomError(ctx, ErrCodeGraphError, fmt.Errorf("%s: %w", what, err))
}

func (r *Neo4jGraphRepository) EnsureSchema(ctx lib.CustomContext) lib.CustomError {
	statements := []string{
		"CREATE CONSTRAINT card_id IF NOT EXISTS FOR (n:Card) REQUIRE n.id IS UNIQUE",
		"CREATE CONSTRAINT deck_id IF NOT EXISTS FOR (n:Deck) REQUIRE n.id IS UNIQUE",
		"CREATE CONSTRAINT track_id IF NOT EXISTS FOR (n:Track) REQUIRE n.id IS UNIQUE",
		"CREATE CONSTRAINT tag_slug IF NOT EXISTS FOR (n:Tag) REQUIRE n.slug IS UNIQUE",
		"CREATE CONSTRAINT card_version_key IF NOT EXISTS FOR (n:CardVersion) REQUIRE (n.cardId, n.version) IS UNIQUE",
		"CREATE CONSTRAINT deck_version_key IF NOT EXISTS FOR (n:DeckVersion) REQUIRE (n.deckId, n.version) IS UNIQUE",
		"CREATE CONSTRAINT track_version_key IF NOT EXISTS FOR (n:TrackVersion) REQUIRE (n.trackId, n.version) IS UNIQUE",
	}
	for _, t := range relationshipTypes {
		statements = append(statements, fmt.Sprintf("CREATE INDEX rel_%s_id IF NOT EXISTS FOR ()-[r:%s]-() ON (r.id)", t, t))
	}
	// Schema changes cannot share a transaction with each other, so run them
	// one by one.
	for _, s := range statements {
		if _, err := r.db.Write(ctx.Ctx, s, nil); err != nil {
			return r.graphErr(ctx, err, "ensure schema")
		}
	}
	return lib.EmptyCustomError()
}

func (r *Neo4jGraphRepository) UpsertCard(ctx lib.CustomContext, card *domain.Card) lib.CustomError {
	_, err := r.db.Write(ctx.Ctx, `MERGE (c:Card {id: $id}) SET c.authorId = $authorId`,
		map[string]any{"id": card.ID, "authorId": card.AuthorID})
	return r.graphErr(ctx, err, "upsert card "+card.ID)
}

func (r *Neo4jGraphRepository) UpsertCardVersion(ctx lib.CustomContext, v *domain.CardVersion) lib.CustomError {
	key := map[string]any{"cardId": v.CardID, "version": v.Version}
	err := r.db.WriteMany(ctx.Ctx, []*neo4j.Query{
		{Cypher: `
			MERGE (c:Card {id: $cardId})
			MERGE (v:CardVersion {cardId: $cardId, version: $version})
			SET v.contentHash = $contentHash
			MERGE (c)-[:HAS_VERSION]->(v)`,
			Params: merge(key, map[string]any{"contentHash": v.ContentHash})},
		replaceTagsQuery("CardVersion", "cardId", key, v.Tags),
	})
	return r.graphErr(ctx, err, fmt.Sprintf("upsert card version %s v%d", v.CardID, v.Version))
}

func (r *Neo4jGraphRepository) UpsertDeck(ctx lib.CustomContext, deck *domain.Deck) lib.CustomError {
	_, err := r.db.Write(ctx.Ctx, `MERGE (d:Deck {id: $id}) SET d.authorId = $authorId`,
		map[string]any{"id": deck.ID, "authorId": deck.AuthorID})
	return r.graphErr(ctx, err, "upsert deck "+deck.ID)
}

func (r *Neo4jGraphRepository) UpsertDeckVersion(ctx lib.CustomContext, v *domain.DeckVersion) lib.CustomError {
	key := map[string]any{"deckId": v.DeckID, "version": v.Version}
	cards := make([]map[string]any, len(v.Cards))
	for i, c := range v.Cards {
		cards[i] = map[string]any{"cardId": c.CardID, "version": c.Version, "position": i}
	}
	err := r.db.WriteMany(ctx.Ctx, []*neo4j.Query{
		{Cypher: `
			MERGE (d:Deck {id: $deckId})
			MERGE (v:DeckVersion {deckId: $deckId, version: $version})
			SET v.contentHash = $contentHash, v.title = $title
			MERGE (d)-[:HAS_VERSION]->(v)`,
			Params: merge(key, map[string]any{"contentHash": v.ContentHash, "title": v.Title})},
		{Cypher: `
			MATCH (v:DeckVersion {deckId: $deckId, version: $version})
			OPTIONAL MATCH (v)-[old:CONTAINS]->()
			DELETE old`,
			Params: key},
		{Cypher: `
			MATCH (v:DeckVersion {deckId: $deckId, version: $version})
			UNWIND $cards AS card
			MERGE (cv:CardVersion {cardId: card.cardId, version: card.version})
			CREATE (v)-[:CONTAINS {position: card.position}]->(cv)`,
			Params: merge(key, map[string]any{"cards": cards})},
		replaceTagsQuery("DeckVersion", "deckId", key, v.Tags),
	})
	return r.graphErr(ctx, err, fmt.Sprintf("upsert deck version %s v%d", v.DeckID, v.Version))
}

func (r *Neo4jGraphRepository) UpsertTrack(ctx lib.CustomContext, track *domain.Track) lib.CustomError {
	_, err := r.db.Write(ctx.Ctx, `MERGE (t:Track {id: $id}) SET t.authorId = $authorId`,
		map[string]any{"id": track.ID, "authorId": track.AuthorID})
	return r.graphErr(ctx, err, "upsert track "+track.ID)
}

func (r *Neo4jGraphRepository) UpsertTrackVersion(ctx lib.CustomContext, v *domain.TrackVersion) lib.CustomError {
	key := map[string]any{"trackId": v.TrackID, "version": v.Version}
	var decks, tracks []map[string]any
	for i, step := range v.Steps {
		row := map[string]any{"id": step.ID, "position": i}
		if step.Kind == domain.StepTrack {
			tracks = append(tracks, row)
		} else {
			decks = append(decks, row)
		}
	}
	err := r.db.WriteMany(ctx.Ctx, []*neo4j.Query{
		{Cypher: `
			MERGE (t:Track {id: $trackId})
			MERGE (v:TrackVersion {trackId: $trackId, version: $version})
			SET v.contentHash = $contentHash, v.title = $title
			MERGE (t)-[:HAS_VERSION]->(v)`,
			Params: merge(key, map[string]any{"contentHash": v.ContentHash, "title": v.Title})},
		{Cypher: `
			MATCH (v:TrackVersion {trackId: $trackId, version: $version})
			OPTIONAL MATCH (v)-[old:INCLUDES]->()
			DELETE old`,
			Params: key},
		{Cypher: `
			MATCH (v:TrackVersion {trackId: $trackId, version: $version})
			UNWIND $decks AS deck
			MERGE (d:Deck {id: deck.id})
			CREATE (v)-[:INCLUDES {position: deck.position}]->(d)`,
			Params: merge(key, map[string]any{"decks": decks})},
		{Cypher: `
			MATCH (v:TrackVersion {trackId: $trackId, version: $version})
			UNWIND $tracks AS track
			MERGE (t:Track {id: track.id})
			CREATE (v)-[:INCLUDES {position: track.position}]->(t)`,
			Params: merge(key, map[string]any{"tracks": tracks})},
	})
	return r.graphErr(ctx, err, fmt.Sprintf("upsert track version %s v%d", v.TrackID, v.Version))
}

func (r *Neo4jGraphRepository) UpsertTag(ctx lib.CustomContext, tag *domain.Tag) lib.CustomError {
	_, err := r.db.Write(ctx.Ctx, `MERGE (t:Tag {slug: $slug}) SET t.name = $name`,
		map[string]any{"slug": tag.Slug, "name": tag.Name})
	return r.graphErr(ctx, err, "upsert tag "+tag.Slug)
}

func (r *Neo4jGraphRepository) UpsertRelation(ctx lib.CustomContext, rel *domain.Relation) lib.CustomError {
	fromLabel, ok1 := nodeLabels[rel.From.Kind]
	toLabel, ok2 := nodeLabels[rel.To.Kind]
	relType, ok3 := relationshipTypes[rel.Type]
	if !ok1 || !ok2 || !ok3 {
		return lib.NewCustomErrorWithError(ctx, lib.ErrorCodeInvalidRequest,
			fmt.Sprintf("relation %s: unsupported kind or type (%s -> %s, %s)", rel.ID, rel.From.Kind, rel.To.Kind, rel.Type))
	}
	props := map[string]any{"id": rel.ID}
	for k, v := range rel.Data {
		props[relationDataPrefix+k] = v
	}
	err := r.db.WriteMany(ctx.Ctx, []*neo4j.Query{
		deleteRelationQuery(rel.ID),
		{Cypher: fmt.Sprintf(`
			MERGE (a:%s {id: $from})
			MERGE (b:%s {id: $to})
			CREATE (a)-[r:%s]->(b)
			SET r = $props`, fromLabel, toLabel, relType),
			Params: map[string]any{"from": rel.From.ID, "to": rel.To.ID, "props": props}},
	})
	return r.graphErr(ctx, err, "upsert relation "+rel.ID)
}

func (r *Neo4jGraphRepository) DeleteRelation(ctx lib.CustomContext, id string) lib.CustomError {
	q := deleteRelationQuery(id)
	_, err := r.db.Write(ctx.Ctx, q.Cypher, q.Params)
	return r.graphErr(ctx, err, "delete relation "+id)
}

func (r *Neo4jGraphRepository) ReachableFrom(ctx lib.CustomContext, node domain.NodeRef, relType domain.RelationType) ([]*domain.Relation, lib.CustomError) {
	label, ok1 := nodeLabels[node.Kind]
	t, ok2 := relationshipTypes[relType]
	if !ok1 || !ok2 {
		return nil, lib.NewCustomErrorWithError(ctx, lib.ErrorCodeInvalidRequest, "unsupported node kind or relation type")
	}
	records, err := r.db.Read(ctx.Ctx, fmt.Sprintf(`
		MATCH p = (:%s {id: $id})-[:%s*1..]->()
		UNWIND relationships(p) AS rel
		WITH DISTINCT rel
		RETURN rel.id AS id, startNode(rel).id AS fromId, endNode(rel).id AS toId
		ORDER BY id`, label, t),
		map[string]any{"id": node.ID})
	if err != nil {
		return nil, r.graphErr(ctx, err, "reachable from "+node.String())
	}
	out := make([]*domain.Relation, 0, len(records))
	for _, rec := range records {
		m := rec.AsMap()
		// A relation type only connects nodes of one kind here (card to card or
		// deck to deck), so both ends share the start node's kind.
		out = append(out, &domain.Relation{
			ID:     asString(m["id"]),
			From:   domain.NodeRef{Kind: node.Kind, ID: asString(m["fromId"])},
			To:     domain.NodeRef{Kind: node.Kind, ID: asString(m["toId"])},
			Type:   relType,
			Status: domain.StatusPublished,
		})
	}
	return out, lib.EmptyCustomError()
}

func (r *Neo4jGraphRepository) ListDeckVersionsPinningCard(ctx lib.CustomContext, cardID string) ([]*PinningDeckVersion, lib.CustomError) {
	records, err := r.db.Read(ctx.Ctx, `
		MATCH (dv:DeckVersion)-[:CONTAINS]->(cv:CardVersion {cardId: $cardId})
		RETURN dv.deckId AS deckId, dv.version AS deckVersion, cv.version AS cardVersion
		ORDER BY deckId, deckVersion`,
		map[string]any{"cardId": cardID})
	if err != nil {
		return nil, r.graphErr(ctx, err, "deck versions pinning card "+cardID)
	}
	out := make([]*PinningDeckVersion, 0, len(records))
	for _, rec := range records {
		m := rec.AsMap()
		out = append(out, &PinningDeckVersion{
			DeckID:      asString(m["deckId"]),
			DeckVersion: asInt(m["deckVersion"]),
			CardVersion: asInt(m["cardVersion"]),
		})
	}
	return out, lib.EmptyCustomError()
}

// replaceTagsQuery replaces a version node's TAGGED relationships with tags.
func replaceTagsQuery(label, idProperty string, key map[string]any, tags []string) *neo4j.Query {
	if tags == nil {
		tags = []string{}
	}
	return &neo4j.Query{
		Cypher: fmt.Sprintf(`
			MATCH (v:%s {%s: $%s, version: $version})
			OPTIONAL MATCH (v)-[old:TAGGED]->()
			DELETE old
			WITH DISTINCT v
			UNWIND $tags AS slug
			MERGE (t:Tag {slug: slug})
			MERGE (v)-[:TAGGED]->(t)`, label, idProperty, idProperty),
		Params: merge(key, map[string]any{"tags": tags}),
	}
}

// deleteRelationQuery names every relation type so the per-type id indexes
// are used instead of scanning all relationships.
func deleteRelationQuery(id string) *neo4j.Query {
	return &neo4j.Query{
		Cypher: "MATCH ()-[r:" + allRelationshipTypes + " {id: $id}]->() DELETE r",
		Params: map[string]any{"id": id},
	}
}

// allRelationshipTypes is "REQUIRES|FOLLOWS|UPDATES|CONTRADICTS" (sorted).
var allRelationshipTypes = func() string {
	types := make([]string, 0, len(relationshipTypes))
	for _, t := range relationshipTypes {
		types = append(types, t)
	}
	slices.Sort(types)
	return strings.Join(types, "|")
}()

func merge(a, b map[string]any) map[string]any {
	out := make(map[string]any, len(a)+len(b))
	for k, v := range a {
		out[k] = v
	}
	for k, v := range b {
		out[k] = v
	}
	return out
}

func asString(v any) string {
	s, _ := v.(string)
	return s
}

func asInt(v any) int {
	n, _ := v.(int64)
	return int(n)
}
